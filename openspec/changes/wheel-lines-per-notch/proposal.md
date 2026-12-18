# Proposal

## Why

Hoje cada evento da roda do mouse rola exatamente 1 linha do histórico do terminal, qualquer que seja o mouse ou o sistema. Em históricos longos (saídas de build, logs, respostas de agentes) isso obriga a girar a roda muitas vezes. O usuário quer escolher quantas linhas cada giro rola, de 1 a 10, sem perder o comportamento atual como padrão.

## What Changes

- Nova preferência "linhas por giro da roda", inteira de 1 a 10, padrão 1 (comportamento atual).
- Cada evento de roda vertical sobre o terminal rola N linhas do histórico da tela em foco que tem histórico próprio: o shell SSH e os agentes em tela normal.
- Agentes em tela cheia (buffer alternativo, por exemplo Claude Code em modo fullscreen) continuam recebendo 1 relatório de roda (ou 1 seta) por evento, independentemente de N.
- Novo botão na barra superior, à direita, entre o nível de zoom e o botão "Sobre" (ordem final: zoom → roda → Sobre → idioma), mostrando o valor atual no formato `↕ N`.
- Clicar no botão abre um popup pequeno com `[ − ]  N  [ + ]`; os botões mudam o valor na hora, limitados a 1..10. O popup fecha ao clicar fora ou com `Esc`.
- O valor é salvo no `settings.json` (campo novo `wheelLines`) e restaurado ao abrir; arquivo ausente ou valor inválido resultam em 1.
- Sem mudança: `Ctrl` + roda (zoom), `Shift` + roda / roda horizontal (rolagem horizontal), rolagem automática durante o arraste e o comportamento em programas de tela alternativa no shell.
- Documentação de uso (`docs/usage.md` e `docs/pt-BR/uso.md`) atualizada para descrever a nova opção.

## Capabilities

### New Capabilities

(nenhuma)

### Modified Capabilities

- `terminal-scrollback-navigation`: o requisito "Mouse wheel scrolls the scrollback" passa a rolar a quantidade configurada de linhas por evento; novos requisitos para o controle na barra superior, a faixa 1..10, a persistência da preferência e a regra de que agentes em tela cheia continuam com 1 passo por evento.

## Impact

- `internal/ui/terminal_view.go`: `historyWheelLines` passa a usar o valor configurado no caminho do histórico; o encaminhamento para agente em tela cheia (`WheelToAgent`) continua com 1 passo. `wheelLines` (usada como gate e na rolagem horizontal) não muda.
- Novo arquivo em `internal/ui` para o valor (atômico, como o zoom), a persistência com gravação agrupada e o botão + popup, seguindo o modelo de `zoom.go` / `zoommenu.go`.
- `internal/ui/app.go`: novo controle na barra superior, estado do popup por quadro, desenho do popup acima do conteúdo; restauração no início.
- `internal/ui/window_gio.go`: gravar o valor pendente ao fechar o app (como `FlushZoom`).
- `internal/i18n/catalog.go`: textos do botão/popup em EN e PT-BR, se houver texto traduzível.
- `internal/settings`: apenas uso da API existente (`GetInt`/`Set`); sem mudança de formato além do campo novo.
- Testes em `internal/ui` (harness de `scroll_test.go` e de `zoommenu_test.go`).
- Docs: `docs/usage.md`, `docs/pt-BR/uso.md`.
- Sem novas dependências; sem impacto em SSH, MCP, cofre ou servidores remotos.
