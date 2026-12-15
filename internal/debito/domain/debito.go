package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	idempotencia "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
)

// Politica de retentativa, informada ao agendar cada débito.
type Politica struct {
	MaxTentativas int
	// Intervalo mínimo entre o início de uma tentativa e o da seguinte.
	Intervalo time.Duration
}

// DadosDebito vêm da cobrança da agenda.
type DadosDebito struct {
	// ID é o ID da cobrança: um débito por cobrança.
	ID              string
	ConsentimentoID string
	// Competencia é a data nominal da cobrança: o período que ela paga.
	Competencia   time.Time
	ValorCentavos int64
	// A janela vai de 00:00 UTC de JanelaInicio até o fim do dia JanelaFim.
	JanelaInicio time.Time
	JanelaFim    time.Time
	Politica     Politica
}

// Chave de idempotência de uma tentativa lógica. O reenvio de uma tentativa
// indeterminada usa a mesma chave; uma nova tentativa, depois de falha
// temporária, usa a seguinte.
type Chave struct {
	ConsentimentoID string
	Competencia     time.Time
	TentativaLogica int
}

func (c Chave) String() string {
	return fmt.Sprintf("%s:%s:%d", c.ConsentimentoID, c.Competencia.Format(time.DateOnly), c.TentativaLogica)
}

var formatoDaChave = regexp.MustCompile(`^(.+):(\d{4}-\d{2}-\d{2}):([1-9]\d*)$`)

// LerChave é o inverso de String.
func LerChave(texto string) (Chave, error) {
	partes := formatoDaChave.FindStringSubmatch(texto)
	if partes == nil {
		return Chave{}, &consentimento.ErroValidacao{Campo: "chave", Motivo: fmt.Sprintf("%q fora do formato consentimento:competência:tentativa", texto)}
	}
	competencia, err := time.Parse(time.DateOnly, partes[2])
	if err != nil {
		return Chave{}, &consentimento.ErroValidacao{Campo: "chave", Motivo: fmt.Sprintf("%q com competência inexistente", texto)}
	}
	tentativa, err := strconv.Atoi(partes[3])
	if err != nil {
		return Chave{}, &consentimento.ErroValidacao{Campo: "chave", Motivo: fmt.Sprintf("%q com tentativa grande demais", texto)}
	}
	return Chave{ConsentimentoID: partes[1], Competencia: competencia, TentativaLogica: tentativa}, nil
}

// Tentativa é o registro auditável de cada ida (ou não) ao processador.
// Enquanto está em andamento, Resultado é vazio.
type Tentativa struct {
	Numero int
	Chave  string
	// Reenvios conta quantas vezes a mesma chave foi reenviada depois de um
	// resultado indeterminado.
	Reenvios    int
	IniciadaEm  time.Time
	ConcluidaEm time.Time
	Resultado   Resultado
	Motivo      Motivo
	Detalhe     string
	TransacaoID string
}

func (t Tentativa) Concluida() bool { return t.Resultado != "" }

// Evento registra cada mudança de estado. Na criação, De é vazio.
type Evento struct {
	Operacao Operacao
	De       Estado
	Para     Estado
	Instante time.Time
	Motivo   Motivo
}

// ResultadoProcessamento é o que a aplicação traduz da resposta do processador.
type ResultadoProcessamento struct {
	Resultado   Resultado
	Motivo      Motivo
	Detalhe     string
	TransacaoID string
}

// Debito é a execução simulada de uma cobrança agendada.
type Debito struct {
	dados        DadosDebito
	abertura     time.Time
	encerramento time.Time
	estado       Estado
	tentativas   []Tentativa
	trilha       []Evento
}

// Novo valida os dados e cria o débito em AGENDADO.
func Novo(dados DadosDebito, agora time.Time) (*Debito, error) {
	agora = agora.UTC()
	dados = normalizar(dados)
	d := &Debito{dados: dados, abertura: dados.JanelaInicio, encerramento: dados.JanelaFim.AddDate(0, 0, 1)}
	if err := d.validar(agora); err != nil {
		return nil, err
	}
	d.registrar(OperacaoAgendar, EstadoAgendado, agora, "")
	return d, nil
}

func normalizar(dados DadosDebito) DadosDebito {
	dados.Competencia = agenda.DataCivil(dados.Competencia)
	dados.JanelaInicio = agenda.DataCivil(dados.JanelaInicio)
	dados.JanelaFim = agenda.DataCivil(dados.JanelaFim)
	return dados
}

// ImpressaoDe resume os dados que definem um débito. Agendar a mesma
// cobrança com impressão diferente é conflito de idempotência.
func ImpressaoDe(dados DadosDebito) idempotencia.Impressao {
	dados = normalizar(dados)
	return idempotencia.Impressao{
		"consentimentoId":        dados.ConsentimentoID,
		"competencia":            dados.Competencia.Format(time.DateOnly),
		"valorCentavos":          strconv.FormatInt(dados.ValorCentavos, 10),
		"janelaInicio":           dados.JanelaInicio.Format(time.DateOnly),
		"janelaFim":              dados.JanelaFim.Format(time.DateOnly),
		"politica.maxTentativas": strconv.Itoa(dados.Politica.MaxTentativas),
		"politica.intervalo":     dados.Politica.Intervalo.String(),
	}
}

func (d *Debito) validar(agora time.Time) error {
	invalido := func(campo, motivo string) error {
		return &consentimento.ErroValidacao{Campo: campo, Motivo: motivo}
	}
	switch {
	case d.dados.ID == "":
		return invalido("id", "obrigatório")
	case d.dados.ConsentimentoID == "":
		return invalido("consentimentoId", "obrigatório")
	case d.dados.Competencia.IsZero():
		return invalido("competencia", "obrigatório")
	case d.dados.ValorCentavos <= 0:
		return invalido("valorCentavos", "deve ser maior que zero")
	case d.dados.JanelaInicio.IsZero():
		return invalido("janelaInicio", "obrigatório")
	case d.dados.JanelaFim.Before(d.dados.JanelaInicio):
		return invalido("janelaFim", "não pode ser anterior ao início da janela")
	case !agora.Before(d.encerramento):
		return invalido("janelaFim", "janela já encerrada")
	case d.dados.Politica.MaxTentativas < 1:
		return invalido("politica.maxTentativas", "deve ser maior ou igual a 1")
	case d.dados.Politica.Intervalo <= 0:
		return invalido("politica.intervalo", "deve ser maior que zero")
	}
	return nil
}

func (d *Debito) ID() string              { return d.dados.ID }
func (d *Debito) ConsentimentoID() string { return d.dados.ConsentimentoID }
func (d *Debito) ValorCentavos() int64    { return d.dados.ValorCentavos }
func (d *Debito) Politica() Politica      { return d.dados.Politica }
func (d *Debito) Competencia() time.Time  { return d.dados.Competencia }
func (d *Debito) Dados() DadosDebito      { return d.dados }
func (d *Debito) Estado() Estado          { return d.estado }

// Abertura é o primeiro instante em que se pode tentar.
func (d *Debito) Abertura() time.Time { return d.abertura }

// Encerramento é o primeiro instante em que já não se pode tentar.
func (d *Debito) Encerramento() time.Time { return d.encerramento }

func (d *Debito) Tentativas() []Tentativa { return slices.Clone(d.tentativas) }
func (d *Debito) Trilha() []Evento        { return slices.Clone(d.trilha) }

// ProximaTentativaEm é o instante a partir do qual a próxima tentativa pode
// começar, considerando só a abertura da janela e o intervalo.
func (d *Debito) ProximaTentativaEm() time.Time {
	if len(d.tentativas) == 0 {
		return d.abertura
	}
	return d.tentativas[len(d.tentativas)-1].IniciadaEm.Add(d.dados.Politica.Intervalo)
}

// Indeterminado indica que o débito espera saber o resultado da última
// tentativa: reenviar a mesma chave (dentro da janela) ou consultá-la (depois).
func (d *Debito) Indeterminado() bool {
	return d.estado == EstadoProcessando && d.tentativas[len(d.tentativas)-1].Resultado == ResultadoIndeterminado
}

// ChaveDaTentativa é a chave de idempotência da última tentativa.
func (d *Debito) ChaveDaTentativa() string {
	if len(d.tentativas) == 0 {
		return ""
	}
	return d.tentativas[len(d.tentativas)-1].Chave
}

func (d *Debito) chave(tentativaLogica int) string {
	return Chave{ConsentimentoID: d.dados.ConsentimentoID, Competencia: d.dados.Competencia, TentativaLogica: tentativaLogica}.String()
}

// Clonar devolve uma cópia independente, para uso dos repositórios.
func (d *Debito) Clonar() *Debito {
	copia := *d
	copia.tentativas = slices.Clone(d.tentativas)
	copia.trilha = slices.Clone(d.trilha)
	return &copia
}

// IniciarTentativa abre uma tentativa: AGENDADO -> PROCESSANDO. Quem chama
// deve persistir o débito neste estado antes de acionar o processador; é o
// que impede uma segunda execução simultânea de cobrar de novo.
func (d *Debito) IniciarTentativa(agora time.Time) error {
	agora = agora.UTC()
	if err := d.podeTentar(OperacaoIniciarTentativa, agora); err != nil {
		return err
	}
	numero := len(d.tentativas) + 1
	d.tentativas = append(d.tentativas, Tentativa{Numero: numero, Chave: d.chave(numero), IniciadaEm: agora})
	d.registrar(OperacaoIniciarTentativa, EstadoProcessando, agora, "")
	return nil
}

// BloquearTentativa registra que o consentimento não autorizou o débito:
// a tentativa conta, o processador não é chamado e o débito é recusado.
func (d *Debito) BloquearTentativa(agora time.Time, detalhe string) error {
	agora = agora.UTC()
	if err := d.podeTentar(OperacaoBloquearTentativa, agora); err != nil {
		return err
	}
	numero := len(d.tentativas) + 1
	d.tentativas = append(d.tentativas, Tentativa{
		Numero:      numero,
		Chave:       d.chave(numero),
		IniciadaEm:  agora,
		ConcluidaEm: agora,
		Resultado:   ResultadoBloqueada,
		Motivo:      MotivoConsentimentoNaoAutoriza,
		Detalhe:     detalhe,
	})
	d.registrar(OperacaoBloquearTentativa, EstadoRecusado, agora, MotivoConsentimentoNaoAutoriza)
	return nil
}

// RegistrarResultado fecha a tentativa em andamento. Só falha temporária
// devolve o débito para AGENDADO; resultado indeterminado o mantém em
// PROCESSANDO, até ser resolvido por reenvio ou consulta da mesma chave.
func (d *Debito) RegistrarResultado(agora time.Time, resultado ResultadoProcessamento) error {
	agora = agora.UTC()
	if d.estado != EstadoProcessando {
		return d.recusar(OperacaoRegistrarResultado, "nenhuma tentativa em andamento")
	}
	atual := &d.tentativas[len(d.tentativas)-1]
	if atual.Concluida() {
		return d.recusar(OperacaoRegistrarResultado, "resultado da tentativa já registrado")
	}
	switch resultado.Resultado {
	case ResultadoSucesso, ResultadoRecusaDefinitiva, ResultadoFalhaTemporaria, ResultadoIndeterminado:
	default:
		return &consentimento.ErroValidacao{Campo: "resultado", Motivo: "não aceito como resultado de processamento"}
	}
	d.aplicarResultado(OperacaoRegistrarResultado, atual, agora, resultado)
	return nil
}

// AssumirAbandono torna indeterminada uma tentativa aberta cujo resultado não
// foi registrado em até prazo depois do último envio. O registro de uma
// tentativa abandonada é igual ao de uma em andamento; só o tempo as separa.
// Antes do prazo, ou sem tentativa aberta, não faz nada.
func (d *Debito) AssumirAbandono(agora time.Time, prazo time.Duration) {
	agora = agora.UTC()
	if d.estado != EstadoProcessando {
		return
	}
	atual := &d.tentativas[len(d.tentativas)-1]
	// Com a tentativa aberta, o último evento é o envio ou o reenvio;
	// IniciadaEm não serve, porque não muda no reenvio.
	ultimoEnvio := d.trilha[len(d.trilha)-1].Instante
	if atual.Concluida() || agora.Before(ultimoEnvio.Add(prazo)) {
		return
	}
	atual.ConcluidaEm = agora
	atual.Resultado = ResultadoIndeterminado
	atual.Motivo = MotivoResultadoDesconhecido
	atual.Detalhe = "resultado não registrado dentro do prazo de resposta"
}

// RetomarTentativa reabre uma tentativa indeterminada para reenviar a mesma
// chave. Não consome tentativa nem espera o intervalo: é a mesma tentativa
// lógica. Só vale dentro da janela; depois dela, só se consulta a chave.
func (d *Debito) RetomarTentativa(agora time.Time) error {
	agora = agora.UTC()
	if !d.Indeterminado() {
		return d.recusar(OperacaoRetomarTentativa, "a última tentativa não está indeterminada")
	}
	if !agora.Before(d.encerramento) {
		return ErrJanelaEncerrada
	}
	atual := &d.tentativas[len(d.tentativas)-1]
	*atual = Tentativa{Numero: atual.Numero, Chave: atual.Chave, Reenvios: atual.Reenvios + 1, IniciadaEm: atual.IniciadaEm}
	d.registrar(OperacaoRetomarTentativa, EstadoProcessando, agora, MotivoResultadoDesconhecido)
	return nil
}

// ResolverPorConsulta encerra uma tentativa indeterminada depois da janela,
// com o resultado guardado para a chave. resultado nil significa que a chave
// não foi encontrada: nunca chegou ao processador ou já venceu.
func (d *Debito) ResolverPorConsulta(agora time.Time, resultado *ResultadoProcessamento) error {
	agora = agora.UTC()
	if !d.Indeterminado() {
		return d.recusar(OperacaoResolverPorConsulta, "a última tentativa não está indeterminada")
	}
	if agora.Before(d.encerramento) {
		return d.recusar(OperacaoResolverPorConsulta, "janela aberta: reenvie a mesma chave")
	}
	atual := &d.tentativas[len(d.tentativas)-1]
	if resultado == nil {
		atual.ConcluidaEm, atual.Resultado, atual.Motivo = agora, ResultadoNaoRecebido, MotivoChaveNaoEncontrada
		d.registrar(OperacaoResolverPorConsulta, EstadoExpirado, agora, MotivoJanelaEncerrada)
		return nil
	}
	switch resultado.Resultado {
	case ResultadoSucesso, ResultadoRecusaDefinitiva, ResultadoFalhaTemporaria:
	default:
		return &consentimento.ErroValidacao{Campo: "resultado", Motivo: "não aceito como resultado de consulta"}
	}
	d.aplicarResultado(OperacaoResolverPorConsulta, atual, agora, *resultado)
	return nil
}

func (d *Debito) aplicarResultado(operacao Operacao, atual *Tentativa, agora time.Time, resultado ResultadoProcessamento) {
	atual.ConcluidaEm = agora
	atual.Resultado = resultado.Resultado
	atual.Motivo = resultado.Motivo
	atual.Detalhe = resultado.Detalhe
	atual.TransacaoID = resultado.TransacaoID

	switch resultado.Resultado {
	case ResultadoSucesso:
		d.registrar(operacao, EstadoConcluido, agora, resultado.Motivo)
	case ResultadoRecusaDefinitiva:
		d.registrar(operacao, EstadoRecusado, agora, resultado.Motivo)
	case ResultadoFalhaTemporaria:
		d.aposFalhaTemporaria(operacao, agora, resultado.Motivo)
	}
}

// O limite de tentativas é checado antes da janela: se os dois se esgotam
// juntos, o desfecho é RECUSADO. A próxima tentativa não começa antes do
// intervalo nem antes de agora, que pode ser bem depois quando o resultado
// chega por reenvio ou consulta.
func (d *Debito) aposFalhaTemporaria(operacao Operacao, agora time.Time, motivo Motivo) {
	switch {
	case len(d.tentativas) >= d.dados.Politica.MaxTentativas:
		d.registrar(operacao, EstadoRecusado, agora, MotivoTentativasEsgotadas)
	case !maisTarde(d.ProximaTentativaEm(), agora).Before(d.encerramento):
		d.registrar(operacao, EstadoExpirado, agora, MotivoJanelaEncerrada)
	default:
		d.registrar(operacao, EstadoAgendado, agora, motivo)
	}
}

func maisTarde(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// Expirar encerra um débito AGENDADO cuja janela terminou.
func (d *Debito) Expirar(agora time.Time) error {
	agora = agora.UTC()
	if d.estado == EstadoProcessando {
		return ErrTentativaEmAndamento
	}
	if d.estado.Final() {
		return d.recusar(OperacaoExpirar, "estado final")
	}
	if agora.Before(d.encerramento) {
		return d.recusar(OperacaoExpirar, "janela ainda aberta")
	}
	d.registrar(OperacaoExpirar, EstadoExpirado, agora, MotivoJanelaEncerrada)
	return nil
}

func (d *Debito) podeTentar(operacao Operacao, agora time.Time) error {
	switch {
	case d.estado == EstadoProcessando:
		return ErrTentativaEmAndamento
	case d.estado.Final():
		return d.recusar(operacao, "estado final")
	case agora.Before(d.abertura):
		return ErrForaDaJanela
	case !agora.Before(d.encerramento):
		return ErrJanelaEncerrada
	case agora.Before(d.ProximaTentativaEm()):
		return ErrAntesDoIntervalo
	}
	return nil
}

func (d *Debito) recusar(operacao Operacao, motivo string) error {
	return &ErroTransicao{Operacao: operacao, Estado: d.estado, Motivo: motivo}
}

func (d *Debito) registrar(operacao Operacao, para Estado, agora time.Time, motivo Motivo) {
	d.trilha = append(d.trilha, Evento{Operacao: operacao, De: d.estado, Para: para, Instante: agora, Motivo: motivo})
	d.estado = para
}
