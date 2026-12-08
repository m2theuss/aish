# Proposal

## Why

A barra horizontal de agentes ocupa uma linha inteira da aba, corta nomes quando há várias sessões e não mostra de forma clara qual sessão está ativa ou suspensa. Um seletor no canto da aba libera a linha e escala para muitas sessões.

## What Changes

- Remove a barra horizontal de agentes (`layoutAgentsBar`) e a linha que ela ocupa entre a barra da sessão e o terminal.
- Adiciona um seletor de sessões de agente no canto da aba (barra da sessão, ao lado do botão de modo). Fechado, mostra a quantidade de sessões e o indicador da sessão em primeiro plano; aberto, mostra uma lista flutuante.
- Cada item da lista mostra a cor da sessão, o nome e o estado: ativo em verde, suspenso em amarelo.
- Ao passar o mouse sobre um item, o indicador de estado dá lugar às ações Retomar e Encerrar; clicar nelas age direto na sessão, sem abrir outra tela. Em uma sessão ativa, no lugar de Retomar (ela já está em primeiro plano) aparece Suspender, que hoje só existe na barra de agentes e precisa continuar acessível.
- A lista rola na vertical quando há muitas sessões. Nomes que não cabem terminam em reticências e o nome completo aparece em uma dica ao passar o mouse.
- Uma sessão nova entra sempre na lista e fica visível, inclusive quando outras estão suspensas.
- Cada sessão recebe uma cor estável, derivada do identificador, usada no item da lista e no indicador do seletor fechado.
- Cada sessão ganha um nome de exibição, separado do nome do perfil do agente. Ao abrir um agente cujo nome já é usado na mesma conexão, o nome padrão ganha sufixo numérico: `agy`, `agy 1`, `agy 2`.
- Renomear sessão: duplo clique no nome, na lista do seletor ou em um rótulo novo na barra da sessão (mostra o nome da sessão em primeiro plano), abre o campo de renomear. Enter confirma, Esc cancela sem fechar a sessão. Nomes vazios e duplicados na mesma conexão são recusados com uma mensagem.
- Docs em português e inglês (`docs/usage.md`, `docs/pt-BR/uso.md`) e textos fixos novos no catálogo i18n, sem travessões.
- Não muda: o nome do perfil do agente (MCP, continuação da conversa e `ResetInvoked` continuam usando-o), o gatilho `@`, as sessões SSH, a ponte MCP, a rolagem do terminal, suspender, retomar e encerrar (mesma lógica de `SuspendAgent`, `ResumeAgent`, `EndAgent`) e o modo leitura e edição.

## Capabilities

### New Capabilities
- `agent-session-switcher`: seletor de sessões de agente no canto da aba, com estado, cor, ações ao passar o mouse, rolagem da lista e nomes truncados com dica.

### Modified Capabilities
- `agent-session-management`: o requisito "Agent sessions panel per tab" deixa de exigir uma barra fixa e passa a apontar para o seletor.

## Impact

- Código: `internal/ui/agentsbar.go` (substituído pelo seletor), `internal/ui/app.go` (barra da sessão e remoção da linha da barra de agentes), `internal/ui/agents.go` (`AgentInfo` ganha a cor e o nome de exibição; nome único e renomear), `internal/ui/session.go` e `internal/ui/app.go` (rótulo na barra da sessão, título da aba), `internal/i18n/catalog.go` (textos novos).
- Testes: novos testes de interface para 1, 2 e 3 sessões, estado suspenso, ação ao passar o mouse e rolagem da lista.
- Docs: `docs/usage.md`, `docs/pt-BR/uso.md`.
- Sem novas dependências.
