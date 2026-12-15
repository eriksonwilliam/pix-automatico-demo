// Package domain compara as cobranças esperadas pela agenda com um extrato
// fictício. Só aponta divergências: não corrige, não estorna, não ajusta.
package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	agenda "github.com/eriksonwilliam/pix-automatico-demo/internal/agenda/domain"
	consentimento "github.com/eriksonwilliam/pix-automatico-demo/internal/consentimento/domain"
	debito "github.com/eriksonwilliam/pix-automatico-demo/internal/debito/domain"
)

// referencia é o que casa lançamento com cobrança. A tentativa fica de fora:
// todas as tentativas pagam a mesma cobrança.
type referencia struct {
	consentimentoID string
	competencia     string
}

func referenciaDe(consentimentoID string, competencia time.Time) referencia {
	return referencia{consentimentoID: consentimentoID, competencia: agenda.DataCivil(competencia).Format(time.DateOnly)}
}

// Conciliar é determinística: não depende da ordem das entradas nem de linhas
// repetidas do extrato. Cobranças e lançamentos de competência fora do
// período são ignorados, porque pertencem ao relatório de outro período.
func Conciliar(periodo Periodo, cobrancas []agenda.Cobranca, extrato []Lancamento, agora time.Time) (Relatorio, error) {
	esperadas, err := indexarCobrancas(periodo, cobrancas)
	if err != nil {
		return Relatorio{}, err
	}
	lancamentos, err := semRepeticao(extrato)
	if err != nil {
		return Relatorio{}, err
	}

	casados := map[referencia][]Lancamento{}
	var itens []Item
	for _, lancamento := range lancamentos {
		chave, err := debito.LerChave(lancamento.Chave)
		if err != nil {
			// Sem competência legível, resta a data para atribuir o período.
			if periodo.Contem(lancamento.Data) {
				itens = append(itens, naoEsperado(lancamento, time.Time{}, err.Error()))
			}
			continue
		}
		if !periodo.Contem(chave.Competencia) {
			continue
		}
		ref := referenciaDe(chave.ConsentimentoID, chave.Competencia)
		if chave.ConsentimentoID != lancamento.ConsentimentoID {
			itens = append(itens, naoEsperado(lancamento, chave.Competencia, "consentimento do lançamento difere do consentimento da chave"))
		} else if _, esperada := esperadas[ref]; !esperada {
			itens = append(itens, naoEsperado(lancamento, chave.Competencia, "nenhuma cobrança esperada para o consentimento e a competência"))
		} else {
			casados[ref] = append(casados[ref], lancamento)
		}
	}
	for ref, cobranca := range esperadas {
		itens = append(itens, classificar(cobranca, casados[ref], agora))
	}
	slices.SortFunc(itens, compararItens)
	return Relatorio{Periodo: periodo, ConciliadoEm: agora.UTC(), Itens: itens, Totais: totalizar(itens)}, nil
}

func indexarCobrancas(periodo Periodo, cobrancas []agenda.Cobranca) (map[referencia]agenda.Cobranca, error) {
	esperadas := map[referencia]agenda.Cobranca{}
	for _, cobranca := range cobrancas {
		if !periodo.Contem(cobranca.DataNominal) {
			continue
		}
		ref := referenciaDe(cobranca.ConsentimentoID, cobranca.DataNominal)
		if _, repetida := esperadas[ref]; repetida {
			return nil, &consentimento.ErroValidacao{
				Campo:  "cobrancas",
				Motivo: fmt.Sprintf("mais de uma cobrança esperada para %s em %s", ref.consentimentoID, ref.competencia),
			}
		}
		esperadas[ref] = cobranca
	}
	return esperadas, nil
}

// semRepeticao descarta linhas reimportadas (mesma transação, mesmos dados).
// A mesma transação com dados diferentes invalida o extrato: não há como
// saber qual linha vale. A saída vem ordenada por transação.
func semRepeticao(extrato []Lancamento) ([]Lancamento, error) {
	porTransacao := map[string]Lancamento{}
	for _, lancamento := range extrato {
		if lancamento.TransacaoID == "" {
			return nil, &consentimento.ErroValidacao{Campo: "transacaoId", Motivo: "obrigatório em todo lançamento"}
		}
		lancamento.Data = lancamento.Data.UTC()
		anterior, repetida := porTransacao[lancamento.TransacaoID]
		if repetida && anterior != lancamento {
			return nil, &consentimento.ErroValidacao{
				Campo:  "transacaoId",
				Motivo: fmt.Sprintf("transação %s aparece com dados diferentes no extrato", lancamento.TransacaoID),
			}
		}
		porTransacao[lancamento.TransacaoID] = lancamento
	}
	lancamentos := make([]Lancamento, 0, len(porTransacao))
	for _, lancamento := range porTransacao {
		lancamentos = append(lancamentos, lancamento)
	}
	slices.SortFunc(lancamentos, func(a, b Lancamento) int { return strings.Compare(a.TransacaoID, b.TransacaoID) })
	return lancamentos, nil
}

// classificar dá uma única classe à cobrança. Com mais de um problema vale o
// mais grave: duplicado, depois valor, depois data.
func classificar(cobranca agenda.Cobranca, lancamentos []Lancamento, agora time.Time) Item {
	item := Item{
		Classe:                ClasseConciliado,
		DebitoID:              cobranca.ID,
		ConsentimentoID:       cobranca.ConsentimentoID,
		Competencia:           agenda.DataCivil(cobranca.DataNominal),
		ValorEsperadoCentavos: cobranca.ValorPrevistoCentavos,
	}
	for _, lancamento := range lancamentos {
		item.ValorRecebidoCentavos += lancamento.ValorCentavos
		item.Transacoes = append(item.Transacoes, lancamento.TransacaoID)
	}
	fimDaJanela := agenda.DataCivil(cobranca.JanelaFim)
	switch {
	case len(lancamentos) == 0 && !agenda.DataCivil(agora).After(fimDaJanela):
		item.Classe = ClassePendente
		item.Motivo = fmt.Sprintf("sem lançamento, com janela aberta até %s", fimDaJanela.Format(time.DateOnly))
	case len(lancamentos) == 0:
		item.Classe = ClasseAusente
		item.Motivo = fmt.Sprintf("sem lançamento no extrato; janela encerrada em %s", fimDaJanela.Format(time.DateOnly))
	case len(lancamentos) > 1:
		item.Classe = ClasseDuplicado
		item.Motivo = fmt.Sprintf("%d transações para a mesma cobrança: esperado %d centavos, recebido %d",
			len(lancamentos), item.ValorEsperadoCentavos, item.ValorRecebidoCentavos)
	case item.ValorRecebidoCentavos != item.ValorEsperadoCentavos:
		item.Classe = ClasseValorDivergente
		item.Motivo = fmt.Sprintf("esperado %d centavos, recebido %d", item.ValorEsperadoCentavos, item.ValorRecebidoCentavos)
	case !entreDatas(lancamentos[0].Data, cobranca.DataPrevista, cobranca.JanelaFim):
		item.Classe = ClasseDataDivergente
		item.Motivo = fmt.Sprintf("lançamento em %s, fora da janela de %s a %s", lancamentos[0].Data.Format(time.DateOnly),
			agenda.DataCivil(cobranca.DataPrevista).Format(time.DateOnly), fimDaJanela.Format(time.DateOnly))
	}
	return item
}

func naoEsperado(lancamento Lancamento, competencia time.Time, motivo string) Item {
	return Item{
		Classe:                ClasseNaoEsperado,
		ConsentimentoID:       lancamento.ConsentimentoID,
		Competencia:           competencia,
		ValorRecebidoCentavos: lancamento.ValorCentavos,
		Chave:                 lancamento.Chave,
		Transacoes:            []string{lancamento.TransacaoID},
		Motivo:                motivo,
	}
}

// compararItens ordena por competência, consentimento, débito e transação.
func compararItens(a, b Item) int {
	return cmp.Or(
		a.Competencia.Compare(b.Competencia),
		strings.Compare(a.ConsentimentoID, b.ConsentimentoID),
		strings.Compare(a.DebitoID, b.DebitoID),
		slices.Compare(a.Transacoes, b.Transacoes),
	)
}

func totalizar(itens []Item) Totais {
	totais := Totais{PorClasse: map[Classe]Total{}}
	for _, item := range itens {
		daClasse := totais.PorClasse[item.Classe]
		if item.Classe == ClasseNaoEsperado {
			daClasse.somar(item.ValorRecebidoCentavos)
		} else {
			daClasse.somar(item.ValorEsperadoCentavos)
			totais.Esperado.somar(item.ValorEsperadoCentavos)
			totais.Recebido.Quantidade += len(item.Transacoes)
			totais.Recebido.ValorCentavos += item.ValorRecebidoCentavos
		}
		if item.Classe == ClasseDuplicado {
			totais.ExcedenteDuplicadoCentavos += item.ValorRecebidoCentavos - item.ValorEsperadoCentavos
		}
		totais.PorClasse[item.Classe] = daClasse
	}
	return totais
}
