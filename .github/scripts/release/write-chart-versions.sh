#!/usr/bin/env bash
set -euo pipefail

if [ -n "$TELARK_NEXT" ]; then
  yq -i '.version = strenv(TELARK_NEXT) | .appVersion = strenv(TELARK_NEXT)' "$CHART_DIR/Chart.yaml"
fi
if [ -n "$CRDS_NEXT" ]; then
  yq -i '.version = strenv(CRDS_NEXT)' "$CRDS_DIR/Chart.yaml"
fi
if [ -n "$TELARK_NEXT" ] && [ -n "$CRDS_NEXT" ]; then
  yq -i '.appVersion = strenv(TELARK_NEXT)' "$CRDS_DIR/Chart.yaml"
  yq -i '(.dependencies[] | select(.name == "telark-crds") | .version) = strenv(CRDS_NEXT)' "$CHART_DIR/Chart.yaml"
fi
