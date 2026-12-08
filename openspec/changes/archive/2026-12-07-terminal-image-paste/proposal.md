# Proposal

## Why

Hoje o aish só envia texto ao processo do agente. Ao colar uma captura de tela (Ctrl+Shift+V ou clique direito) nada acontece, porque o Gio entrega a área de transferência apenas como texto (`clipboard.ReadCmd` e `transfer.DataEvent` de texto) e o aish nunca lê imagens. Quem usa Claude Code, Codex, Gemini, OpenCode ou Antigravity (agy) no aish precisa salvar a imagem à mão e digitar o caminho.

## What Changes

- Investigação registrada antes da entrega: para cada agente dos presets (`claude`, `codex`, `gemini`, `opencode`, `agy`), se aceita imagem colada, por qual caminho (caminho de arquivo no prompt ou leitura própria da área de transferência) e em qual formato. A matriz fica no `design.md`, com a fonte e o grau de confiança de cada linha, e é confirmada na prática antes de definir os padrões.
- Colar com a área de transferência contendo uma imagem PNG ou JPEG, em uma sessão de agente em primeiro plano, salva a imagem em um arquivo temporário no workspace efêmero da aba e insere o caminho do arquivo no prompt do agente, usando a colagem entre colchetes já existente.
- Cada perfil de agente declara se aceita imagem por caminho (`image_paste`: `path` ou `none`). Quando o agente não aceita, a interface mostra um aviso e nada é colado. Perfis sem o campo usam o padrão do preset conhecido; perfis personalizados usam `none`.
- Leitura de imagem da área de transferência por plataforma, fora do Gio: Windows por chamadas nativas (sem CGO) e Linux pelas ferramentas `wl-paste` (Wayland) ou `xclip` (X11), com mensagem clara quando nenhuma existe.
- Limite de 5 MiB por imagem, com mensagem que informa o tamanho e o limite. Outros formatos (GIF, WebP, BMP e demais) recebem mensagem de formato não suportado.
- Aviso transitório no canto do terminal da aba, sem escrever na tela do agente.
- Arquivos temporários ficam em `images/` dentro do workspace da aba, com permissão restrita, e são removidos com o workspace ao fechar a aba (e na falha de gravação).
- Texto continua colando como hoje; com texto e imagem na área de transferência, o texto vence.
- Docs em português e inglês (`docs/usage.md`, `docs/pt-BR/uso.md`, e `docs/*` onde o perfil é descrito) e textos fixos novos no catálogo i18n, sem travessões.
- Não muda: o gatilho `@`, a ponte MCP, a rolagem do terminal, o seletor de sessões e o modo leitura e edição.

## Capabilities

### New Capabilities
- `terminal-image-paste`: colar imagem PNG ou JPEG da área de transferência em uma sessão de agente por arquivo temporário e caminho no prompt, com capacidade declarada por perfil, limite de tamanho, avisos e limpeza.

### Modified Capabilities
<!-- Nenhuma: terminal-paste (texto) segue igual; o ramo de imagem fica na nova capability. -->

## Impact

- Código: novo pacote ou arquivos para ler imagem da área de transferência (`internal/clipimage`: Linux e Windows), `internal/config/profiles.go` e `workspace.go` (campo `image_paste`, diretório `images/`), `internal/ui/terminal_view.go` e `session.go` (ramo de imagem do colar, aviso), `internal/i18n/catalog.go`.
- Dependências: nenhuma nova no Go (`golang.org/x/sys` e `golang.org/x/image` já existem); no Linux, `wl-paste` ou `xclip` opcionais em tempo de execução.
- Testes: fluxo de colagem, criação e limpeza do arquivo, limites, formatos, aviso, leitores por plataforma com ferramentas falsas e conversão de DIB.
- Docs: `docs/usage.md`, `docs/pt-BR/uso.md`.
