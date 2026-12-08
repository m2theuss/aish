# Spec Delta: terminal-image-paste

## MODIFIED Requirements

### Requirement: Agent capability declared per profile
Cada perfil de agente e o bloco `fallback` em `agents.json` SHALL declarar `image_paste` (`path` ou `none`), sem mapa fixo de nomes no código. Perfis personalizados ou binários resolvidos por fallback (`GetOrFallback`) sem `image_paste` explícito SHALL usar o modo do `fallback` (padrão `path`), enquanto `none` bloqueia a colagem de imagem. Valores desconhecidos SHALL tornar o perfil inválido.

#### Scenario: Agente genérico ou fallback aceita colagem de imagem no workspace
- **WHEN** o usuário cola uma imagem PNG ou JPEG em um agente genérico invocado via `@qualquer-cli` (ou perfil customizado sem bloqueio `none`)
- **THEN** a imagem é salva em `images/` no workspace da aba e seu caminho é inserido no prompt do agente

#### Scenario: Agente que não aceita imagem por caminho
- **WHEN** o usuário cola uma imagem em uma sessão cujo perfil declara `image_paste` igual a `none`
- **THEN** nenhum arquivo é criado, nada é inserido no prompt e um aviso informa que o agente não aceita imagem colada

#### Scenario: Valor inválido
- **WHEN** um perfil ou o bloco `fallback` declara `image_paste` com um valor desconhecido
- **THEN** a validação do perfil o recusa com uma mensagem que cita o valor
