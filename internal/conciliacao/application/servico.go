package application

import (
	"context"
	"fmt"
	"time"

	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
)

type Servico struct {
	esperados  Esperados
	extrato    Extrato
	relatorios Relatorios
	agora      func() time.Time
}

func NovoServico(esperados Esperados, extrato Extrato, relatorios Relatorios, agora func() time.Time) *Servico {
	return &Servico{esperados: esperados, extrato: extrato, relatorios: relatorios, agora: agora}
}

// Conciliar recalcula o período do zero e substitui o relatório guardado. Se
// algo falha, o relatório anterior continua valendo.
func (s *Servico) Conciliar(ctx context.Context, periodo domain.Periodo) (domain.Relatorio, error) {
	cobrancas, err := s.esperados.Cobrancas(ctx, periodo)
	if err != nil {
		return domain.Relatorio{}, fmt.Errorf("buscar cobranças esperadas de %s: %w", periodo, err)
	}
	lancamentos, err := s.extrato.Lancamentos(ctx)
	if err != nil {
		return domain.Relatorio{}, fmt.Errorf("buscar extrato para %s: %w", periodo, err)
	}
	relatorio, err := domain.Conciliar(periodo, cobrancas, lancamentos, s.agora())
	if err != nil {
		return domain.Relatorio{}, fmt.Errorf("conciliar %s: %w", periodo, err)
	}
	if err := s.relatorios.Salvar(ctx, relatorio); err != nil {
		return domain.Relatorio{}, fmt.Errorf("salvar relatório de %s: %w", periodo, err)
	}
	return relatorio, nil
}

// Relatorio devolve o último relatório do período, sem recalcular.
func (s *Servico) Relatorio(ctx context.Context, periodo domain.Periodo) (domain.Relatorio, error) {
	relatorio, err := s.relatorios.Buscar(ctx, periodo)
	if err != nil {
		return domain.Relatorio{}, fmt.Errorf("buscar relatório de %s: %w", periodo, err)
	}
	return relatorio, nil
}
