# Proposal

## Why

Administrar servidores remotos com auxílio de agentes de IA em CLI hoje obriga o operador a copiar logs manualmente para outro terminal ou instalar agentes/scripts nos hosts gerenciados, criando atrito operacional e risco de segurança. O `aish` resolve esse fluxo em um cliente SSH desktop nativo, leve e *zero-footprint*, permitindo abrir sessões SSH em dois cliques e invocar qualquer CLI de IA local diretamente dentro do terminal com `@`.

## What Changes

- Introduzir a aplicação desktop nativa `aish` (Windows 10/11 e Linux) com abertura direta para a janela principal minimalista escura (barra de abas com indicador colorido, área de terminal GPU e barra lateral recolhível com filtro e cadastro de servidores).
- Implementar armazenamento local do catálogo de metadados de servidores (nome, cor, IP/host, porta, usuário, `credential_ref`) com carregamento direto na abertura, mantendo senhas e chaves privadas exclusivamente no cofre nativo do sistema operacional (Win32 Credential Manager / Linux Secret Service).
- Implementar multiplexação SSH/SFTP em Go puro (`*ssh.Client`) com verificação de host key TOFU (`known_hosts`), canal interativo PTY para o terminal, subsistema SFTP persistente e canais `exec` isolados (com suporte preparado para `sudo -S` em memória sob aprovação explícita no modo Escrita) sem instalar nada no servidor remoto.
- Construir emulador de terminal VT100/ANSI em Go puro acoplado a renderização GPU no Gio a 60 FPS, com scrollback, seleção/clipboard, rastreamento resiliente de `$PWD` (`OSC 7` + detecção de `cd`) e interceptação inline do gatilho `@` antes do envio ao servidor remoto.
- Acoplar agentes CLI locais (`claude`, `gemini`, `codex`, `opencode` ou customizados) dentro de um PTY local nativo (`go-pty`: ConPTY no Windows / `/dev/ptmx` no Linux) executando em um workspace efêmero por aba com arquivos de contexto compartilhado (`CLAUDE.md`, `GEMINI.md`, `AGENTS.md`), ligados a uma ponte MCP efêmera em memória (`go-sdk/mcp`) em modo Somente Leitura por padrão.

## Capabilities

### New Capabilities
- `vault-and-server-catalog`: Carregamento direto do catálogo local de metadados de servidores na abertura da aplicação, integração com cofre nativo do SO para segredos SSH e gestão (cadastro, filtro e duplo clique) da lista de servidores.
- `ssh-session-and-terminal`: Conexão SSH multiplexada com verificação TOFU de host keys, barra de abas colorida, barra lateral recolhível, máquina de estados VT100/ANSI em Go puro (scrollback, seleção, `OSC 7` + detecção de `cd`) e renderizador GPU de terminal a 60 FPS em Windows e Linux.
- `inline-ai-trigger-and-pty`: Detecção e composição local do prefixo `@` no início de linha (com bloqueio automático em *alternate screen* e escape `@@`), workspace efêmero por aba com contexto compartilhado (`CLAUDE.md`, `GEMINI.md`, `AGENTS.md`) e retomada nativa de sessão, execução de agentes CLI locais em PTY nativo (`go-pty`) na viewport da aba e retorno fluido ao prompt SSH.
- `mcp-remote-bridge-and-safety`: Servidor MCP efêmero em memória (`go-sdk/mcp` em `127.0.0.1` + Bearer token + perfis declarativos de CLI), ferramentas SFTP/Exec *zero-footprint* com truncamento e leitura por `Seek` (incluindo `sudo -S` em memória sob aprovação no modo Escrita), modo Somente Leitura padrão com allowlist diagnóstica + confirmação 1-clique e toggle rápido por aba para liberar escrita.

### Modified Capabilities

## Impact

- Novo módulo Go (`github.com/matheusmota/aish`) estruturado em `cmd/aish` e pacotes internos (`config`, `vault`, `sshx`, `terminal`, `ptyx`, `mcpbridge`, `ui`).
- Novas dependências diretas em Go: `gioui.org`, `github.com/hinshun/vt10x`, `golang.org/x/crypto`, `golang.org/x/sys`, `github.com/pkg/sftp`, `github.com/creack/pty` (Linux) e integração Win32/Secret Service para cofre nativo.
- Requisitos de sistema operacional: Windows 10 (1809+) / 11 com ConPTY e Win32 Credential Manager; Linux com D-Bus Secret Service e drivers OpenGL/Vulkan/Wayland/X11 para Gio.
