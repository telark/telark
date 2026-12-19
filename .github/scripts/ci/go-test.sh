#!/usr/bin/env bash
set -euo pipefail

# -coverpkg: the tests live in internal/tests/*, apart from the code they cover.
# No DWARF and Go's own linker: both only speed up the link.
go test -race -gcflags=all=-dwarf=false -ldflags='-w -linkmode=internal' -coverpkg="$PACKAGES" -coverprofile=coverage.out "$PACKAGES"
total=$(go tool cover -func=coverage.out | awk '/^total:/{print $3}' | tr -d '%')
echo "Total coverage: ${total}%"
awk -v t="$total" -v m="${COVERAGE_THRESHOLD:-0}" \
  'BEGIN { if (t+0 < m+0) { printf "coverage %.1f%% is below threshold %s%%\n", t, m; exit 1 } }'
