package memoria

import (
	"context"
	"sync"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
)

// Esperados guarda as cobranças calculadas pela agenda, que não as persiste.
type Esperados struct {
	mu        sync.Mutex
	cobrancas map[string]agenda.Cobranca
}

func NovosEsperados() *Esperados {
	return &Esperados{cobrancas: map[string]agenda.Cobranca{}}
}

// Registrar é idempotente por ID: recalcular a agenda não duplica cobrança.
func (e *Esperados) Registrar(cobrancas ...agenda.Cobranca) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, cobranca := range cobrancas {
		e.cobrancas[cobranca.ID] = cobranca
	}
}

func (e *Esperados) Cobrancas(_ context.Context, periodo domain.Periodo) ([]agenda.Cobranca, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	var doPeriodo []agenda.Cobranca
	for _, cobranca := range e.cobrancas {
		if periodo.Contem(cobranca.DataNominal) {
			doPeriodo = append(doPeriodo, cobranca)
		}
	}
	return doPeriodo, nil
}
