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
    PROCESSANDO --> PROCESSANDO: resultado indeterminado / reenvio da mesma chave
    PROCESSANDO --> EXPIRADO: consulta depois da janela não encontra a chave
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
`Tentativa{Numero, Chave, Reenvios, IniciadaEm, ConcluidaEm, Resultado, Motivo, Detalhe, TransacaoID}`.
`Chave` é a chave de idempotência da tentativa lógica e `TransacaoID`
identifica a execução no processador (ver [idempotencia.md](idempotencia.md)).

| Resultado                      | Efeito                                         |
|--------------------------------|------------------------------------------------|
| `SUCESSO`                      | `CONCLUIDO`                                    |
| `RECUSA_DEFINITIVA`            | `RECUSADO`, sem retentativa                    |
| `FALHA_TEMPORARIA`             | retentativa, se couber (ver abaixo)            |
| `BLOQUEADA_PELO_CONSENTIMENTO` | `RECUSADO`; o processador não é chamado        |
| `INDETERMINADO`                | continua `PROCESSANDO`; reenvio da mesma chave ou consulta |
| `NAO_RECEBIDO_PELO_PROCESSADOR`| `EXPIRADO`; a consulta não encontrou a chave   |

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

Quando o processador responde com erro (timeout, falha de comunicação,
requisição com a mesma chave em andamento), ou quando o resultado não chega a
ser registrado (ver abaixo), não se sabe se o débito saiu. A tentativa fica
`INDETERMINADO` e o débito permanece em `PROCESSANDO`. A
resolução usa a chave de idempotência, descrita em
[idempotencia.md](idempotencia.md):

- **dentro da janela**, a próxima execução reenvia **a mesma chave**, como a
  mesma tentativa lógica: não consome tentativa nem espera o intervalo, mas
  exige o consentimento autorizando, porque o reenvio pode executar pela
  primeira vez. Sem autorização, nada é enviado e o débito aguarda o fim da
  janela;
- **depois da janela**, não se reenvia: só se consulta a chave. Encontrada,
  vale a resposta original; não encontrada, o débito vai para `EXPIRADO`.

### Tentativa abandonada

`PROCESSANDO` é gravado antes de chamar o processador. Se a execução parar
depois disso, ou se a gravação do resultado falhar, a tentativa fica aberta,
sem resultado. Esse registro é igual ao de uma tentativa ainda em andamento;
o que as separa é o tempo.

`NovoServico` recebe um `prazoResposta`, obrigatório e sem valor padrão,
contado do último envio ou reenvio da chave:

- **antes do prazo**, a tentativa é considerada em andamento e `Executar`
  devolve `ErrTentativaEmAndamento`, dentro ou fora da janela;
- **a partir do prazo**, ela é tratada como `INDETERMINADO` e segue as regras
  acima, inclusive a de exigir o consentimento para reenviar.

Se a execução original ainda responder depois da retomada, ela perde no
controle de versão (`ErrConflitoDeVersao`), e a chave impede o segundo débito.

**Risco:** o prazo precisa ser maior que o tempo máximo de uma ida ao
processador. Se for menor, uma consulta depois da janela pode não encontrar a
chave, levar o débito a `EXPIRADO` e a requisição atrasada ainda debitar. O TTL
da chave também precisa cobrir a janela, esse prazo e o tempo até alguém
chamar `Executar` de novo.

## Como não se cobra duas vezes

1. **Um débito por cobrança**: agendar de novo a mesma cobrança com os
   mesmos dados devolve o débito existente; com dados diferentes, devolve
   `ErroConflito` (`ErrConflitoIdempotencia`) apontando o campo.
2. **`PROCESSANDO` é gravado antes de chamar o processador.** Se a gravação
   falhar, o processador não é chamado.
3. **Controle otimista de versão**: das execuções concorrentes que leram o
   mesmo débito, só uma grava `PROCESSANDO`; as outras recebem
   `ErrConflitoDeVersao` ou `ErrTentativaEmAndamento` e não chamam o
   processador.
4. **Estado final nunca volta ao processador**, e o indeterminado só volta
   com a mesma chave.
5. **O processador é idempotente por chave**: repetir a chave devolve a
   resposta original sem executar de novo.

Se a gravação do resultado falhar depois da chamada, a tentativa é retomada
como abandonada, com a mesma chave, depois do prazo de resposta.

## Execução

`Executar(ctx, debitoID)` faz no máximo uma ida ao processador no instante
do relógio injetado:

1. tentativa aberta: depois do prazo de resposta, passa a indeterminada; antes
   dele, devolve `ErrTentativaEmAndamento`;
2. indeterminado com a janela encerrada: consulta a chave;
3. `AGENDADO` com a janela encerrada: expira, sem tentativa;
4. indeterminado dentro da janela: reenvia a mesma chave, se o consentimento
   autorizar;
5. consentimento não autoriza: tentativa bloqueada, `RECUSADO`;
6. senão: grava `PROCESSANDO`, chama o processador e grava o resultado.

Não há agendador real; quem chama `Executar` decide quando.

## Processador simulado

`infrastructure/simulado` mantém saldos fictícios por pagador e é
idempotente por chave (ver [idempotencia.md](idempotencia.md)):

- conta encerrada fictícia: recusa definitiva;
- saldo menor que o valor: falha temporária (`SALDO_INSUFICIENTE`);
- `SimularIndisponibilidade(n)`: as próximas `n` chamadas respondem com falha
  temporária;
- contexto encerrado: erro, que vira resultado indeterminado;
- `NaoReceberProximas(n)`: a requisição se perde antes de chegar;
- `PerderProximasRespostas(n)`: o débito acontece, mas a resposta se perde;
- senão: debita o saldo e responde sucesso.

`Lancamentos` devolve o extrato fictício, com uma linha por débito que saiu
da conta; é a entrada da [conciliação](conciliacao.md).

`Depositar` simula dinheiro que chega entre tentativas. As contas usadas nos
testes estão em `internal/debito/application/testdata/contas_ficticias.json`.

## Onde está no código

```
internal/debito/domain/                   Debito, Tentativa, Politica, estados, erros
internal/debito/application/              Agendar, Executar e portas
internal/debito/infrastructure/memoria/   repositório com controle de versão
internal/debito/infrastructure/simulado/  processador com saldos fictícios
```
