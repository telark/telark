{{/*
Exporter replicas share the volume, so more than one needs a class that serves
ReadWriteMany; the cluster default is block storage on every managed provider and such a
claim never binds. A class the cluster lacks fails here too instead of leaving a claim
Pending (only with cluster access: helm template cannot look it up).
*/}}
{{- define "validateExporterStorage" -}}
{{- $values := .values -}}
{{- $exporter := $values.services.exporter | default dict -}}
{{- $persistence := $values.app.persistence | default dict -}}
{{- if and $exporter.enabled $persistence.enabled -}}
{{- $replicas := $exporter.replicas | default 1 | int -}}
{{- $class := $persistence.storageClass | default "" -}}
{{- if and (gt $replicas 1) (not $class) -}}
{{- fail (printf "services.exporter.replicas=%d share the exporter's volume, so they need a ReadWriteMany class: set app.persistence.storageClass to one (for example efs-sc on EKS), or keep one replica." $replicas) -}}
{{- end -}}
{{- if and $class (ne $class "-") (lookup "v1" "Namespace" "" "kube-system") (not (lookup "storage.k8s.io/v1" "StorageClass" "" $class)) -}}
{{- fail (printf "app.persistence.storageClass=%q does not exist in this cluster (kubectl get storageclass lists them)." $class) -}}
{{- end -}}
{{- end -}}
{{- end -}}

{{/*
Kubernetes never shrinks a claim, so a smaller Valkey or model volume would fail the upgrade after other
objects changed; stop before that.
*/}}
{{- define "validateSubchartVolumes" -}}
{{- $models := .Values.ollama.persistentVolume -}}
{{- $claims := dict -}}
{{- if and (include "telark.modeValues" . | fromYaml).ollama.enabled $models.enabled (not $models.existingClaim) -}}
{{- $_ := set $claims (printf "%s-ollama" .Release.Name) (dict "size" $models.size "key" "ollama.persistentVolume.size") -}}
{{- end -}}
{{- $keys := .Values.valkey.persistence -}}
{{- if and $keys.enabled (not $keys.existingClaim) -}}
{{- $_ := set $claims (printf "%s-valkey" .Release.Name) (dict "size" $keys.size "key" "valkey.persistence.size") -}}
{{- end -}}
{{- range $claim, $wanted := $claims -}}
{{- with (lookup "v1" "PersistentVolumeClaim" $.Release.Namespace $claim) -}}
{{- $live := .spec.resources.requests.storage -}}
{{- if gt (include "telark.quantityBytes" $live | float64) (include "telark.quantityBytes" (toString $wanted.size) | float64) -}}
{{- fail (printf "Kubernetes never shrinks a claim: %s has %s and the chart asks for %s. Keep its size on every upgrade: --set %s=%s" $claim $live $wanted.size $wanted.key $live) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
