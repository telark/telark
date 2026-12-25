#!/usr/bin/env bash
set -euo pipefail

# Signed here, not in release-cli.yaml, so the bundle keeps the identity the chart's signature has.
cd "$RUNNER_TEMP"
gh release download "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" --pattern checksums.txt --clobber
cosign sign-blob --bundle checksums.txt.sigstore.json checksums.txt --yes
gh release upload "$GITHUB_REF_NAME" --repo "$GITHUB_REPOSITORY" checksums.txt.sigstore.json --clobber
