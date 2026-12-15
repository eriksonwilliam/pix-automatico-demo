package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/application"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimentoapp "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/application"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/infrastructure/memoria"
)

var ctx = context.Background()

type cenario struct {
	consentimentos *consentimentoapp.Servico
	agenda         *application.Servico
	agora          time.Time
}

func novoCenario() *cenario {
	repositorio := memoria.NovoRepositorio()
	c := &cenario{agora: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	relogio := func() time.Time { return c.agora }
	c.consentimentos = consentimentoapp.NovoServico(repositorio, relogio, func() string { return "consentimento-ficticio-001" })
	calendario := domain.NovoCalendario([]domain.Feriado{
		{Data: time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC), Nome: "Dia Fictício da Fundação da Demo"},
	})
	c.agenda = application.NovoServico(repositorio, calendario, relogio)
	return c
}

func (c *cenario) consentimentoAtivo(t *testing.T) string {
	t.Helper()
	criado, err := c.consentimentos.Criar(ctx, consentimentoapp.ComandoCriar{
		PagadorID:           "pagador-ficticio-001",
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       consentimento.PeriodicidadeMensal,
		Vigencia: consentimento.Vigencia{
			Inicio: time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC),
			Fim:    time.Date(2028, 1, 31, 0, 0, 0, 0, time.UTC),
		},
	})
	if err != nil {
		t.Fatalf("Criar: %v", err)
	}
	if _, err := c.consentimentos.Confirmar(ctx, criado.ID()); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	return criado.ID()
}

func TestProximasCobrancasAPartirDeHoje(t *testing.T) {
	c := novoCenario()
	id := c.consentimentoAtivo(t)
	c.agora = time.Date(2027, 2, 10, 15, 0, 0, 0, time.UTC)

	cobrancas, err := c.agenda.ProximasCobrancas(ctx, id, domain.Parametros{ValorPrevistoCentavos: 12_990, JanelaDiasUteis: 1}, 2)

	if err != nil {
		t.Fatalf("ProximasCobrancas: %v", err)
	}
	quer := []string{"2027-03-02", "2027-03-31"} // 28/02 é domingo e 01/03 é feriado fictício
	if len(cobrancas) != len(quer) {
		t.Fatalf("%d cobranças, quer %d", len(cobrancas), len(quer))
	}
	for i, cobranca := range cobrancas {
		if cobranca.DataPrevista.Format(time.DateOnly) != quer[i] || cobranca.Sequencia != i+2 {
			t.Errorf("cobrança %d = %+v, quer %s na sequência %d", i, cobranca, quer[i], i+2)
		}
	}
}

func TestValorAcimaDoLimiteRejeitadoNaAgendaENoDebito(t *testing.T) {
	c := novoCenario()
	id := c.consentimentoAtivo(t)

	_, err := c.agenda.ProximasCobrancas(ctx, id, domain.Parametros{ValorPrevistoCentavos: 15_001}, 1)
	if !errors.Is(err, consentimento.ErrValorAcimaDoLimite) {
		t.Errorf("agenda = %v, quer ErrValorAcimaDoLimite", err)
	}

	cobrancas, err := c.agenda.ProximasCobrancas(ctx, id, domain.Parametros{ValorPrevistoCentavos: 15_000}, 1)
	if err != nil {
		t.Fatalf("ProximasCobrancas: %v", err)
	}
	c.agora = cobrancas[0].DataPrevista.Add(9 * time.Hour)
	if err := c.consentimentos.AutorizarDebito(ctx, id, cobrancas[0].ValorPrevistoCentavos); err != nil {
		t.Errorf("débito da cobrança agendada = %v, quer nil", err)
	}
	if err := c.consentimentos.AutorizarDebito(ctx, id, 15_001); !errors.Is(err, consentimento.ErrValorAcimaDoLimite) {
		t.Errorf("débito acima do limite = %v, quer ErrValorAcimaDoLimite", err)
	}
}

func TestConsentimentoRevogadoNaoGeraAgenda(t *testing.T) {
	c := novoCenario()
	id := c.consentimentoAtivo(t)
	if _, err := c.consentimentos.Revogar(ctx, id); err != nil {
		t.Fatalf("Revogar: %v", err)
	}

	if _, err := c.agenda.ProximasCobrancas(ctx, id, domain.Parametros{ValorPrevistoCentavos: 100}, 1); !errors.Is(err, domain.ErrConsentimentoNaoAtivo) {
		t.Errorf("= %v, quer ErrConsentimentoNaoAtivo", err)
	}
}

func TestConsentimentoInexistente(t *testing.T) {
	c := novoCenario()

	_, err := c.agenda.ProximasCobrancas(ctx, "consentimento-ficticio-inexistente", domain.Parametros{ValorPrevistoCentavos: 100}, 1)

	if !errors.Is(err, consentimento.ErrConsentimentoNaoEncontrado) {
		t.Errorf("= %v, quer ErrConsentimentoNaoEncontrado", err)
	}
}
