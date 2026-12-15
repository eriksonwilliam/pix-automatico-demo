# Conciliação: esperado versus extrato fictício

A conciliação compara as cobranças que a agenda previu para um período com
os lançamentos de um extrato fictício e aponta as divergências. Ela só
aponta: não corrige, não estorna e não faz ajuste contábil.

Todos os dados são fictícios. O extrato vem do processador simulado; não há
extrato bancário nem arquivo de instituição financeira.

## Entradas

- **Período**: intervalo de competências, com as duas pontas incluídas.
- **Cobranças esperadas**: as da agenda cuja data nominal (a competência)
  cai no período. O ID da cobrança é também o ID do débito.
- **Extrato**: um `Lancamento` por débito que saiu da conta fictícia, com
  `TransacaoID`, `Chave`, `ConsentimentoID`, valor em centavos e data.

O período seleciona pela competência, não pela data do pagamento. Uma
cobrança de 31/03 paga em 01/04, ainda na janela, aparece no relatório de
março.

## Casamento

O lançamento é casado pela chave de idempotência
(`consentimento:competência:tentativa`), sem considerar a tentativa, porque
todas as tentativas pagam a mesma cobrança. O consentimento do lançamento
precisa ser o mesmo da chave. Depois são conferidos o valor e a data.

Linhas com o mesmo `TransacaoID` e os mesmos dados são uma reimportação e
contam uma vez. O mesmo `TransacaoID` com dados diferentes, ou um lançamento
sem ele, invalida o extrato: a conciliação devolve erro e o relatório
anterior continua valendo.

## Classes

| Classe             | Quando                                                        | Divergência |
|--------------------|---------------------------------------------------------------|-------------|
| `CONCILIADO`       | um lançamento, com o valor previsto e dentro da janela        | não         |
| `PENDENTE`         | nenhum lançamento, e a janela ainda está aberta               | não         |
| `AUSENTE`          | nenhum lançamento, e a janela já encerrou                     | sim         |
| `DUPLICADO`        | duas ou mais transações para a mesma cobrança                 | sim         |
| `VALOR_DIVERGENTE` | um lançamento com valor diferente do previsto                 | sim         |
| `DATA_DIVERGENTE`  | um lançamento com o valor certo, mas fora da janela           | sim         |
| `NAO_ESPERADO`     | lançamento que não corresponde a nenhuma cobrança do período  | sim         |

Cada cobrança recebe uma única classe. Com mais de um problema vale o
primeiro nesta ordem: duplicado, valor, data. A janela vai da data prevista
até o fim do dia `JanelaFim`, em UTC.

`AUSENTE` não explica por que não houve débito. Saldo insuficiente, recusa e
consentimento revogado ficam registrados no próprio débito.

`NAO_ESPERADO` cobre três casos: não há cobrança para o consentimento e a
competência, o consentimento difere do da chave, ou a chave é ilegível. Sem
competência legível, o lançamento entra no período em que cai a sua data.

## Relatório

Cada item traz a classe, o motivo, o ID do débito, o consentimento, a
competência, os valores esperado e recebido e os IDs das transações. Em
`NAO_ESPERADO` não há débito, e a referência é a chave com a transação.
`Divergencias()` filtra só o que precisa de atenção.

Totais, em quantidade e centavos:

- `Esperado`: valor previsto de todas as cobranças do período.
- `PorClasse`: reparte o `Esperado` pelo valor previsto. `NAO_ESPERADO` soma
  o valor dos lançamentos e fica fora do `Esperado`.
- `Recebido`: lançamentos casados com alguma cobrança.
- `ExcedenteDuplicadoCentavos`: o que foi recebido além do previsto nas
  cobranças duplicadas.

Duas igualdades sempre valem: as classes, sem `NAO_ESPERADO`, somam o
`Esperado`; e `Recebido` mais `NAO_ESPERADO` somam os lançamentos do período.

## Reprocessamento

O cálculo é refeito do zero e não depende da ordem das entradas. É guardado
um relatório por período, e conciliar de novo substitui o anterior. Um
`PENDENTE` vira `CONCILIADO` ou `AUSENTE` ao reprocessar depois da janela.

Períodos diferentes têm relatórios independentes, mesmo que se sobreponham;
somar relatórios sobrepostos conta a mesma cobrança mais de uma vez.

## Onde está

```
internal/conciliacao/domain/                  casamento, classes e totais
internal/conciliacao/application/             caso de uso e portas
internal/conciliacao/infrastructure/memoria/  cobranças esperadas e relatórios
internal/debito/infrastructure/simulado/      fonte do extrato fictício
```
