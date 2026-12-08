#!/usr/bin/env bash
# Builds aish for Linux and Windows. Usage: packaging/build.sh [linux|windows|all]
# Requires the main package at ./cmd/aish (see docs/build.md).
set -euo pipefail
cd "$(dirname "$0")/.."
target="${1:-all}"
mkdir -p dist
if [[ "$target" == linux || "$target" == all ]]; then
  # Linux window needs CGO and these Debian/Ubuntu packages (see docs/build.md): build-essential pkg-config libwayland-dev
  # libx11-dev libxkbcommon-dev libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev libvulkan-dev
  CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/aish ./cmd/aish
  cp assets/aish-logo.png dist/aish.png
  cp packaging/aish.desktop dist/aish.desktop
fi
if [[ "$target" == windows || "$target" == all ]]; then
  # Embed the executable icon: packaging/aish.ico (generated from assets/aish-logo.png) -> .syso.
  # Needs rsrc: go install github.com/akavel/rsrc@latest
  syso=cmd/aish/rsrc_windows_amd64.syso
  if [[ -f packaging/aish.ico ]]; then
    if command -v rsrc >/dev/null; then
      rsrc -arch amd64 -ico packaging/aish.ico -o "$syso"
    elif [[ -x "$(go env GOPATH)/bin/rsrc" ]]; then
      "$(go env GOPATH)/bin/rsrc" -arch amd64 -ico packaging/aish.ico -o "$syso"
    else
      echo "warning: rsrc not found, the .exe will have no icon (go install github.com/akavel/rsrc@latest)" >&2
    fi
  fi
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui" -o dist/aish.exe ./cmd/aish
  rm -f "$syso" # the _windows_amd64 suffix already keeps it out of Linux builds; do not leave it in the tree
fi
