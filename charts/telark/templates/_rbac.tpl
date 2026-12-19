{{/*
A service's ClusterRole or Role (kind) and the binding to its ServiceAccount.
*/}}
{{- define "serviceRole" -}}
{{- $root := .root -}}
{{- $serviceConfig := index $root.Values.services .service -}}
{{- $namespaced := eq .kind "Role" -}}
{{- $name := printf "%s-%s-%s" (include "telark.fullname" $root) $serviceConfig.name (ternary "role" "cluster-role" $namespaced) -}}
apiVersion: rbac.authorization.k8s.io/v1
kind: {{ .kind }}
metadata:
  name: {{ $name }}
  {{- if $namespaced }}
  namespace: {{ $root.Values.app.namespace }}
  {{- end }}
  labels:
    {{- include "telark.labels" $root | nindent 4 }}
    app.kubernetes.io/component: {{ $serviceConfig.name }}
rules:
{{- range .rules }}
  - apiGroups: {{ .apiGroups | toJson }}
    resources: {{ .resources | toJson }}
    {{- with .resourceNames }}
    resourceNames: {{ . | toJson }}
    {{- end }}
    verbs: {{ .verbs | toJson }}
{{- end }}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: {{ .kind }}Binding
metadata:
  name: {{ $name }}-binding
  {{- if $namespaced }}
  namespace: {{ $root.Values.app.namespace }}
  {{- end }}
  labels:
    {{- include "telark.labels" $root | nindent 4 }}
    app.kubernetes.io/component: {{ $serviceConfig.name }}
subjects:
  - kind: ServiceAccount
    name: {{ include "telark.serviceAccountName" (dict "root" $root "serviceConfig" $serviceConfig) }}
    namespace: {{ $root.Values.app.namespace }}
roleRef:
  kind: {{ .kind }}
  name: {{ $name }}
  apiGroup: rbac.authorization.k8s.io
{{- end -}}
