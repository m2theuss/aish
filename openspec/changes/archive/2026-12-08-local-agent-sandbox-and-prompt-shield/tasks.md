## 1. Pacote sandbox (núcleo)

- [x] 1.1 Criar `internal/sandbox/sandbox.go` com `Level`, `Spec`, `Plan`, `ParseLevel`/`Effective` (padrão `strict`) e `Build`
- [x] 1.2 Criar `sandbox_other.go` (passthrough + aviso) e `doc.go`

## 2. Linux (bwrap)

- [x] 2.1 Criar `sandbox_linux.go` com construtor puro `bwrapArgs(spec)` (ro-bind raiz, tmpfs `/tmp`, bind do workspace, tmpfs sobre `~/.ssh` e `~/.config/aish` quando existirem, `--die-with-parent`, `--chdir`)
- [x] 2.2 Detectar `bwrap` via `LookPath` e fallback com `Warnings` quando ausente ou sem userns
- [x] 2.3 Levantar diretórios de estado dos presets (`claude`, `gemini`, `codex`, `opencode`, `agy`) e fixar `WritableDirs` mínimos; diferenciar `strict` de `standard`

## 3. Windows

- [x] 3.1 Spike: validar token restrito/integridade baixa com `go-pty`/ConPTY; registrar resultado no `design.md`
- [x] 3.2 Criar `sandbox_windows.go` com Job Object (`KILL_ON_JOB_CLOSE`, `ActiveProcessLimit`) atribuído via `PostStart`
- [x] 3.3 Implementar restrição de acesso a `~/.ssh` e diretório de config do aish (DACL/integridade) com degradação e `Warnings`
- [x] 3.4 Construtores puros das políticas (limites do Job, lista de caminhos negados) testáveis em qualquer SO

## 4. Integração

- [x] 4.1 Adicionar `PostStart func(pid int)` a `ptyx.SpawnOptions` e chamá-lo após `cmd.Start`
- [x] 4.2 Em `internal/ui/agents.go`, aplicar `sandbox.Build` antes de `ptyx.Spawn`, escrever avisos na aba e liberar handles no `Close` do `AgentSession`
- [x] 4.3 Adicionar `Sandbox` a `CLIProfile`/`FallbackConfig`, `EffectiveSandbox()` e validação em `Validate`/`ParseProfilesJSON`

## 5. Proteção contra prompt injection (MCP)

- [x] 5.1 Implementar `wrapUntrusted` com nonce por chamada e neutralização de delimitadores em `internal/mcpbridge`
- [x] 5.2 Aplicar o envelope em `sftp_read`, `sftp_tail` e `ssh_exec` (stdout/stderr), preservando campos estruturais
- [x] 5.3 Endurecer `IsDiagnosticAllowlisted` (follow flags, `$`/`~`/globs, caminhos sensíveis, limitadores em `journalctl`/`docker logs`)
- [x] 5.4 Atualizar o texto de instrução do workspace (`CLAUDE.md`/`AGENTS.md`/`GEMINI.md`) mencionando dados não confiáveis

## 6. Registro MCP externo multi-aba

- [x] 6.1 Chave por sessão em `RegisterExternalMCPSession`/`UnregisterExternalMCPSession` e retorno do identificador
- [x] 6.2 Ajustar `workspace.go` para guardar a chave por sessão e remover legado `aish_session`

## 7. Testes

- [x] 7.1 `internal/sandbox`: testes de `bwrapArgs` (strict/standard, caminhos ausentes, ordem do `--`) e das políticas Windows, com build tags
- [x] 7.2 `internal/mcpbridge`: delimitação em `sftp_read`/`sftp_tail`/`ssh_exec`, forja de delimitador, tabela de allowlist (`tail -f`, `$HOME`, `~`, glob, `/etc/shadow`, casos legítimos)
- [x] 7.3 `internal/config`: `sandbox` padrão/válido/inválido; multi-aba (duas sessões, fechar a primeira mantém a segunda; concorrência com `-race`)
- [x] 7.4 Teste de integração: agente stub sob `Build` com `sandbox: off` e bridge real validando envelope ponta a ponta

## 8. Documentação e validação

- [x] 8.1 Documentar `sandbox` em `README`/`docs` (pt-BR e en)
- [x] 8.2 Executar `go vet ./...`, `go test -count=1 ./...` e `openspec validate --all --strict`
