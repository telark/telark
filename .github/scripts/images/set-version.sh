#!/usr/bin/env bash
set -euo pipefail

# sed, because a yq write reformats the file's comments. Scoped to services:, since valkey.auth shares a name.
sed -i "/^services:/,/^[^ #]/{/^  ${SERVICE_NAME}:/,/^    version: /s/^    version: .*\$/    version: ${SERVICE_NEW_VERSION}/}" "$VALUES_FILE_PATH"
written=$(yq '.services[strenv(SERVICE_NAME)].version' "$VALUES_FILE_PATH")
if [[ "$written" != "$SERVICE_NEW_VERSION" ]]; then
  echo "::error::services.${SERVICE_NAME}.version is ${written}, expected ${SERVICE_NEW_VERSION}"
  exit 1
fi

{
  echo "service_name=$SERVICE_NAME"
  echo "service_new_version=$SERVICE_NEW_VERSION"
  echo "new_version=$SERVICE_NEW_VERSION"
  echo "service_current_version=$SERVICE_CURRENT_VERSION"
} >> "$GITHUB_OUTPUT"

echo "✅ Version bumped for service: $SERVICE_NAME"
echo "   Current: $SERVICE_CURRENT_VERSION → New: $SERVICE_NEW_VERSION"
echo "   Build type: $BUILD_TYPE"
echo "   Image tag: $SERVICE_NEW_VERSION"
