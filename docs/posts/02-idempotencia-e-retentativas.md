# Timeout não é falha: retentar sem cobrar duas vezes

Nota técnica sobre idempotência na demo educacional de Pix Automático. Todos
os dados são fictícios e não há integração bancária.

## O problema

O processador não respondeu. O débito pode ter saído, com a resposta perdida
no caminho, ou a requisição pode nunca ter chegado. Repetir às cegas arrisca
cobrar duas vezes; desistir arrisca dar como não pago algo que foi pago.

## A decisão

A demo separa dois casos que costumam ser tratados como "deu erro":

- **Falha temporária** é uma resposta: o processador disse que não debitou,
  por exemplo por saldo insuficiente. A próxima tentativa é nova.
- **Indeterminado** é a falta de resposta. O reenvio precisa ser reconhecido
  como a mesma operação.

A diferença aparece na chave de idempotência, formada por consentimento,
competência e tentativa lógica:

| Situação                     | Chave                                     |
|------------------------------|-------------------------------------------|
| primeira tentativa           | `consentimento-ficticio-001:2027-03-02:1` |
| reenvio do indeterminado     | `consentimento-ficticio-001:2027-03-02:1` |
| nova tentativa após falha    | `consentimento-ficticio-001:2027-03-02:2` |

O processador simulado guarda a resposta de cada chave. Se ela se repete com
os mesmos dados, ele devolve a resposta original sem executar:

```mermaid
sequenceDiagram
    participant D as Débito
    participant P as Processador simulado
    D->>P: chave ...:1, 12990 centavos
    P->>P: debita a conta fictícia e guarda a resposta
    P--xD: resposta perdida
    Note over D: INDETERMINADO
    D->>P: reenvio da chave ...:1
    P-->>D: resposta original, sem debitar de novo
    Note over D: CONCLUIDO
```

A alternativa descartada foi uma chave nova a cada envio. Ela identifica
requisições, mas não a operação, e o reenvio depois do timeout debitaria de
novo. Usar uma só chave por cobrança também não serve: a resposta "saldo
insuficiente" ficaria guardada e a retentativa nunca seria executada.

Repetir a chave com dados diferentes é erro, não reuso. Depois do fim da
janela de tentativa, a demo não reenvia mais: só consulta a chave.

## Exemplo

A resposta do primeiro envio se perde e o débito é executado de novo uma hora
depois. No fim, a mesma cobrança é agendada com outro valor:

```
02/03 09h PROCESSANDO: INDETERMINADO
saldo fictício: 37010
02/03 10h CONCLUIDO: SUCESSO
saldo fictício: 37010
2 chamadas, 1 execução
chave consentimento-ficticio-001:2027-03-02:1, 1 reenvio
conflito de idempotência na chave consentimento-ficticio-001/1: valorCentavos era "12990" e veio "13000"
```

O saldo inicial era de 50000 centavos e só diminuiu uma vez. Na última linha
a chave é o ID da cobrança, porque o conflito foi no agendamento.

Esta é a saída de `Example_respostaPerdida`, em
[exemplos_test.go](../../internal/exemplos/exemplos_test.go).

## A chave também vence

Guardar respostas para sempre não é viável, então a chave tem prazo (TTL).
Vencida, ela é tratada como nova, e um reenvio tardio **debita outra vez**. O
prazo precisa cobrir com folga o tempo em que um reenvio ou uma consulta ainda
pode acontecer. A demo não tem valor padrão: quem configura precisa escolher.

`TestChaveVencidaDebitaDeNovo` reproduz essa cobrança dupla. Quem a encontra
depois é a [conciliação](03-conciliacao-esperado-e-realizado.md).

## O que os testes mostram

- `TestPropriedade_cadaCobrancaEhDebitadaNoMaximoUmaVez` sorteia 300 cenários
  com respostas perdidas, requisições que não chegam, indisponibilidade,
  depósitos e revogação. O TTL cobre a janela, e nenhuma cobrança é debitada
  mais de uma vez.
- `TestRequisicoesConcorrentesComAMesmaChave` envia a mesma chave em paralelo
  e confere que só uma requisição executa.
- `TestMesmaChaveComDadosDiferentesEhConflito` confere que o conflito não
  mexe no saldo.

## Limitações

- O armazém de chaves fica em memória e vale para um único processo. Não há
  lock distribuído nem chave que sobreviva a uma reinicialização.
- Não é "exactly once". A garantia depende de o processador respeitar a chave
  e de o TTL ser longo o bastante.
- O processador, os timeouts e os saldos são simulados. Um processador real
  pode se comportar de outra forma.

## Código e issues

- Issues: [#3, débito](https://github.com/eriksonwilliam/pix-automatico-demo/issues/3)
  e [#4, idempotência](https://github.com/eriksonwilliam/pix-automatico-demo/issues/4)
- PRs: [#9](https://github.com/eriksonwilliam/pix-automatico-demo/pull/9)
  e [#10](https://github.com/eriksonwilliam/pix-automatico-demo/pull/10)
- Código: [regra de reuso e conflito](../../internal/idempotencia/domain/idempotencia.go),
  [armazém de chaves](../../internal/idempotencia/infrastructure/memoria/armazem.go),
  [chave e tentativas](../../internal/debito/domain/debito.go)
  e [processador simulado](../../internal/debito/infrastructure/simulado/processador.go)
- Referência completa: [idempotencia.md](../idempotencia.md)
  e [debito.md](../debito.md)
