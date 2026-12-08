# aish

**`aish`** (AI + SSH) is a lightweight native desktop SSH client with inline `@` triggers for local AI CLI agents, built in Go (`1.25.1`) with a GPU-accelerated [Gio](https://gioui.org) interface (no embedded browser/WebView) and zero remote server footprint.

[Português (Brasil)](README.pt-BR.md) · [Installation](docs/installation.md) · [Usage](docs/usage.md) · [Security](docs/security.md) · [Build](docs/build.md)

## Key Features

- **Minimalist Dark Workspace (Gio GPU):** Top color-coded server tabs, collapsible server sidebar with instant search filter, double-click to connect, right-click for Edit/Delete (with confirmation), and Win32 dark titlebar integration.
- **English and Portuguese (Brazil) UI:** language selector in the top bar, persisted in `settings.json`.
- **SSH authentication:** password, or "System keys" (ssh-agent plus `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa`); host keys verified with TOFU in all cases.
- **Zero Remote Footprint:** Operates exclusively over standard SSH and SFTP (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`), multiplexing the interactive PTY shell, persistent SFTP subsystem, and isolated `exec` channels over a single authenticated connection, with no scripts, daemons, or binaries installed on remote hosts.
- **Native OS Credential Vault:** Server metadata lives in `servers.json`, while SSH passwords, private keys, and passphrases are stored exclusively in the OS native credential store (Win32 Credential Manager on Windows 10/11; D-Bus Secret Service on Linux) via opaque `aish:cred:<uuid>` references, paired with TOFU `known_hosts` verification.
- **Agent sessions:** `@<agent>` opens an interactive agent, `Suspend` frees the tab while keeping the SSH connection and the agent, a session selector in the tab corner resumes or ends each session, and `Ctrl+C` twice ends an unresponsive agent. See [usage](docs/usage.md).
- **Inline `@` AI Trigger & Local PTY:** Typing `@<agent> <prompt>` (or `@ <prompt>` for the server's default agent) at the start of a normal shell line intercepts input locally before sending bytes to the remote server. The requested CLI runs inside a native local pseudoterminal (`github.com/aymanbagabas/go-pty`: ConPTY on Windows, `/dev/ptmx` on Linux) within the same tab viewport, then returns seamlessly to the SSH prompt on exit.
- **Provider-Agnostic via Ephemeral MCP Bridge:** Each invocation starts an in-memory Streamable HTTP MCP server (`github.com/modelcontextprotocol/go-sdk/mcp`) bound to `127.0.0.1:0` with a CSPRNG Bearer token (plus an `aish --mcp-bridge` `stdio` proxy for stdio-only CLIs).
- **Per-Tab Ephemeral Workspaces & Auto-Generated `agents.json`:** Each tab runs CLIs inside a temporary workspace directory (`CLAUDE.md`, `GEMINI.md`, `AGENTS.md` refreshed with server info, tracked `$PWD`, active safety mode, last ~60 terminal lines, and MCP action history). On first launch, `aish` auto-generates an editable `<ConfigDir>/agents.json` supporting `args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode` (`workspace_file`, `env_vars`, `external_json`), `image_paste` (`path`/`none`), `extra_paths`, and a configurable `fallback` block so any unlisted binary on `PATH` invoked via `@<cli>` works out of the box with workspace files, standard `AISH_*` env vars, and image paste.

## Architecture Overview

```text
+-------------------------------------------------------------------+
|  aish Desktop (Go 1.25.1 + Gio GPU + charmbracelet/x/vt)          |
|                                                                   |
|  [Sidebar] + [Color Tabs] ---> [TabSession]                       |
|                                  |-- InputRouter (@ trigger)      |
|                                  |-- LocalPTY (go-pty) <-> CLI    |
|                                  |-- TabWorkspace (CLAUDE/GEMINI) |
|                                  |-- MCP Bridge (127.0.0.1:0)     |
|                                  |-- SafetyGate (RO / RW)         |
|                                  +-- sshx (*ssh.Client + SFTP)    |
+-------------------------------------------------------------------+
                                   |
                         Standard SSH / SFTP
                                   v
                    [ Remote Host (Zero Footprint) ]
```

### Package Layout

- `cmd/aish`: Application entrypoint, CLI flags (`--version`, `--config-dir`, `--mcp-bridge`, `--smoke-exit`), and Windows `.ico`/`.syso` resource.
- `internal/config`: `servers.json` catalog, editable `agents.json` profiles, `agy` MCP config registration, and `TabWorkspace` context sync.
- `internal/vault`: Win32 Credential Manager (`vault_windows.go`) and Linux D-Bus Secret Service (`vault_linux.go`) backends.
- `internal/sshx`: Single-connection SSH/SFTP multiplexing, TOFU `known_hosts`, `Stat()`/`Seek()` tailing, head+tail truncation, and in-memory `sudo -S`.
- `internal/terminal`: `charmbracelet/x/vt` wrapper with 5,000-line scrollback, selection/clipboard, `OSC 7` + `cd` `$PWD` tracking, response pipe draining, and `@` state machine.
- `internal/ptyx`: Cross-platform local PTY wrapper (`go-pty`).
- `internal/mcpbridge`: Authenticated loopback MCP server, `stdio` proxy, `sftp_*` / `ssh_exec` tools, and `SafetyGate`.
- `internal/ui`: Gio dark workspace, GPU terminal renderer, modals, and 1-click approval banners.

## Build & Run

Go `1.25.1+`. Quick native build scripts are included at the repository root (zero external tools needed on Windows):

- **Windows 10/11 (PowerShell / CMD, `CGO_ENABLED=0`):**
  ```powershell
  .\build.bat              # runs go vet, go test -count=1 ./..., embeds the icon (.syso), verifies PE icon, writes dist/aish-windows-amd64.exe + aish.exe
  .\build.bat -SkipTests   # fast build (runs go vet + embeds icon, skips go test)
  # Or directly:
  powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -SkipTests
  ```
- **Linux (X11 / Wayland, `CGO_ENABLED=1`):**
  ```bash
  ./build.sh               # checks pkg-config Gio deps, runs go vet + go test -count=1 ./..., writes dist/aish-linux-$(uname -m)
  ./build.sh --skip-tests  # fast build without running tests
  ```

The portable Linux binary sets `_NET_WM_ICON` directly on X11 windows and silently syncs `~/.local/share/applications/aish.desktop` + `hicolor` icons on launch so the taskbar/dock displays the `aish` logo immediately on double-click without manual installation. Exact dependency lists and `packaging/build.sh` cross-compilation notes are in [docs/build.md](docs/build.md).

## Safety Model (Read mode vs Edit mode)

Every tab starts in **Read mode** mode by default:

1. **SFTP Reads (`sftp_list`, `sftp_stat`, `sftp_read`, `sftp_tail`):** Always permitted using bounded line windows and `Stat()`/`Seek()` tailing so multi-gigabyte logs are never downloaded in full.
2. **SFTP Writes (`sftp_write`, `sftp_patch`):** Blocked immediately while the tab is in Read mode mode.
3. **Remote Execution (`ssh_exec`) in Read mode:**
   - Commands matching the strict diagnostic allowlist (`journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat` without shell chaining or redirection operators) execute directly.
   - Any other command pauses and displays an inline **1-click `Allow (once)` / `Deny`** confirmation banner in the tab.
4. **Live Edit mode Toggle & `sudo -S`:** Clicking the tab's mode toggle switches the active in-memory `SafetyGate` immediately without restarting the SSH connection or AI CLI. Privileged `sudo -S` execution is only permitted in Edit mode mode after explicit user approval with an in-memory password prompt.

## Status & License

Active development (`v0.1.0`). This project is licensed under the MIT License, see the [LICENSE](LICENSE) file.
