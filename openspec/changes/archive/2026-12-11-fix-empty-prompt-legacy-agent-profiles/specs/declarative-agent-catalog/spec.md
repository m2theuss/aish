# Spec Delta: declarative-agent-catalog

## ADDED Requirements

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
