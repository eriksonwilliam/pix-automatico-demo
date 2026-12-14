// Package memoria implementa o repositório de consentimentos em memória,
// suficiente para a demo e para os testes.
package memoria

import (
	"context"
	"sync"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

type Repositorio struct {
	mu    sync.Mutex
	itens map[string]*domain.Consentimento
}

func NovoRepositorio() *Repositorio {
	return &Repositorio{itens: map[string]*domain.Consentimento{}}
}

// Salvar guarda uma cópia: alterar o objeto depois de salvo não deve mudar o
// que está persistido, como aconteceria com um banco de verdade.
func (r *Repositorio) Salvar(ctx context.Context, consentimento *domain.Consentimento) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.itens[consentimento.ID()] = consentimento.Clonar()
	return nil
}

func (r *Repositorio) Buscar(ctx context.Context, id string) (*domain.Consentimento, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	consentimento, existe := r.itens[id]
	if !existe {
		return nil, domain.ErrConsentimentoNaoEncontrado
	}
	return consentimento.Clonar(), nil
}
