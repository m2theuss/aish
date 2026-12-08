## Why

O uso real do aish no Linux expôs falhas no fluxo de agentes e na interface: o gatilho `@` deixa de funcionar após "Stop @claude", `@claude` sem texto é rejeitado, não há como pausar um agente sem perder a sessão, o executável `claude` não é encontrado quando o app abre pelo launcher gráfico, a logo não aparece no Linux, glifos aparecem como quadrados e o título da aba está desalinhado.

## What Changes

- **Gatilho `@` após parar o agente**: depois de "Parar", o roteador e a UI voltam ao estado normal na mesma sessão SSH; `@` volta a abrir a composição com a lista de agentes disponíveis.
- **`@agente` sem prompt**: abre o agente como sessão interativa, sem argumento de prompt.
- **Suspender/retomar agentes**: botão "Suspender" libera o terminal da aba sem encerrar SSH nem o agente; painel mostra as sessões de agente da conexão, com Retomar e Encerrar. Várias sessões por aba.
- **Resolução de PATH local**: o executável do agente é resolvido com o PATH do shell de login do usuário mais diretórios comuns de instalação; se não existir, mensagem clara com o nome e sugestão de instalação.
- **Logo no Linux**: logo visível na barra superior nas duas plataformas, `app_id`/classe de janela `aish` e integração com `.desktop`.
- **Glifos**: fallback de fonte para símbolos, setas e caracteres de desenho de caixa na UI e no terminal, nas duas plataformas.
- **Título da aba**: nome, indicador e quadrado de cor alinhados vertical e horizontalmente.
- **Ctrl+C no agente**: Ctrl+C dentro do agente (claude ou similar) encerra a sessão do agente e devolve o terminal ao shell SSH, em vez de travar a tela com `^C^C`.
- **Dica do gatilho `@` localizada**: a dica da barra de composição passa a vir do catálogo i18n (en e pt-BR), com placeholders genéricos (`@<agente> <o que você quer fazer>`) sem citar nenhuma IA ou ferramenta específica.
- **Sem travessões nos textos da interface**: nenhum texto fixo mostrado ao usuário contém hífen, meia-risca ou travessão (ex.: o exemplo de nome vira "Ex: Servidor Web Produção"). Textos digitados pelo usuário e saída do terminal não são alterados.
- **Testes e documentação** em português e inglês para o comportamento novo.
- **Fora de escopo (inalterado)**: modo leitura/edição e allowlist, verificação TOFU, ponte MCP.

## Capabilities

### New Capabilities
- `agent-session-management`: ciclo de vida de várias sessões de agente por aba (iniciar, parar, suspender, retomar, encerrar) e seu painel.
- `local-agent-executable-resolution`: como o executável local do agente é localizado e o erro quando não existe.
- `ui-visual-consistency`: logo, fallback de glifos e alinhamento do título da aba nas duas plataformas.
- `ui-text-conventions`: regras dos textos fixos da interface (sem travessões, exemplos genéricos, dica do `@` traduzida).

### Modified Capabilities
- `inline-ai-trigger-and-pty`: `@agente` sem prompt, retorno do gatilho após parar o agente e comportamento de Ctrl+C dentro do agente.

## Impact

- Código: `internal/terminal/trigger.go`, `internal/ui/{session,app,terminal_view,theme,modals}.go`, `internal/i18n/catalog.go`, `internal/config/profiles.go` (omitir `{{prompt}}` vazio), novo `internal/shellenv`, `cmd/aish/main.go`, `internal/ui/window_gio.go` (app ID).
- Dependências: nenhuma nova obrigatória; fonte de símbolos embutida (a escolher no design).
- Documentação: `README*.md`, `docs/` e `docs/pt-BR/`.
- Relação: depende da change `polish-ui-auth-i18n` (textos i18n, barra superior, zoom); novos textos entram nos catálogos en e pt-BR. Se aquela change ainda não estiver arquivada, os requisitos de interface aqui não a modificam, apenas a complementam.
