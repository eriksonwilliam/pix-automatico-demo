package domain

import (
	"errors"
	"time"
)

// ErrRelatorioNaoEncontrado é devolvido quando o período nunca foi conciliado.
var ErrRelatorioNaoEncontrado = errors.New("relatório de conciliação não encontrado")

// Classe é o resultado da comparação de uma cobrança com o extrato.
type Classe string

const (
	ClasseConciliado      Classe = "CONCILIADO"
	ClassePendente        Classe = "PENDENTE"
	ClasseAusente         Classe = "AUSENTE"
	ClasseDuplicado       Classe = "DUPLICADO"
	ClasseValorDivergente Classe = "VALOR_DIVERGENTE"
	ClasseDataDivergente  Classe = "DATA_DIVERGENTE"
	// ClasseNaoEsperado é de lançamento sem cobrança, não de cobrança.
	ClasseNaoEsperado Classe = "NAO_ESPERADO"
)

// Divergente separa o que precisa de atenção: PENDENTE ainda pode ser pago.
func (c Classe) Divergente() bool {
	return c != ClasseConciliado && c != ClassePendente
}

// Lancamento é uma linha do extrato fictício: um débito que saiu da conta.
type Lancamento struct {
	TransacaoID string
	// Chave é a chave de idempotência da tentativa que gerou o débito.
	Chave           string
	ConsentimentoID string
	ValorCentavos   int64
	Data            time.Time
}

// Item é uma linha do relatório: uma cobrança esperada ou, em NAO_ESPERADO,
// um lançamento sem cobrança (aí DebitoID é vazio e a referência é a Chave).
type Item struct {
	Classe                Classe
	DebitoID              string
	ConsentimentoID       string
	Competencia           time.Time
	ValorEsperadoCentavos int64
	ValorRecebidoCentavos int64
	Chave                 string
	Transacoes            []string
	Motivo                string
}

type Total struct {
	Quantidade    int
	ValorCentavos int64
}

func (t *Total) somar(valorCentavos int64) {
	t.Quantidade++
	t.ValorCentavos += valorCentavos
}

// Totais do período, em centavos.
type Totais struct {
	// Esperado soma o valor previsto de todas as cobranças do período.
	Esperado Total
	// PorClasse reparte o Esperado pelo valor previsto. A exceção é
	// NAO_ESPERADO, que soma o valor dos lançamentos e fica fora do Esperado.
	PorClasse map[Classe]Total
	// Recebido soma os lançamentos casados com alguma cobrança.
	Recebido Total
	// ExcedenteDuplicadoCentavos é o que foi recebido além do previsto nas
	// cobranças duplicadas.
	ExcedenteDuplicadoCentavos int64
}

type Relatorio struct {
	Periodo      Periodo
	ConciliadoEm time.Time
	Itens        []Item
	Totais       Totais
}

// Divergencias devolve só os itens que precisam de atenção.
func (r Relatorio) Divergencias() []Item {
	var divergencias []Item
	for _, item := range r.Itens {
		if item.Classe.Divergente() {
			divergencias = append(divergencias, item)
		}
	}
	return divergencias
}
