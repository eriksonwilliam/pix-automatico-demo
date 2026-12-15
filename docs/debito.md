# Débito: execução simulada, estados e retentativas

O débito é a execução simulada de uma cobrança da agenda. Há no máximo um
débito por cobrança, e ele usa o mesmo ID da cobrança
(`<consentimentoID>/<sequência>`). Não existe débito real: o processador é
uma simulação com saldos fictícios.

## Dados

- valor e janela de tentativa, vindos da cobrança;
- `Politica{MaxTentativas, Intervalo}`, informada ao agendar e validada
  (`MaxTentativas >= 1`, `Intervalo > 0`), sem valor padrão;
- estado, tentativas e trilha de estados.

A janela vai de 00:00 UTC da data prevista até o fim do dia `JanelaFim`:
`[abertura, encerramento)`.

## Estados

| Estado        | Significado                                      | Final |
|---------------|--------------------------------------------------|-------|
| `AGENDADO`    | aguardando a próxima tentativa                   | não   |
| `PROCESSANDO` | tentativa em andamento, ou com resultado indeterminado | não |
| `CONCLUIDO`   | débito feito                                     | sim   |
| `RECUSADO`    | recusa definitiva, tentativas esgotadas ou consentimento sem autorizar | sim |
| `EXPIRADO`    | a janela terminou sem conclusão                  | sim   |

```mermaid
stateDiagram-v2
    [*] --> AGENDADO: Agendar
    AGENDADO --> PROCESSANDO: IniciarTentativa
    AGENDADO --> RECUSADO: BloquearTentativa (consentimento não autoriza)
    AGENDADO --> EXPIRADO: Expirar (janela encerrada)
    PROCESSANDO --> CONCLUIDO: sucesso
    PROCESSANDO --> RECUSADO: recusa definitiva / tentativas esgotadas
    PROCESSANDO --> AGENDADO: falha temporária com tentativa e janela restantes
    PROCESSANDO --> EXPIRADO: falha temporária sem janela para a próxima
    CONCLUIDO --> [*]
    RECUSADO --> [*]
    EXPIRADO --> [*]
```

### Transições proibidas

- qualquer operação a partir de um estado final (`ErrTransicaoInvalida`);
- iniciar, bloquear ou expirar em `PROCESSANDO` (`ErrTentativaEmAndamento`);
- tentar antes da abertura (`ErrForaDaJanela`), a partir do encerramento
  (`ErrJanelaEncerrada`) ou antes de `Intervalo` desde o início da tentativa
  anterior (`ErrAntesDoIntervalo`);
- registrar resultado sem tentativa aberta, ou duas vezes na mesma tentativa;
- expirar com a janela aberta.

Operação recusada não altera estado, tentativas nem trilha.

## Tentativas

Cada tentativa é um registro auditável:
`Tentativa{Numero, IniciadaEm, ConcluidaEm, Resultado, Motivo, Detalhe}`.

| Resultado                      | Efeito                                         |
|--------------------------------|------------------------------------------------|
| `SUCESSO`                      | `CONCLUIDO`                                    |
| `RECUSA_DEFINITIVA`            | `RECUSADO`, sem retentativa                    |
| `FALHA_TEMPORARIA`             | retentativa, se couber (ver abaixo)            |
| `BLOQUEADA_PELO_CONSENTIMENTO` | `RECUSADO`; o processador não é chamado        |
| `INDETERMINADO`                | continua `PROCESSANDO`, sem retentativa        |

Motivos fictícios:

- temporários: `SALDO_INSUFICIENTE` e `INDISPONIBILIDADE_SIMULADA`;
- definitivo: `CONTA_ENCERRADA_FICTICIA`;
- `CONSENTIMENTO_NAO_AUTORIZA` (bloqueio), com o erro do consentimento em
  `Detalhe`;
- `RESULTADO_DESCONHECIDO` (indeterminado), com o erro do processador em
  `Detalhe`.

## Retentativa

Só falha temporária é retentada. Depois de uma falha temporária:

1. se as tentativas chegaram a `MaxTentativas`: `RECUSADO`
   (`TENTATIVAS_ESGOTADAS`);
2. senão, se a próxima tentativa (`IniciadaEm + Intervalo`) não cabe na
   janela: `EXPIRADO` (`JANELA_ENCERRADA`);
3. senão: volta para `AGENDADO`.

Se o limite e a janela se esgotam ao mesmo tempo, vale o limite: `RECUSADO`.

Antes de cada tentativa, o consentimento é consultado com
`AutorizarDebito(agora, valor)`. Se ele não autorizar (revogado, expirado,
valor acima do limite), a tentativa é registrada como bloqueada, o
processador não é chamado e o débito é recusado.

## Resultado indeterminado

Quando o processador responde com erro (timeout, falha de comunicação), não
se sabe se o débito saiu. Retentar poderia cobrar duas vezes. Por isso a
tentativa fica `INDETERMINADO`, o débito permanece em `PROCESSANDO` e nenhuma
nova tentativa é feita automaticamente. Resolver esse caso exige a chave de
idempotência, que é a próxima etapa.

## Como não se cobra duas vezes

1. **Um débito por cobrança**: agendar de novo a mesma cobrança devolve
   `ErrDebitoJaAgendado`.
2. **`PROCESSANDO` é gravado antes de chamar o processador.** Se a gravação
   falhar, o processador não é chamado.
3. **Controle otimista de versão**: das execuções concorrentes que leram o
   mesmo débito, só uma grava `PROCESSANDO`; as outras recebem
   `ErrConflitoDeVersao` ou `ErrTentativaEmAndamento` e não chamam o
   processador.
4. **Estado final e resultado indeterminado nunca voltam ao processador.**

Se a gravação do resultado falhar depois da chamada, o débito fica em
`PROCESSANDO` com a tentativa aberta: o mesmo tratamento do indeterminado.

## Execução

`Executar(ctx, debitoID)` faz no máximo uma tentativa no instante do relógio
injetado:

1. `AGENDADO` com a janela encerrada: expira, sem tentativa;
2. consentimento não autoriza: tentativa bloqueada, `RECUSADO`;
3. senão: grava `PROCESSANDO`, chama o processador e grava o resultado.

Não há agendador real; quem chama `Executar` decide quando.

## Processador simulado

`infrastructure/simulado` mantém saldos fictícios por pagador:

- conta encerrada fictícia: recusa definitiva;
- saldo menor que o valor: falha temporária (`SALDO_INSUFICIENTE`);
- `SimularIndisponibilidade(n)`: as próximas `n` chamadas respondem com falha
  temporária;
- contexto encerrado: erro, que vira resultado indeterminado;
- senão: debita o saldo e responde sucesso.

`Depositar` simula dinheiro que chega entre tentativas. As contas usadas nos
testes estão em `internal/debito/application/testdata/contas_ficticias.json`.

## Onde está no código

```
internal/debito/domain/                   Debito, Tentativa, Politica, estados, erros
internal/debito/application/              Agendar, Executar e portas
internal/debito/infrastructure/memoria/   repositório com controle de versão
internal/debito/infrastructure/simulado/  processador com saldos fictícios
```
