package domain

import (
	"errors"
	"fmt"
	"time"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

// ErrConsentimentoNaoAtivo impede gerar agenda para consentimento que não
// pode ser cobrado.
var ErrConsentimentoNaoAtivo = errors.New("agenda só pode ser gerada para consentimento ativo")

// Parametros são definidos pelo recebedor ao gerar a agenda.
type Parametros struct {
	ValorPrevistoCentavos int64
	// JanelaDiasUteis é quantos dias úteis depois da data prevista a cobrança
	// ainda pode ser tentada. Zero significa só a própria data prevista.
	JanelaDiasUteis int
}

// Cobranca é uma ocorrência da agenda. O ID é derivado do consentimento e da
// sequência, de modo que recalcular a agenda nunca cria cobrança nova para a
// mesma ocorrência.
type Cobranca struct {
	ID              string
	ConsentimentoID string
	// Sequencia começa em 1 na data-âncora (início da vigência).
	Sequencia             int
	DataNominal           time.Time
	DataPrevista          time.Time
	JanelaFim             time.Time
	ValorPrevistoCentavos int64
	ValorMaximoCentavos   int64
}

// ProximasCobrancas devolve até `quantidade` cobranças com data prevista a
// partir de `aPartirDe`, dentro da vigência do consentimento.
//
// Regras: as datas nominais contam sempre a partir da âncora; em meses sem o
// dia da âncora usa-se o último dia do mês; dia não útil passa para o próximo
// dia útil; cobrança ou dia de janela que caia no dia do fim da vigência ou
// depois é descartado.
func ProximasCobrancas(c *consentimento.Consentimento, calendario Calendario, parametros Parametros, aPartirDe time.Time, quantidade int) ([]Cobranca, error) {
	if c.Estado() != consentimento.EstadoAtivo {
		return nil, ErrConsentimentoNaoAtivo
	}
	if err := c.ValidarValor(parametros.ValorPrevistoCentavos); err != nil {
		return nil, err
	}
	if parametros.JanelaDiasUteis < 0 {
		return nil, &consentimento.ErroValidacao{Campo: "janelaDiasUteis", Motivo: "não pode ser negativa"}
	}
	if quantidade < 1 {
		return nil, &consentimento.ErroValidacao{Campo: "quantidade", Motivo: "deve ser maior que zero"}
	}

	ancora := DataCivil(c.Vigencia().Inicio)
	limite := DataCivil(c.Vigencia().Fim)
	desde := DataCivil(aPartirDe)
	var cobrancas []Cobranca
	for k := 0; len(cobrancas) < quantidade; k++ {
		nominal := dataNominal(ancora, c.Periodicidade(), c.IntervaloDias(), k)
		prevista := calendario.ProximoDiaUtil(nominal)
		// As datas só crescem com k: a primeira fora da vigência encerra a agenda.
		if !prevista.Before(limite) {
			break
		}
		if prevista.Before(desde) {
			continue
		}
		cobrancas = append(cobrancas, Cobranca{
			ID:                    fmt.Sprintf("%s/%d", c.ID(), k+1),
			ConsentimentoID:       c.ID(),
			Sequencia:             k + 1,
			DataNominal:           nominal,
			DataPrevista:          prevista,
			JanelaFim:             fimDaJanela(calendario, prevista, parametros.JanelaDiasUteis, limite),
			ValorPrevistoCentavos: parametros.ValorPrevistoCentavos,
			ValorMaximoCentavos:   c.ValorMaximoCentavos(),
		})
	}
	return cobrancas, nil
}

func dataNominal(ancora time.Time, periodicidade consentimento.Periodicidade, intervaloDias, k int) time.Time {
	switch periodicidade {
	case consentimento.PeriodicidadeSemanal:
		return ancora.AddDate(0, 0, 7*k)
	case consentimento.PeriodicidadePersonalizada:
		return ancora.AddDate(0, 0, intervaloDias*k)
	case consentimento.PeriodicidadeMensal:
		return somarMeses(ancora, k)
	case consentimento.PeriodicidadeTrimestral:
		return somarMeses(ancora, 3*k)
	case consentimento.PeriodicidadeSemestral:
		return somarMeses(ancora, 6*k)
	}
	// Resta ANUAL: o consentimento só é criado com periodicidade válida.
	return somarMeses(ancora, 12*k)
}

// somarMeses parte sempre da âncora, e não da data anterior, para que uma
// âncora no dia 31 volte ao 31 depois de passar por fevereiro.
func somarMeses(ancora time.Time, meses int) time.Time {
	primeiroDia := time.Date(ancora.Year(), ancora.Month()+time.Month(meses), 1, 0, 0, 0, 0, time.UTC)
	ultimoDia := primeiroDia.AddDate(0, 1, -1).Day()
	return time.Date(primeiroDia.Year(), primeiroDia.Month(), min(ancora.Day(), ultimoDia), 0, 0, 0, 0, time.UTC)
}

func fimDaJanela(calendario Calendario, prevista time.Time, diasUteis int, limite time.Time) time.Time {
	fim := prevista
	for range diasUteis {
		seguinte := calendario.ProximoDiaUtil(fim.AddDate(0, 0, 1))
		if !seguinte.Before(limite) {
			break
		}
		fim = seguinte
	}
	return fim
}
