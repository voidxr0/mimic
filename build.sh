#!/usr/bin/env bash
# Builds the Windows executable. No cgo, no external modules.
#
#   ./build.sh            → dist/mimic.exe (GUI, icon embedded)
#   ./build.sh --debug    → dist/mimic-debug.exe (console, shows errors)
set -euo pipefail
cd "$(dirname "$0")"

export GOROOT="${GOROOT:-$HOME/go}"
export GOPATH="${GOPATH:-$HOME/gopath}"
PATH="$GOROOT/bin:$GOPATH/bin:$PATH"

# Embed icon.ico as a Windows resource (needs `go install github.com/akavel/rsrc@latest`).
if [ -f icon.ico ]; then
  if command -v rsrc >/dev/null 2>&1; then
    rsrc -ico icon.ico -o rsrc.syso
  elif [ ! -f rsrc.syso ]; then
    echo "warning: rsrc not found, building without an embedded icon" >&2
    echo "         install it with: go install github.com/akavel/rsrc@latest" >&2
  fi
fi

mkdir -p dist

# The version the update button compares against. MIMIC_VERSION lets a release
# build say "v1.1.0" before that tag exists.
VER="${MIMIC_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"

echo "version: $VER"

if [ "${1:-}" = "--debug" ]; then
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-X main.version=$VER" -o dist/mimic-debug.exe .
  echo "built: $(pwd)/dist/mimic-debug.exe (console build, prints startup errors)"
else
  GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-H windowsgui -s -w -X main.version=$VER" -o dist/mimic.exe .
  echo "built: $(pwd)/dist/mimic.exe"
fi

ls -l dist/
