package application

import (
	"context"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

// Repositorio persiste débitos com controle otimista de versão. Inserir
// devolve domain.ErrDebitoJaAgendado para cobrança repetida; Atualizar
// devolve domain.ErrConflitoDeVersao se outra execução gravou antes.
type Repositorio interface {
	Inserir(ctx context.Context, debito *domain.Debito) error
	Buscar(ctx context.Context, id string) (*domain.Debito, int, error)
	Atualizar(ctx context.Context, debito *domain.Debito, versaoLida int) error
}

// Consentimentos é o que o débito precisa da persistência de consentimentos.
type Consentimentos interface {
	Buscar(ctx context.Context, id string) (*consentimento.Consentimento, error)
}

// Solicitacao é o que se envia ao processador em cada tentativa.
type Solicitacao struct {
	DebitoID        string
	ConsentimentoID string
	PagadorID       string
	RecebedorID     string
	ValorCentavos   int64
	Tentativa       int
}

// Resposta do processador. Erro em Processar significa resposta desconhecida.
type Resposta struct {
	Resultado domain.Resultado
	Motivo    domain.Motivo
}

// ProcessadorDebito executa o débito simulado.
type ProcessadorDebito interface {
	Processar(ctx context.Context, solicitacao Solicitacao) (Resposta, error)
}
