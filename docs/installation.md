# Installation

[Português](pt-BR/instalacao.md)

## Requirements

- Windows 10/11 or Linux (X11/Wayland).
- Linux: a Secret Service provider (GNOME Keyring or KWallet) for stored passwords.
- At least one local AI CLI (`claude`, `gemini`, `codex`, `opencode`, `agy`, ...) on `PATH` to use the `@` trigger.

## Install

1. Build the binary (see [build.md](build.md)) or copy a prebuilt one.
2. Windows: place `aish.exe` anywhere and run it.
3. Linux: copy `dist/aish` to `~/.local/bin/`, `dist/aish.png` to `~/.local/share/icons/hicolor/256x256/apps/aish.png` and `dist/aish.desktop` to `~/.local/share/applications/`.

Configuration lives in the OS user config directory under `aish/` (`servers.json`, `known_hosts`, `agents.json`, `settings.json`).

## Linux launcher and icon

Run `aish --install-desktop` once, from the final location of the binary. It:

- writes the logo as `aish.png` in the standard hicolor sizes (16, 22, 24, 32, 48, 64, 96, 128, 256 and 512 px) under `~/.local/share/icons/hicolor/<size>/apps/`;
- creates `~/.local/share/applications/aish.desktop` with `Icon=aish`, `Exec=` set to the absolute path of the binary and `StartupWMClass=aish`;
- refreshes the caches with `gtk-update-icon-cache`, `update-desktop-database` and `xdg-desktop-menu` when they are installed (a missing tool is reported and skipped).

The window application id is `aish` (Wayland `app_id` and X11 `WM_CLASS`). It matches `StartupWMClass`, which is how the launcher, the taskbar and the window switcher show the aish logo instead of the generic gear. Start aish from the launcher entry, not from a terminal, to see it; if you move the binary, run `--install-desktop` again. If the icon does not update, log out and back in. The logo is also drawn in the top bar on Windows and Linux. When started from a launcher, aish finds agent executables through your login shell `PATH` (see [usage.md](usage.md)).
