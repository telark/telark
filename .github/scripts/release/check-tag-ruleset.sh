#!/usr/bin/env bash
set -euo pipefail

# A chart signature names its v* tag, so that tag must never move or vanish.
protected=$(gh api "repos/${GITHUB_REPOSITORY}/rulesets?targets=tag" --jq '.[] | select(.enforcement == "active") | .id' |
  while read -r id; do
    gh api "repos/${GITHUB_REPOSITORY}/rulesets/${id}" --jq 'select((.conditions.ref_name.include | index("refs/tags/v*") or index("~ALL")) and ([.rules[].type] | contains(["update", "deletion"]))) | .name'
  done)
if [ -z "$protected" ]; then
  echo "::error::no active tag ruleset blocks moving and deleting refs/tags/v* (docs/PUBLISHING.md, Repository settings)"
  exit 1
fi
echo "Release tags protected by: ${protected}"
