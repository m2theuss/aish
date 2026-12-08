# Build (Windows and Linux)

[Português](pt-BR/build.md)

Requires Go `1.25.1+` and the entrypoint in `cmd/aish`.

```bash
packaging/build.sh linux     # CGO_ENABLED=1, needs X11/Wayland/EGL/Vulkan dev headers
packaging/build.sh windows   # CGO_ENABLED=0, cross-compiles from Linux
```

Outputs go to `dist/`.

## Logo / icon

- **Windows:** `packaging/aish.ico` (7 sizes, 16 to 256 px, generated from `assets/aish-logo.png`) is already in the repository. Install [`rsrc`](https://github.com/akavel/rsrc) (`go install github.com/akavel/rsrc@latest`); `packaging/build.sh windows` generates `cmd/aish/rsrc_windows_amd64.syso`, embeds the icon in `aish.exe` and removes the `.syso` afterwards, so Linux builds are unaffected. Without `rsrc` the script warns and builds an `.exe` without icon. To regenerate the icon: `convert assets/aish-logo.png -define icon:auto-resize=256,128,64,48,32,24,16 packaging/aish.ico`.
- **Linux:** the build script copies `aish.png` and `aish.desktop` next to the binary (see [installation.md](installation.md)). The in-app logo is embedded in the binary.

## Tests

```bash
CGO_ENABLED=0 go test -count=1 ./...
go vet ./...
```
