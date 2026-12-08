# Spec Delta: local-agent-executable-resolution

## MODIFIED Requirements

### Requirement: Resolve agent executable beyond the process PATH
O sistema SHALL localizar o executável do agente procurando, em ordem, no `PATH` do processo, no `PATH` do shell de login do usuário (Unix), nos diretórios declarados em `extra_paths` no `agents.json` e nos diretórios neutros padrão de gerenciadores de pacotes e ferramentas do usuário, sem codificar pastas exclusivas de um único agente. O processo do agente SHALL receber o `PATH` ampliado.

#### Scenario: Aberto pelo launcher gráfico
- **WHEN** o aish é iniciado sem o PATH do shell de login e o executável do agente está em `~/.local/bin` ou em um `extra_paths` configurado em `agents.json`
- **THEN** `@<agente>` encontra e executa o binário

#### Scenario: Shell de login indisponível
- **WHEN** consultar o shell de login falha ou excede o tempo limite
- **THEN** a resolução continua com o PATH do processo, `extra_paths` e os diretórios comuns neutros, sem travar a UI
