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
{{- $failOpen := toString (dig "kyverno" "failOpen" "" .Values.app) -}}
{{- $ignore := toString .Values.kyverno.features.forceFailurePolicyIgnore.enabled -}}
{{- if and (include "telark.modeValues" . | fromYaml).kyverno.enabled $failOpen (ne $failOpen $ignore) -}}
{{- fail (printf "app.kyverno.failOpen=%s but kyverno.features.forceFailurePolicyIgnore.enabled=%s, which is the one Kyverno reads. Drop the deprecated app.kyverno.failOpen, or set it to the same value." $failOpen $ignore) -}}
{{- end -}}
{{- range $key := list "nameOverride" "fullnameOverride" "namespaceOverride" -}}
{{- if and (include "telark.holdsValue" (get $.Values.kyverno $key)) (include "telark.modeValues" $ | fromYaml).kyverno.enabled -}}
{{- fail (printf "kyverno.%s is set, but the uninstall hook finds the bundled Kyverno by its default names in the release namespace, so it would leave Kyverno running and its webhooks would come back. Remove it, as in --set kyverno.%s=null." $key $key) -}}
{{- end -}}
{{- end -}}
{{- $oldRedis := list -}}
{{- range $key, $value := .Values.redis | default dict -}}
{{- if include "telark.holdsValue" $value -}}
{{- $oldRedis = append $oldRedis (printf "redis.%s" $key) -}}
{{- end -}}
{{- end -}}
{{- if $oldRedis -}}
{{- fail (printf "%s: keys of the Bitnami Redis chart, which Valkey replaces, so they would be ignored. Move each value to its new key (valkey.persistence.size for redis.master.persistence.size, valkey.resources for redis.master.resources, valkey.auth.usersExistingSecret for redis.auth.existingSecret, the rest in the key map of the 0.3.0 upgrade notes in docs/INSTALL.md), then drop each old key the release stores, as in --set %s=null. telark upgrade moves the keys that have a direct new home." (join ", " $oldRedis) (first $oldRedis)) -}}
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
{{- /* Valkey cannot read Redis' files, so an upgrade that still finds the Bitnami StatefulSet needs the copy first. */ -}}
{{- $redis := lookup "apps/v1" "StatefulSet" .Release.Namespace (printf "%s-redis-master" .Release.Name) -}}
{{- if and $redis (not .Values.app.upgrade.startValkeyEmpty) -}}
{{- $claim := lookup "v1" "PersistentVolumeClaim" .Release.Namespace (printf "%s-valkey" .Release.Name) -}}
{{- if ne (dig "metadata" "annotations" "telark.io/redis-copied-from" "" $claim) $redis.metadata.uid -}}
{{- fail (printf "This release still runs Bitnami Redis (StatefulSet %s-redis-master), and Valkey starts on a new, empty volume: the analyzer's insights, notifications, pending invites, enrollment links and queued webhooks would be lost. Run telark upgrade, which copies the keys first, or apply the copy Job of the 0.3.0 upgrade notes in docs/INSTALL.md and upgrade again. To start empty instead: --set app.upgrade.startValkeyEmpty=true" .Release.Name) -}}
{{- end -}}
{{- end -}}
{{- /* The keys the official NATS chart and telark read: any other key under nats (Bitnami's) would be ignored. */ -}}
{{- $natsKeys := dict
  "nats" (list "enabled" "existingSecrets" "global" "nameOverride" "fullnameOverride" "namespaceOverride" "tlsCA" "config" "container" "reloader" "promExporter" "service" "statefulSet" "podTemplate" "headlessService" "configMap" "podDisruptionBudget" "serviceAccount" "natsBox" "extraResources")
  "nats.service" (list "enabled" "ports" "merge" "patch" "name")
  "nats.service.ports" (list "nats" "leafnodes" "websocket" "mqtt" "cluster" "gateway" "monitor" "profiling")
  "nats.serviceAccount" (list "enabled" "merge" "patch" "name") -}}
{{- $unread := list -}}
{{- range $path, $known := $natsKeys -}}
{{- $block := $.Values -}}
{{- range splitList "." $path -}}
{{- $block = index ($block | default dict) . -}}
{{- end -}}
{{- range $key, $value := $block | default dict -}}
{{- if and (not (has $key $known)) (include "telark.holdsValue" $value) -}}
{{- $unread = append $unread (printf "%s.%s" $path $key) -}}
{{- end -}}
{{- end -}}
{{- end -}}
{{- if $unread -}}
{{- fail (printf "%s: keys of the Bitnami NATS chart, which the official NATS chart replaces, so they would be ignored. Move each value to its new key (nats.config.jetstream.fileStore.pvc.size for nats.persistence.size, nats.container.image for nats.image, the rest in the key map of the 0.3.0 upgrade notes in docs/INSTALL.md), then drop each old key the release stores, as in --set %s=null. telark upgrade moves the keys that have a direct new home." (join ", " $unread) (first $unread)) -}}
{{- end -}}
{{- end -}}

{{/*
"true" when a value holds more than nulls and empty strings, lists or maps: a null drops a key, and Helm keeps the null
where no default exists.
*/}}
{{- define "telark.holdsValue" -}}
{{- if kindIs "map" . -}}
{{- range $value := . }}{{ include "telark.holdsValue" $value }}{{ end -}}
{{- else if or (kindIs "bool" .) (not (empty .)) -}}
true
{{- end -}}
{{- end -}}
