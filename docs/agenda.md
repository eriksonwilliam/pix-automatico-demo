# Agenda: recorrência e próximas datas de débito

A agenda calcula, a partir de um consentimento `ATIVO`, as próximas
cobranças: data prevista, janela de tentativa, valor previsto e limite
máximo autorizado. Ela é determinística e não é persistida; a mesma entrada
sempre produz a mesma agenda.

Todos os dados são fictícios, inclusive os feriados, como
"Dia Fictício da Fundação da Demo". Não há calendário bancário real.

## Entrada

- O consentimento: periodicidade, `IntervaloDias`, vigência `[inicio, fim)` e
  valor máximo.
- Um `Calendario`, com fins de semana e uma lista de feriados fictícios.
- `Parametros`: o valor previsto, fixo, e `JanelaDiasUteis`.
- `aPartirDe` e `quantidade`.

Todas as datas são dias civis em UTC, representados à meia-noite.

## Datas nominais

A data-âncora é o dia do início da vigência. A cobrança de sequência `n`
(começando em 1) tem a data nominal:

| Periodicidade   | Data nominal                         |
|-----------------|--------------------------------------|
| `SEMANAL`       | âncora + 7·(n−1) dias                |
| `PERSONALIZADA` | âncora + `IntervaloDias`·(n−1) dias  |
| `MENSAL`        | âncora + (n−1) meses                 |
| `TRIMESTRAL`    | âncora + 3·(n−1) meses               |
| `SEMESTRAL`     | âncora + 6·(n−1) meses               |
| `ANUAL`         | âncora + 12·(n−1) meses              |

Os meses são sempre contados **a partir da âncora**, nunca da cobrança
anterior. Se o mês não tem o dia da âncora, usa-se o último dia do mês:

- âncora em 31/01/2027, mensal: 28/02, 31/03, 30/04… (volta ao 31);
- âncora em 30/01/2028, mensal: 29/02/2028 (ano bissexto);
- âncora em 29/02/2028, anual: 28/02/2029, 28/02/2030, 28/02/2031, 29/02/2032.

## Dia útil

Sábado, domingo e feriado fictício não são dias úteis. Uma data nominal que
caia num deles passa para o **próximo dia útil**:

- domingo 28/02/2027 → segunda 01/03 é feriado fictício → terça 02/03;
- sexta 31/12/2027 é feriado fictício → fim de semana → segunda 03/01/2028.

Se a data prevista cair **no dia do fim da vigência ou depois**, a cobrança
é descartada e a agenda termina. Por exemplo, com fim em 03/01/2028, a
cobrança de 31/12/2027 que seria adiada para 03/01 não entra.

## Janela de tentativa

A janela vai da data prevista até `JanelaDiasUteis` dias úteis depois
(`JanelaFim`, inclusive). Ela também nunca alcança o dia do fim da vigência:
se faltarem dias, termina no último dia útil antes dele. Com
`JanelaDiasUteis = 0`, a janela é só a data prevista.

A agenda só calcula as datas. Quantas tentativas fazer dentro da janela, e
com que intervalo, é decisão da etapa de débito.

## Valor

O valor previsto é informado na geração e precisa ser `0 < valor <= máximo`.
Fora disso, a geração é recusada (`ErrValorAcimaDoLimite` ou
`ErroValidacao`) e nenhuma cobrança é produzida.

No momento do débito, `AutorizarDebito(agora, valor)` aplica a mesma regra
de novo, de modo que um valor acima do limite é rejeitado antes de qualquer
débito, mesmo que não tenha vindo da agenda.

## Cobrança duplicada

Cada cobrança tem `ID = <consentimentoID>/<sequência>`, derivado da
ocorrência e não de quando a agenda foi calculada. Por isso:

- recalcular a agenda devolve exatamente as mesmas cobranças;
- calcular a partir de uma data posterior, ou com quantidade menor, devolve
  um trecho da agenda completa, sem cobranças novas ou renumeradas.

Se um feriado longo empurrar duas ocorrências para o mesmo dia, elas
continuam sendo duas cobranças, com sequências distintas. A proteção contra
débito duplicado em retentativas fica na etapa de idempotência.

## Erros

| Situação                         | Erro                        |
|----------------------------------|-----------------------------|
| consentimento não está `ATIVO`   | `ErrConsentimentoNaoAtivo`  |
| valor previsto acima do máximo   | `ErrValorAcimaDoLimite`     |
| valor previsto zero ou negativo  | `ErroValidacao`             |
| `JanelaDiasUteis` negativa       | `ErroValidacao`             |
| `quantidade` menor que 1         | `ErroValidacao`             |

## Onde está no código

```
internal/agenda/domain/       calendário, datas, geração da agenda
internal/agenda/application/  ProximasCobrancas a partir de hoje
internal/agenda/domain/testdata/  feriados fictícios e tabela-ouro
```

A tabela-ouro (`agendas.json`) foi calculada por uma implementação
independente das mesmas regras e conferida à mão nos casos de borda.
