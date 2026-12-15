package application

import (
	"context"
	"fmt"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

// Consentimentos é o que a agenda precisa da persistência de consentimentos.
type Consentimentos interface {
	Buscar(ctx context.Context, id string) (*consentimento.Consentimento, error)
}

// Servico calcula a agenda; ela não é persistida, porque é determinística e
// pode ser recalculada a qualquer momento.
type Servico struct {
	consentimentos Consentimentos
	calendario     domain.Calendario
	agora          func() time.Time
}

func NovoServico(consentimentos Consentimentos, calendario domain.Calendario, agora func() time.Time) *Servico {
	return &Servico{consentimentos: consentimentos, calendario: calendario, agora: agora}
}

// ProximasCobrancas devolve as próximas cobranças a partir de hoje.
func (s *Servico) ProximasCobrancas(ctx context.Context, consentimentoID string, parametros domain.Parametros, quantidade int) ([]domain.Cobranca, error) {
	c, err := s.consentimentos.Buscar(ctx, consentimentoID)
	if err != nil {
		return nil, fmt.Errorf("buscar consentimento %s: %w", consentimentoID, err)
	}
	return domain.ProximasCobrancas(c, s.calendario, parametros, s.agora(), quantidade)
}
