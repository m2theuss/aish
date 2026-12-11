# Proposal

## Why

`@agy` sem texto não abre o agente: o `agy` imprime o help e sai com `flag needs an argument: -i`. A causa não está nos presets atuais (o preset `agy` de `DefaultProfileRegistry` já declara `empty_prompt_args: []` e resolve para zero argumentos), e sim em `agents.json` gerados por versões anteriores ao campo `empty_prompt_args`. Nesses arquivos o campo está ausente, o resolvedor cai em `dropEmptyPromptArgs`, que remove só o token `{{prompt}}` e deixa o `-i` solto. O `aish` nunca migra nem completa um `agents.json` existente, então o defeito persiste indefinidamente para quem já tinha o arquivo. O mesmo vale para `gemini` e `opencode`.

## What Changes

- Quando um perfil de `agents.json` com o mesmo nome de um preset embutido **não declara** `empty_prompt_args` e ainda usa os `args`/`continue_args` originais do preset, o resolvedor herda o `empty_prompt_args` do preset embutido, em memória e sem reescrever o arquivo (mesmo padrão já usado por `resolvedWritableDirs` para `writable_dirs`).
- Perfis cujos `args` ou `continue_args` foram editados pelo usuário **não** herdam nada: continuam seguindo apenas o que o arquivo declara.
- Cobertura por teste de regressão com o conteúdo real do `agents.json` legado (presets `agy`, `gemini`, `opencode` sem `empty_prompt_args`), incluindo o caso com prompt (`agy -i <texto>`, `agy -c -i <texto>`).
- Nota na documentação: perfis personalizados com flag de prompt (`-i`, `--prompt`) devem declarar `empty_prompt_args`.
- Sem mudança no formato de `agents.json`, sem migração de arquivo, sem **BREAKING**.

## Capabilities

### New Capabilities

Nenhuma.

### Modified Capabilities

- `declarative-agent-catalog`: novo requisito de compatibilidade para presets embutidos carregados de um `agents.json` anterior ao `empty_prompt_args` (a invocação sem prompt não pode deixar flags de prompt soltos).

## Impact

- Código: `internal/config/profiles.go` (`Resolve`, novo helper junto de `resolvedWritableDirs`) e testes em `internal/config/profiles_test.go`.
- Docs: `README.md` e `README.pt-BR.md` (linha `agents.json` da tabela de configuração: nota sobre `empty_prompt_args` em perfis personalizados).
- Sem impacto em `workspace.go`, `internal/ui`, sandbox ou ptyx: os argumentos chegam intactos ao processo (verificado em `ui/agents.go` → `sandbox.Build` → `ptyx.Spawn` → `windows.ComposeCommandLine`).
- Usuários com `agents.json` legado passam a abrir `@agy`, `@gemini` e `@opencode` sem prompt sem editar o arquivo.
