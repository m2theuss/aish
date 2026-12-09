# cross-platform-build-automation Specification

## Purpose

Define os scripts de build nativos para Windows e Linux do `aish` com o mínimo de dependências externas, garantindo geração obrigatória do ícone do projeto nos builds de ambas as plataformas e exibição imediata na janela e barra de tarefas ao abrir o binário portátil com dois cliques.

## Requirements

### Requirement: Windows build script compiles GUI binaries with optional test skip
O script de build para Windows (`scripts/build.ps1`) e o atalho na raiz (`build.bat`) SHALL verificar a disponibilidade do toolchain Go (`go version`), executar `go vet ./...` e `go test -count=1 ./...` por padrão, aceitar a flag `-SkipTests` para pular a etapa de testes, e compilar os executáveis `dist/aish-windows-amd64.exe` e `aish.exe` na raiz com `CGO_ENABLED=0` e `-ldflags="-s -w -H windowsgui"`.

#### Scenario: Build completo no Windows via build.bat
- **WHEN** o usuário executa `build.bat` na raiz do repositório em um Windows com Go instalado
- **THEN** o atalho invoca `scripts/build.ps1` com `-ExecutionPolicy Bypass`, executa `go vet ./...` e `go test -count=1 ./...`, e produz `dist/aish-windows-amd64.exe` e `aish.exe`

#### Scenario: Build rápido no Windows com -SkipTests
- **WHEN** o usuário executa `build.bat -SkipTests` ou `powershell -ExecutionPolicy Bypass -File scripts/build.ps1 -SkipTests`
- **THEN** o script valida o Go, pula `go test`, e gera `dist/aish-windows-amd64.exe` e `aish.exe`

#### Scenario: Falha quando Go não está instalado no Windows
- **WHEN** o executável `go` não está disponível no `PATH`
- **THEN** o script interrompe imediatamente com código de saída diferente de zero e mensagem clara informando a ausência do Go

### Requirement: Windows build always embeds and verifies executable icon without external tools
Durante o build no Windows, o script SHALL gerar o arquivo de recurso COFF `.syso` em Go puro (sem exigir `rsrc` externo nem ImageMagick) a partir do ícone do projeto (`packaging/aish.ico` ou `assets/aish-logo.png`), embuti-lo obrigatoriamente em `dist/aish-windows-amd64.exe` e `aish.exe`, verificar após a compilação que ambos os executáveis contêm o recurso de ícone (`RT_GROUP_ICON`) e remover o `.syso` temporário ao término.

#### Scenario: Ícone embutido com sucesso apenas com Go instalado
- **WHEN** o usuário executa `build.bat` em um Windows sem `rsrc` ou ferramentas externas instaladas
- **THEN** o gerador Go puro cria o `.syso` antes do `go build`, os binários `dist/aish-windows-amd64.exe` e `aish.exe` passam na verificação pós-build de recurso `RT_GROUP_ICON` e o `.syso` temporário é removido da árvore

#### Scenario: Falha se os ativos de ícone estiverem ausentes ou inválidos
- **WHEN** `packaging/aish.ico` e `assets/aish-logo.png` não existem ou estão corrompidos
- **THEN** o script interrompe o build com código de saída diferente de zero em vez de gerar um `.exe` sem ícone

### Requirement: Linux build script validates Gio dependencies and compiles portable binary with icon assets
O script de build para Linux (`scripts/build.sh`, executável, e o atalho `./build.sh` na raiz) SHALL validar o toolchain Go com `CGO_ENABLED=1`, as bibliotecas gráficas exigidas pelo Gio via `pkg-config` e a presença da logo em `assets/aish-logo.png`, executar `go vet ./...` e `go test -count=1 ./...` por padrão (com opção `--skip-tests`), e compilar o executável portátil `dist/aish-linux-$(uname -m)` com `-ldflags="-s -w"`, sem copiar arquivos de ícone para `dist/`.

#### Scenario: Build completo no Linux com dependências instaladas
- **WHEN** o usuário executa `./build.sh` em um sistema Linux com Go, compilador C, pacotes de desenvolvimento do Gio e `assets/aish-logo.png`
- **THEN** o script valida todas as bibliotecas via `pkg-config`, executa `go vet ./...` e `go test -count=1 ./...`, e gera `dist/aish-linux-$(uname -m)`, sem arquivos `aish.png` ou `aish.desktop` em `dist/`

#### Scenario: Build rápido no Linux com --skip-tests
- **WHEN** o usuário executa `./build.sh --skip-tests`
- **THEN** o script valida pré-requisitos e logo, pula a suíte de testes e gera os artefatos em `dist/`

#### Scenario: Dependência gráfica ausente no Linux
- **WHEN** `pkg-config` ou alguma biblioteca gráfica exigida (Wayland/X11/xkbcommon/EGL/GLESv2) não está disponível
- **THEN** o script aborta com código de saída diferente de zero e imprime instruções claras de instalação para `apt`, `dnf` e `pacman`

### Requirement: Portable Linux binary displays project icon in window and taskbar on double-click
Ao ser iniciado diretamente no Linux sem instalação prévia, o binário portátil SHALL definir `_NET_WM_ICON` na janela X11 com a logo embutida e sincronizar silenciosamente, sem root, os ícones `hicolor` e `aish.desktop` em `~/.local/share` quando ausentes ou desatualizados, garantindo que X11 e Wayland exibam a logo na barra de tarefas.

#### Scenario: Execução portátil direta exibe ícone na janela X11 sem instalação prévia
- **WHEN** o usuário abre o binário `aish-linux-<arch>` diretamente por dois cliques em uma sessão X11/XWayland
- **THEN** a janela recebe a propriedade `_NET_WM_ICON` com a logo embutida e a barra de tarefas exibe o ícone do `aish` imediatamente

#### Scenario: Execução portátil em Wayland registra lançador do usuário automaticamente
- **WHEN** o usuário abre o binário `aish-linux-<arch>` em um sistema Linux onde `aish.desktop` ainda não foi registrado ou aponta para outro caminho
- **THEN** o aplicativo grava de forma assíncrona e idempotente os ícones `hicolor` e o `aish.desktop` em `~/.local/share` sem bloquear a abertura da janela nem exigir comando manual

### Requirement: Repository ignore rules and quick-build documentation stay aligned
O repositório SHALL ignorar o diretório `dist/` e arquivos `.syso` no `.gitignore` e documentar os comandos rápidos de build para Windows e Linux no `README.md`, preservando intactos `packaging/build.sh` e todas as funcionalidades existentes.

#### Scenario: Artefatos de build não sujam o git
- **WHEN** os scripts de build geram artefatos em `dist/`, `aish.exe` na raiz ou `.syso` temporário
- **THEN** `git status` não lista binários compilados, `dist/` nem `.syso` como arquivos rastreados ou pendentes

#### Scenario: Documentação de build rápido visível no README
- **WHEN** um desenvolvedor consulta o `README.md` na raiz do repositório
- **THEN** encontra os comandos diretos de build rápido para Windows (`build.bat` / `scripts/build.ps1`) e Linux (`./build.sh` / `scripts/build.sh`), incluindo a opção de pular testes
