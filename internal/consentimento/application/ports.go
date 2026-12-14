package application

import (
	"context"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

// Repositorio persiste consentimentos. Buscar devolve
// domain.ErrConsentimentoNaoEncontrado quando o ID não existe.
type Repositorio interface {
	Salvar(ctx context.Context, consentimento *domain.Consentimento) error
	Buscar(ctx context.Context, id string) (*domain.Consentimento, error)
}

// Relogio devolve o instante atual; injetado para que testes sejam determinísticos.
type Relogio func() time.Time

// GeradorID devolve um identificador novo a cada chamada.
type GeradorID func() string
