# Design Técnico

## Contexto

Ver `proposal.md` para a motivação completa. No estado atual do repositório:
- Existe apenas `packaging/build.sh` (bash voltado a Linux/cross-compile) e os ativos de ícone são `packaging/aish.ico` (151 KB, multi-tamanho) e `assets/aish-logo.png` (embutido via `//go:embed assets/aish-logo.png` em `internal/ui/logo.go`).
- No Windows, `third_party/gioui.org/app/os_windows.go` carrega `LoadImage(hInst, iconID /* 1 */, IMAGE_ICON, ...)` da seção `.rsrc` do `.exe`, porém `rsrc` não está instalado nesta máquina e `packaging/build.sh` apenas emitia aviso se faltasse `rsrc`.
- No Linux, `internal/ui/viewevent_other.go` é um no-op (`handleViewEvent(app.ViewEvent) {}`), Gio não define `_NET_WM_ICON` no X11 (apenas `WM_CLASS=aish` e `xdg_toplevel.set_app_id("aish")`), e os ícones `hicolor` + `aish.desktop` só são instalados quando o usuário executa manualmente `--install-desktop`.
- A execução de `go vet ./...` e `go test -count=1 ./...` no Windows (`CGO_ENABLED=0`) falha hoje por 6 causas mapeadas diretamente: `internal/ui/barbuttons_test.go:37` (`undefined: connectedTab`), `cmd/aish/desktop_test.go`, `internal/clipimage/tools_test.go`, checagens POSIX `0600`/`0700`/`0500` em `internal/config/workspace_test.go` e `internal/settings/settings_test.go`, e `:` fixo no `PATH` em `internal/shellenv/shellenv_test.go`.

## Goals / Non-Goals

**Goals:**
- Fornecer automação de build de um único comando no Windows (`build.bat` -> `scripts/build.ps1`) e no Linux (`./build.sh` -> `scripts/build.sh`), simples, rápida e com o mínimo de dependências externas.
- Tornar o ícone do aplicativo **obrigatório** nos builds de Windows e Linux e garantir que ao abrir o executável portátil com dois cliques o ícone apareça imediatamente na janela e na barra de tarefas nas duas plataformas (além do Explorer no Windows).
- Deixar `go vet ./...` e `go test -count=1 ./...` 100% verdes no Windows (`CGO_ENABLED=0`) e no Linux (`CGO_ENABLED=1`) sem alterar nenhuma funcionalidade existente de SSH, SFTP, PTY, MCP, vault ou UI.

**Non-Goals:**
- Não empacotar AppImage/Flatpak/Snap pesados nem exigir ferramentas externas como `rsrc`, ImageMagick ou `appimagetool`.
- Não alterar a lógica de negócio do terminal, SSH, SFTP, PTY, MCP bridge, vault ou agentes.
- Não exigir display X11/Wayland, agente SSH real nem conexão de rede externa nos testes.

## Decisões Técnicas

### 1. Geração obrigatória do `.syso` Windows em Go puro (sem `rsrc`)
- **Escolha:** Criar um utilitário pequeno em Go puro no próprio repositório (ex.: `internal/winres` ou `cmd/aish/gen_syso` invocável via `go run`) capaz de gerar um arquivo objeto COFF `.syso` válido (`amd64` e `arm64`) contendo a seção `.rsrc` com `RT_ICON` e `RT_GROUP_ICON` (ID `1`) a partir de `packaging/aish.ico` — e, caso `packaging/aish.ico` esteja ausente, gerar um `.ico` multi-tamanho PNG-encoded diretamente de `assets/aish-logo.png` via `image/png` da biblioteca padrão!
- **Verificação pós-build:** `scripts/build.ps1` valida via Win32 (`ExtractIconExW` em PowerShell/C# inline ou leitor PE `.rsrc` em Go) que tanto `dist/aish-windows-amd64.exe` quanto `aish.exe` contêm ícone embutido válido, falhando o build caso não exista. O `.syso` temporário é sempre removido em `finally` para não sujar `cmd/aish/`.
- **Alternativas consideradas:**
  - *Exigir `go install github.com/akavel/rsrc`:* falha offline ou em máquinas limpas; usuário pediu o mínimo possível de dependências.
- **Justificativa:** Compila em qualquer PC com apenas o Go instalado, funciona 100% offline, nunca gera `.exe` sem ícone por acidente e remove qualquer dependência externa no Windows.

### 2. Ícone portátil imediato na barra de tarefas e janela do Linux (X11 + Wayland)
- **Escolha combinada (zero dependência extra):**
  1. **X11 / XWayland (`internal/ui/viewevent_linux.go`):** Tratar `app.X11ViewEvent` em `handleViewEvent`. Como o binário Linux com `CGO_ENABLED=1` já linka `libX11`, usar `XChangeProperty` para gravar a propriedade `_NET_WM_ICON` (formato `CARDINAL` 32 bits: `width, height, ARGB...` concatenados nos tamanhos 16, 32, 48 e 128 px decodificados uma vez a partir de `LogoPNG()`). Assim, mesmo executando o ELF avulso direto de `Downloads` sem nenhum `.desktop`, a janela e a barra de tarefas X11 mostram a logo imediatamente ao abrir por dois cliques.
  2. **Wayland + lançadores desktop (`cmd/aish/desktop.go` + `cmd/aish/main.go`):** Como compositores Wayland (GNOME/KDE) associam o ícone da barra de tarefas por `app_id="aish"` via `aish.desktop` + tema `hicolor`, iniciar em goroutine leve (não bloqueante) no startup do GUI Linux uma chamada idempotente `ensureDesktopInstalled()`: se `~/.local/share/applications/aish.desktop` não existir ou se seu `Exec=` apontar para outro caminho de binário diferente do `os.Executable()` atual, chamar `installDesktopTo(...)` silenciosamente em `~/.local/share` (sem root e sem bloquear a abertura da janela). Se já apontar para o mesmo executável e os ícones `hicolor` existirem, retornar imediatamente sem reescrever arquivos.
- **Nota de plataforma sobre Gerenciador de Arquivos Linux:** Diferente do `.exe` do Windows, executáveis Linux ELF puros não possuem seção de ícone embutida lida por Nautilus/Dolphin/Thunar (que exibem o ícone padrão de executável para o arquivo ELF bruto); porém `scripts/build.sh` também emite `dist/aish.png` e `dist/aish.desktop`, e o primeiro duplo clique já registra o lançador do usuário automaticamente.
- **Alternativas consideradas:** Gerar AppImage com `appimagetool` ou modificar `third_party/gioui.org` para `xdg_toplevel_icon_v1`. Rejeitado para manter o binário mínimo, simples, sem dependências extras e sem alterações arriscadas no Gio vendored.

### 3. Estrutura dos scripts de build (`scripts/` + wrappers na raiz)
- **Escolha:** Manter a lógica principal em `scripts/build.ps1` (Windows) e `scripts/build.sh` (Linux, modo `+x` no Git), com wrappers mínimos na raiz: `build.bat` (`powershell.exe -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\build.ps1" %*`) e `build.sh` (`exec "$(dirname "$0")/scripts/build.sh" "$@"`).
- **Linux (`scripts/build.sh`):** Verifica `go version`, compilador C, `pkg-config`, os pacotes Gio (`wayland-client`, `x11`, `xkbcommon`, `xkbcommon-x11`, `x11-xcb`, `xcursor`, `xfixes`, `egl`, `glesv2`) e `assets/aish-logo.png`, imprimindo comandos prontos de `apt`, `dnf` e `pacman` se faltar algo; roda `go vet ./...` e `go test -count=1 ./...` (pulável com `--skip-tests`); compila `dist/aish-linux-$(uname -m)` com `CGO_ENABLED=1` e `-ldflags="-s -w"`, além de copiar `dist/aish.png` e `dist/aish.desktop`.
- **Preservação:** `packaging/build.sh` permanece intacto.

### 4. Desacoplamento dos helpers de teste e portabilidade Windows/Linux
- **Escolha:**
  - Extrair `connectedTab`, `typeLine` e `waitFor` de `internal/ui/agents_test.go` para `internal/ui/testhelpers_test.go` (sem build tag), mantendo `shProfile` e testes `/bin/sh` em `agents_test.go` (`//go:build !windows`).
  - Isolar `cmd/aish/desktop_test.go` e `internal/clipimage/tools_test.go` com `//go:build linux`, adicionando `cmd/aish/desktop_nonlinux_test.go` (`//go:build !linux`) para testar erro esperado de `--install-desktop` fora do Linux e cobertura idempotente de `ensureDesktopInstalled`.
  - Adaptar `internal/config/workspace_test.go` e `internal/settings/settings_test.go` para manter validações POSIX `0600`/`0700`/`0500` quando `runtime.GOOS != "windows"` e validar no Windows criação íntegra, ausência de temporários e erro sem parcial quando o diretório `images` está bloqueado por um arquivo regular.
  - Atualizar `internal/shellenv/shellenv_test.go` para `os.PathListSeparator` e testar resolução `.exe`/`.cmd`.
  - Cobrir geração de `.syso` COFF, verificação de ícone embutido, payload ARGB `_NET_WM_ICON`, fallback universal de perfis, workspace, `SafetyGate` e gatilho `@` em testes offline determinísticos.

## Riscos / Trade-offs

- **[Risco] Ausência de ambiente Linux nativo nesta máquina Windows para rodar `scripts/build.sh` em X11/Wayland real** → *Mitigação:* Verificar sintaxe de shell (`bash -n` se disponível ou inspeção estrita), compilar pacotes portáveis de ícone/ARGB em testes Go no Windows, manter código X11 cgo mínimo e padrão (`XChangeProperty` / `XA_CARDINAL`) sem tocar em `third_party/gioui.org`, e deixar validação de runtime Linux explícita na checklist para execução em Linux.
- **[Risco] Permissões executáveis (`+x`) em `scripts/build.sh` e `build.sh` no Git do Windows** → *Mitigação:* Registrar modo `100755` no Git (`git update-index --chmod=+x`).
- **[Risco] Auto-sync de `.desktop` em startup Linux rodar durante testes ou `--smoke-exit`/`--version`** → *Mitigação:* Executar `ensureDesktopInstalled` apenas na inicialização normal da GUI (`main.go` após tratar flags utilitárias e apenas quando `smokeExit == 0` ou de forma cancelável sem afetar testes), mantendo `installDesktopTo` puramente testável com diretório `home` temporário.
