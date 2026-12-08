# Proposta

## Por quê

Atualmente o repositório possui apenas `packaging/build.sh` (voltado a bash/Linux), falha em `go vet ./...` e `go test -count=1 ./...` no Windows 10/11 (6 pacotes falhando por símbolo indefinido `connectedTab` em `internal/ui/barbuttons_test.go`, testes exclusivos de Linux rodando no Windows, checagens POSIX `0600`/`0700` em NTFS e separador de `PATH` fixo), e ainda trata o ícone do executável como opcional (`warning: rsrc not found`) além de não definir `_NET_WM_ICON` nem registrar o ícone automaticamente ao abrir o binário portátil no Linux por dois cliques. Precisamos de scripts de build nativos, simples e com o mínimo de dependências externas, suíte 100% verde e garantia obrigatória de ícone na janela/barra de tarefas ao dar dois cliques tanto no Windows quanto no Linux antes de publicar no GitHub.

## O que muda

- **Automação de Build para Windows (`scripts/build.ps1` e `build.bat` na raiz):**
  - `build.bat` invoca `scripts/build.ps1` via PowerShell com `-ExecutionPolicy Bypass` repassando todos os argumentos.
  - `scripts/build.ps1` valida `go version`, executa `go vet ./...` e `go test -count=1 ./...` (com flag opcional `-SkipTests` para build rápido), gera **obrigatoriamente** o recurso `.syso` em Go puro (sem exigir `rsrc` externo nem ImageMagick) a partir de `packaging/aish.ico` / `assets/aish-logo.png`, compila `dist/aish-windows-amd64.exe` e `aish.exe` na raiz com `CGO_ENABLED=0` e `-ldflags="-s -w -H windowsgui"`, valida nos binários gerados que o recurso `RT_GROUP_ICON` foi embutido, e remove o `.syso` temporário ao final.
- **Automação de Build para Linux (`scripts/build.sh` e `./build.sh` na raiz):**
  - `scripts/build.sh` (com permissão `+x`) e wrapper `./build.sh` na raiz validam o toolchain Go (`CGO_ENABLED=1`) e dependências gráficas do Gio via `pkg-config` (`wayland-client`, `x11`, `xkbcommon`, `xkbcommon-x11`, `x11-xcb`, `xcursor`, `xfixes`, `egl`, `glesv2`), exibindo instruções claras para `apt`, `dnf` e `pacman` caso falte alguma biblioteca.
  - Valida obrigatoriamente a presença/integridade de `assets/aish-logo.png`, executa `go vet ./...` e `go test -count=1 ./...` (com flag `--skip-tests`), e compila o executável portátil `dist/aish-linux-$(uname -m)` com `-ldflags="-s -w"` (além de copiar `dist/aish.png` e `dist/aish.desktop`).
- **Ícone Portátil Obrigatório na Execução (Windows e Linux, sem instalador):**
  - **Windows:** `.syso` sempre embutido (nunca opcional) para exibir o ícone no Explorer e na barra de tarefas ao dar dois cliques.
  - **Linux:** define `_NET_WM_ICON` diretamente na janela X11/XWayland a partir da logo embutida (`ui.LogoPNG()`) e sincroniza automaticamente em background (de forma idempotente, silenciosa e sem root) os ícones `hicolor` + `~/.local/share/applications/aish.desktop` na primeira abertura portátil para que compositores Wayland também exibam o ícone na barra de tarefas/dock sem rodar comando manual no terminal.
- **Preservação do fluxo existente e documentação:**
  - Mantém `packaging/build.sh` e todas as funcionalidades atuais de SSH, SFTP, PTY, MCP, vault e UI intactas.
  - Confirma `dist/` no `.gitignore` e documenta os comandos de build rápido no `README.md` (alinhando `README.pt-BR.md` e `docs/build.md`).
- **Endurecimento da suíte de testes multiplataforma:**
  - Corrige `internal/ui/barbuttons_test.go` extraindo helpers portáveis (`connectedTab`, `typeLine`, `waitFor`) para `internal/ui/testhelpers_test.go`.
  - Isola com `//go:build linux` os testes exclusivos de Linux/X11/Wayland/`.desktop` (`cmd/aish/desktop_test.go`, `internal/clipimage/tools_test.go`), mantendo testes portáveis no Windows.
  - Adapta verificações POSIX `0600`/`0700` e `chmod 0500` em `internal/config/workspace_test.go` e `internal/settings/settings_test.go` para NTFS no Windows, e usa `os.PathListSeparator` em `internal/shellenv/shellenv_test.go`.
  - Adiciona testes unitários e de integração offline cobrindo geração/validação do ícone embutido (`.syso`/`.ico`/ARGB `_NET_WM_ICON` e sync de desktop), resolução no `PATH`, fallback universal de perfis, workspace, `SafetyGate` e gatilho `@`.

## Capabilities

### New Capabilities
- `cross-platform-build-automation`: Automação de build nativa para Windows (`scripts/build.ps1`, `build.bat`) e Linux (`scripts/build.sh`, `./build.sh`), geração obrigatória sem dependências externas do ícone embutido no Windows, validação pós-build dos ícones nos binários, suporte portátil ao ícone na janela/barra de tarefas do Linux ao abrir por dois cliques e artefatos previsíveis em `dist/`.
- `cross-platform-test-suite`: Garantias de compilação e execução limpa de `go vet ./...` e `go test -count=1 ./...` em Windows e Linux sem display físico ou rede externa, com isolamento por plataforma, testes portáveis de filesystem/`PATH` e cobertura determinística dos caminhos críticos (incluindo validação dos recursos de ícone).

### Modified Capabilities
<!-- O comportamento já especificado em ui-workspace-polish é preservado e concretizado de forma portátil e obrigatória. -->

## Impacto

- **Scripts, gerador de ícone e raiz do repositório:** novos arquivos `scripts/build.ps1`, `build.bat`, `scripts/build.sh`, `build.sh` e utilitário Go puro em `scripts/` ou `cmd/aish/` para geração/verificação do `.syso`; atualização de `.gitignore` (verificação) e docs (`README.md`, `README.pt-BR.md`, `docs/build.md`).
- **Suporte portátil de ícone em runtime no Linux:** atualização pontual em `internal/ui/` (handler X11 `_NET_WM_ICON` usando `X11ViewEvent`) e `cmd/aish/` (auto-sincronização silenciosa e idempotente de `hicolor`/`.desktop` no startup Linux, reaproveitando `installDesktopTo` existente). Nenhuma alteração nos fluxos de terminal, SSH, SFTP, PTY, MCP ou vault.
- **Testes Go:** ajustes em `internal/ui/`, `cmd/aish/`, `internal/clipimage/`, `internal/config/`, `internal/settings/`, `internal/shellenv/` e novos testes offline de ícone e caminhos críticos.
