{{/*
Resolve the effective values tree.

The exporter's update strategy follows its replica count: >1 replica →
RollingUpdate on shared ReadWriteMany volumes (telark.exporterStorage), else
Recreate. A disruption budget on one replica would block every node drain.
Callers: {{- $values := include "telark.values" $ | fromYaml -}}
*/}}
{{- define "telark.values" -}}
{{- $v := deepCopy .Values -}}
{{- $exporter := $v.services.exporter -}}
{{- $replicas := $exporter.replicas | default $v.app.serviceDefaults.replicas | default 1 | int -}}
{{- $_ := set $exporter "replicas" $replicas -}}
{{- $_ := set $exporter "strategy" (ternary "RollingUpdate" "Recreate" (gt $replicas 1)) -}}
{{- if le $replicas 1 }}{{ $_ := set $exporter "pdb" (dict "enabled" false) }}{{ end -}}
{{- toYaml $v -}}
{{- end -}}
