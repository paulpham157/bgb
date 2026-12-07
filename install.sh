#!/usr/bin/env bash
# Install bgb (backup grok build) from the latest GitHub release into ~/.local/bin.
# No Go toolchain required. Shares agent config/skills across machines without marketplaces.
set -euo pipefail

REPO="paulpham157/bgb"
BINDIR="${BGB_BINDIR:-$HOME/.local/bin}"
NAME="bgb"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$os" in
  linux|darwin) ;;
  *)
    echo "unsupported OS: $os (download a release asset manually)" >&2
    exit 1
    ;;
esac
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *)
    echo "unsupported arch: $arch" >&2
    exit 1
    ;;
esac

json=$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest")
tag=$(printf '%s\n' "$json" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -1)
if [[ -z "$tag" ]]; then
  echo "could not resolve latest release tag" >&2
  exit 1
fi
ver="${tag#v}"
asset="${NAME}_${ver}_${os}_${arch}"
url="https://github.com/${REPO}/releases/download/${tag}/${asset}"

mkdir -p "$BINDIR"
tmp=$(mktemp)
trap 'rm -f "$tmp"' EXIT
echo "downloading $url"
curl -fsSL "$url" -o "$tmp"
chmod +x "$tmp"
mv "$tmp" "${BINDIR}/${NAME}"
trap - EXIT

echo "installed ${BINDIR}/${NAME} ($tag)"
if ! command -v "$NAME" >/dev/null 2>&1; then
  echo "add to PATH: export PATH=\"${BINDIR}:\$PATH\"" >&2
fi
"${BINDIR}/${NAME}" version
