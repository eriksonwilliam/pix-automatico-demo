package application_test

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
)

// repositorioInstavel falha ao gravar quando falhar está ligado.
type repositorioInstavel struct {
	application.Repositorio
	falhar func() bool
}

func (r *repositorioInstavel) Atualizar(ctx context.Context, debito *domain.Debito, versao int) error {
	if r.falhar() {
		return errGravacaoFicticia
	}
	return r.Repositorio.Atualizar(ctx, debito, versao)
}

var errGravacaoFicticia = errors.New("falha fictícia de gravação")

// Propriedade: com política, saldo, revogação, respostas perdidas,
// requisições que não chegam, indisponibilidade e falhas de gravação
// sorteados, cada cobrança é
// debitada no máximo uma vez; o processador executa no máximo uma vez por
// tentativa lógica, nunca depois da revogação; e, resolvido o fim da janela,
// o débito está CONCLUIDO se e somente se o valor saiu da conta fictícia.
func TestPropriedade_cadaCobrancaEhDebitadaNoMaximoUmaVez(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(8, 8))
	tentativasAbertas := 0
	for rodada := range 300 {
		processador := novoSimulado(t, map[string]int64{pagadorComSaldo: sorteio.Int64N(2 * valorPrevisto)}, nil)
		instavel := true
		repositorio := &repositorioInstavel{Repositorio: memoria.NovoRepositorio(), falhar: func() bool { return instavel && sorteio.IntN(5) == 0 }}
		c := novoCenario(repositorio, processador)
		politica := domain.Politica{MaxTentativas: 1 + sorteio.IntN(5), Intervalo: time.Duration(1+sorteio.IntN(30)) * time.Hour}
		id, consentimentoID := c.prepararDebito(t, pagadorComSaldo, politica)

		revogado := false
		agora := diaUm.Add(-12 * time.Hour)
		for range 20 {
			agora = agora.Add(time.Duration(sorteio.Int64N(int64(8 * time.Hour))))
			c.agora = agora
			switch sorteio.IntN(8) {
			case 0:
				processador.PerderProximasRespostas(1)
			case 1:
				processador.NaoReceberProximas(1)
			case 2:
				processador.SimularIndisponibilidade(1)
			case 3:
				processador.Depositar(pagadorComSaldo, valorPrevisto)
			case 4:
				if !revogado {
					_, err := c.consentimentos.Revogar(ctx, consentimentoID)
					revogado = err == nil
				}
			}
			execucoesAntes := processador.Execucoes()
			_, _ = c.debitos.Executar(ctx, id)
			if debito, _, _ := repositorio.Buscar(ctx, id); debito.Estado() == domain.EstadoProcessando && !debito.Indeterminado() {
				tentativasAbertas++
			}
			if revogado && processador.Execucoes() != execucoesAntes {
				t.Fatalf("rodada %d: processador executou depois da revogação", rodada)
			}
			if debitado := processador.TotalDebitado(id); debitado != 0 && debitado != valorPrevisto {
				t.Fatalf("rodada %d: debitado %d, valor %d", rodada, debitado, valorPrevisto)
			}
		}

		instavel = false
		c.agora = aposJanela
		if agora.After(aposJanela) {
			c.agora = agora
		}
		c.agora = c.agora.Add(prazoResposta)
		if _, err := c.debitos.Executar(ctx, id); err != nil && !errors.Is(err, domain.ErrTransicaoInvalida) {
			t.Fatalf("rodada %d: resolução depois da janela: %v", rodada, err)
		}
		debito, _, _ := c.repositorio.Buscar(ctx, id)
		contexto := fmt.Sprintf("rodada %d: %s %s, debitado %d", rodada, debito.Estado(), resultados(debito), processador.TotalDebitado(id))
		if !debito.Estado().Final() {
			t.Fatalf("%s: deveria estar resolvido depois da janela", contexto)
		}
		if (debito.Estado() == domain.EstadoConcluido) != (processador.TotalDebitado(id) == valorPrevisto) {
			t.Fatalf("%s: estado e saldo divergem", contexto)
		}
		tentativas := debito.Tentativas()
		if processador.Execucoes() > len(tentativas) || len(tentativas) > politica.MaxTentativas {
			t.Fatalf("%s: %d execuções para %d tentativas (limite %d)", contexto, processador.Execucoes(), len(tentativas), politica.MaxTentativas)
		}
		for i, tentativa := range tentativas {
			if tentativa.Chave != fmt.Sprintf("%s:2027-02-28:%d", consentimentoID, i+1) {
				t.Fatalf("%s: chave da tentativa %d = %q", contexto, i+1, tentativa.Chave)
			}
		}
	}
	if tentativasAbertas == 0 {
		t.Error("nenhuma rodada deixou tentativa sem resultado registrado")
	}
}
