package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/memoria"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/infrastructure/simulado"
)

func TestPrazoDeRespostaObrigatorio(t *testing.T) {
	for _, prazo := range []time.Duration{0, -time.Second} {
		servico, err := application.NovoServico(nil, nil, nil, prazo, nil)
		var erroValidacao *consentimento.ErroValidacao
		if servico != nil || !errors.As(err, &erroValidacao) || erroValidacao.Campo != "prazoResposta" {
			t.Errorf("prazo %s: = %v, %v; quer *ErroValidacao em prazoResposta", prazo, servico, err)
		}
	}
}

// processadorComGancho roda código imediatamente antes ou depois de o
// processador simulado receber a primeira requisição.
type processadorComGancho struct {
	*simulado.Processador
	antes, depois func()
}

func (p *processadorComGancho) Processar(ctx context.Context, solicitacao application.Solicitacao) (application.Resposta, error) {
	antes, depois := p.antes, p.depois
	p.antes, p.depois = nil, nil
	if antes != nil {
		antes()
	}
	resposta, err := p.Processador.Processar(ctx, solicitacao)
	if depois != nil {
		depois()
	}
	return resposta, err
}

// abandonar deixa um débito com a tentativa aberta, sem resultado. Com
// debitou, o valor saiu da conta e só a gravação do resultado falhou; sem
// ele, a execução parou entre gravar PROCESSANDO e chamar o processador.
func abandonar(t *testing.T, debitou bool) (*cenario, *simulado.Processador, *repositorioEspiao, string, string) {
	t.Helper()
	processador := contasFicticias(t)
	repositorio := &repositorioEspiao{Repositorio: memoria.NovoRepositorio()}
	var c *cenario
	var id, consentimentoID string
	if debitou {
		falha := errors.New("falha simulada de persistência")
		gancho := &processadorComGancho{Processador: processador, depois: func() { repositorio.erroAtualizar = falha }}
		c = novoCenario(repositorio, gancho)
		id, consentimentoID = c.prepararDebito(t, pagadorComSaldo, politicaDia)
		c.agora = diaUm
		if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, falha) {
			t.Fatalf("Executar = %v, quer falha simulada", err)
		}
		repositorio.erroAtualizar = nil
	} else {
		c = novoCenario(repositorio, processador)
		id, consentimentoID = c.prepararDebito(t, pagadorComSaldo, politicaDia)
		debito, versao, err := repositorio.Buscar(ctx, id)
		if err != nil {
			t.Fatalf("Buscar: %v", err)
		}
		if err := debito.IniciarTentativa(diaUm); err != nil {
			t.Fatalf("IniciarTentativa: %v", err)
		}
		if err := repositorio.Atualizar(ctx, debito, versao); err != nil {
			t.Fatalf("Atualizar: %v", err)
		}
	}
	debito, _, err := repositorio.Buscar(ctx, id)
	if err != nil || debito.Estado() != domain.EstadoProcessando || debito.Tentativas()[0].Concluida() {
		t.Fatalf("deveria ter tentativa aberta: %s, %s, %v", debito.Estado(), resultados(debito), err)
	}
	return c, processador, repositorio, id, consentimentoID
}

func TestTentativaAbandonadaChegaAEstadoFinal(t *testing.T) {
	casos := []struct {
		nome       string
		debitou    bool
		em         time.Time
		estado     domain.Estado
		tentativas string
		debitado   int64
		chamadas   int
	}{
		{"debitou, reenvio no prazo exato", true, diaUm.Add(prazoResposta), domain.EstadoConcluido, "1:SUCESSO/", valorPrevisto, 2},
		{"debitou, consulta depois da janela", true, aposJanela, domain.EstadoConcluido, "1:SUCESSO/", valorPrevisto, 1},
		{"não chamou, reenvio executa uma vez", false, diaUm.Add(prazoResposta), domain.EstadoConcluido, "1:SUCESSO/", valorPrevisto, 1},
		{"não chamou, consulta depois da janela expira", false, aposJanela, domain.EstadoExpirado,
			"1:NAO_RECEBIDO_PELO_PROCESSADOR/CHAVE_NAO_ENCONTRADA", 0, 0},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			c, processador, _, id, _ := abandonar(t, caso.debitou)

			c.executarEm(t, caso.em, id)

			debito, _, _ := c.repositorio.Buscar(ctx, id)
			if debito.Estado() != caso.estado || resultados(debito) != caso.tentativas {
				t.Errorf("estado %s, tentativas %s", debito.Estado(), resultados(debito))
			}
			if processador.TotalDebitado(id) != caso.debitado || processador.Chamadas() != caso.chamadas || processador.Saldo(pagadorComSaldo) != 50_000-caso.debitado {
				t.Errorf("debitado %d, %d chamadas, saldo %d", processador.TotalDebitado(id), processador.Chamadas(), processador.Saldo(pagadorComSaldo))
			}
		})
	}
}

func TestTentativaEmAndamentoNaoEhTocadaAntesDoPrazo(t *testing.T) {
	ultimoInstante := aposJanela.Add(-time.Nanosecond)
	for nome, inicio := range map[string]time.Time{"dentro da janela": diaUm, "janela encerra durante a chamada": ultimoInstante} {
		t.Run(nome, func(t *testing.T) {
			processador := &processadorRoteirizado{}
			c := novoCenario(memoria.NovoRepositorio(), processador)
			id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
			debito, versao, _ := c.repositorio.Buscar(ctx, id)
			if err := debito.IniciarTentativa(inicio); err != nil {
				t.Fatalf("IniciarTentativa: %v", err)
			}
			if err := c.repositorio.Atualizar(ctx, debito, versao); err != nil {
				t.Fatalf("Atualizar: %v", err)
			}

			c.agora = inicio.Add(prazoResposta - time.Nanosecond)
			if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrTentativaEmAndamento) {
				t.Errorf("= %v, quer ErrTentativaEmAndamento", err)
			}
			if len(processador.chamadas) != 0 || len(processador.consultas) != 0 {
				t.Errorf("%d chamadas e %d consultas antes do prazo", len(processador.chamadas), len(processador.consultas))
			}
			if _, versaoFinal, _ := c.repositorio.Buscar(ctx, id); versaoFinal != versao+1 {
				t.Errorf("débito regravado: versão %d", versaoFinal)
			}
		})
	}
}

// A execução original demora mais que o prazo e outra a retoma. A original
// perde a gravação, e o valor sai da conta uma vez, quem quer que o
// processador receba primeiro.
func TestExecucaoOriginalAtrasadaPerdeAGravacao(t *testing.T) {
	for _, retomaAntes := range []bool{true, false} {
		processador := contasFicticias(t)
		gancho := &processadorComGancho{Processador: processador}
		c := novoCenario(memoria.NovoRepositorio(), gancho)
		id, _ := c.prepararDebito(t, pagadorComSaldo, politicaDia)
		retomar := func() { c.executarEm(t, diaUm.Add(prazoResposta), id) }
		if retomaAntes {
			gancho.antes = retomar
		} else {
			gancho.depois = retomar
		}

		c.agora = diaUm
		if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrConflitoDeVersao) {
			t.Errorf("original = %v, quer ErrConflitoDeVersao", err)
		}
		debito, _, _ := c.repositorio.Buscar(ctx, id)
		if debito.Estado() != domain.EstadoConcluido || debito.Tentativas()[0].Reenvios != 1 {
			t.Errorf("persistido: %s, %+v", debito.Estado(), debito.Tentativas())
		}
		if processador.Execucoes() != 1 || processador.TotalDebitado(id) != valorPrevisto {
			t.Errorf("%d execuções, debitado %d", processador.Execucoes(), processador.TotalDebitado(id))
		}
	}
}

func TestFalhaRepetidaNaRetomadaContinuaRecuperavel(t *testing.T) {
	c, processador, repositorio, id, _ := abandonar(t, true)
	falha := errors.New("falha simulada de persistência")

	// Falha ao gravar a retomada: nada é reenviado.
	repositorio.erroAtualizar = falha
	c.agora = diaUm.Add(prazoResposta)
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, falha) || processador.Chamadas() != 1 {
		t.Fatalf("= %v com %d chamadas", err, processador.Chamadas())
	}
	repositorio.erroAtualizar = nil

	// O reenvio é gravado, mas a execução para antes do resultado.
	debito, versao, _ := repositorio.Buscar(ctx, id)
	reenvio := diaUm.Add(2 * prazoResposta)
	debito.AssumirAbandono(reenvio, prazoResposta)
	if err := debito.RetomarTentativa(reenvio); err != nil {
		t.Fatalf("RetomarTentativa: %v", err)
	}
	if err := repositorio.Atualizar(ctx, debito, versao); err != nil {
		t.Fatalf("Atualizar: %v", err)
	}

	c.agora = reenvio.Add(prazoResposta - time.Nanosecond)
	if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, domain.ErrTentativaEmAndamento) {
		t.Errorf("o reenvio deveria contar prazo novo: %v", err)
	}
	final := c.executarEm(t, reenvio.Add(prazoResposta), id)
	if final.Estado() != domain.EstadoConcluido || final.Tentativas()[0].Reenvios != 2 || processador.Execucoes() != 1 {
		t.Errorf("%s, %+v, %d execuções", final.Estado(), final.Tentativas(), processador.Execucoes())
	}
}

func TestAbandonadaComConsentimentoRevogadoSoConsulta(t *testing.T) {
	for debitou, estado := range map[bool]domain.Estado{true: domain.EstadoConcluido, false: domain.EstadoExpirado} {
		c, processador, _, id, consentimentoID := abandonar(t, debitou)
		chamadas := processador.Chamadas()
		c.agora = diaUm.Add(time.Hour)
		if _, err := c.consentimentos.Revogar(ctx, consentimentoID); err != nil {
			t.Fatalf("Revogar: %v", err)
		}

		if _, err := c.debitos.Executar(ctx, id); !errors.Is(err, consentimento.ErrConsentimentoRevogado) {
			t.Errorf("= %v, quer ErrConsentimentoRevogado", err)
		}
		debito := c.executarEm(t, aposJanela, id)

		if debito.Estado() != estado || processador.Chamadas() != chamadas {
			t.Errorf("debitou=%v: estado %s, %d chamadas, quer %s e %d", debitou, debito.Estado(), processador.Chamadas(), estado, chamadas)
		}
	}
}
