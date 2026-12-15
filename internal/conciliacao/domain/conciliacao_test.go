package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
)

func dia(mes time.Month, d int) time.Time { return time.Date(2027, mes, d, 0, 0, 0, 0, time.UTC) }

func marco(t *testing.T) Periodo {
	t.Helper()
	periodo, err := NovoPeriodo(dia(3, 1), dia(3, 31))
	if err != nil {
		t.Fatalf("NovoPeriodo: %v", err)
	}
	return periodo
}

// cobrancaFicticia tem competência em 10/03 e janela de 11 a 13/03.
func cobrancaFicticia() agenda.Cobranca {
	return agenda.Cobranca{
		ID:                    "consentimento-ficticio-001/2",
		ConsentimentoID:       "consentimento-ficticio-001",
		DataNominal:           dia(3, 10),
		DataPrevista:          dia(3, 11),
		JanelaFim:             dia(3, 13),
		ValorPrevistoCentavos: 12_990,
	}
}

func lancamentoFicticio(transacao string, valor int64, data time.Time) Lancamento {
	return Lancamento{
		TransacaoID:     transacao,
		Chave:           "consentimento-ficticio-001:2027-03-10:1",
		ConsentimentoID: "consentimento-ficticio-001",
		ValorCentavos:   valor,
		Data:            data,
	}
}

func exigirValidacao(t *testing.T, nome string, err error, campo string) {
	t.Helper()
	var erroValidacao *consentimento.ErroValidacao
	if !errors.As(err, &erroValidacao) || erroValidacao.Campo != campo {
		t.Errorf("%s: = %v; quer *ErroValidacao em %s", nome, err, campo)
	}
}

func TestNovoPeriodo(t *testing.T) {
	periodo, err := NovoPeriodo(dia(3, 1).Add(15*time.Hour), dia(3, 31).Add(time.Hour))
	if err != nil || periodo.String() != "2027-03-01:2027-03-31" {
		t.Fatalf("= %s, %v", periodo, err)
	}
	for instante, contido := range map[time.Time]bool{
		dia(3, 1).Add(-time.Nanosecond): false,
		dia(3, 1):                       true,
		dia(4, 1).Add(-time.Nanosecond): true,
		dia(4, 1):                       false,
	} {
		if periodo.Contem(instante) != contido {
			t.Errorf("Contem(%s) = %v", instante, !contido)
		}
	}
	if _, err := NovoPeriodo(dia(3, 1), dia(3, 1)); err != nil {
		t.Errorf("período de um dia: %v", err)
	}
	for nome, pontas := range map[string][2]time.Time{
		"sem início": {{}, dia(3, 1)},
		"sem fim":    {dia(3, 1), {}},
		"invertido":  {dia(3, 2), dia(3, 1)},
	} {
		_, err := NovoPeriodo(pontas[0], pontas[1])
		exigirValidacao(t, nome, err, "periodo")
	}
}

func TestClassificacaoDaCobranca(t *testing.T) {
	noPrazo := dia(3, 11).Add(9 * time.Hour)
	um := func(valor int64, data time.Time) []Lancamento {
		return []Lancamento{lancamentoFicticio("t1", valor, data)}
	}
	dois := func(primeiro, segundo int64) []Lancamento {
		return []Lancamento{lancamentoFicticio("t1", primeiro, noPrazo), lancamentoFicticio("t2", segundo, noPrazo)}
	}
	casos := []struct {
		nome        string
		agora       time.Time
		lancamentos []Lancamento
		classe      Classe
		motivo      string
	}{
		{"valor e data corretos", dia(3, 20), um(12_990, noPrazo), ClasseConciliado, ""},
		{"primeiro instante da janela", dia(3, 20), um(12_990, dia(3, 11)), ClasseConciliado, ""},
		{"último instante da janela", dia(3, 20), um(12_990, dia(3, 14).Add(-time.Nanosecond)), ClasseConciliado, ""},
		{"pago com a janela ainda aberta", dia(3, 12), um(12_990, noPrazo), ClasseConciliado, ""},
		{"sem lançamento no último instante da janela", dia(3, 14).Add(-time.Nanosecond), nil, ClassePendente, "janela aberta até 2027-03-13"},
		{"sem lançamento logo depois da janela", dia(3, 14), nil, ClasseAusente, "janela encerrada em 2027-03-13"},
		{"duas transações", dia(3, 20), dois(12_990, 12_990), ClasseDuplicado, "2 transações"},
		{"duplicado mesmo somando o previsto", dia(3, 20), dois(6_000, 6_990), ClasseDuplicado, "esperado 12990 centavos, recebido 12990"},
		{"um centavo a menos", dia(3, 20), um(12_989, noPrazo), ClasseValorDivergente, "esperado 12990 centavos, recebido 12989"},
		{"valor prevalece sobre data", dia(3, 20), um(1, dia(3, 19)), ClasseValorDivergente, "recebido 1"},
		{"antes da janela", dia(3, 20), um(12_990, dia(3, 11).Add(-time.Nanosecond)), ClasseDataDivergente, "lançamento em 2027-03-10, fora da janela de 2027-03-11 a 2027-03-13"},
		{"depois da janela", dia(3, 20), um(12_990, dia(3, 14)), ClasseDataDivergente, "lançamento em 2027-03-14"},
	}
	for _, caso := range casos {
		t.Run(caso.nome, func(t *testing.T) {
			relatorio, err := Conciliar(marco(t), []agenda.Cobranca{cobrancaFicticia()}, caso.lancamentos, caso.agora)
			if err != nil || len(relatorio.Itens) != 1 {
				t.Fatalf("= %+v, %v", relatorio, err)
			}
			item := relatorio.Itens[0]
			if item.Classe != caso.classe || !strings.Contains(item.Motivo, caso.motivo) || (item.Motivo == "") != (caso.motivo == "") {
				t.Errorf("classe %s, motivo %q", item.Classe, item.Motivo)
			}
			if item.DebitoID != "consentimento-ficticio-001/2" || len(item.Transacoes) != len(caso.lancamentos) {
				t.Errorf("sem referência do débito ou das transações: %+v", item)
			}
			divergente := caso.classe != ClasseConciliado && caso.classe != ClassePendente
			if (len(relatorio.Divergencias()) == 1) != divergente {
				t.Errorf("divergências = %+v", relatorio.Divergencias())
			}
		})
	}
}

func TestLancamentoNaoEsperado(t *testing.T) {
	semCobranca := lancamentoFicticio("t1", 500, dia(3, 11))
	semCobranca.Chave = "consentimento-ficticio-001:2027-03-12:1"
	outroConsentimento := lancamentoFicticio("t1", 12_990, dia(3, 11))
	outroConsentimento.ConsentimentoID = "consentimento-ficticio-002"
	ilegivel := lancamentoFicticio("t1", 500, dia(3, 11))
	ilegivel.Chave = "chave-ilegivel"

	for motivo, lancamento := range map[string]Lancamento{
		"nenhuma cobrança esperada": semCobranca,
		"difere do consentimento":   outroConsentimento,
		"fora do formato":           ilegivel,
	} {
		relatorio, err := Conciliar(marco(t), []agenda.Cobranca{cobrancaFicticia()}, []Lancamento{lancamento}, dia(3, 20))
		if err != nil {
			t.Fatalf("%s: %v", motivo, err)
		}
		divergencias := relatorio.Divergencias()
		indice := slices.IndexFunc(divergencias, func(i Item) bool { return i.Classe == ClasseNaoEsperado })
		if len(divergencias) != 2 || indice < 0 {
			t.Fatalf("%s: divergências = %+v; quer AUSENTE e NAO_ESPERADO", motivo, divergencias)
		}
		item := divergencias[indice]
		if !strings.Contains(item.Motivo, motivo) || item.Chave != lancamento.Chave || !slices.Equal(item.Transacoes, []string{"t1"}) || item.DebitoID != "" {
			t.Errorf("%s: item = %+v", motivo, item)
		}
		totais := relatorio.Totais
		if totais.Esperado != (Total{1, 12_990}) || totais.Recebido != (Total{}) || totais.PorClasse[ClasseNaoEsperado] != (Total{1, lancamento.ValorCentavos}) {
			t.Errorf("%s: não esperado não pode somar ao esperado: %+v", motivo, totais)
		}
	}
}

func TestEntradasInvalidas(t *testing.T) {
	semID := lancamentoFicticio("", 1, dia(3, 11))
	_, err := Conciliar(marco(t), nil, []Lancamento{semID}, dia(3, 20))
	exigirValidacao(t, "transação sem ID", err, "transacaoId")

	contraditorio := []Lancamento{lancamentoFicticio("t1", 1, dia(3, 11)), lancamentoFicticio("t1", 2, dia(3, 11))}
	_, err = Conciliar(marco(t), nil, contraditorio, dia(3, 20))
	exigirValidacao(t, "transação com dados diferentes", err, "transacaoId")

	_, err = Conciliar(marco(t), []agenda.Cobranca{cobrancaFicticia(), cobrancaFicticia()}, nil, dia(3, 20))
	exigirValidacao(t, "cobrança repetida", err, "cobrancas")
}

type massa struct {
	periodo   Periodo
	agora     time.Time
	cobrancas []agenda.Cobranca
	extrato   []Lancamento
	// classes e transacoes são indexadas pelo débito ou, em NAO_ESPERADO,
	// pela transação.
	classes    map[string]Classe
	transacoes map[string][]string
	totais     Totais
}

// lerMassa lê a massa fictícia. Os itens e totais esperados foram calculados
// fora deste código, por um programa independente.
func lerMassa(t *testing.T) massa {
	t.Helper()
	conteudo, err := os.ReadFile("testdata/conciliacao.json")
	if err != nil {
		t.Fatalf("ler massa: %v", err)
	}
	var bruta struct {
		Inicio, Fim string
		Agora       time.Time
		Cobrancas   []struct {
			DebitoID, ConsentimentoID            string
			DataNominal, DataPrevista, JanelaFim string
			ValorPrevistoCentavos                int64
		}
		Extrato []Lancamento
		Itens   []struct {
			Classe     Classe
			DebitoID   string
			Transacoes []string
		}
		Totais Totais
	}
	if err := json.Unmarshal(conteudo, &bruta); err != nil {
		t.Fatalf("decodificar massa: %v", err)
	}
	data := func(texto string) time.Time {
		lida, err := time.Parse(time.DateOnly, texto)
		if err != nil {
			t.Fatalf("data da massa: %v", err)
		}
		return lida
	}
	m := massa{agora: bruta.Agora, extrato: bruta.Extrato, totais: bruta.Totais, classes: map[string]Classe{}, transacoes: map[string][]string{}}
	if m.periodo, err = NovoPeriodo(data(bruta.Inicio), data(bruta.Fim)); err != nil {
		t.Fatalf("período da massa: %v", err)
	}
	for _, c := range bruta.Cobrancas {
		m.cobrancas = append(m.cobrancas, agenda.Cobranca{
			ID: c.DebitoID, ConsentimentoID: c.ConsentimentoID, ValorPrevistoCentavos: c.ValorPrevistoCentavos,
			DataNominal: data(c.DataNominal), DataPrevista: data(c.DataPrevista), JanelaFim: data(c.JanelaFim),
		})
	}
	for _, item := range bruta.Itens {
		ref := referenciaDoItem(item.DebitoID, item.Transacoes)
		m.classes[ref] = item.Classe
		m.transacoes[ref] = item.Transacoes
	}
	return m
}

func referenciaDoItem(debitoID string, transacoes []string) string {
	if debitoID != "" {
		return debitoID
	}
	return transacoes[0]
}

func TestMassaFicticiaBateComOsTotais(t *testing.T) {
	m := lerMassa(t)
	relatorio, err := Conciliar(m.periodo, m.cobrancas, m.extrato, m.agora)
	if err != nil {
		t.Fatalf("Conciliar: %v", err)
	}
	if !reflect.DeepEqual(relatorio.Totais, m.totais) {
		t.Errorf("totais = %+v\nquer     %+v", relatorio.Totais, m.totais)
	}
	if len(relatorio.Itens) != len(m.classes) {
		t.Errorf("%d itens, quer %d", len(relatorio.Itens), len(m.classes))
	}
	for _, item := range relatorio.Itens {
		ref := referenciaDoItem(item.DebitoID, item.Transacoes)
		if item.Classe != m.classes[ref] || !slices.Equal(item.Transacoes, m.transacoes[ref]) {
			t.Errorf("%s: %s %v; quer %s %v", ref, item.Classe, item.Transacoes, m.classes[ref], m.transacoes[ref])
		}
		if item.Classe.Divergente() && item.Motivo == "" {
			t.Errorf("%s: divergência sem motivo", ref)
		}
	}
	for _, classe := range []Classe{ClasseConciliado, ClassePendente, ClasseAusente, ClasseDuplicado, ClasseValorDivergente, ClasseDataDivergente, ClasseNaoEsperado} {
		if m.totais.PorClasse[classe].Quantidade == 0 {
			t.Errorf("a massa não exercita %s", classe)
		}
	}
}

// Embaralhar as entradas e reimportar linhas do extrato não muda nada.
func TestPropriedade_ordemEReimportacaoNaoMudamORelatorio(t *testing.T) {
	m := lerMassa(t)
	original, err := Conciliar(m.periodo, m.cobrancas, m.extrato, m.agora)
	if err != nil {
		t.Fatalf("Conciliar: %v", err)
	}
	sorteio := rand.New(rand.NewPCG(5, 2027))
	for rodada := range 300 {
		cobrancas, extrato := slices.Clone(m.cobrancas), slices.Clone(m.extrato)
		for range sorteio.IntN(20) {
			extrato = append(extrato, m.extrato[sorteio.IntN(len(m.extrato))])
		}
		sorteio.Shuffle(len(cobrancas), func(i, j int) { cobrancas[i], cobrancas[j] = cobrancas[j], cobrancas[i] })
		sorteio.Shuffle(len(extrato), func(i, j int) { extrato[i], extrato[j] = extrato[j], extrato[i] })

		repetido, err := Conciliar(m.periodo, cobrancas, extrato, m.agora)
		if err != nil || !reflect.DeepEqual(repetido, original) {
			t.Fatalf("rodada %d: relatório mudou (%v)\n%+v\n%+v", rodada, err, repetido, original)
		}
	}
}

// Com extratos sorteados, nenhum centavo do período some nem conta duas vezes.
func TestPropriedade_totaisFecham(t *testing.T) {
	sorteio := rand.New(rand.NewPCG(27, 5))
	for rodada := range 300 {
		var cobrancas []agenda.Cobranca
		var extrato []Lancamento
		var previsto, lancado int64
		for n := range 1 + sorteio.IntN(15) {
			id := fmt.Sprintf("consentimento-ficticio-%03d", n)
			nominal := dia(3, 1+sorteio.IntN(31))
			valor := int64(1 + sorteio.IntN(20_000))
			if sorteio.IntN(5) > 0 {
				cobrancas = append(cobrancas, agenda.Cobranca{ID: id + "/1", ConsentimentoID: id, DataNominal: nominal,
					DataPrevista: nominal, JanelaFim: nominal.AddDate(0, 0, 2), ValorPrevistoCentavos: valor})
				previsto += valor
			}
			for tentativa := range sorteio.IntN(4) {
				pago := valor + int64(sorteio.IntN(2))
				extrato = append(extrato, Lancamento{TransacaoID: fmt.Sprintf("t-%d-%d", n, tentativa), ConsentimentoID: id, ValorCentavos: pago,
					Chave: fmt.Sprintf("%s:%s:%d", id, nominal.Format(time.DateOnly), tentativa+1), Data: nominal.AddDate(0, 0, sorteio.IntN(4))})
				lancado += pago
			}
		}
		relatorio, err := Conciliar(marco(t), cobrancas, extrato, dia(3, 1+sorteio.IntN(31)))
		if err != nil {
			t.Fatalf("rodada %d: %v", rodada, err)
		}
		var soma Total
		for classe, total := range relatorio.Totais.PorClasse {
			if classe != ClasseNaoEsperado {
				soma.Quantidade += total.Quantidade
				soma.ValorCentavos += total.ValorCentavos
			}
		}
		if soma != relatorio.Totais.Esperado || soma != (Total{len(cobrancas), previsto}) {
			t.Fatalf("rodada %d: classes somam %+v, esperado %+v, previsto %d", rodada, soma, relatorio.Totais.Esperado, previsto)
		}
		recebido, naoEsperado := relatorio.Totais.Recebido, relatorio.Totais.PorClasse[ClasseNaoEsperado]
		if recebido.ValorCentavos+naoEsperado.ValorCentavos != lancado || recebido.Quantidade+naoEsperado.Quantidade != len(extrato) {
			t.Fatalf("rodada %d: recebido %+v + não esperado %+v, lançado %d", rodada, recebido, naoEsperado, lancado)
		}
	}
}
