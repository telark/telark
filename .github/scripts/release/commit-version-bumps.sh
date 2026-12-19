#!/usr/bin/env bash
set -euo pipefail

git config user.name  "github-actions[bot]"
git config user.email "41898282+github-actions[bot]@users.noreply.github.com"
git add "$CHART_DIR/Chart.yaml" "$CHART_DIR/Chart.lock" "$CRDS_DIR/Chart.yaml" \
        "$CHART_DIR/VALUES.md" "$CRDS_DIR/VALUES.md" CHANGELOG.md
if git diff --cached --quiet; then
  echo "no version changes to commit"
else
  git commit -m "chore(release): bump chart version(s) [skip ci]"
  git push
fi
