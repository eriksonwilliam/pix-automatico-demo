# Pix Automático — Demo

Demo educacional de Pix Automático com **dados fictícios**, criada para estudar o ciclo de consentimento, agenda e débito recorrente sem integração bancária real.

## Objetivo

Demonstrar, de forma simplificada e auditável, como uma cobrança recorrente autorizada pelo pagador pode ser modelada, agendada, executada e conciliada.

## Escopo

- Consentimento: criação, confirmação, revogação e expiração simulados.
- Agenda: recorrência, próxima data, valor máximo e janelas de tentativa.
- Débito: solicitação simulada, estados, retentativas e tratamento de saldo insuficiente.
- Idempotência: chaves únicas para evitar débitos duplicados em retentativas.
- Conciliação: comparação entre débitos esperados e resultados simulados.
- Posts: notas técnicas curtas sobre decisões e aprendizados do projeto.

## Fora de escopo

- Integração real com bancos, PSPs ou Banco Central.
- Uso de dados pessoais, chaves Pix ou contas reais.
- Movimentação de dinheiro ou cobrança de terceiros.

## Dados

Todos os nomes, documentos, valores, contas e eventos usados neste repositório são fictícios e servem apenas para fins de estudo e portfólio.

## Como acompanhar

As issues organizam o trabalho por tema, com objetivo, escopo, fora de escopo e critérios de aceite.
