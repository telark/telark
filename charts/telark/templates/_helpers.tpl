{{/*
Base name. app.name is the single source of truth for the app identity.
*/}}
{{- define "telark.name" -}}
{{- .Values.app.name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Resource-name prefix for every rendered object. Stable and release-independent by
design: services address each other by these names, so it must not vary with the
release name.
*/}}
{{- define "telark.fullname" -}}
{{- .Values.app.name | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
Chart name and version, for the helm.sh/chart label.
*/}}
{{- define "telark.chart" -}}
{{- printf "%s-%s" .Chart.Name .Chart.Version | replace "+" "_" | trunc 63 | trimSuffix "-" -}}
{{- end -}}

{{/*
The release whose docs the exporter links to. Services keep their own versions, and only the chart's has a git tag: an
exporter with a release tag gets that one, any other keeps its tag (without the digest) and links to no release.
*/}}
{{- define "telark.exporterRelease" -}}
{{- $tag := .Values.services.exporter.version | toString | splitList "@" | first -}}
{{- ternary .Chart.AppVersion $tag (regexMatch "^[0-9]+[.][0-9]+[.][0-9]+$" $tag) -}}
{{- end -}}

{{/*
Recommended labels applied to every telark resource. Call with the ROOT context:
  {{- include "telark.labels" $root | nindent 4 }}
Per-resource component labels (app.kubernetes.io/component) are added at the call
site, since they vary per service.
*/}}
{{- define "telark.labels" -}}
helm.sh/chart: {{ include "telark.chart" . }}
{{ include "telark.selectorLabels" (dict "root" .) }}
app.kubernetes.io/part-of: {{ include "telark.name" . }}
app.kubernetes.io/managed-by: {{ .Release.Service }}
{{- with .Chart.AppVersion }}
app.kubernetes.io/version: {{ . | quote }}
{{- end }}
{{- end -}}

{{/*
Selector labels — the immutable subset. Call with a dict:
  {{- include "telark.selectorLabels" (dict "root" $root "component" $name) | nindent 6 }}
Omit "component" for the common (non-selector) label block.
*/}}
{{- define "telark.selectorLabels" -}}
app.kubernetes.io/name: {{ include "telark.name" .root }}
app.kubernetes.io/instance: {{ .root.Release.Name }}
{{- with .component }}
app.kubernetes.io/component: {{ . }}
{{- end }}
{{- end -}}

{{/*
ServiceAccount name for a service, <fullname>-<serviceName>-sa. Call with dict:
  {{- include "telark.serviceAccountName" (dict "root" $root "serviceConfig" $svc) }}
*/}}
{{- define "telark.serviceAccountName" -}}
{{- printf "%s-%s-sa" (include "telark.fullname" .root) .serviceConfig.name -}}
{{- end -}}

{{/*
The ServiceAccount whose short-lived tokens discovery sends to kubelets: it may only get nodes/stats and
nodes/metrics. Call with the root context.
*/}}
{{- define "telark.kubeletReaderAccount" -}}
{{- printf "%s-kubelet-reader-sa" (include "telark.fullname" .) -}}
{{- end -}}

{{/*
Name of the exporter's PVC (telark.exporterStorage decides it). Single source for the volume's
claimName and the *_PVC_NAME envs. Call with the root context.
*/}}
{{- define "telark.exporterPvcName" -}}
{{- (include "telark.exporterStorage" . | fromYaml).name -}}
{{- end -}}

{{/*
imagePullSecrets block from global.imagePullSecrets.
Renders nothing when it is empty (public images pull anonymously).
  {{- include "telark.imagePullSecrets" $root | nindent 6 }}
*/}}
{{- define "telark.imagePullSecrets" -}}
{{- $root := . -}}
{{- $secrets := list -}}
{{- with $root.Values.global -}}
{{- range .imagePullSecrets -}}
{{- $secrets = append $secrets (kindIs "string" . | ternary (dict "name" .) .) -}}
{{- end -}}
{{- end -}}
{{- if $secrets -}}
imagePullSecrets:
{{- range $secrets }}
  - name: {{ .name }}
{{- end }}
{{- end -}}
{{- end -}}

{{/*
Secret (key "key") holding a signing key: app.security.signingKeys.<key> when set,
otherwise the chart-generated one. Call with dict "root" and "key".
*/}}
{{- define "telark.signingKeySecretName" -}}
{{- default (printf "%s-%s-signing-key" (include "telark.fullname" .root) .key) (dig "security" "signingKeys" .key "" .root.Values.app) -}}
{{- end -}}

{{/*
The callers a receiver takes ServiceAccount tokens from, as "<service>=<ServiceAccount>" pairs.
Call with dict "root" and "services". A disabled service is left out, so an account created under its name gets nothing.
*/}}
{{- define "telark.serviceCallers" -}}
{{- $root := .root -}}
{{- $callers := list -}}
{{- range .services -}}
{{- $config := index $root.Values.services . -}}
{{- if $config.enabled -}}
{{- $callers = append $callers (printf "%s=%s" . (include "telark.serviceAccountName" (dict "root" $root "serviceConfig" $config))) -}}
{{- end -}}
{{- end -}}
{{- join "," $callers -}}
{{- end -}}

{{/* "true" only when every passkey origin is https: the session cookie then takes the __Host- prefix. */}}
{{- define "telark.sessionCookieHostPrefix" -}}
{{- $https := true -}}
{{- range splitList "," .Values.features.rbac.passkey.origin -}}
{{- if not (hasPrefix "https://" (trim .)) -}}
{{- $https = false -}}
{{- end -}}
{{- end -}}
{{- $https -}}
{{- end -}}

{{- define "telark.oidcTrustSecretName" -}}
{{- default (printf "%s-oidc-trust-secret" (include "telark.fullname" .)) .Values.features.rbac.oidc.existingSecret -}}
{{- end -}}

{{- define "telark.adminCredentialSecretName" -}}
{{- printf "%s-admin-credential" (include "telark.name" .) -}}
{{- end -}}

{{- define "telark.initialAdminSecretName" -}}
{{- printf "%s-initial-admin-secret" (include "telark.name" .) -}}
{{- end -}}

{{- define "telark.webhooksSecretName" -}}
{{- default (printf "%s-webhooks" .Values.app.name) .Values.app.webhooks.existingSecret -}}
{{- end -}}

{{/* Constant, not derived from app.name: the Go services hardcode it. */}}
{{- define "telark.apiGroup" -}}
telark.io
{{- end -}}

{{/* Secret with one password per Valkey user; the valkey subchart (auth.usersExistingSecret) and every client read the same one. */}}
{{- define "telark.valkeyUsersSecretName" -}}
{{- tpl .Values.valkey.auth.usersExistingSecret . -}}
{{- end -}}

{{/* The Secret of a release key, "value" or "fingerprint". Call with dict "root" and "key". */}}
{{- define "telark.releaseKeySecretName" -}}
{{- default (printf "%s-release-%s-key" (include "telark.fullname" .root) .key) (index .root.Values.features.releases.keys .key).existingSecret -}}
{{- end -}}

{{/* The same, empty for a Secret Telark must not write: your own, or with releases off. */}}
{{- define "telark.ownReleaseKeySecretName" -}}
{{- if and .root.Values.features.releases.enabled (not (index .root.Values.features.releases.keys .key).existingSecret) -}}
{{- include "telark.releaseKeySecretName" . -}}
{{- end -}}
{{- end -}}

{{/* The release keys a service mounts, as JSON: the exporter needs no hashing key. Call with dict "root" and "service". */}}
{{- define "telark.releaseKeysOf" -}}
{{- $keys := dict "discovery" (list "value" "fingerprint") "exporter" (list "value") -}}
{{- ternary (get $keys .service | default list) list .root.Values.features.releases.enabled | toJson -}}
{{- end -}}

{{- define "telark.auditIngestEnabled" -}}
{{- and .Values.features.releases.enabled .Values.features.releases.audit.ingest.enabled -}}
{{- end -}}

{{/* The Secret of an audit listener token, "webhook" or "import". Call with dict "root" and "key". */}}
{{- define "telark.auditTokenSecretName" -}}
{{- $own := index .root.Values.features.releases.audit.ingest (printf "%sToken" .key) -}}
{{- default (printf "%s-audit-%s-token" (include "telark.fullname" .root) .key) $own.existingSecret -}}
{{- end -}}

{{- define "telark.scannerClaimName" -}}
{{- printf "%s-scanner-data" (include "telark.fullname" .) -}}
{{- end -}}

{{/*
Egress `to` the internet minus every private, shared, link-local, loopback, multicast, reserved and tunnel range. Pods
or nodes on other addresses (EKS IPv6 pods, public pod CIDRs) stay reachable.
*/}}
{{- define "telark.outsideClusterTo" -}}
- ipBlock:
    cidr: 0.0.0.0/0
    except: ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16", "127.0.0.0/8", "0.0.0.0/8", "168.63.129.16/32", "198.18.0.0/15", "192.0.0.0/24", "224.0.0.0/3"]
- ipBlock:
    cidr: ::/0
    except: ["fc00::/7", "fe80::/10", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "fec0::/10", "2001::/32", "ff00::/8"]
{{- end -}}

{{/* Private registry ranges for the scanner and registry reader; a wider one would void outsideClusterTo's excepts. */}}
{{- define "telark.privateRegistryTo" -}}
{{- range . }}
{{- if lt (last (splitList "/" .) | atoi) (ternary 32 8 (contains ":" .)) }}
{{- fail (printf "app.security.networkPolicy.privateRegistryCIDRs: %s is wider than /8 (IPv4) or /32 (IPv6): list the registries' own ranges" .) }}
{{- end }}
- ipBlock:
    cidr: {{ . }}
{{- end }}
{{- end -}}

{{/*
The registry reader's egress rules to the API server's endpoints (it reads one Secret): those addresses are usually
private, so outsideClusterTo blocks them. The lookup re-reads them on each upgrade.
*/}}
{{- define "telark.apiServerEgress" -}}
{{- $endpoints := .Values.services.registry.apiServerEndpoints }}
{{- if not $endpoints }}
{{- $slice := lookup "discovery.k8s.io/v1" "EndpointSlice" "default" "kubernetes" }}
{{- range $slice.endpoints }}
{{- range .addresses }}
{{- $address := ternary (printf "[%s]" .) . (contains ":" .) }}
{{- range $slice.ports }}
{{- $endpoints = append $endpoints (printf "%s:%v" $address .port) }}
{{- end }}
{{- end }}
{{- end }}
{{- end }}
{{- if not $endpoints }}
{{- fail "services.registry: no API server address found (the kubernetes EndpointSlice in default, unreadable without a cluster): set services.registry.apiServerEndpoints to its address:port pairs, as listed by kubectl get endpointslice kubernetes -n default" }}
{{- end }}
{{- range $endpoints }}
{{- $parts := splitList ":" . }}
{{- $address := initial $parts | join ":" | trimPrefix "[" | trimSuffix "]" }}
{{- $port := last $parts | atoi }}
{{- if or (lt $port 1) (gt $port 65535) }}
{{- fail (printf "services.registry: API server endpoint %s has no port between 1 and 65535" .) }}
{{- end }}
- to:
    - ipBlock:
        cidr: {{ $address }}/{{ ternary 128 32 (contains ":" $address) }}
  ports:
    - port: {{ $port }}
      protocol: TCP
{{- end }}
{{- end -}}

{{/* The bundled Kyverno's kyverno.fullname, and the Services its webhooks point to, by its chart's default names. */}}
{{- define "telark.kyvernoFullname" -}}
{{- ternary .Release.Name (printf "%s-kyverno" .Release.Name) (contains "kyverno" .Release.Name) | trunc 63 | trimSuffix "-" -}}
{{- end -}}
{{- define "telark.kyvernoServices" -}}
- {{ printf "%s-svc" (include "telark.kyvernoFullname" .) | trunc 63 | trimSuffix "-" }}
- kyverno-cleanup-controller
{{- end -}}

{{/*
"true" in an upgrade that finds webhooks of this release's bundled Kyverno: they carry its label, which any other
Kyverno drops when it takes them over, and point to its Service here, which this release owns or which is gone.
*/}}
{{- define "telark.kyvernoLeftWebhooks" -}}
{{- $left := false -}}
{{- if .Release.IsUpgrade -}}
{{- range $kind := list "ValidatingWebhookConfiguration" "MutatingWebhookConfiguration" -}}
{{- range (lookup "admissionregistration.k8s.io/v1" $kind "" "").items -}}
{{- if eq (dig "metadata" "labels" "telark.io/bundled-kyverno" "" .) "true" -}}
{{- range .webhooks -}}
{{- $service := .clientConfig.service | default dict -}}
{{- if and (eq (get $service "namespace") $.Release.Namespace) (has (get $service "name") (include "telark.kyvernoServices" $ | fromYamlArray)) -}}
{{- $found := lookup "v1" "Service" $service.namespace $service.name -}}
{{- $by := $found | default dict | dig "metadata" "annotations" dict -}}
{{- if or (not $found) (and (eq (get $by "meta.helm.sh/release-name") $.Release.Name) (eq (get $by "meta.helm.sh/release-namespace") $.Release.Namespace)) -}}
{{- $left = true -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- $left -}}
{{- end -}}
