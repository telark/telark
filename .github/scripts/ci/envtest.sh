#!/usr/bin/env bash
set -euo pipefail

# The release test harness refuses any version but its APIServerVersion. The hash is controller-tools' own, from envtest-releases.yaml.
version=1.34.1
sha512=c5e7c237ae18a8c65d0df1214b864ecd19aa9ff4f1383dbd477c202546d778c0f74efe15750ec38f57d8de26ba17cd62f404446cdd3c975399a5d4589de35cdd

archive="$RUNNER_TEMP/envtest.tar.gz"
assets="$RUNNER_TEMP/envtest"
curl -fsSL --retry 3 -o "$archive" \
  "https://github.com/kubernetes-sigs/controller-tools/releases/download/envtest-v$version/envtest-v$version-linux-amd64.tar.gz"
echo "$sha512  $archive" | sha512sum -c -
mkdir -p "$assets"
tar -xzf "$archive" -C "$assets" --strip-components=2
echo "KUBEBUILDER_ASSETS=$assets" >> "$GITHUB_ENV"
