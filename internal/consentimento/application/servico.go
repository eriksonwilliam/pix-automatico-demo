package application

import (
	"context"
	"fmt"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

// ComandoCriar é a proposta de autorização recorrente feita pelo recebedor.
type ComandoCriar struct {
	PagadorID           string
	RecebedorID         string
	ValorMaximoCentavos int64
	Periodicidade       domain.Periodicidade
	IntervaloDias       int
	Vigencia            domain.Vigencia
}

// Servico orquestra os casos de uso do ciclo de vida do consentimento.
type Servico struct {
	repositorio Repositorio
	agora       Relogio
	novoID      GeradorID
}

func NovoServico(repositorio Repositorio, agora Relogio, novoID GeradorID) *Servico {
	return &Servico{repositorio: repositorio, agora: agora, novoID: novoID}
}

func (s *Servico) Criar(ctx context.Context, comando ComandoCriar) (*domain.Consentimento, error) {
	consentimento, err := domain.Novo(domain.DadosConsentimento{
		ID:                  s.novoID(),
		PagadorID:           comando.PagadorID,
		RecebedorID:         comando.RecebedorID,
		ValorMaximoCentavos: comando.ValorMaximoCentavos,
		Periodicidade:       comando.Periodicidade,
		IntervaloDias:       comando.IntervaloDias,
		Vigencia:            comando.Vigencia,
	}, s.agora())
	if err != nil {
		return nil, err
	}
	if err := s.repositorio.Salvar(ctx, consentimento); err != nil {
		return nil, fmt.Errorf("salvar consentimento %s: %w", consentimento.ID(), err)
	}
	return consentimento, nil
}

func (s *Servico) Confirmar(ctx context.Context, id string) (*domain.Consentimento, error) {
	return s.transitar(ctx, id, (*domain.Consentimento).Confirmar)
}

func (s *Servico) Revogar(ctx context.Context, id string) (*domain.Consentimento, error) {
	return s.transitar(ctx, id, (*domain.Consentimento).Revogar)
}

func (s *Servico) Expirar(ctx context.Context, id string) (*domain.Consentimento, error) {
	return s.transitar(ctx, id, (*domain.Consentimento).Expirar)
}

// AutorizarDebito é a verificação que a etapa de débito deve chamar antes de
// cobrar: devolve nil só para consentimento ATIVO dentro da vigência e valor
// entre 1 centavo e o máximo autorizado.
func (s *Servico) AutorizarDebito(ctx context.Context, id string, valorCentavos int64) error {
	consentimento, err := s.repositorio.Buscar(ctx, id)
	if err != nil {
		return fmt.Errorf("buscar consentimento %s: %w", id, err)
	}
	return consentimento.AutorizarDebito(s.agora(), valorCentavos)
}

func (s *Servico) transitar(ctx context.Context, id string, operacao func(*domain.Consentimento, time.Time) error) (*domain.Consentimento, error) {
	consentimento, err := s.repositorio.Buscar(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("buscar consentimento %s: %w", id, err)
	}
	if err := operacao(consentimento, s.agora()); err != nil {
		return nil, err
	}
	if err := s.repositorio.Salvar(ctx, consentimento); err != nil {
		return nil, fmt.Errorf("salvar consentimento %s: %w", id, err)
	}
	return consentimento, nil
}
