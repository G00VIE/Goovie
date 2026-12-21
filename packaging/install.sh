#!/usr/bin/env bash
set -euo pipefail

REPO="G00VIE/Goovie"
INSTALL_DIR="${GOOVIE_INSTALL_DIR:-$HOME/.local/bin}"
VERSION="${GOOVIE_VERSION:-latest}"

detect_os() {
  case "$(uname -s)" in
    Linux*)  echo "linux" ;;
    Darwin*) echo "darwin" ;;
    *)
      echo "Unsupported OS: $(uname -s). Use install.ps1 on Windows." >&2
      exit 1
      ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *)
      echo "Unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

verify_sha256() {
  local file="$1"
  local expected="$2"
  local actual=""
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    echo "Warning: sha256sum/shasum not found; skipping checksum verification." >&2
    return 0
  fi
  if [ "$actual" != "$expected" ]; then
    echo "Checksum mismatch! Expected $expected, got $actual" >&2
    exit 1
  fi
}

OS="$(detect_os)"
ARCH="$(detect_arch)"

if [ "$VERSION" = "latest" ]; then
  TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n 1)"
  if [ -z "$TAG" ]; then
    echo "Failed to resolve latest release tag from GitHub." >&2
    exit 1
  fi
else
  TAG="${VERSION#v}"
  TAG="v${TAG}"
fi

VER="${TAG#v}"
ARCHIVE="goovie_${VER}_${OS}_${ARCH}.tar.gz"
BASE_URL="https://github.com/${REPO}/releases/download/${TAG}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "Downloading Goovie ${TAG} (${OS}/${ARCH})..."
curl -fsSL "${BASE_URL}/${ARCHIVE}" -o "${TMP_DIR}/${ARCHIVE}"
curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

EXPECTED_SUM="$(grep "  ${ARCHIVE}\$" "${TMP_DIR}/checksums.txt" | awk '{print $1}')"
if [ -n "$EXPECTED_SUM" ]; then
  verify_sha256 "${TMP_DIR}/${ARCHIVE}" "$EXPECTED_SUM"
  echo "Verified SHA256 checksum."
fi

tar -xzf "${TMP_DIR}/${ARCHIVE}" -C "${TMP_DIR}"
mkdir -p "$INSTALL_DIR"
install -m 755 "${TMP_DIR}/goovie" "${INSTALL_DIR}/goovie"

echo "Installed Goovie to ${INSTALL_DIR}/goovie"
"${INSTALL_DIR}/goovie" --version

case ":$PATH:" in
  *":${INSTALL_DIR}:"*) ;;
  *)
    echo ""
    echo "Add ${INSTALL_DIR} to your PATH if 'goovie' is not found:"
    echo "  export PATH=\"${INSTALL_DIR}:\$PATH\""
    ;;
esac
