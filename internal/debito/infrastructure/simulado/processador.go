// Package simulado imita uma instituição que debita contas fictícias. Não
// há saldo, conta ou movimentação real.
package simulado

import (
	"context"
	"sync"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

type Processador struct {
	mu                sync.Mutex
	saldos            map[string]int64
	contasEncerradas  map[string]bool
	indisponibilidade int
	debitadoPorDebito map[string]int64
	chamadas          int
}

// NovoProcessador recebe saldos fictícios por pagador e pagadores com conta
// encerrada.
func NovoProcessador(saldos map[string]int64, contasEncerradas []string) *Processador {
	p := &Processador{
		saldos:            map[string]int64{},
		contasEncerradas:  map[string]bool{},
		debitadoPorDebito: map[string]int64{},
	}
	for pagador, saldo := range saldos {
		p.saldos[pagador] = saldo
	}
	for _, pagador := range contasEncerradas {
		p.contasEncerradas[pagador] = true
	}
	return p
}

// Depositar simula dinheiro que chega à conta fictícia entre tentativas.
func (p *Processador) Depositar(pagadorID string, valorCentavos int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saldos[pagadorID] += valorCentavos
}

// SimularIndisponibilidade faz as próximas n chamadas responderem com falha
// temporária, sem tocar no saldo.
func (p *Processador) SimularIndisponibilidade(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.indisponibilidade = n
}

func (p *Processador) Saldo(pagadorID string) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.saldos[pagadorID]
}

// TotalDebitado soma o que já saiu das contas fictícias para um débito.
func (p *Processador) TotalDebitado(debitoID string) int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.debitadoPorDebito[debitoID]
}

func (p *Processador) Chamadas() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.chamadas
}

// Processar devolve erro quando o contexto já terminou, que é como um timeout
// aparece para quem chama: sem resposta, resultado indeterminado.
func (p *Processador) Processar(ctx context.Context, solicitacao application.Solicitacao) (application.Resposta, error) {
	if err := ctx.Err(); err != nil {
		return application.Resposta{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chamadas++
	switch {
	case p.indisponibilidade > 0:
		p.indisponibilidade--
		return application.Resposta{Resultado: domain.ResultadoFalhaTemporaria, Motivo: domain.MotivoIndisponibilidadeSimulada}, nil
	case p.contasEncerradas[solicitacao.PagadorID]:
		return application.Resposta{Resultado: domain.ResultadoRecusaDefinitiva, Motivo: domain.MotivoContaEncerradaFicticia}, nil
	case p.saldos[solicitacao.PagadorID] < solicitacao.ValorCentavos:
		return application.Resposta{Resultado: domain.ResultadoFalhaTemporaria, Motivo: domain.MotivoSaldoInsuficiente}, nil
	}
	p.saldos[solicitacao.PagadorID] -= solicitacao.ValorCentavos
	p.debitadoPorDebito[solicitacao.DebitoID] += solicitacao.ValorCentavos
	return application.Resposta{Resultado: domain.ResultadoSucesso}, nil
}
