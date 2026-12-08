# Build (Windows e Linux)

[English](../build.md)

Requer Go `1.25.1+` e o ponto de entrada em `cmd/aish`.

```bash
packaging/build.sh linux     # CGO_ENABLED=1, exige headers de dev X11/Wayland/EGL/Vulkan
packaging/build.sh windows   # CGO_ENABLED=0, compila de forma cruzada no Linux
```

As saídas ficam em `dist/`.

## Logo / ícone

- **Windows:** `packaging/aish.ico` (7 tamanhos, de 16 a 256 px, gerado a partir de `assets/aish-logo.png`) já está no repositório. Instale o [`rsrc`](https://github.com/akavel/rsrc) (`go install github.com/akavel/rsrc@latest`); `packaging/build.sh windows` gera `cmd/aish/rsrc_windows_amd64.syso`, embute o ícone no `aish.exe` e remove o `.syso` depois, então o build do Linux não é afetado. Sem o `rsrc`, o script avisa e gera um `.exe` sem ícone. Para regenerar o ícone: `convert assets/aish-logo.png -define icon:auto-resize=256,128,64,48,32,24,16 packaging/aish.ico`.
- **Linux:** o script copia `aish.png` e `aish.desktop` ao lado do binário (veja [instalacao.md](instalacao.md)). A logo dentro do app já vai embutida no binário.

## Testes

```bash
CGO_ENABLED=0 go test -count=1 ./...
go vet ./...
```
