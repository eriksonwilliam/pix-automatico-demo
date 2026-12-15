// Package memoria guarda em memória os dados da conciliação.
package memoria

import (
	"context"
	"maps"
	"slices"
	"sync"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
)

// Relatorios guarda cópias, para que quem chama não altere o que foi salvo.
type Relatorios struct {
	mu         sync.Mutex
	porPeriodo map[string]domain.Relatorio
}

func NovosRelatorios() *Relatorios {
	return &Relatorios{porPeriodo: map[string]domain.Relatorio{}}
}

func (r *Relatorios) Salvar(_ context.Context, relatorio domain.Relatorio) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.porPeriodo[relatorio.Periodo.String()] = copiar(relatorio)
	return nil
}

func (r *Relatorios) Buscar(_ context.Context, periodo domain.Periodo) (domain.Relatorio, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	relatorio, existe := r.porPeriodo[periodo.String()]
	if !existe {
		return domain.Relatorio{}, domain.ErrRelatorioNaoEncontrado
	}
	return copiar(relatorio), nil
}

// Quantidade de relatórios guardados, um por período conciliado.
func (r *Relatorios) Quantidade() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.porPeriodo)
}

func copiar(relatorio domain.Relatorio) domain.Relatorio {
	relatorio.Itens = slices.Clone(relatorio.Itens)
	for i := range relatorio.Itens {
		relatorio.Itens[i].Transacoes = slices.Clone(relatorio.Itens[i].Transacoes)
	}
	relatorio.Totais.PorClasse = maps.Clone(relatorio.Totais.PorClasse)
	return relatorio
}
