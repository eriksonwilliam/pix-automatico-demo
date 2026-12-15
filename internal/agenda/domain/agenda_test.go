package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

var criadoEm = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func data(texto string) time.Time {
	d, err := time.Parse(time.DateOnly, texto)
	if err != nil {
		panic(err)
	}
	return d
}

func calendarioFicticio(t *testing.T) Calendario {
	t.Helper()
	conteudo, err := os.ReadFile("testdata/feriados_ficticios.json")
	if err != nil {
		t.Fatalf("ler feriados: %v", err)
	}
	var brutos []struct {
		Data string `json:"data"`
		Nome string `json:"nome"`
	}
	if err := json.Unmarshal(conteudo, &brutos); err != nil {
		t.Fatalf("decodificar feriados: %v", err)
	}
	feriados := make([]Feriado, 0, len(brutos))
	for _, bruto := range brutos {
		if !strings.Contains(bruto.Nome, "Fictício") && !strings.Contains(bruto.Nome, "Fictícia") {
			t.Fatalf("feriado %q não está marcado como fictício", bruto.Nome)
		}
		feriados = append(feriados, Feriado{Data: data(bruto.Data), Nome: bruto.Nome})
	}
	return NovoCalendario(feriados)
}

func consentimentoAtivo(t *testing.T, dados consentimento.DadosConsentimento) *consentimento.Consentimento {
	t.Helper()
	c, err := consentimento.Novo(dados, criadoEm)
	if err != nil {
		t.Fatalf("Novo: %v", err)
	}
	if err := c.Confirmar(criadoEm); err != nil {
		t.Fatalf("Confirmar: %v", err)
	}
	return c
}

func dadosMensais() consentimento.DadosConsentimento {
	return consentimento.DadosConsentimento{
		ID:                  "consentimento-ficticio-001",
		PagadorID:           "pagador-ficticio-001",
		RecebedorID:         "recebedor-ficticio-academia",
		ValorMaximoCentavos: 15_000,
		Periodicidade:       consentimento.PeriodicidadeMensal,
		Vigencia:            consentimento.Vigencia{Inicio: data("2027-01-31"), Fim: data("2028-01-15")},
	}
}

// TestTabelaOuro compara a agenda com datas calculadas de forma independente
// e conferidas à mão (ver docs/agenda.md).
func TestTabelaOuro(t *testing.T) {
	type esperado struct {
		Sequencia    int    `json:"sequencia"`
		DataNominal  string `json:"dataNominal"`
		DataPrevista string `json:"dataPrevista"`
		JanelaFim    string `json:"janelaFim"`
	}
	type caso struct {
		Nome          string `json:"nome"`
		Consentimento struct {
			PagadorID           string    `json:"pagadorId"`
			RecebedorID         string    `json:"recebedorId"`
			ValorMaximoCentavos int64     `json:"valorMaximoCentavos"`
			Periodicidade       string    `json:"periodicidade"`
			IntervaloDias       int       `json:"intervaloDias"`
			Inicio              time.Time `json:"inicio"`
			Fim                 time.Time `json:"fim"`
		} `json:"consentimento"`
		ValorPrevistoCentavos int64      `json:"valorPrevistoCentavos"`
		JanelaDiasUteis       int        `json:"janelaDiasUteis"`
		APartirDe             time.Time  `json:"aPartirDe"`
		Quantidade            int        `json:"quantidade"`
		Esperado              []esperado `json:"esperado"`
	}
	conteudo, err := os.ReadFile("testdata/agendas.json")
	if err != nil {
		t.Fatalf("ler tabela-ouro: %v", err)
	}
	var casos []caso
	if err := json.Unmarshal(conteudo, &casos); err != nil {
		t.Fatalf("decodificar tabela-ouro: %v", err)
	}
	if len(casos) == 0 {
		t.Fatal("tabela-ouro vazia")
	}
	calendario := calendarioFicticio(t)

	for _, caso := range casos {
		t.Run(caso.Nome, func(t *testing.T) {
			dados := caso.Consentimento
			c := consentimentoAtivo(t, consentimento.DadosConsentimento{
				ID:                  "consentimento-ficticio-" + caso.Nome,
				PagadorID:           dados.PagadorID,
				RecebedorID:         dados.RecebedorID,
				ValorMaximoCentavos: dados.ValorMaximoCentavos,
				Periodicidade:       consentimento.Periodicidade(dados.Periodicidade),
				IntervaloDias:       dados.IntervaloDias,
				Vigencia:            consentimento.Vigencia{Inicio: dados.Inicio, Fim: dados.Fim},
			})

			cobrancas, err := ProximasCobrancas(c, calendario,
				Parametros{ValorPrevistoCentavos: caso.ValorPrevistoCentavos, JanelaDiasUteis: caso.JanelaDiasUteis},
				caso.APartirDe, caso.Quantidade)
			if err != nil {
				t.Fatalf("ProximasCobrancas: %v", err)
			}

			if len(cobrancas) != len(caso.Esperado) {
				t.Fatalf("%d cobranças, quer %d: %+v", len(cobrancas), len(caso.Esperado), cobrancas)
			}
			for i, quer := range caso.Esperado {
				cobranca := cobrancas[i]
				obtido := esperado{
					Sequencia:    cobranca.Sequencia,
					DataNominal:  cobranca.DataNominal.Format(time.DateOnly),
					DataPrevista: cobranca.DataPrevista.Format(time.DateOnly),
					JanelaFim:    cobranca.JanelaFim.Format(time.DateOnly),
				}
				if obtido != quer {
					t.Errorf("cobrança %d = %+v, quer %+v", i, obtido, quer)
				}
				if cobranca.ID != fmt.Sprintf("%s/%d", c.ID(), quer.Sequencia) || cobranca.ConsentimentoID != c.ID() {
					t.Errorf("identificação = %s / %s", cobranca.ID, cobranca.ConsentimentoID)
				}
				if cobranca.ValorPrevistoCentavos != caso.ValorPrevistoCentavos || cobranca.ValorMaximoCentavos != dados.ValorMaximoCentavos {
					t.Errorf("valores = %d / %d", cobranca.ValorPrevistoCentavos, cobranca.ValorMaximoCentavos)
				}
			}
		})
	}
}

func TestSomarMeses_bordasDeCalendario(t *testing.T) {
	casos := []struct {
		ancora string
		meses  int
		quer   string
	}{
		{"2027-01-31", 1, "2027-02-28"},
		{"2027-01-31", 2, "2027-03-31"},
		{"2028-01-31", 1, "2028-02-29"},
		{"2027-01-30", 1, "2027-02-28"},
		{"2027-01-29", 1, "2027-02-28"},
		{"2028-01-29", 1, "2028-02-29"},
		{"2027-03-31", 1, "2027-04-30"},
		{"2028-02-29", 12, "2029-02-28"},
		{"2028-02-29", 48, "2032-02-29"},
		{"2027-11-30", 3, "2028-02-29"},
		{"2027-12-31", 1, "2028-01-31"},
		{"2027-08-31", 6, "2028-02-29"},
		{"2027-01-15", 0, "2027-01-15"},
	}
	for _, caso := range casos {
		if obtido := somarMeses(data(caso.ancora), caso.meses).Format(time.DateOnly); obtido != caso.quer {
			t.Errorf("%s + %d meses = %s, quer %s", caso.ancora, caso.meses, obtido, caso.quer)
		}
	}
}

func TestCalendario(t *testing.T) {
	calendario := calendarioFicticio(t)
	diasUteis := map[string]bool{
		"2027-03-05": true,  // sexta comum
		"2027-03-06": false, // sábado
		"2027-03-07": false, // domingo
		"2027-03-01": false, // segunda, feriado fictício
		"2027-08-31": false, // terça, feriado fictício
	}
	for dia, util := range diasUteis {
		if calendario.EhDiaUtil(data(dia)) != util {
			t.Errorf("EhDiaUtil(%s) = %v, quer %v", dia, !util, util)
		}
	}

	proximos := map[string]string{
		"2027-03-05": "2027-03-05", // já é útil
		"2027-03-06": "2027-03-08", // sábado -> segunda
		"2027-02-27": "2027-03-02", // sábado, domingo e feriado na segunda -> terça
		"2027-12-31": "2028-01-03", // feriado na sexta + fim de semana, com virada de ano
	}
	for dia, quer := range proximos {
		if obtido := calendario.ProximoDiaUtil(data(dia)).Format(time.DateOnly); obtido != quer {
			t.Errorf("ProximoDiaUtil(%s) = %s, quer %s", dia, obtido, quer)
		}
	}

	// O instante é reduzido ao dia em UTC: 22h em UTC-3 de sexta já é sábado.
	sextaANoite := time.Date(2027, 3, 5, 22, 0, 0, 0, time.FixedZone("UTC-3", -3*60*60))
	if calendario.EhDiaUtil(sextaANoite) {
		t.Error("sexta 22h em UTC-3 é sábado em UTC")
	}
	if !NovoCalendario(nil).EhDiaUtil(data("2027-03-01")) {
		t.Error("sem feriados, segunda deveria ser útil")
	}
}

func TestProximasCobrancas_rejeitaEntradaInvalida(t *testing.T) {
	calendario := calendarioFicticio(t)
	ativo := consentimentoAtivo(t, dadosMensais())
	valido := Parametros{ValorPrevistoCentavos: 12_990, JanelaDiasUteis: 2}

	t.Run("valor acima do máximo", func(t *testing.T) {
		parametros := valido
		parametros.ValorPrevistoCentavos = 15_001
		cobrancas, err := ProximasCobrancas(ativo, calendario, parametros, criadoEm, 5)
		if !errors.Is(err, consentimento.ErrValorAcimaDoLimite) || cobrancas != nil {
			t.Errorf("= %v, %v; quer ErrValorAcimaDoLimite sem cobranças", cobrancas, err)
		}
	})
	t.Run("valor igual ao máximo é aceito", func(t *testing.T) {
		parametros := valido
		parametros.ValorPrevistoCentavos = 15_000
		if _, err := ProximasCobrancas(ativo, calendario, parametros, criadoEm, 5); err != nil {
			t.Errorf("= %v, quer nil", err)
		}
	})

	validacoes := []struct {
		nome       string
		parametros Parametros
		quantidade int
		campo      string
	}{
		{"valor zero", Parametros{ValorPrevistoCentavos: 0}, 5, "valorCentavos"},
		{"valor negativo", Parametros{ValorPrevistoCentavos: -100}, 5, "valorCentavos"},
		{"janela negativa", Parametros{ValorPrevistoCentavos: 100, JanelaDiasUteis: -1}, 5, "janelaDiasUteis"},
		{"quantidade zero", valido, 0, "quantidade"},
	}
	for _, caso := range validacoes {
		t.Run(caso.nome, func(t *testing.T) {
			_, err := ProximasCobrancas(ativo, calendario, caso.parametros, criadoEm, caso.quantidade)
			var erroValidacao *consentimento.ErroValidacao
			if !errors.As(err, &erroValidacao) || erroValidacao.Campo != caso.campo {
				t.Errorf("= %v, quer *ErroValidacao em %s", err, caso.campo)
			}
		})
	}

	naoAtivos := map[string]func(*consentimento.Consentimento) error{
		"pendente": func(*consentimento.Consentimento) error { return nil },
		"revogado": func(c *consentimento.Consentimento) error { return c.Revogar(criadoEm) },
		"expirado": func(c *consentimento.Consentimento) error { return c.Expirar(data("2028-01-15")) },
	}
	for nome, levar := range naoAtivos {
		t.Run(nome, func(t *testing.T) {
			c, err := consentimento.Novo(dadosMensais(), criadoEm)
			if err != nil {
				t.Fatalf("Novo: %v", err)
			}
			if err := levar(c); err != nil {
				t.Fatalf("levar a %s: %v", nome, err)
			}
			if _, err := ProximasCobrancas(c, calendario, valido, criadoEm, 5); !errors.Is(err, ErrConsentimentoNaoAtivo) {
				t.Errorf("= %v, quer ErrConsentimentoNaoAtivo", err)
			}
		})
	}
}

func TestProximasCobrancas_aPartirDoFimNaoTemCobranca(t *testing.T) {
	c := consentimentoAtivo(t, dadosMensais())

	cobrancas, err := ProximasCobrancas(c, calendarioFicticio(t), Parametros{ValorPrevistoCentavos: 100}, data("2028-01-15"), 10)

	if err != nil || len(cobrancas) != 0 {
		t.Errorf("= %+v, %v; quer nenhuma cobrança", cobrancas, err)
	}
}

// cenarioSorteado monta um consentimento ativo e um calendário aleatórios,
// mas reproduzíveis pela semente.
func cenarioSorteado(t *testing.T, sorteio *rand.Rand) (*consentimento.Consentimento, Calendario, Parametros) {
	t.Helper()
	periodicidades := []consentimento.Periodicidade{
		consentimento.PeriodicidadeSemanal, consentimento.PeriodicidadeMensal,
		consentimento.PeriodicidadeTrimestral, consentimento.PeriodicidadeSemestral,
		consentimento.PeriodicidadeAnual, consentimento.PeriodicidadePersonalizada,
	}
	periodicidade := periodicidades[sorteio.IntN(len(periodicidades))]
	intervalo := 0
	if periodicidade == consentimento.PeriodicidadePersonalizada {
		intervalo = 1 + sorteio.IntN(40)
	}
	// Sorteia dias de 25 a 31 com frequência, para exercitar meses curtos.
	inicio := time.Date(2027, time.Month(1+sorteio.IntN(12)), 25+sorteio.IntN(7), 0, 0, 0, 0, time.UTC)
	fim := inicio.AddDate(0, 0, 30+sorteio.IntN(4*365))
	var feriados []Feriado
	for range sorteio.IntN(30) {
		feriados = append(feriados, Feriado{Data: inicio.AddDate(0, 0, sorteio.IntN(4*365)), Nome: "Feriado Fictício Sorteado"})
	}
	maximo := int64(1 + sorteio.IntN(100_000))
	c := consentimentoAtivo(t, consentimento.DadosConsentimento{
		ID:                  "consentimento-ficticio-sorteado",
		PagadorID:           "pagador-ficticio-sorteado",
		RecebedorID:         "recebedor-ficticio-sorteado",
		ValorMaximoCentavos: maximo,
		Periodicidade:       periodicidade,
		IntervaloDias:       intervalo,
		Vigencia:            consentimento.Vigencia{Inicio: inicio, Fim: fim},
	})
	parametros := Parametros{ValorPrevistoCentavos: 1 + sorteio.Int64N(maximo), JanelaDiasUteis: sorteio.IntN(6)}
	return c, NovoCalendario(feriados), parametros
}

// Propriedades: determinismo, IDs únicos com sequência contígua, datas
// crescentes, tudo em dia útil e dentro da vigência, janela coerente, e toda
// cobrança autorizável pelo consentimento na data prevista e no fim da janela.
func TestPropriedade_agendaCoerente(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(4, 4))
	for range 400 {
		c, calendario, parametros := cenarioSorteado(t, sorteio)
		limite := DataCivil(c.Vigencia().Fim)

		cobrancas, err := ProximasCobrancas(c, calendario, parametros, c.Vigencia().Inicio, 10_000)
		if err != nil {
			t.Fatalf("ProximasCobrancas: %v", err)
		}
		repetidas, _ := ProximasCobrancas(c, calendario, parametros, c.Vigencia().Inicio, 10_000)
		if !reflect.DeepEqual(cobrancas, repetidas) {
			t.Fatal("duas gerações com a mesma entrada divergiram")
		}

		ids := map[string]bool{}
		for i, cobranca := range cobrancas {
			contexto := fmt.Sprintf("%s/%d (%+v)", c.Periodicidade(), i, cobranca)
			if ids[cobranca.ID] {
				t.Fatalf("ID repetido: %s", contexto)
			}
			ids[cobranca.ID] = true
			if i > 0 && (cobranca.Sequencia != cobrancas[i-1].Sequencia+1 || cobranca.DataPrevista.Before(cobrancas[i-1].DataPrevista)) {
				t.Fatalf("sequência ou ordem quebrada: %s", contexto)
			}
			if cobranca.DataPrevista.Before(cobranca.DataNominal) || !calendario.EhDiaUtil(cobranca.DataPrevista) {
				t.Fatalf("data prevista inválida: %s", contexto)
			}
			if cobranca.JanelaFim.Before(cobranca.DataPrevista) || !cobranca.JanelaFim.Before(limite) || !calendario.EhDiaUtil(cobranca.JanelaFim) {
				t.Fatalf("janela inválida: %s", contexto)
			}
			if diasUteis := contarDiasUteis(calendario, cobranca.DataPrevista, cobranca.JanelaFim); diasUteis > parametros.JanelaDiasUteis {
				t.Fatalf("janela com %d dias úteis, máximo %d: %s", diasUteis, parametros.JanelaDiasUteis, contexto)
			}
			fimDoUltimoDia := cobranca.JanelaFim.Add(24*time.Hour - time.Nanosecond)
			for _, instante := range []time.Time{cobranca.DataPrevista, fimDoUltimoDia} {
				if err := c.AutorizarDebito(instante, cobranca.ValorPrevistoCentavos); err != nil {
					t.Fatalf("cobrança não autorizável em %s: %v: %s", instante, err, contexto)
				}
			}
		}
		if len(cobrancas) > 0 && cobrancas[0].Sequencia != 1 {
			t.Fatalf("agenda completa deveria começar na sequência 1: %+v", cobrancas[0])
		}
	}
}

// Propriedade: gerar a partir de uma data posterior, ou com quantidade menor,
// devolve um trecho da agenda completa, nunca cobranças novas ou renumeradas.
func TestPropriedade_recorteEhTrechoDaAgendaCompleta(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(5, 5))
	for range 400 {
		c, calendario, parametros := cenarioSorteado(t, sorteio)
		completa, _ := ProximasCobrancas(c, calendario, parametros, c.Vigencia().Inicio, 10_000)
		duracao := c.Vigencia().Fim.Sub(c.Vigencia().Inicio)
		aPartirDe := c.Vigencia().Inicio.Add(time.Duration(sorteio.Int64N(int64(duracao))))
		quantidade := 1 + sorteio.IntN(10)

		recorte, err := ProximasCobrancas(c, calendario, parametros, aPartirDe, quantidade)
		if err != nil {
			t.Fatalf("ProximasCobrancas: %v", err)
		}

		var quer []Cobranca
		for _, cobranca := range completa {
			if !cobranca.DataPrevista.Before(DataCivil(aPartirDe)) && len(quer) < quantidade {
				quer = append(quer, cobranca)
			}
		}
		if !reflect.DeepEqual(recorte, quer) {
			t.Fatalf("recorte a partir de %s (%d): %+v, quer %+v", aPartirDe, quantidade, recorte, quer)
		}
	}
}

func contarDiasUteis(calendario Calendario, de, ate time.Time) int {
	total := 0
	for dia := de.AddDate(0, 0, 1); !dia.After(ate); dia = dia.AddDate(0, 0, 1) {
		if calendario.EhDiaUtil(dia) {
			total++
		}
	}
	return total
}
