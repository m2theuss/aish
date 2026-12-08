# Spec Delta

## ADDED Requirements

### Requirement: Automatic default keys and ssh-agent authentication
Quando o servidor usa o método "chaves do sistema" (ou não possui senha nem chave salva no aish), o cliente SSH SHALL tentar, nesta ordem, as chaves do ssh-agent (via `SSH_AUTH_SOCK`; o pipe do agente OpenSSH do Windows não é suportado), o arquivo de chave opcional informado no formulário e as chaves `~/.ssh/id_ed25519`, `~/.ssh/id_ecdsa` e `~/.ssh/id_rsa` existentes, antes de falhar. A verificação TOFU de host key SHALL permanecer obrigatória.

#### Scenario: Chave padrão aceita
- **WHEN** o servidor não tem credencial no aish e `~/.ssh/id_ed25519` é aceita pelo servidor
- **THEN** a sessão conecta sem pedir senha

#### Scenario: Agent disponível
- **WHEN** não há chave padrão utilizável, mas o ssh-agent possui uma chave aceita
- **THEN** a sessão conecta usando o agent

#### Scenario: Chave protegida por passphrase
- **WHEN** uma chave padrão está cifrada e nenhuma passphrase foi informada
- **THEN** essa chave é ignorada, as demais fontes são tentadas e o erro final informa que a chave exige passphrase

### Requirement: Clear authentication failure
Quando nenhum método funcionar, o sistema SHALL exibir erro que liste as fontes tentadas (agent, cada chave padrão e o motivo de falha ou ausência) e oriente como configurar credencial, sem expor `attempted methods [none]` e sem registrar conteúdo secreto.

#### Scenario: Nenhum método disponível
- **WHEN** não há agent, chaves padrão nem credencial salva
- **THEN** a aba mostra mensagem localizada dizendo que nenhum método estava disponível e como adicionar senha ou chave
