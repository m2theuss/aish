# Usage

[Português](pt-BR/uso.md)

## Servers

- **Add:** `+ Add Server`, fill name, host, port, user and authentication.
- **Authentication:** `Password` (stored in the OS vault) or `System keys`, which tries ssh-agent and `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa` in that order. Keys are read from `~/.ssh` on Linux and `%USERPROFILE%\.ssh` on Windows; the ssh-agent is used through `SSH_AUTH_SOCK` (the Windows OpenSSH agent pipe is not supported). Encrypted keys without a loaded agent are skipped. The optional **Private key file** field adds another key file (a leading `~` is accepted); it is tried before the defaults and only its path is saved in `servers.json`, never the key.
- **Connect:** double-click a server. On the first connection confirm the host key fingerprint (TOFU).
- **Edit / Delete:** right-click a server. Delete asks for confirmation and removes the stored credential.

## Terminal

- Zoom: `Ctrl +`, `Ctrl -`, `Ctrl 0`, or `Ctrl` + mouse wheel (60% to 250%). The top bar shows only the current level (for example `160%`); click it to open a small menu with a minus button, a plus button and `Back to 100%`. The menu stays open for repeated adjustments and closes when you click outside it. The level is saved in `settings.json` in the aish config folder (preferences only, no secrets) and restored when the app starts; a missing file or an invalid value starts at 100%.
- Copy/paste: `Ctrl+Shift+C` / `Ctrl+Shift+V`.
- Language: selector in the top bar (English / Português).

## AI agents

Start a line with `@<agent> <request>` (or `@ <request>` for the server's default agent). Each tab shows **Read mode** (default) or **Edit mode**; click it to toggle. In Read mode, non-diagnostic commands require one-click approval.

## Authentication errors

If no method works, the tab lists the sources tried (ssh-agent, each default key) and why a key was skipped. Add a password or load a key into ssh-agent (`ssh-add`) and reconnect.

## Agent sessions

- `@<agent> <request>` runs the agent with that request. `@<agent>` alone opens the agent as a normal interactive session, with no prompt argument. Typing `@` lists the configured agents; `Tab` completes the name.
- **Suspend:** the `Suspend` button pauses the foreground agent and gives the tab back to the SSH shell. The SSH connection and the agent screen are kept. On Linux the agent process is paused (`SIGSTOP`); on Windows it is only detached and keeps running in the background.
- **Agent session selector:** when a tab has agent sessions, the `Agents: N` button in the tab corner (next to the Read/Edit mode button) opens a list of all the agent sessions of that connection. Each one shows its own color, its name and its state: active in green, suspended in yellow. Hover a session to swap the state for its actions: `Resume` (suspended) or `Suspend` (active), and `End`; they act right away. With many sessions the list scrolls vertically; a name that does not fit ends with `...` and the full name appears in a tip when you hover it. A new session always shows up in the list, even with others suspended. Click outside the list to close it. A session is named after its agent; opening the same agent again in the connection numbers the default name (`agy`, `agy 1`, `agy 2`). **Rename:** double click the name, in the list or in the name label of the session in front shown in the tab bar, type the new name and press `Enter`; `Esc` or a click outside cancels without closing the session. An empty name, or one already used by another session of the same connection (case ignored), is refused with a message and the field stays open. Only the label changes: the agent keeps its profile. You can suspend one agent and start another in the same tab.
- **Stop / Ctrl+C:** `Stop` ends the foreground agent. `Ctrl+C` is sent to the agent; pressing it twice within 2 seconds interrupts the agent and, if it does not exit, ends it. In every case the terminal returns to the SSH prompt and `@` works again. Closing the tab ends all of its agents.
- **Executable lookup:** the agent command is searched in the process `PATH`, then in the `PATH` of your login shell, then in common install folders (`~/.local/bin`, `~/.claude/local`, `~/.npm-global/bin`, `~/.bun/bin`, `~/go/bin`, `/usr/local/bin`). If it is not found, the message shows the executable name and how to fix it (install it or set its command in `agents.json`).
- **Glyphs:** symbols, arrows and box drawing characters use embedded fallback fonts (DejaVu, Bitstream Vera license) on Windows and Linux; ordinary text is unchanged.

## Zoom and About

- **Zoom:** `Ctrl` plus `+`, `Ctrl` plus `-`, `Ctrl` plus `0` (reset) and `Ctrl` plus mouse wheel all change the same zoom, which scales the whole interface (tabs, sidebar, dialogs and terminal), from 60% to 250%. The level in the top bar is clickable and opens the zoom menu; it is saved in `settings.json` and restored on start (100% when the file is missing or the value is invalid).
- **About:** the `About` button in the top bar shows the logo, the version and a link to the project page, https://github.com/m2theuss/aish.

## Scrolling, pasting and small windows

- **Scrollback:** the mouse wheel scrolls the history of the tab (shell or agent), on Windows and Linux. While you read older output, new output does not move the text you are reading; typing, sending a command or scrolling to the end returns to the live end and keeps the whole history. The same applies to every agent (Claude Code, Codex, Antigravity and any other), whose history keeps the last 2000 lines. If an agent uses the full screen (alternate screen), the wheel is sent to it as mouse wheel reports, or as arrow keys when it did not ask for the mouse. In full screen programs (vim, htop, less) the wheel does not touch the shell history. While you drag a selection, moving the pointer above or below the text scrolls the history on its own, even if the pointer stays still, faster the farther it is from the edge; releasing the button, bringing the pointer back inside or reaching the oldest line stops it, and copying takes the whole selection, including lines that were off screen. The wheel during the drag also extends the selection. None of this happens in full screen programs. `Ctrl` plus wheel changes the zoom, not the scroll position.
- **Paste:** a single right click on the terminal (when nothing is selected) or `Ctrl+Shift+V` pastes the clipboard into the shell or into the agent in focus, including Claude Code and Antigravity. With a selection, the right click copies it instead. When the program enabled bracketed paste (most agents and modern shells do), the text is sent as one block: line breaks do not run commands or submit the prompt early, and control characters in the pasted text are removed. The `@` composition bar keeps its own behavior.
- **Image paste:** with an agent in front, `Ctrl+Shift+V`, `Ctrl+V` or the right click pastes an image from the clipboard when it holds a PNG or JPEG and no text. The image is saved as a file in the `images` folder of the tab's temporary workspace and its path is typed into the agent prompt (without `Enter`); a path with spaces is wrapped in double quotes. The folder is private to your user and is deleted with the tab. Limit: 5 MiB per image; a larger one is refused with a message that shows its size and the limit. Other formats (GIF, WebP, BMP) are refused with a message. If the clipboard also has text, the text is pasted as before. Notices appear in a small box at the bottom right of the terminal and disappear after a few seconds; they never write on the agent screen. Which agent takes an image path is set per profile in `agents.json` with `"image_paste": "path"` or `"none"`. An agent set to `none` only shows a notice. Defaults: `claude`, `agy` and `gemini` use `path`; `codex` and `opencode` use `none` (not confirmed yet); profiles you create use `none` unless you set it.
  - On Linux the clipboard image is read with `wl-paste` (package `wl-clipboard`, Wayland) or `xclip` (X11); install one of them. On Windows no extra tool is needed (PNG and screenshot bitmaps are supported). The paste of an image in a plain SSH shell does nothing but show a notice.
  - Tested by hand with `claude` 2.1.337 and `agy` 1.5.25: both read a PNG or JPEG given by absolute path, also with spaces when quoted. `gemini` is documented to read images by path but was not tested here; `codex` and `opencode` were not confirmed.
- **Small windows:** the window has a minimum size and the terminal never has fewer than 40 columns. When the window is too narrow for the sidebar and the terminal side by side, the sidebar collapses by itself (the `>>` button opens it anyway) and, if the terminal still does not fit, it scrolls horizontally with `Shift` plus wheel or a horizontal wheel; a thin bar at the bottom shows the position. The top bar always shows only the zoom level, in narrow windows too.
