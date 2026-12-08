# Spec Delta

## ADDED Requirements

### Requirement: Agent name without prompt starts an interactive session
Ao confirmar `@<agente>` sem texto depois do nome, o sistema SHALL iniciar o agente sem argumento de prompt, como sessão interativa normal. `@` isolado (sem nome) e `@ ` sem texto continuam sem executar e permanecem na composição.

#### Scenario: Somente o nome do agente
- **WHEN** o usuário digita `@claude` e pressiona Enter
- **THEN** o agente `claude` abre interativo no PTY da aba, sem argumento de prompt vazio

#### Scenario: Apenas arroba
- **WHEN** o usuário digita `@` e pressiona Enter
- **THEN** nada é executado e a composição continua aberta com a lista de agentes

### Requirement: Trigger and agent list available after stopping an agent
Depois que um agente é parado, suspenso ou termina, o sistema SHALL restaurar a entrada para o shell SSH da mesma sessão, de modo que `@` no início da linha abra a composição com a lista de agentes configurados, sem reconectar.

#### Scenario: Parar e usar novamente
- **WHEN** o usuário clica em "Parar" durante um agente e depois digita `@` no início de uma linha
- **THEN** a composição abre e lista os agentes disponíveis

#### Scenario: Parada com PTY que não sinaliza fim
- **WHEN** o PTY local não devolve EOF após o encerramento do processo
- **THEN** a aba ainda sai do modo de agente em tempo limitado e a entrada volta ao shell SSH

### Requirement: Ctrl+C ends the foreground agent session
Com um agente em primeiro plano, Ctrl+C SHALL ser enviado ao agente. Se o agente não encerrar, um segundo Ctrl+C em até 2 segundos SHALL interromper o processo (primeiro sinal de interrupção e, após 1 segundo sem saída, encerramento forçado), encerrar a sessão do agente e devolver o terminal ao shell SSH da mesma conexão, com o prompt exibido novamente. A sessão SSH SHALL permanecer conectada.

#### Scenario: Agente responde ao Ctrl+C
- **WHEN** o usuário pressiona Ctrl+C e o agente encerra
- **THEN** o terminal volta ao prompt do shell SSH

#### Scenario: Agente não responde
- **WHEN** o usuário pressiona Ctrl+C duas vezes em até 2 segundos e o agente continua vivo
- **THEN** a sessão do agente é encerrada à força e o prompt do shell SSH reaparece, sem eco acumulado de `^C`

#### Scenario: Processo já terminou
- **WHEN** o processo do agente já saiu mas o PTY não sinalizou fim
- **THEN** o primeiro Ctrl+C devolve o terminal ao shell SSH
