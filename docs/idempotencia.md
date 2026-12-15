# Idempotência: evitar débito duplicado em retentativas

Repetir uma requisição de débito, por timeout ou por execução concorrente,
não pode gerar um segundo débito. Isso é garantido por uma chave de
idempotência, que acompanha cada envio ao processador, e por um armazém que
lembra o que foi feito com cada chave.

Todos os dados são fictícios.

## Chave

```
<consentimentoID>:<competência>:<tentativa lógica>
consentimento-ficticio-001:2027-02-28:1
```

- **competência**: a data nominal da cobrança, ou seja, o período que ela
  paga;
- **tentativa lógica**: o número da tentativa do débito.

| Situação                                         | Chave         |
|--------------------------------------------------|---------------|
| primeira tentativa                               | `...:1`       |
| reenvio depois de resultado indeterminado        | **a mesma**   |
| nova tentativa depois de falha temporária        | `...:2`, `...:3`, … |

A falha temporária é uma resposta conhecida: o processador disse que não
debitou. Por isso a tentativa seguinte é nova e ganha chave nova. Já o
indeterminado não sabe se debitou, então o reenvio precisa ser reconhecido
como a mesma operação.

## Reuso da resposta original

O processador simulado consulta o armazém antes de executar. A reserva é
atômica: de requisições simultâneas com a mesma chave, só uma executa.

| Situação da chave                     | Resultado                                      |
|---------------------------------------|------------------------------------------------|
| nunca vista (ou vencida)              | reserva `EM_ANDAMENTO`, executa e grava a resposta |
| concluída, mesmos dados               | devolve **a resposta original**, com o mesmo `TransacaoID`, sem executar |
| em andamento, mesmos dados            | `ErrRequisicaoEmAndamento`                     |
| qualquer estado, dados diferentes     | `ErroConflito` (`ErrConflitoIdempotencia`)     |

A resposta guardada vale para a chave, inclusive falha temporária. Repetir a
mesma chave depois de um depósito ainda devolve `SALDO_INSUFICIENTE`: quem
quer tentar de novo usa a próxima tentativa lógica.

## Conflito

Os dados comparados formam a **impressão** da requisição: débito,
consentimento, pagador, recebedor e valor. Se a mesma chave chegar com
qualquer um deles diferente, nada é executado e o erro aponta o campo:

```
conflito de idempotência na chave consentimento-ficticio-001:2027-02-28:1:
valorCentavos era "12990" e veio "13000"
```

O mesmo vale para agendar: agendar de novo a mesma cobrança com os mesmos
dados devolve o débito existente; com valor, competência, janela ou política
diferentes, devolve `ErroConflito`.

## Retentativa após timeout

Do lado de quem chama, timeout, "em andamento" e
[tentativa abandonada](debito.md) são **resultado
indeterminado**. O débito fica em `PROCESSANDO` e:

- **dentro da janela**, a próxima execução reenvia a mesma chave:
  - se a requisição original foi executada e só a resposta se perdeu, volta a
    resposta original e nada é debitado de novo;
  - se a requisição original nunca chegou, ela é executada agora, uma vez.
- **depois da janela**, só se consulta a chave, sem executar:
  - encontrada: vale a resposta original;
  - não encontrada: o débito vai para `EXPIRADO`. Com o TTL bem configurado,
    isso significa que o processador nunca recebeu a requisição; se a chave
    venceu, não dá para saber (ver o risco abaixo).

## Expiração da chave

O TTL é um parâmetro obrigatório do armazém, sem valor padrão. Chave vencida
é tratada como nova: deixa de ser encontrada na consulta, e uma requisição
com ela executa de novo, mesmo com dados diferentes.

**Risco:** se o TTL for menor que o tempo em que uma requisição ainda pode
ser repetida (a janela de tentativa mais o horizonte de consulta), um reenvio
tardio debita de novo, e uma consulta tardia conclui que nada aconteceu. Por
isso o TTL tem que cobrir com folga esse tempo; os testes usam 7 dias. O
teste `TestChaveVencidaDebitaDeNovo` mostra o débito duplicado que acontece
quando essa regra é violada, e é a [conciliação](conciliacao.md) que detecta
esse duplicado.

## Fora daqui

Garantias distribuídas de produção, como lock distribuído, persistência
durável das chaves ou "exactly once" real. O armazém é em memória e vale
para um único processo.

## Onde está no código

```
internal/idempotencia/domain/                  Impressao, Registro, Avaliar, Comparar, erros
internal/idempotencia/infrastructure/memoria/  armazém com reserva atômica e TTL
internal/debito/domain/                        Chave, tentativa lógica, retomada e consulta
internal/debito/application/                   Executar reenvia ou consulta; Agendar idempotente
internal/debito/infrastructure/simulado/       processador idempotente por chave
```
