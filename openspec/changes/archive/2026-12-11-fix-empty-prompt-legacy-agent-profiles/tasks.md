# Tasks

## 1. Reproduzir o defeito com o agents.json legado

- [x] 1.1 Em `internal/config/profiles_test.go`, adicionar fixture JSON com os perfis `agy`, `gemini` e `opencode` no formato legado (sem `empty_prompt_args`, `mcp_mode` nem `writable_dirs`, copiados de `%APPDATA%\aish\agents.json`) e um teste que a carrega com `ParseProfilesJSON` e resolve cada um sem prompt. Verificar que o teste **falha** antes do fix com `go test ./internal/config -run LegacyEmptyPrompt` (`agy` → `["-i"]`, `gemini` → `["--skip-trust","-i"]`, `opencode` → `["--prompt"]`).

## 2. Herança do empty_prompt_args do preset

- [x] 2.1 Em `internal/config/profiles.go`, criar helper junto de `resolvedWritableDirs` que, para perfil sem `empty_prompt_args` e sem `continue_empty_prompt_args`, com preset embutido de mesmo nome e `Args`/`ContinueArgs` idênticos aos do preset, devolve o `EmptyPromptArgs` do preset; caso contrário devolve o perfil sem alteração. Verificar com teste unitário do helper (igual, `args` editados, `continue_args` editados, nome desconhecido, `empty_prompt_args` declarado).
- [x] 2.2 Aplicar o helper em `ProfileRegistry.Resolve` antes de escolher entre `EmptyPromptArgs`/`dropEmptyPromptArgs`, sem tocar em `Get`, `GetOrFallback`, `Validate` nem `SaveProfiles` (o perfil carregado não pode ser alterado nem persistido). Verificar que o teste da tarefa 1.1 passa e que `agy` resolve para zero args, `gemini` para `["--skip-trust"]` e `opencode` para zero args.
- [x] 2.3 Estender os testes para os cenários da spec: com prompt (`agy` → `["-i","verifica os logs"]`; continuação → `["-c","-i","verifica os logs"]`, texto com espaços em um único argumento), `args` editados sem herança, `empty_prompt_args` explícito prevalece, perfil `meu-cli` mantém só a remoção de tokens com `{{prompt}}`, e `agents.json` em disco com o mesmo conteúdo e `ModTime` após carregar e resolver (sem `SaveProfiles`). Verificar com `go test ./internal/config/...`.

## 3. Regressão e documentação

- [x] 3.1 Rodar `go test ./...` e `go vet ./...` e confirmar que `TestResolveWithoutPromptOmitsPromptArgs` e `TestAgyGlobalMCPRegistrationAndUniversalFallback` continuam verdes e que não há outras falhas novas.
- [x] 3.2 Atualizar a linha `agents.json` da tabela de configuração em `README.md` e `README.pt-BR.md` com a nota: perfis com flag de prompt (`-i`, `--prompt`) devem declarar `empty_prompt_args`, e presets embutidos sem o campo herdam o padrão enquanto `args`/`continue_args` forem os originais. Verificar com `Grep` por `empty_prompt_args` nos dois arquivos e conferência de que EN e PT-BR dizem o mesmo.
- [x] 3.3 Validar a change com `openspec validate fix-empty-prompt-legacy-agent-profiles --strict` e confirmar saída sem erros nem avisos.
- [x] 3.4 Teste manual no Windows com o `agents.json` legado real, sem editá-lo: `@agy` (sem texto) abre o TUI sem imprimir help; `@agy verifica os logs` abre o TUI com o prompt inicial; `@gemini` e `@opencode` sem texto abrem sem erro de argumento (`gemini` não está instalado nesta máquina; se continuar ausente, registrar como não verificado). Se `@agy texto` ainda reclamar, anotar a mensagem exata e a versão do `aish` para reabrir o sintoma 2.

## Workflow follow-up

- Arquivar a change depois da revisão e confirmar que `declarative-agent-catalog` recebeu os novos requisitos.
- Abrir change separada para `continue_empty_prompt_args` dos presets (ver Open Questions em design.md).
