# Pix Automático — Demo

Demo educacional de Pix Automático com **dados fictícios**, criada para estudar o ciclo de consentimento, agenda e débito recorrente sem integração bancária real.

## Objetivo

Demonstrar, de forma simplificada e auditável, como uma cobrança recorrente autorizada pelo pagador pode ser modelada, agendada, executada e conciliada.

## Como funciona

```mermaid
flowchart LR
    C[Consentimento] -->|ativo| A[Agenda]
    A -->|cobranças| D[Débito]
    C -->|autoriza cada execução| D
    D -->|chave de idempotência| P[Processador simulado]
    P -->|extrato fictício| R[Conciliação]
    A -->|esperado| R
```

| Módulo        | O que faz                                                                 | Documentação                             |
|---------------|---------------------------------------------------------------------------|------------------------------------------|
| Consentimento | criação, confirmação, revogação e expiração, com trilha de auditoria       | [consentimento.md](docs/consentimento.md) |
| Agenda        | datas por periodicidade, dia útil, janela de tentativa e valor máximo      | [agenda.md](docs/agenda.md)               |
| Débito        | execução simulada, estados e retentativa só em falha temporária            | [debito.md](docs/debito.md)               |
| Idempotência  | chave por tentativa lógica, reuso da resposta original e conflito          | [idempotencia.md](docs/idempotencia.md)   |
| Conciliação   | esperado contra extrato fictício, com divergências e totais por período    | [conciliacao.md](docs/conciliacao.md)     |

Cada módulo fica em `internal/<módulo>`, separado em `domain` (regras puras), `application` (casos de uso e portas) e `infrastructure` (adapters em memória e o processador simulado), quando a camada é necessária. O projeto usa só a biblioteca padrão do Go.

## Como rodar

É preciso ter o Go na versão indicada em [go.mod](go.mod). Não há servidor nem interface: a demo é exercitada pelos testes e pelos exemplos.

```sh
# todos os testes, com cobertura
go test ./internal/... -cover

# só os exemplos de ponta a ponta citados nos posts
go test ./internal/exemplos -run Example -v
```

A [CI](.github/workflows/ci.yml) roda formatação, `go vet`, testes com detector de corrida e build, e falha se a cobertura ficar abaixo de 100%.

## Posts

Notas técnicas curtas sobre as decisões do projeto:

1. [Revogar precisa valer na hora do débito](docs/posts/01-consentimento-e-revogacao.md)
2. [Timeout não é falha: retentar sem cobrar duas vezes](docs/posts/02-idempotencia-e-retentativas.md)
3. [O total bateu e mesmo assim está errado](docs/posts/03-conciliacao-esperado-e-realizado.md)

## Limitações

- Tudo fica em memória, em um único processo: nada sobrevive ao fim da execução e não há garantia distribuída.
- Não há API HTTP, banco de dados nem agendador; quem chama decide quando executar.
- O processador, os saldos, os feriados e o extrato são simulados.
- Os estados e as regras são escolhas desta demo e não descrevem as regras oficiais do Pix Automático.

## Fora de escopo

- Integração real com bancos, PSPs ou Banco Central.
- Uso de dados pessoais, chaves Pix ou contas reais.
- Movimentação de dinheiro ou cobrança de terceiros.
- Recomendação financeira.

## Dados

Todos os nomes, documentos, valores, contas e eventos usados neste repositório são fictícios e servem apenas para fins de estudo e portfólio.

## Como acompanhar

As [issues](https://github.com/eriksonwilliam/pix-automatico-demo/issues?q=is%3Aissue) organizam o trabalho por tema, com objetivo, escopo, fora de escopo e critérios de aceite.

## Licença

[MIT](LICENSE).
