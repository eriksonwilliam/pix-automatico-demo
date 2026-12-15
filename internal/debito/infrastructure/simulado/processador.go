// Package simulado imita uma instituição que debita contas fictícias, com
// idempotência por chave. Não há saldo, conta ou movimentação real.
package simulado

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	idempotencia "github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/idempotencia/infrastructure/memoria"
)

// ErrTimeoutSimulado é o que quem chama vê quando a requisição ou a resposta
// se perde no caminho.
var ErrTimeoutSimulado = errors.New("timeout simulado: sem resposta do processador")

type Processador struct {
	armazem *memoria.Armazem[application.Resposta]
	novoID  func() string

	mu                sync.Mutex
	saldos            map[string]int64
	contasEncerradas  map[string]bool
	indisponibilidade int
	naoReceber        int
	perderResposta    int
	debitadoPorDebito map[string]int64
	chamadas          int
	execucoes         int
}

// NovoProcessador recebe saldos fictícios por pagador, pagadores com conta
// encerrada, o armazém de chaves de idempotência e o gerador de IDs de
// transação.
func NovoProcessador(saldos map[string]int64, contasEncerradas []string, armazem *memoria.Armazem[application.Resposta], novoID func() string) *Processador {
	p := &Processador{
		armazem:           armazem,
		novoID:            novoID,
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

// SimularIndisponibilidade faz as próximas n execuções responderem com
// falha temporária, sem tocar no saldo.
func (p *Processador) SimularIndisponibilidade(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.indisponibilidade = n
}

// NaoReceberProximas faz as próximas n requisições se perderem antes de
// chegar: nada é executado nem registrado, e quem chama recebe timeout.
func (p *Processador) NaoReceberProximas(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.naoReceber = n
}

// PerderProximasRespostas faz as próximas n execuções acontecerem de verdade
// (saldo debitado, chave registrada) mas a resposta se perder: quem chama
// recebe timeout.
func (p *Processador) PerderProximasRespostas(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.perderResposta = n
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

// Chamadas conta requisições recebidas; Execucoes, as que foram de fato
// executadas (sem contar reuso da resposta original).
func (p *Processador) Chamadas() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.chamadas
}

func (p *Processador) Execucoes() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.execucoes
}

func impressao(solicitacao application.Solicitacao) idempotencia.Impressao {
	return idempotencia.Impressao{
		"debitoId":        solicitacao.DebitoID,
		"consentimentoId": solicitacao.ConsentimentoID,
		"pagadorId":       solicitacao.PagadorID,
		"recebedorId":     solicitacao.RecebedorID,
		"valorCentavos":   strconv.FormatInt(solicitacao.ValorCentavos, 10),
	}
}

// Processar executa no máximo uma vez por chave. Repetir a chave com os
// mesmos dados devolve a resposta original; com dados diferentes devolve
// idempotencia.ErroConflito; durante a execução devolve
// idempotencia.ErrRequisicaoEmAndamento. Contexto encerrado é timeout.
func (p *Processador) Processar(ctx context.Context, solicitacao application.Solicitacao) (application.Resposta, error) {
	if err := ctx.Err(); err != nil {
		return application.Resposta{}, err
	}
	if !p.receber() {
		return application.Resposta{}, ErrTimeoutSimulado
	}
	original, reusada, err := p.armazem.Reservar(solicitacao.Chave, impressao(solicitacao))
	if err != nil {
		return application.Resposta{}, err
	}
	if reusada {
		return original, nil
	}
	resposta := p.executar(solicitacao)
	p.armazem.Concluir(solicitacao.Chave, resposta)
	if p.perder() {
		return application.Resposta{}, ErrTimeoutSimulado
	}
	return resposta, nil
}

// Consultar devolve o que foi registrado para a chave, sem executar.
func (p *Processador) Consultar(ctx context.Context, chave string) (application.Resposta, bool, error) {
	if err := ctx.Err(); err != nil {
		return application.Resposta{}, false, err
	}
	return p.armazem.Consultar(chave)
}

// receber conta a requisição e diz se ela chegou.
func (p *Processador) receber() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chamadas++
	if p.naoReceber > 0 {
		p.naoReceber--
		return false
	}
	return true
}

// perder diz se a resposta desta execução se perde no caminho de volta.
func (p *Processador) perder() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.perderResposta > 0 {
		p.perderResposta--
		return true
	}
	return false
}

func (p *Processador) executar(solicitacao application.Solicitacao) application.Resposta {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.execucoes++
	transacao := p.novoID()
	switch {
	case p.indisponibilidade > 0:
		p.indisponibilidade--
		return application.Resposta{Resultado: domain.ResultadoFalhaTemporaria, Motivo: domain.MotivoIndisponibilidadeSimulada, TransacaoID: transacao}
	case p.contasEncerradas[solicitacao.PagadorID]:
		return application.Resposta{Resultado: domain.ResultadoRecusaDefinitiva, Motivo: domain.MotivoContaEncerradaFicticia, TransacaoID: transacao}
	case p.saldos[solicitacao.PagadorID] < solicitacao.ValorCentavos:
		return application.Resposta{Resultado: domain.ResultadoFalhaTemporaria, Motivo: domain.MotivoSaldoInsuficiente, TransacaoID: transacao}
	}
	p.saldos[solicitacao.PagadorID] -= solicitacao.ValorCentavos
	p.debitadoPorDebito[solicitacao.DebitoID] += solicitacao.ValorCentavos
	return application.Resposta{Resultado: domain.ResultadoSucesso, TransacaoID: transacao}
}
