#!/usr/bin/env bash
set -euo pipefail

mkdir -p /tmp/kubeconform-cache
# The full render turns on the optional components the defaults leave off, so their templates validate too.
optional=(--set kyverno.enabled=true --set metrics-server.enabled=true --set ollama.enabled=true
  --set services.analyzer.enabled=true --set services.registry.enabled=true --set services.scanner.enabled=true
  --set 'services.registry.apiServerEndpoints={192.0.2.1:6443,[2001:db8::1]:6443}' --set 'app.security.networkPolicy.privateRegistryCIDRs={10.20.0.0/16}')
# shellcheck disable=SC2086 # K8S_VERSIONS is a deliberately space-separated list
for mode in default full; do
  rendered="/tmp/rendered-$mode.yaml"
  extra=()
  if [[ "$mode" == full ]]; then
    extra=("${optional[@]}")
  fi
  # Placeholder admin: the chart refuses to render without one.
  helm template t "$CHART_PATH" \
    --set app.auth.bootstrap.admin=test@example.com \
    "${extra[@]}" \
    --set app.persistence.storageClass="$STORAGE_CLASS" > "$rendered"

  for version in $K8S_VERSIONS; do
    echo "== kubeconform $mode · k8s $version =="
    kubeconform -strict -summary -ignore-missing-schemas \
      -kubernetes-version "$version" \
      -cache /tmp/kubeconform-cache \
      -schema-location default \
      -schema-location 'https://raw.githubusercontent.com/datreeio/CRDs-catalog/main/{{.Group}}/{{.ResourceKind}}_{{.ResourceAPIVersion}}.json' \
      < "$rendered"
  done
done
