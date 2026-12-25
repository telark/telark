#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=.github/scripts/release/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

prerelease=false
if is_prerelease "$GITHUB_REF_NAME" "$RELEASE_TYPE"; then prerelease=true; fi
# A rerun finds it already published.
draft=$(gh release view "$GITHUB_REF_NAME" --json isDraft --jq .isDraft)
if [ "$draft" = "true" ]; then
  gh release edit "$GITHUB_REF_NAME" --draft=false --prerelease="$prerelease"
fi
