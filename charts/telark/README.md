# telark

Helm chart for [Telark](https://telark.io), a protection gate for Kubernetes applications. It installs Telark's services (exporter, discovery, auth, analyzer and the dashboard) and, by default, Kyverno, Valkey and metrics-server, plus Ollama on request (`ollama.enabled=true`).

## Install

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com
```

Set your own admin email: the chart ships none and refuses to render without one. The exporter's volume comes from the cluster's default StorageClass ([Exporter storage](../../docs/CONFIGURATION.md#exporter-storage)). Prerequisites, first sign-in, exposure, upgrades and uninstall are in the [install guide](../../docs/INSTALL.md), a guided first run in [Getting started](../../docs/getting-started.md).

To use a Kyverno you already run (1.18 or later), add `--set kyverno.enabled=false` ([Install](../../docs/INSTALL.md#1-install) has what it needs and what changes). `--set metrics-server.enabled=false` leaves out the bundled metrics-server.

`app.mode` sizes the services: `minimal` suits evaluation and demos, `standard` production, and `performance` large clusters with a high change rate ([Sizing modes](../../docs/CONFIGURATION.md#sizing-modes)).

### Upgrade order

When CRDs are managed out of band (`crds.enabled=false`), upgrade `telark-crds` before `telark`: an older CRD rejects or silently prunes fields the services write.

## Known limitations

See [Known limitations](../../docs/INSTALL.md#known-limitations) in the install guide.

## Values reference

The tables below explain the values that matter. [VALUES.md](VALUES.md) is the generated index of every key, type and default (`make values-docs`, drift-checked in CI).

### Top-level

| Key | Default | Description |
|---|---|---|
| `global.imagePullSecrets` | `[]` | Pull secrets for every pod, the subcharts' included |
| `crds.enabled` | `true` | Install CRDs (the telark-crds subchart) with the app; `false` to manage them out of band |
| `monitoring.serviceMonitor.enabled` | `false` | Emit a Prometheus-Operator ServiceMonitor. No service serves `/metrics`, so keep it off. See [Monitoring](../../docs/CONFIGURATION.md#monitoring-prometheus) |
| `monitoring.serviceMonitor.labels` | `{}` | Labels matching Prometheus's `serviceMonitorSelector` (usually `release: <name>`) |
| `monitoring.serviceMonitor.path` / `interval` | `/metrics` / `30s` | Scrape path / interval |
| `ingress.enabled` | `false` | Ingress for the dashboard (routes to `ingress.service`, default `ui`). See [docs/INSTALL.md](../../docs/INSTALL.md#access-the-dashboard) |
| `ingress.className` / `host` / `path` / `pathType` / `tls` / `annotations` | see values | Ingress routing + TLS |
| `gateway.enabled` | `false` | Gateway API `HTTPRoute` for the dashboard, instead of the Ingress (routes to `gateway.service`, default `ui`). See [docs/INSTALL.md](../../docs/INSTALL.md#access-the-dashboard) |
| `gateway.parentRefs` / `hostnames` / `annotations` | `[]` / `[]` / `{}` | Gateways to attach to (entries take `name`, `namespace`, `sectionName`), hostnames the route matches, HTTPRoute annotations |
| `valkey.resources` | requests `100m` / `128Mi`, limits `500m` / `512Mi` | Valkey sizing, identical in every mode. Valkey never evicts: raise the memory limit as applications grow. See [docs/CONFIGURATION.md](../../docs/CONFIGURATION.md#subcharts) |
| `valkey.persistence.size` | `2Gi` | Valkey's claim, kept on uninstall (`keepOnUninstall`). See [docs/CONFIGURATION.md](../../docs/CONFIGURATION.md#subcharts) |
| `valkey.extraConfig` | append-only file, no snapshots, hourly TLS reload | Lines appended to `valkey.conf`. The copy from Redis seeds the append-only file, so keep `appendonly yes` |
| `valkey.serviceAccount.name` | `telark-valkey` | The ServiceAccount Telark renders for Valkey, with `global.imagePullSecrets` on it and no token |

### `app`

| Key | Default | Description |
|---|---|---|
| `app.name` | `telark` | Source of truth for the app identity / resource-name prefix |
| `app.namespace` | `telark` | Install namespace, which must match the release namespace (`-n`): the subcharts follow `-n`, so a mismatch splits Valkey away from the services. Any namespace works when the two match |
| `app.mode` | `standard` | Sizes every Telark service (replicas, resources, rate limits, PDBs). `minimal` \| `standard` \| `performance`. Subcharts keep production-grade defaults across all modes. |
| `app.image.registry` | `ghcr.io/telark` | Registry and namespace hosting the per-service repos |
| `app.image.pullPolicy` | `Always` | Image pull policy for every service container |
| `app.image.pullSecrets` | `[]` | Pull secrets (public images need none; set for a private registry) |
| `app.image.kubectl` | `registry.k8s.io/kubectl:v1.37.1@sha256:…` | kubectl image of the uninstall hooks that stop Kyverno and clear its webhooks ([Uninstall](../../docs/INSTALL.md#uninstall)); mirror it for air-gapped installs |
| `kyverno.enabled` | `true` | Install the kyverno subchart; `false` uses a Kyverno you already run ([Install](../../docs/INSTALL.md#1-install)) |
| `kyverno.features.forceFailurePolicyIgnore.enabled` | `true` | The bundled Kyverno's webhooks fail open (`failurePolicy: Ignore`), so enforce plans are best-effort while Kyverno is down. See [Policy engine fail-open](../../docs/CONFIGURATION.md#policy-engine-fail-open) |
| `app.security.crdGuard.enabled` / `enforce` | `true` / `true` | ValidatingAdmissionPolicy: only the owning service accounts may write Telark CRs (`telark.io`, including `/status`), and only the exporter may change the key in the OIDC trust Secret (`enforce: false` audits). See [CRD write guard](../../docs/CONFIGURATION.md#crd-write-guard) |
| `app.security.crdGuard.extraAllowedUsers` | `[]` | Emergency-access usernames also allowed to write Telark CRs and the OIDC trust Secret |
| `app.security.networkPolicy.enabled` | `true` | Ingress NetworkPolicies, default deny for Telark pods, and egress policies for the registry reader (Ollama's own policy comes with `ollama.enabled`). Needs an enforcing CNI. See [Network policies](../../docs/CONFIGURATION.md#network-policies) |
| `app.selfMonitoring.enabled` | `false` | `true` shows Telark's own namespace (its services and subcharts) under Applications; `false` skips it and cleans up its Application CRs. Plans never target it. → `SELF_MONITORING_ENABLED` on discovery. See [Self-monitoring](../../docs/CONFIGURATION.md#self-monitoring) |
| `app.security.signingKeys.auth` / `events` / `scanner` | `""` | Secrets (key `key`) you manage instead of the generated `<fullname>-auth-signing-key` (auth's Valkey entries) and `<fullname>-events-signing-key` (the webhook events the exporter and the application updates discovery queue) and, while the scanner runs, `<fullname>-scanner-signing-key` (the calls to it). Empty = generated on install, read back on upgrade, kept on uninstall. See [GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders) |
| `app.security.exec.allowedUsers` | `[]` | The only usernames (exact) the always-on policy `<app.name>-pod-exec` lets exec into, attach to or debug a pod of the release namespace; empty refuses everyone. See [Exec into Telark pods](../../docs/CONFIGURATION.md#exec-into-telark-pods) |
| `app.webhooks.targets` | `[]` | Endpoints discovery sends signed events to (`name`, `url`, `secret`, optional `previousSecret`, `events`, `allowPrivate`), rendered into the Secret `<app.name>-webhooks`. See [Webhooks](../../docs/CONFIGURATION.md#webhooks) |
| `app.webhooks.existingSecret` | `""` | Secret you manage instead (key `targets.json`, the same list as JSON), for cluster-less renders. See [Webhooks](../../docs/CONFIGURATION.md#webhooks) |
| `valkey.auth.usersExistingSecret` | `<release>-valkey-users` | Secret with one password per Valkey user (a key per entry of `valkey.auth.aclUsers`), generated on install and read back on upgrade; name one you manage for cluster-less renders ([GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders)). `valkey.auth.enabled=false`, an inline password or `valkey.auth.aclConfig` fails the render |
| `valkey.auth.aclUsers.<service>.permissions` | one user per service | Each service's Valkey ACL rules: no `@admin` or `@dangerous` command, and only its own key prefixes. A service with `useRedis` and no user fails the render. See [Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls) |
| `valkey.tls.enabled` / `valkey.tls.existingSecret` | `false` / `""` | Serve Valkey over TLS from a Secret with `tls.crt`, `tls.key` and `ca.crt`; the services get the CA without the key. See [Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls) |
| `app.security.valkeyTLS.certManager.enabled` | `false` | cert-manager issues and renews that Secret: a self-signed CA, or the issuer named by `certManager.issuerRef`, with `duration` `2160h` and `renewBefore` `720h`. Needs `valkey.tls.enabled`. See [Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls) |
| `metrics-server.args` | `[]` | Flags added after the subchart's `defaultArgs` (which already set `--kubelet-preferred-address-types`). Kubelet certificates are verified; add `--kubelet-insecure-tls` only where they are self-signed. See [metrics-server kubelet TLS](../../docs/CONFIGURATION.md#metrics-server-kubelet-tls) |
| `ollama.enabled` | `false` | Install the ollama subchart, the local model runtime that words the analyzer's insights, sized once for every mode. Without it the analyzer works on its rules. See [Analyzer runtime (ollama)](#analyzer-runtime-ollama) |
| `app.ollama.autoPull` | `true` | Let the analyzer pull a missing model (and allow ollama HTTPS egress); `false` for air-gapped installs |
| `app.ollama.runtimeUrl` | `""` | Ollama-API endpoint you run yourself (URL only, no key); empty = the subchart. See [Analyzer runtime (ollama)](#analyzer-runtime-ollama) |
| `app.persistence.enabled` | `true` | Provision the exporter's PVC for snapshots and reports (kept on uninstall); `false` keeps the data in an emptyDir, lost with the pod, unless the claim already exists. See [Exporter storage](../../docs/CONFIGURATION.md#exporter-storage) |
| `app.persistence.storageClass` | `""` | `"<name>"` = explicit class; `"-"` = no dynamic provisioning; `""` = the cluster default on install, the claim's current class on upgrade. A different class moves the exporter to a new claim, and `telark upgrade` copies the data first; more than one exporter replica needs a ReadWriteMany class. See [Exporter storage](../../docs/CONFIGURATION.md#exporter-storage) |
| `app.persistence.size` | `1Gi` | Size of the exporter's PVC, snapshots and reports together (`performance` 4Gi); only grows, where the class allows expansion. Replaces `snapshotsSize` and `reportsSize`, which are refused |

#### Protection plan reports

Reports live on the exporter's second PVC, next to snapshots, with the same storage class and access mode ([Exporter storage](../../docs/CONFIGURATION.md#exporter-storage)).

- **When:** a final report right after a plan ends (once its policies are removed and its phase recorded), periodic checkpoints that keep records past the 1 h Event retention, and on-demand reports, which merge what the cluster still holds. While two on-demand renders run, the generate call returns HTTP 429 with `Retry-After`.
- **Formats:** HTML, Markdown, JSON, CSV (PDF via the browser's print). The document shows user ids, not names.
- **Retention:** at most 10 on-demand reports and a repeating plan's newest 100 window reports are kept per plan. Reports are deleted with the plan and swept if the plan CR disappears, unless a user keeps them when deleting it: kept reports stay until someone deletes them. Any report can be deleted from the dashboard.
- **Sizing:** the window-report cap counts reports, not bytes, and one report can reach 16 MiB, so a busy Enforce series can hold up to about 1.6 GiB. Size the PVC for the repeating plans you run and the reports you keep.

#### `app.auth.bootstrap`

| Key | Default | Description |
|---|---|---|
| `app.auth.bootstrap.admin` | `""` | The one bootstrap admin's email, required (the render fails without it). Only `telark auth enroll --email <email>` creates and recovers the account (passkey, built-in Admin role), and only the cluster owner resets it (`telark auth reset`); Google sign-in and passkey self-registration never grant Admin, even to this email. Only this account can turn on SSO or self-registration. → `BOOTSTRAP_ADMIN` env. See [First admin](../../docs/INSTALL.md#2-first-admin) |
| `app.auth.bootstrap.deviceBoundOnly` | `false` | `true`: the bootstrap account takes only passkeys that can't be synced or backed up, and its synced ones stop working. Register a device-bound passkey on it before you turn this on. → `BOOTSTRAP_DEVICE_BOUND_ONLY` on the exporter. See [Device-bound bootstrap passkeys](../../docs/CONFIGURATION.md#device-bound-bootstrap-passkeys) |
| `app.auth.request.waitHours` | `24` | Hours an auth request waits with no bootstrap sign-in before it completes on its own (at least 1). → `AUTH_REQUEST_WAIT_HOURS` on auth and the exporter. See [Recovery requests](../../docs/CONFIGURATION.md#recovery-requests) |
| `app.auth.request.subjects` | `[]` | Who may run `telark auth enroll`: a list of `{kind: User\|Group, name: …}` the RoleBinding `telark-auth` binds to the ClusterRole `telark-auth` in the release namespace. Empty binds nobody. It never grants `telark auth reset`, whose ClusterRole `telark-auth-reset` the chart binds to nobody. See [AuthRequest objects](../../docs/CONFIGURATION.md#authrequest-objects) |

#### `app.auth.oidc`

The Google client id, the OIDC flag and the egress switch are runtime settings on the TelarkConfig CR (Settings in the dashboard). The pinned signing keys used without egress live in a Secret (`<fullname>-oidc-trust-secret`, key `googleJwkJson`): the exporter writes it when an admin saves the keys, and auth picks up a change within about a minute. The chart renders it empty and reads it back on upgrade, and the CRD guard lets only the exporter and `app.security.crdGuard.extraAllowedUsers` change the key.

| Key | Default | Description |
|---|---|---|
| `app.auth.oidc.existingSecret` | `""` | Secret (key `googleJwkJson`) you manage instead of the chart-rendered one, for cluster-less renders; the exporter needs it to exist and the guard lets others create it only with an empty key. See [GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders) |

#### `app.auth.passkey`

WebAuthn relying-party identity. Passkey self-registration is a Settings toggle, not a chart value: TelarkConfig `selfRegistration.enabled`, off by default and changed only by the bootstrap admin ([First admin](../../docs/INSTALL.md#2-first-admin)).

| Key | Default | Description |
|---|---|---|
| `app.auth.passkey.id` | `""` | Relying Party identifier. Empty follows the request host (`X-Forwarded-Host`, else `Host`, port stripped). Required (the render fails) with `ingress.enabled` or `gateway.enabled`; pin it in production. Injected as `RP_ID`. |
| `app.auth.passkey.name` | `"Dashboard App"` | Display name shown by the authenticator (Touch ID prompt, etc.). Injected as `RP_NAME`. |
| `app.auth.passkey.origin` | `""` | Origin(s) accepted for WebAuthn ceremonies, comma-separated. Empty follows the request `Origin` header, whose host must be the relying party or one of its subdomains. Required (the render fails) with `ingress.enabled` or `gateway.enabled`; pin to `https://<domain>` in production. Injected as `RP_ORIGIN`. The session cookie is `__Host-telark_session` when every entry starts with `https://`, else `telark_session` (`SESSION_COOKIE_HOST_PREFIX` on the services, [Passkeys and HTTPS](../../docs/INSTALL.md#passkeys-and-https)). |

### `app.serviceDefaults`

Fallbacks for any `services.<svc>.*` key omitted.

| Key | Default | Description |
|---|---|---|
| `app.serviceDefaults.port` | `8080` | Container + Service port |
| `app.serviceDefaults.serviceType` | `ClusterIP` | K8s Service type |
| `app.serviceDefaults.replicas` | `1` | Starting replicas; the HPA scales from here (`minimal` stays at 1) |
| `app.serviceDefaults.terminationGracePeriodSec` | `60` | Pod termination grace period |
| `app.serviceDefaults.autoscaling.enabled` | `true` | Fleet-wide HPA (1 → 3 replicas on CPU; `performance` 1 → 5; `minimal` off; never the exporter). See [Autoscaling](../../docs/CONFIGURATION.md#autoscaling-hpa) |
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

**`app.shared.resources`**: requests and limits of every service; `services.<svc>.resources` overrides a key.

| Key | Default | Description |
|---|---|---|
| `requests.cpu` / `requests.memory` | `100m` / `128Mi` | Resource requests |
| `limits.cpu` / `limits.memory` | `1000m` / `512Mi` | Resource limits |
| `requests.ephemeral-storage` / `limits.ephemeral-storage` | `50Mi` / `2Gi` | Local disk for the container logs (the kubelet keeps five 10Mi files) and disk-backed `emptyDir` volumes; the same in every mode. See [Sizing modes](../../docs/CONFIGURATION.md#sizing-modes) |

**`app.shared.healthCheck`**: HTTP probes of every service. `port` is the named container port.

| Key | Default | Description |
|---|---|---|
| `port` | `http` | Named port for probe targets |
| `startupProbe.path` | `/api/v1/status/live` | Startup HTTP path; liveness and readiness wait until it answers |
| `livenessProbe.path` | `/api/v1/status/live` | Liveness HTTP path |
| `readinessProbe.path` | `/api/v1/status/ready` | Readiness HTTP path |
| `*.initialDelaySeconds` / `periodSeconds` / `timeoutSeconds` | startup `0` / `5` / `5`; liveness `15` / `15` / `15`; readiness `5` / `5` / `15` | Probe timings; readiness only checks the pod's own Valkey link, so rollouts don't wait on other services |
| `*.failureThreshold` | startup `60`; others `3` | Consecutive failures before unhealthy. Startup allows 5 minutes, since the exporter and auth open their port only once Valkey answers, which takes a while when it moves with its volume after a node loss |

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
| `healthCheck` | unset | Merged over `app.shared.healthCheck` for this service; `ui` points all three probes at nginx's `/healthz` |
| `includeSecurity` | `true` | Apply `app.shared.podSecurityContext` + `app.shared.containerSecurityContext` (`ui` sets `false`: nginx runs as uid 101 and gets its own contexts below) |
| `podSecurityContext` / `containerSecurityContext` | unset | Rendered verbatim instead of the shared contexts; `ui` uses them (uid 101, no privilege escalation, all capabilities dropped, read-only root with `emptyDir` on `/var/cache/nginx` and `/tmp`) |
| `automountServiceAccountToken` | unset (Kubernetes default: mounted) | `false` on auth and ui, which never call the Kubernetes API, and on registry, which gets its token from `kubeApiToken` (as discovery does while `scanner` is on, so the scanner container gets none); set on the pod and its ServiceAccount |
| `kubeApiToken` | `false` | Mount the Kubernetes API token, CA and namespace as an explicit projected volume, the same files automount gives; `true` on registry, whose ServiceAccount the chart binds to no role ([Registry metadata](../../docs/IMAGES.md#registry-metadata)) |
| `serviceToken` | `true` | Mount the pod's own ServiceAccount token for the audience `telark` (10 minutes, rotated by the kubelet) at `TELARK_SERVICE_TOKEN_FILE`, which the service sends to the others, and set `SESSION_COOKIE_HOST_PREFIX`; `false` on ui, which never calls a service itself |
| `signingKeys` | unset; `[auth]` on auth, `[events]` on exporter, `[events, scanner]` on discovery, `[scanner]` on scanner and registry (`scanner` only while the scanner runs) | Mount each signing key's Secret as `TELARK_<KEY>_SIGNING_KEY` (see `app.security.signingKeys`) |
| `nodeSelector` / `tolerations` / `affinity` | `app.serviceDefaults.*` | Scheduling overrides |
| `useRedis` | `true` | Mount `app.shared.redis`, `REDIS_USERNAME` and `REDIS_PASSWORD`, and label the pods for Valkey's NetworkPolicy |
| `env` | `{}` | Inline env map; values pass through `tpl` against `.Values` |
| `volumes` / `volumeMounts` | `[]` | Pod volumes (`configMap`, `secret`, `persistentVolumeClaim`, `emptyDir`) + mounts |
| `pdb.enabled` | `false`; `performance` turns it on for discovery, analyzer, auth and an exporter above one replica | PodDisruptionBudget: on one replica it only blocks node drains |
| `autoscaling.enabled` | mode | Per-service HPA (auth/discovery/ui; never exporter or analyzer). Inherits `app.serviceDefaults.autoscaling.*`; on in `standard` and `performance`, off in `minimal` |
| `topologySpread.enabled` | unset; `true` on discovery | TopologySpreadConstraints, with `maxSkew` `1`, `topologyKey` `kubernetes.io/hostname` and `whenUnsatisfiable` `ScheduleAnyway` unless set |
| `imageOf` / `command` | unset | Run a second binary of another service's image instead of `repository` and `version`: `registry` runs `./registry-reader` from the discovery image |
| `egressPorts` | unset; `[443, 6443]` on `registry` | The TCP ports that pod's NetworkPolicy opens outside `clusterCIDRs`, the registries' and the reader's API server's; an empty list opens none ([Registry metadata](../../docs/IMAGES.md#registry-metadata)) |
| `clusterCIDRs` | unset; `["10.244.0.0/16", "10.96.0.0/12"]` on `registry` | Your cluster's pod and service CIDRs, which the registry reader's and the ollama pod's egress leave out, so a redirect reaches no in-cluster service ([Registry metadata](../../docs/IMAGES.md#registry-metadata)) |
| `resources` | unset; set on `scanner` | Merged over `app.shared.resources`, in every mode. Only for a pod whose needs don't follow the mode |
| `persistence.enabled` / `size` / `storageClass` | `false` / `12Gi` / `""` on `scanner` | A claim for the scanner's databases and SBOMs instead of an `emptyDir` ([Image vulnerability scanning](../../docs/IMAGES.md#image-vulnerability-scanning)) |

#### Service identities

Image tags are `services.<svc>.version` in `values.yaml`, bumped by the release workflows.

| Service | `name` | `repository` | `category` | `enabled` |
|---|---|---|---|---|
| `exporter` | `exporter-service` | `exporter` | `persistence-manager` | `true` |
| `discovery` | `discovery-service` | `discovery` | `discovery` | `true` |
| `analyzer` | `analyzer-service` | `analyzer` | `ai-insights` | `true` |
| `auth` | `auth-service` | `auth` | `auth` | `true` |
| `ui` | `ui-service` | `ui` | `ui` | `true` |
| `registry` | `registry-reader` | `discovery` (`imageOf`) | `image-metadata` | `true` |
| `scanner` | `scanner-service` | `discovery` (`imageOf`), a second container in discovery's pod | `image-metadata` | `false` |

`analyzer` (Python) runs one replica with `autoscaling.enabled: false`: one worker bound to one runtime slot. `exporter` is never autoscaled either: one replica updates with `Recreate`, so any class works, and more replicas roll (`RollingUpdate`) on a shared ReadWriteMany class.

#### `services.exporter.env`

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Exact browser origins answered with CORS headers, comma-separated; empty sends none ([CORS](../../docs/CONFIGURATION.md#cors)) |
| `TELARK_SERVICE_CALLERS` | `auth=…,discovery=…,analyzer=…` (tpl, `telark.serviceCallers`) | The callers whose tokens the exporter takes, as `<service>=<ServiceAccount>` pairs from `services.<svc>.serviceAccount.name`. One ServiceAccount listed for two services stops it at start ([Service identities](../../docs/security/README.md#service-identities)) |
| `SNAPSHOTS_PVC_NAME` | `{{ .Values.app.name }}-exporter-pvc` (tpl), plus a storage suffix after a class change | PVC backing snapshot storage, shared with the reports |
| `SNAPSHOTS_PVC_NAMESPACE` | `{{ .Values.app.namespace }}` (tpl) | Namespace of that PVC |
| `REPORTS_PVC_NAME` | `{{ .Values.app.name }}-exporter-pvc` (tpl), plus a storage suffix after a class change | The same PVC, backing report storage, whose capacity `GET reports/storage` reports |
| `REPORTS_PVC_NAMESPACE` | `{{ .Values.app.namespace }}` (tpl) | Namespace of that PVC |
| `EXPORTER_K8S_CLIENT_QPS` | `50` | K8s client QPS; sized for CRD-write fanout (10× client-go default) |
| `EXPORTER_K8S_CLIENT_BURST` | `100` | K8s client burst |
| `SNAPSHOT_GC_INTERVAL_SEC` | `3600` | Sweep the snapshots directory for files no Application CR references and older than 1 h (`minimal` 7200, `performance` 900; `0` = off). One replica sweeps per interval. Also drives the reports orphan sweep; `0` disables both |
| `BOOTSTRAP_ADMIN` | `{{ .Values.app.auth.bootstrap.admin }}` (tpl) | Same email as auth; a session may not create or edit a user with it (403), see [First admin](../../docs/INSTALL.md#2-first-admin) |
| `BOOTSTRAP_DEVICE_BOUND_ONLY` | `{{ .Values.app.auth.bootstrap.deviceBoundOnly }}` (tpl) | `true`: the bootstrap account takes no passkey that can be synced; empty is off, and a value that isn't a boolean stops the exporter at start. See [Device-bound bootstrap passkeys](../../docs/CONFIGURATION.md#device-bound-bootstrap-passkeys) |
| `SESSION_EXPIRY` | `{{ .Values.services.auth.env.SESSION_EXPIRY }}` (tpl) | Auth's session lifetime in hours: the exporter refuses a bootstrap account session that lasts longer. Empty means 24, and anything but a whole number, at least 1, stops it at start ([Upgrade notes](../../docs/UPGRADE.md#upgrade-notes)) |
| `AUTH_REQUEST_RETENTION_DAYS` | `30` | Age in days at which the exporter deletes `AuthRequest` objects (a whole number, at least 1). See [AuthRequest objects](../../docs/CONFIGURATION.md#authrequest-objects) |
| `OIDC_TRUST_SECRET_NAME` | `{{ include "telark.oidcTrustSecretName" . }}` (tpl) | Secret the exporter writes the pinned OIDC keys to; follows `app.auth.oidc.existingSecret` |

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.

#### `services.discovery.env`

K8s client + informers:

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Exact browser origins answered with CORS headers, comma-separated; empty sends none ([CORS](../../docs/CONFIGURATION.md#cors)) |
| `TELARK_SERVICE_CALLERS` | `discovery=…,registry=…` (tpl, `telark.serviceCallers`) | The ServiceAccounts whose tokens discovery takes: another replica's on its application reset, the registry reader's on its two registry routes. A disabled service is left out |
| `DISCOVERY_K8S_CLIENT_QPS` | `100` | K8s client QPS; above 50/100 default to absorb snapshot LIST fanout on busy clusters |
| `DISCOVERY_K8S_CLIENT_BURST` | `200` | K8s client burst |



Snapshot writer + protection plan:

| Variable | Default | Description |
|---|---|---|
| `PROTECTION_PLAN_REPORT_MAX_VIOLATIONS` | `5000` | Bounds the per-plan report ledger (`minimal` 2000); rows beyond the report's size budget are dropped oldest-first and flagged |
| `PROTECTION_PLAN_REPORT_CHECKPOINT_SEC` | `900` | Report checkpoint cadence (`minimal` 1800); clamped to 60–1800 so it always stays below the 1 h Event retention |

Redis pool:

| Variable | Default | Description |
|---|---|---|
| `REDIS_POOL_SIZE` | `20` | Redis connection pool; keep it above the operations-stream consumer, which holds a connection in a blocking read on the leader (`performance` 24) |

Auto-cleanup of empty application CRDs:

| Variable | Default | Description |
|---|---|---|
| `DISCOVERY_AUTO_CLEANUP_ENABLED` | `"true"` | Master switch. `false` = detector goroutine never runs (zero overhead). |
| `DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED` | `"true"` | Action gate. `false` = dry-run (logs intent only). `true` = destructive cleanup (Valkey purge, snapshot dir removal, CRD delete). |
| `DISCOVERY_AUTO_CLEANUP_CYCLE_INTERVAL_SEC` | `60` | Detector wake interval; each cycle lists every application once (`performance` 120) |
| `DISCOVERY_IMAGES_INTERVAL_SEC` | `300` | Seconds between two passes of the [image inventory](../../docs/IMAGES.md#image-inventory), held to 60–3600; `0` = off |
| `DISCOVERY_IMAGES_RETENTION_HOURS` | `168` | Hours a version no pod runs stays in the inventory, held to 1–720 |
| `DISCOVERY_SCANNER_ENABLED` | `services.scanner.enabled` (tpl) | `true` queues the running image versions for a [vulnerability scan](../../docs/IMAGES.md#image-vulnerability-scanning) and hands the scanner its settings |
| `DISCOVERY_IMAGES_USAGE_SAMPLE_SEC` | `60` | Seconds between two usage samples for the [version comparison](../../docs/IMAGES.md#image-usage-and-version-comparison), held to 30–600; `0` = off |
| `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS` | `14` | Days an hourly usage rollup is kept, held to 2–21 |
| `DISCOVERY_IMAGES_USAGE_DAILY_DAYS` | `90` | Days a daily usage rollup is kept, held to 7–365 |
| `DISCOVERY_IMAGES_USAGE_MAX_SERIES` | `2000` | Most usage series (one container of one workload on one digest) kept in Valkey, held to 100–20000 |
| `DISCOVERY_KUBELET_INSECURE_TLS` | `false` | `true` skips the check of each kubelet's serving certificate, for self-signed ones (minikube, kind). Weaker: see [Kubelet reads](../../docs/IMAGES.md#kubelet-reads) |
| `DISCOVERY_KUBELET_READER_SA` | `telark-kubelet-reader-sa` (tpl) | The ServiceAccount whose short-lived tokens the [kubelet reads](../../docs/IMAGES.md#kubelet-reads) send, which may only get `nodes/stats` and `nodes/metrics`; empty turns the reads off |

Misc:

| Variable | Default | Description |
|---|---|---|
| `SELF_MONITORING_ENABLED` | `{{ .Values.app.selfMonitoring.enabled }}` (tpl) | Set from `app.selfMonitoring.enabled`; `false` excludes Telark's own namespace from discovery. See [Self-monitoring](../../docs/CONFIGURATION.md#self-monitoring) |
| `APPLICATION_APPLY_WORKERS` | `8` | Concurrent apply workers; an application always maps to the same worker, so its updates stay ordered (`minimal` 2, `performance` 32) |

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.


#### `services.analyzer.env`

The analyzer's on/off switch, model and auto-analyze setting live on the TelarkConfig CR (set in Settings; a fresh install seeds it on, with `granite4:350m-h` and auto-analyze off, and an existing CR is never rewritten); only runtime limits live here. Probes use the shared `/api/v1/status/{live,ready}` paths; readiness fails while Valkey is unreachable.

| Variable | Default | Description |
|---|---|---|
| `REDIS_POOL_SIZE` | `10` | Redis client connection pool size |
| `OLLAMA_HOST` | `app.ollama.runtimeUrl`, else `http://<release>-ollama:11434` (tpl) | Model runtime URL |
| `CORS_ALLOWED_ORIGINS` | `""` | Exact browser origins answered with CORS headers, comma-separated; empty sends none ([CORS](../../docs/CONFIGURATION.md#cors)) |
| `OLLAMA_AUTO_PULL` | `{{ .Values.app.ollama.autoPull }}` (tpl) | Pull a missing model on demand |
| `RUNTIME_MEMORY_REQUEST` / `RUNTIME_VOLUME_SIZE` / `RUNTIME_GPU` | `ollama.resources.requests.memory` / `ollama.persistentVolume.size` / `ollama.ollama.gpu.enabled` (tpl) | The bundled runtime's size, from which the analyzer tells how each model fits. Empty, so fits are unknown, with `app.ollama.runtimeUrl` or without the runtime (the volume size also with an `existingClaim`) |
| `ANALYZER_MODE` | `fast` | `fast` = rules + one short narration; `deep` = the multi-step tool loop (4+ vCPU or GPU) |
| `ANALYZER_NUM_THREAD` | `2` | Threads per model request; = `ollama.resources.limits.cpu`, never above the node's vCPU (oversubscription makes a run minutes long) |
| `ANALYZER_CONTEXT_TOKENS` | `4096` | Must match `OLLAMA_CONTEXT_LENGTH`; deep: `8192` |
| `ANALYZER_REVIEW_INTERVAL_SEC` | `7200` | Each app is re-reviewed at most this often by the sweep; `0` = no sweep (Analyze still reviews) |
| `ANALYZER_REVIEW_APPS_PER_MIN` | `20` | Sweep rate limit (`minimal` 10, `performance` 60) |
| `ANALYZER_PRODUCTION_PATTERN` | `(^\|[-_.])(prod\|production\|prd)($\|[-_.])` | Case-insensitive regex; an app is production when a namespace or a covering plan's environment matches it, and per-workload rules use the workload's own namespace ([Analyzer runtime](../../docs/CONFIGURATION.md#analyzer-runtime)). An invalid regex fails the pod at start |

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.

RBAC: the analyzer ClusterRole is read-only (`get`, `list`): pods, events and workloads for incident analysis, and Services, PodDisruptionBudgets, HorizontalPodAutoscalers and NetworkPolicies for setup reviews. It never reads ConfigMaps, Secrets, nodes, metrics or RBAC objects. When one of the review lists answers 403, its rule category is skipped (no card created or resolved) and a warning is logged.

#### Analyzer runtime (ollama)

`ollama.enabled=true` installs the ollama subchart as the analyzer's model runtime. It is off by default: without a runtime the analyzer still decides every insight on its rules, and Settings → Insights shows the commands that install it ([Analyzer runtime](../../docs/CONFIGURATION.md#analyzer-runtime) in the install guide).

- **Network:** a NetworkPolicy admits only the analyzer pods on port 11434, and allows HTTPS egress only while `app.ollama.autoPull=true`.
- **Pulls:** with `app.ollama.autoPull=true`, the analyzer pulls the model chosen in Settings (default `granite4:350m-h`, 366 MB) when the runtime lacks it, retrying every 30 s. Until the pull finishes, a fast-mode analysis keeps the rule text. Leave `ollama.ollama.models.pull` empty: the subchart pulls in a `postStart` hook that ignores `autoPull`, and a failed pull there restarts the container in a loop.
- **Volume:** models live on a volume with `helm.sh/resource-policy: keep`, so they survive pod restarts, disabling and uninstalling. Its 6Gi hold the default model plus any one catalog model, since a model switch deletes the other catalog models (never on a `runtimeUrl` you run); use 20Gi to trial 8B models.
- **Sizing:** `ollama.resources` is one value for every mode, because Helm resolves a subchart's values before the mode preset applies. With `granite4:350m-h` loaded at a 4k context, ollama holds about 1Gi and idles near 0 CPU, and a narration bursts to the 2-core limit for a few seconds. The low default request lets `minimal` fit one 2 vCPU / 8 GiB node; raise it with the profiles below on bigger nodes.

A run in `ANALYZER_MODE=fast` (the default) reads the app's overview, change history, workload status and warning events, and rules turn them into insight cards within about 2 s. One short model call then rewrites only their title and summary; if it fails or times out, the rule text stays ("rules only"). `ANALYZER_MODE=deep` runs the multi-step tool loop instead.

Profiles (one slot). `telark insights enable --profile tiny|cpu4|cpu8|gpu` sets one on the installed release ([CLI](../../docs/CLI.md#telark-insights)): `ollama.resources`, `ollama.ollama.gpu.enabled` and `ANALYZER_NUM_THREAD`. `cpu8` requests cpu 2 and memory 8Gi with a cpu limit of 8. Mode and context stay Helm values, so the `gpu` profile sets only the first three values of the GPU / deep row:

| Profile | Model | Requests | Limits | Values | Latency |
|---|---|---|---|---|---|
| CPU tiny (default) | `granite4:350m-h` | cpu 250m, memory 1536Mi | cpu 2 | chart defaults | p50 3 s, p95 7 s per rewrite |
| CPU 4 vCPU | `qwen3:1.7b` | cpu 1, memory 4Gi | cpu 4 | `ollama.resources.requests.cpu=1`, `ollama.resources.requests.memory=4Gi`, `ollama.resources.limits.cpu=4`, `services.analyzer.env.ANALYZER_NUM_THREAD=4` | 20–45 s |
| GPU / deep | `qwen3:4b-instruct` | cpu 1, memory 3Gi, `nvidia.com/gpu` 1 | cpu 2, `nvidia.com/gpu` 1 | `ollama.resources.requests.cpu=1`, `ollama.resources.requests.memory=3Gi`, `ollama.ollama.gpu.enabled=true`, `ANALYZER_MODE=deep`, `ANALYZER_CONTEXT_TOKENS=8192` and `OLLAMA_CONTEXT_LENGTH=8192` | minutes on CPU; seconds on GPU |

Models: the Settings model picker offers only these, and the analyzer pulls only these tags. The table is generated from the analyzer's catalog (`make models-docs`).

- **Memory** is what the model holds once loaded: up to the runtime's request it fits, up to twice the request it is tight, and beyond that Settings asks before installing it. A model that needs a GPU the runtime lacks, or more room than the volume has beside the default model, can't be installed (`POST runtime/pull` answers 409 `insufficient_disk`).
- **ID** is the first 12 hex digits of the manifest digest the tag had when its license was checked, as `ollama list` shows it: a different ID means the tag has moved, and Settings says so.
- Fast mode accepts any installed model; deep mode requires the `tools` capability.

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

Memory: `ollama.resources` has no memory limit on purpose. Ollama counts the page cache of pulled model files as used, so any limit eventually refuses model loads. `OLLAMA_KEEP_ALIVE=-1` keeps the loaded model resident. For Guaranteed QoS set requests = limits with memory ≥ 3 × model size + 1Gi and re-check after every pull. Deleting unused models (`DELETE /api/delete`) frees the cache.

Security: ollama runs with no privilege escalation, no capabilities, the `RuntimeDefault` seccomp profile and a read-only root filesystem. It stays root, since the image keeps its models and key under `/root/.ollama`, where the volume mounts, and an existing volume would need an `fsGroup` change that NFS-backed classes ignore. With the bundled runtime the namespace therefore meets Pod Security `baseline`, not `restricted`.

#### Recommendations

Besides incidents, the analyzer reviews each app's setup with deterministic rules (reliability, resources, scaling, security, images, config, networking, change risk, protection, multi-namespace consistency) and shows the findings as recommendation cards on the Insights page (per app: `/insights?app=<namespace>/<name>`). Reviews never call the model.

- **When:** after every analysis run (skipped while jobs are queued), and from a sweep every 2 minutes: apps whose generation changed first, then any app not reviewed for `ANALYZER_REVIEW_INTERVAL_SEC`, at most `ANALYZER_REVIEW_APPS_PER_MIN`. The sweep yields to queued analyses and runs only while the analyzer is enabled in Settings.
- **Production:** for apps matching `ANALYZER_PRODUCTION_PATTERN`, single-replica and missing-budget findings are raised to warning and the protection-plan rules apply.
- **Usage:** usage rules (near limit, over/under-provisioned) need at least 12 hourly samples over 12 hours, read from discovery's [usage rollups](../../docs/IMAGES.md#image-usage-and-version-comparison); without metrics-server, or with the sampler off, they stay silent.

A rule fires only when its reads were complete; a failed or truncated read neither creates nor resolves cards. Contributors on insights can dismiss recommendations and acknowledge any card, unless a role denies `insights.triageinsights.deny`. Liveness or startup failures with restarts are reported as `crashloop`, not `probe_failure`.

#### Insights page

The dashboard's Insights page lists every app's incidents and recommendations: discovery filters and pages them in a fixed order (`GET /api/v1/insights/get`, Read on insights, excluded namespaces hidden), and the dashboard sorts and groups them. Each discovery replica answers from an in-memory index, refreshed every 15 seconds, so the page stays readable while the analyzer is off. Until the first load the route answers 503. Environments come from the protection plans that cover each app.

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.

Also inherits `app.shared.redis`.

#### `services.auth.env`

Redis:

| Variable | Default | Description |
|---|---|---|
| `CORS_ALLOWED_ORIGINS` | `""` | Exact browser origins answered with CORS headers, comma-separated; empty sends none ([CORS](../../docs/CONFIGURATION.md#cors)) |
| `REDIS_DB` | `1` | Redis DB index |

Bootstrap (templated from `app.auth.bootstrap`):

| Variable | Source | Description |
|---|---|---|
| `BOOTSTRAP_ADMIN` | `{{ .Values.app.auth.bootstrap.admin }}` | The bootstrap admin's email; bare-email passkey registration refuses it ([First admin](../../docs/INSTALL.md#2-first-admin)) |

WebAuthn / passkey (templated from `app.auth.passkey`):

| Variable | Source | Description |
|---|---|---|
| `RP_ID` | `{{ .Values.app.auth.passkey.id }}` | Relying Party identifier; empty follows the request host |
| `RP_NAME` | `{{ .Values.app.auth.passkey.name }}` | Display name shown to the user |
| `RP_ORIGIN` | `{{ .Values.app.auth.passkey.origin }}` | Allowed origin(s), comma-separated; empty follows the request `Origin` |
| `ENROLL_INVITE_TTL_SEC` | inline (`"3600"`) | Lifetime (seconds) of an enrollment link created from Members (an auth request's link always lives 10 minutes); a new link revokes the previous one. See [Enrollment links](../../docs/CONFIGURATION.md#enrollment-links) |
| `SESSION_EXPIRY` | inline (`"24"`) | Session TTL (hours); the exporter reads the same value and bounds the bootstrap account's sessions by it |

Sign-in rate limits, per minute on each public start (passkey sign-in and registration, auth request approval, Google nonce), then 429 with `Retry-After: 60` ([Sign-in rate limits](../../docs/CONFIGURATION.md#sign-in-rate-limits)):

| Variable | Default | Description |
|---|---|---|
| `RATE_LIMIT_PER_CLIENT` | `30` | Starts per client |
| `RATE_LIMIT_GLOBAL` | `3000` | Starts over all clients |
| `RATE_LIMIT_TRUSTED_HOPS` | `1` with `ingress.enabled` or `gateway.enabled`, else `0` | Proxies in front of the ui that append to `X-Forwarded-For`: the client is the entry this many from the right. Add one per L7 proxy in front of the ingress or gateway |


Cleanup controllers + queue:

| Variable | Default | Description |
|---|---|---|
| `CLEANUP_WORKERS_PER_TYPE` | `2` | Workers per cleanup type |
| `REDIS_POOL_SIZE` | `16` | Redis connection pool; keep it well above the cleanup workers (three types), which each hold a connection (`performance` 24) |

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.

#### `services.ui.env`

No env.

#### `services.registry.env`

The registry reader reads image metadata from the registries ([Registry metadata](../../docs/IMAGES.md#registry-metadata)). It uses no Valkey (`useRedis: false`) and one replica.

| Variable | Default | Description |
|---|---|---|
| `REGISTRY_READER_INTERVAL_SEC` | `30` | Seconds between two cycles, each reading at most one image per registry, held to 10–3600 |
| `REGISTRY_READER_DOCKER_HUB_GAP_SEC` | `600` | Seconds between two Docker Hub reads, which count against the pull quota the nodes share; at most 86400, `0` = no gap |

Discovery's `DISCOVERY_REGISTRY_READER_SA` is rendered from this block: the ServiceAccount Settings > Inventory names in its grant commands, empty while the reader is off.

#### `services.scanner.env`

The image scanner, off by default ([Image vulnerability scanning](../../docs/IMAGES.md#image-vulnerability-scanning)).

| Key | Default | Description |
|---|---|---|
| `SCANNER_DB_REPOSITORY` | `""` | A mirror of Trivy's vulnerability database; empty = `ghcr.io/aquasecurity/trivy-db:2` |
| `SCANNER_JAVA_DB_REPOSITORY` | `""` | A mirror of Trivy's Java index; empty = `ghcr.io/aquasecurity/trivy-java-db:1` |
| `SCANNER_IMAGE_TIMEOUT_SEC` | `900` | Seconds one image's pull and read may take |
| `SCANNER_MAX_IMAGE_MB` | `2048` | The largest compressed image it pulls; a larger one is reported as too large |

Internal tuning values are constants in the code; only what an operator is expected to set is a variable here.
