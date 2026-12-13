#!/bin/sh
# cmdaim installer for macOS and Linux.
#   curl -fsSL https://raw.githubusercontent.com/shahaklt/cmdaim/main/install.sh | sh
# Set CMDAIM_INSTALL_DIR to choose where the binary goes (default ~/.local/bin).
set -eu
REPO="shahaklt/cmdaim"
DIR="${CMDAIM_INSTALL_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in
  linux|darwin) ;;
  *) echo "cmdaim: unsupported OS '$os'. On Windows run:  irm https://raw.githubusercontent.com/$REPO/main/install.ps1 | iex" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "cmdaim: unsupported CPU '$(uname -m)'" >&2; exit 1 ;;
esac

if command -v curl >/dev/null 2>&1; then dl() { curl -fsSL "$1" -o "$2"; }
elif command -v wget >/dev/null 2>&1; then dl() { wget -qO "$2" "$1"; }
else echo "cmdaim: need curl or wget" >&2; exit 1; fi

asset="cmdaim_${os}_${arch}.tar.gz"
base="https://github.com/$REPO/releases/latest/download"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "  > downloading $asset"
dl "$base/$asset" "$tmp/$asset"
dl "$base/checksums.txt" "$tmp/checksums.txt"

want=$(grep " $asset\$" "$tmp/checksums.txt" | cut -d' ' -f1)
if command -v sha256sum >/dev/null 2>&1; then got=$(sha256sum "$tmp/$asset" | cut -d' ' -f1)
else got=$(shasum -a 256 "$tmp/$asset" | cut -d' ' -f1); fi
if [ -z "$want" ] || [ "$want" != "$got" ]; then
  echo "cmdaim: checksum mismatch, aborting" >&2; exit 1
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$DIR"
install -m 755 "$tmp/cmdaim" "$DIR/cmdaim"
echo "  > installed to $DIR/cmdaim"

case ":$PATH:" in
  *":$DIR:"*) ;;
  *) echo "  ! $DIR is not on your PATH. Add this to your shell profile:"
     echo "      export PATH=\"$DIR:\$PATH\"" ;;
esac
if [ "$os" = linux ] && ! id -nG 2>/dev/null | grep -qw input; then
  echo "  i for game-accurate raw mouse input, add yourself to the input group:"
  echo "      sudo usermod -aG input \$USER   (then log out and back in)"
fi
if [ "$os" = darwin ]; then
  echo "  i for raw mouse input, allow your terminal in"
  echo "      System Settings > Privacy & Security > Input Monitoring"
fi
echo
echo "  run:  cmdaim"
