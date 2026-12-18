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

push_and_sign() {
  local dir=$1 name version digest
  name=$(chart_field "$dir" name)
  version=$(chart_field "$dir" version)
  helm package "$dir" --destination .cr-release
  helm push ".cr-release/${name}-${version}.tgz" "$REGISTRY" 2>&1 | tee .cr-release/push.log
  digest=$(awk '/[Dd]igest:/{print $NF}' .cr-release/push.log)
  echo "signing ${repo}/${name}@${digest}"
  # Credentials per call: `cosign login` would store them in plaintext.
  cosign sign --registry-username "$REGISTRY_USER" --registry-password "$REGISTRY_TOKEN" "${repo}/${name}@${digest}"
}

echo "$REGISTRY_TOKEN" | helm registry login ghcr.io -u "$REGISTRY_USER" --password-stdin
mkdir -p .cr-release
check_unpublished

for dir in "${dirs[@]}"; do
  if [ "$dir" != "$CHART_DIR" ]; then
    push_and_sign "$dir"
  elif [ "$BUMP_RUN" = "true" ]; then
    # The run on the tag publishes telark; here only Chart.lock follows a re-pinned telark-crds.
    if [ "$CRDS_REPINNED" = "true" ]; then helm dependency update "$dir"; fi
  else
    helm dependency build "$dir"
    push_and_sign "$dir"
    echo "telark_version=$(chart_field "$dir" version)" >> "$GITHUB_OUTPUT"
  fi
done
