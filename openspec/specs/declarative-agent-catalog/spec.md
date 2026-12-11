# declarative-agent-catalog Specification

## Purpose

Define o catálogo externo auto-gerado `agents.json`, o schema declarativo modular para qualquer agente CLI local (incluindo modos MCP, argumentos sem prompt, variáveis de ambiente e colagem de imagem) e o template configurável de fallback universal para binários arbitrários no `PATH`.

## Requirements

### Requirement: Automatic generation of agents.json on first launch
Ao iniciar, o sistema SHALL verificar se `<ConfigDir>/agents.json` existe; caso não exista, SHALL criá-lo atomicamente no disco com permissão restrita ao usuário contendo os presets padrão e o bloco `fallback` editável. Quando o arquivo já existir, o sistema SHALL carregá-lo preservando integralmente as edições do usuário.

#### Scenario: Primeiro início cria agents.json editável
- **WHEN** o aplicativo inicia em um diretório de configuração sem `agents.json`
- **THEN** `<ConfigDir>/agents.json` é gravado no disco com os presets iniciais, `default_agent` e a configuração `fallback`

#### Scenario: Edições do usuário preservadas em inícios seguintes
- **WHEN** o usuário adiciona, edita ou remove perfis em `agents.json` e reinicia o aplicativo
- **THEN** o catálogo personalizado é carregado sem sobrescrever nem restaurar perfis removidos

### Requirement: Declarative modular profile schema without core hardcoding
Cada perfil em `agents.json` SHALL suportar configuração declarativa de `command`, `args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode` (`workspace_file`, `env_vars` ou `external_json`), `image_paste` (`path` ou `none`) e `extra_paths` opcionais, sem depender de listas fixas de flags ou nomes de fornecedores no código compilado.

#### Scenario: Invocação sem prompt usa empty_prompt_args declarativo
- **WHEN** um perfil declara `empty_prompt_args` e o usuário confirma `@<agente>` sem texto de prompt
- **THEN** o agente é iniciado exatamente com os argumentos expandidos de `empty_prompt_args`, sem argumentos vazios residuais

#### Scenario: Modos declarativos de integração MCP
- **WHEN** um perfil configura `mcp_mode` como `workspace_file`, `env_vars` ou `external_json`
- **THEN** o sistema respectivamente grava o arquivo MCP relativo no workspace da aba, exporta apenas as variáveis de ambiente MCP ou registra e limpa atomicamente a sessão no arquivo JSON externo configurado

#### Scenario: Compatibilidade retroativa com perfis existentes
- **WHEN** um `agents.json` existente utiliza campos `transport` e `config_format` sem declarar `mcp_mode`
- **THEN** o sistema infere o `mcp_mode` equivalente e executa o perfil sem erro nem quebra de compatibilidade

### Requirement: Universal fallback for arbitrary PATH binaries
Quando o usuário invoca `@<nome>` para um binário que não consta na lista `profiles` de `agents.json`, o sistema SHALL sintetizar a invocação a partir do bloco declarativo `fallback` do catálogo, entregando o workspace efêmero da aba (`AGENTS.md`, `CLAUDE.md`, `GEMINI.md` e `mcp.json`), as variáveis `AISH_MCP_URL`, `AISH_MCP_TOKEN`, `AISH_REMOTE_HOST`, `AISH_REMOTE_USER`, `AISH_REMOTE_PWD` e `AISH_MODE`, e suporte consistente a `image_paste`.

#### Scenario: Agente arbitrário invocado com prompt via fallback
- **WHEN** `ia-ultra-hight` existe no `PATH`, não está listado em `profiles` e o usuário executa `@ia-ultra-hight analisar logs`
- **THEN** o binário inicia no workspace da aba com `mcp.json`, variáveis `AISH_*` populadas e o prompt expandido segundo o template `fallback`

#### Scenario: Agente arbitrário invocado sem prompt abre interativo
- **WHEN** o usuário executa `@ia-ultra-hight` sem prompt
- **THEN** o binário inicia em modo interativo no PTY da aba usando `empty_prompt_args` do `fallback`, sem receber string vazia

### Requirement: Configurable default agent resolution without UI literals
Quando `@ <prompt>` é invocado ou um novo servidor é cadastrado sem agente específico, o sistema SHALL resolver o agente padrão consultando, em ordem, o `default_agent` do servidor, a preferência `default_agent` em `settings.json` e o `default_agent` de `agents.json`, sem usar nomes fixos codificados na interface.

#### Scenario: Preferência em settings.json prevalece quando servidor não define agente
- **WHEN** o servidor tem `default_agent` vazio e `settings.json` define `"default_agent": "meu-cli"`
- **THEN** `@ verificar status` e o valor inicial sugerido pela configuração utilizam `meu-cli`

#### Scenario: Fallback para default_agent do agents.json
- **WHEN** nem o servidor nem `settings.json` definem `default_agent` e `agents.json` define `"default_agent": "agy"`
- **THEN** o sistema utiliza `agy` como agente padrão

### Requirement: Campo declarativo de sandbox por perfil
Cada perfil e o bloco `fallback` de `agents.json` SHALL aceitar o campo opcional `sandbox` com valores `strict`, `standard` ou `off`, e o valor efetivo SHALL ser `strict` quando omitido.

#### Scenario: Valor efetivo padrão
- **WHEN** um perfil não declara `sandbox`
- **THEN** o nível efetivo resolvido é `strict`

#### Scenario: Agente de fallback
- **WHEN** o usuário invoca um binário via `fallback` sem `sandbox` declarado
- **THEN** o agente roda em `strict`

#### Scenario: Valor desconhecido rejeitado
- **WHEN** um perfil declara `sandbox: "paranoid"`
- **THEN** a validação falha com `ErrInvalidProfile`


### Requirement: Presets embutidos sem empty_prompt_args herdam o padrão do preset
Quando um perfil de `agents.json` tem o nome de um preset embutido, não declara `empty_prompt_args` e mantém os `args` e `continue_args` idênticos aos do preset, o sistema SHALL usar o `empty_prompt_args` do preset embutido ao invocar o agente sem prompt, sem reescrever o arquivo.

#### Scenario: agy legado sem prompt abre o agente interativo
- **WHEN** `agents.json` contém o perfil `agy` com `args: ["-i", "{{prompt}}"]` e sem `empty_prompt_args`, e o usuário confirma `@agy` sem texto
- **THEN** o `agy` é iniciado sem nenhum argumento, sem `-i` solto e sem string vazia

#### Scenario: gemini legado sem prompt mantém apenas flags independentes de prompt
- **WHEN** `agents.json` contém o perfil `gemini` com os `args` originais do preset e sem `empty_prompt_args`, e o usuário confirma `@gemini` sem texto
- **THEN** o `gemini` é iniciado apenas com `--skip-trust`, sem `-i` solto

#### Scenario: opencode legado sem prompt abre sem flag solto
- **WHEN** `agents.json` contém o perfil `opencode` com os `args` originais do preset e sem `empty_prompt_args`, e o usuário confirma `@opencode` sem texto
- **THEN** o `opencode` é iniciado sem `--prompt` solto

#### Scenario: Com prompt, os argumentos do perfil legado permanecem inalterados
- **WHEN** o perfil `agy` legado é invocado com `@agy verifica os logs`
- **THEN** o `agy` recebe exatamente `-i` seguido do texto como um único argumento, e na continuação `-c -i` seguido do texto

#### Scenario: Arquivo do usuário não é reescrito
- **WHEN** um `agents.json` legado é carregado e o agente é invocado sem prompt
- **THEN** o conteúdo e a data de modificação de `agents.json` permanecem os mesmos

### Requirement: Perfis personalizados não herdam empty_prompt_args do preset
O sistema SHALL NOT aplicar o `empty_prompt_args` de um preset embutido a um perfil que declare o próprio `empty_prompt_args` ou `continue_empty_prompt_args`, ou cujos `args` ou `continue_args` difiram dos do preset. Nesses casos, o sistema SHALL seguir apenas o que o arquivo declara.

#### Scenario: empty_prompt_args declarado pelo usuário prevalece
- **WHEN** o perfil `agy` declara `empty_prompt_args: ["--model", "x"]` e o usuário confirma `@agy` sem texto
- **THEN** o `agy` é iniciado exatamente com `--model x`

#### Scenario: Args editados desativam a herança
- **WHEN** o perfil `agy` declara `args: ["--effort", "high", "-i", "{{prompt}}"]` sem `empty_prompt_args` e o usuário confirma `@agy` sem texto
- **THEN** o resolvedor omite apenas os tokens que contêm `{{prompt}}`, sem aplicar o `empty_prompt_args` do preset, e o resultado reflete somente o que o usuário declarou

#### Scenario: Perfil com nome fora dos presets não é afetado
- **WHEN** um perfil `meu-cli` sem `empty_prompt_args` é invocado sem prompt
- **THEN** o resolvedor omite apenas os tokens que contêm `{{prompt}}`, como antes
