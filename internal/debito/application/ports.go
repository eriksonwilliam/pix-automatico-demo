package application

import (
	"context"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

// Repositorio persiste débitos com controle otimista de versão. Inserir
// devolve domain.ErrDebitoJaAgendado se a cobrança já tem débito; Atualizar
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

// Solicitacao é o que se envia ao processador em cada tentativa. Chave é a
// chave de idempotência da tentativa lógica.
type Solicitacao struct {
	Chave           string
	DebitoID        string
	ConsentimentoID string
	PagadorID       string
	RecebedorID     string
	ValorCentavos   int64
	Tentativa       int
}

// Resposta do processador. Erro em Processar significa resposta desconhecida.
// TransacaoID identifica a execução: a mesma chave devolve o mesmo.
type Resposta struct {
	Resultado   domain.Resultado
	Motivo      domain.Motivo
	TransacaoID string
}

// ProcessadorDebito executa o débito simulado. É idempotente por chave:
// repetir a chave com os mesmos dados devolve a resposta original.
// Consultar devolve a resposta de uma chave sem executar nada; encontrada é
// false se a chave nunca chegou ou já expirou.
type ProcessadorDebito interface {
	Processar(ctx context.Context, solicitacao Solicitacao) (Resposta, error)
	Consultar(ctx context.Context, chave string) (resposta Resposta, encontrada bool, err error)
}
