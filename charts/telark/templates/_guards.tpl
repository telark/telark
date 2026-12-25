{{/*
Settings that install cleanly but leave a release unusable or unsafe fail the
render instead, with the value to set.
*/}}
{{- define "validateSecuritySettings" -}}
{{- $rbac := .Values.features.rbac -}}
{{- $exposed := or .Values.ingress.enabled .Values.gateway.enabled -}}
{{- if and $rbac.enabled .Values.services.auth.enabled (not $rbac.adminEmail) -}}
{{- fail "features.rbac.adminEmail is empty. The bootstrap admin is the only account that can turn on SSO or self-registration, so auth refuses to start without one. Set your admin email: --set features.rbac.adminEmail=test@example.com" -}}
{{- end -}}
{{- if and $exposed (not $rbac.passkey.origin) -}}
{{- fail "The dashboard is exposed (ingress or gateway) but features.rbac.passkey.origin is empty, so the session cookie loses its __Host- prefix. Set it in either mode: --set features.rbac.passkey.origin=https://telark.example.com" -}}
{{- end -}}
{{- if and $exposed $rbac.enabled (not $rbac.passkey.id) -}}
{{- fail "The dashboard is exposed (ingress or gateway) but features.rbac.passkey.id is empty, so passkey ceremonies would trust the client-supplied Host header. Pin it: --set features.rbac.passkey.id=telark.example.com" -}}
{{- end -}}
{{- $bundledKyverno := (include "telark.values" . | fromYaml).kyverno.enabled -}}
{{- if $bundledKyverno -}}
{{- include "telark.refuseSecondKyverno" . -}}
{{- end -}}
{{- range $key := list "nameOverride" "fullnameOverride" "namespaceOverride" -}}
{{- if and (get $.Values.kyverno $key) $bundledKyverno -}}
{{- fail (printf "kyverno.%s is set, but the uninstall hook finds the bundled Kyverno by its default names in the release namespace, so it would leave Kyverno running and its webhooks would come back. Remove it, as in --set kyverno.%s=null." $key $key) -}}
{{- end -}}
{{- end -}}
{{- $valkey := .Values.valkey -}}
{{- if or (not $valkey.auth.enabled) (not $valkey.auth.usersExistingSecret) $valkey.auth.aclConfig -}}
{{- fail "Valkey must require a password per user, kept in a Secret: keep valkey.auth.enabled=true and valkey.auth.aclConfig empty, and leave valkey.auth.usersExistingSecret at its default (the chart-generated <release>-valkey-users) or name a Secret you manage (one key per user of valkey.auth.aclUsers)." -}}
{{- end -}}
{{- range $user, $acl := $valkey.auth.aclUsers -}}
{{- if or $acl.password $acl.passwordKey -}}
{{- fail (printf "valkey.auth.aclUsers.%s sets password or passwordKey: every password comes from valkey.auth.usersExistingSecret, under the key named like its user." $user) -}}
{{- end -}}
{{- end -}}
{{- range $name, $service := .Values.services -}}
{{- if and $service.enabled (dig "useRedis" true $service) (not (hasKey $valkey.auth.aclUsers $name)) -}}
{{- fail (printf "services.%s uses Valkey but has no user: add valkey.auth.aclUsers.%s with the permissions for the keys it owns, or set services.%s.useRedis=false." $name $name $name) -}}
{{- end -}}
{{- end -}}
{{- $exporter := (include "telark.values" . | fromYaml).services.exporter -}}
{{- $autoscaling := mergeOverwrite (deepCopy (.Values.app.serviceDefaults.autoscaling | default dict)) ($exporter.autoscaling | default dict) -}}
{{- if and .Values.features.releases.enabled $exporter.enabled (or (gt (int $exporter.replicas) 1) $autoscaling.enabled) -}}
{{- fail "features.releases.enabled=true writes one ledger, so the exporter must stay at one replica: set services.exporter.replicas=1 and services.exporter.autoscaling.enabled=false, or turn releases off with --set features.releases.enabled=false." -}}
{{- end -}}
{{- if and (eq (include "telark.auditIngestEnabled" .) "true") (not .Values.features.releases.audit.ingest.tls.secretName) -}}
{{- fail "features.releases.audit.ingest.enabled=true needs features.releases.audit.ingest.tls.secretName: the Secret with the keys tls.crt, tls.key and ca.crt that the audit listener serves." -}}
{{- end -}}
{{- if eq (include "telark.auditIngestEnabled" .) "true" -}}
{{- if eq (include "telark.auditTokenSecretName" (dict "root" . "key" "webhook")) (include "telark.auditTokenSecretName" (dict "root" . "key" "import")) -}}
{{- fail "features.releases.audit.ingest.webhookToken.existingSecret and importToken.existingSecret name the same Secret: the audit listener refuses to start with one token for both." -}}
{{- end -}}
{{- end -}}
{{- $certManager := .Values.app.security.valkeyTLS.certManager -}}
{{- if and $valkey.tls.enabled (not $valkey.tls.existingSecret) -}}
{{- fail "valkey.tls.enabled=true needs valkey.tls.existingSecret: the Secret with the keys tls.crt, tls.key and ca.crt, which you fill or which app.security.valkeyTLS.certManager.enabled=true fills." -}}
{{- end -}}
{{- if and $certManager.enabled (not $valkey.tls.enabled) -}}
{{- fail "app.security.valkeyTLS.certManager.enabled=true issues a certificate nothing serves: also set valkey.tls.enabled=true and valkey.tls.existingSecret." -}}
{{- end -}}
{{- end -}}

{{/*
Two Kyvernos overwrite each other's webhooks. A webhook whose Service is gone is a leftover, not a running Kyverno.
Without a cluster, lookup finds nothing and the render passes.
*/}}
{{- define "telark.refuseSecondKyverno" -}}
{{- $own := (lookup "apps/v1" "Deployment" .Release.Namespace "kyverno-admission-controller" | default dict) | dig "metadata" "annotations" dict -}}
{{- if not (and (eq (get $own "meta.helm.sh/release-name") .Release.Name) (eq (get $own "meta.helm.sh/release-namespace") .Release.Namespace)) -}}
{{- range (lookup "admissionregistration.k8s.io/v1" "ValidatingWebhookConfiguration" "" "").items -}}
{{- if eq (dig "metadata" "labels" "webhook.kyverno.io/managed-by" "" .) "kyverno" -}}
{{- range .webhooks -}}
{{- $service := .clientConfig.service | default dict -}}
{{- if and $service (lookup "v1" "Service" $service.namespace $service.name) -}}
{{- fail (printf "Kyverno already runs in namespace %s, and the bundled one would overwrite its webhooks. To let protection plans use the Kyverno that runs: --set kyverno.enabled=false" $service.namespace) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- end -}}
