package simulado

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	conciliacao "github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	idempotencia "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/infrastructure/memoria"
)

const ttl = 7 * 24 * time.Hour

type cenario struct {
	agora       time.Time
	processador *Processador
}

func novoCenario(t *testing.T, saldos map[string]int64, encerradas []string) *cenario {
	t.Helper()
	c := &cenario{agora: time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)}
	armazem, err := memoria.NovoArmazem[application.Resposta](ttl, func() time.Time { return c.agora })
	if err != nil {
		t.Fatalf("NovoArmazem: %v", err)
	}
	var mu sync.Mutex
	sequencia := 0
	novoID := func() string {
		mu.Lock()
		defer mu.Unlock()
		sequencia++
		return fmt.Sprintf("transacao-ficticia-%d", sequencia)
	}
	c.processador = NovoProcessador(saldos, encerradas, armazem, novoID, func() time.Time { return c.agora })
	return c
}

func solicitacao(chave, pagadorID string, valor int64) application.Solicitacao {
	return application.Solicitacao{
		Chave:           chave,
		DebitoID:        "consentimento-ficticio-001/2",
		ConsentimentoID: "consentimento-ficticio-001",
		PagadorID:       pagadorID,
		RecebedorID:     "recebedor-ficticio-academia",
		ValorCentavos:   valor,
		Tentativa:       1,
	}
}

func chave(n int) string { return fmt.Sprintf("consentimento-ficticio-001:2027-02-28:%d", n) }

func TestProcessar(t *testing.T) {
	saldos := map[string]int64{"pagador-ficticio-001": 10_000, "pagador-ficticio-003": 50_000}
	p := novoCenario(t, saldos, []string{"pagador-ficticio-003"}).processador
	saldos["pagador-ficticio-001"] = 0 // o processador guarda a própria cópia

	casos := []struct {
		nome      string
		pagador   string
		valor     int64
		resultado domain.Resultado
		motivo    domain.Motivo
	}{
		{"saldo insuficiente", "pagador-ficticio-001", 10_001, domain.ResultadoFalhaTemporaria, domain.MotivoSaldoInsuficiente},
		{"saldo exato", "pagador-ficticio-001", 10_000, domain.ResultadoSucesso, ""},
		{"sem saldo depois de debitar", "pagador-ficticio-001", 1, domain.ResultadoFalhaTemporaria, domain.MotivoSaldoInsuficiente},
		{"conta encerrada, mesmo com saldo", "pagador-ficticio-003", 1, domain.ResultadoRecusaDefinitiva, domain.MotivoContaEncerradaFicticia},
		{"pagador desconhecido não tem saldo", "pagador-ficticio-404", 1, domain.ResultadoFalhaTemporaria, domain.MotivoSaldoInsuficiente},
	}
	transacoes := map[string]bool{}
	for i, caso := range casos {
		resposta, err := p.Processar(context.Background(), solicitacao(chave(i+1), caso.pagador, caso.valor))
		if err != nil || resposta.Resultado != caso.resultado || resposta.Motivo != caso.motivo || resposta.TransacaoID == "" {
			t.Errorf("%s: = %+v, %v", caso.nome, resposta, err)
		}
		transacoes[resposta.TransacaoID] = true
	}
	if len(transacoes) != len(casos) {
		t.Errorf("chaves distintas deveriam gerar transações distintas: %v", transacoes)
	}
	if p.Saldo("pagador-ficticio-001") != 0 || p.Saldo("pagador-ficticio-003") != 50_000 {
		t.Errorf("saldos = %d / %d", p.Saldo("pagador-ficticio-001"), p.Saldo("pagador-ficticio-003"))
	}
	if p.TotalDebitado("consentimento-ficticio-001/2") != 10_000 || p.Chamadas() != len(casos) || p.Execucoes() != len(casos) {
		t.Errorf("debitado %d, %d chamadas, %d execuções", p.TotalDebitado("consentimento-ficticio-001/2"), p.Chamadas(), p.Execucoes())
	}
}

func TestDepositarEIndisponibilidade(t *testing.T) {
	p := novoCenario(t, nil, nil).processador
	p.Depositar("pagador-ficticio-002", 5_000)
	p.SimularIndisponibilidade(2)

	for i := range 2 {
		resposta, _ := p.Processar(context.Background(), solicitacao(chave(i+1), "pagador-ficticio-002", 5_000))
		if resposta.Resultado != domain.ResultadoFalhaTemporaria || resposta.Motivo != domain.MotivoIndisponibilidadeSimulada {
			t.Errorf("durante indisponibilidade = %+v", resposta)
		}
	}
	if p.Saldo("pagador-ficticio-002") != 5_000 {
		t.Errorf("indisponibilidade mexeu no saldo: %d", p.Saldo("pagador-ficticio-002"))
	}
	if resposta, _ := p.Processar(context.Background(), solicitacao(chave(3), "pagador-ficticio-002", 5_000)); resposta.Resultado != domain.ResultadoSucesso {
		t.Errorf("depois da indisponibilidade = %+v", resposta)
	}
}

func TestMesmaChaveDevolveARespostaOriginalSemDebitarDeNovo(t *testing.T) {
	p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000}, nil).processador

	primeira, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))
	if err != nil || primeira.Resultado != domain.ResultadoSucesso {
		t.Fatalf("primeira = %+v, %v", primeira, err)
	}
	for range 3 {
		repetida, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))
		if err != nil || repetida != primeira {
			t.Errorf("repetida = %+v, %v; quer %+v", repetida, err, primeira)
		}
	}

	if p.Saldo("pagador-ficticio-001") != 50_000-12_990 || p.Execucoes() != 1 || p.Chamadas() != 4 {
		t.Errorf("saldo %d, %d execuções, %d chamadas", p.Saldo("pagador-ficticio-001"), p.Execucoes(), p.Chamadas())
	}
}

func TestMesmaChaveComDadosDiferentesEhConflito(t *testing.T) {
	p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000, "pagador-ficticio-002": 50_000}, nil).processador
	original, _ := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))

	casos := map[string]application.Solicitacao{
		"valorCentavos": solicitacao(chave(1), "pagador-ficticio-001", 13_000),
		"pagadorId":     solicitacao(chave(1), "pagador-ficticio-002", 12_990),
	}
	for campo, divergente := range casos {
		_, err := p.Processar(context.Background(), divergente)

		var conflito *idempotencia.ErroConflito
		if !errors.Is(err, idempotencia.ErrConflitoIdempotencia) || !errors.As(err, &conflito) || conflito.Campo != campo || conflito.Chave != chave(1) {
			t.Errorf("%s: erro = %v", campo, err)
		}
	}
	if p.Saldo("pagador-ficticio-001") != 50_000-12_990 || p.Saldo("pagador-ficticio-002") != 50_000 || p.Execucoes() != 1 {
		t.Errorf("conflito executou: saldos %d / %d, %d execuções", p.Saldo("pagador-ficticio-001"), p.Saldo("pagador-ficticio-002"), p.Execucoes())
	}
	if consultada, encontrada, _ := p.Consultar(context.Background(), chave(1)); !encontrada || consultada != original {
		t.Errorf("registro original mudou: %+v", consultada)
	}
}

// A resposta guardada vale para a chave, mesmo que o saldo mude depois: uma
// nova tentativa lógica precisa de chave nova.
func TestMesmaChaveRepeteAFalhaTemporariaOriginal(t *testing.T) {
	p := novoCenario(t, nil, nil).processador
	original, _ := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-002", 12_990))
	p.Depositar("pagador-ficticio-002", 20_000)

	repetida, _ := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-002", 12_990))
	nova, _ := p.Processar(context.Background(), solicitacao(chave(2), "pagador-ficticio-002", 12_990))

	if repetida != original || repetida.Motivo != domain.MotivoSaldoInsuficiente || nova.Resultado != domain.ResultadoSucesso {
		t.Errorf("repetida %+v, nova %+v", repetida, nova)
	}
}

func TestRequisicaoQueNaoChegaNaoExecuta(t *testing.T) {
	p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000}, nil).processador
	p.NaoReceberProximas(1)

	if _, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990)); !errors.Is(err, ErrTimeoutSimulado) {
		t.Fatalf("= %v, quer timeout", err)
	}
	if _, encontrada, err := p.Consultar(context.Background(), chave(1)); encontrada || err != nil || p.Execucoes() != 0 {
		t.Errorf("chave não deveria existir: %v, %v, %d execuções", encontrada, err, p.Execucoes())
	}

	reenvio, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))
	if err != nil || reenvio.Resultado != domain.ResultadoSucesso || p.Saldo("pagador-ficticio-001") != 50_000-12_990 {
		t.Errorf("reenvio = %+v, %v, saldo %d", reenvio, err, p.Saldo("pagador-ficticio-001"))
	}
}

func TestRespostaPerdidaEhRecuperadaPelaMesmaChave(t *testing.T) {
	p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000}, nil).processador
	p.PerderProximasRespostas(1)

	if _, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990)); !errors.Is(err, ErrTimeoutSimulado) {
		t.Fatalf("= %v, quer timeout", err)
	}
	consultada, encontrada, err := p.Consultar(context.Background(), chave(1))
	if err != nil || !encontrada || consultada.Resultado != domain.ResultadoSucesso {
		t.Fatalf("consulta = %+v, %v, %v", consultada, encontrada, err)
	}

	reenvio, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))

	if err != nil || reenvio != consultada || p.Saldo("pagador-ficticio-001") != 50_000-12_990 || p.Execucoes() != 1 {
		t.Errorf("reenvio = %+v, %v; saldo %d, %d execuções", reenvio, err, p.Saldo("pagador-ficticio-001"), p.Execucoes())
	}
}

// Propriedade: requisições simultâneas com a mesma chave executam uma única
// vez; as demais recebem a resposta original ou "em andamento".
func TestRequisicoesConcorrentesComAMesmaChave(t *testing.T) {
	for range 20 {
		p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 1_000_000}, nil).processador
		var grupo sync.WaitGroup
		var mu sync.Mutex
		transacoes := map[string]int{}
		for range 40 {
			grupo.Go(func() {
				resposta, err := p.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					transacoes[resposta.TransacaoID]++
				case !errors.Is(err, idempotencia.ErrRequisicaoEmAndamento):
					t.Errorf("erro inesperado: %v", err)
				}
			})
		}
		grupo.Wait()

		if p.Execucoes() != 1 || len(transacoes) != 1 || p.Saldo("pagador-ficticio-001") != 1_000_000-12_990 {
			t.Fatalf("%d execuções, transações %v, saldo %d", p.Execucoes(), transacoes, p.Saldo("pagador-ficticio-001"))
		}
	}
}

// Risco documentado: depois do TTL, a mesma chave é tratada como nova e o
// débito acontece de novo. O TTL precisa cobrir todo o período de reenvio.
func TestChaveVencidaDebitaDeNovo(t *testing.T) {
	c := novoCenario(t, map[string]int64{"pagador-ficticio-001": 50_000}, nil)
	_, _ = c.processador.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))

	c.agora = c.agora.Add(ttl)
	if _, encontrada, _ := c.processador.Consultar(context.Background(), chave(1)); encontrada {
		t.Error("chave vencida não deveria ser encontrada")
	}
	_, _ = c.processador.Processar(context.Background(), solicitacao(chave(1), "pagador-ficticio-001", 12_990))

	if c.processador.Execucoes() != 2 || c.processador.Saldo("pagador-ficticio-001") != 50_000-2*12_990 {
		t.Errorf("%d execuções, saldo %d", c.processador.Execucoes(), c.processador.Saldo("pagador-ficticio-001"))
	}
}

func TestContextoEncerradoNaoTemResposta(t *testing.T) {
	p := novoCenario(t, map[string]int64{"pagador-ficticio-001": 10_000}, nil).processador
	cancelado, cancelar := context.WithCancel(context.Background())
	cancelar()

	_, err := p.Processar(cancelado, solicitacao(chave(1), "pagador-ficticio-001", 100))
	_, _, errConsulta := p.Consultar(cancelado, chave(1))

	if !errors.Is(err, context.Canceled) || !errors.Is(errConsulta, context.Canceled) || p.Chamadas() != 0 || p.Saldo("pagador-ficticio-001") != 10_000 {
		t.Errorf("= %v / %v, %d chamadas, saldo %d", err, errConsulta, p.Chamadas(), p.Saldo("pagador-ficticio-001"))
	}
}

func TestLancamentosSoDoQueSaiuDaConta(t *testing.T) {
	c := novoCenario(t, map[string]int64{"pagador-ficticio-001": 12_990}, nil)
	p := c.processador
	processar := func(n int) {
		_, _ = p.Processar(context.Background(), solicitacao(chave(n), "pagador-ficticio-001", 12_990))
	}
	p.SimularIndisponibilidade(1)
	processar(1) // indisponível
	p.NaoReceberProximas(1)
	processar(2) // não chegou
	p.PerderProximasRespostas(1)
	processar(2) // debitou, mas a resposta se perdeu
	processar(2) // reenvio: só devolve a resposta original
	processar(3) // sem saldo

	extrato, err := p.Lancamentos(context.Background())
	quer := []conciliacao.Lancamento{{
		TransacaoID:     "transacao-ficticia-2",
		Chave:           chave(2),
		ConsentimentoID: "consentimento-ficticio-001",
		ValorCentavos:   12_990,
		Data:            c.agora,
	}}
	if err != nil || !reflect.DeepEqual(extrato, quer) {
		t.Fatalf("extrato = %+v, %v", extrato, err)
	}

	extrato[0].ValorCentavos = 1
	if denovo, err := p.Lancamentos(context.Background()); err != nil || !reflect.DeepEqual(denovo, quer) {
		t.Errorf("quem chama alterou o extrato: %+v, %v", denovo, err)
	}
	cancelado, cancelar := context.WithCancel(context.Background())
	cancelar()
	if _, err := p.Lancamentos(cancelado); !errors.Is(err, context.Canceled) {
		t.Errorf("contexto encerrado: %v", err)
	}
}
