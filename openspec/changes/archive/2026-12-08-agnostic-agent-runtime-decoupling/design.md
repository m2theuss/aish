# Design

## Context

Ver `proposal.md - Why` para a motivação completa. Na inspeção atual do código:
- `cmd/aish/main.go:80-83` chama apenas `config.LoadProfiles(paths.ProfilesPath())` e nunca persiste `agents.json` na primeira execução (`SaveProfiles` só é chamado em `profiles_test.go`).
- `internal/config/profiles.go:57-74` usa o mapa fixo `presetImagePaste` (`claude`, `agy`, `gemini` = `path`; `codex`, `opencode` = `none`), fazendo com que qualquer novo perfil ou `@qualquer-cli` sem campo explícito caia em `ImagePasteNone`.
- `internal/ui/imagepaste.go:90-94` consulta `s.deps.Profiles.Get(fg.Name)` em vez de `GetOrFallback(fg.Name)`, bloqueando colagem de imagem para qualquer binário invocado via fallback universal.
- `internal/config/profiles.go:718-730` (`dropEmptyPromptArgs`) remove apenas `"-i"` e `"--prompt"` antes de `"{{prompt}}"` quando o prompt é vazio.
- `internal/config/agy_mcp.go` e `MCPConfigFormatAgyGlobal` acoplam o registro em JSON externo exclusivamente ao caminho fixo `~/.gemini/config/mcp_config.json` e à chave `"aish_session"` sem contagem de sessões simultâneas entre abas.
- `internal/shellenv/shellenv.go:57,63,71` codifica `Programs\claude` e `.claude/local` diretamente em `CommonDirs`.
- `internal/ui/app.go:344` codifica `defAgent := "claude"` ao abrir o modal de adicionar servidor.

## Goals / Non-Goals

**Goals:**
- Gerar `<ConfigDir>/agents.json` automaticamente na primeira abertura e preservá-lo nas aberturas seguintes.
- Tornar todo o comportamento por agente 100% orientado por dados declarativos em `agents.json` (`args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode`, `image_paste`, `extra_paths` e bloco `fallback`), sem nomes de IAs hardcoded na lógica de resolução, `shellenv` ou UI.
- Garantir que qualquer binário arbitrário no `PATH` (`@qualquer-cli`) funcione com e sem prompt, receba o workspace completo + variáveis `AISH_*` e suporte colagem de imagem por caminho no workspace.
- Manter 100% de compatibilidade retroativa com arquivos `agents.json` existentes e com os 5 presets (`agy`, `claude`, `gemini`, `codex`, `opencode`) no Windows e no Linux.
- Garantir `go vet ./...`, `go test -count=1 ./...` e `openspec validate --all --strict` 100% verdes.

**Non-Goals:**
- Não alterar a máquina de estados VT (`internal/terminal`), o transporte SSH/SFTP (`internal/sshx`), o cofre do SO (`internal/vault`), o `SafetyGate` (`internal/mcpbridge`) nem o layout visual do aplicativo.
- Não introduzir novas dependências externas em `go.mod`.

## Decisions

### 1. Persistência automática e segura de `agents.json` (`EnsureProfiles`)
- **Escolha:** Introduzir `config.EnsureProfiles(path string) (*ProfileRegistry, error)`:
  - Se `path` existir, delega para `LoadProfiles(path)` (validando e preservando edições, adições ou remoções feitas pelo usuário).
  - Se `errors.Is(err, os.ErrNotExist)`, constrói `DefaultProfileRegistry()`, grava atomicamente com `SaveProfiles(path, reg)` (`0600`) e retorna `reg`.
  - Em `cmd/aish/main.go`, `run(...)` chama `config.EnsureProfiles(paths.ProfilesPath())`.
- **Alternativas consideradas:** Recriar ou mesclar presets faltantes a cada boot. Rejeitado porque impediria o usuário de remover um preset que não deseja ver nas sugestões do `@`.

### 2. Schema modular com `mcp_mode`, `empty_prompt_args` e `fallback` (100% retrocompatível)
- **Escolha:** Expandir `CLIProfile` e `ProfileRegistry` de forma retrocompatível:
  - **`MCPMode` (`json:"mcp_mode,omitempty"`):**
    - `"workspace_file"`: grava o JSON MCP relativo ao workspace em `config_path` (default `"mcp.json"`), usando `config_format` (`"mcp-servers-http"` padrão, `"mcp-servers-stdio"`, ou `"http-url"` / alias legado `"gemini-http-url"`).
    - `"env_vars"`: não grava arquivo MCP; entrega a ponte exclusivamente pelas variáveis `AISH_MCP_URL`, `AISH_MCP_TOKEN` e `env` declaradas no perfil.
    - `"external_json"`: registra atomicamente a entrada de sessão no arquivo JSON externo indicado por `external_mcp_path` (suportando expansão de `~`, ex.: `"~/.gemini/config/mcp_config.json"`) sob `mcpServers.<external_mcp_key>` (default `"aish_session"`), mantendo contagem de referências por `(caminho, chave)` em memória no processo para que encerrar uma aba não remova a entrada enquanto outra aba ativa estiver usando o mesmo arquivo externo, e limpando no `cleanup` da última sessão.
    - *Compatibilidade:* Se `mcp_mode` vier vazio em um JSON antigo ou struct de teste, `EffectiveMCPMode()` deriva automaticamente de `ConfigFormat` (`agy-mcp-config` → `external_json`; `none` → `env_vars`; demais formatos → `workspace_file`), e `Transport` vazio assume `"http"`.
  - **`EmptyPromptArgs` (`*[]string` em `json:"empty_prompt_args,omitempty"` e `ContinueEmptyPromptArgs *[]string` opcional):**
    - Quando o prompt é vazio (`@<agente>`), se `EmptyPromptArgs != nil` (ou `ContinueEmptyPromptArgs != nil` em continuação), usa exatamente essa lista declarativa expandida!
    - Se o usuário criar um perfil customizado sem declarar `empty_prompt_args`, o resolvedor apenas omite tokens que contenham `{{prompt}}` (ex.: `"{{prompt}}"` ou `"--prompt={{prompt}}"`), eliminando completamente o `if out[n-1] == "-i" || out[n-1] == "--prompt"` hardcoded do core.
    - Nos presets gerados em `DefaultProfileRegistry()`, cada perfil declara explicitamente `empty_prompt_args` (ex.: `[]` para `agy`, `codex`, `opencode`; flags MCP/disallowedTools sem `{{prompt}}` para `claude`; `["--skip-trust"]` para `gemini`).
  - **`ImagePaste` declarativo + bloco `Fallback` (`ProfileRegistry.Fallback`):**
    - Remove `presetImagePaste` do código: cada preset em `DefaultProfileRegistry()` traz seu `ImagePaste` explícito no struct/JSON (`"path"` para `agy`, `claude`, `gemini`; `"none"` para `codex`, `opencode`), e o bloco `fallback` em `ProfileRegistry` traz `image_paste: "path"` por padrão.
    - Para qualquer perfil customizado em `agents.json` que omita `image_paste`, `EffectiveImagePaste` herda o padrão do `fallback` do registro (`"path"` quando não sobrescrito), permitindo desligar com `"image_paste": "none"`.
    - Em `internal/ui/imagepaste.go`, `deliverImage` passa a usar `s.deps.Profiles.GetOrFallback(fg.Name)` (em vez de `Get`), habilitando colagem de imagens salvas em `<TabWorkspace>/images/` para qualquer `@qualquer-cli` genérico.

### 3. Limpeza de `shellenv` e `extra_paths` declarativos
- **Escolha:**
  - Remover `filepath.Join(v, "Programs", "claude")` e `filepath.Join(home, ".claude", "local")` de `shellenv.CommonDirs`.
  - Adicionar `ExtraPaths []string` (`json:"extra_paths,omitempty"`) no `ProfileRegistry` (com suporte a `~` e variáveis de ambiente como `%LOCALAPPDATA%` / `$HOME`) e método `Resolver.SetExtraDirs(dirs []string)` em `internal/shellenv`, configurado em `cmd/aish/main.go` após `EnsureProfiles`. Se desejado nos presets iniciais de `agents.json`, caminhos extras ficam visíveis e editáveis no JSON em vez de compilados no pacote `shellenv`.

### 4. Resolução configurável do agente padrão (`server -> settings.json -> agents.json`)
- **Escolha:**
  - Adicionar `settings.GetString(dir, key string) (string, bool)` em `internal/settings/settings.go`.
  - Criar helper único de resolução do agente padrão (usado tanto em `App` ao abrir `ServerModal.OpenAdd` quanto em `TabSession.launchAgent` quando `cmd.Agent` e `server.DefaultAgent` estão vazios):
    1. `server.DefaultAgent` (se preenchido no servidor)
    2. `settings.GetString(paths.Dir, "default_agent")` (se configurado em `settings.json`)
    3. `profiles.DefaultAgent` (de `agents.json`)
    4. Primeiro perfil disponível em `profiles.Names()`, sem nenhuma string `"claude"` hardcoded em `internal/ui/`.

## Risks / Trade-offs

- **[Risco] Testes legados que instanciam `CLIProfile{Name: "claude"}` em memória sem passar por `DefaultProfileRegistry()` esperando `EffectiveImagePaste() == "path"`** → *Mitigação:* Com o padrão declarativo herdando `"path"` quando `ImagePaste == ""` (e presets que não suportam declarando explicitamente `ImagePasteNone` em `DefaultProfileRegistry()`), perfis customizados e `@qualquer-cli` funcionam com colagem de imagem out-of-the-box; revisar e alinhar `TestImagePasteDefaultsFollowThePresetAndCustomProfilesAreOff` em `profiles_test.go` com o novo contrato especificado em `terminal-image-paste`.
- **[Risco] `DisallowUnknownFields` em `ParseProfilesJSON` ao evoluir `agents.json`** → *Mitigação:* Manter validação estrita de campos declarados no novo schema (`version`, `default_agent`, `extra_paths`, `fallback`, `profiles` e campos de `CLIProfile`) para detectar erros de digitação do usuário, garantindo suporte total aos campos antigos (`transport`, `config_format`, `config_path`) e novos (`mcp_mode`, `empty_prompt_args`, `external_mcp_path`, `external_mcp_key`).
