# Consentimento: ciclo de vida da autorização recorrente

O consentimento é a autorização que o pagador dá a um recebedor para débitos
recorrentes. Ele registra o recebedor, o valor máximo (em centavos), a
periodicidade e a vigência, e guarda uma trilha de auditoria com cada mudança
de estado.

Todos os identificadores usados nesta demo são fictícios, por exemplo
`pagador-ficticio-001` e `recebedor-ficticio-academia`. Não há CPF, CNPJ,
chave Pix nem conta.

## Periodicidade

`SEMANAL`, `MENSAL`, `TRIMESTRAL`, `SEMESTRAL`, `ANUAL` ou `PERSONALIZADA`.
Na personalizada, `IntervaloDias` (maior ou igual a 1) define o espaçamento
entre cobranças; nas demais ele deve ser zero. O cálculo das datas está em
[agenda.md](agenda.md).

## Estados

| Estado     | Significado                                              | Final |
|------------|----------------------------------------------------------|-------|
| `PENDENTE` | Proposto pelo recebedor, aguardando confirmação do pagador | não   |
| `ATIVO`    | Confirmado pelo pagador; débitos podem ser autorizados   | não   |
| `REVOGADO` | Encerrado por uma das partes                             | sim   |
| `EXPIRADO` | Fim da vigência atingido                                 | sim   |

```mermaid
stateDiagram-v2
    [*] --> PENDENTE: Criar
    PENDENTE --> ATIVO: Confirmar (agora < fim)
    PENDENTE --> REVOGADO: Revogar (agora < fim)
    PENDENTE --> EXPIRADO: Expirar (agora >= fim)
    ATIVO --> REVOGADO: Revogar (agora < fim)
    ATIVO --> EXPIRADO: Expirar (agora >= fim)
    REVOGADO --> [*]
    EXPIRADO --> [*]
```

## Transições

A vigência é o intervalo semiaberto `[inicio, fim)`. O fim é obrigatório.

| De         | Operação    | Condição          | Para       |
|------------|-------------|-------------------|------------|
| —          | `Criar`     | dados válidos e `fim > agora` | `PENDENTE` |
| `PENDENTE` | `Confirmar` | `agora < fim`     | `ATIVO`    |
| `PENDENTE` | `Revogar`   | `agora < fim`     | `REVOGADO` |
| `PENDENTE` | `Expirar`   | `agora >= fim`    | `EXPIRADO` |
| `ATIVO`    | `Revogar`   | `agora < fim`     | `REVOGADO` |
| `ATIVO`    | `Expirar`   | `agora >= fim`    | `EXPIRADO` |

### Proibidas

Toda combinação fora da tabela acima é recusada com `ErroTransicao`
(`errors.Is(err, ErrTransicaoInvalida)`), sem alterar estado nem trilha:

- qualquer operação a partir de `REVOGADO` ou `EXPIRADO`;
- `Confirmar` a partir de `ATIVO` (confirmar duas vezes);
- `Confirmar` ou `Revogar` com `agora >= fim`: a autorização já não vale, o
  caminho é `Expirar`;
- `Expirar` com `agora < fim`.

Não existe operação que volte de `ATIVO` para `PENDENTE`.

## Bloqueio de débitos

`AutorizarDebito(agora, valorCentavos)` é a verificação que a etapa de
débito deve chamar antes de cobrar. Ela não altera o consentimento e só
devolve `nil` quando:

- o estado é `ATIVO`;
- `inicio <= agora < fim`; e
- `0 < valorCentavos <= valorMaximoCentavos`.

| Situação                               | Erro                        |
|----------------------------------------|-----------------------------|
| `PENDENTE`                             | `ErrConsentimentoPendente`  |
| `REVOGADO`                             | `ErrConsentimentoRevogado`  |
| `EXPIRADO`                             | `ErrConsentimentoExpirado`  |
| `ATIVO` com `agora >= fim`             | `ErrConsentimentoExpirado`  |
| `ATIVO` com `agora < inicio`           | `ErrForaDaVigencia`         |
| valor acima do máximo                  | `ErrValorAcimaDoLimite`     |
| valor zero ou negativo                 | `ErroValidacao`             |

A expiração bloqueia débitos mesmo que `Expirar` nunca seja chamado: a
vigência é conferida em toda autorização. `Expirar` existe para que o fim
da vigência fique registrado na trilha.

As checagens são feitas nessa ordem: estado, vigência, valor. A regra de
valor também está exposta como `ValidarValor`, usada pela agenda para
rejeitar um valor previsto acima do limite já na geração.

## Trilha de auditoria

Cada transição acrescenta um `Evento{Operacao, De, Para, Instante}`, com o
instante em UTC. A trilha é uma cadeia contínua: o primeiro evento é a
criação (`De` vazio), o `De` de cada evento é o `Para` do anterior e o último
`Para` é o estado atual. Nenhum evento é registrado depois de um estado final.

## Onde está no código

```
internal/consentimento/domain/                  entidade, estados, erros
internal/consentimento/application/             casos de uso e portas
internal/consentimento/infrastructure/memoria/  repositório em memória
```
