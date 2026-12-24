# telark

![Version: 0.3.0](https://img.shields.io/badge/Version-0.3.0-informational?style=flat-square) ![Type: application](https://img.shields.io/badge/Type-application-informational?style=flat-square) ![AppVersion: 0.3.0](https://img.shields.io/badge/AppVersion-0.3.0-informational?style=flat-square)

Change freezes for Kubernetes applications. Record every change in the window you set, or block it at admission with Kyverno.

**Homepage:** <https://telark.io>

## Maintainers

| Name | Email | Url |
| ---- | ------ | --- |
| telark | <contact@telark.io> | <https://github.com/telark> |

## Source Code

* <https://github.com/telark/telark>

## Requirements

Kubernetes: `>=1.34.0-0`

| Repository | Name | Version |
|------------|------|---------|
| https://helm.otwld.com/ | ollama | 1.96.0 |
| https://kubernetes-sigs.github.io/metrics-server/ | metrics-server | 3.12.2 |
| https://kyverno.github.io/kyverno/ | kyverno | 3.10.0 |
| https://valkey.io/valkey-helm/ | valkey | 1.0.0 |
| oci://ghcr.io/telark/charts | telark-crds | 0.2.0 |

## Values

| Key | Type | Default | Description |
|-----|------|---------|-------------|
| app.image.kubectl | string | `"registry.k8s.io/kubectl:v1.37.1@sha256:b7cab618e281b1ee7484e7b706a96e2135fbb6e072c2a573a7dab4e87d7f2385"` |  |
| app.image.pullPolicy | string | `"Always"` |  |
| app.image.registry | string | `"ghcr.io/telark"` |  |
| app.name | string | `"telark"` |  |
| app.namespace | string | `"telark"` |  |
| app.ollama.autoPull | bool | `true` |  |
| app.ollama.runtimeUrl | string | `""` |  |
| app.persistence.enabled | bool | `true` |  |
| app.persistence.size | string | `"512Mi"` |  |
| app.persistence.storageClass | string | `""` |  |
| app.security.exec.allowedUsers | list | `[]` |  |
| app.security.networkPolicy.enabled | bool | `true` |  |
| app.security.networkPolicy.privateRegistryCIDRs | list | `[]` | Private registry and mirror ranges (at most /8 IPv4, /32 IPv6) the scanner and registry reader reach on their egressPorts. |
| app.security.signingKeys.auth | string | `""` |  |
| app.security.signingKeys.events | string | `""` |  |
| app.security.signingKeys.scanner | string | `""` |  |
| app.security.valkeyTLS.certManager.duration | string | `"2160h"` |  |
| app.security.valkeyTLS.certManager.enabled | bool | `false` |  |
| app.security.valkeyTLS.certManager.issuerRef | object | `{}` |  |
| app.security.valkeyTLS.certManager.renewBefore | string | `"720h"` |  |
| app.selfMonitoring.enabled | bool | `false` |  |
| app.serviceDefaults.affinity | object | `{}` |  |
| app.serviceDefaults.autoscaling.enabled | bool | `false` |  |
| app.serviceDefaults.autoscaling.maxReplicas | int | `3` |  |
| app.serviceDefaults.autoscaling.minReplicas | int | `1` |  |
| app.serviceDefaults.autoscaling.targetCPUUtilizationPercentage | int | `80` |  |
| app.serviceDefaults.nodeSelector | object | `{}` |  |
| app.serviceDefaults.port | int | `8080` |  |
| app.serviceDefaults.replicas | int | `1` |  |
| app.serviceDefaults.serviceType | string | `"ClusterIP"` |  |
| app.serviceDefaults.terminationGracePeriodSec | int | `60` |  |
| app.serviceDefaults.tolerations | list | `[]` |  |
| app.shared.containerSecurityContext.allowPrivilegeEscalation | bool | `false` |  |
| app.shared.containerSecurityContext.capabilities.drop[0] | string | `"ALL"` |  |
| app.shared.containerSecurityContext.enabled | bool | `true` |  |
| app.shared.containerSecurityContext.readOnlyRootFilesystem | bool | `true` |  |
| app.shared.containerSecurityContext.runAsGroup | int | `1001` |  |
| app.shared.containerSecurityContext.runAsUser | int | `1001` |  |
| app.shared.containerSecurityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| app.shared.healthCheck.livenessProbe.failureThreshold | int | `3` |  |
| app.shared.healthCheck.livenessProbe.initialDelaySeconds | int | `15` |  |
| app.shared.healthCheck.livenessProbe.path | string | `"/api/v1/status/live"` |  |
| app.shared.healthCheck.livenessProbe.periodSeconds | int | `15` |  |
| app.shared.healthCheck.livenessProbe.timeoutSeconds | int | `15` |  |
| app.shared.healthCheck.port | string | `"http"` |  |
| app.shared.healthCheck.readinessProbe.failureThreshold | int | `3` |  |
| app.shared.healthCheck.readinessProbe.initialDelaySeconds | int | `5` |  |
| app.shared.healthCheck.readinessProbe.path | string | `"/api/v1/status/ready"` |  |
| app.shared.healthCheck.readinessProbe.periodSeconds | int | `5` |  |
| app.shared.healthCheck.readinessProbe.timeoutSeconds | int | `15` |  |
| app.shared.healthCheck.startupProbe.failureThreshold | int | `60` |  |
| app.shared.healthCheck.startupProbe.path | string | `"/api/v1/status/live"` |  |
| app.shared.healthCheck.startupProbe.periodSeconds | int | `5` |  |
| app.shared.healthCheck.startupProbe.timeoutSeconds | int | `5` |  |
| app.shared.podSecurityContext.enabled | bool | `true` |  |
| app.shared.podSecurityContext.fsGroup | int | `1001` |  |
| app.shared.podSecurityContext.runAsGroup | int | `1001` |  |
| app.shared.podSecurityContext.runAsUser | int | `1001` |  |
| app.shared.podSecurityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| app.shared.redis.REDIS_HOST | string | `"{{ .Release.Name }}-valkey"` |  |
| app.shared.redis.REDIS_PORT | string | `"6379"` |  |
| app.shared.resources.limits.cpu | string | `"500m"` |  |
| app.shared.resources.limits.ephemeral-storage | string | `"2Gi"` |  |
| app.shared.resources.limits.memory | string | `"256Mi"` |  |
| app.shared.resources.requests.cpu | string | `"25m"` |  |
| app.shared.resources.requests.ephemeral-storage | string | `"20Mi"` |  |
| app.shared.resources.requests.memory | string | `"64Mi"` |  |
| app.webhooks.existingSecret | string | `""` |  |
| app.webhooks.targets | list | `[]` |  |
| crds.enabled | bool | `true` |  |
| crds.guard.enabled | bool | `true` |  |
| crds.guard.enforce | bool | `true` |  |
| crds.guard.extraAllowedUsers | list | `[]` |  |
| features.protectionPlans.enabled | bool | `false` |  |
| features.rbac.adminEmail | string | `""` |  |
| features.rbac.deviceBoundOnly | bool | `false` |  |
| features.rbac.enabled | bool | `false` |  |
| features.rbac.enrollSubjects | list | `[]` |  |
| features.rbac.enrollWaitHours | int | `24` |  |
| features.rbac.oidc.existingSecret | string | `""` |  |
| features.rbac.passkey.id | string | `""` |  |
| features.rbac.passkey.name | string | `"Dashboard App"` |  |
| features.rbac.passkey.origin | string | `""` |  |
| features.releases.audit.ingest.allowedCIDRs | list | `[]` |  |
| features.releases.audit.ingest.enabled | bool | `false` |  |
| features.releases.audit.ingest.importToken.existingSecret | string | `""` |  |
| features.releases.audit.ingest.service.clusterIP | string | `""` |  |
| features.releases.audit.ingest.service.nodePort | string | `nil` |  |
| features.releases.audit.ingest.service.type | string | `"ClusterIP"` |  |
| features.releases.audit.ingest.tls.secretName | string | `""` |  |
| features.releases.audit.ingest.webhookToken.existingSecret | string | `""` |  |
| features.releases.enabled | bool | `false` |  |
| features.releases.hiddenNames | list | `[]` |  |
| features.releases.hiddenPatterns | list | `[]` |  |
| features.releases.keys.fingerprint.existingSecret | string | `""` |  |
| features.releases.keys.value.existingSecret | string | `""` |  |
| features.releases.maxDiskMi | int | `256` |  |
| features.releases.pairingPolicy.enabled | bool | `false` |  |
| features.releases.retentionDays | int | `400` |  |
| features.releases.storeFieldValues | bool | `true` |  |
| gateway.annotations | object | `{}` |  |
| gateway.enabled | bool | `false` |  |
| gateway.hostnames | list | `[]` |  |
| gateway.parentRefs | list | `[]` |  |
| gateway.service | string | `"ui"` |  |
| global.imagePullSecrets | list | `[]` |  |
| ingress.annotations | object | `{}` |  |
| ingress.className | string | `""` |  |
| ingress.enabled | bool | `false` |  |
| ingress.host | string | `""` |  |
| ingress.path | string | `"/"` |  |
| ingress.pathType | string | `"Prefix"` |  |
| ingress.service | string | `"ui"` |  |
| ingress.tls | list | `[]` |  |
| kyverno.admissionController.container.extraArgs.clientRateLimitBurst | int | `100` |  |
| kyverno.admissionController.container.extraArgs.clientRateLimitQPS | int | `50` |  |
| kyverno.admissionController.container.resources.limits.memory | string | `"512Mi"` |  |
| kyverno.admissionController.container.resources.requests.cpu | string | `"100m"` |  |
| kyverno.admissionController.container.resources.requests.memory | string | `"128Mi"` |  |
| kyverno.admissionController.initContainer.resources.limits.memory | string | `"128Mi"` |  |
| kyverno.admissionController.initContainer.resources.requests.cpu | string | `"50m"` |  |
| kyverno.admissionController.initContainer.resources.requests.memory | string | `"64Mi"` |  |
| kyverno.admissionController.replicas | int | `2` |  |
| kyverno.backgroundController.extraArgs.clientRateLimitBurst | int | `100` |  |
| kyverno.backgroundController.extraArgs.clientRateLimitQPS | int | `50` |  |
| kyverno.backgroundController.replicas | int | `1` |  |
| kyverno.backgroundController.resources.limits.memory | string | `"256Mi"` |  |
| kyverno.backgroundController.resources.requests.cpu | string | `"100m"` |  |
| kyverno.backgroundController.resources.requests.memory | string | `"128Mi"` |  |
| kyverno.cleanupController.extraArgs.clientRateLimitBurst | int | `100` |  |
| kyverno.cleanupController.extraArgs.clientRateLimitQPS | int | `50` |  |
| kyverno.cleanupController.replicas | int | `1` |  |
| kyverno.cleanupController.resources.limits.memory | string | `"256Mi"` |  |
| kyverno.cleanupController.resources.requests.cpu | string | `"100m"` |  |
| kyverno.cleanupController.resources.requests.memory | string | `"128Mi"` |  |
| kyverno.config.webhookLabels."telark.io/bundled-kyverno" | string | `"true"` |  |
| kyverno.features.forceFailurePolicyIgnore.enabled | bool | `true` |  |
| kyverno.reportsController.extraArgs.clientRateLimitBurst | int | `100` |  |
| kyverno.reportsController.extraArgs.clientRateLimitQPS | int | `50` |  |
| kyverno.reportsController.replicas | int | `1` |  |
| kyverno.reportsController.resources.limits.memory | string | `"256Mi"` |  |
| kyverno.reportsController.resources.requests.cpu | string | `"100m"` |  |
| kyverno.reportsController.resources.requests.memory | string | `"128Mi"` |  |
| kyverno.webhooksCleanup.enabled | bool | `false` |  |
| metrics-server.args | list | `[]` |  |
| metrics-server.enabled | bool | `false` |  |
| metrics-server.resources.limits.cpu | string | `"200m"` |  |
| metrics-server.resources.limits.memory | string | `"400Mi"` |  |
| metrics-server.resources.requests.cpu | string | `"100m"` |  |
| metrics-server.resources.requests.memory | string | `"200Mi"` |  |
| ollama.enabled | bool | `false` |  |
| ollama.extraEnv[0].name | string | `"OLLAMA_NO_CLOUD"` |  |
| ollama.extraEnv[0].value | string | `"true"` |  |
| ollama.extraEnv[1].name | string | `"OLLAMA_CONTEXT_LENGTH"` |  |
| ollama.extraEnv[1].value | string | `"4096"` |  |
| ollama.extraEnv[2].name | string | `"OLLAMA_KEEP_ALIVE"` |  |
| ollama.extraEnv[2].value | string | `"-1"` |  |
| ollama.extraEnv[3].name | string | `"OLLAMA_NUM_PARALLEL"` |  |
| ollama.extraEnv[3].value | string | `"1"` |  |
| ollama.extraEnv[4].name | string | `"OLLAMA_MAX_LOADED_MODELS"` |  |
| ollama.extraEnv[4].value | string | `"1"` |  |
| ollama.extraEnv[5].name | string | `"OLLAMA_MAX_QUEUE"` |  |
| ollama.extraEnv[5].value | string | `"8"` |  |
| ollama.extraEnv[6].name | string | `"OLLAMA_FLASH_ATTENTION"` |  |
| ollama.extraEnv[6].value | string | `"1"` |  |
| ollama.extraEnv[7].name | string | `"OLLAMA_KV_CACHE_TYPE"` |  |
| ollama.extraEnv[7].value | string | `"q8_0"` |  |
| ollama.ollama.models.pull | list | `[]` |  |
| ollama.persistentVolume.annotations."helm.sh/resource-policy" | string | `"keep"` |  |
| ollama.persistentVolume.enabled | bool | `true` |  |
| ollama.persistentVolume.size | string | `"6Gi"` |  |
| ollama.persistentVolume.storageClass | string | `""` |  |
| ollama.resources.limits.cpu | string | `"2"` |  |
| ollama.resources.requests.cpu | string | `"250m"` |  |
| ollama.resources.requests.memory | string | `"1536Mi"` |  |
| ollama.securityContext.allowPrivilegeEscalation | bool | `false` |  |
| ollama.securityContext.capabilities.drop[0] | string | `"ALL"` |  |
| ollama.securityContext.readOnlyRootFilesystem | bool | `true` |  |
| ollama.securityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| services.analyzer.autoscaling.enabled | bool | `false` |  |
| services.analyzer.category | string | `"ai-insights"` |  |
| services.analyzer.enabled | bool | `false` |  |
| services.analyzer.env.ANALYZER_CONTEXT_TOKENS | string | `"4096"` |  |
| services.analyzer.env.ANALYZER_MODE | string | `"fast"` |  |
| services.analyzer.env.ANALYZER_NUM_THREAD | string | `"2"` |  |
| services.analyzer.env.ANALYZER_PRODUCTION_PATTERN | string | `(^\|[-_.])(prod\|production\|prd)($\|[-_.])` | Namespaces or plan environments matching it count as production. |
| services.analyzer.env.ANALYZER_REVIEW_APPS_PER_MIN | string | `"20"` |  |
| services.analyzer.env.ANALYZER_REVIEW_INTERVAL_SEC | string | `"7200"` |  |
| services.analyzer.env.CORS_ALLOWED_ORIGINS | string | `""` |  |
| services.analyzer.env.OLLAMA_AUTO_PULL | string | `"{{ .Values.app.ollama.autoPull }}"` |  |
| services.analyzer.env.OLLAMA_HOST | string | `"{{ default (printf \"http://%s-ollama:11434\" .Release.Name) .Values.app.ollama.runtimeUrl }}"` |  |
| services.analyzer.env.OLLAMA_PRUNE_MODELS | string | `"{{ and (dig \"ollama\" \"enabled\" .Values.ollama.enabled .Values.app) (empty .Values.app.ollama.runtimeUrl) }}"` |  |
| services.analyzer.env.REDIS_POOL_SIZE | string | `"10"` |  |
| services.analyzer.env.RUNTIME_GPU | string | `"{{ dig \"ollama\" \"gpu\" \"enabled\" false .Values.ollama }}"` |  |
| services.analyzer.env.RUNTIME_MEMORY_REQUEST | string | `"{{ if and (dig \"ollama\" \"enabled\" .Values.ollama.enabled .Values.app) (empty .Values.app.ollama.runtimeUrl) }}{{ dig \"requests\" \"memory\" \"\" .Values.ollama.resources }}{{ end }}"` |  |
| services.analyzer.env.RUNTIME_VOLUME_SIZE | string | `"{{ if and (dig \"ollama\" \"enabled\" .Values.ollama.enabled .Values.app) (empty .Values.app.ollama.runtimeUrl) .Values.ollama.persistentVolume.enabled (not .Values.ollama.persistentVolume.existingClaim) }}{{ .Values.ollama.persistentVolume.size }}{{ end }}"` |  |
| services.analyzer.name | string | `"analyzer-service"` |  |
| services.analyzer.repository | string | `"analyzer"` |  |
| services.analyzer.resources.limits.memory | string | `"512Mi"` |  |
| services.analyzer.resources.requests.cpu | string | `"50m"` |  |
| services.analyzer.resources.requests.memory | string | `"128Mi"` |  |
| services.auth.automountServiceAccountToken | bool | `false` |  |
| services.auth.category | string | `"auth"` |  |
| services.auth.enabled | bool | `true` |  |
| services.auth.env.AUTH_REQUEST_WAIT_HOURS | string | `"{{ .Values.features.rbac.enrollWaitHours }}"` |  |
| services.auth.env.BOOTSTRAP_ADMIN | string | `"{{ .Values.features.rbac.adminEmail }}"` |  |
| services.auth.env.CLEANUP_WORKERS_PER_TYPE | string | `"2"` |  |
| services.auth.env.CORS_ALLOWED_ORIGINS | string | `""` |  |
| services.auth.env.ENROLL_INVITE_TTL_SEC | string | `"3600"` |  |
| services.auth.env.PROTECTION_PLANS_ENABLED | string | `"{{ .Values.features.protectionPlans.enabled }}"` |  |
| services.auth.env.RATE_LIMIT_GLOBAL | string | `"3000"` |  |
| services.auth.env.RATE_LIMIT_PER_CLIENT | string | `"30"` |  |
| services.auth.env.RATE_LIMIT_TRUSTED_HOPS | string | `"{{ if or .Values.ingress.enabled .Values.gateway.enabled }}1{{ else }}0{{ end }}"` |  |
| services.auth.env.RBAC_ENABLED | string | `"{{ .Values.features.rbac.enabled }}"` |  |
| services.auth.env.REDIS_DB | string | `"1"` |  |
| services.auth.env.REDIS_POOL_SIZE | string | `"16"` |  |
| services.auth.env.RP_ID | string | `"{{ .Values.features.rbac.passkey.id }}"` |  |
| services.auth.env.RP_NAME | string | `"{{ .Values.features.rbac.passkey.name }}"` |  |
| services.auth.env.RP_ORIGIN | string | `"{{ .Values.features.rbac.passkey.origin }}"` |  |
| services.auth.env.SESSION_EXPIRY | string | `"24"` |  |
| services.auth.name | string | `"auth-service"` |  |
| services.auth.repository | string | `"auth"` |  |
| services.auth.resources.requests.memory | string | `"48Mi"` |  |
| services.auth.signingKeys[0] | string | `"auth"` |  |
| services.auth.terminationGracePeriodSec | int | `30` |  |
| services.auth.volumeMounts[0].name | string | `"oidc-trust"` |  |
| services.auth.volumeMounts[0].path | string | `"/etc/telark/oidc"` |  |
| services.auth.volumeMounts[0].readOnly | bool | `true` |  |
| services.auth.volumes[0].name | string | `"oidc-trust"` |  |
| services.auth.volumes[0].secret.name | string | `"{{ include \"telark.oidcTrustSecretName\" . }}"` |  |
| services.auth.volumes[0].secret.optional | bool | `true` |  |
| services.discovery.category | string | `"discovery"` |  |
| services.discovery.enabled | bool | `true` |  |
| services.discovery.env.APPLICATION_APPLY_WORKERS | string | `"8"` |  |
| services.discovery.env.CORS_ALLOWED_ORIGINS | string | `""` |  |
| services.discovery.env.DISCOVERY_AUTO_CLEANUP_CYCLE_INTERVAL_SEC | string | `"60"` |  |
| services.discovery.env.DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED | string | `"true"` |  |
| services.discovery.env.DISCOVERY_AUTO_CLEANUP_ENABLED | string | `"true"` |  |
| services.discovery.env.DISCOVERY_IMAGES_INTERVAL_SEC | string | `"300"` |  |
| services.discovery.env.DISCOVERY_IMAGES_RETENTION_HOURS | string | `"168"` |  |
| services.discovery.env.DISCOVERY_IMAGES_USAGE_DAILY_DAYS | string | `"90"` |  |
| services.discovery.env.DISCOVERY_IMAGES_USAGE_HOURLY_DAYS | string | `"14"` |  |
| services.discovery.env.DISCOVERY_IMAGES_USAGE_MAX_SERIES | string | `"2000"` |  |
| services.discovery.env.DISCOVERY_IMAGES_USAGE_SAMPLE_SEC | string | `"60"` |  |
| services.discovery.env.DISCOVERY_K8S_CLIENT_BURST | string | `"200"` |  |
| services.discovery.env.DISCOVERY_K8S_CLIENT_QPS | string | `"100"` |  |
| services.discovery.env.DISCOVERY_KUBELET_INSECURE_TLS | string | `"false"` |  |
| services.discovery.env.DISCOVERY_KUBELET_READER_SA | string | `"{{ include \"telark.kubeletReaderAccount\" . }}"` |  |
| services.discovery.env.DISCOVERY_REGISTRY_READER_SA | string | `"{{ if .Values.services.registry.enabled }}{{ include \"telark.serviceAccountName\" (dict \"root\" . \"serviceConfig\" .Values.services.registry) }}{{ end }}"` |  |
| services.discovery.env.DISCOVERY_SCANNER_ENABLED | string | `"{{ .Values.services.scanner.enabled }}"` |  |
| services.discovery.env.PROTECTION_PLANS_ENABLED | string | `"{{ .Values.features.protectionPlans.enabled }}"` |  |
| services.discovery.env.PROTECTION_PLAN_REPORT_CHECKPOINT_SEC | string | `"900"` |  |
| services.discovery.env.PROTECTION_PLAN_REPORT_MAX_VIOLATIONS | string | `"5000"` |  |
| services.discovery.env.RBAC_ENABLED | string | `"{{ .Values.features.rbac.enabled }}"` |  |
| services.discovery.env.REDIS_POOL_SIZE | string | `"20"` |  |
| services.discovery.env.RELEASES_ENABLED | string | `"{{ .Values.features.releases.enabled }}"` |  |
| services.discovery.env.RELEASES_HIDDEN_NAMES | string | `"{{ .Values.features.releases.hiddenNames | toJson }}"` |  |
| services.discovery.env.RELEASES_HIDDEN_PATTERNS | string | `"{{ .Values.features.releases.hiddenPatterns | toJson | replace \"$\" \"\\\\u0024\" }}"` |  |
| services.discovery.env.RELEASES_STORE_FIELD_VALUES | string | `"{{ .Values.features.releases.storeFieldValues }}"` |  |
| services.discovery.env.SELF_MONITORING_ENABLED | string | `"{{ .Values.app.selfMonitoring.enabled }}"` |  |
| services.discovery.env.TELARK_SERVICE_CALLERS | string | `"{{ include \"telark.serviceCallers\" (dict \"root\" . \"services\" (list \"discovery\" \"registry\")) }}"` |  |
| services.discovery.name | string | `"discovery-service"` |  |
| services.discovery.repository | string | `"discovery"` |  |
| services.discovery.resources.limits.memory | string | `"512Mi"` |  |
| services.discovery.resources.requests.cpu | string | `"50m"` |  |
| services.discovery.resources.requests.memory | string | `"128Mi"` |  |
| services.discovery.signingKeys[0] | string | `"events"` |  |
| services.discovery.signingKeys[1] | string | `"scanner"` |  |
| services.discovery.topologySpread.enabled | bool | `true` |  |
| services.discovery.volumeMounts[0].name | string | `"webhooks"` |  |
| services.discovery.volumeMounts[0].path | string | `"/etc/telark/webhooks"` |  |
| services.discovery.volumeMounts[0].readOnly | bool | `true` |  |
| services.discovery.volumes[0].name | string | `"webhooks"` |  |
| services.discovery.volumes[0].secret.name | string | `"{{ include \"telark.webhooksSecretName\" . }}"` |  |
| services.exporter.autoscaling.enabled | bool | `false` |  |
| services.exporter.category | string | `"persistence-manager"` |  |
| services.exporter.enabled | bool | `true` |  |
| services.exporter.env.ADMIN_CREDENTIAL_SECRET_NAME | string | `"{{ if not .Values.features.rbac.enabled }}{{ include \"telark.adminCredentialSecretName\" . }}{{ end }}"` |  |
| services.exporter.env.AUTH_REQUEST_RETENTION_DAYS | string | `"30"` |  |
| services.exporter.env.AUTH_REQUEST_WAIT_HOURS | string | `"{{ .Values.features.rbac.enrollWaitHours }}"` |  |
| services.exporter.env.BOOTSTRAP_ADMIN | string | `"{{ .Values.features.rbac.adminEmail }}"` |  |
| services.exporter.env.BOOTSTRAP_DEVICE_BOUND_ONLY | string | `"{{ .Values.features.rbac.deviceBoundOnly }}"` |  |
| services.exporter.env.CORS_ALLOWED_ORIGINS | string | `""` |  |
| services.exporter.env.EXPORTER_K8S_CLIENT_BURST | string | `"100"` |  |
| services.exporter.env.EXPORTER_K8S_CLIENT_QPS | string | `"50"` |  |
| services.exporter.env.INITIAL_ADMIN_SECRET_NAME | string | `"{{ if not .Values.features.rbac.enabled }}{{ include \"telark.initialAdminSecretName\" . }}{{ end }}"` |  |
| services.exporter.env.OIDC_TRUST_SECRET_NAME | string | `"{{ if .Values.features.rbac.enabled }}{{ include \"telark.oidcTrustSecretName\" . }}{{ end }}"` |  |
| services.exporter.env.PROTECTION_PLANS_ENABLED | string | `"{{ .Values.features.protectionPlans.enabled }}"` |  |
| services.exporter.env.RBAC_ENABLED | string | `"{{ .Values.features.rbac.enabled }}"` |  |
| services.exporter.env.RELEASES_AUDIT_INGEST_ENABLED | string | `"{{ include \"telark.auditIngestEnabled\" . }}"` |  |
| services.exporter.env.RELEASES_ENABLED | string | `"{{ .Values.features.releases.enabled }}"` |  |
| services.exporter.env.RELEASES_FINGERPRINT_KEY_SECRET_NAME | string | `"{{ include \"telark.ownReleaseKeySecretName\" (dict \"root\" . \"key\" \"fingerprint\") }}"` |  |
| services.exporter.env.RELEASES_MAX_DISK_MI | string | `"{{ .Values.features.releases.maxDiskMi | int64 }}"` |  |
| services.exporter.env.RELEASES_RETENTION_DAYS | string | `"{{ .Values.features.releases.retentionDays | int64 }}"` |  |
| services.exporter.env.RELEASES_VALUE_KEY_SECRET_NAME | string | `"{{ include \"telark.ownReleaseKeySecretName\" (dict \"root\" . \"key\" \"value\") }}"` |  |
| services.exporter.env.REPORTS_PVC_NAME | string | `"{{ include \"telark.exporterPvcName\" . }}"` |  |
| services.exporter.env.REPORTS_PVC_NAMESPACE | string | `"{{ .Values.app.namespace }}"` |  |
| services.exporter.env.SESSION_EXPIRY | string | `"{{ .Values.services.auth.env.SESSION_EXPIRY }}"` |  |
| services.exporter.env.SNAPSHOTS_PVC_NAME | string | `"{{ include \"telark.exporterPvcName\" . }}"` |  |
| services.exporter.env.SNAPSHOTS_PVC_NAMESPACE | string | `"{{ .Values.app.namespace }}"` |  |
| services.exporter.env.SNAPSHOT_GC_INTERVAL_SEC | string | `"3600"` |  |
| services.exporter.env.TELARK_SERVICE_CALLERS | string | `"{{ include \"telark.serviceCallers\" (dict \"root\" . \"services\" (list \"auth\" \"discovery\" \"analyzer\")) }}"` |  |
| services.exporter.env.TELARK_VERSION | string | `"{{ include \"telark.exporterRelease\" . }}"` |  |
| services.exporter.name | string | `"exporter-service"` |  |
| services.exporter.replicas | int | `1` |  |
| services.exporter.repository | string | `"exporter"` |  |
| services.exporter.resources.limits.memory | string | `"512Mi"` |  |
| services.exporter.signingKeys[0] | string | `"events"` |  |
| services.exporter.volumeMounts[0].name | string | `"exporter-storage"` |  |
| services.exporter.volumeMounts[0].path | string | `"/snapshots"` |  |
| services.exporter.volumeMounts[0].subPath | string | `"snapshots"` |  |
| services.exporter.volumeMounts[1].name | string | `"exporter-storage"` |  |
| services.exporter.volumeMounts[1].path | string | `"/reports"` |  |
| services.exporter.volumeMounts[1].subPath | string | `"reports"` |  |
| services.exporter.volumeMounts[2].name | string | `"exporter-storage"` |  |
| services.exporter.volumeMounts[2].path | string | `"/ledger"` |  |
| services.exporter.volumeMounts[2].subPath | string | `"ledger"` |  |
| services.exporter.volumes[0].name | string | `"exporter-storage"` |  |
| services.exporter.volumes[0].persistentVolumeClaim.claimName | string | `"{{ include \"telark.exporterPvcName\" . }}"` |  |
| services.registry.apiServerEndpoints | list | `[]` | The API server's address:port pairs (IPv6 in brackets), looked up on install and upgrade when empty: set them for a render without a cluster. |
| services.registry.automountServiceAccountToken | bool | `false` |  |
| services.registry.autoscaling.enabled | bool | `false` |  |
| services.registry.category | string | `"image-metadata"` |  |
| services.registry.command[0] | string | `"./registry-reader"` |  |
| services.registry.egressPorts[0] | int | `443` |  |
| services.registry.enabled | bool | `false` |  |
| services.registry.env.REGISTRY_READER_DOCKER_HUB_GAP_SEC | string | `"600"` |  |
| services.registry.env.REGISTRY_READER_INTERVAL_SEC | string | `"30"` |  |
| services.registry.imageOf | string | `"discovery"` |  |
| services.registry.kubeApiToken | bool | `true` |  |
| services.registry.name | string | `"registry-reader"` |  |
| services.registry.replicas | int | `1` |  |
| services.registry.signingKeys[0] | string | `"scanner"` |  |
| services.registry.useRedis | bool | `false` |  |
| services.scanner.automountServiceAccountToken | bool | `false` |  |
| services.scanner.autoscaling.enabled | bool | `false` |  |
| services.scanner.category | string | `"image-metadata"` |  |
| services.scanner.command[0] | string | `"./scanner"` |  |
| services.scanner.egressPorts[0] | int | `443` |  |
| services.scanner.enabled | bool | `false` |  |
| services.scanner.env.SCANNER_DB_REPOSITORY | string | `""` |  |
| services.scanner.env.SCANNER_IMAGE_TIMEOUT_SEC | string | `"900"` |  |
| services.scanner.env.SCANNER_JAVA_DB_REPOSITORY | string | `""` |  |
| services.scanner.env.SCANNER_MAX_IMAGE_MB | string | `"1024"` |  |
| services.scanner.imageOf | string | `"discovery"` |  |
| services.scanner.name | string | `"scanner-service"` |  |
| services.scanner.pdb.enabled | bool | `false` |  |
| services.scanner.persistence.enabled | bool | `false` |  |
| services.scanner.persistence.size | string | `"8Gi"` |  |
| services.scanner.persistence.storageClass | string | `""` |  |
| services.scanner.port | int | `8081` |  |
| services.scanner.replicas | int | `1` |  |
| services.scanner.resources.limits.ephemeral-storage | string | `"8Gi"` |  |
| services.scanner.resources.limits.memory | string | `"1Gi"` |  |
| services.scanner.resources.requests.ephemeral-storage | string | `"2Gi"` |  |
| services.scanner.resources.requests.memory | string | `"256Mi"` |  |
| services.scanner.serviceToken | bool | `false` |  |
| services.scanner.signingKeys[0] | string | `"scanner"` |  |
| services.scanner.strategy | string | `"Recreate"` |  |
| services.scanner.volumeMounts[0].name | string | `"data"` |  |
| services.scanner.volumeMounts[0].path | string | `"/data"` |  |
| services.scanner.volumes[0].emptyDir.sizeLimit | string | `"8Gi"` |  |
| services.scanner.volumes[0].name | string | `"data"` |  |
| services.ui.automountServiceAccountToken | bool | `false` |  |
| services.ui.category | string | `"ui"` |  |
| services.ui.containerSecurityContext.allowPrivilegeEscalation | bool | `false` |  |
| services.ui.containerSecurityContext.capabilities.drop[0] | string | `"ALL"` |  |
| services.ui.containerSecurityContext.readOnlyRootFilesystem | bool | `true` |  |
| services.ui.enabled | bool | `true` |  |
| services.ui.env.TELARK_ANALYZER_INSTALLED | string | `"{{ .Values.services.analyzer.enabled }}"` |  |
| services.ui.healthCheck.livenessProbe.path | string | `"/healthz"` |  |
| services.ui.healthCheck.readinessProbe.path | string | `"/healthz"` |  |
| services.ui.healthCheck.startupProbe.path | string | `"/healthz"` |  |
| services.ui.includeSecurity | bool | `false` |  |
| services.ui.name | string | `"ui-service"` |  |
| services.ui.podSecurityContext.runAsGroup | int | `101` |  |
| services.ui.podSecurityContext.runAsNonRoot | bool | `true` |  |
| services.ui.podSecurityContext.runAsUser | int | `101` |  |
| services.ui.podSecurityContext.seccompProfile.type | string | `"RuntimeDefault"` |  |
| services.ui.repository | string | `"ui"` |  |
| services.ui.resources.requests.cpu | string | `"10m"` |  |
| services.ui.resources.requests.memory | string | `"16Mi"` |  |
| services.ui.serviceToken | bool | `false` |  |
| services.ui.terminationGracePeriodSec | int | `30` |  |
| services.ui.useRedis | bool | `false` |  |
| services.ui.volumeMounts[0].name | string | `"nginx-cache"` |  |
| services.ui.volumeMounts[0].path | string | `"/var/cache/nginx"` |  |
| services.ui.volumeMounts[1].name | string | `"tmp"` |  |
| services.ui.volumeMounts[1].path | string | `"/tmp"` |  |
| services.ui.volumes[0].emptyDir | object | `{}` |  |
| services.ui.volumes[0].name | string | `"nginx-cache"` |  |
| services.ui.volumes[1].emptyDir | object | `{}` |  |
| services.ui.volumes[1].name | string | `"tmp"` |  |
| valkey.auth.aclUsers.analyzer.permissions | string | `"resetchannels +@all -@admin -@dangerous ~analyzer:* ~insights:jobs %R~images:*"` |  |
| valkey.auth.aclUsers.auth.permissions | string | `"resetchannels +@all -@admin -@dangerous ~auth:* ~health_check ~connectivity:service:*"` |  |
| valkey.auth.aclUsers.default.permissions | string | `"resetchannels -@all +ping"` |  |
| valkey.auth.aclUsers.discovery.permissions | string | `"resetchannels +@all -@admin -@dangerous ~lock:* ~ops:* ~operation:* ~dedup:* ~replica:* ~election:* ~prewarm:* ~reset:* ~cleanup:* ~incident:* ~coalesce:* ~history:* ~snap:* ~grace:* ~streams:discovery:* ~insights:* ~analyzer:* ~images:* ~apps:updates ~apps:applied:* ~notif:events ~release:writes %R~release:epoch ~webhook:* ~health_check ~connectivity:service:*"` |  |
| valkey.auth.aclUsers.exporter.permissions | string | `"resetchannels +@all -@admin -@dangerous ~exporter:* ~notif:* ~release:writes ~release:epoch ~authz:* ~cache:* ~get:* ~list:* ~health_check ~connectivity:service:*"` |  |
| valkey.auth.aclUsers.scanner.permissions | string | `"resetchannels +@all -@admin -@dangerous ~images:scan ~images:vuln ~images:scanmeta %R~images:scanconf %R~images:repo:* %R~images:meta ~health_check ~connectivity:service:*"` |  |
| valkey.auth.enabled | bool | `true` |  |
| valkey.auth.usersExistingSecret | string | `"{{ .Release.Name }}-valkey-users"` |  |
| valkey.extraConfig | string | `"appendonly yes\nsave \"\"\ntls-auto-reload-interval 3600\n"` |  |
| valkey.networkPolicy.allowExternal | bool | `false` |  |
| valkey.networkPolicy.enabled | bool | `true` |  |
| valkey.persistence.enabled | bool | `true` |  |
| valkey.persistence.keepOnUninstall | bool | `true` |  |
| valkey.persistence.size | string | `"1Gi"` |  |
| valkey.resources.limits.cpu | string | `"500m"` |  |
| valkey.resources.limits.ephemeral-storage | string | `"2Gi"` |  |
| valkey.resources.limits.memory | string | `"512Mi"` |  |
| valkey.resources.requests.cpu | string | `"25m"` |  |
| valkey.resources.requests.ephemeral-storage | string | `"20Mi"` |  |
| valkey.resources.requests.memory | string | `"64Mi"` |  |
| valkey.serviceAccount.create | bool | `false` |  |
| valkey.serviceAccount.name | string | `"telark-valkey"` |  |
| valkey.tls.caPublicKey | string | `"ca.crt"` |  |
| valkey.tls.enabled | bool | `false` |  |
| valkey.tls.existingSecret | string | `""` |  |
| valkey.tls.serverKey | string | `"tls.key"` |  |
| valkey.tls.serverPublicKey | string | `"tls.crt"` |  |

