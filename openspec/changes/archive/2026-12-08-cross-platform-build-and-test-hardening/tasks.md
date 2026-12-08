# Tarefas de Implementação

## 1. Correção de Compilação e Isolamento Multiplataforma dos Testes

- [x] 1.1 Extrair os helpers portáveis `connectedTab`, `typeLine` e `waitFor` de `internal/ui/agents_test.go` para `internal/ui/testhelpers_test.go` (sem build tag) mantendo `shProfile` e testes dependentes de `/bin/sh` em `internal/ui/agents_test.go`, e verificar com `go vet ./internal/ui/...` e `go test -v -count=1 ./internal/ui -run TestSessionBarButtonsShareTheSameHeight`
- [x] 1.2 Isolar `cmd/aish/desktop_test.go` com `//go:build linux` e adicionar teste portável em `cmd/aish/desktop_nonlinux_test.go` (`//go:build !linux`) verificando que `installDesktop()` retorna erro claro fora do Linux; validar com `go test -v -count=1 ./cmd/aish`
- [x] 1.3 Isolar `internal/clipimage/tools_test.go` com `//go:build linux` preservando `clipimage_test.go` e `dib_test.go` em todas as plataformas, e validar com `go test -v -count=1 ./internal/clipimage`
- [x] 1.4 Adaptar `internal/config/workspace_test.go` e `internal/settings/settings_test.go` para manter validações POSIX `0600`/`0700` e `chmod 0500` quando `runtime.GOOS != "windows"` e validar no Windows criação íntegra, ausência de temporários residuais e erro sem arquivo parcial quando o caminho `images` é bloqueado por arquivo regular; validar com `go test -v -count=1 ./internal/config ./internal/settings`
- [x] 1.5 Atualizar `internal/shellenv/shellenv_test.go` para usar `string(os.PathListSeparator)` em `TestEnvReplacesPathAndDeduplicates` e adicionar teste unitário para resolução de executáveis no Windows (`.exe`/`.cmd`) e deduplicação de `PATH`; validar com `go test -v -count=1 ./internal/shellenv`

## 2. Cobertura Determinística Offline de Caminhos Críticos

- [x] 2.1 Adicionar testes unitários e de integração offline em `internal/config` cobrindo `GetOrFallback` com CLI arbitrária fora do `agents.json`, round-trip atômico `SaveProfiles`/`LoadProfiles` e sincronização de contexto do `TabWorkspace`, verificando com `go test -v -count=1 ./internal/config`
- [x] 2.2 Adicionar testes de integração offline em `internal/mcpbridge` e `internal/terminal` cobrindo fluxos críticos do `SafetyGate` (allowlist diagnóstica em `READ-ONLY`, bloqueio de sintaxe shell e aprovação 1-clique em memória) e da máquina de estados do gatilho `@` (`ParseAtCommand`, escape `@@` e pass-through em alternate screen), verificando com `go test -v -count=1 ./internal/mcpbridge ./internal/terminal`

## 3. Ícone Obrigatório no Executável e na Barra de Tarefas (Windows e Linux Portátil)

- [x] 3.1 Implementar gerador/leitor Go puro de recurso COFF `.syso` (`RT_ICON` + `RT_GROUP_ICON` ID `1` para `amd64`/`arm64`) a partir de `packaging/aish.ico` (com geração automática de `.ico` a partir de `assets/aish-logo.png` se ausente), sem exigir `rsrc` externo, e validar com testes unitários que o `.syso` gerado possui entradas de ícone válidas e passa em `go test`
- [x] 3.2 Implementar suporte portátil de ícone na execução Linux sem alterar comportamento Windows: decodificação multi-tamanho ARGB `_NET_WM_ICON` em `internal/ui/` aplicada via `X11ViewEvent` (`internal/ui/viewevent_linux.go` com `//go:build linux && cgo`) e sincronização idempotente silenciosa em `cmd/aish/desktop.go` (`ensureDesktopInstalled` chamada na inicialização GUI Linux sem bloquear a janela) mantendo `installDesktopTo` compatível; verificar com testes unitários de codificação ARGB e idempotência de `.desktop`/`hicolor` em diretório temporário

## 4. Automação de Build para Windows

- [x] 4.1 Criar `scripts/build.ps1` validando `go version`, rodando `go vet ./...` e `go test -count=1 ./...` (com `[switch]$SkipTests`), gerando **obrigatoriamente** `cmd/aish/rsrc_windows_amd64.syso` via gerador Go puro (falhando se os ativos de ícone faltarem/falharem e removendo o `.syso` em `finally`), compilando `dist/aish-windows-amd64.exe` e `aish.exe` na raiz com `CGO_ENABLED=0` e `-ldflags="-s -w -H windowsgui"`, e validando após a compilação que ambos os executáveis contêm recurso `RT_GROUP_ICON` via API Win32/PE
- [x] 4.2 Criar `build.bat` na raiz invocando `scripts/build.ps1` com `-ExecutionPolicy Bypass` repassando todos os argumentos (`%*`), e verificar executando `.\build.bat -SkipTests` no Windows confirmando código `0`, existência de `dist/aish-windows-amd64.exe` e `aish.exe`, presença do ícone embutido nos dois binários e ausência de `.syso` residual

## 5. Automação de Build para Linux

- [x] 5.1 Criar `scripts/build.sh` (com permissão `+x` registrada no Git) validando Go (`CGO_ENABLED=1`), compilador C, dependências gráficas do Gio via `pkg-config` (`wayland-client`, `x11`, `xkbcommon`, `xkbcommon-x11`, `x11-xcb`, `xcursor`, `xfixes`, `egl`, `glesv2`) com mensagens claras para `apt`, `dnf` e `pacman`, e presença de `assets/aish-logo.png`, rodando `go vet ./...` e `go test -count=1 ./...` (com `--skip-tests`) e compilando `dist/aish-linux-$(uname -m)` com `-ldflags="-s -w"` além de copiar `dist/aish.png` e `dist/aish.desktop`; validar sintaxe (`bash -n` se disponível) e bit `+x`
- [x] 5.2 Criar wrapper executável `build.sh` na raiz delegando para `scripts/build.sh "$@"` com bit `+x` no Git e validar sintaxe

## 6. `.gitignore`, Documentação e Verificação Final Integrada

- [x] 6.1 Verificar que `dist/`, `aish.exe` e `*.syso` constam em `.gitignore` e atualizar `README.md` (alinhando `README.pt-BR.md` e `docs/build.md` sem remover `packaging/build.sh`) com os comandos rápidos de build para Windows (`build.bat`, `scripts/build.ps1 -SkipTests`) e Linux (`./build.sh`, `./build.sh --skip-tests`) e explicação do comportamento portátil do ícone
- [x] 6.2 Executar `go vet ./...` e `go test -v -count=1 ./...` no ambiente Windows atual (`CGO_ENABLED=0`) confirmando 100% dos pacotes compilando e passando sem falhas
- [x] 6.3 Executar `.\build.bat` (build completo com testes e verificação de ícone) confirmando geração de `dist/aish-windows-amd64.exe` e `aish.exe` com ícone embutido verificado, zero `.syso` residual em `cmd/aish/`, `git status` limpo de artefatos ignorados e janela abrindo com ícone na barra de tarefas no Windows
