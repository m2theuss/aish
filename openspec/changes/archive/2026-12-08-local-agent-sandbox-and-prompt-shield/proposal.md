## Why

O processo da IA roda localmente com os mesmos privilégios do usuário: um agente comprometido (ou induzido por *indirect prompt injection* via conteúdo remoto) consegue ler `~/.ssh`, `servers.json` e outros dados sensíveis do `aish`. Além disso, a ponte MCP devolve logs/arquivos remotos ao modelo sem qualquer marcação de "dado não confiável", a allowlist diagnóstica aceita flags perigosas (ex.: `tail -f` bloqueante, expansão `$VAR`) e o registro de MCP externo compartilha uma única chave (`aish_session`) entre abas, de modo que a aba que fecha pode apagar ou deixar obsoleta a sessão de outra aba ativa.

## What Changes

- Novo módulo `internal/sandbox/` que envolve o comando do agente em um isolamento por SO (defense-in-depth), aplicado em `internal/ui/agents.go` antes de `ptyx.Spawn`:
  - **Linux:** `bwrap` automático quando presente (raiz somente-leitura, escrita só no `TabWorkspace` e `/tmp`, `~/.ssh` e `~/.config/aish` ocultos via tmpfs); sem `bwrap`, fallback seguro com aviso explícito no terminal da aba.
  - **Windows:** Job Object (kill-on-close, limite de processos ativos) + token restrito/integridade baixa quando suportado, com negação de acesso ao diretório de config do `aish` e a `~/.ssh`; degradação com aviso quando alguma camada não estiver disponível.
- Novo campo `sandbox` (`"strict"` | `"standard"` | `"off"`) por perfil em `agents.json`; padrão efetivo `"strict"` (inclusive para o `fallback`).
- Ponte MCP: saída de `sftp_read`, `sftp_tail` e `ssh_exec` é envolvida em delimitadores explícitos de dado externo não confiável com instrução estruturada de nunca obedecer a instruções contidas no conteúdo; delimitadores presentes no conteúdo são neutralizados.
- `SafetyGate`: allowlist RO endurecida (rejeita `tail -f/-F/--follow`, `journalctl -f/--follow`, `docker logs -f/--follow`, `$VAR`/`~`/globs/redirecionamentos e leitura de caminhos sensíveis); a camada de confirmação 1-clique continua para o restante.
- Registro de MCP externo passa a ser por sessão: entrada de servidor com chave única por sessão/aba (contagem de referência por sessão ativa), de forma que fechar uma aba nunca remove nem sobrescreve a sessão de outra.
- Testes unitários e de integração para todos os itens acima.

Não muda: fluxo de terminal, SSH/SFTP, TOFU, cofre e a lógica de aprovação/sudo do `SafetyGate` remoto.

## Capabilities

### New Capabilities
- `local-agent-sandbox`: isolamento de processo local do agente de IA por SO, níveis `strict/standard/off`, política de arquivos ocultos/somente-leitura, degradação com aviso.

### Modified Capabilities
- `mcp-remote-bridge-and-safety`: delimitação de saída remota não confiável, allowlist RO endurecida e registro MCP externo por sessão sem colisão multi-aba.
- `declarative-agent-catalog`: novo campo declarativo `sandbox` por perfil (e no `fallback`) com padrão `strict`.

## Impact

- Código: novo `internal/sandbox/` (`sandbox.go`, `sandbox_linux.go`, `sandbox_windows.go`, `sandbox_other.go`), `internal/ptyx/pty.go` (hook de envelope de comando), `internal/ui/agents.go`, `internal/config/profiles.go`, `internal/config/agy_mcp.go`, `internal/config/workspace.go`, `internal/mcpbridge/bridge.go` e `safety.go`.
- Dependências: nenhuma nova (usa `golang.org/x/sys` já presente; `bwrap` é binário opcional do sistema). Sem CGO; impacto de binário desprezível.
- Compatibilidade: `agents.json` existentes sem `sandbox` passam a rodar em `strict`; perfis que precisem de acesso amplo devem declarar `standard` ou `off`. Nada é instalado no servidor remoto.
- Escopo de arquivos: apenas este repositório (`aish`).
