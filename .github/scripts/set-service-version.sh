#!/usr/bin/env bash
set -euo pipefail

# SERVICE_NEW_VERSION comes from the semver-bump action; this records it over any old value (the UI's
# version comes from its package.json). Only services.<name>.version: an unscoped "<name>:" range also caught app.auth and bumped the
# exporter. sed, not a yq write, which would reformat every inline comment in the file.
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
