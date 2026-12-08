#!/bin/sh
set -eu

repo="raylison100/tokenscope"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "Sistema não suportado: $(uname -s). No Windows use o install.ps1." >&2; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64 | amd64) arch=amd64 ;;
  aarch64 | arm64) arch=arm64 ;;
  *) echo "Arquitetura não suportada: $(uname -m)" >&2; exit 1 ;;
esac

if grep -qi microsoft /proc/sys/kernel/osrelease 2>/dev/null; then
  echo "Aviso: você está no WSL. A versão de Windows (install.ps1) lê o Windows e todas as distros WSL num painel só."
fi

url="https://github.com/$repo/releases/latest/download/tokenscope_${os}_${arch}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Baixando $url"
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$url" -o "$tmp/tokenscope"
else
  wget -qO "$tmp/tokenscope" "$url"
fi
chmod +x "$tmp/tokenscope"
"$tmp/tokenscope" install
