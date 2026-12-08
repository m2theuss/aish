# aish

**`aish`** (AI + SSH) é um cliente SSH desktop leve, com gatilhos `@` inline para agentes CLI locais. Escrito em Go (`1.25.1`) com interface Gio acelerada por GPU (sem navegador/WebView embutido) e zero instalação nos servidores remotos.

[English](README.md) · [Instalação](docs/pt-BR/instalacao.md) · [Uso](docs/pt-BR/uso.md) · [Segurança](docs/pt-BR/seguranca.md) · [Build](docs/pt-BR/build.md)

## Recursos

- **Interface escura minimalista:** abas coloridas por servidor, barra lateral com filtro, duplo clique para conectar, botão direito para Editar/Excluir (com confirmação), zoom do terminal por atalho.
- **Idiomas:** inglês e português (Brasil), com seletor na barra superior; a escolha fica em `settings.json`.
- **Autenticação SSH:** senha ou "Chaves do sistema" (ssh-agent mais `~/.ssh/id_ed25519`, `id_ecdsa`, `id_rsa`). A verificação TOFU de host key vale para todos os métodos.
- **Zero footprint remoto:** apenas SSH e SFTP padrão, em uma única conexão; nada é instalado no servidor.
- **Cofre nativo do SO:** senhas ficam no Win32 Credential Manager ou no Secret Service (Linux); `servers.json` guarda só metadados.
- **Sessões de agente:** `@<agente>` abre um agente interativo, `Suspender` libera a aba mantendo a conexão SSH e o agente, um seletor de sessões no canto da aba retoma ou encerra cada sessão e `Ctrl+C` duas vezes encerra um agente que não responde. Veja [uso](docs/pt-BR/uso.md).
- **Gatilho `@` e catálogo `agents.json` agnóstico:** na primeira abertura, o `aish` gera `<ConfigDir>/agents.json` editável (`args`, `continue_args`, `empty_prompt_args`, `env`, `mcp_mode`: `workspace_file`/`env_vars`/`external_json`, `image_paste`, `extra_paths` e bloco `fallback`). Qualquer binário no `PATH` chamado via `@<cli>` funciona direto no PTY da aba com workspace efêmero, variáveis `AISH_*` e colagem de imagem no workspace.
- **Ponte MCP efêmera:** servidor MCP em memória (`127.0.0.1` + token Bearer) e workspace temporário por aba com `CLAUDE.md`, `GEMINI.md` e `AGENTS.md`.

## Modos de segurança

Cada aba começa em **Modo leitura**:

1. Leituras SFTP são permitidas, com janelas limitadas de linhas.
2. Escritas SFTP ficam bloqueadas até alternar para **Modo edição**.
3. Em Modo leitura, comandos da allowlist diagnóstica (`journalctl`, `systemctl status`, `ps`, `df`, `free`, `uptime`, `ss`, `netstat`, `docker ps`, `docker logs`, `tail`, `head`, `cat`, `ls`, `stat`, sem encadeamento ou redirecionamento) rodam direto; os demais pedem confirmação com **Permitir (1x)** / **Negar**.
4. `sudo -S` só é permitido em Modo edição, após aprovação explícita, com senha apenas em memória.

## Arquitetura

Pacotes em `internal/`: `config`, `vault`, `sshx`, `terminal`, `ptyx`, `mcpbridge`, `ui` e `i18n`. Detalhes em [docs/pt-BR/uso.md](docs/pt-BR/uso.md) e no código.

## Build e testes

Go `1.25.1+`. Scripts nativos de build rápido estão incluídos na raiz (sem ferramentas externas no Windows):

- **Windows 10/11 (PowerShell / CMD, `CGO_ENABLED=0`):**
  ```powershell
  .\build.bat              # executa go vet, go test -count=1 ./..., embute o ícone (.syso), valida no .exe e gera dist/aish-windows-amd64.exe + aish.exe
  .\build.bat -SkipTests   # build rápido (roda go vet e embute o ícone, pulando os testes)
  # Ou diretamente:
  powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -SkipTests
  ```
- **Linux (X11 / Wayland, `CGO_ENABLED=1`):**
  ```bash
  ./build.sh               # valida deps Gio via pkg-config, roda go vet + go test -count=1 ./..., gera dist/aish-linux-$(uname -m)
  ./build.sh --skip-tests  # build rápido sem rodar os testes
  ```

O binário portátil Linux define `_NET_WM_ICON` no X11 e sincroniza silenciosamente `~/.local/share/applications/aish.desktop` + ícones `hicolor` ao abrir, exibindo a logo na barra de tarefas ao dar dois cliques mesmo sem instalação prévia. Detalhes de pacotes de sistema e `packaging/build.sh` estão em [docs/pt-BR/build.md](docs/pt-BR/build.md).

## Status

Em desenvolvimento (`v0.1.0`). Este projeto usa a licença MIT, veja o arquivo [LICENSE](LICENSE).
