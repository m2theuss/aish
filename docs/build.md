# Build (Windows and Linux)

[Português](pt-BR/build.md)

Requires Go `1.25.1+`. The entrypoint is `cmd/aish`.

## Linux

The window backends (X11 and Wayland) are C code, so the build needs `CGO_ENABLED=1`, a C compiler and the development headers below. On Debian and Ubuntu:

```bash
sudo apt install build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev libvulkan-dev
```

```bash
CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/aish ./cmd/aish
```

With `CGO_ENABLED=0` the command still compiles, but the binary stops at start with an error asking for a native build.

## Windows

No C toolchain is needed. In PowerShell:

```powershell
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags "-s -w -H=windowsgui" -o aish.exe ./cmd/aish
```

`-H=windowsgui` builds a GUI program, without a console window. The executable icon is embedded only by `packaging/build.sh windows` (see below); this plain command produces an `.exe` without icon.

## Build script

`packaging/build.sh [linux|windows|all]` runs the same commands, writes to `dist/` and needs bash. It is meant for Linux, where `windows` cross compiles with `GOOS=windows GOARCH=amd64`. The `linux` target also copies `aish.png` and `aish.desktop` next to the binary (see [installation.md](installation.md)); the in app logo is embedded in the binary.

The `windows` target embeds the icon `packaging/aish.ico` (7 sizes, 16 to 256 px, generated from `assets/aish-logo.png`). It needs [`rsrc`](https://github.com/akavel/rsrc) (`go install github.com/akavel/rsrc@latest`): the script generates `cmd/aish/rsrc_windows_amd64.syso`, builds and removes the `.syso`, so Linux builds are unaffected. Without `rsrc` the script warns and builds an `.exe` without icon. To regenerate the icon: `convert assets/aish-logo.png -define icon:auto-resize=256,128,64,48,32,24,16 packaging/aish.ico`.

## Tests

```bash
go vet ./...
go test -count=1 ./...
```

On Linux the tests use the same cgo build and system packages as above; with `CGO_ENABLED=0` the `internal/ui` tests do not build. `internal/ptyx` has a known timeout in `TestLocalPTYSpawnDirEnvANSIAndResize` on some machines.
