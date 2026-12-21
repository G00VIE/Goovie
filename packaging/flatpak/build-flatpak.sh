#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
BINARY_SRC="${1:-${ROOT_DIR}/build/goovie-linux-amd64}"
OUT_BUNDLE="${2:-${ROOT_DIR}/build/goovie-x86_64.flatpak}"

if [ ! -f "$BINARY_SRC" ]; then
  echo "Building linux/amd64 Goovie binary..."
  mkdir -p "${ROOT_DIR}/build"
  (cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o "$BINARY_SRC" ./cmd/goovie/)
fi

STAGE_BIN="${ROOT_DIR}/packaging/flatpak/goovie"
BUILD_DIR="${ROOT_DIR}/build/flatpak-build"
REPO_DIR="${ROOT_DIR}/build/flatpak-repo"

cleanup() {
  rm -f "$STAGE_BIN"
  rm -rf "$BUILD_DIR" "$REPO_DIR"
}
trap cleanup EXIT

cp "$BINARY_SRC" "$STAGE_BIN"
chmod 755 "$STAGE_BIN"

flatpak-builder \
  --user \
  --force-clean \
  --install-deps-from=flathub \
  --repo="$REPO_DIR" \
  "$BUILD_DIR" \
  "${ROOT_DIR}/packaging/flatpak/io.github.g00vie.Goovie.yml"

mkdir -p "$(dirname "$OUT_BUNDLE")"
flatpak build-bundle "$REPO_DIR" "$OUT_BUNDLE" io.github.g00vie.Goovie
echo "Built Flatpak bundle: $OUT_BUNDLE"
