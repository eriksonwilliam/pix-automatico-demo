# Revogar precisa valer na hora do débito

Nota técnica sobre o consentimento na demo educacional de Pix Automático.
Todos os dados são fictícios e não há integração bancária.

## O problema

Uma cobrança recorrente é autorizada uma vez e executada muitas. Entre a
autorização e cada débito, o pagador pode revogar, a vigência pode acabar e o
valor pode mudar. Se a autorização for conferida só ao montar a agenda, uma
cobrança já agendada pode sair depois da revogação.

## A decisão

O consentimento é uma máquina de estados pequena:

```mermaid
stateDiagram-v2
    [*] --> PENDENTE: Criar
    PENDENTE --> ATIVO: Confirmar
    PENDENTE --> REVOGADO: Revogar
    PENDENTE --> EXPIRADO: Expirar
    ATIVO --> REVOGADO: Revogar
    ATIVO --> EXPIRADO: Expirar
    REVOGADO --> [*]
    EXPIRADO --> [*]
```

`REVOGADO` e `EXPIRADO` são finais: para voltar a cobrar, é preciso um
consentimento novo. Cada transição entra em uma trilha de auditoria, e uma
operação proibida devolve erro sem mudar nada.

A regra central é que **agendar não autoriza**. A agenda exige consentimento
ativo para ser gerada, mas cada execução consulta o consentimento de novo, com
o instante e o valor daquele débito.

A alternativa descartada foi cancelar os débitos futuros no momento da
revogação. Ela depende de a revogação encontrar todos os débitos pendentes, e
um que escape é cobrado. Com a conferência na execução, o débito esquecido é
bloqueado.

A mesma ideia vale para a vigência. O débito compara o instante com o fim da
vigência, e o bloqueio funciona mesmo que ninguém chame `Expirar`.

## Exemplo

Um consentimento mensal fictício tem cobranças de 12990 centavos em 02/03 e
02/04. A primeira é paga, o pagador revoga em 20/03 e a segunda, já agendada,
é executada mesmo assim:

```
02/03 09h CONCLUIDO: SUCESSO
02/04 09h RECUSADO: BLOQUEADA_PELO_CONSENTIMENTO
chamadas ao processador: 1
saldo fictício: 37010
01/03 CRIAR -> PENDENTE
01/03 CONFIRMAR -> ATIVO
20/03 REVOGAR -> REVOGADO
```

O processador foi chamado uma única vez. O bloqueio fica registrado como uma
tentativa, o que explica depois por que a cobrança não aconteceu.

Esta é a saída de `Example_revogacao`, em
[exemplos_test.go](../../internal/exemplos/exemplos_test.go).

## O caso menos óbvio

Um débito pode estar com resultado desconhecido, por timeout, quando a
revogação chega. Reenviar parece inofensivo, mas, se a requisição original
nunca chegou, o reenvio seria o primeiro débito, feito depois da revogação.

Por isso a demo não reenvia sem autorização. Ela espera o fim da janela e só
consulta o que aconteceu. O mecanismo de reenvio está no
[post sobre idempotência](02-idempotencia-e-retentativas.md).

## O que os testes mostram

- `TestMatrizDeTransicoes` cruza os estados com as operações, permitidas e
  proibidas.
- `TestRevogacaoBloqueiaDebitosFuturos` e
  `TestExpiracaoBloqueiaDebitosMesmoSemExpirarExplicito` cobrem os dois
  bloqueios.
- `TestIndeterminadoComConsentimentoRevogadoNaoReenvia` cobre o caso acima.

## Limitações

- É uma simulação para estudo. Estados, nomes e regras são escolhas desta
  demo e não descrevem as regras oficiais do Pix Automático.
- Não há identificação nem autenticação: a demo não verifica quem confirma ou
  revoga.
- Tudo fica em memória, em um único processo. A trilha se perde ao encerrar.
- Uma revogação que chega entre a conferência e a chamada ao processador não
  interrompe aquele débito.

## Código e issues

- Issues: [#1, consentimento](https://github.com/eriksonwilliam/pix-automatico-demo/issues/1)
  e [#2, agenda](https://github.com/eriksonwilliam/pix-automatico-demo/issues/2)
- PRs: [#7](https://github.com/eriksonwilliam/pix-automatico-demo/pull/7)
  e [#8](https://github.com/eriksonwilliam/pix-automatico-demo/pull/8)
- Código: [consentimento.go](../../internal/consentimento/domain/consentimento.go),
  [agenda.go](../../internal/agenda/domain/agenda.go)
  e [execução do débito](../../internal/debito/application/servico.go)
- Referência completa: [consentimento.md](../consentimento.md)
  e [agenda.md](../agenda.md)
