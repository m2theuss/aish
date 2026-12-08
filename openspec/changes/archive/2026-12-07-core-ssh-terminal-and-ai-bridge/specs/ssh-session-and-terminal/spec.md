# Spec Delta

## Purpose

Define a interface desktop escura e minimalista, a gestão de abas coloridas, a multiplexação SSH/SFTP com verificação de host key e a emulação e renderização do terminal a 60 FPS em Windows 10/11 e Linux.

## ADDED Requirements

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
