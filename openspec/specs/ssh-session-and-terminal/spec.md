# ssh-session-and-terminal Specification

## Purpose

Define a interface desktop escura e minimalista, a gestão de abas coloridas, a multiplexação SSH/SFTP com verificação de host key e a emulação e renderização do terminal a 60 FPS em Windows 10/11 e Linux.

## Requirements

### Requirement: Minimalist dark workspace layout
The system SHALL render a dark, minimalist workspace composed exclusively of a top tab bar with per-server color indicators, an active terminal viewport, and a collapsible sidebar containing the search filter, server list, and an "Adicionar Servidor" action.

#### Scenario: Toggling the collapsible sidebar
- **WHEN** the user toggles the sidebar collapse control
- **THEN** the sidebar collapses or expands smoothly and the active terminal viewport recalculates and updates its column and row dimensions

### Requirement: SSH host key verification
The system SHALL verify every remote SSH server's host key against a local known-hosts registry using Trust On First Use (TOFU) and MUST block mismatched host keys unless explicitly approved by the user.

#### Scenario: Connecting to an unknown host for the first time
- **WHEN** the user connects to a server whose host key is not yet recorded
- **THEN** the system displays the host key fingerprint for confirmation before completing authentication and persists accepted keys locally

#### Scenario: Detecting a changed host key
- **WHEN** a server presents a host key that differs from the locally stored fingerprint
- **THEN** the system aborts the connection and presents a host key mismatch warning

### Requirement: Single-connection SSH and SFTP multiplexing
The system SHALL multiplex the interactive shell PTY channel, a persistent SFTP subsystem channel, and isolated command execution channels over a single authenticated SSH connection without installing any software, scripts, or daemons on the remote server.

#### Scenario: Opening an SSH session without remote footprint
- **WHEN** a tab connects to a remote host
- **THEN** the system authenticates once over standard SSH, opens the interactive shell PTY, and prepares SFTP and exec channels over the same connection without uploading or installing remote files

### Requirement: 60 FPS VT100/ANSI terminal emulation
The system SHALL interpret VT100/ANSI control sequences, 256/truecolor attributes, scrollback history (e.g., 5,000 lines), text selection, clipboard copy/paste, resilient remote `$PWD` tracking (via `OSC 7` and local `cd` detection), and resize events, rendering the terminal grid natively via GPU at up to 60 FPS on Windows 10/11 and Linux.

#### Scenario: High-throughput terminal output and resizing
- **WHEN** a remote command streams rapid ANSI-colored output or the user resizes the application window
- **THEN** the terminal renders updates smoothly without blocking UI interactions and sends updated window dimensions to the remote PTY

### Requirement: Tab lifecycle and connection keepalive
The system SHALL isolate SSH sessions per tab, send periodic SSH keepalive probes, and display clear disconnection states inside the affected tab without disrupting other open tabs.

#### Scenario: Remote connection drops unexpectedly
- **WHEN** a tab's SSH connection drops due to network loss or keepalive timeout
- **THEN** the system marks that tab as disconnected with a clear status notice while keeping all other open tabs fully functional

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
