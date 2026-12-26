#!/usr/bin/env bash
set -euo pipefail

REPO="${NOECHO_REPO:-toddsky04-alt/noecho}"
INSTALL_DIR="${NOECHO_INSTALL_DIR:-/usr/local/bin}"
VERSION="${NOECHO_VERSION:-latest}"

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported architecture: $ARCH" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
  VERSION="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p' | head -n1)"
fi

if [ -z "$VERSION" ]; then
  echo "Could not resolve latest release version for ${REPO}" >&2
  exit 1
fi

VER_NUM="${VERSION#v}"
ARCHIVE="noecho_${VER_NUM}_${OS}_${ARCH}.tar.gz"
URL="https://github.com/${REPO}/releases/download/${VERSION}/${ARCHIVE}"

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "Downloading ${URL}..."
curl -fsSL "$URL" -o "${TMP}/${ARCHIVE}"
tar -xzf "${TMP}/${ARCHIVE}" -C "$TMP"

mkdir -p "$INSTALL_DIR"
if [ -w "$INSTALL_DIR" ]; then
  mv "${TMP}/noecho" "${INSTALL_DIR}/noecho"
else
  sudo mv "${TMP}/noecho" "${INSTALL_DIR}/noecho"
fi
chmod +x "${INSTALL_DIR}/noecho"

echo "Installed noecho ${VERSION} to ${INSTALL_DIR}/noecho"
"${INSTALL_DIR}/noecho" version
