#!/bin/sh
# modeswitch installer: curl -fsSL https://raw.githubusercontent.com/ozkurtomer/modeswitch/main/scripts/install.sh | sh
set -eu

REPO="ozkurtomer/modeswitch"
BIN_DIR="${MODESWITCH_BIN_DIR:-/usr/local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $os (on Windows use scripts/install.ps1)"; exit 1 ;;
esac

arch=$(uname -m)
case "$arch" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported architecture: $arch"; exit 1 ;;
esac

url="https://github.com/$REPO/releases/latest/download/modeswitch_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "→ Downloading $url"
curl -fsSL "$url" | tar -xz -C "$tmp"

mkdir -p "$BIN_DIR" 2>/dev/null || true
if [ -w "$BIN_DIR" ]; then
  install -m 0755 "$tmp/modeswitch" "$BIN_DIR/modeswitch"
else
  echo "→ Installing to $BIN_DIR (sudo)"
  sudo install -m 0755 "$tmp/modeswitch" "$BIN_DIR/modeswitch"
fi

echo "✨ modeswitch installed: $("$BIN_DIR/modeswitch" --version)"
echo "   Next: modeswitch init"
