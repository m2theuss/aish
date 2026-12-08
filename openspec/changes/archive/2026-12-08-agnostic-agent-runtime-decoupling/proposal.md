# Proposal

## Why

Hoje o runtime de agentes do `aish` ainda mantém acoplamentos espalhados pelo código compilado: `<ConfigDir>/agents.json` nunca é gravado automaticamente no disco na inicialização, `shellenv` possui diretórios fixos exclusivos para um único agente (`Programs\claude` e `.claude/local`), `dropEmptyPromptArgs` remove apenas `-i` e `--prompt`, a colagem de imagem (`Ctrl+Shift+V`) consulta um mapa fixo de 5 nomes e falha para qualquer `@<qualquer-cli>` via fallback (`Profiles.Get` em vez de `GetOrFallback`), e a UI usa string fixa `"claude"` como default. Precisamos desacoplar completamente o motor de agentes para que qualquer CLI nova ou customizada funcione de forma uniforme, declarativa e sem recompilar, preservando 100% do funcionamento atual dos presets existentes no Windows e no Linux.

## What Changes

- **Auto-geração de `<ConfigDir>/agents.json` na abertura (`cmd/aish` + `internal/config`):**
  - Se `<ConfigDir>/agents.json` não existir ao iniciar o `aish`, gera o arquivo automaticamente no disco de forma atômica (`0600`) com os presets padrão (`agy`, `claude`, `gemini`, `codex`, `opencode`) e o bloco de `fallback` universal editável pelo usuário; se já existir, carrega e preserva integralmente as customizações do usuário.
- **Schema declarativo e modular em `agents.json` sem hardcode no core (`internal/config`):**
  - Suporte declarativo por perfil e no bloco `fallback` para `args`, `continue_args`, `empty_prompt_args` (eliminando o filtro hardcoded de `-i`/`--prompt`), `env`, `mcp_mode` (`workspace_file`, `env_vars`, `external_json` com caminho e chave configuráveis, generalizando o registro atômico em JSON externo com contagem de sessões ativas), `image_paste` (`path` ou `none`) e `extra_paths` opcionais.
  - Compatibilidade retroativa transparente com arquivos `agents.json` existentes (mapeando `config_format` legados automaticamente para o `mcp_mode` correspondente).
- **Remoção de hardcodes de fornecedor em `shellenv` e `ui` (`internal/shellenv`, `internal/ui`, `internal/settings`):**
  - `shellenv.CommonDirs` mantém apenas diretórios neutros de sistema e gerenciadores de ferramentas (`~/.local/bin`, `npm`, `bun`, `go/bin`, `cargo/bin`, `WindowsApps`, `/usr/local/bin`, etc.), recebendo caminhos adicionais declarativamente de `extra_paths` do catálogo.
  - Resolução centralizada do agente padrão quando o servidor não define `default_agent`: consulta preferência configurável em `settings.json` (`default_agent`) e, na ausência desta, `default_agent` do `agents.json`, removendo literais fixos como `"claude"` da camada de UI.
- **Fallback universal completo para `@<qualquer-cli>` (`internal/config` + `internal/ui`):**
  - Qualquer binário no `PATH` invocado com `@<nome>` (com ou sem prompt) recebe o `TabWorkspace` efêmero (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md`, `mcp.json`), as variáveis `AISH_MCP_URL`, `AISH_MCP_TOKEN`, `AISH_REMOTE_HOST`, `AISH_REMOTE_USER`, `AISH_REMOTE_PWD` e `AISH_MODE`, e suporte consistente à colagem de imagens salvas em `<TabWorkspace>/images/` conforme o template `fallback` (padrão `image_paste: "path"`).
- **Testes modulares e conformidade estrita OpenSpec:**
  - Suíte cobrindo auto-geração de `agents.json`, agente customizado arbitrário, fallback universal com e sem prompt, colagem de imagem em agente genérico, ausência de regressão nos 5 presets e validação `openspec validate --all --strict` 100% verde.

## Capabilities

### New Capabilities
- `declarative-agent-catalog`: Catálogo externo auto-gerado em `agents.json` com schema modular (`args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode`, `image_paste`, `extra_paths`), resolução configurável de agente padrão e template declarativo de fallback universal para qualquer binário CLI no `PATH`.

### Modified Capabilities
- `local-agent-executable-resolution`: Substitui diretórios fixos de um único fornecedor na busca de executáveis por diretórios neutros de sistema/gerenciadores combinados com caminhos extras declarativos do `agents.json`.
- `terminal-image-paste`: Substitui o mapa fixo de nomes de agentes pela resolução declarativa uniforme (`image_paste` no perfil e no `fallback` universal via `GetOrFallback`), habilitando colagem de imagem em agentes genéricos sem quebrar presets que declaram `none`.
- `ui-workspace-polish`: Divide a redação longa do requisito de zoom do terminal (>500 caracteres) mantendo todos os cenários existentes inalterados para conformidade com `openspec validate --all --strict`.

## Impact

- **`cmd/aish/main.go`**: inicialização passa a garantir `agents.json` em disco (`EnsureProfiles`) e alimentar caminhos extras declarativos no `shellenv.Default`.
- **`internal/config/`**: evolução retrocompatível de `CLIProfile`, `ProfileRegistry`, `FallbackConfig`, `MCPMode` (`workspace_file`, `env_vars`, `external_json`) e generalização do gerenciador de JSON MCP externo.
- **`internal/shellenv/`**: limpeza de `CommonDirs` removendo caminhos exclusivos de um único agente + suporte a `ExtraDirs`.
- **`internal/settings/` e `internal/ui/`**: leitura opcional de `default_agent` em `settings.json`, remoção de `"claude"` fixo em `app.go` e uso de `GetOrFallback` em `imagepaste.go`.
- **Zero impacto regressivo**: terminal VT, SSH/SFTP, cofre nativo, `SafetyGate`, ponte MCP HTTP/stdio e os 5 presets padrão continuam operando sem quebra no Windows e no Linux.
