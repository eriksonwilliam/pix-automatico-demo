# O total bateu e mesmo assim está errado

Nota técnica sobre conciliação na demo educacional de Pix Automático. Todos
os dados são fictícios e não há extrato bancário.

## O problema

A agenda diz o que deveria ser cobrado. O extrato diz o que saiu da conta.
Comparar só os totais esconde erros que se compensam: uma cobrança que faltou
e outra feita em dobro, de mesmo valor, deixam a soma certa.

## A decisão

A demo compara cobrança por cobrança. O lançamento é ligado à cobrança pela
chave de idempotência, que traz o consentimento e a competência. Depois são
conferidos a quantidade de transações, o valor e a data:

```mermaid
flowchart TD
    L[Lançamento do extrato fictício] --> E{Há cobrança esperada?}
    E -- não --> NE[NAO_ESPERADO]
    C[Cobrança da agenda] --> Q{Quantas transações?}
    E -- sim --> Q
    Q -- nenhuma --> J{Janela aberta?}
    J -- sim --> P[PENDENTE]
    J -- não --> A[AUSENTE]
    Q -- duas ou mais --> D[DUPLICADO]
    Q -- uma --> V{Valor previsto?}
    V -- não --> VD[VALOR_DIVERGENTE]
    V -- sim --> T{Dentro da janela?}
    T -- não --> DD[DATA_DIVERGENTE]
    T -- sim --> OK[CONCILIADO]
```

Três escolhas evitam alarme falso:

- **`PENDENTE` não é `AUSENTE`.** Enquanto a janela está aberta, a cobrança
  ainda pode ser paga.
- **O período é o da competência, não o do pagamento.** Uma cobrança de 31/03
  paga em 01/04, ainda na janela, concilia em março.
- **Linha repetida não é cobrança repetida.** O mesmo ID de transação,
  importado duas vezes, conta uma vez. Duplicado exige transações diferentes.

A alternativa descartada foi casar por valor e data, sem a chave. Duas
cobranças do mesmo valor no mesmo dia seriam indistinguíveis.

## Exemplo

São três pagadores fictícios, com uma cobrança de 12990 centavos cada. O
primeiro paga, o segundo não tem saldo e o terceiro é cobrado duas vezes,
porque o exemplo usa de propósito um TTL de uma hora, menor que a janela:

```
02/03 09h CONCLUIDO: SUCESSO
02/03 09h AGENDADO: FALHA_TEMPORARIA
02/03 09h PROCESSANDO: INDETERMINADO
02/03 11h CONCLUIDO: SUCESSO
consentimento-ficticio-001/1 CONCILIADO
consentimento-ficticio-002/1 AUSENTE
consentimento-ficticio-003/1 DUPLICADO
AUSENTE: sem lançamento no extrato; janela encerrada em 2027-03-04
DUPLICADO: 2 transações para a mesma cobrança: esperado 12990 centavos, recebido 25980
esperado: 38970
recebido: 38970
excedente duplicado: 12990
```

Esperado e recebido são iguais, e duas das três cobranças têm problema. Para
o módulo de débito, o terceiro caso terminou como `CONCLUIDO`, sem erro; só a
comparação com o extrato mostra a segunda cobrança.

Esta é a saída de `Example_conciliacao`, em
[exemplos_test.go](../../internal/exemplos/exemplos_test.go).

## Reprocessar sem duplicar

O relatório é recalculado do zero e substitui o anterior do mesmo período. O
resultado não depende da ordem das linhas. Se o extrato for inválido, a
conciliação devolve erro e o relatório anterior continua valendo.

## O que os testes mostram

- `TestMassaFicticiaBateComOsTotais` usa uma
  [massa fictícia](../../internal/conciliacao/domain/testdata/conciliacao.json)
  de 14 cobranças e 20 linhas de extrato, que passa pelas sete classes.
- `TestPropriedade_totaisFecham` sorteia 300 extratos e confere que nenhum
  centavo some nem conta duas vezes.
- `TestPropriedade_ordemEReimportacaoNaoMudamORelatorio` embaralha e
  reimporta o extrato 300 vezes, sempre com o mesmo relatório.

## Limitações

- O extrato vem do processador simulado, que já traz a chave de idempotência.
  Um extrato real pode não trazer, e o casamento seria mais difícil.
- A conciliação só aponta divergências. Não estorna, não corrige e não faz
  ajuste contábil.
- `AUSENTE` não diz o motivo; saldo insuficiente ou revogação estão no
  registro do débito.
- Os relatórios ficam em memória, um por período, sem histórico das versões
  anteriores.

## Código e issue

- Issue: [#5, conciliação](https://github.com/eriksonwilliam/pix-automatico-demo/issues/5)
- PR: [#11](https://github.com/eriksonwilliam/pix-automatico-demo/pull/11)
- Código: [conciliacao.go](../../internal/conciliacao/domain/conciliacao.go),
  [relatorio.go](../../internal/conciliacao/domain/relatorio.go)
  e [serviço](../../internal/conciliacao/application/servico.go)
- Referência completa: [conciliacao.md](../conciliacao.md)
