package application

import (
	"context"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
)

// Esperados devolve as cobranças da agenda com competência no período.
type Esperados interface {
	Cobrancas(ctx context.Context, periodo domain.Periodo) ([]agenda.Cobranca, error)
}

// Extrato devolve todos os lançamentos. O recorte é do domínio, porque a
// data do lançamento pode cair depois do fim do período da competência.
type Extrato interface {
	Lancamentos(ctx context.Context) ([]domain.Lancamento, error)
}

// Relatorios guarda um relatório por período. Salvar substitui o anterior;
// Buscar devolve domain.ErrRelatorioNaoEncontrado se não houver.
type Relatorios interface {
	Salvar(ctx context.Context, relatorio domain.Relatorio) error
	Buscar(ctx context.Context, periodo domain.Periodo) (domain.Relatorio, error)
}
