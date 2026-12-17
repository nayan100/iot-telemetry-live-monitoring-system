#!/bin/sh
set -eu

escape_js() {
  printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'
}

MAP_URL_ESCAPED=$(escape_js "${MAP_TILE_URL:-}")
CARTO_KEY_ESCAPED=$(escape_js "${CARTO_API_KEY:-}")

cat <<EOF > /usr/share/nginx/html/runtime-config.js
window.__APP_CONFIG__ = {
  MAP_TILE_URL: "${MAP_URL_ESCAPED}",
  CARTO_API_KEY: "${CARTO_KEY_ESCAPED}"
};
EOF
