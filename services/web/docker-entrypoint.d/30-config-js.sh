#!/bin/sh
# Gera /usr/share/nginx/html/config.js a partir de $API_BASE_URL.
# Executado pelo entrypoint oficial do nginx via /docker-entrypoint.d/.
set -eu

CONFIG_FILE="/usr/share/nginx/html/config.js"
API_URL="${API_BASE_URL:-/api}"

# Remove CR/LF para não quebrar o JS nem permitir injeção de linha.
API_URL="$(printf '%s' "$API_URL" | tr -d '\r\n')"
# Escapa `\` e `"` para embutir em string JS com aspas duplas.
ESCAPED="$(printf '%s' "$API_URL" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')"

printf 'window.__APP_CONFIG__ = { API_BASE_URL: "%s" };\n' "$ESCAPED" > "$CONFIG_FILE"
