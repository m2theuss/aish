# Usage

[Português](pt-BR/uso.md)

## Servers

- **Add:** `+ Add Server`, fill name, host, port, user and authentication.
- **Authentication:** `Password` (stored in the OS vault) or `System keys`, which tries ssh-agent and `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa` in that order. Keys are read from `~/.ssh` on Linux and `%USERPROFILE%\.ssh` on Windows; the ssh-agent is used through `SSH_AUTH_SOCK` (the Windows OpenSSH agent pipe is not supported). Encrypted keys without a loaded agent are skipped. The optional **Private key file** field adds another key file (a leading `~` is accepted); it is tried before the defaults and only its path is saved in `servers.json`, never the key.
- **Connect:** double-click a server. On the first connection confirm the host key fingerprint (TOFU).
- **Edit / Delete:** right-click a server. Delete asks for confirmation and removes the stored credential.

## Terminal

- Zoom: `Ctrl +`, `Ctrl -`, `Ctrl 0`, or `Ctrl` + mouse wheel (60% to 250%). The hint and current level are shown in the top bar.
- Copy/paste: `Ctrl+Shift+C` / `Ctrl+Shift+V`.
- Language: selector in the top bar (English / Português).

## AI agents

Start a line with `@<agent> <request>` (or `@ <request>` for the server's default agent). Each tab shows **Read mode** (default) or **Edit mode**; click it to toggle. In Read mode, non-diagnostic commands require one-click approval.

## Authentication errors

If no method works, the tab lists the sources tried (ssh-agent, each default key) and why a key was skipped. Add a password or load a key into ssh-agent (`ssh-add`) and reconnect.

## Agent sessions

- `@<agent> <request>` runs the agent with that request. `@<agent>` alone opens the agent as a normal interactive session, with no prompt argument. Typing `@` lists the configured agents; `Tab` completes the name.
- **Suspend:** the `Suspend` button pauses the foreground agent and gives the tab back to the SSH shell. The SSH connection and the agent screen are kept. On Linux the agent process is paused (`SIGSTOP`); on Windows it is only detached and keeps running in the background.
- **Agents bar:** each tab lists the agent sessions of its connection (active or suspended) with `Resume` and `End`. You can suspend one agent and start another in the same tab.
- **Stop / Ctrl+C:** `Stop` ends the foreground agent. `Ctrl+C` is sent to the agent; pressing it twice within 2 seconds interrupts the agent and, if it does not exit, ends it. In every case the terminal returns to the SSH prompt and `@` works again. Closing the tab ends all of its agents.
- **Executable lookup:** the agent command is searched in the process `PATH`, then in the `PATH` of your login shell, then in common install folders (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/go/bin`, `/usr/local/bin`). If it is not found, the message shows the executable name and how to fix it (install it or set its command in `agents.json`).
- **Glyphs:** symbols, arrows and box drawing characters use embedded fallback fonts (DejaVu, Bitstream Vera license) on Windows and Linux; ordinary text is unchanged.

## Zoom and About

- **Zoom:** `Ctrl` plus `+`, `Ctrl` plus `-`, `Ctrl` plus `0` (reset) and `Ctrl` plus mouse wheel all change the same zoom, which scales the whole interface (tabs, sidebar, dialogs and terminal), from 60% to 250%.
- **About:** the `About` button in the top bar shows the logo, the version and a link to the project page, https://github.com/m2theuss/aish.
