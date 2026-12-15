package domain

import (
	"slices"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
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
	ValorCentavos   int64
	// A janela vai de 00:00 UTC de JanelaInicio até o fim do dia JanelaFim.
	JanelaInicio time.Time
	JanelaFim    time.Time
	Politica     Politica
}

// Tentativa é o registro auditável de cada ida (ou não) ao processador.
// Enquanto está em andamento, Resultado é vazio.
type Tentativa struct {
	Numero      int
	IniciadaEm  time.Time
	ConcluidaEm time.Time
	Resultado   Resultado
	Motivo      Motivo
	Detalhe     string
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
	Resultado Resultado
	Motivo    Motivo
	Detalhe   string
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
	dados.JanelaInicio = agenda.DataCivil(dados.JanelaInicio)
	dados.JanelaFim = agenda.DataCivil(dados.JanelaFim)
	d := &Debito{dados: dados, abertura: dados.JanelaInicio, encerramento: dados.JanelaFim.AddDate(0, 0, 1)}
	if err := d.validar(agora); err != nil {
		return nil, err
	}
	d.registrar(OperacaoAgendar, EstadoAgendado, agora, "")
	return d, nil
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
	d.tentativas = append(d.tentativas, Tentativa{Numero: len(d.tentativas) + 1, IniciadaEm: agora})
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
	d.tentativas = append(d.tentativas, Tentativa{
		Numero:      len(d.tentativas) + 1,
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
// PROCESSANDO, sem retentativa automática.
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
	atual.ConcluidaEm = agora
	atual.Resultado = resultado.Resultado
	atual.Motivo = resultado.Motivo
	atual.Detalhe = resultado.Detalhe

	switch resultado.Resultado {
	case ResultadoSucesso:
		d.registrar(OperacaoRegistrarResultado, EstadoConcluido, agora, resultado.Motivo)
	case ResultadoRecusaDefinitiva:
		d.registrar(OperacaoRegistrarResultado, EstadoRecusado, agora, resultado.Motivo)
	case ResultadoFalhaTemporaria:
		d.aposFalhaTemporaria(agora, resultado.Motivo)
	}
	return nil
}

// O limite de tentativas é checado antes da janela: se os dois se esgotam
// juntos, o desfecho é RECUSADO.
func (d *Debito) aposFalhaTemporaria(agora time.Time, motivo Motivo) {
	switch {
	case len(d.tentativas) >= d.dados.Politica.MaxTentativas:
		d.registrar(OperacaoRegistrarResultado, EstadoRecusado, agora, MotivoTentativasEsgotadas)
	case !d.ProximaTentativaEm().Before(d.encerramento):
		d.registrar(OperacaoRegistrarResultado, EstadoExpirado, agora, MotivoJanelaEncerrada)
	default:
		d.registrar(OperacaoRegistrarResultado, EstadoAgendado, agora, motivo)
	}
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
