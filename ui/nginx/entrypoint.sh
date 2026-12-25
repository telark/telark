#!/bin/sh
# Picks the analyzer routes at start: nginx refuses to start on an upstream whose Service is missing.
set -eu
conf=/etc/nginx/analyzer
dir=/tmp/telark-analyzer
mkdir -p "$dir"
if [ "${TELARK_ANALYZER_INSTALLED:-}" = "true" ]; then
  cp "$conf/upstream.conf" "$dir/upstream.conf"
  cp "$conf/installed.conf" "$dir/location.conf"
else
  : > "$dir/upstream.conf"
  cp "$conf/absent.conf" "$dir/location.conf"
fi
exec nginx -g 'daemon off;'
