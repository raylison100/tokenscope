#!/usr/bin/env bash
# Downloads the tokenscope binary that matches the plugin version and starts the local service.
set -u

root="${CLAUDE_PLUGIN_ROOT:?}"
data="${CLAUDE_PLUGIN_DATA:?}"
repo="raylison100/tokenscope"

ver=$(sed -n 's/.*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$root/.claude-plugin/plugin.json" | head -n1)
[ -n "$ver" ] || { echo "tokenscope: versão do plugin não encontrada" >&2; exit 0; }

ext=""
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) os=windows; ext=".exe" ;;
  Darwin) os=darwin ;;
  *) os=linux ;;
esac
case "$(uname -m)" in
  arm64|aarch64) arch=arm64 ;;
  *) arch=amd64 ;;
esac
if [ "$os" = windows ] && [ "${PROCESSOR_ARCHITECTURE:-}" = "ARM64" ]; then arch=arm64; fi

mkdir -p "$data"
bin="$data/tokenscope$ext"

if [ ! -f "$bin" ] || [ "$(cat "$data/version" 2>/dev/null)" != "$ver" ]; then
  url="https://github.com/$repo/releases/download/v$ver/tokenscope_${os}_${arch}$ext"
  tmp="$data/.download-$$"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL -o "$tmp" "$url"
  else
    wget -qO "$tmp" "$url"
  fi || { rm -f "$tmp"; echo "tokenscope: não consegui baixar $url" >&2; exit 0; }
  chmod +x "$tmp"
  rm -f "$bin.old" 2>/dev/null
  [ -f "$bin" ] && mv -f "$bin" "$bin.old" 2>/dev/null
  mv -f "$tmp" "$bin" || { rm -f "$tmp"; echo "tokenscope: não consegui gravar $bin" >&2; exit 0; }
  printf '%s' "$ver" > "$data/version"
  fresh=1
fi

"$bin" start >/dev/null 2>&1 || echo "tokenscope: o serviço não iniciou; rode \"$bin\" serve para ver o erro" >&2
[ "${TOKENSCOPE_NO_WIDGET:-}" = 1 ] || "$bin" widget -if-closed >/dev/null 2>&1
if [ "${fresh:-0}" = 1 ]; then
  echo "O plugin tokenscope acabou de baixar a versão $ver. Se as ferramentas do MCP tokenscope não estiverem disponíveis nesta sessão, diga ao usuário que elas aparecem ao reconectar o servidor em /mcp ou na próxima sessão."
fi
exit 0
