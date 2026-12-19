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
imagePullSecrets block from global.imagePullSecrets + app.image.pullSecrets.
Renders nothing when both are empty (public images pull anonymously).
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
{{- range $root.Values.app.image.pullSecrets -}}
{{- $secrets = append $secrets (kindIs "string" . | ternary (dict "name" .) .) -}}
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
{{- range splitList "," .Values.app.auth.passkey.origin -}}
{{- if not (hasPrefix "https://" (trim .)) -}}
{{- $https = false -}}
{{- end -}}
{{- end -}}
{{- $https -}}
{{- end -}}

{{- define "telark.oidcTrustSecretName" -}}
{{- default (printf "%s-oidc-trust-secret" (include "telark.fullname" .)) .Values.app.auth.oidc.existingSecret -}}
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

{{- define "telark.scannerClaimName" -}}
{{- printf "%s-scanner-data" (include "telark.fullname" .) -}}
{{- end -}}

{{/*
Egress `to` outside the cluster for a list of pod and service CIDRs, excepted per family so a redirect reaches no
in-cluster service: {{- include "telark.outsideClusterTo" .Values.services.registry.clusterCIDRs | nindent 8 }}
*/}}
{{- define "telark.outsideClusterTo" -}}
{{- $v4 := list }}
{{- $v6 := list }}
{{- range . }}
{{- if contains ":" . }}{{ $v6 = append $v6 . }}{{ else }}{{ $v4 = append $v4 . }}{{ end }}
{{- end -}}
- ipBlock:
    cidr: 0.0.0.0/0
    {{- with $v4 }}
    except: {{ toJson . }}
    {{- end }}
- ipBlock:
    cidr: ::/0
    {{- with $v6 }}
    except: {{ toJson . }}
    {{- end }}
{{- end -}}
