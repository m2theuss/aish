# Build (Windows e Linux)

[English](../build.md)

Requer Go `1.25.1+`. O ponto de entrada é `cmd/aish`.

## Linux

Os backends de janela (X11 e Wayland) são código C, então o build exige `CGO_ENABLED=1`, um compilador C e os headers de desenvolvimento abaixo. No Debian e no Ubuntu:

```bash
sudo apt install build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev libvulkan-dev
```

```bash
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/aish ./cmd/aish
```

Com `CGO_ENABLED=0` o comando ainda compila, mas o binário para ao iniciar com um erro pedindo um build nativo.

## Windows

Não precisa de toolchain C. No PowerShell:

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o aish.exe ./cmd/aish
```

`-H=windowsgui` gera um programa de interface gráfica, sem janela de console. O ícone do executável só é embutido por `packaging/build.sh windows` (veja abaixo); este comando simples gera um `.exe` sem ícone.

## Script de build

`packaging/build.sh [linux|windows|all]` roda os mesmos comandos, grava em `dist/` e precisa de bash. Ele foi feito para o Linux, onde o alvo `windows` compila de forma cruzada com `GOOS=windows GOARCH=amd64`. O alvo `linux` também copia `aish.png` e `aish.desktop` ao lado do binário (veja [instalacao.md](instalacao.md)); a logo dentro do app já vai embutida no binário.

O alvo `windows` embute o ícone `packaging/aish.ico` (7 tamanhos, de 16 a 256 px, gerado a partir de `assets/aish-logo.png`). Ele precisa do [`rsrc`](https://github.com/akavel/rsrc) (`go install github.com/akavel/rsrc@latest`): o script gera `cmd/aish/rsrc_windows_amd64.syso`, compila e remove o `.syso`, então o build do Linux não é afetado. Sem o `rsrc`, o script avisa e gera um `.exe` sem ícone. Para regenerar o ícone: `convert assets/aish-logo.png -define icon:auto-resize=256,128,64,48,32,24,16 packaging/aish.ico`.

## Testes

```bash
go vet ./...
go test -count=1 ./...
```

No Linux os testes usam o mesmo build com cgo e os mesmos pacotes de sistema acima; com `CGO_ENABLED=0` os testes de `internal/ui` não compilam. `internal/ptyx` tem um timeout conhecido em `TestLocalPTYSpawnDirEnvANSIAndResize` em algumas máquinas.
