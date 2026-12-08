# Tasks

## 1. Catálogo Declarativo `agents.json`, Modos MCP e Fallback Universal (`internal/config`)

- [x] 1.1 Evoluir `CLIProfile`, `FallbackConfig` e `ProfileRegistry` em `internal/config/profiles.go` para suportar declarativamente `mcp_mode` (`workspace_file`, `env_vars`, `external_json` com `external_mcp_path`/`external_mcp_key`), `empty_prompt_args`, `image_paste` declarativo sem o mapa fixo `presetImagePaste`, `extra_paths` e bloco `fallback` configurável (com compatibilidade retroativa para `config_format` e `transport`), validando com `go test -v -count=1 ./internal/config`
- [x] 1.2 Generalizar `internal/config/agy_mcp.go` e `internal/config/workspace.go` para operar sobre qualquer perfil `mcp_mode: "external_json"` com expansão de `~` e contagem de sessões ativas por `(caminho, chave)` em memória (evitando remoção prematura entre múltiplas abas), mantendo compatibilidade com os presets `agy`, `claude`, `gemini`, `codex` e `opencode`, e validar com testes concorrentes multi-aba em `go test -v -count=1 ./internal/config`
- [x] 1.3 Implementar `EnsureProfiles(path string)` em `internal/config/profiles.go` para auto-gerar atomicamente `<ConfigDir>/agents.json` quando inexistente e preservar customizações existentes quando já presente, adicionando testes unitários de criação inicial, edição/remoção de perfis, agente customizado arbitrário e fallback universal com e sem prompt em `internal/config/profiles_test.go` (`go test -v -count=1 ./internal/config`)

## 2. Resolução Agnóstica de Executáveis e Inicialização (`internal/shellenv` e `cmd/aish`)

- [x] 2.1 Remover os caminhos exclusivos hardcoded de um único fornecedor (`Programs\claude` e `.claude/local`) de `CommonDirs` em `internal/shellenv/shellenv.go`, adicionar suporte a diretórios extras configuráveis (`SetExtraDirs` com expansão de `~`/variáveis de ambiente) e atualizar `internal/shellenv/shellenv_test.go`, verificando com `go test -v -count=1 ./internal/shellenv`
- [x] 2.2 Integrar `config.EnsureProfiles(paths.ProfilesPath())` e `shellenv.Default.SetExtraDirs(profiles.ExtraPaths)` na inicialização de `cmd/aish/main.go`, adicionando teste em `cmd/aish/` que verifica a criação automática de `agents.json` em diretório temporário (`go test -v -count=1 ./cmd/aish`)

## 3. Resolução Configurável de Agente Padrão e Colagem de Imagem Universal (`internal/settings` e `internal/ui`)

- [x] 3.1 Adicionar `settings.GetString(dir, key string)` em `internal/settings/settings.go` (com teste em `internal/settings/settings_test.go`) e centralizar em `internal/ui/` a resolução do agente padrão (`server.DefaultAgent` → `settings.json["default_agent"]` → `agents.json["default_agent"]`), removendo o literal `"claude"` de `internal/ui/app.go` e cobrindo com testes em `internal/ui/` (`go test -v -count=1 ./internal/settings ./internal/ui`)
- [x] 3.2 Atualizar `deliverImage` em `internal/ui/imagepaste.go` para resolver o agente em primeiro plano via `Profiles.GetOrFallback(fg.Name)` em vez de `Get(fg.Name)`, habilitando colagem de imagem salva em `<TabWorkspace>/images/` para qualquer `@qualquer-cli` genérico e respeitando `image_paste: "none"` quando declarado; adicionar testes modulares cobrindo colagem de imagem em agente genérico/fallback e bloqueio `none` (`go test -v -count=1 ./internal/ui`)
- [x] 3.3 Atualizar a documentação de configuração de agentes (`README.md`, `README.pt-BR.md` e `docs/usage.md` / `docs/pt-BR/uso.md`) descrevendo o `agents.json` auto-gerado, o schema declarativo (`mcp_mode`, `empty_prompt_args`, `image_paste`, `fallback`) e o contrato universal para qualquer `@<cli>`

## 4. Sincronização de Specs e Validação Final Integrada

- [x] 4.1 Sincronizar os deltas de especificação da change para `openspec/specs/` e verificar que `openspec validate --all --strict` passa 100% sem avisos nem falhas
- [x] 4.2 Executar `go vet ./...` e `go test -count=1 ./...` validando zero erros de compilação, cobertura completa dos novos cenários e zero regressão nos presets e fluxos existentes

## Workflow follow-up

- Arquivar a change com `/openspec-archive-change agnostic-agent-runtime-decoupling` após revisão final do usuário.
