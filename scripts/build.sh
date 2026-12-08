#!/usr/bin/env bash
set -euo pipefail

SKIP_TESTS=0
for arg in "$@"; do
  case "$arg" in
    --skip-tests)
      SKIP_TESTS=1
      ;;
    -h|--help)
      echo "Usage: $0 [--skip-tests]"
      exit 0
      ;;
    *)
      echo "Unknown option: $arg" >&2
      echo "Usage: $0 [--skip-tests]" >&2
      exit 1
      ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

if ! command -v go >/dev/null 2>&1; then
  echo "error: Go toolchain ('go') not found in PATH. Install Go 1.25.1+ from https://go.dev/dl/" >&2
  exit 1
fi

echo "==> Checking Go version..."
go version

if ! command -v cc >/dev/null 2>&1 && ! command -v gcc >/dev/null 2>&1 && ! command -v clang >/dev/null 2>&1; then
  echo "error: C compiler (cc/gcc/clang) not found; CGO_ENABLED=1 is required for Linux GUI builds." >&2
  exit 1
fi

if ! command -v pkg-config >/dev/null 2>&1; then
  echo "error: pkg-config is required to verify Gio Linux system dependencies." >&2
  echo "  Debian/Ubuntu: sudo apt install -y build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev libgles2-mesa-dev libvulkan-dev" >&2
  echo "  Fedora/RHEL:   sudo dnf install -y gcc pkgconf-pkg-config wayland-devel libX11-devel libxkbcommon-devel libxkbcommon-x11-devel libxcb-devel libXcursor-devel libXfixes-devel mesa-libEGL-devel mesa-libGLES-devel vulkan-headers" >&2
  echo "  Arch Linux:    sudo pacman -S --needed base-devel pkgconf wayland libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes libglvnd vulkan-headers" >&2
  exit 1
fi

REQUIRED_PKGS=(
  wayland-client
  x11
  xkbcommon
  xkbcommon-x11
  x11-xcb
  xcursor
  xfixes
  egl
  glesv2
)

MISSING_PKGS=()
for pkg in "${REQUIRED_PKGS[@]}"; do
  if ! pkg-config --exists "$pkg"; then
    MISSING_PKGS+=("$pkg")
  fi
done

if [ "${#MISSING_PKGS[@]}" -gt 0 ]; then
  echo "error: missing Gio Linux system libraries (pkg-config): ${MISSING_PKGS[*]}" >&2
  echo "" >&2
  echo "Install the required development packages for your distribution:" >&2
  echo "  Debian/Ubuntu: sudo apt install -y build-essential pkg-config libwayland-dev libx11-dev libxkbcommon-dev libxkbcommon-x11-dev libx11-xcb-dev libxcursor-dev libxfixes-dev libegl-dev libgles2-mesa-dev libvulkan-dev" >&2
  echo "  Fedora/RHEL:   sudo dnf install -y gcc pkgconf-pkg-config wayland-devel libX11-devel libxkbcommon-devel libxkbcommon-x11-devel libxcb-devel libXcursor-devel libXfixes-devel mesa-libEGL-devel mesa-libGLES-devel vulkan-headers" >&2
  echo "  Arch Linux:    sudo pacman -S --needed base-devel pkgconf wayland libx11 libxkbcommon libxkbcommon-x11 libxcb libxcursor libxfixes libglvnd vulkan-headers" >&2
  exit 1
fi

if [ ! -f "assets/aish-logo.png" ]; then
  echo "error: mandatory icon asset assets/aish-logo.png is missing." >&2
  exit 1
fi

export CGO_ENABLED=1

echo "==> Running go vet ./..."
go vet ./...

if [ "$SKIP_TESTS" -eq 0 ]; then
  echo "==> Running go test -count=1 ./..."
  go test -count=1 ./...
else
  echo "==> Skipping go test (--skip-tests)"
fi

ARCH="$(uname -m)"
OUT_BIN="dist/aish-linux-${ARCH}"
mkdir -p dist

echo "==> Building portable Linux binary (${OUT_BIN})..."
go build -trimpath -ldflags="-s -w" -o "$OUT_BIN" ./cmd/aish

cp -f "assets/aish-logo.png" "dist/aish.png"
if [ -f "packaging/aish.desktop" ]; then
  cp -f "packaging/aish.desktop" "dist/aish.desktop"
fi

echo "==> Build complete:"
echo "    ${OUT_BIN}"
echo "    dist/aish.png"
[ -f "dist/aish.desktop" ] && echo "    dist/aish.desktop"
