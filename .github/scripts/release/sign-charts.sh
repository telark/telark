#!/usr/bin/env bash
set -euo pipefail

read -ra refs <<< "$CHART_REFS"
for ref in "${refs[@]}"; do
  echo "signing ${ref}"
  # Credentials per call: `cosign login` would store them in plaintext.
  cosign sign --registry-username "$REGISTRY_USER" --registry-password "$REGISTRY_TOKEN" "$ref"
done
