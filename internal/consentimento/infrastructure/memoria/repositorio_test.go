package memoria

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

var criadoEm = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func novoConsentimento(t *testing.T, id string) *domain.Consentimento {
	t.Helper()
	c, err := domain.Novo(domain.DadosConsentimento{
		ID:                  id,
		PagadorID:           "pagador-ficticio-001",
		RecebedorID:         "recebedor-ficticio-001",
		ValorMaximoCentavos: 9_990,
		Periodicidade:       domain.PeriodicidadeMensal,
		Vigencia: domain.Vigencia{
			Inicio: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC),
			Fim:    time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC),
		},
	}, criadoEm)
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	return c
}

func TestSalvarEBuscar(t *testing.T) {
	repositorio := NovoRepositorio()
	c := novoConsentimento(t, "consentimento-ficticio-001")

	if err := repositorio.Salvar(context.Background(), c); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	lido, err := repositorio.Buscar(context.Background(), c.ID())

	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	if lido.ID() != c.ID() || lido.Estado() != domain.EstadoPendente || len(lido.Trilha()) != 1 {
		t.Errorf("lido = %s %s %+v", lido.ID(), lido.Estado(), lido.Trilha())
	}
}

func TestPersistidoNaoMudaSemNovoSalvar(t *testing.T) {
	repositorio := NovoRepositorio()
	c := novoConsentimento(t, "consentimento-ficticio-001")
	if err := repositorio.Salvar(context.Background(), c); err != nil {
		t.Fatalf("Salvar: %v", err)
	}

	if err := c.Confirmar(criadoEm); err != nil {
		t.Fatalf("Confirmar original: %v", err)
	}
	lido, _ := repositorio.Buscar(context.Background(), c.ID())
	if err := lido.Revogar(criadoEm); err != nil {
		t.Fatalf("Revogar lido: %v", err)
	}

	persistido, _ := repositorio.Buscar(context.Background(), c.ID())
	if persistido.Estado() != domain.EstadoPendente {
		t.Errorf("estado persistido = %s, quer PENDENTE", persistido.Estado())
	}
}

func TestBuscarInexistente(t *testing.T) {
	_, err := NovoRepositorio().Buscar(context.Background(), "consentimento-ficticio-inexistente")

	if !errors.Is(err, domain.ErrConsentimentoNaoEncontrado) {
		t.Errorf("erro = %v, quer ErrConsentimentoNaoEncontrado", err)
	}
}

func TestContextoCancelado(t *testing.T) {
	repositorio := NovoRepositorio()
	ctx, cancelar := context.WithCancel(context.Background())
	cancelar()

	if err := repositorio.Salvar(ctx, novoConsentimento(t, "consentimento-ficticio-001")); !errors.Is(err, context.Canceled) {
		t.Errorf("Salvar = %v, quer context.Canceled", err)
	}
	if _, err := repositorio.Buscar(ctx, "consentimento-ficticio-001"); !errors.Is(err, context.Canceled) {
		t.Errorf("Buscar = %v, quer context.Canceled", err)
	}
}

func TestAcessoConcorrente(t *testing.T) {
	repositorio := NovoRepositorio()
	consentimentos := make([]*domain.Consentimento, 50)
	for i := range consentimentos {
		consentimentos[i] = novoConsentimento(t, fmt.Sprintf("consentimento-ficticio-%03d", i))
	}
	var grupo sync.WaitGroup
	for _, c := range consentimentos {
		grupo.Go(func() {
			id := c.ID()
			if err := repositorio.Salvar(context.Background(), c); err != nil {
				t.Errorf("Salvar %s: %v", id, err)
			}
			if _, err := repositorio.Buscar(context.Background(), id); err != nil {
				t.Errorf("Buscar %s: %v", id, err)
			}
		})
	}
	grupo.Wait()
}
