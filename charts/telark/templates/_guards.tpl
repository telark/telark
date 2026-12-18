{{/*
Settings that install cleanly but leave a release unusable or unsafe fail the
render instead, with the value to set.
*/}}
{{- define "validateSecuritySettings" -}}
{{- $auth := .Values.app.auth -}}
{{- if and .Values.services.auth.enabled (not $auth.bootstrap.admin) -}}
{{- fail "app.auth.bootstrap.admin is empty. The bootstrap admin is the only account that can turn on SSO or self-registration, so auth refuses to start without one. Set your admin email: --set app.auth.bootstrap.admin=test@example.com" -}}
{{- end -}}
{{- if and (or .Values.ingress.enabled .Values.gateway.enabled) (or (not $auth.passkey.id) (not $auth.passkey.origin)) -}}
{{- fail "The dashboard is exposed (ingress or gateway) but app.auth.passkey.id or app.auth.passkey.origin is empty, so passkey ceremonies would trust client-supplied Host and Origin headers. Pin both: --set app.auth.passkey.id=telark.example.com --set app.auth.passkey.origin=https://telark.example.com" -}}
{{- end -}}
{{- range $key := list "nameOverride" "fullnameOverride" "namespaceOverride" -}}
{{- if and (get $.Values.kyverno $key) (include "telark.modeValues" $ | fromYaml).kyverno.enabled -}}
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
{{- $certManager := .Values.app.security.valkeyTLS.certManager -}}
{{- if and $valkey.tls.enabled (not $valkey.tls.existingSecret) -}}
{{- fail "valkey.tls.enabled=true needs valkey.tls.existingSecret: the Secret with the keys tls.crt, tls.key and ca.crt, which you fill or which app.security.valkeyTLS.certManager.enabled=true fills." -}}
{{- end -}}
{{- if and $certManager.enabled (not $valkey.tls.enabled) -}}
{{- fail "app.security.valkeyTLS.certManager.enabled=true issues a certificate nothing serves: also set valkey.tls.enabled=true and valkey.tls.existingSecret." -}}
{{- end -}}
{{- end -}}
