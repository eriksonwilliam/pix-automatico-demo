package application_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
)

// processadorSorteado responde ao acaso e guarda o instante de cada chamada.
type processadorSorteado struct {
	sorteio   *rand.Rand
	agora     func() time.Time
	instantes []time.Time
	sucessos  int
}

func (p *processadorSorteado) Processar(context.Context, application.Solicitacao) (application.Resposta, error) {
	p.instantes = append(p.instantes, p.agora())
	switch p.sorteio.IntN(5) {
	case 0:
		p.sucessos++
		return application.Resposta{Resultado: domain.ResultadoSucesso}, nil
	case 1:
		return application.Resposta{Resultado: domain.ResultadoRecusaDefinitiva, Motivo: domain.MotivoContaEncerradaFicticia}, nil
	case 2:
		return application.Resposta{}, context.DeadlineExceeded
	}
	return application.Resposta{Resultado: domain.ResultadoFalhaTemporaria, Motivo: domain.MotivoSaldoInsuficiente}, nil
}

// Propriedade: com respostas, política, revogação e relógio sorteados, o
// processador nunca é chamado mais que MaxTentativas vezes, nunca fora da
// janela, nunca antes do intervalo, nunca depois da revogação e nunca depois
// de um estado final; e há no máximo um sucesso.
func TestPropriedade_retentativasRespeitamLimiteJanelaEConsentimento(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(7, 7))
	for rodada := range 300 {
		processador := &processadorSorteado{sorteio: sorteio}
		c := novoCenario(memoria.NovoRepositorio(), processador)
		processador.agora = func() time.Time { return c.agora }
		politica := domain.Politica{MaxTentativas: 1 + sorteio.IntN(5), Intervalo: time.Duration(1+sorteio.IntN(30)) * time.Hour}
		id, consentimentoID := c.prepararDebito(t, pagadorComSaldo, politica)

		var revogadoEm time.Time
		agora := diaUm.Add(-12 * time.Hour)
		for range 20 {
			agora = agora.Add(time.Duration(sorteio.Int64N(int64(12 * time.Hour))))
			c.agora = agora
			if revogadoEm.IsZero() && sorteio.IntN(12) == 0 {
				if _, err := c.consentimentos.Revogar(ctx, consentimentoID); err == nil {
					revogadoEm = agora
				}
			}
			chamadasAntes := len(processador.instantes)
			debito, err := c.debitos.Executar(ctx, id)
			if err == nil && debito.Estado().Final() && len(processador.instantes) > chamadasAntes+1 {
				t.Fatalf("rodada %d: mais de uma chamada numa execução", rodada)
			}
			if err != nil && len(processador.instantes) != chamadasAntes {
				t.Fatalf("rodada %d: execução com erro %v chamou o processador", rodada, err)
			}
		}

		debito, _, _ := c.repositorio.Buscar(ctx, id)
		instantes := processador.instantes
		if len(instantes) > politica.MaxTentativas || processador.sucessos > 1 {
			t.Fatalf("rodada %d: %d chamadas (limite %d), %d sucessos", rodada, len(instantes), politica.MaxTentativas, processador.sucessos)
		}
		for i, instante := range instantes {
			if instante.Before(debito.Abertura()) || !instante.Before(debito.Encerramento()) {
				t.Fatalf("rodada %d: chamada fora da janela em %s", rodada, instante)
			}
			if i > 0 && instante.Sub(instantes[i-1]) < politica.Intervalo {
				t.Fatalf("rodada %d: intervalo desrespeitado: %v", rodada, instantes)
			}
			if !revogadoEm.IsZero() && !instante.Before(revogadoEm) {
				t.Fatalf("rodada %d: chamada em %s depois da revogação em %s", rodada, instante, revogadoEm)
			}
		}
		tentativas := debito.Tentativas()
		bloqueadas := 0
		for _, tentativa := range tentativas {
			if tentativa.Resultado == domain.ResultadoBloqueada {
				bloqueadas++
			}
		}
		if len(tentativas) != len(instantes)+bloqueadas || bloqueadas > 1 {
			t.Fatalf("rodada %d: %d tentativas, %d chamadas, %d bloqueadas", rodada, len(tentativas), len(instantes), bloqueadas)
		}
		if _, err := c.debitos.Executar(ctx, id); debito.Estado().Final() && !errors.Is(err, domain.ErrTransicaoInvalida) {
			t.Fatalf("rodada %d: débito final %s aceitou nova execução: %v", rodada, debito.Estado(), err)
		}
	}
}
