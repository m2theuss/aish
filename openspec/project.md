# aish — Referência Arquitetural do Projeto

## Visão Geral

O `aish` é um cliente SSH desktop ultra-leve, com interface escura e minimalista, projetado para abrir sessões SSH comuns em dois cliques e permitir a invocação inline de agentes de IA locais via CLI usando o gatilho `@` dentro do próprio terminal, sem instalar nada nos servidores remotos.

## Princípios e Restrições Inegociáveis

1. **Zero-Footprint Remoto:** Nenhuma instalação de agente, daemon, script ou binário no servidor remoto. Toda inspeção, execução e edição opera exclusivamente sobre os protocolos padrão SSH e SFTP.
2. **Agnosticismo de IA e Workspace Temporário por Aba:** Nenhum acoplamento a provedor ou modelo específico. O `aish` atua como hospedeiro de uma ponte local **MCP (Model Context Protocol)** em memória via `github.com/modelcontextprotocol/go-sdk/mcp` e executa qualquer CLI local (`claude`, `gemini`, `codex`, `opencode` ou customizado) dentro de um diretório temporário exclusivo da aba (`cmd.Dir`), mantendo `CLAUDE.md`, `GEMINI.md` e `AGENTS.md` sincronizados com o contexto remoto e a trilha de ações MCP.
3. **Leveza e Performance:**
   - Binário único enxuto (`< 25 MB` no Windows, `CGO_ENABLED=0`; no Linux o build usa cgo e depende das bibliotecas gráficas do sistema).
   - Baixo consumo de memória (`< 80 MB` em repouso), sem empacotar Chromium nem depender de WebView.
   - Abertura direta e instantânea (sem tela de login/PIN) e renderização do terminal a **60 FPS** nativamente no Windows 10/11 e Linux.
4. **Segurança por Padrão:**
   - Catálogo local de metadados (`servers.json`) contém apenas nome, cor, host, porta, usuário, método de autenticação e referência opaca (`aish:cred:<uuidv4>`).
   - Credenciais sensíveis (senhas SSH, chaves privadas e passphrases) armazenadas **exclusivamente** no cofre nativo do sistema operacional (**Win32 Credential Manager** no Windows; **Secret Service API / D-Bus** no Linux).
   - Verificação de host keys via `known_hosts` local (modelo TOFU — *Trust On First Use*).
   - Ponte da IA inicia sempre em **Modo Somente Leitura**, com botão rápido por aba para liberar escrita e suporte preparado para `sudo -S` em memória apenas sob aprovação explícita no modo Escrita.
   - Truncamento rígido e leitura por janela/`Seek` para evitar estouro de contexto ou download de logs gigantes.

## Stack Tecnológica Definida

| Camada | Tecnologia | Observações |
| :--- | :--- | :--- |
| **Linguagem / Runtime** | Go `1.25.1` (`github.com/matheusmota/aish`) | `CGO_ENABLED=0` no Windows e `CGO_ENABLED=1` no Linux (backends X11/Wayland do Gio); goroutines para multiplexar UI, SSH, SFTP, PTY e MCP. |
| **Interface Gráfica** | `gioui.org` (Gio) | UI GPU nativa (*immediate-mode*), backends D3D11/OpenGL/Vulkan/Wayland/X11. |
| **Emulação VT100/ANSI** | `github.com/charmbracelet/x/vt` | Go puro; TrueColor, scrollback configurável (5.000 linhas), `OSC 7`, *alternate screen* e *damage tracking*. |
| **SSH & SFTP** | `golang.org/x/crypto/ssh` + `github.com/pkg/sftp` | Go puro, multiplexação de canais sobre uma única conexão `*ssh.Client`. |
| **PTY Local (Agentes CLI)** | `github.com/aymanbagabas/go-pty` | Abstração Go pura sobre **ConPTY** (Windows 10/11) e `/dev/ptmx` (Linux). |
| **Ponte Local para IA** | `github.com/modelcontextprotocol/go-sdk/mcp` | Streamable HTTP em `127.0.0.1` + Bearer Token + suporte Stdio e arquivos de workspace por CLI. |
| **Cofre Nativo** | Win32 Credential Manager + Linux Secret Service | Integração nativa sem segredos em texto claro no disco. |
| **Persistência Local** | `servers.json` e `agents.json` (`0600`, escrita atômica) | Metadados de servidores (sem segredos) e perfis declarativos de CLIs. |

## Arquitetura de Alto Nível

```text
+-----------------------------------------------------------------------------+
|                           aish Desktop App (Go + Gio)                       |
|                                                                             |
|  [Abertura Direta] ---> [Sidebar Servidores] + [Barra de Abas Colorida]     |
|                                    |                                        |
|                                    v                                        |
|  +-----------------------------------------------------------------------+  |
|  |                     Controlador de Aba (TabSession)                   |  |
|  |                                                                       |  |
|  |  +--------------------------+      +-------------------------------+  |  |
|  |  | Viewport Terminal (Gio)  |<---->| Router Input & Gatilho "@"    |  |  |
|  |  |   + charmbracelet/x/vt   |      |  - Normal: passa para SSH     |  |  |
|  |  +--------------------------+      |  - AltScreen: pass-through    |  |  |
|  |               ^                    |  - "@" no inicio: buffer local|  |  |
|  |               |                    +-------------------------------+  |  |
|  |               v                                     |                 |  |
|  |  +--------------------------+                       v                 |  |
|  |  | PTY Local (go-pty)       |<---> [CLI em Workspace Temp. da Aba]    |  |
|  |  +--------------------------+      (CLAUDE.md / GEMINI.md / AGENTS.md)|  |
|  |                                                     ^                 |  |
|  |                                                     | MCP + Token     |  |
|  |                                                     v                 |  |
|  |  +--------------------------+      +-------------------------------+  |  |
|  |  | Gate Seguranca (RO / RW) |<---->| Ponte MCP (go-sdk/mcp)        |  |  |
|  |  +--------------------------+      +-------------------------------+  |  |
|  |                                                     |                 |  |
|  |                                                     v                 |  |
|  |  +-----------------------------------------------------------------+  |  |
|  |  | Multiplexador SSH (*ssh.Client)                                 |  |  |
|  |  |  [Canal 1: Shell PTY]  [Canal 2: SFTP]  [Canais 3..N: Exec]     |  |  |
|  |  +-----------------------------------------------------------------+  |  |
|  +-----------------------------------------------------------------------+  |
+-----------------------------------------------------------------------------+
                                        |
                                        | SSH / SFTP padrao (TCP 22)
                                        v
                        [ Servidor Remoto (Zero-Footprint) ]
```

## Política de Segurança da Ponte MCP

- **Estado Inicial:** `read_only` por aba.
- **SFTP em Somente Leitura:** `sftp_read` (com janela de linhas e limite de bytes), `sftp_tail` (via `Seek` no fim), `sftp_list`, `sftp_stat`. Escrita (`sftp_write`, `sftp_patch`) bloqueada.
- **Execução Remota (`ssh_exec`) em Somente Leitura:**
  - **Allowlist diagnóstica direta (sem confirmação):** `journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat` (bloqueando operadores de redirecionamento/encadeamento como `>`, `>>`, `|`, `;`, `&&`, `||`, `` ` ``, `$(`).
  - **Qualquer outro comando:** suspende a chamada MCP e solicita confirmação **1-clique** na barra/banner da aba.
- **Modo Escrita (`allow_write = true`):** habilitado em tempo real pelo botão rápido da aba; libera escrita/edição SFTP, `ssh_exec` completo e elevação `sudo -S` em memória mediante aprovação explícita.

## Convenções de Código (Go)

- Estrutura modular sob `cmd/aish/` e `internal/` (`ui/`, `terminal/`, `sshx/`, `ptyx/`, `mcpbridge/`, `vault/`, `config/`).
- Isolar código específico de SO com build tags (`_windows.go`, `_linux.go`) onde necessário (ex: cofre nativo).
- Garantir zero vazamento de segredos em logs, arquivos locais ou saídas retornadas à IA.
