#!/usr/bin/env bash
set -euo pipefail

owner=$(echo "$GITHUB_REPOSITORY_OWNER" | tr '[:upper:]' '[:lower:]')
# telark-crds first: telark depends on it.
case "$CHART" in
  telark)      dirs="$CHART_DIR" ;;
  telark-crds) dirs="$CRDS_DIR" ;;
  *)           dirs="$CRDS_DIR $CHART_DIR" ;;
esac
# The run on the tag publishes telark.
if [ "$BUMP_RUN" = "true" ]; then
  dirs=${dirs%"$CHART_DIR"}
  dirs=${dirs% }
fi
{
  echo "registry=oci://ghcr.io/${owner}/charts"
  echo "dirs=$dirs"
  echo "telark_current=$(yq e '.version' "$CHART_DIR/Chart.yaml")"
  echo "crds_current=$(yq e '.version' "$CRDS_DIR/Chart.yaml")"
} >> "$GITHUB_OUTPUT"
