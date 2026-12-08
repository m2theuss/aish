# Spec Delta

## ADDED Requirements

### Requirement: Campo declarativo de sandbox por perfil
Cada perfil e o bloco `fallback` de `agents.json` SHALL aceitar o campo opcional `sandbox` com valores `strict`, `standard` ou `off`, e o valor efetivo SHALL ser `strict` quando omitido.

#### Scenario: Valor efetivo padrão
- **WHEN** um perfil não declara `sandbox`
- **THEN** o nível efetivo resolvido é `strict`

#### Scenario: Agente de fallback
- **WHEN** o usuário invoca um binário via `fallback` sem `sandbox` declarado
- **THEN** o agente roda em `strict`

#### Scenario: Valor desconhecido rejeitado
- **WHEN** um perfil declara `sandbox: "paranoid"`
- **THEN** a validação falha com `ErrInvalidProfile`
