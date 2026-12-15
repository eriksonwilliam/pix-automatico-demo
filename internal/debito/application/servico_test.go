package application_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	agendaapp "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/application"
	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimentoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/application"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	consentimentomemoria "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/infrastructure/memoria"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/simulado"
)

const (
	pagadorComSaldo     = "pagador-ficticio-001"
	pagadorSemSaldo     = "pagador-ficticio-002"
	pagadorContaFechada = "pagador-ficticio-003"
	valorPrevisto       = int64(12_990)
)

var (
	ctx = context.Background()
	// A primeira cobrança a partir de 10/02/2027 é a de 28/02 (domingo), adiada
	// para 02/03 porque 01/03 é feriado fictício; janela de 2 dias úteis: 02 a 04/03.
	hoje        = time.Date(2027, 2, 10, 12, 0, 0, 0, time.UTC)
	diaUm       = time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)
	diaDois     = diaUm.Add(24 * time.Hour)
	diaTres     = diaUm.Add(48 * time.Hour)
	aposJanela  = time.Date(2027, 3, 5, 0, 0, 0, 0, time.UTC)
	politicaDia = domain.Politica{MaxTentativas: 3, Intervalo: 24 * time.Hour}
)

func contasFicticias(t *testing.T) *simulado.Processador {
	t.Helper()
	conteudo, err := os.ReadFile("testdata/contas_ficticias.json")
	if err != nil {
		t.Fatalf("ler contas fictícias: %v", err)
	}
	var contas struct {
		Saldos []struct {
			PagadorID     string `json:"pagadorId"`
			SaldoCentavos int64  `json:"saldoCentavos"`
		} `json:"saldos"`
		ContasEncerradas []struct {
			PagadorID string `json:"pagadorId"`
		} `json:"contasEncerradas"`
	}
	if err := json.Unmarshal(conteudo, &contas); err != nil {
		t.Fatalf("decodificar contas fictícias: %v", err)
	}
	saldos := map[string]int64{}
	for _, conta := range contas.Saldos {
		saldos[conta.PagadorID] = conta.SaldoCentavos
	}
	var encerradas []string
	for _, conta := range contas.ContasEncerradas {
		encerradas = append(encerradas, conta.PagadorID)
	}
	return simulado.NovoProcessador(saldos, encerradas)
}

type cenario struct {
	agora          time.Time
	consentimentos *consentimentoapp.Servico
	agenda         *agendaapp.Servico
	repositorio    application.Repositorio
	debitos        *application.Servico
}

func novoCenario(repositorio application.Repositorio, processador application.ProcessadorDebito) *cenario {
	c := &cenario{agora: hoje, repositorio: repositorio}
	relogio := func() time.Time { return c.agora }
	proximo := 0
	gerador := func() string { proximo++; return fmt.Sprintf("consentimento-ficticio-%03d", proximo) }
	consentimentos := consentimentomemoria.NovoRepositorio()
	c.consentimentos = consentimentoapp.NovoServico(consentimentos, relogio, gerador)
	calendario := agenda.NovoCalendario([]agenda.Feriado{
		{Data: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), Nome: "Dia Fictício da Fundação da Demo"},
	})
	c.agenda = agendaapp.NovoServico(consentimentos, calendario, relogio)
	c.debitos = application.NovoServico(repositorio, consentimentos, processador, relogio)
	return c
}

// prepararDebito cria e confirma um consentimento para o pagador, gera a
// primeira cobrança da agenda e agenda o débito dela.
func (c *cenario) prepararDebito(t *testing.T, pagadorID string, politica domain.Politica) (debitoID, consentimentoID string) {
	t.Helper()
	criado, err := c.consentimentos.Criar(ctx, consentimentoapp.ComandoCriar{
		PagadorID:           pagadorID,
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       consentimento.PeriodicidadeMensal,
		Vigencia: consentimento.Vigencia{
			Inicio: time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC),
			Fim:    time.Date(2028, 1, 31, 0, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatalf("Criar consentimento: %v", err)
	}
	if _, err := c.consentimentos.Confirmar(ctx, criado.ID()); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	cobrancas, err := c.agenda.ProximasCobrancas(ctx, criado.ID(), agenda.Parametros{ValorPrevistoCentavos: valorPrevisto, JanelaDiasUteis: 2}, 1)
	if err != nil {
		t.Fatalf("ProximasCobrancas: %v", err)
	}
	debito, err := c.debitos.Agendar(ctx, cobrancas[0], politica)
	if err != nil {
		t.Fatalf("Agendar: %v", err)
	}
	return debito.ID(), criado.ID()
}

func (c *cenario) executarEm(t *testing.T, instante time.Time, id string) *domain.Debito {
	t.Helper()
	c.agora = instante
	debito, err := c.debitos.Executar(ctx, id)
	if err != nil {
		t.Fatalf("Executar em %s: %v", instante, err)
	}
	return debito
}

func resultados(debito *domain.Debito) string {
	var partes []string
	for _, tentativa := range debito.Tentativas() {
		partes = append(partes, fmt.Sprintf("%d:%s/%s", tentativa.Numero, tentativa.Resultado, tentativa.Motivo))
	}
	return strings.Join(partes, " ")
}

func TestAgendarUsaACobrancaDaAgenda(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio(), contasFicticias(t))

	id, consentimentoID := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	debito, _, err := c.repositorio.Buscar(ctx, id)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if id != consentimentoID+"/2" || debito.ValorCentavos() != valorPrevisto || debito.Estado() != domain.EstadoAgendado {
		t.Errorf("débito = %s %d %s", id, debito.ValorCentavos(), debito.Estado())
	}
	if !debito.Abertura().Equal(time.Date(2027, 3, 2, 0, 0, 0, 0, time.UTC)) || !debito.Encerramento().Equal(aposJanela) {
		t.Errorf("janela = [%s, %s)", debito.Abertura(), debito.Encerramento())
	}
}

func TestAgendarDuasVezesAMesmaCobrancaEhRecusado(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio(), contasFicticias(t))
	id, consentimentoID := c.prepararDebito(t, pagadorComSaldo, politicaDia)
	cobrancas, _ := c.agenda.ProximasCobrancas(ctx, consentimentoID, agenda.Parametros{ValorPrevistoCentavos: valorPrevisto, JanelaDiasUteis: 2}, 1)

	_, err := c.debitos.Agendar(ctx, cobrancas[0], politicaDia)

	if cobrancas[0].ID != id || !errors.Is(err, domain.ErrDebitoJaAgendado) {
		t.Errorf("= %v, quer ErrDebitoJaAgendado para %s", err, id)
	}
}

func TestAgendarComPoliticaInvalidaNaoPersiste(t *testing.T) {
	c := novoCenario(memoria.NovoRepositorio(), contasFicticias(t))
	cobranca := agenda.Cobranca{ID: "consentimento-ficticio-009/1", ConsentimentoID: "consentimento-ficticio-009", ValorPrevistoCentavos: 100,
		DataPrevista: diaUm, JanelaFim: diaUm}

	_, err := c.debitos.Agendar(ctx, cobranca, domain.Politica{MaxTentativas: 0, Intervalo: time.Hour})

	var erroValidacao *consentimento.ErroValidacao
	if !errors.As(err, &erroValidacao) || erroValidacao.Campo != "politica.maxTentativas" {
		t.Errorf("= %v, quer *ErroValidacao", err)
	}
	if _, _, err := c.repositorio.Buscar(ctx, cobranca.ID); !errors.Is(err, domain.ErrDebitoNaoEncontrado) {
		t.Errorf("débito inválido foi persistido: %v", err)
	}
}

func TestSucessoNaPrimeiraTentativaNaoCobraDeNovo(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	debito := c.executarEm(t, diaUm, id)

	if debito.Estado() != domain.EstadoConcluido || resultados(debito) != "1:SUCESSO/" {
		t.Errorf("estado %s, tentativas %s", debito.Estado(), resultados(debito))
	}
	if processador.Saldo(pagadorComSaldo) != 50_000-valorPrevisto || processador.TotalDebitado(id) != valorPrevisto {
		t.Errorf("saldo %d, debitado %d", processador.Saldo(pagadorComSaldo), processador.TotalDebitado(id))
	}
	c.agora = diaDois
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) {
		t.Errorf("executar débito concluído = %v, quer ErrTransicaoInvalida", err)
	}
	if processador.Chamadas() != 1 || processador.TotalDebitado(id) != valorPrevisto {
		t.Errorf("%d chamadas, debitado %d", processador.Chamadas(), processador.TotalDebitado(id))
	}
}

func TestSaldoInsuficienteDepoisDepositoESucesso(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorSemSaldo, politicaDia)

	if debito := c.executarEm(t, diaUm, id); debito.Estado() != domain.EstadoAgendado {
		t.Fatalf("após saldo insuficiente: %s", debito.Estado())
	}
	c.agora = diaDois.Add(-time.Minute)
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrAntesDoIntervalo) {
		t.Errorf("antes do intervalo = %v, quer ErrAntesDoIntervalo", err)
	}
	processador.Depositar(pagadorSemSaldo, 20_000)
	debito := c.executarEm(t, diaDois, id)

	if debito.Estado() != domain.EstadoConcluido || resultados(debito) != "1:FALHA_TEMPORARIA/SALDO_INSUFICIENTE 2:SUCESSO/" {
		t.Errorf("estado %s, tentativas %s", debito.Estado(), resultados(debito))
	}
	if processador.Chamadas() != 2 || processador.Saldo(pagadorSemSaldo) != 20_000-valorPrevisto {
		t.Errorf("%d chamadas, saldo %d", processador.Chamadas(), processador.Saldo(pagadorSemSaldo))
	}
}

func TestIndisponibilidadeSimuladaEhRetentada(t *testing.T) {
	processador := contasFicticias(t)
	processador.SimularIndisponibilidade(1)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	c.executarEm(t, diaUm, id)
	debito := c.executarEm(t, diaDois, id)

	if resultados(debito) != "1:FALHA_TEMPORARIA/INDISPONIBILIDADE_SIMULADA 2:SUCESSO/" {
		t.Errorf("tentativas %s", resultados(debito))
	}
}

func TestContaEncerradaEhRecusadaSemRetentativa(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorContaFechada, politicaDia)

	debito := c.executarEm(t, diaUm, id)

	if debito.Estado() != domain.EstadoRecusado || resultados(debito) != "1:RECUSA_DEFINITIVA/CONTA_ENCERRADA_FICTICIA" {
		t.Errorf("estado %s, tentativas %s", debito.Estado(), resultados(debito))
	}
	c.agora = diaDois
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrTransicaoInvalida) || processador.Chamadas() != 1 {
		t.Errorf("nova execução = %v com %d chamadas", err, processador.Chamadas())
	}
	if processador.Saldo(pagadorContaFechada) != 99_000 {
		t.Errorf("saldo de conta encerrada mudou: %d", processador.Saldo(pagadorContaFechada))
	}
}

func TestTentativasEsgotadasLevamARecusado(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorSemSaldo, politicaDia)

	var debito *domain.Debito
	for _, instante := range []time.Time{diaUm, diaDois, diaTres} {
		debito = c.executarEm(t, instante, id)
	}

	ultimo := debito.Trilha()[len(debito.Trilha())-1]
	if debito.Estado() != domain.EstadoRecusado || ultimo.Motivo != domain.MotivoTentativasEsgotadas || processador.Chamadas() != 3 {
		t.Errorf("estado %s, evento %+v, %d chamadas", debito.Estado(), ultimo, processador.Chamadas())
	}
}

func TestJanelaEsgotadaLevaAExpirado(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorSemSaldo, domain.Politica{MaxTentativas: 5, Intervalo: 24 * time.Hour})

	var debito *domain.Debito
	for _, instante := range []time.Time{diaUm, diaDois, diaTres} {
		debito = c.executarEm(t, instante, id)
	}

	if debito.Estado() != domain.EstadoExpirado || processador.Chamadas() != 3 {
		t.Errorf("estado %s, %d chamadas", debito.Estado(), processador.Chamadas())
	}
}

func TestJanelaSemNenhumaExecucaoExpiraSemChamarProcessador(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	debito := c.executarEm(t, aposJanela, id)

	if debito.Estado() != domain.EstadoExpirado || len(debito.Tentativas()) != 0 || processador.Chamadas() != 0 {
		t.Errorf("estado %s, %d tentativas, %d chamadas", debito.Estado(), len(debito.Tentativas()), processador.Chamadas())
	}
}

func TestExecutarAntesDaJanelaNaoChamaProcessador(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	c.agora = diaUm.Add(-10 * time.Hour)
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrForaDaJanela) || processador.Chamadas() != 0 {
		t.Errorf("= %v com %d chamadas", err, processador.Chamadas())
	}
}

func TestConsentimentoRevogadoEntreTentativasBloqueiaSemChamarProcessador(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, consentimentoID := c.prepararDebito(t, pagadorSemSaldo, politicaDia)
	c.executarEm(t, diaUm, id)

	c.agora = diaUm.Add(time.Hour)
	if _, err := c.consentimentos.Revogar(ctx, consentimentoID); err != nil {
		t.Fatalf("Revogar: %v", err)
	}
	processador.Depositar(pagadorSemSaldo, 20_000)
	debito := c.executarEm(t, diaDois, id)

	if debito.Estado() != domain.EstadoRecusado || processador.Chamadas() != 1 || processador.TotalDebitado(id) != 0 {
		t.Errorf("estado %s, %d chamadas, debitado %d", debito.Estado(), processador.Chamadas(), processador.TotalDebitado(id))
	}
	bloqueada := debito.Tentativas()[1]
	if bloqueada.Resultado != domain.ResultadoBloqueada || !strings.Contains(bloqueada.Detalhe, "revogado") {
		t.Errorf("tentativa bloqueada = %+v", bloqueada)
	}
}

func TestBloqueioAntesDoIntervaloNaoRegistraNada(t *testing.T) {
	processador := contasFicticias(t)
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, consentimentoID := c.prepararDebito(t, pagadorSemSaldo, politicaDia)
	c.executarEm(t, diaUm, id)
	c.agora = diaUm.Add(time.Hour)
	if _, err := c.consentimentos.Revogar(ctx, consentimentoID); err != nil {
		t.Fatalf("Revogar: %v", err)
	}

	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrAntesDoIntervalo) {
		t.Errorf("= %v, quer ErrAntesDoIntervalo", err)
	}
	if debito, _, _ := c.repositorio.Buscar(ctx, id); len(debito.Tentativas()) != 1 || debito.Estado() != domain.EstadoAgendado {
		t.Errorf("persistido: %s, %s", debito.Estado(), resultados(debito))
	}
}

// processadorRoteirizado responde uma sequência fixa e conta as chamadas.
type processadorRoteirizado struct {
	mu        sync.Mutex
	respostas []func() (application.Resposta, error)
	chamadas  []application.Solicitacao
}

func (p *processadorRoteirizado) Processar(_ context.Context, solicitacao application.Solicitacao) (application.Resposta, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chamadas = append(p.chamadas, solicitacao)
	proxima := p.respostas[0]
	p.respostas = p.respostas[1:]
	return proxima()
}

func responde(resultado domain.Resultado, motivo domain.Motivo) func() (application.Resposta, error) {
	return func() (application.Resposta, error) {
		return application.Resposta{Resultado: resultado, Motivo: motivo}, nil
	}
}

func TestTimeoutDoProcessadorDeixaIndeterminadoSemRetentativa(t *testing.T) {
	processador := &processadorRoteirizado{respostas: []func() (application.Resposta, error){
		func() (application.Resposta, error) { return application.Resposta{}, context.DeadlineExceeded },
	}}
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, consentimentoID := c.prepararDebito(t, pagadorComSaldo, politicaDia)

	debito := c.executarEm(t, diaUm, id)

	if debito.Estado() != domain.EstadoProcessando || resultados(debito) != "1:INDETERMINADO/RESULTADO_DESCONHECIDO" {
		t.Fatalf("estado %s, tentativas %s", debito.Estado(), resultados(debito))
	}
	if !strings.Contains(debito.Tentativas()[0].Detalhe, "deadline") {
		t.Errorf("detalhe = %q", debito.Tentativas()[0].Detalhe)
	}
	solicitacao := processador.chamadas[0]
	if solicitacao.DebitoID != id || solicitacao.ConsentimentoID != consentimentoID || solicitacao.PagadorID != pagadorComSaldo ||
		solicitacao.RecebedorID != "recebedor-ficticio-academia" || solicitacao.ValorCentavos != valorPrevisto || solicitacao.Tentativa != 1 {
		t.Errorf("solicitação = %+v", solicitacao)
	}
	for _, instante := range []time.Time{diaDois, aposJanela} {
		c.agora = instante
		if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrTentativaEmAndamento) {
			t.Errorf("executar em %s = %v, quer ErrTentativaEmAndamento", instante, err)
		}
	}
	if len(processador.chamadas) != 1 {
		t.Errorf("%d chamadas, quer 1", len(processador.chamadas))
	}
}

func TestRespostaInvalidaDoProcessadorNaoFechaATentativa(t *testing.T) {
	processador := &processadorRoteirizado{respostas: []func() (application.Resposta, error){
		responde(domain.ResultadoBloqueada, ""),
	}}
	repositorio := memoria.NovoRepositorio()
	c := novoCenario(repositorio, processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
	c.agora = diaUm

	_, err := c.debitos.Executar(ctx, id)

	var erroValidacao *consentimento.ErroValidacao
	if !errors.As(err, &erroValidacao) {
		t.Errorf("= %v, quer *ErroValidacao", err)
	}
	if debito, _, _ := repositorio.Buscar(ctx, id); debito.Estado() != domain.EstadoProcessando || debito.Tentativas()[0].Concluida() {
		t.Errorf("persistido: %s, %s", debito.Estado(), resultados(debito))
	}
}

// repositorioEspiao permite falhar a gravação e simular outra execução que
// grava entre a leitura e a escrita.
type repositorioEspiao struct {
	application.Repositorio
	erroInserir   error
	erroAtualizar error
	antesDeGravar func()
}

func (r *repositorioEspiao) Inserir(ctx context.Context, debito *domain.Debito) error {
	if r.erroInserir != nil {
		return r.erroInserir
	}
	return r.Repositorio.Inserir(ctx, debito)
}

func (r *repositorioEspiao) Atualizar(ctx context.Context, debito *domain.Debito, versao int) error {
	if r.antesDeGravar != nil {
		r.antesDeGravar()
		r.antesDeGravar = nil
	}
	if r.erroAtualizar != nil {
		return r.erroAtualizar
	}
	return r.Repositorio.Atualizar(ctx, debito, versao)
}

func TestFalhaAoGravarProcessandoNaoChamaProcessador(t *testing.T) {
	falha := errors.New("falha simulada de persistência")
	processador := contasFicticias(t)
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio()}
	c := novoCenario(repositorio, processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
	repositorio.erroAtualizar = falha
	c.agora = diaUm

	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, falha) {
		t.Errorf("= %v, quer falha simulada", err)
	}
	if processador.Chamadas() != 0 {
		t.Errorf("processador chamado %d vezes sem PROCESSANDO gravado", processador.Chamadas())
	}
}

func TestOutraExecucaoGravandoAntesVenceSemCobrarDuasVezes(t *testing.T) {
	processador := contasFicticias(t)
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio()}
	c := novoCenario(repositorio, processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
	c.agora = diaUm
	repositorio.antesDeGravar = func() {
		concorrente, versao, _ := repositorio.Repositorio.Buscar(ctx, id)
		if err := concorrente.IniciarTentativa(diaUm); err != nil {
			t.Fatalf("concorrente: %v", err)
		}
		if err := repositorio.Repositorio.Atualizar(ctx, concorrente, versao); err != nil {
			t.Fatalf("concorrente: %v", err)
		}
	}

	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrConflitoDeVersao) {
		t.Errorf("= %v, quer ErrConflitoDeVersao", err)
	}
	if processador.Chamadas() != 0 {
		t.Errorf("perdedor chamou o processador %d vezes", processador.Chamadas())
	}
}

func TestFalhasDeLeituraEInsercao(t *testing.T) {
	falha := errors.New("falha simulada de persistência")
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio(), erroInserir: falha}
	c := novoCenario(repositorio, contasFicticias(t))
	cobranca := agenda.Cobranca{ID: "consentimento-ficticio-009/1", ConsentimentoID: "consentimento-ficticio-009", ValorPrevistoCentavos: 100,
		DataPrevista: diaUm, JanelaFim: diaUm}

	if _, err := c.debitos.Agendar(ctx, cobranca, politicaDia); !errors.Is(err, falha) {
		t.Errorf("Agendar = %v, quer falha simulada", err)
	}
	if _, err := c.debitos.Executar(ctx, "consentimento-ficticio-009/9"); !errors.Is(err, domain.ErrDebitoNaoEncontrado) {
		t.Errorf("Executar inexistente = %v", err)
	}

	repositorio.erroInserir = nil
	if _, err := c.debitos.Agendar(ctx, cobranca, politicaDia); err != nil {
		t.Fatalf("Agendar: %v", err)
	}
	c.agora = diaUm
	if _, err := c.debitos.Executar(ctx, cobranca.ID); !errors.Is(err, consentimento.ErrConsentimentoNaoEncontrado) {
		t.Errorf("Executar sem consentimento = %v", err)
	}
}

// processadorLento segura a primeira chamada até ser liberado, para que as
// outras execuções concorrentes cheguem enquanto ela está em andamento.
type processadorLento struct {
	chamadas atomic.Int32
	liberar  chan struct{}
}

func (p *processadorLento) Processar(context.Context, application.Solicitacao) (application.Resposta, error) {
	p.chamadas.Add(1)
	<-p.liberar
	return application.Resposta{Resultado: domain.ResultadoSucesso}, nil
}

func TestExecucoesConcorrentesChamamOProcessadorUmaVez(t *testing.T) {
	processador := &processadorLento{liberar: make(chan struct{})}
	c := novoCenario(memoria.NovoRepositorio(), processador)
	id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
	c.agora = diaUm

	const execucoes = 20
	erros := make(chan error, execucoes)
	var grupo sync.WaitGroup
	for range execucoes {
		grupo.Go(func() {
			_, err := c.debitos.Executar(ctx, id)
			erros <- err
		})
	}
	limite := time.Now().Add(10 * time.Second)
	for processador.chamadas.Load() == 0 || len(erros) < execucoes-1 {
		if time.Now().After(limite) {
			close(processador.liberar)
			t.Fatalf("execuções não terminaram: %d chamadas, %d respostas", processador.chamadas.Load(), len(erros))
		}
		time.Sleep(time.Millisecond)
	}
	close(processador.liberar)
	grupo.Wait()
	close(erros)

	sucessos := 0
	for err := range erros {
		switch {
		case err == nil:
			sucessos++
		case errors.Is(err, domain.ErrConflitoDeVersao), errors.Is(err, domain.ErrTentativaEmAndamento):
		default:
			t.Errorf("erro inesperado: %v", err)
		}
	}
	if processador.chamadas.Load() != 1 || sucessos != 1 {
		t.Errorf("%d chamadas e %d sucessos, quer 1 e 1", processador.chamadas.Load(), sucessos)
	}
	if debito, _, _ := c.repositorio.Buscar(ctx, id); debito.Estado() != domain.EstadoConcluido || len(debito.Tentativas()) != 1 {
		t.Errorf("persistido: %s, %s", debito.Estado(), resultados(debito))
	}
}
