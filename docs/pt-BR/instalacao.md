# Instalação

[English](../installation.md)

## Requisitos

- Windows 10/11 ou Linux (X11/Wayland).
- Linux: provedor do Secret Service (GNOME Keyring ou KWallet) para senhas salvas.
- Ao menos um agente CLI local (`claude`, `gemini`, `codex`, `opencode`, `agy`, ...) no `PATH` para usar o gatilho `@`.

## Instalar

1. Gere o binário (veja [build.md](build.md)) ou copie um já compilado.
2. Windows: coloque `aish.exe` em qualquer pasta e execute.
3. Linux: copie `dist/aish` para `~/.local/bin/`, `dist/aish.png` para `~/.local/share/icons/hicolor/256x256/apps/aish.png` e `dist/aish.desktop` para `~/.local/share/applications/`.

A configuração fica no diretório de configuração do usuário, em `aish/` (`servers.json`, `known_hosts`, `agents.json`, `settings.json`).

## Atalho e ícone no Linux

Execute `aish --install-desktop` uma vez, a partir do local definitivo do binário. O comando:

- grava a logo como `aish.png` nos tamanhos padrão do tema hicolor (16, 22, 24, 32, 48, 64, 96, 128, 256 e 512 px) em `~/.local/share/icons/hicolor/<tamanho>/apps/`;
- cria `~/.local/share/applications/aish.desktop` com `Icon=aish`, `Exec=` com o caminho absoluto do binário e `StartupWMClass=aish`;
- atualiza os caches com `gtk-update-icon-cache`, `update-desktop-database` e `xdg-desktop-menu`, quando instalados (ferramenta ausente é informada e ignorada).

O identificador da janela é `aish` (`app_id` no Wayland e `WM_CLASS` no X11). Ele coincide com `StartupWMClass`, e é assim que o lançador, a barra de tarefas e o alternador de janelas mostram a logo do aish no lugar da engrenagem genérica. Abra o aish pelo atalho do lançador, não por um terminal, para ver o ícone; se mover o binário, execute `--install-desktop` de novo. Se o ícone não atualizar, saia e entre na sessão novamente. A logo também aparece na barra superior no Windows e no Linux. Ao iniciar pelo lançador, o aish encontra os executáveis dos agentes pelo `PATH` do shell de login (veja [uso.md](uso.md)).
