#!/usr/bin/env bash
set -euo pipefail

# shellcheck source=.github/scripts/release/lib.sh
source "$(dirname "${BASH_SOURCE[0]}")/lib.sh"

tag="v${TELARK_VERSION}"
if git ls-remote --exit-code --tags origin "refs/tags/${tag}" >/dev/null 2>&1; then
  echo "::error::tag ${tag} already exists"
  exit 1
fi
git tag "$tag"
git push origin "$tag"

# The cask skips suffixed versions, so their notes leave Homebrew out.
brew='s/^@BREW@//'
if [[ "$TELARK_VERSION" == *-* ]]; then brew='/^@BREW@/d'; fi
sed -e "s/@VERSION@/${TELARK_VERSION}/g" -e "$brew" >> "$NOTES_FILE" <<'EOF'

## Install the CLI

```sh
@BREW@brew install telark/tap/telark
@BREW@# or, on Linux and macOS
curl -sSfL https://telark.io/install.sh | TELARK_VERSION=@VERSION@ sh
```

Windows: `telark_@VERSION@_windows_amd64.zip` or `telark_@VERSION@_windows_arm64.zip` below. To check a download, see [Verifying downloads](https://github.com/telark/telark/blob/main/docs/CLI.md#verifying-downloads).
EOF

flags=(--draft --title "$tag" --notes-file "$NOTES_FILE")
if is_prerelease "$TELARK_VERSION" "$RELEASE_TYPE"; then flags+=(--prerelease); fi
gh release create "$tag" "${flags[@]}"

# A tag pushed with GITHUB_TOKEN starts nothing; a dispatch does. release_type goes along because
# goreleaser rewrites the draft's pre-release flag.
gh workflow run release-charts.yaml --ref "$tag" -f chart=telark -f release_type="$RELEASE_TYPE"
