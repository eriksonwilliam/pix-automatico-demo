package simulado

import (
	"context"
	"errors"
	"testing"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

func solicitacao(pagadorID string, valor int64) application.Solicitacao {
	return application.Solicitacao{
		DebitoID:        "consentimento-ficticio-001/2",
		ConsentimentoID: "consentimento-ficticio-001",
		PagadorID:       pagadorID,
		RecebedorID:     "recebedor-ficticio-academia",
		ValorCentavos:   valor,
		Tentativa:       1,
	}
}

func TestProcessar(t *testing.T) {
	saldos := map[string]int64{"pagador-ficticio-001": 10_000, "pagador-ficticio-003": 50_000}
	p := NovoProcessador(saldos, []string{"pagador-ficticio-003"})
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
	for _, caso := range casos {
		resposta, err := p.Processar(context.Background(), solicitacao(caso.pagador, caso.valor))
		if err != nil || resposta.Resultado != caso.resultado || resposta.Motivo != caso.motivo {
			t.Errorf("%s: = %+v, %v", caso.nome, resposta, err)
		}
	}
	if p.Saldo("pagador-ficticio-001") != 0 || p.Saldo("pagador-ficticio-003") != 50_000 {
		t.Errorf("saldos = %d / %d", p.Saldo("pagador-ficticio-001"), p.Saldo("pagador-ficticio-003"))
	}
	if p.TotalDebitado("consentimento-ficticio-001/2") != 10_000 || p.Chamadas() != len(casos) {
		t.Errorf("debitado %d, %d chamadas", p.TotalDebitado("consentimento-ficticio-001/2"), p.Chamadas())
	}
}

func TestDepositarEIndisponibilidade(t *testing.T) {
	p := NovoProcessador(nil, nil)
	p.Depositar("pagador-ficticio-002", 5_000)
	p.SimularIndisponibilidade(2)

	for range 2 {
		resposta, _ := p.Processar(context.Background(), solicitacao("pagador-ficticio-002", 5_000))
		if resposta.Resultado != domain.ResultadoFalhaTemporaria || resposta.Motivo != domain.MotivoIndisponibilidadeSimulada {
			t.Errorf("durante indisponibilidade = %+v", resposta)
		}
	}
	if p.Saldo("pagador-ficticio-002") != 5_000 {
		t.Errorf("indisponibilidade mexeu no saldo: %d", p.Saldo("pagador-ficticio-002"))
	}
	if resposta, _ := p.Processar(context.Background(), solicitacao("pagador-ficticio-002", 5_000)); resposta.Resultado != domain.ResultadoSucesso {
		t.Errorf("depois da indisponibilidade = %+v", resposta)
	}
}

func TestContextoEncerradoNaoTemResposta(t *testing.T) {
	p := NovoProcessador(map[string]int64{"pagador-ficticio-001": 10_000}, nil)
	cancelado, cancelar := context.WithCancel(context.Background())
	cancelar()

	_, err := p.Processar(cancelado, solicitacao("pagador-ficticio-001", 100))

	if !errors.Is(err, context.Canceled) || p.Chamadas() != 0 || p.Saldo("pagador-ficticio-001") != 10_000 {
		t.Errorf("= %v, %d chamadas, saldo %d", err, p.Chamadas(), p.Saldo("pagador-ficticio-001"))
	}
}
