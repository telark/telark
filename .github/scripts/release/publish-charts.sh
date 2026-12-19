#!/usr/bin/env bash
set -euo pipefail

repo="${REGISTRY#oci://}"
read -ra dirs <<< "$CHART_DIRS"

chart_field() { yq e ".$2" "$1/Chart.yaml"; }

# Every chart is checked before the first push, so a refused run publishes nothing.
check_unpublished() {
  local refused=0 dir name version
  for dir in "${dirs[@]}"; do
    name=$(chart_field "$dir" name)
    version=$(chart_field "$dir" version)
    if helm show chart "${REGISTRY}/${name}" --version "$version" >/dev/null 2>&1; then
      echo "::error::${name} ${version} is already published to ${REGISTRY}; refusing to overwrite it"
      refused=1
    fi
    if [ "$GITHUB_REF_TYPE" = "tag" ] && [ "$dir" = "$CHART_DIR" ] && [ "$GITHUB_REF_NAME" != "v${version}" ]; then
      echo "::error::tag ${GITHUB_REF_NAME} doesn't match telark ${version}"
      refused=1
    fi
  done
  return "$refused"
}

publish() {
  local dir=$1 name version digest
  name=$(chart_field "$dir" name)
  version=$(chart_field "$dir" version)
  if [ "$dir" = "$CHART_DIR" ]; then
    helm dependency build "$dir"
    echo "telark_version=${version}" >> "$GITHUB_OUTPUT"
  fi
  helm package "$dir" --destination .cr-release
  helm push ".cr-release/${name}-${version}.tgz" "$REGISTRY" 2>&1 | tee .cr-release/push.log
  digest=$(awk '/[Dd]igest:/{print $NF}' .cr-release/push.log)
  refs+=("${repo}/${name}@${digest}")
  # The attestation's subjects, in sha256sum's format.
  echo "${digest#sha256:}  ${repo}/${name}" >> "$SUBJECTS_FILE"
}

echo "$REGISTRY_TOKEN" | helm registry login ghcr.io -u "$REGISTRY_USER" --password-stdin
mkdir -p .cr-release
check_unpublished

refs=()
for dir in "${dirs[@]}"; do publish "$dir"; done
echo "refs=${refs[*]}" >> "$GITHUB_OUTPUT"
