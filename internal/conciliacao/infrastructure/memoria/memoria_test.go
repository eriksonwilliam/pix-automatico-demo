package memoria

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	"github.com/eriksonwilliam/pix-automatico-demo/internal/conciliacao/domain"
)

var ctx = context.Background()

func mes(t *testing.T, numero time.Month) domain.Periodo {
	t.Helper()
	inicio := time.Date(2027, numero, 1, 0, 0, 0, 0, time.UTC)
	periodo, err := domain.NovoPeriodo(inicio, inicio.AddDate(0, 1, -1))
	if err != nil {
		t.Fatalf("NovoPeriodo: %v", err)
	}
	return periodo
}

func relatorioFicticio(periodo domain.Periodo, valor int64) domain.Relatorio {
	return domain.Relatorio{
		Periodo: periodo,
		Itens:   []domain.Item{{Classe: domain.ClasseConciliado, ValorEsperadoCentavos: valor, Transacoes: []string{"transacao-ficticio-001"}}},
		Totais:  domain.Totais{PorClasse: map[domain.Classe]domain.Total{domain.ClasseConciliado: {Quantidade: 1, ValorCentavos: valor}}},
	}
}

func TestRelatoriosSubstituiPorPeriodo(t *testing.T) {
	relatorios := NovosRelatorios()
	marco, abril := mes(t, 3), mes(t, 4)
	if _, err := relatorios.Buscar(ctx, marco); !errors.Is(err, domain.ErrRelatorioNaoEncontrado) {
		t.Fatalf("período nunca conciliado: %v", err)
	}
	for _, relatorio := range []domain.Relatorio{relatorioFicticio(marco, 1), relatorioFicticio(abril, 3), relatorioFicticio(marco, 2)} {
		if err := relatorios.Salvar(ctx, relatorio); err != nil {
			t.Fatalf("Salvar: %v", err)
		}
	}
	doMarco, err := relatorios.Buscar(ctx, marco)
	if err != nil || relatorios.Quantidade() != 2 || !reflect.DeepEqual(doMarco, relatorioFicticio(marco, 2)) {
		t.Errorf("%d relatórios, março = %+v, %v", relatorios.Quantidade(), doMarco, err)
	}
}

func TestRelatoriosGuardaCopia(t *testing.T) {
	relatorios := NovosRelatorios()
	marco := mes(t, 3)
	alterar := func(r domain.Relatorio) {
		r.Itens[0].Transacoes[0] = "alterada"
		r.Itens[0].Classe = domain.ClasseAusente
		r.Totais.PorClasse[domain.ClasseConciliado] = domain.Total{}
	}
	salvo := relatorioFicticio(marco, 1)
	if err := relatorios.Salvar(ctx, salvo); err != nil {
		t.Fatalf("Salvar: %v", err)
	}
	alterar(salvo)
	lido, err := relatorios.Buscar(ctx, marco)
	if err != nil {
		t.Fatalf("Buscar: %v", err)
	}
	alterar(lido)

	if final, err := relatorios.Buscar(ctx, marco); err != nil || !reflect.DeepEqual(final, relatorioFicticio(marco, 1)) {
		t.Errorf("relatório guardado foi alterado por fora: %+v, %v", final, err)
	}
}

func TestEsperadosFiltraPorCompetenciaENaoDuplica(t *testing.T) {
	esperados := NovosEsperados()
	marco := agenda.Cobranca{
		ID:           "consentimento-ficticio-001/3",
		DataNominal:  time.Date(2027, 3, 31, 0, 0, 0, 0, time.UTC),
		DataPrevista: time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC),
	}
	abril := agenda.Cobranca{ID: "consentimento-ficticio-001/4", DataNominal: time.Date(2027, 4, 30, 0, 0, 0, 0, time.UTC)}
	esperados.Registrar(marco, abril)
	esperados.Registrar(marco)

	cobrancas, err := esperados.Cobrancas(ctx, mes(t, 3))
	if err != nil || !reflect.DeepEqual(cobrancas, []agenda.Cobranca{marco}) {
		t.Errorf("= %+v, %v", cobrancas, err)
	}
}
