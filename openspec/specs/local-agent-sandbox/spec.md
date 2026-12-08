# local-agent-sandbox Specification

## Purpose

Define o isolamento de processo local por sistema operacional para o agente de IA lançado pelo aish, reduzindo privilégios e ocultando dados sensíveis (config do aish e chaves SSH) como defesa em profundidade.

## Requirements

### Requirement: Níveis de sandbox por agente
O sistema SHALL suportar os níveis `strict`, `standard` e `off` por perfil de agente, e SHALL aplicar `strict` quando o perfil não declarar `sandbox`.

#### Scenario: Perfil sem campo sandbox
- **WHEN** um agente é iniciado com perfil que não declara `sandbox`
- **THEN** o isolamento é aplicado no nível `strict`

#### Scenario: Perfil com sandbox desativado
- **WHEN** o perfil declara `sandbox: "off"`
- **THEN** o agente é iniciado sem envelope de isolamento e o terminal da aba exibe aviso de que o isolamento está desativado

#### Scenario: Valor inválido
- **WHEN** `agents.json` contém `sandbox` fora de `strict`, `standard` ou `off`
- **THEN** o carregamento do perfil falha com erro de validação identificando o perfil

### Requirement: Isolamento Linux com bubblewrap
No Linux, quando `bwrap` estiver disponível, o sistema SHALL executar o agente com o sistema de arquivos montado somente-leitura, escrita permitida apenas no workspace efêmero da aba e em `/tmp`, e `~/.ssh` e `~/.config/aish` ocultos.

#### Scenario: Agente strict com bwrap disponível
- **WHEN** um agente `strict` inicia no Linux com `bwrap` no PATH
- **THEN** o comando efetivo é `bwrap` com raiz somente-leitura, workspace e `/tmp` graváveis, `~/.ssh` e `~/.config/aish` cobertos por tmpfs vazio, e o comando original do agente como alvo

#### Scenario: Nível standard
- **WHEN** um agente `standard` inicia com `bwrap` disponível
- **THEN** a rede e o diretório home permanecem acessíveis para leitura, mantendo `~/.ssh` e `~/.config/aish` ocultos e escrita restrita ao workspace e `/tmp`

#### Scenario: bwrap ausente
- **WHEN** `bwrap` não está no PATH e o nível não é `off`
- **THEN** o agente inicia sem isolamento de sistema de arquivos e o terminal da aba exibe aviso explícito de degradação, sem falhar silenciosamente

### Requirement: Isolamento Windows com Job Object
No Windows, o sistema SHALL associar o processo do agente a um Job Object com encerramento ao fechar o handle e limite de processos ativos, e SHALL restringir token/integridade e acesso ao diretório de config do aish e a `~/.ssh` quando suportado.

#### Scenario: Job Object aplicado
- **WHEN** um agente `strict` inicia no Windows
- **THEN** o processo e seus filhos pertencem a um Job Object que os encerra quando a sessão do agente é fechada

#### Scenario: Camada de token restrito indisponível
- **WHEN** a criação do token restrito falha ou não é suportada
- **THEN** o agente inicia apenas com o Job Object e o terminal da aba exibe aviso de isolamento parcial

### Requirement: Isolamento não altera o fluxo existente
O envelope de sandbox SHALL preservar variáveis de ambiente do agente, diretório de trabalho, PTY/ConPTY e a ponte MCP em loopback, sem alterar SSH/SFTP nem o `SafetyGate`.

#### Scenario: Agente isolado alcança a ponte MCP
- **WHEN** um agente `strict` inicia com a ponte MCP em `127.0.0.1`
- **THEN** o agente consegue chamar as ferramentas MCP usando `AISH_MCP_URL` e `AISH_MCP_TOKEN`
