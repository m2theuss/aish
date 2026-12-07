# aish

**`aish`** (AI + SSH) is a lightweight native desktop SSH client with inline `@` triggers for local AI CLI agents, built in Go (`1.25.1`) with a GPU-accelerated [Gio](https://gioui.org) interface (`~16.4 MB` Windows binary, no embedded browser/WebView) and zero remote server footprint.

## Demo

![aish demo](docs/demo.gif)

> *Note: Place a recording at `docs/demo.gif` to display the live walkthrough above.*

## Key Features

- **Minimalist Dark Workspace (Gio GPU):** Top color-coded server tabs, collapsible server sidebar with instant search filter, double-click to connect, right-click to edit, and Win32 dark titlebar integration.
- **Zero Remote Footprint:** Operates exclusively over standard SSH and SFTP (`golang.org/x/crypto/ssh` + `github.com/pkg/sftp`), multiplexing the interactive PTY shell, persistent SFTP subsystem, and isolated `exec` channels over a single authenticated connection—no scripts, daemons, or binaries installed on remote hosts.
- **Native OS Credential Vault:** Server metadata lives in `servers.json`, while SSH passwords, private keys, and passphrases are stored exclusively in the OS native credential store (Win32 Credential Manager on Windows 10/11; D-Bus Secret Service on Linux) via opaque `aish:cred:<uuid>` references, paired with TOFU `known_hosts` verification.
- **Inline `@` AI Trigger & Local PTY:** Typing `@<agent> <prompt>` (or `@ <prompt>` for the server's default agent) at the start of a normal shell line intercepts input locally before sending bytes to the remote server. The requested CLI runs inside a native local pseudoterminal (`github.com/aymanbagabas/go-pty` — ConPTY on Windows, `/dev/ptmx` on Linux) within the same tab viewport, then returns seamlessly to the SSH prompt on exit.
- **Provider-Agnostic via Ephemeral MCP Bridge:** Each invocation starts an in-memory Streamable HTTP MCP server (`github.com/modelcontextprotocol/go-sdk/mcp`) bound to `127.0.0.1:0` with a CSPRNG Bearer token (plus an `aish --mcp-bridge` `stdio` proxy for stdio-only CLIs).
- **Per-Tab Ephemeral Workspaces & External `agents.json`:** Each tab runs CLIs inside a temporary workspace directory (`CLAUDE.md`, `GEMINI.md`, `AGENTS.md` refreshed with server info, tracked `$PWD`, active safety mode, last ~60 terminal lines, and MCP action history). Editable presets in `<ConfigDir>/agents.json` support `agy` (managing `"aish_session"` in `~/.gemini/config/mcp_config.json`), `claude`, `gemini`, `codex`, `opencode`, plus a universal `PATH` fallback for any unlisted CLI binary.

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

- `cmd/aish` — Application entrypoint, CLI flags (`--version`, `--config-dir`, `--mcp-bridge`, `--smoke-exit`), and Windows `.ico`/`.syso` resource.
- `internal/config` — `servers.json` catalog, editable `agents.json` profiles, `agy` MCP config registration, and `TabWorkspace` context sync.
- `internal/vault` — Win32 Credential Manager (`vault_windows.go`) and Linux D-Bus Secret Service (`vault_linux.go`) backends.
- `internal/sshx` — Single-connection SSH/SFTP multiplexing, TOFU `known_hosts`, `Stat()`/`Seek()` tailing, head+tail truncation, and in-memory `sudo -S`.
- `internal/terminal` — `charmbracelet/x/vt` wrapper with 5,000-line scrollback, selection/clipboard, `OSC 7` + `cd` `$PWD` tracking, response pipe draining, and `@` state machine.
- `internal/ptyx` — Cross-platform local PTY wrapper (`go-pty`).
- `internal/mcpbridge` — Authenticated loopback MCP server, `stdio` proxy, `sftp_*` / `ssh_exec` tools, and `SafetyGate`.
- `internal/ui` — Gio dark workspace, GPU terminal renderer, modals, and 1-click approval banners.

## Build & Run

### Prerequisites

- Go `1.25.1+`
- **Windows 10/11:** Pure Go (`CGO_ENABLED=0`), no external C toolchain required.
- **Linux:** Native GUI builds require `CGO_ENABLED=1` and X11/Wayland/EGL/Vulkan development headers (and an active D-Bus Secret Service daemon such as GNOME Keyring or KWallet).

### Windows (`CGO_ENABLED=0`)

```powershell
$env:CGO_ENABLED="0"
go build -ldflags="-s -w -H windowsgui" -o aish.exe ./cmd/aish
```

### Linux (`CGO_ENABLED=1`)

```bash
go build -ldflags="-s -w" -o aish ./cmd/aish
```

### Run Tests

```bash
go test -count=1 ./...
```

## Safety Model (`READ-ONLY` vs `WRITE`)

Every tab starts in **`READ-ONLY`** mode by default:

1. **SFTP Reads (`sftp_list`, `sftp_stat`, `sftp_read`, `sftp_tail`):** Always permitted using bounded line windows and `Stat()`/`Seek()` tailing so multi-gigabyte logs are never downloaded in full.
2. **SFTP Writes (`sftp_write`, `sftp_patch`):** Blocked immediately while the tab is in `READ-ONLY` mode.
3. **Remote Execution (`ssh_exec`) in `READ-ONLY`:**
   - Commands matching the strict diagnostic allowlist (`journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat` without shell chaining or redirection operators) execute directly.
   - Any other command pauses and displays an inline **1-click `Permitir (1x)` / `Negar`** confirmation banner in the tab.
4. **Live `WRITE` Toggle & `sudo -S`:** Clicking the tab's mode toggle switches the active in-memory `SafetyGate` immediately without restarting the SSH connection or AI CLI. Privileged `sudo -S` execution is only permitted in `WRITE` mode after explicit user approval with an in-memory password prompt.

## Status & License

Active development (`v0.1.0`). No license file has been added to the repository yet.
