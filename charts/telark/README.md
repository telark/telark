# telark

Helm chart for [Telark](https://telark.io), a protection gate for Kubernetes applications. It installs Telark's services (exporter, discovery, auth, notifier, analyzer and the dashboard) and, by default, Kyverno, Valkey, NATS, metrics-server and Ollama. To use a Kyverno you already run, see [Install](#install).

## Install

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com
```

Set your own admin email: the chart ships none and refuses to render without one. The exporter's volumes come from the cluster's default StorageClass ([Exporter storage](../../docs/INSTALL.md#exporter-storage)). Prerequisites, first sign-in, exposure, sizing modes, upgrades and uninstall are in the [install guide](../../docs/INSTALL.md); a guided first run is in [Getting started](../../docs/getting-started.md).

**Already running Kyverno?** Install with the bundled Kyverno disabled and Telark uses yours:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com \
  --set kyverno.enabled=false
```

Telark is tested with Kyverno v1.20.0, the version the chart bundles, and needs Kyverno 1.18 or later with the `policies.kyverno.io` CRDs ([Install](../../docs/INSTALL.md#1-install)). With your own Kyverno, change history names no author, because the chart installs the policy that records authors only with the bundled Kyverno.

`minimal` suits evaluation and demos, `standard` production, and `performance` large clusters with a high change rate.

### Upgrade order

When CRDs are managed out of band (`crds.enabled=false`), upgrade `telark-crds` before `telark`: an older CRD rejects or silently prunes fields the services write.

## Known limitations

- The API is `telark.io/v1alpha1` and may change before 1.0. Pin the chart version.
- Single cluster per install.
- By default the chart bundles Kyverno, Valkey, NATS, metrics-server and Ollama. The bundled Kyverno can be turned off to use one you already run ([Install](#install)), and the bundled metrics-server with `metrics-server.enabled=false`.

## Values reference

The tables below explain the values that matter. [VALUES.md](VALUES.md) is the generated index of every key, type and default (`make values-docs`, drift-checked in CI).

### Top-level

| Key | Default | Description |
|---|---|---|
| `nameOverride` | `""` | Override the base name (defaults to `app.name`) |
| `fullnameOverride` | `""` | Override the resource-name prefix |
| `commonLabels` | `{}` | Labels added to every resource |
| `commonAnnotations` | `{}` | Annotations added to every resource |
| `global.imagePullSecrets` | `[]` | Pull secrets merged into every pod |
| `crds.enabled` | `true` | Install CRDs (the telark-crds subchart) with the app; `false` to manage them out of band |
| `monitoring.serviceMonitor.enabled` | `false` | Emit a Prometheus-Operator ServiceMonitor for the services' `/metrics`. No service serves `/metrics`; keep it off. See [docs/INSTALL.md](../../docs/INSTALL.md#monitoring-prometheus) |
| `monitoring.serviceMonitor.labels` | `{}` | Labels matching Prometheus's `serviceMonitorSelector` (usually `release: <name>`) |
| `monitoring.serviceMonitor.path` / `interval` | `/metrics` / `30s` | Scrape path / interval |
| `ingress.enabled` | `false` | Ingress for the dashboard (routes to `ingress.service`, default `ui`). See [docs/INSTALL.md](../../docs/INSTALL.md#access-the-dashboard) |
| `ingress.className` / `host` / `path` / `pathType` / `tls` / `annotations` | see values | Ingress routing + TLS |
| `gateway.enabled` | `false` | Gateway API `HTTPRoute` for the dashboard, the alternative to the Ingress (routes to `gateway.service`, default `ui`). See [docs/INSTALL.md](../../docs/INSTALL.md#access-the-dashboard) |
| `gateway.parentRefs` / `hostnames` / `annotations` | `[]` / `[]` / `{}` | Gateways to attach to (entries take `name`, `namespace`, `sectionName`), hostnames the route matches, HTTPRoute annotations |
| `valkey.resources` | requests `100m` / `128Mi`, limits `500m` / `512Mi` | Valkey sizing, identical in every mode. Valkey never evicts, so raise the memory limit as the number of applications grows. See [docs/INSTALL.md](../../docs/INSTALL.md#subcharts) |
| `valkey.persistence.size` | `2Gi` | Valkey's claim, kept on uninstall (`keepOnUninstall`). See [docs/INSTALL.md](../../docs/INSTALL.md#subcharts) |
| `valkey.extraConfig` | append-only file, no snapshots, hourly TLS reload | Lines appended to `valkey.conf`. The copy from Redis seeds the append-only file, so keep `appendonly yes` |
| `valkey.serviceAccount.name` | `telark-valkey` | The ServiceAccount Telark renders for Valkey, with `global.imagePullSecrets` on it and no token |
| `nats.config.jetstream.fileStore.pvc.size` | `1Gi` | NATS JetStream volume size (`nats.persistence.size` before 0.3.0); fixed once installed. See [docs/INSTALL.md](../../docs/INSTALL.md#upgrade) |
| `nats.container.image.*` | `docker.io/nats:2.12.15-scratch` | NATS server image (`nats.image.*` before 0.3.0), which the official NATS chart runs. See [docs/INSTALL.md](../../docs/INSTALL.md#upgrade-notes) |
| `nats.container.resources` | requests `100m` / `128Mi`, limits `150m` / `192Mi` | NATS sizing, identical in every mode: the official chart sets none, so the chart keeps the sizes NATS had before 0.3.0. See [docs/INSTALL.md](../../docs/INSTALL.md#subcharts) |

### `app`

| Key | Default | Description |
|---|---|---|
| `app.name` | `telark` | Source of truth for the app identity / resource-name prefix |
| `app.namespace` | `telark` | Install namespace; bootstrap CRs land here. Must match the release namespace (`-n`): the subcharts follow `-n`, so a mismatch splits Valkey/NATS away from the services. Any namespace works when the two match, since the services read and write Telark's objects in their own pods' namespace |
| `app.mode` | `standard` | Sizes every Telark service (replicas, resources, rate limits, PDBs). `minimal` \| `standard` \| `performance`. Subcharts keep production-grade defaults across all modes. |
| `app.image.registry` | `ghcr.io/telark` | Registry and namespace hosting the per-service repos |
| `app.image.pullPolicy` | `Always` | Image pull policy for every service container |
| `app.image.pullSecrets` | `[]` | Pull secrets (public images need none; set for a private registry) |
| `app.image.kubectl` | `registry.k8s.io/kubectl:v1.37.1@sha256:…` | kubectl image of the uninstall hooks that stop Kyverno and clear its webhooks ([Uninstall](../../docs/INSTALL.md#uninstall)); mirror it for air-gapped installs |
| `kyverno.enabled` | `true` | Install the kyverno subchart; `false` uses a Kyverno you already run ([Install](#install)) |
| `kyverno.features.forceFailurePolicyIgnore.enabled` | `true` | The bundled Kyverno's webhooks fail open (`failurePolicy: Ignore`), so enforce plans are best-effort while Kyverno is down. See [Policy engine fail-open](../../docs/INSTALL.md#policy-engine-fail-open) |
| `app.security.crdGuard.enabled` / `enforce` | `true` / `true` | ValidatingAdmissionPolicy: only the owning service accounts may write Telark CRs (`telark.io`, including `/status`), and only the exporter may change the key in the OIDC trust Secret (`enforce: false` audits). See [CRD write guard](../../docs/INSTALL.md#crd-write-guard) |
| `app.security.crdGuard.extraAllowedUsers` | `[]` | Emergency-access usernames also allowed to write Telark CRs and the OIDC trust Secret |
| `app.security.networkPolicy.enabled` | `true` | Ingress NetworkPolicies: default deny for Telark pods, APIs only from Telark pods, dashboard from anywhere, NATS 4222 only from discovery and notifier. Needs an enforcing CNI. See [Network policies](../../docs/INSTALL.md#network-policies) |
| `app.selfMonitoring.enabled` | `false` | `false`: discovery skips Telark's own namespace (its services, Valkey, NATS, Ollama, Kyverno, metrics-server), so none of it shows under Applications, and Application CRs already there are cleaned up. `true`: they show like any application. Plans never target that namespace. → `SELF_MONITORING_ENABLED` on discovery. See [Self-monitoring](../../docs/INSTALL.md#self-monitoring) |
| `app.security.signingKeys.auth` / `events` | `""` / `""` | Secrets (key `key`) you manage instead of the generated `<fullname>-auth-signing-key` (auth's Valkey entries) and `<fullname>-events-signing-key` (the webhook events the exporter queues for the notifier), for cluster-less renders. Empty = generated on install, read back on upgrade, kept on uninstall. See [GitOps](../../docs/INSTALL.md#gitops-cluster-less-renders) |
| `app.security.exec.allowedUsers` | `[]` | The only usernames (exact) the always-on ValidatingAdmissionPolicy `<app.name>-pod-exec` lets exec into, attach to or debug any pod of the release namespace; empty refuses everyone. See [Exec into Telark pods](../../docs/INSTALL.md#exec-into-telark-pods) |
| `app.webhooks.targets` | `[]` | Endpoints the notifier sends signed events to (`name`, `url`, `secret`, optional `previousSecret`, `events`, `allowPrivate`), rendered into the Secret `<app.name>-webhooks`. See [Webhooks](../../docs/INSTALL.md#webhooks) |
| `app.webhooks.existingSecret` | `""` | Secret you manage instead (key `targets.json`, the same list as JSON), for cluster-less renders. See [Webhooks](../../docs/INSTALL.md#webhooks) |
| `nats.existingSecrets.publisher` / `consumer` | `""` | Secrets (keys `username`, `password`) for the NATS publisher (discovery) and consumer (notifier) users instead of the generated `<app.name>-nats-{publisher,consumer}-secret`. See [GitOps](../../docs/INSTALL.md#gitops-cluster-less-renders) |
| `valkey.auth.usersExistingSecret` | `<release>-valkey-users` | Secret with one password per Valkey user (one key per entry of `valkey.auth.aclUsers`), generated on install and read back on upgrade; name a Secret you manage for cluster-less renders. Valkey always requires them: `valkey.auth.enabled=false`, an inline password or `valkey.auth.aclConfig` fails the render. See [GitOps](../../docs/INSTALL.md#gitops-cluster-less-renders) |
| `valkey.auth.aclUsers.<service>.permissions` | one user per service | The Valkey ACL rules of each service's user: no `@admin` or `@dangerous` command, and only that service's key prefixes. A service with `useRedis` and no user fails the render. See [Valkey users and TLS](../../docs/INSTALL.md#valkey-users-and-tls) |
| `valkey.tls.enabled` / `valkey.tls.existingSecret` | `false` / `""` | Serve Valkey over TLS from a Secret with `tls.crt`, `tls.key` and `ca.crt`. The services then get `REDIS_TLS_ENABLED`, `REDIS_TLS_CA_FILE` and the CA mounted without the key. See [Valkey users and TLS](../../docs/INSTALL.md#valkey-users-and-tls) |
| `app.security.valkeyTLS.certManager.enabled` | `false` | cert-manager issues and renews that Secret: a self-signed CA, or the issuer named by `certManager.issuerRef`, with `duration` `2160h` and `renewBefore` `720h`. Needs `valkey.tls.enabled`. See [Valkey users and TLS](../../docs/INSTALL.md#valkey-users-and-tls) |
| `app.upgrade.startValkeyEmpty` | `false` | An upgrade from a release that runs Bitnami Redis is refused until its keys are copied to Valkey's claim. `true` starts Valkey empty instead. See [Upgrade notes](../../docs/INSTALL.md#upgrade-notes) |
| `metrics-server.args` | `[]` | Flags added after the subchart's `defaultArgs` (which already set `--kubelet-preferred-address-types`). Kubelet certificates are verified; add `--kubelet-insecure-tls` only where they are self-signed. See [metrics-server kubelet TLS](../../docs/INSTALL.md#metrics-server-kubelet-tls) |
| `ollama.enabled` | `false` | Install the ollama subchart, the local model runtime that words the analyzer's insights; the analyzer works without it, on its rules, or uses `app.ollama.runtimeUrl`. Sized once for every mode. See [Analyzer runtime (ollama)](#analyzer-runtime-ollama) |
| `app.ollama.autoPull` | `true` | Let the analyzer pull a missing model (and allow ollama HTTPS egress); `false` for air-gapped installs |
| `app.ollama.runtimeUrl` | `""` | Ollama-API endpoint you run yourself (URL only, no key); empty = the subchart. See [Analyzer runtime (ollama)](#analyzer-runtime-ollama) |
| `app.persistence.enabled` | `true` | Provision the exporter snapshot and report PVCs (kept on uninstall); `false` keeps the data in emptyDirs, lost with the pod, unless the claims already exist. See [Exporter storage](../../docs/INSTALL.md#exporter-storage) |
| `app.persistence.storageClass` | `""` | `"<name>"` = explicit class; `"-"` = disable dynamic provisioning; `""` = cluster default on install (named in the new claims, so a rollback keeps it), the claims' current class on upgrade. A different class moves the exporter to new claims, and `telark upgrade` copies the data first; more than one exporter replica needs a ReadWriteMany class. See [Exporter storage](../../docs/INSTALL.md#exporter-storage) |
| `app.persistence.snapshotsSize` | `512Mi` | Exporter snapshots PVC size (`performance` 2Gi); only grows, where the class allows expansion |
| `app.persistence.reportsSize` | `512Mi` | Exporter reports PVC size (`performance` 2Gi); only grows |

#### Protection plan reports

Reports live on the exporter's second PVC, next to snapshots, with the same storage class and access mode ([Exporter storage](../../docs/INSTALL.md#exporter-storage)). A final report is captured asynchronously right after a plan ends (once its policies are removed and its phase recorded). Periodic checkpoints keep records past the 1 h Event retention; an on-demand report merges what the cluster still holds. Reports are deleted with the plan and swept if the plan CR disappears; at most 10 on-demand reports, and a repeating plan's newest 100 window reports, are kept per plan. A user can keep a plan's reports when deleting it: kept reports are never swept and stay on this PVC until someone deletes them, so size it for them. The window-report cap counts reports, not bytes, and one report can reach 16 MiB, so a busy Enforce series can hold up to about 1.6 GiB: size the PVC for the repeating plans you run. Any report can be deleted from the dashboard. Formats: HTML, Markdown, JSON, CSV (PDF via the browser's print). The document shows user ids, not names. While two on-demand renders are running, the generate call returns HTTP 429 with `Retry-After`.

#### `app.auth.bootstrap`

| Key | Default | Description |
|---|---|---|
| `app.auth.bootstrap.admin` | `""` | The one bootstrap admin's email. The account is created and recovered only with `telark auth enroll --email <email>` (passkey), and reset by the cluster owner with `telark auth reset` and holds the built-in Admin role; Google sign-in and passkey self-registration never grant Admin, even to this email. → `BOOTSTRAP_ADMIN` env. Required (the render fails without it): only this account can turn on SSO or self-registration. See [First admin](../../docs/INSTALL.md#2-first-admin) |
| `app.auth.bootstrap.deviceBoundOnly` | `false` | `true`: the bootstrap account takes only passkeys that can't be synced or backed up, and its synced ones stop working. Register a device-bound passkey on it before you turn this on. → `BOOTSTRAP_DEVICE_BOUND_ONLY` on the exporter. See [Device-bound bootstrap passkeys](../../docs/INSTALL.md#device-bound-bootstrap-passkeys) |
| `app.auth.request.waitHours` | `24` | Hours an auth request waits with no bootstrap sign-in before it completes on its own (at least 1). → `AUTH_REQUEST_WAIT_HOURS` on auth and the exporter. See [Recovery requests](../../docs/INSTALL.md#recovery-requests) |
| `app.auth.request.subjects` | `[]` | Who may run `telark auth enroll`: a list of `{kind: User\|Group, name: …}` the RoleBinding `telark-auth` binds to the ClusterRole `telark-auth` in the release namespace. Empty binds nobody. It never grants `telark auth reset`, which also needs the ClusterRole `telark-auth-reset` that the chart binds to nobody. See [AuthRequest objects](../../docs/INSTALL.md#authrequest-objects) |

#### `app.auth.oidc`

The Google client id, the OIDC flag and the egress switch are runtime settings on the TelarkConfig CR (Settings in the dashboard). The pinned signing keys used without egress live in a Secret (`<fullname>-oidc-trust-secret`, key `googleJwkJson`): the exporter writes it when an admin saves the keys, and auth reads it from a read-only volume, picking up a change within about a minute. The chart renders it empty and reads it back on upgrade; while `app.security.crdGuard.enabled` is on, only the exporter (and `app.security.crdGuard.extraAllowedUsers`) may change the key.

| Key | Default | Description |
|---|---|---|
| `app.auth.oidc.existingSecret` | `""` | Secret (key `googleJwkJson`) you manage instead of the chart-rendered one, for cluster-less renders; the exporter needs it to exist and the guard lets others create it only with an empty key. See [GitOps](../../docs/INSTALL.md#gitops-cluster-less-renders) |

#### `app.auth.passkey`

WebAuthn relying-party identity. Passkey self-registration is a Settings toggle, not a chart value: TelarkConfig `selfRegistration.enabled`, off by default and changed only by the bootstrap admin ([First admin](../../docs/INSTALL.md#2-first-admin)).

| Key | Default | Description |
|---|---|---|
| `app.auth.passkey.id` | `""` | Relying Party identifier. Empty follows the request host (`X-Forwarded-Host`, else `Host`, port stripped), so passkeys work on whichever hostname you open the dashboard on. Required (the render fails) with `ingress.enabled` or `gateway.enabled`; pin it in production. Injected as `RP_ID`. |
| `app.auth.passkey.name` | `"Dashboard App"` | Display name shown by the authenticator (Touch ID prompt, etc.). Injected as `RP_NAME`. |
| `app.auth.passkey.origin` | `""` | Origin(s) accepted for WebAuthn ceremonies, comma-separated. Empty follows the request `Origin` header, whose host must be the relying party or one of its subdomains. Required (the render fails) with `ingress.enabled` or `gateway.enabled`; pin to `https://<domain>` in production. Injected as `RP_ORIGIN`. It also names the session cookie: `__Host-telark_session` when every entry starts with `https://`, else `telark_session`, passed to every API service as `SESSION_COOKIE_HOST_PREFIX` ([Passkeys and HTTPS](../../docs/INSTALL.md#passkeys-and-https)). |

### `app.serviceDefaults`

Fallbacks for any `services.<svc>.*` key omitted.

| Key | Default | Description |
|---|---|---|
| `app.serviceDefaults.port` | `8080` | Container + Service port |
| `app.serviceDefaults.serviceType` | `ClusterIP` | K8s Service type |
| `app.serviceDefaults.replicas` | `1` | Starting replicas; the HPA scales from here in `standard`/`performance` (`minimal` stays fixed at 1) |
| `app.serviceDefaults.terminationGracePeriodSec` | `60` | Pod termination grace period |
| `app.serviceDefaults.autoscaling.enabled` | `true` | Fleet-wide HPA (1 → 3 replicas on CPU; `performance` 1 → 5; `minimal` off; never the exporter). Vertical scaling: `vpa.enabled=true` installs the operator (it needs metrics-server, bundled; turned on by an upgrade, it needs its CRDs applied first: [Upgrade](../../docs/INSTALL.md#upgrade)) and `app.serviceDefaults.vpa.updateMode` (`Auto`) drives a VPA per service, memory only where the HPA scales on CPU. See [docs/INSTALL.md](../../docs/INSTALL.md#autoscaling-hpa) |
| `app.serviceDefaults.autoscaling.minReplicas` / `maxReplicas` | `1` / `3` | HPA replica floor / ceiling |
| `app.serviceDefaults.autoscaling.targetCPUUtilizationPercentage` | `80` | HPA scale-up CPU target |

### `app.shared`

Pod-level config selectively applied via per-service gates.

**`app.shared.redis`**: mounted as `envFrom: configMapRef: <app.name>-redis-cm` when `useRedis: true` (default), together with `REDIS_USERNAME` (the service's key under `services`) and `REDIS_PASSWORD` from the Secret named by `valkey.auth.usersExistingSecret`. The names stay `REDIS_*`: Valkey speaks the same protocol.

| Variable | Default | Description |
|---|---|---|
| `REDIS_HOST` | `<release>-valkey` | Valkey service DNS name (templated on the release name) |
| `REDIS_PORT` | `6379` | Valkey port |
| `REDIS_USERNAME` | the service's key (`auth`, `exporter`, …) | Its Valkey user |
| `REDIS_PASSWORD` | from `<release>-valkey-users`, key = the user | `secretKeyRef`, never in the ConfigMap |
| `REDIS_TLS_ENABLED` / `REDIS_TLS_CA_FILE` | unset | `true` and `/etc/telark/redis-tls/ca.crt` when `valkey.tls.enabled` |

**`app.shared.resources`**: applied when `includeResources: true` (default).

| Key | Default | Description |
|---|---|---|
| `requests.cpu` / `requests.memory` | `100m` / `128Mi` | Resource requests |
| `limits.cpu` / `limits.memory` | `1000m` / `512Mi` | Resource limits |
| `requests.ephemeral-storage` / `limits.ephemeral-storage` | `50Mi` / `2Gi` | Local disk for the container logs (the kubelet keeps five 10Mi files) and disk-backed `emptyDir` volumes; the same in every mode. See [Sizing modes](../../docs/INSTALL.md#sizing-modes) |

**`app.shared.healthCheck`**: HTTP probes applied when `includeHealthCheck: true` (default). `port` is the named container port.

| Key | Default | Description |
|---|---|---|
| `port` | `http` | Named port for probe targets |
| `startupProbe.path` | `/api/v1/status/live` | Startup HTTP path; liveness and readiness wait until it answers |
| `livenessProbe.path` | `/api/v1/status/live` | Liveness HTTP path |
| `readinessProbe.path` | `/api/v1/status/ready` | Readiness HTTP path |
| `*.initialDelaySeconds` / `periodSeconds` / `timeoutSeconds` | startup `0` / `5` / `5`; liveness `15` / `15` / `15`; readiness `5` / `5` / `15` | Probe timings; readiness only checks the pod's own Valkey link, so it turns Ready seconds after start and rollouts do not wait on other services |
| `*.failureThreshold` | startup `60`; others `3` | Consecutive failures before unhealthy. The exporter, notifier and auth open their port only once Valkey answers, so startup allows 5 minutes (Valkey moving with its volume after a node loss) before liveness can restart them |

**`app.shared.podSecurityContext`** / **`app.shared.containerSecurityContext`**: pod- and container-level securityContext, applied when a service has `includeSecurity: true` (default). Set `enabled: false` on either to omit it.

| Key | Default | Description |
|---|---|---|
| `app.shared.podSecurityContext.enabled` | `true` | Render the pod securityContext |
| `app.shared.podSecurityContext.runAsUser` / `runAsGroup` / `fsGroup` | `1001` | Non-root identity |
| `app.shared.podSecurityContext.seccompProfile` / `app.shared.containerSecurityContext.seccompProfile` | `{type: RuntimeDefault}` | Seccomp profile, so the Telark pods meet Pod Security `restricted` |
| `app.shared.containerSecurityContext.enabled` | `true` | Render the container securityContext |
| `app.shared.containerSecurityContext.allowPrivilegeEscalation` | `false` | Block setuid-style escalation |
| `app.shared.containerSecurityContext.readOnlyRootFilesystem` | `true` | Mount root FS read-only |
| `app.shared.containerSecurityContext.capabilities.drop` | `["ALL"]` | Linux capabilities to drop |

**`app.serviceDefaults`** scheduling: `nodeSelector` (`{}`), `tolerations` (`[]`), `affinity` (`{}`); overridable per service.

**`app.shared.nats`** + NATS credentials: mounted when `useNatsCreds: true` (default false). The Secret follows the service's `natsUser`: `<app.name>-nats-publisher-secret` (discovery, may only publish `telark.applications.*`) or `<app.name>-nats-consumer-secret` (notifier, JetStream API and acks), or `nats.existingSecrets.<user>`. The NATS server serves no monitoring port; its probes use the client port.

| Variable | Secret key / default | Description |
|---|---|---|
| `NATS_HOST` | `<release>-nats` | NATS service DNS name (templated on the release name) |
| `NATS_USER` | `username` | NATS auth user |
| `NATS_PASSWORD` | `password` | NATS auth password |

### `services.<svc>`

Per-service block. Gates default to `true` unless noted.

| Key | Default | Description |
|---|---|---|
| `enabled` | varies | Render this service's manifests |
| `name` | varies | K8s resource suffix |
| `repository` | varies | Image repo name; image = `<app.image.registry>/<repository>:<version>` |
| `version` | varies | Image tag (semver) |
| `category` | varies | Semantic grouping, rendered as the label `<name>.io/category:<category>` |
| `replicas` | `app.serviceDefaults.replicas` | Override |
| `port` | `app.serviceDefaults.port` | Override |
| `serviceType` | `app.serviceDefaults.serviceType` | Override |
| `nodePort` | unset | Fixed port when `serviceType: NodePort` (used on `ui`, the dashboard; unset = allocated by Kubernetes). See [docs/INSTALL.md](../../docs/INSTALL.md#access-the-dashboard) |
| `terminationGracePeriodSec` | `app.serviceDefaults.terminationGracePeriodSec` | Override |
| `includeResources` | `true` | Apply `app.shared.resources` |
| `includeHealthCheck` | `true` | Apply `app.shared.healthCheck` |
| `healthCheck` | unset | Merged over `app.shared.healthCheck` for this service; `ui` points all three probes at nginx's `/healthz` |
| `includeSecurity` | `true` | Apply `app.shared.podSecurityContext` + `app.shared.containerSecurityContext` (`ui` sets `false`: nginx runs as uid 101 and gets its own contexts below) |
| `podSecurityContext` / `containerSecurityContext` | unset | Rendered verbatim instead of the shared contexts; `ui` uses them (uid 101, no privilege escalation, all capabilities dropped, read-only root with `emptyDir` on `/var/cache/nginx` and `/tmp`) |
| `automountServiceAccountToken` | unset (Kubernetes default: mounted) | `false` on auth, notifier and ui, which never call the Kubernetes API, and on registry, which gets its token from `kubeApiToken`; set on both the pod and its ServiceAccount |
| `kubeApiToken` | `false` | Mount the Kubernetes API token, CA and namespace at `/var/run/secrets/kubernetes.io/serviceaccount` as an explicit projected volume, the same files automount gives; `true` on registry, whose ServiceAccount the chart binds to no role ([Registry metadata](../../docs/INSTALL.md#registry-metadata)) |
| `serviceToken` | `true` | Mount the pod's own ServiceAccount token for the audience `telark` (10 minutes, rotated by the kubelet) at `TELARK_SERVICE_TOKEN_FILE`, which the service sends to the others, and set `SESSION_COOKIE_HOST_PREFIX` (see `app.auth.passkey.origin`); `false` on ui, whose nginx only proxies browser calls and never calls a service itself |
| `signingKey` | unset; `auth` on auth, `events` on exporter and notifier | Mount that signing key's Secret as `TELARK_<KEY>_SIGNING_KEY` (see `app.security.signingKeys`) |
| `serviceAccount.create` / `serviceAccount.name` / `serviceAccount.annotations` | `create: true` | Per-service ServiceAccount control |
| `nodeSelector` / `tolerations` / `affinity` | `app.serviceDefaults.*` | Scheduling overrides |
| `useRedis` | `true` | Mount `app.shared.redis`, `REDIS_USERNAME` and `REDIS_PASSWORD`, and label the pods for Valkey's NetworkPolicy |
| `useNatsCreds` | `false` | Mount `app.shared.nats` and the NATS credentials of `natsUser` |
| `natsUser` | unset | `publisher` (discovery) or `consumer` (notifier); required with `useNatsCreds` |
| `env` | `{}` | Inline env map; values pass through `tpl` against `.Values` |
| `envFromConfigMap` | `{}` | `valueFrom: configMapKeyRef` map (external configmap) |
| `envFromSecret` | `{}` | `valueFrom: secretKeyRef` map (secret `<app.name>-<name>-secret`) |
| `volumes` / `volumeMounts` | `[]` | Pod volumes (`configMap`, `secret`, `persistentVolumeClaim`, `emptyDir`) + mounts |
| `pdb.enabled` | varies | PodDisruptionBudget |
| `autoscaling.enabled` | mode | Per-service HPA (auth/discovery/notifier/ui; never exporter or analyzer). Inherits `app.serviceDefaults.autoscaling.*`; on in `standard` and `performance`, off in `minimal` |
| `topologySpread.*` | unset | TopologySpreadConstraints |
| `imageOf` / `command` | unset | Run a second binary of another service's image instead of `repository` and `version`: `registry` runs `./registry-reader` from the discovery image |
| `egressPorts` | unset; `[443, 6443]` on `registry` | The TCP ports the registry reader's NetworkPolicy opens, the registries' and the API server's ([Registry metadata](../../docs/INSTALL.md#registry-metadata)); an empty list opens none |
| `clusterCIDRs` | unset; `["10.244.0.0/16", "10.96.0.0/12"]` on `registry` | The pod and service CIDRs the registry reader's NetworkPolicy keeps out of `egressPorts` and the ollama pod's port-443 egress keeps out of model pulls, so a redirect reaches no in-cluster service; set your cluster's ([Registry metadata](../../docs/INSTALL.md#registry-metadata)) |

#### Service identities

Image tags are `services.<svc>.version` in `values.yaml`, bumped by the release workflows.

| Service | `name` | `repository` | `category` | `enabled` |
|---|---|---|---|---|
| `exporter` | `exporter-service` | `exporter` | `persistence-manager` | `true` |
| `discovery` | `discovery-service` | `discovery` | `discovery` | `true` |
| `analyzer` | `analyzer-service` | `analyzer` | `ai-insights` | `true` |
| `notifier` | `notifier-service` | `notifier` | `event-streaming` | `true` |
| `auth` | `auth-service` | `auth` | `auth` | `true` |
| `ui` | `ui-service` | `ui` | `ui` | `true` |
| `registry` | `registry-reader` | `discovery` (`imageOf`) | `image-metadata` | `true` |

`analyzer` (Python) runs one replica with `autoscaling.enabled: false`: one worker bound to one runtime slot. `exporter` is never autoscaled either: one replica updates with `Recreate`, so any class works, and more replicas roll (`RollingUpdate`) on a shared ReadWriteMany class.

#### `services.exporter.env`

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Comma-separated exact browser origins answered with CORS headers; empty sends none (the dashboard proxies every API on its own origin). See [CORS](../../docs/INSTALL.md#cors) |
| `TELARK_SERVICE_CALLERS` | `auth=…,discovery=…,notifier=…,analyzer=…` (tpl, `telark.serviceCallers`) | The ServiceAccount whose token the exporter takes as each calling service, as `<service>=<ServiceAccount>` pairs; follows `services.<svc>.serviceAccount.name`. One ServiceAccount listed for two services stops the exporter at start. See [Service identities](../../docs/security/README.md#service-identities) |
| `SNAPSHOTS_PATH` | `/snapshots` | Filesystem mount path for snapshot files |
| `SNAPSHOTS_PVC_NAME` | `{{ .Values.app.name }}-exporter-snapshots-pvc` (tpl), plus a storage suffix after a class change | PVC backing snapshot storage |
| `SNAPSHOTS_PVC_NAMESPACE` | `{{ .Values.app.namespace }}` (tpl) | Namespace of the snapshots PVC |
| `REPORTS_PVC_NAME` | `{{ .Values.app.name }}-exporter-reports-pvc` (tpl), plus a storage suffix after a class change | PVC backing report storage, whose capacity `GET reports/storage` reports |
| `REPORTS_PVC_NAMESPACE` | `{{ .Values.app.namespace }}` (tpl) | Namespace of the reports PVC |
| `EXPORTER_K8S_CLIENT_QPS` | `50` | K8s client QPS; sized for CRD-write fanout (10× client-go default) |
| `EXPORTER_K8S_CLIENT_BURST` | `100` | K8s client burst |
| `EXPORTER_LIST_RENDER_CONCURRENCY` | `2` | List renders running at once per list route. Concurrent requests for the same list share one render; a request waits for a slot up to its 20 s list deadline, then gets 503 with `Retry-After` |
| `SNAPSHOT_GC_INTERVAL_SEC` | `3600` | Sweep the snapshot PVC for files no Application CR references and older than 1 h (`minimal` 7200, `performance` 900; `0` = off). One replica sweeps per interval. Also drives the reports orphan sweep; `0` disables both |
| `REPORTS_PATH` | `/reports` | Filesystem mount path for protection plan report files |
| `BOOTSTRAP_ADMIN` | `{{ .Values.app.auth.bootstrap.admin }}` (tpl) | Same email as auth; a session may not create or edit a user with it (403), see [First admin](../../docs/INSTALL.md#2-first-admin) |
| `BOOTSTRAP_DEVICE_BOUND_ONLY` | `{{ dig "auth" "bootstrap" "deviceBoundOnly" false .Values.app }}` (tpl, `false` on a `--reuse-values` upgrade from 0.2.x) | `true`: the bootstrap account takes no passkey that can be synced; empty is off, and a value that isn't a boolean stops the exporter at start. See [Device-bound bootstrap passkeys](../../docs/INSTALL.md#device-bound-bootstrap-passkeys) |
| `SESSION_EXPIRY` | `{{ dig "auth" "env" "SESSION_EXPIRY" "" .Values.services }}` (tpl, empty on a `--reuse-values` upgrade from 0.2.x) | Auth's session lifetime in hours, read from `services.auth.env.SESSION_EXPIRY`: the exporter refuses a bootstrap account session that lasts longer. Empty means 24, and a value that isn't a whole number of hours, at least 1, stops the exporter at start. See [Upgrade notes](../../docs/INSTALL.md#upgrade-notes) |
| `AUTH_REQUEST_RETENTION_DAYS` | `30` | Age in days at which the exporter deletes `AuthRequest` objects (a whole number, at least 1). See [AuthRequest objects](../../docs/INSTALL.md#authrequest-objects) |
| `OIDC_TRUST_SECRET_NAME` | `{{ include "telark.oidcTrustSecretName" . }}` (tpl) | Secret the exporter writes the pinned OIDC keys to; follows `app.auth.oidc.existingSecret` |

#### `services.discovery.env`

K8s client + informers:

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Comma-separated exact browser origins answered with CORS headers; empty sends none (the dashboard proxies every API on its own origin). See [CORS](../../docs/INSTALL.md#cors) |
| `TELARK_SERVICE_CALLERS` | `discovery=…,notifier=…,registry=…` (tpl, `telark.serviceCallers`) | The ServiceAccounts whose tokens discovery takes: on its application reset the notifier's, and another replica's forwarding a reset to the leader; on its two registry routes the registry reader's, while `services.registry.enabled`. A disabled service is left out |
| `DISCOVERY_K8S_CLIENT_QPS` | `100` | K8s client QPS; above 50/100 default to absorb snapshot LIST fanout on busy clusters |
| `DISCOVERY_K8S_CLIENT_BURST` | `200` | K8s client burst |
| `DISCOVERY_ROLLBACK_K8S_CLIENT_QPS` | `100` | Rollback controller's own K8s client QPS (its own bucket, sized like the shared one), so informer/prewarm traffic never queues a rollback's apply calls |
| `DISCOVERY_ROLLBACK_K8S_CLIENT_BURST` | `200` | Rollback controller's own K8s client burst |
| `DISCOVERY_INFORMER_RESYNC_SEC` | `600` | Base informer resync interval |
| `DISCOVERY_ROLLBACK_INFORMER_RESYNC_SEC` | `600` | Rollback informer resync interval |
| `DISCOVERY_INFORMER_RESYNC_JITTER_FRACTION` | `0.2` | ±jitter applied per replica to spread resyncs and avoid LIST stampedes |
| `DISCOVERY_INFORMER_COALESCING_WINDOW_SEC` | `5` | Event coalescing window |
| `DISCOVERY_INFORMER_COALESCING_MAX_WAIT_SEC` | `10` | Max wait before a forced flush |
| `DISCOVERY_COALESCE_BUFFER_MAX_ENTRIES` | `500` | Coalescing buffer cap |
| `DISCOVERY_SNAPSHOT_FETCH_TIMEOUT_MS` | `5000` | Per-resource K8s GET deadline during snapshot assembly; raise it on clusters with high apiserver tail latency |

Coordination (leader election + claim queue):

| Variable | Default | Description |
|---|---|---|
| `COORDINATION_BATCH_SIZE` | `10` | Items processed per coordination batch |
| `COORDINATION_BATCH_BLOCK_SEC` | `2` | Max time to wait while filling a batch |
| `COORDINATION_MAX_RETRY_ATTEMPTS` | `5` | Max retries per claim |
| `COORDINATION_LOCK_TTL_SEC` | `120` | Distributed lock TTL |
| `COORDINATION_LOCK_HEARTBEAT_SEC` | `30` | Lock heartbeat interval |
| `COORDINATION_ELECTION_TTL_SEC` | `15` | Leader election lease TTL |
| `COORDINATION_ELECTION_RENEW_SEC` | `5` | Leader renewal interval |
| `COORDINATION_DEDUP_TTL_SEC` | `60` | Dedup key TTL |
| `COORDINATION_STALE_CLAIM_MIN_IDLE_SEC` | `300` | Min idle period before a claim is eligible for the stale sweep |
| `COORDINATION_STALE_CLAIM_INTERVAL_SEC` | `60` | Stale-claim sweep interval |
| `COORDINATION_SHUTDOWN_CLEANUP_TIMEOUT_SEC` | `45` | Graceful shutdown cleanup deadline |

Redis client (service-specific override of the shared defaults):

| Variable | Default | Description |
|---|---|---|
| `REDIS_RETRY_INTERVAL_SEC` | `5` | Retry backoff base |
| `REDIS_MAX_WAIT_SEC` | `180` | Total wait cap before failing the Redis op |
| `REDIS_PING_TIMEOUT_SEC` | `2` | Per-ping timeout |

Snapshot writer + protection plan:

| Variable | Default | Description |
|---|---|---|
| `SNAPSHOT_WRITE_MAX_ATTEMPTS` | `5` | Retries on snapshot write failure |
| `SNAPSHOT_WRITE_RETRY_INTERVAL_SEC` | `2` | Retry interval |
| `PROTECTION_PLAN_TICK_INTERVAL_SEC` | `31` | Protection-plan evaluator tick cadence |
| `PROTECTION_PLAN_REPORT_MAX_VIOLATIONS` | `5000` | Bounds the per-plan report ledger (`minimal` 2000); rows beyond the report's size budget are dropped oldest-first and flagged |
| `PROTECTION_PLAN_REPORT_CHECKPOINT_SEC` | `900` | Report checkpoint cadence (`minimal` 1800); clamped to 60–1800 so it always stays below the 1 h Event retention |

Force-sync queue:

| Variable | Default | Description |
|---|---|---|
| `FORCE_SYNC_WORKERS` | `6` | Concurrent force-sync worker count on the leader (`minimal` 2, `performance` 12) |
| `REDIS_POOL_SIZE` | `20` | Redis connection pool. On the leader the operations-stream consumer and each force-sync worker hold a connection in a blocking read, so the pool stays well above the worker count (`performance` 24) |
| `FORCE_SYNC_STREAM_MAX_LEN` | `5000` | Redis stream length cap |
| `FORCE_SYNC_DEDUP_TTL_SEC` | `600` | Dedup key TTL |
| `FORCE_SYNC_JOB_TIMEOUT_SEC` | `300` | Per-job deadline |
| `FORCE_SYNC_MAINTENANCE_INTERVAL_SEC` | `60` | Maintenance loop interval |
| `FORCE_SYNC_PEL_IDLE_RECLAIM_SEC` | `60` | PEL idle threshold for reclaim |
| `FORCE_SYNC_ACK_RETENTION_SEC` | `3600` | Ack-id retention window |

Auto-cleanup of empty application CRDs:

| Variable | Default | Description |
|---|---|---|
| `DISCOVERY_AUTO_CLEANUP_ENABLED` | `"true"` | Master switch. `false` = detector goroutine never runs (zero overhead). |
| `DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED` | `"true"` | Action gate. `false` = dry-run (logs intent only). `true` = destructive cleanup (Valkey purge, snapshot dir removal, CRD delete). |
| `DISCOVERY_AUTO_CLEANUP_CYCLE_INTERVAL_SEC` | `60` | Detector wake interval; each cycle lists every application once (`performance` 120) |
| `DISCOVERY_AUTO_CLEANUP_EMPTY_CYCLES_REQUIRED` | `2` | Consecutive empty cycles before a CRD becomes cleanup-eligible |
| `DISCOVERY_AUTO_CLEANUP_GRACE_PERIOD_SEC` | `0` | Wall-clock floor from first-empty observation to eligibility; `0` = none |
| `DISCOVERY_IMAGES_INTERVAL_SEC` | `300` | Seconds between two passes of the [image inventory](../../docs/INSTALL.md#image-inventory), held to 60–3600; `0` = off |
| `DISCOVERY_IMAGES_RETENTION_HOURS` | `168` | Hours a version no pod runs stays in the inventory, held to 1–720 |
| `DISCOVERY_IMAGES_USAGE_SAMPLE_SEC` | `60` | Seconds between two usage samples for the [version comparison](../../docs/INSTALL.md#image-usage-and-version-comparison), held to 30–600; `0` = off |
| `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS` | `14` | Days an hourly usage rollup is kept, held to 2–21 |
| `DISCOVERY_IMAGES_USAGE_DAILY_DAYS` | `90` | Days a daily usage rollup is kept, held to 7–365 |
| `DISCOVERY_IMAGES_USAGE_MAX_SERIES` | `2000` | Most usage series (one container of one workload on one digest) kept in Valkey, held to 100–20000 |
| `DISCOVERY_KUBELET_INSECURE_TLS` | `false` | `true` skips the check of each kubelet's serving certificate, for self-signed ones (minikube, kind). Weaker: see [Kubelet reads](../../docs/INSTALL.md#kubelet-reads) |
| `DISCOVERY_KUBELET_READER_SA` | `telark-kubelet-reader-sa` (tpl) | The ServiceAccount whose short-lived tokens the [kubelet reads](../../docs/INSTALL.md#kubelet-reads) send, which may only get `nodes/stats` and `nodes/metrics`; empty turns the reads off |

Misc:

| Variable | Default | Description |
|---|---|---|
| `REST_EXPORTER_DURATION_LOG_ENABLED` | `"true"` | Log REST → exporter call durations |
| `REST_EXPORTER_DURATION_LOG_DEDUP_SEC` | `10` | Dedup window for the duration logs |
| `SELF_MONITORING_ENABLED` | `{{ .Values.app.selfMonitoring.enabled }}` (tpl) | Set from `app.selfMonitoring.enabled`; `false` excludes Telark's own namespace from discovery. See [Self-monitoring](../../docs/INSTALL.md#self-monitoring) |

Insights page index (see [Insights page](#insights-page)):

| Variable | Default | Description |
|---|---|---|
| `INSIGHTS_INDEX_REFRESH_SEC` | `15` | Incremental index refresh interval (documents written since the last refresh). Keep it well under 60 s: the dashboard asks for fresh reads for 60 s after a user's triage, then relies on this refresh |
| `INSIGHTS_INDEX_RESYNC_SEC` | `300` | Full membership resync; drops expired or deleted documents |
| `INSIGHTS_STALE_AFTER_SEC` | `86400` | An active insight not seen for this long shows as `stale` |

#### `services.analyzer.env`

The analyzer's on/off switch, model and auto-analyze setting live on the TelarkConfig CR (set in Settings; a fresh install seeds it on, with `granite4:350m-h` and auto-analyze off, and an existing CR is never rewritten); only runtime limits live here. Probes use the shared `/api/v1/status/{live,ready}` paths; readiness fails while Valkey is unreachable.

| Variable | Default | Description |
|---|---|---|
| `REDIS_POOL_SIZE` | `10` | Redis client connection pool size |
| `OLLAMA_HOST` | `app.ollama.runtimeUrl`, else `http://<release>-ollama:11434` (tpl) | Model runtime URL |
| `CORS_ALLOWED_ORIGINS` | `""` | Comma-separated exact browser origins answered with CORS headers; empty sends none (the dashboard proxies the analyzer on its own origin). See [CORS](../../docs/INSTALL.md#cors) |
| `OLLAMA_AUTO_PULL` | `{{ .Values.app.ollama.autoPull }}` (tpl) | Pull a missing model on demand |
| `RUNTIME_MEMORY_REQUEST` / `RUNTIME_VOLUME_SIZE` / `RUNTIME_GPU` | `ollama.resources.requests.memory` / `ollama.persistentVolume.size` / `ollama.ollama.gpu.enabled` (tpl) | The bundled runtime's size, from which the analyzer tells how each model fits. Empty with `app.ollama.runtimeUrl` or without the runtime, and the volume size also with an `existingClaim`: fits are then unknown |
| `ANALYZER_MODE` | `fast` | `fast` = rules + one short narration; `deep` = the multi-step tool loop (4+ vCPU or GPU) |
| `ANALYZER_NUM_THREAD` | `2` | Threads per model request; = `ollama.resources.limits.cpu`, never above the node's vCPU (oversubscription makes a run minutes long) |
| `ANALYZER_NARRATE_TIMEOUT_SEC` | `45` | Fast mode: timeout of the narration call; on timeout the rule text stays |
| `ANALYZER_MAX_STEPS` | `8` | Deep mode: model turns per analysis |
| `ANALYZER_MAX_TOOL_CALLS` | `8` | Deep mode: read-only tool calls per analysis |
| `ANALYZER_TOOL_RESULT_MAX_BYTES` | `2048` | Tool output cap; keeps the context small |
| `ANALYZER_WALL_SEC` | `480` | Deep mode: hard time limit per analysis |
| `ANALYZER_LOOP_TIMEOUT_SEC` | `120` | Deep mode: per model call; covers a cold load |
| `ANALYZER_EMIT_TIMEOUT_SEC` | `180` | Deep mode: timeout of the final structured answer |
| `ANALYZER_CHARS_PER_TOKEN` | `3.5` | Token estimate for the context fit check |
| `ANALYZER_CONTEXT_TOKENS` | `4096` | Must match `OLLAMA_CONTEXT_LENGTH`; deep: `8192` |
| `ANALYZER_QUEUE_MAX` | `100` | Pending jobs before Analyze answers 429 |
| `ANALYZER_AUTO_COOLDOWN_SEC` | `600` | Per-app gap between incident analyses |
| `ANALYZER_MANUAL_COOLDOWN_SEC` | `60` | Per-app gap between manual analyses |
| `ANALYZER_CONFIG_POLL_SEC` | `30` | How often Settings are re-read |
| `ANALYZER_REVIEW_INTERVAL_SEC` | `7200` | Each app is re-reviewed at most this often by the sweep; `0` = no sweep (Analyze still reviews) |
| `ANALYZER_REVIEW_TICK_SEC` | `120` | Sweep wake interval |
| `ANALYZER_REVIEW_APPS_PER_MIN` | `20` | Sweep rate limit (`minimal` 10, `performance` 60) |
| `ANALYZER_REVIEW_WORKLOADS_MAX` | `10` | Workloads reviewed per app; the rest keep their cards untouched |
| `ANALYZER_USAGE_MIN_SAMPLES` | `12` | Usage samples required before usage rules fire |
| `ANALYZER_USAGE_MIN_SPAN_SEC` | `43200` | Time those samples must span |
| `ANALYZER_CHANGE_VELOCITY_PER_DAY` | `20` | 7-day average changes per day that flags an app as changing very often |
| `ANALYZER_CHANGE_RISK_MIN_SPAN_SEC` | `259200` | Change history an app needs before change-rate rules apply |
| `ANALYZER_PRODUCTION_PATTERN` | `(^\|[-_.])(prod\|production\|prd)($\|[-_.])` | Case-insensitive regex; an app is production when a namespace or a covering plan's environment matches it; per-workload rules (replicas, disruption budget, digest pinning) use the workload's own namespace. An invalid regex fails the pod at start |

RBAC: the analyzer ClusterRole is read-only (`get`, `list`). Besides pods, events and workloads (incident analysis), setup reviews list four kinds per app namespace: `services` (selectors that match no pod, exposure), `policy/poddisruptionbudgets` (missing or blocking budgets), `autoscaling/horizontalpodautoscalers` (autoscaling limits and conflicts) and `networking.k8s.io/networkpolicies` (namespaces without a policy). It never reads ConfigMaps, Secrets, nodes, metrics or RBAC objects, and never writes. When one of these lists answers 403, its rule category is skipped (no card created or resolved) and a warning is logged.

#### Analyzer runtime (ollama)

`ollama.enabled=true` installs the ollama subchart as the analyzer's model runtime. It is off by default: without a runtime the analyzer still decides every insight on its rules, and Settings → Insights shows the commands that install it (`telark insights enable` first, Helm as the alternative). A NetworkPolicy admits only the analyzer pods on port 11434 and allows HTTPS egress only while `app.ollama.autoPull=true`. The chart pulls no model at start: `ollama.ollama.models.pull` stays empty, because the subchart pulls in a `postStart` hook that ignores `app.ollama.autoPull`, and a failed pull there restarts the container in a loop. With `app.ollama.autoPull=true` and the analyzer enabled (the fresh-install default), the analyzer pulls the model chosen in Settings (default `granite4:350m-h`, 366 MB) at its first config poll when the runtime lacks it, retrying every `ANALYZER_CONFIG_POLL_SEC`; until the pull finishes, a fast-mode analysis keeps the rule text and skips the narration. Models live on a volume with `helm.sh/resource-policy: keep`, so they survive pod restarts, disabling and uninstalling. Its 6Gi (on the cluster's default class) hold the default model plus any one catalog model, since a model switch deletes the other catalog models (never on a `runtimeUrl` you run); use 20Gi to trial 8B models.

Sizing does not follow `app.mode`: Helm resolves a subchart's values before the mode preset applies, so `ollama.resources` is one value for every mode. The default (requests `250m` / `1536Mi`, limit cpu `2`) is the CPU tiny profile below. Measured with `granite4:350m-h` loaded at a 4k context, ollama holds about 1Gi and idles near 0 CPU, and a narration bursts to the 2-core limit for a few seconds. The low request lets `minimal` fit one 2 vCPU / 8 GiB node; raise it with the profile values on bigger nodes.

How a run works (`ANALYZER_MODE=fast`, default): the analyzer reads the app's overview, change history, workload status and warning events, and deterministic rules turn them into insight cards within about 2 s. One short schema-constrained model call then rewrites only their title and summary; if it fails or times out, the rule text stays and the run still completes ("rules only"). `ANALYZER_MODE=deep` runs the multi-step tool loop instead.

Profiles (one slot). `telark insights enable --profile tiny|cpu4|cpu8|gpu` sets one on the installed release, every other value kept ([CLI](../../docs/CLI.md#telark-insights)): `ollama.resources`, `ollama.ollama.gpu.enabled` and `ANALYZER_NUM_THREAD`. `cpu8` requests cpu 2 and memory 8Gi with a cpu limit of 8. Mode, context and wall time stay Helm values, so the `gpu` profile sets only the first three values of the GPU / deep row. When a model doesn't fit, Settings shows the profile's command and its Helm equivalent:

| Profile | Model | Requests | Limits | Values | Latency |
|---|---|---|---|---|---|
| CPU tiny (default) | `granite4:350m-h` | cpu 250m, memory 1536Mi | cpu 2 | chart defaults | p50 3 s, p95 7 s per rewrite |
| CPU 4 vCPU | `qwen3:1.7b` | cpu 1, memory 4Gi | cpu 4 | `ollama.resources.requests.cpu=1`, `ollama.resources.requests.memory=4Gi`, `ollama.resources.limits.cpu=4`, `services.analyzer.env.ANALYZER_NUM_THREAD=4` | 20–45 s |
| GPU / deep | `qwen3:4b-instruct` | cpu 1, memory 3Gi, `nvidia.com/gpu` 1 | cpu 2, `nvidia.com/gpu` 1 | `ollama.resources.requests.cpu=1`, `ollama.resources.requests.memory=3Gi`, `ollama.ollama.gpu.enabled=true`, `ANALYZER_MODE=deep`, `ANALYZER_CONTEXT_TOKENS=8192` and `OLLAMA_CONTEXT_LENGTH=8192`, `ANALYZER_WALL_SEC=480` | minutes on CPU; seconds on GPU |

Models (the Settings model picker offers only these, grouped by size and marked with how each fits the runtime, and the analyzer pulls only these tags). The table is generated from the analyzer's catalog (`make models-docs`). Memory is what the model holds once loaded: up to the runtime's request it fits, up to twice the request it is tight (the pod has no memory limit), and beyond that Settings asks before installing it. A model that needs a GPU the runtime lacks, or more room than the volume has beside the default model, can't be installed (`POST runtime/pull` answers 409 `insufficient_disk`). The ID is the first 12 hex digits of the manifest digest each tag had when its license was checked, as `ollama list` shows it: a different ID means the tag has moved, and Settings says so. Fast mode accepts any installed model; deep mode requires the `tools` capability:

<!-- models:start -->
| Model | License | Download | Memory | ID | Note |
|---|---|---|---|---|---|
| `granite4:350m-h` | Apache-2.0 | 366 MB | 1.0 GiB | `7145075ed3d6` | Default; CPU tiny |
| `granite4:350m` | Apache-2.0 | 708 MB | 0.9 GiB | `5eee845b49c4` | CPU tiny; the default before 0.3.0 |
| `qwen3:1.7b` | Apache-2.0 | 1.4 GB | 2.4 GiB | `8f68893c685c` | CPU 4 vCPU; better prose |
| `qwen3:4b-instruct` | Apache-2.0 | 2.5 GB | 3.6 GiB | `0edcdef34593` | GPU / deep |
| `qwen2.5:7b` | Apache-2.0 | 4.7 GB | 8.0 GiB | `845dbda0ea48` | Deprecated: kept for installs that run it, no longer offered |

Never pulled, and checking one in Settings shows a license warning: `qwen2.5:3b` (Qwen Research (non-commercial)), `command-r7b` (CC-BY-NC-4.0 (non-commercial)), `exaone3.5` (EXAONE AI Model License (non-commercial)), `exaone-deep` (EXAONE AI Model License (non-commercial)), `codestral` (Mistral AI Non-Production License).
<!-- models:end -->

Modes:

- **Connected** (`app.ollama.autoPull=true`): the analyzer pulls the chosen model; the ollama pod gets port-443 egress outside `services.registry.clusterCIDRs` (set your cluster's pod and service CIDRs there). On Cilium or Calico you can narrow it with an FQDN policy (e.g. `CiliumNetworkPolicy` `toFQDNs: registry.ollama.ai`).
- **Air-gapped** (`app.ollama.autoPull=false`): no pulls, no HTTPS egress; provide the model one of two ways:
  - **Pre-seeded volume:** `ollama.persistentVolume.existingClaim=<pvc>`, a claim whose root holds `models/` (blobs and manifests) copied from `~/.ollama/models` on a connected machine.
  - **Baked image:** build `FROM ollama/ollama:0.40.17` with `COPY models /models`, then set `ollama.image.repository` / `ollama.image.tag`, `ollama.persistentVolume.enabled=false` and add `{name: OLLAMA_MODELS, value: /models}` to `ollama.extraEnv` (a values file replaces the whole list, so copy the chart's entries too). Never bake under `/root/.ollama`: the subchart always mounts a volume there, which hides the model.
- **Self-hosted endpoint** (`app.ollama.runtimeUrl=http://<host>:11434`, with `ollama.enabled` left `false`): the analyzer talks to an Ollama you run (for example on a GPU host). It must speak the Ollama API; no key, no Secret. No ollama NetworkPolicy is rendered; the analyzer pod's egress follows your cluster's policies. Set `ANALYZER_NUM_THREAD` to that host's cores.

Memory: `ollama.resources` has no memory limit on purpose. Ollama computes free memory as the cgroup limit minus usage, and usage counts the page cache of pulled model files, so any limit eventually refuses model loads. Without a limit it reads the node's cache-aware available memory; `OLLAMA_KEEP_ALIVE=-1` keeps the loaded model resident. The pod is Burstable, and the 1536Mi request still reserves memory. For Guaranteed QoS set requests = limits with memory ≥ 3 × model size + 1Gi and re-check after every pull. Deleting unused models (`DELETE /api/delete`) frees the cache.

Security: ollama runs with no privilege escalation, no capabilities, the `RuntimeDefault` seccomp profile and a read-only root filesystem. It stays root: the image keeps its models and key under `/root/.ollama`, where the volume mounts, and an existing volume's root-owned files would need an `fsGroup` change that NFS-backed classes ignore. With the bundled runtime the namespace therefore meets Pod Security `baseline`, not `restricted`.

#### Recommendations

Besides incidents, the analyzer reviews each app's setup with deterministic rules (reliability, resources, scaling, security, images, config, networking, change risk, protection, multi-namespace consistency) and shows the findings as recommendation cards on the Insights page (per app: `/insights?app=<namespace>/<name>`). Reviews never call the model.

- **When:** after every analysis run (skipped while jobs are queued), and from a sweep every `ANALYZER_REVIEW_TICK_SEC`: apps whose generation changed first, then any app not reviewed for `ANALYZER_REVIEW_INTERVAL_SEC`, at most `ANALYZER_REVIEW_APPS_PER_MIN` (`minimal` 10, `standard` 20, `performance` 60). The sweep yields to queued analyses and runs only while the analyzer is enabled in Settings. `ANALYZER_REVIEW_INTERVAL_SEC=0` stops the sweep; Analyze still reviews its app.
- **Production:** for apps matching `ANALYZER_PRODUCTION_PATTERN`, single-replica and missing-budget findings are raised to warning and the protection-plan rules apply.
- **Usage:** usage rules (near limit, over/under-provisioned) need `ANALYZER_USAGE_MIN_SAMPLES` hourly samples over `ANALYZER_USAGE_MIN_SPAN_SEC`, read from discovery's [usage rollups](../../docs/INSTALL.md#image-usage-and-version-comparison); without metrics-server, or with the sampler off, they stay silent.

A rule fires only when its reads were complete; a failed or truncated read neither creates nor resolves cards. Contributors on insights can dismiss recommendations and acknowledge any card, unless a role denies `insights.triageinsights.deny`. Liveness or startup failures with restarts are reported as `crashloop`, not `probe_failure`.

#### Insights page

The dashboard's Insights page lists every app's incidents and recommendations: discovery filters and pages them in a fixed order (`GET /api/v1/insights/get`, Read on insights, excluded namespaces hidden) and the dashboard sorts and groups them. Each discovery replica keeps an in-memory index refreshed every `INSIGHTS_INDEX_REFRESH_SEC` from the analyzer's index key, so requests never touch Valkey and the page stays readable while the analyzer is off. Until the first load the route answers 503. Environments come from the protection plans that cover each app.

#### `services.notifier.env`

| Variable | Default | Description |
|---|---|---|
| `NOTIFIER_APPLY_WORKERS` | `8` | Concurrent apply workers; an application always maps to the same worker, so its updates stay ordered (`minimal` 2, `performance` 32) |
| `WEBHOOK_TARGETS_FILE` | `/etc/telark/webhooks/targets.json` | Where the notifier reads the webhook targets, the mounted `app.webhooks` Secret. See [Webhooks](../../docs/INSTALL.md#webhooks) |

Also inherits `app.shared.redis`, `app.shared.nats` and the NATS consumer credentials (`natsUser: consumer`).

#### `services.auth.env`

Redis:

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Comma-separated exact browser origins answered with CORS headers; empty sends none (the dashboard proxies every API on its own origin). See [CORS](../../docs/INSTALL.md#cors) |
| `REDIS_DB` | `1` | Redis DB index |
| `REDIS_RETRY_INTERVAL_SEC` | `2` | Retry backoff base |
| `REDIS_MAX_WAIT_SEC` | `180` | Total wait cap before failing the Redis op |
| `REDIS_PING_TIMEOUT_SEC` | `3` | Per-ping timeout |

Bootstrap (templated from `app.auth.bootstrap`):

| Variable | Source | Description |
|---|---|---|
| `BOOTSTRAP_ADMIN` | `{{ .Values.app.auth.bootstrap.admin }}` | The bootstrap admin's email; an auth request (`telark auth enroll`) marks it `bootstrap: true` until an account is pinned, then opens a request ([Recovery requests](../../docs/INSTALL.md#recovery-requests)); bare-email passkey registration refuses it, and OIDC and self-registration never grant it Admin |

WebAuthn / passkey (templated from `app.auth.passkey`):

| Variable | Source | Description |
|---|---|---|
| `RP_ID` | `{{ .Values.app.auth.passkey.id }}` | Relying Party identifier; empty follows the request host |
| `RP_NAME` | `{{ .Values.app.auth.passkey.name }}` | Display name shown to the user |
| `RP_ORIGIN` | `{{ .Values.app.auth.passkey.origin }}` | Allowed origin(s), comma-separated; empty follows the request `Origin` |
| `ENROLL_INVITE_TTL_SEC` | inline (`"3600"`) | Lifetime (seconds) of an enrollment link created from Members (an auth request's link always lives 10 minutes); a new link revokes the previous one. See [Enrollment links](../../docs/INSTALL.md#enrollment-links) |
| `CHALLENGE_TIMEOUT` | inline (`"60"`) | Challenge TTL (seconds) |
| `SESSION_EXPIRY` | inline (`"24"`) | Session TTL (hours); the exporter reads the same value and bounds the bootstrap account's sessions by it |

Sign-in rate limits, per minute on each public start (passkey sign-in and registration, auth request approval, Google nonce), then 429 with `Retry-After: 60` ([Sign-in rate limits](../../docs/INSTALL.md#sign-in-rate-limits)):

| Variable | Default | Description |
|---|---|---|
| `RATE_LIMIT_PER_CLIENT` | `30` | Starts per client |
| `RATE_LIMIT_GLOBAL` | `3000` | Starts over all clients |
| `RATE_LIMIT_TRUSTED_HOPS` | `1` with `ingress.enabled` or `gateway.enabled`, else `0` | Proxies in front of the ui that append to `X-Forwarded-For`: the client is the entry this many from the right. Add one per L7 proxy in front of the ingress or gateway |

OIDC trust keys (mounted from the Secret named by `app.auth.oidc.existingSecret`, else `<fullname>-oidc-trust-secret`):

| Variable | Default | Description |
|---|---|---|
| `OIDC_TRUST_FILE` | `/etc/telark/oidc/googleJwkJson` | Pinned Google JWK set, re-read when it changes; used when the TelarkConfig disallows egress |

Cleanup controllers + queue:

| Variable | Default | Description |
|---|---|---|
| `RECONCILE_TICK_SECONDS` | `5` | Reconciler tick interval |
| `RECONCILE_PASS_DEADLINE_SECONDS` | `30` | Per-pass deadline |
| `CLEANUP_WORKERS_PER_TYPE` | `2` | Workers per cleanup type |
| `REDIS_POOL_SIZE` | `16` | Redis connection pool. Each cleanup worker (three types) holds a connection in a blocking read, so the pool stays well above the worker total (`performance` 24) |
| `CLEANUP_STREAM_MAXLEN` | `10000` | Cleanup stream length cap |
| `CLEANUP_LAG_ALERT_THRESHOLD` | `500` | Lag threshold for alerts |
| `CLEANUP_SWEEPER_INTERVAL_SECONDS` | `60` | Sweeper interval |
| `CLEANUP_JOB_MAX_ATTEMPTS` | `5` | Max retries per cleanup job |
| `CLEANUP_DEDUP_TTL_SECONDS` | `600` | Dedup key TTL |
| `CLEANUP_XCLAIM_MIN_IDLE_SECONDS` | `60` | XCLAIM min idle threshold |
| `CLEANUP_LIST_TIMEOUT_SECONDS` | `10` | List op timeout |
| `CLEANUP_PATCH_TIMEOUT_SECONDS` | `5` | Patch op timeout |
| `CLEANUP_MAX_CONCURRENT_PATCHES` | `4` | Concurrent patch cap |
| `RECONCILE_BACKOFF_INITIAL_SECONDS` | `5` | Initial backoff for failed reconciles. Also paces a cleanup worker after a failed stream read or reclaim: it doubles from this value up to the lower of `RECONCILE_BACKOFF_MAX_SECONDS` and `CLEANUP_XCLAIM_MIN_IDLE_SECONDS` (60 s by default), and resets on the first good pass |
| `RECONCILE_BACKOFF_MAX_SECONDS` | `300` | Max backoff cap |

#### `services.ui.env`

No env.

#### `services.registry.env`

The registry reader reads image metadata from the registries ([Registry metadata](../../docs/INSTALL.md#registry-metadata)). It uses no Valkey (`useRedis: false`) and one replica.

| Variable | Default | Description |
|---|---|---|
| `REGISTRY_READER_INTERVAL_SEC` | `30` | Seconds between two cycles, each reading at most one image per registry, held to 10–3600 |
| `REGISTRY_READER_DOCKER_HUB_GAP_SEC` | `600` | Seconds between two Docker Hub reads, which count against the pull quota the nodes share; at most 86400, `0` = no gap |

Discovery's `DISCOVERY_REGISTRY_READER_SA` is rendered from this block: the ServiceAccount Settings > Images names in its grant commands, empty while the reader is off.
