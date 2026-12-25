#!/usr/bin/env bash
set -euo pipefail

ui_key="ui-gate-passed-$(git rev-parse HEAD:ui)-$(git rev-parse HEAD:.github/actions/ui-gate)"
backend=true
ui=true
if [ "$GITHUB_EVENT_NAME" = pull_request ]; then
  files=$(git diff --name-only HEAD^1 HEAD)
  grep -qv '^ui/' <<< "$files" || backend=false
  grep -qE '^(ui/|\.github/actions/ui-gate/)' <<< "$files" || ui=false
fi
{
  echo "backend=$backend"
  echo "ui=$ui"
  echo "ui_key=$ui_key"
} >> "$GITHUB_OUTPUT"
