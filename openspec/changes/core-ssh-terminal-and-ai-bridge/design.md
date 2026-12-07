# Design

## Context

Este documento detalha como implementar o núcleo completo do `aish` descrito em `proposal.md` e nas especificações em `specs/`. Toda a solução opera com `CGO_ENABLED=0` em Go `1.25.1`, orçamento estrito (`< 25 MB` binário, `< 80 MB` RAM em repouso, 60 FPS), *zero-footprint* remoto e suporte nativo a Windows 10/11 e Linux.

## Goals / Non-Goals

**Goals:**
- Entregar arquitetura modular em Go puro com separação clara entre UI (`ui`), emulação VT100 (`terminal`), transporte SSH/SFTP (`sshx`), PTY local (`ptyx`), ponte MCP (`mcpbridge`), cofre (`vault`) e configuração/workspace (`config`).
- Reutilizar bibliotecas Go maduras e enxutas (`gioui.org`, `github.com/charmbracelet/x/vt`, `github.com/aymanbagabas/go-pty`, `github.com/modelcontextprotocol/go-sdk/mcp`) evitando reimplementação de parsing VT, ConPTY ou JSON-RPC MCP.
- Garantir abertura direta do aplicativo e alternância determinística entre o shell SSH remoto e o agente CLI local na mesma aba, preservando continuidade de contexto via workspace efêmero por aba.
- Aplicar segurança em camadas (segredos exclusivamente no cofre nativo do SO, TOFU `known_hosts`, ponte MCP autenticada em loopback, modo Somente Leitura padrão com allowlist diagnóstica e `sudo -S` em memória apenas sob aprovação explícita no modo Escrita).

**Non-Goals:**
- Tela de bloqueio por senha/PIN mestre ou cifra adicional sobre os metadados não-sensíveis do catálogo de servidores (`servers.json`).
- Suporte a macOS neste primeiro ciclo.
- Implementação própria de protocolo MCP ou parser VT100/ANSI do zero.
- Gravação de sessão em vídeo, port-forwarding avançado via UI ou gerenciador gráfico completo de arquivos SFTP.

## Decisions

### 1. Renderização GPU 60 FPS: Gio + `github.com/charmbracelet/x/vt`
- **Decisão:** Utilizar `gioui.org` para toda a janela e acoplar o terminal em `internal/terminal` sobre `github.com/charmbracelet/x/vt` (`SafeEmulator`), que compila limpo em Go 1.25.1 com `CGO_ENABLED=0` e entrega nativamente suporte a TrueColor (RGB/256), *scrollback* configurável (5.000 linhas), `IsAltScreen()`, callbacks de `WorkingDirectory` (`OSC 7`) e *damage tracking* via `Touched()`.
- **Alternativa considerada:** `github.com/hinshun/vt10x`, que exigiria implementar scrollback histórico, TrueColor e parser `OSC 7` manualmente por cima.
- **Rastreamento resiliente de `$PWD`:** Além de capturar `OSC 7` via callback do emulador VT, o roteador local de entrada inspeciona linhas enviadas no shell normal para detectar comandos simples de `cd <dir>` (resolvendo caminhos relativos, `..`, `~` e `-` contra o último `$PWD` rastreado) como fallback para shells/servidores sem `OSC 7`.

### 2. Interceptação Inline do `@`, Extração de Contexto e Retorno ao SSH
- **Decisão:** O roteador de teclado da aba opera com 3 modos:
  1. `SSHPassThrough`: envia teclas direto ao canal SSH.
  2. `LocalAtCompose`: ativado **somente** quando `!vt.IsAltScreen()` e `lineStart == true` no instante em que `@` é digitado. Suporta edição local (Backspace, setas esquerda/direita/Home/End, paste, `Esc`/`Ctrl+C` para cancelar sem enviar bytes ao servidor) e escape `@@` para enviar `@` literal ao remoto.
  3. `AgentPTYAttached`: ativo enquanto o processo CLI local está rodando no `go-pty`.
- **Continuidade por Workspace Efêmero da Aba:** Cada aba cria um diretório temporário exclusivo (removido no fechamento da aba) e executa todo CLI local com `cmd.Dir` apontando para esse workspace. Antes de cada `@`, `aish` regenera `CLAUDE.md`, `GEMINI.md` e `AGENTS.md` com: metadados do servidor, `$PWD` remoto atual, modo (`READ-ONLY` ou `WRITE`), últimas ~60 linhas visíveis extraídas do `terminal`, resumo das chamadas MCP já executadas na aba e regra explícita proibindo ações no filesystem local.
- **Perfis e flags reais:**
  - `claude`: 1ª invocação usa `--mcp-config <workspace>/mcp.json --strict-mcp-config --disallowedTools Bash,Edit,Write,NotebookEdit <prompt>`; invocações seguintes na mesma aba adicionam `-c`.
  - `gemini`: grava `<workspace>/.gemini/settings.json` usando `httpUrl` (não `url`) + `headers.Authorization` e invoca com `--skip-trust -i <prompt>`; invocações seguintes na mesma aba adicionam `-r latest`.
- **Retorno ao SSH:** Ao término do processo CLI, a aba fecha o PTY local, encerra a ponte MCP efêmera da invocação, registra status discreto local e devolve foco ao canal SSH remoto.

### 3. PTY Local Cross-Platform (`ptyx`) com `go-pty`
- **Decisão:** Envolver `github.com/aymanbagabas/go-pty` em `internal/ptyx` para spawn unificado de processos CLI locais em Windows 10/11 (ConPTY) e Linux (`/dev/ptmx`), propagando `Resize(cols, rows)` e sinais de encerramento limpo.
- **Alternativa considerada:** Manter wrappers Win32 ConPTY (`x/sys/windows`) e `creack/pty` separados à mão — substituído por `go-pty` para eliminar boilerplate de pipes e handles Win32.

### 4. Multiplexação SSH/SFTP, Paginação e `sudo -S` (`sshx`)
- **Decisão:** Uma única conexão `*ssh.Client` por aba, mantendo:
  - 1 `ssh.Session` com PTY (`xterm-256color`) para o terminal interativo;
  - 1 `*sftp.Client` persistente (inicializado sob demanda e reconectável caso o subsistema feche);
  - Canais `NewSession()` (sem PTY) para `exec` com timeout e truncamento *head+tail* (ex: limite configurável de bytes).
- **Leitura SFTP paginada:** `ReadFileWindow` (por linhas `offset`/`limit` com teto de bytes) e `TailFile` usando `Stat()` + `Seek(-tailBytes, io.SeekEnd)` para não baixar arquivos gigantes.
- **Suporte preparado a `sudo -S` em memória:** O executor oferece método dedicado `ExecWithSudo(ctx, command, password)` que injeta a senha apenas em `stdin` de `sudo -S -p "" ...` em memória (com limpeza `clear()` após uso), habilitado somente no modo Escrita após aprovação explícita do usuário na UI.

### 5. Ponte MCP Efêmera (`mcpbridge`) com SDK Oficial `go-sdk/mcp`
- **Decisão:** Usar `github.com/modelcontextprotocol/go-sdk/mcp` (`mcp.NewServer` + `mcp.NewStreamableHTTPHandler` e `mcp.StdioTransport` para o subcomando `--mcp-bridge`) escutando em `127.0.0.1:0` com middleware HTTP validando `Authorization: Bearer <token_32_bytes>`.
- **Gate Somente Leitura vs Escrita:** Mantido em `atomic.Bool` por aba (`allowWrite`), bloqueando escrita/patch SFTP e `sudo` em modo RO, liberando allowlist diagnóstica após validação léxica (sem metacaracteres de shell) e pausando demais comandos `exec` por canal de aprovação 1-clique na UI.

### 6. Catálogo Direto (`servers.json`) e Cofre Nativo (`vault`)
- **Decisão:** Abertura direta sem senha/PIN mestre: `servers.json` (`0600`, escrita atômica) guarda apenas metadados não-sensíveis e valida estritamente `credential_ref` no formato `aish:cred:<uuidv4>`. Segredos SSH (senhas, chaves privadas PEM e passphrases) ficam exclusivamente no Win32 Credential Manager (`vault_windows.go`, com chunking `AIS1` para chaves > `2560 B`) e Linux D-Bus Secret Service (`vault_linux.go`).
- **Host keys:** Arquivo `known_hosts` validado com `golang.org/x/crypto/ssh/knownhosts` e callback TOFU.

## Risks / Trade-offs

- **[Risco] Limitações ou depreciação de `github.com/charmbracelet/x/vt`** → Mitigação: a versão `v0.1.2` compila sem CGo em Go 1.25.1 e fica encapsulada atrás de `internal/terminal`, permitindo eventual troca futura para `charm.land/cvt` sem impactar `ui` ou `sshx`.
- **[Risco] Heurística local de `cd` divergir de aliases/subshells remotos** → Mitigação: `OSC 7` sempre tem precedência autoritativa quando emitido pelo shell remoto; detecção local de `cd` atua apenas como fallback best-effort e é exibida no contexto como diretório estimado/rastreado.
- **[Risco] Comandos em `remote_exec` com flags perigosas ou encadeamento na allowlist** → Mitigação: o validador léxico rejeita metacaracteres (`|`, `;`, `>`, `<`, `&`, `$`, crase, quebra de linha) e restringe subcomandos (`systemctl status`, `docker ps`, `docker logs`), enviando qualquer outro caso para confirmação 1-clique.
- **[Risco] Desktop Linux sem daemon Secret Service ativo** → Mitigação: detectar indisponibilidade no D-Bus e exibir erro explícito sem nunca gravar segredos SSH em texto claro no disco.
