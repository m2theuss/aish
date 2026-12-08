# inline-ai-trigger-and-pty Specification

## Purpose

Controla a interceptação local do gatilho `@` no terminal SSH ativo, a gestão do workspace efêmero por aba com contexto compartilhado, a execução de agentes CLI locais em pseudoterminal nativo e o retorno contínuo ao prompt SSH remoto.

## Requirements

### Requirement: Inline @ trigger interception at line start
When the active terminal is in normal screen buffer and the cursor is at the start of a shell command line, typing `@` MUST intercept input locally before sending any bytes to the remote SSH channel.

#### Scenario: Invoking an AI prompt with @ at command start
- **WHEN** the user is at an empty shell line in normal screen buffer and types `@ verifica o que derrubou o nginx` followed by Enter
- **THEN** the system captures the line locally without transmitting `@` or the prompt text to the remote SSH server and initiates local AI CLI attachment

### Requirement: Pass-through in alternate screen and literal escape
The system SHALL bypass `@` interception while the remote session is in alternate screen buffer and SHALL transmit a literal `@` to the remote shell when the user enters `@@`.

#### Scenario: Typing @ inside a remote full-screen editor
- **WHEN** the remote session activates alternate screen buffer (such as `vim` or `htop`) and the user types `@`
- **THEN** the system forwards `@` directly to the remote SSH PTY without entering local AI composition mode

#### Scenario: Sending a literal @ at the start of a remote command
- **WHEN** the user types `@@` at the start of a normal shell line
- **THEN** the system exits local `@` composition and sends a single literal `@` to the remote SSH PTY

### Requirement: Agent selector and cancellation during local composition
The system SHALL parse `@<agent> <prompt>` to select the named local CLI profile or `@ <prompt>` to select the configured default agent, support local editing (Backspace, cursor arrows, paste), and abort cleanly without sending anything to the remote server if cancelled.

#### Scenario: Cancelling local @ composition with Escape or Backspace
- **WHEN** the user types `@` to enter local composition mode and then presses Escape, Ctrl+C, or deletes `@` with Backspace
- **THEN** the system returns to normal SSH pass-through mode with zero bytes transmitted to the remote shell

### Requirement: Ephemeral per-tab AI workspace and shared context
Each open tab SHALL allocate an exclusive temporary local workspace directory (removed when the tab closes), execute invoked AI CLIs with that directory as working directory, refresh `CLAUDE.md`, `GEMINI.md`, and `AGENTS.md` with server metadata, tracked remote `$PWD`, active safety mode, the last ~60 visible terminal lines, and a concise log of prior MCP actions in that tab, and pass native continuation flags on subsequent calls for the same agent within that tab.

#### Scenario: Switching or continuing AI agents inside the same tab
- **WHEN** the user invokes an AI CLI after running manual commands or a prior `@` session in the same tab
- **THEN** the refreshed workspace context files provide the latest terminal output, tracked remote `$PWD`, and prior MCP action summary, and subsequent calls to the same agent resume its native workspace session

### Requirement: Local native PTY attachment in tab viewport
While an invoked local AI CLI agent is active, the system SHALL spawn the CLI inside a native local pseudoterminal (ConPTY on Windows 10/11, Unix PTY on Linux) attached to the same tab terminal viewport, forwarding user input, ANSI output, and resize events to the agent.

#### Scenario: Interacting with an AI CLI TUI inside the tab
- **WHEN** the local AI CLI prompts for user confirmation or streams colored TUI output
- **THEN** the tab viewport renders the CLI's ANSI output directly and forwards the user's keystrokes and terminal size changes to the local PTY

### Requirement: Seamless return to remote SSH prompt
When the local AI CLI process exits, the system MUST close the local pseudoterminal and ephemeral bridge and restore keyboard focus to the active remote SSH shell prompt.

#### Scenario: AI CLI finishes execution
- **WHEN** the attached AI CLI process terminates with any exit code
- **THEN** the system displays a brief local completion status, tears down the ephemeral MCP bridge, and resumes normal SSH pass-through on the same tab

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
