#!/usr/bin/env bash
set -euo pipefail

# The workflow's kebab-case service name is camelCase in the Helm values.
service_name=$(awk -F'-' '{for (i=2; i<=NF; i++) $i=toupper(substr($i,1,1)) substr($i,2)} 1' OFS='' <<< "$SERVICE")
if [ -n "$VERSION_FILE" ]; then
  current=$(jq -r '.version' "$VERSION_FILE")
else
  current=$(SERVICE_NAME="$service_name" yq '.services[strenv(SERVICE_NAME)].version' "$VALUES_FILE_PATH")
fi
{
  echo "service_name=$service_name"
  echo "service_current_version=$current"
} >> "$GITHUB_OUTPUT"
