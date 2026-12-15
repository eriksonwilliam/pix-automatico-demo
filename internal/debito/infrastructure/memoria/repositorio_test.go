package memoria

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

var instante = time.Date(2027, 3, 2, 9, 0, 0, 0, time.UTC)

func novoDebito(t *testing.T) *domain.Debito {
	t.Helper()
	d, err := domain.Novo(domain.DadosDebito{
		ID:              "consentimento-ficticio-001/2",
		ConsentimentoID: "consentimento-ficticio-001",
		Competencia:     instante.AddDate(0, 0, -2),
		ValorCentavos:   12_990,
		JanelaInicio:    instante,
		JanelaFim:       instante.AddDate(0, 0, 2),
		Politica:        domain.Politica{MaxTentativas: 3, Intervalo: time.Hour},
	}, instante.AddDate(0, 0, -10))
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	return d
}

func TestInserirBuscarEAtualizarComVersao(t *testing.T) {
	repositorio := NovoRepositorio()
	d := novoDebito(t)
	if err := repositorio.Inserir(context.Background(), d); err != nil {
		t.Fatalf("Inserir: %v", err)
	}

	lido, versao, err := repositorio.Buscar(context.Background(), d.ID())
	if err != nil || versao != 1 || lido.Estado() != domain.EstadoAgendado {
		t.Fatalf("Buscar = %v, %d, %v", lido, versao, err)
	}
	if err := lido.IniciarTentativa(instante); err != nil {
		t.Fatalf("IniciarTentativa: %v", err)
	}
	if err := repositorio.Atualizar(context.Background(), lido, versao); err != nil {
		t.Fatalf("Atualizar: %v", err)
	}

	atual, versao, _ := repositorio.Buscar(context.Background(), d.ID())
	if versao != 2 || atual.Estado() != domain.EstadoProcessando {
		t.Errorf("após atualizar: versão %d, estado %s", versao, atual.Estado())
	}
}

func TestInserirDuplicadoERecusado(t *testing.T) {
	repositorio := NovoRepositorio()
	if err := repositorio.Inserir(context.Background(), novoDebito(t)); err != nil {
		t.Fatalf("Inserir: %v", err)
	}

	if err := repositorio.Inserir(context.Background(), novoDebito(t)); !errors.Is(err, domain.ErrDebitoJaAgendado) {
		t.Errorf("= %v, quer ErrDebitoJaAgendado", err)
	}
}

func TestAtualizarComVersaoAntigaERecusado(t *testing.T) {
	repositorio := NovoRepositorio()
	d := novoDebito(t)
	_ = repositorio.Inserir(context.Background(), d)
	primeiro, versao, _ := repositorio.Buscar(context.Background(), d.ID())
	segundo, _, _ := repositorio.Buscar(context.Background(), d.ID())
	_ = primeiro.IniciarTentativa(instante)
	_ = segundo.IniciarTentativa(instante)

	if err := repositorio.Atualizar(context.Background(), primeiro, versao); err != nil {
		t.Fatalf("primeiro Atualizar: %v", err)
	}
	if err := repositorio.Atualizar(context.Background(), segundo, versao); !errors.Is(err, domain.ErrConflitoDeVersao) {
		t.Errorf("segundo Atualizar = %v, quer ErrConflitoDeVersao", err)
	}
}

func TestCopiasIsolamOPersistido(t *testing.T) {
	repositorio := NovoRepositorio()
	d := novoDebito(t)
	_ = repositorio.Inserir(context.Background(), d)

	_ = d.IniciarTentativa(instante)
	lido, _, _ := repositorio.Buscar(context.Background(), d.ID())
	_ = lido.IniciarTentativa(instante)

	persistido, _, _ := repositorio.Buscar(context.Background(), d.ID())
	if persistido.Estado() != domain.EstadoAgendado {
		t.Errorf("estado persistido = %s, quer AGENDADO", persistido.Estado())
	}
}

func TestInexistenteEContextoCancelado(t *testing.T) {
	repositorio := NovoRepositorio()
	d := novoDebito(t)
	if _, _, err := repositorio.Buscar(context.Background(), d.ID()); !errors.Is(err, domain.ErrDebitoNaoEncontrado) {
		t.Errorf("Buscar = %v", err)
	}
	if err := repositorio.Atualizar(context.Background(), d, 1); !errors.Is(err, domain.ErrDebitoNaoEncontrado) {
		t.Errorf("Atualizar = %v", err)
	}

	cancelado, cancelar := context.WithCancel(context.Background())
	cancelar()
	if err := repositorio.Inserir(cancelado, d); !errors.Is(err, context.Canceled) {
		t.Errorf("Inserir = %v", err)
	}
	if _, _, err := repositorio.Buscar(cancelado, d.ID()); !errors.Is(err, context.Canceled) {
		t.Errorf("Buscar = %v", err)
	}
	if err := repositorio.Atualizar(cancelado, d, 1); !errors.Is(err, context.Canceled) {
		t.Errorf("Atualizar = %v", err)
	}
}

// Propriedade: de N atualizações concorrentes sobre a mesma versão, só uma passa.
func TestAtualizacoesConcorrentesNaMesmaVersao(t *testing.T) {
	repositorio := NovoRepositorio()
	d := novoDebito(t)
	_ = repositorio.Inserir(context.Background(), d)

	const concorrentes = 30
	leituras := make([]*domain.Debito, concorrentes)
	for i := range leituras {
		leituras[i], _, _ = repositorio.Buscar(context.Background(), d.ID())
		_ = leituras[i].IniciarTentativa(instante)
	}
	var grupo sync.WaitGroup
	var mu sync.Mutex
	aceitas := 0
	for _, leitura := range leituras {
		grupo.Go(func() {
			if repositorio.Atualizar(context.Background(), leitura, 1) == nil {
				mu.Lock()
				aceitas++
				mu.Unlock()
			}
		})
	}
	grupo.Wait()

	if aceitas != 1 {
		t.Errorf("%d atualizações aceitas, quer 1", aceitas)
	}
}
