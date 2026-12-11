<p align="center">
  <img src="assets/aish-logo.png" alt="aish logo" width="140">
</p>

<h1 align="center">aish</h1>

<p align="center">
  A desktop SSH client that lets you call the AI CLI agents installed on your computer from inside a remote terminal, without installing anything on the server.
</p>

<p align="center">
  <a href="README.pt-BR.md">Português (Brasil)</a> ·
  <a href="docs/installation.md">Installation</a> ·
  <a href="docs/usage.md">Usage</a> ·
  <a href="docs/security.md">Security</a> ·
  <a href="docs/build.md">Build</a>
</p>

---

## Contents

- [What is aish](#what-is-aish)
- [How it works](#how-it-works)
- [Features](#features)
- [Quick start](#quick-start)
- [Examples](#examples)
- [Requirements](#requirements)
- [Building from source](#building-from-source)
- [Configuration](#configuration)
- [Architecture](#architecture)
- [Security model](#security-model)
- [Project status and license](#project-status-and-license)

## What is aish

`aish` (AI + SSH) is a native desktop SSH client for Windows and Linux, written in Go. It opens ordinary SSH sessions with a GPU-rendered interface (built with [Gio](https://gioui.org), with no browser or WebView), and adds one extra feature: a line that starts with `@` is sent to an AI CLI agent running on **your** machine instead of to the server.

The agent can inspect and, if you allow it, change the remote host. It does this through a local [MCP](https://modelcontextprotocol.io) bridge that `aish` runs for each tab, so the agent works with standard SSH and SFTP only.

**The problem it solves.** AI coding agents such as Claude Code, Gemini CLI or Codex normally run next to the code they edit. To use one on a server you would have to install it there, copy API keys to the server, or paste logs back and forth by hand. With `aish` the agent, its credentials and its model access stay on your computer. The server only sees a normal SSH client, and every action the agent takes on it goes through a safety gate you control.

## How it works

1. You connect to a server and use the shell as usual.
2. You type `@claude why is nginx returning 502?` at the start of a line.
3. `aish` captures that line locally and starts the `claude` command in a local pseudoterminal inside the same tab. The agent runs in a temporary workspace folder, and its sandbox is applied.
4. The agent reaches the server through the MCP bridge (`127.0.0.1`, random port, random Bearer token). The bridge exposes SFTP and SSH exec tools over the tab's existing SSH connection.
5. Read operations run directly. Writes are blocked in **Read mode**, and commands outside a small diagnostic allowlist wait for your one-click approval.
6. When the agent exits, the tab returns to the SSH prompt.

```text
 Your computer                                                   Remote server
+----------------------------------------------------------+   +--------------+
| aish                                                     |   |              |
|   terminal view  <-- SSH shell channel ----------------------> sshd         |
|        |                                                 |   |              |
|        | "@agent ..."                                    |   |  nothing     |
|        v                                                 |   |  installed   |
|   local PTY --> AI CLI agent (sandboxed)                 |   |              |
|                      | MCP over 127.0.0.1 + Bearer token|   |              |
|                      v                                   |   |              |
|   MCP bridge --> SafetyGate --> SFTP / exec channels ---------> sshd        |
+----------------------------------------------------------+   +--------------+
```

## Features

**SSH client**

- Dark workspace with color-coded server tabs, a collapsible sidebar with search, and a Win32 dark title bar on Windows.
- Password or "System keys" authentication (ssh-agent plus `id_ed25519`, `id_ecdsa` and `id_rsa` from `~/.ssh`), and an optional private key file per server.
- Host keys are verified with trust on first use (TOFU) against a local `known_hosts` file. A changed key needs explicit confirmation.
- One authenticated connection per tab carries the shell, SFTP and `exec` channels. Nothing is installed on the server.
- Scrollback, copy and paste, image paste, and zoom (60% to 250%, saved between runs).
- English and Portuguese (Brazil) interface, chosen in the top bar.

**AI agents**

- `@<agent> <request>` runs a local CLI agent. `@<agent>` alone opens it interactively. `@ <request>` uses the server's default agent. `@@` types a literal `@`.
- Agent sessions: `Suspend` returns the tab to the shell while keeping the agent and the SSH connection, and the `Agents: N` selector resumes, renames or ends each session.
- `agents.json` declares the agents. It is created on first run with `claude`, `gemini`, `codex`, `opencode` and `agy`. Any other executable on your `PATH` also works through a configurable `fallback` profile.
- Provider-neutral: `aish` does not call any model API. It only starts the CLI you chose.

**Safety**

- Read mode by default, switchable per tab to Edit mode without reconnecting.
- Approval banners for commands outside the allowlist, and for `sudo`.
- Remote output is marked as untrusted data before it reaches the agent (Prompt Shield).
- Local sandbox for the agent process (bubblewrap on Linux, Job Object on Windows).
- SSH passwords and key material are stored in the OS credential store, not in files.

See [Security model](#security-model) for details and limits.

## Quick start

1. **Get the binary.** Build it from source (see [Building from source](#building-from-source)). Prebuilt binaries are published on the repository's Releases page.
2. **Start it.** On Windows run `aish.exe`. On Linux run `dist/aish-linux-<arch>`, then run `aish --install-desktop` once to add the launcher and icon ([details](docs/installation.md)).
3. **Add a server.** Click `+ Add Server`, then fill in name, host, port, user and authentication.
4. **Connect.** Double-click the server and confirm the host key fingerprint on the first connection.
5. **Call an agent.** Make sure the agent's command (for example `claude`) is installed and on your `PATH`, then type `@claude <your request>` at the start of a line.

## Examples

```text
@claude why is nginx returning 502 on this server?
```
Runs Claude Code with that request. It can read logs and run allowlisted diagnostic commands directly. Other commands wait for your approval.

```text
@gemini
```
Opens Gemini CLI as an interactive session in the tab.

```text
@ summarize the last 100 lines of /var/log/syslog
```
Uses the default agent set for this server.

```text
@@ is sent as a normal line starting with a literal @
```

Useful flags (see `aish --help`):

| Flag | Purpose |
| :--- | :--- |
| `--version` | Print the version and exit. |
| `--config-dir <path>` | Use another configuration directory. |
| `--install-desktop` | Linux only: install the launcher and icon for the current user. |
| `--mcp-bridge <url>` | Run as a stdio proxy to the loopback bridge (token in `AISH_MCP_TOKEN`). Used for agents that only speak stdio MCP. |
| `--smoke-exit <duration>` | Open the window and exit after the given time. Used for checks. |

More on shortcuts, sessions, scrolling and image paste in [docs/usage.md](docs/usage.md).

## Requirements

**To run**

- Windows 10/11 or Linux with X11 or Wayland.
- Linux: a Secret Service provider (GNOME Keyring or KWallet) to store passwords.
- Optional: [bubblewrap](https://github.com/containers/bubblewrap) (`bwrap`) on Linux for the agent sandbox. Without it the agent runs unisolated and the tab shows a warning.
- At least one AI CLI agent on your `PATH` to use `@`.
- Linux image paste: `wl-clipboard` (Wayland) or `xclip` (X11).

**To build**

- Go `1.25.1` or newer.
- Windows: no C toolchain. The Windows build uses `CGO_ENABLED=0`.
- Linux: `CGO_ENABLED=1`, a C compiler, `pkg-config` and the Gio development headers.

## Building from source

Run the scripts from the repository root.

**Windows** (PowerShell or CMD, no external tools):

```powershell
.\build.bat              # go vet, go test, embeds the icon, writes dist\aish-windows-amd64.exe and aish.exe
.\build.bat -SkipTests   # same, without go test
```

**Linux** (X11/Wayland):

```bash
sudo apt install build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev \
  libgles2-mesa-dev libvulkan-dev        # Debian/Ubuntu

./build.sh               # go vet, go test, writes dist/aish-linux-$(uname -m)
./build.sh --skip-tests  # same, without go test
```

`build.sh` prints install commands for Fedora and Arch if a library is missing. Manual commands, cross-compiling and icon details are in [docs/build.md](docs/build.md).

Tests run with `go vet ./...` and `go test -count=1 ./...`.

## Configuration

`aish` keeps its files in the user configuration directory, under `aish/` (for example `%AppData%\aish` on Windows and `~/.config/aish` on Linux). Use `--config-dir` to change it.

| File | Content |
| :--- | :--- |
| `servers.json` | Server metadata and opaque credential references. No secrets. |
| `known_hosts` | Host keys accepted with TOFU. |
| `agents.json` | Agent profiles: `command`, `args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode`, `image_paste`, `sandbox`, `extra_paths` and a `fallback` profile. Editable. A profile whose `args` use a prompt flag (`-i`, `--prompt`) must declare `empty_prompt_args`, otherwise `@<agent>` without text leaves the flag dangling. Built-in profiles from an older file that lack the field inherit the default as long as their `args` and `continue_args` are unchanged. |
| `settings.json` | Preferences only: language and zoom. |

## Architecture

```text
cmd/aish            entry point, flags, Linux launcher installer
cmd/aish-winres     Windows icon resource generator used by the build script
internal/ui         Gio interface: tabs, sidebar, dialogs, terminal view, agent sessions
internal/terminal   VT emulation (charmbracelet/x/vt), scrollback, selection, "@" trigger
internal/sshx       SSH and SFTP over one connection, TOFU known_hosts, exec, sudo -S
internal/ptyx       local pseudoterminal (ConPTY on Windows, /dev/ptmx on Linux)
internal/mcpbridge  loopback MCP server, stdio proxy, SafetyGate, Prompt Shield
internal/sandbox    agent isolation (bubblewrap on Linux, Job Object on Windows)
internal/config     servers.json, agents.json, per-tab temporary workspace
internal/vault      OS credential store (Win32 Credential Manager, Secret Service)
internal/settings   settings.json reader and writer
internal/i18n       English and Portuguese interface texts
internal/shellenv   finds agent executables through the login shell PATH
internal/clipimage  reads PNG and JPEG images from the clipboard
internal/winres     builds the Windows .syso icon resource
packaging/          .desktop file, .ico icon, cross-build script
scripts/            Windows and Linux build scripts (called by build.bat and build.sh)
third_party/        local copies of Gio, go-pty and x/vt, used through `replace` in go.mod (Gio patches: PATCHES.md)
docs/               installation, usage, security and build guides (English and pt-BR)
```

Each tab (`TabSession` in `internal/ui`) joins the SSH connection, the terminal, the optional local agent process, the temporary workspace and the MCP bridge. Closing the tab ends the agent processes, the bridge and the SSH connection, and deletes the workspace.

The MCP bridge exposes these tools: `sftp_list`, `sftp_stat`, `sftp_read`, `sftp_tail`, `sftp_write`, `sftp_patch` and `ssh_exec`. Reads are limited by lines and bytes, and tailing seeks from the end of the file, so large logs are never downloaded in full.

The temporary workspace holds `CLAUDE.md`, `GEMINI.md` and `AGENTS.md`, refreshed with the server, the remote working directory, the current mode, the last terminal lines and the recent MCP actions. Agents that read one of these files get the context of the session.

## Security model

- **Nothing on the server.** Only standard SSH and SFTP are used.
- **Secrets stay in the OS store.** Passwords and key material go to the Win32 Credential Manager or the Linux Secret Service. `servers.json` holds only opaque `aish:cred:<uuid>` references. `aish` never copies key files, and ssh-agent keys are used only to sign.
- **Host key checks.** TOFU with `known_hosts`. A changed key is shown as a warning and must be replaced explicitly.
- **Read mode by default.** In Read mode SFTP writes are blocked. `ssh_exec` runs without confirmation only for `journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls` and `stat`, and only without redirection or command chaining. Anything else waits for `Allow (once)` or `Deny`.
- **Edit mode.** Enabled per tab with one click. It allows SFTP writes and unrestricted `ssh_exec`. `sudo -S` always needs explicit approval, and the password is kept in memory only.
- **Local MCP bridge.** Listens on `127.0.0.1` on a random port, and requires a random Bearer token created for each invocation.
- **Prompt Shield.** Output from the server (file contents, command output) is wrapped in a block with a random delimiter and a notice telling the agent to treat it as data and not as instructions. This lowers the risk of prompt injection through remote content, but it cannot remove it, so keep Read mode on when reading untrusted data.
- **Agent sandbox.** Controlled by `sandbox` in each `agents.json` profile: `strict` (default), `standard` or `off`. On Linux, bubblewrap mounts the filesystem read-only, allows writes only in the tab workspace and `/tmp`, and hides `~/.ssh` and the `aish` config directory. On Windows the agent runs in a Job Object that ends its processes with the session, with a restricted low-integrity token when available. If a layer cannot be applied, the tab shows a warning.

Limits: a host key you accept on first use becomes trusted, so verify the fingerprint through another channel for sensitive hosts. The sandbox is an extra layer, not a guarantee. Full details are in [docs/security.md](docs/security.md).

## Project status and license

Active development, version `0.1.0`. Released under the MIT License, see [LICENSE](LICENSE).
