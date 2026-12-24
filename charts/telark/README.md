# telark

Helm chart for [Telark](https://telark.io), change freezes for Kubernetes applications. The default install runs five pods: auth, discovery, exporter, the dashboard (`ui`) and Valkey. Kyverno, metrics-server, the analyzer with its Ollama runtime, the registry reader and the image scanner are opt-in.

## Install

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace
```

The default install has one `admin` account with a generated password; `features.rbac.enabled` with `features.rbac.adminEmail` turns on users, groups and roles, and the render fails without the email. The exporter's claim uses the default StorageClass ([Exporter storage](../../docs/CONFIGURATION.md#exporter-storage)). Prerequisites, first sign-in, exposure and uninstall are in the [install guide](../../docs/INSTALL.md), a guided first run in [Getting started](../../docs/getting-started.md).

Protection plans are opt-in (`features.protectionPlans.enabled`). Without Kyverno, they only record changes. They block changes through the bundled Kyverno, which the same flag installs, or with `kyverno.enabled=false` through one you already run (1.18 or later) ([Install](../../docs/INSTALL.md#1-install)). Size the services with `app.shared.resources` and per-service `resources` ([Sizing](../../docs/CONFIGURATION.md#sizing)).

### Upgrade order

With `crds.enabled=false`, upgrade `telark-crds` before `telark`, with the same `features.*.enabled` values: an older CRD rejects or prunes fields the services write.

## Values reference

The values that matter. [VALUES.md](VALUES.md) is the generated index of every key (`make values-docs`).

### Top-level

| Key | Default | Description |
|---|---|---|
| `global.imagePullSecrets` | `[]` | Pull secrets for every pod, subcharts included |
| `crds.enabled` | `true` | Install the CRDs (telark-crds subchart); `false` to manage them out of band |
| `crds.guard.enabled` / `enforce` | `true` / `true` | Only the owning ServiceAccounts write `telark.io` resources and the OIDC trust Secret's key; `enforce: false` audits ([CRD write guard](../../docs/CONFIGURATION.md#crd-write-guard)) |
| `crds.guard.extraAllowedUsers` | `[]` | Emergency usernames the guard also allows |
| `ingress.enabled` / `gateway.enabled` | `false` | Ingress, or Gateway API `HTTPRoute`, for the dashboard; routes to `ingress.service` / `gateway.service` (default `ui`) ([Access the dashboard](../../docs/INSTALL.md#access-the-dashboard)) |
| `kyverno.enabled` | unset | Install the bundled Kyverno, which enforces plans. Unset, it follows `features.protectionPlans.enabled`. `false` uses a Kyverno you run, else plans only record ([Install](../../docs/INSTALL.md#a-cluster-that-already-runs-kyverno)) |
| `kyverno.features.forceFailurePolicyIgnore.enabled` | `true` | Bundled Kyverno's webhooks fail open: enforcement is best-effort while it is down ([fail-open](../../docs/CONFIGURATION.md#policy-engine-fail-open)) |
| `metrics-server.enabled` | `false` | Install metrics-server where the cluster serves no metrics API (HPAs, usage rules) |
| `metrics-server.args` | `[]` | Flags after the subchart's `defaultArgs`. Add `--kubelet-insecure-tls` only for self-signed kubelet certificates ([kubelet TLS](../../docs/CONFIGURATION.md#metrics-server-kubelet-tls)) |
| `ollama.enabled` | `false` | Install the analyzer's model runtime ([below](#analyzer-runtime-ollama)) |
| `valkey.resources` | requests `25m` / `64Mi`, limits `500m` / `512Mi` | Valkey never evicts: raise memory as applications grow ([Subcharts](../../docs/CONFIGURATION.md#subcharts)) |
| `valkey.persistence.size` | `1Gi` | Valkey's claim, kept on uninstall |
| `valkey.auth.usersExistingSecret` | `<release>-valkey-users` | One password per Valkey user, generated on install, read back on upgrade; name your own for [GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders). `valkey.auth.enabled=false`, an inline password or `aclConfig` fails the render |
| `valkey.auth.aclUsers.<service>.permissions` | one user per service | ACL rules: no `@admin` or `@dangerous`, own key prefixes only. A `useRedis` service without a user fails the render ([Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls)) |
| `valkey.tls.enabled` / `existingSecret` | `false` / `""` | TLS from a Secret with `tls.crt`, `tls.key`, `ca.crt`; services get only the CA |

### `app`

| Key | Default | Description |
|---|---|---|
| `app.name` | `telark` | Resource-name prefix |
| `app.namespace` | `telark` | Must match the release namespace (`-n`), or Valkey splits from the services |
| `app.image.registry` / `pullPolicy` | `ghcr.io/telark` / `Always` | Service images and their pull policy |
| `app.image.kubectl` | `registry.k8s.io/kubectl:v1.37.1@sha256:…` | Image of the hooks that clean up after the bundled Kyverno, on uninstall ([Uninstall](../../docs/INSTALL.md#uninstall)) and when an upgrade turns it off; mirror it air-gapped |
| `app.security.networkPolicy.enabled` | `true` | Default-deny ingress for Telark pods, egress rules for the registry reader; needs an enforcing CNI ([Network policies](../../docs/CONFIGURATION.md#network-policies)) |
| `app.security.networkPolicy.privateRegistryCIDRs` | `[]` | Private registry and mirror ranges the scanner and registry reader may reach on their `egressPorts` ([Network policies](../../docs/CONFIGURATION.md#network-policies)) |
| `app.security.exec.allowedUsers` | `[]` | The only usernames the always-on `<app.name>-pod-exec` policy lets exec, attach or debug in the release namespace ([Exec](../../docs/CONFIGURATION.md#exec-into-telark-pods)) |
| `app.security.signingKeys.auth` / `events` / `scanner` | `""` | Secrets (key `key`) replacing the generated `<fullname>-<key>-signing-key`; generated keys are read back on upgrade and kept on uninstall ([GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders)) |
| `app.security.valkeyTLS.certManager.enabled` | `false` | cert-manager fills `valkey.tls.existingSecret`: self-signed CA or `issuerRef`, `duration` `2160h`, `renewBefore` `720h` |
| `app.selfMonitoring.enabled` | `false` | List Telark's own namespace under Applications (`SELF_MONITORING_ENABLED`) ([Self-monitoring](../../docs/CONFIGURATION.md#self-monitoring)) |
| `app.webhooks.targets` / `existingSecret` | `[]` / `""` | Signed event targets, rendered into `<app.name>-webhooks`, or your own Secret (key `targets.json`) ([Webhooks](../../docs/CONFIGURATION.md#webhooks)) |
| `app.ollama.autoPull` | `true` | The analyzer pulls missing models and Ollama gets HTTPS egress; `false` air-gapped |
| `app.ollama.runtimeUrl` | `""` | Your own Ollama-API endpoint (URL, no key); empty = the subchart |
| `app.persistence.enabled` | `true` | The exporter's claim for snapshots, reports and the release ledger, kept on uninstall; `false` = emptyDir unless the claim exists |
| `app.persistence.storageClass` | `""` | `""` = cluster default (on upgrade, the claim's class), `"-"` = no provisioning, `"<name>"` = that class. A new class moves the exporter to a new claim; more than one replica needs ReadWriteMany and `features.releases.enabled=false` ([Exporter storage](../../docs/CONFIGURATION.md#exporter-storage)) |
| `app.persistence.size` | `512Mi` | Snapshots, reports and the release ledger together; only grows, where the class allows |

#### Protection plan reports

Reports share the exporter's claim with snapshots ([Exporter storage](../../docs/CONFIGURATION.md#exporter-storage)).

- **When:** at plan end, at checkpoints that outlive the 1 h Event retention, and on demand (429 with `Retry-After` while two render).
- **Formats:** HTML, Markdown, JSON, CSV; users appear as ids.
- **Retention:** per plan, 10 on-demand and the newest 100 window reports, deleted with the plan unless kept. At up to 16 MiB each, a busy repeating plan holds about 1.6 GiB.

### `features`

Only `releases` is on by default ([Optional features](../../docs/CONFIGURATION.md#optional-features)).

| Key | Default | Description |
|---|---|---|
| `features.rbac.enabled` | `false` | `false`: one built-in `admin` with a generated password ([Single admin](../../docs/CONFIGURATION.md#single-admin)). `true`: users, groups, roles and the bootstrap account, and the `Group`, `Passkey` and `AuthRequest` CRDs. `RBAC_ENABLED` |
| `features.protectionPlans.enabled` | `false` | `true` reconciles plans, renders their Kyverno policies and installs the `ProtectionPlan` CRD and, unless `kyverno.enabled` is set, the bundled Kyverno. `PROTECTION_PLANS_ENABLED` |
| `features.releases.enabled` | `false` | Record every change to the watched objects in a ledger on the exporter's claim. Needs one exporter replica. `RELEASES_ENABLED` ([Releases](../../docs/CONFIGURATION.md#releases)) |

#### `features.rbac`

Read only with `features.rbac.enabled`, except `passkey.origin` and `passkey.name`.

| Key | Default | Description |
|---|---|---|
| `features.rbac.adminEmail` | `""` | The one bootstrap admin's email, required when enabled. Only `telark auth enroll` creates and recovers it, only `telark auth reset` resets it; SSO and self-registration never grant Admin. `BOOTSTRAP_ADMIN` ([First admin](../../docs/INSTALL.md#2-first-admin)) |
| `features.rbac.deviceBoundOnly` | `false` | Bootstrap account accepts only passkeys that can't be synced; register one first ([Device-bound](../../docs/CONFIGURATION.md#device-bound-bootstrap-passkeys)) |
| `features.rbac.enrollWaitHours` | `24` | Hours an auth request waits before completing on its own (at least 1) ([Recovery requests](../../docs/CONFIGURATION.md#recovery-requests)) |
| `features.rbac.enrollSubjects` | `[]` | `{kind: User\|Group, name}` entries bound to ClusterRole `telark-auth` (may run `telark auth enroll`). Never grants `telark-auth-reset`, which the chart binds to nobody ([AuthRequest objects](../../docs/CONFIGURATION.md#authrequest-objects)) |
| `features.rbac.oidc.existingSecret` | `""` | Your own Secret for Google's pinned keys instead of `<fullname>-oidc-trust-secret` (key `googleJwkJson`, rendered empty, written by the exporter), for [GitOps](../../docs/CONFIGURATION.md#gitops-cluster-less-renders); others may create it only with an empty key. Google SSO settings live on TelarkConfig (Settings) |
| `features.rbac.passkey.id` | `""` | `RP_ID`. Empty follows the request host. Required with `ingress.enabled` or `gateway.enabled` when RBAC is on |
| `features.rbac.passkey.name` | `"Dashboard App"` | `RP_NAME`, shown by the authenticator |
| `features.rbac.passkey.origin` | `""` | `RP_ORIGIN`, comma-separated. Empty follows `Origin` (the RP host or a subdomain). Required with ingress or gateway in both modes. All `https://` = cookie `__Host-telark_session`, else `telark_session` ([Passkeys and HTTPS](../../docs/INSTALL.md#passkeys-and-https)) |

Self-registration is a Settings toggle (TelarkConfig `selfRegistration.enabled`, off), not a value.

### `releases`

Read only with `features.releases.enabled` ([Releases](../../docs/CONFIGURATION.md#releases)).

| Key | Default | Description |
|---|---|---|
| `features.releases.retentionDays` | `400` | Days the ledger keeps (at least 7): a full year plus time to export it; `maxDiskMi` can cut it short. `RELEASES_RETENTION_DAYS` |
| `features.releases.maxDiskMi` | `256` | Largest ledger in MiB (at least 64); leave room in `app.persistence.size`. `RELEASES_MAX_DISK_MI` |
| `features.releases.storeFieldValues` | `true` | Store old and new values, encrypted. `false` covers values only, field names stay, and affects new changes only. `RELEASES_STORE_FIELD_VALUES` ([Release values](../../docs/CONFIGURATION.md#release-values)) |
| `features.releases.hiddenNames` | `[]` | Fields and keys whose value is never stored, on top of the built-in rules. `RELEASES_HIDDEN_NAMES` |
| `features.releases.hiddenPatterns` | `[]` | Go regular expressions; a value one matches is never stored. `RELEASES_HIDDEN_PATTERNS` |
| `features.releases.keys.value.existingSecret` | `""` | Your Secret with `current` and optional `previous`; `""` = `<fullname>-release-value-key`, filled once by the exporter ([Release keys](../../docs/CONFIGURATION.md#release-keys)) |
| `features.releases.keys.fingerprint.existingSecret` | `""` | Your Secret with `current`; `""` = `<fullname>-release-fingerprint-key`, filled the same way |
| `features.releases.pairingPolicy.enabled` | `false` | Two audit-only admission policies that tie each audit event to the version it replaced; they never refuse a write |
| `features.releases.audit.ingest.enabled` | `false` | The exporter's TLS listener (port 8444) and its Service `<fullname>-exporter-audit`. `RELEASES_AUDIT_INGEST_ENABLED` |
| `features.releases.audit.ingest.tls.secretName` | `""` | Required when enabled: your Secret with `tls.crt`, `tls.key` and `ca.crt` |
| `features.releases.audit.ingest.webhookToken.existingSecret` | `""` | Your Secret with `token`, for the API server's audit webhook; `""` = `<fullname>-audit-webhook-token`, generated by the chart. Set it for [GitOps](../../docs/CONFIGURATION.md#releases) |
| `features.releases.audit.ingest.importToken.existingSecret` | `""` | The same for `telark audit import`; `""` = `<fullname>-audit-import-token`. A different Secret from the webhook's |
| `features.releases.audit.ingest.service.type` / `clusterIP` / `nodePort` | `ClusterIP` / `""` / `null` | `ClusterIP` (optionally a fixed address) or `NodePort` |
| `features.releases.audit.ingest.allowedCIDRs` | `[]` | Sources the NetworkPolicy lets reach the listener; empty = none |

### `app.serviceDefaults`

Fallbacks for omitted `services.<svc>.*` keys (port `8080`, `ClusterIP`, one replica, 60 s grace). `autoscaling` (off, 1 to 3 replicas at 80 % CPU) needs the metrics API ([Autoscaling](../../docs/CONFIGURATION.md#autoscaling-hpa)).

### `app.shared`

Fragments each service opts into through its gates.

- **`redis`** (`useRedis`): ConfigMap `<app.name>-redis-cm` with `REDIS_HOST` (`<release>-valkey`) and `REDIS_PORT` (`6379`), plus `REDIS_USERNAME` (the service key) and `REDIS_PASSWORD` (from `valkey.auth.usersExistingSecret`). With `valkey.tls.enabled`, `REDIS_TLS_ENABLED=true` and `REDIS_TLS_CA_FILE=/etc/telark/redis-tls/ca.crt`.
- **`resources`**: requests `25m` / `64Mi` / ephemeral `20Mi`, limits `500m` / `256Mi` / ephemeral `2Gi` (logs and disk `emptyDir`s). `services.<svc>.resources` overrides single keys.
- **`healthCheck`**: probes on the named port `http`. Startup and liveness `/api/v1/status/live`, readiness `/api/v1/status/ready` (the pod's own Valkey link only). Startup allows 5 minutes (`failureThreshold` `60`), since the exporter and auth listen only once Valkey answers.
- **`podSecurityContext` / `containerSecurityContext`** (`includeSecurity`): uid, gid and fsGroup `1001`, `RuntimeDefault` seccomp, no privilege escalation, read-only root, all capabilities dropped (Pod Security `restricted`). `enabled: false` omits either.

### `services.<svc>`

| Key | Default | Description |
|---|---|---|
| `enabled` / `name` / `repository` / `version` / `category` | per service | Render the service; resource suffix; image `<app.image.registry>/<repository>:<version>`; label `<name>.io/category` |
| `replicas` / `port` / `serviceType` / `terminationGracePeriodSec` / scheduling | `app.serviceDefaults.*` | Overrides |
| `healthCheck` | unset | Merged over `app.shared.healthCheck`; `ui` probes nginx's `/healthz` |
| `includeSecurity` | `true` | Apply the shared security contexts; `ui` sets `false` and its own `podSecurityContext` / `containerSecurityContext` (nginx uid 101) |
| `automountServiceAccountToken` | Kubernetes default | `false` on auth, ui, registry, and discovery with the scanner |
| `kubeApiToken` | `false` | Mount the API token as an explicit projected volume; `true` on registry |
| `serviceToken` | `true` | Mount a 10-minute token for audience `telark` at `TELARK_SERVICE_TOKEN_FILE`; `false` on ui and scanner |
| `useRedis` | `true` | Mount `app.shared.redis` and label the pod for Valkey's NetworkPolicy |
| `pdb.enabled` | `false` | PodDisruptionBudget; on one replica it only blocks drains |
| `autoscaling.enabled` | `false` | Per-service HPA (auth, discovery, ui only) |
| `topologySpread.enabled` | `true` on discovery | Spread across nodes |
| `imageOf` / `command` | unset | Run another service's image: registry and scanner use discovery's |
| `egressPorts` / `apiServerEndpoints` | registry: `[443]` / `[]` | Ports the registry reader may reach on internet addresses, and the API server's `address:port` pairs, looked up when empty ([Registry metadata](../../docs/IMAGES.md#registry-metadata)) |
| `persistence.*` | scanner: `false`, `8Gi` | Claim for the scanner's databases and SBOMs instead of an `emptyDir` |

#### Service identities

On by default: `exporter`, `discovery`, `auth` and `ui`, named `<svc>-service`, image `<svc>`. Off: `analyzer` (`analyzer-service`), `registry` (`registry-reader`) and `scanner` (`scanner-service`); the last two run discovery's image.

The exporter and analyzer never autoscale. The exporter's single replica updates with `Recreate`; more replicas roll on a ReadWriteMany class. The analyzer runs one worker per runtime slot.

Only operator settings are variables below; internal tuning is in code.

#### `services.exporter.env`

- `CORS_ALLOWED_ORIGINS` (`""`): browser origins allowed CORS, comma-separated ([CORS](../../docs/CONFIGURATION.md#cors)); the same on discovery, auth and analyzer.
- `TELARK_SERVICE_CALLERS` (auth, discovery, analyzer): `<service>=<ServiceAccount>` pairs whose tokens it accepts; a ServiceAccount listed twice stops it ([Service identities](../../docs/security/README.md#service-identities)).
- `SNAPSHOTS_PVC_NAME` / `REPORTS_PVC_NAME` (the exporter's claim): the shared claim; `GET reports/storage` reports its capacity. `*_NAMESPACE` = `app.namespace`.
- `EXPORTER_K8S_CLIENT_QPS` / `BURST` (`50` / `100`): client limits for CRD-write fanout.
- `SNAPSHOT_GC_INTERVAL_SEC` (`3600`): sweep of unreferenced snapshots and orphan reports older than 1 h; `0` = off.
- `RBAC_ENABLED` / `PROTECTION_PLANS_ENABLED` (from `features.*.enabled`): read once at start; a missing or unparsable value stops the service.
- `RELEASES_ENABLED` / `RELEASES_RETENTION_DAYS` / `RELEASES_MAX_DISK_MI` / `RELEASES_AUDIT_INGEST_ENABLED`: from `features.releases` and [`releases`](#releases).
- `RELEASES_VALUE_KEY_SECRET_NAME` / `RELEASES_FINGERPRINT_KEY_SECRET_NAME` (tpl): the release key Secrets the exporter may fill; empty for your own Secret or with releases off.
- `BOOTSTRAP_ADMIN` / `BOOTSTRAP_DEVICE_BOUND_ONLY` / `AUTH_REQUEST_WAIT_HOURS` (from `features.rbac`): a session can't give the bootstrap email to another user (403); a non-boolean device flag stops the exporter.
- `SESSION_EXPIRY` (auth's value): upper bound of a bootstrap session, in hours; not a whole number ≥ 1 stops the exporter.
- `AUTH_REQUEST_RETENTION_DAYS` (`30`): age at which `AuthRequest` objects are deleted.
- `OIDC_TRUST_SECRET_NAME` (tpl): follows `features.rbac.oidc.existingSecret`, rendered only with RBAC on.
- `ADMIN_CREDENTIAL_SECRET_NAME` / `INITIAL_ADMIN_SECRET_NAME` (tpl): the Secrets of the single admin's password hash and initial password, rendered only with RBAC off.

#### `services.discovery.env`

- `TELARK_SERVICE_CALLERS` (discovery, registry): callers it accepts: another replica's reset, the registry reader's routes.
- `RELEASES_ENABLED` (from `features.releases.enabled`): record writes. The keys are files under `/etc/telark/release-keys`, mounted from the [release key](../../docs/CONFIGURATION.md#release-keys) Secrets.
- `RELEASES_STORE_FIELD_VALUES` / `RELEASES_HIDDEN_NAMES` / `RELEASES_HIDDEN_PATTERNS` (from [`releases`](#releases)): read once at start with releases on; an invalid one stops the service.
- `DISCOVERY_K8S_CLIENT_QPS` / `BURST` (`100` / `200`): client limits for snapshot LIST fanout.
- `PROTECTION_PLAN_REPORT_MAX_VIOLATIONS` (`5000`): report ledger bound; oldest rows over budget drop, flagged.
- `PROTECTION_PLAN_REPORT_CHECKPOINT_SEC` (`900`): report checkpoints, held to 60–1800.
- `REDIS_POOL_SIZE` (`20`): keep above the stream consumer's blocking read.
- `DISCOVERY_AUTO_CLEANUP_ENABLED` / `DELETE_ENABLED` / `CYCLE_INTERVAL_SEC` (`"true"` / `"true"` / `60`): cleanup of empty applications; delete `false` = dry run.
- `DISCOVERY_IMAGES_INTERVAL_SEC` / `RETENTION_HOURS` (`300` / `168`): [Image inventory](../../docs/IMAGES.md#image-inventory) pass (60–3600, `0` = off) and retention of unused versions (1–720).
- `DISCOVERY_SCANNER_ENABLED` (`services.scanner.enabled`): queue running images for [scanning](../../docs/IMAGES.md#image-vulnerability-scanning).
- `DISCOVERY_IMAGES_USAGE_SAMPLE_SEC` (`60`): [Usage](../../docs/IMAGES.md#image-usage-and-version-comparison) sampling, 30–600, `0` = off.
- `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS` / `DAILY_DAYS` / `MAX_SERIES` (`14` / `90` / `2000`): rollup retention (2–21, 7–365) and series cap (100–20000).
- `DISCOVERY_KUBELET_INSECURE_TLS` (`false`): skip kubelet certificate checks (self-signed only) ([Kubelet reads](../../docs/IMAGES.md#kubelet-reads)).
- `DISCOVERY_KUBELET_READER_SA` (`telark-kubelet-reader-sa`): account for kubelet reads (`nodes/stats`, `nodes/metrics`); empty = off.
- `DISCOVERY_REGISTRY_READER_SA` (tpl): registry reader's account, named in Settings > Inventory grant commands; empty while it is off.
- `APPLICATION_APPLY_WORKERS` (`8`): apply workers; one application always maps to one worker.

#### `services.analyzer.env`

Off by default (`services.analyzer.enabled`). The on/off switch, model and auto-analyze live on TelarkConfig (Settings; seeded on, `granite4:350m-h`, auto-analyze off). Readiness fails while Valkey is unreachable.

- `OLLAMA_HOST` / `OLLAMA_AUTO_PULL` (`app.ollama.runtimeUrl`, else `http://<release>-ollama:11434` / `app.ollama.autoPull`): runtime URL and pull switch.
- `RUNTIME_MEMORY_REQUEST` / `RUNTIME_VOLUME_SIZE` / `RUNTIME_GPU` (the bundled runtime's values): how models fit; empty with `runtimeUrl`.
- `ANALYZER_MODE` (`fast`): `fast` = rules plus one short narration; `deep` = multi-step tool loop (4+ vCPU or GPU).
- `ANALYZER_NUM_THREAD` (`2`): = `ollama.resources.limits.cpu`, never above the node's vCPU.
- `ANALYZER_CONTEXT_TOKENS` (`4096`): must match `OLLAMA_CONTEXT_LENGTH`; deep: `8192`.
- `ANALYZER_REVIEW_INTERVAL_SEC` / `APPS_PER_MIN` (`7200` / `20`): setup-review sweep per app and its rate; `0` = no sweep.
- `ANALYZER_PRODUCTION_PATTERN` (`(^\|[-_.])(prod\|production\|prd)($\|[-_.])`): case-insensitive regex on namespaces and plan environments; invalid fails the pod.

Its ClusterRole only gets and lists pods, events, workloads, Services, PodDisruptionBudgets, HPAs and NetworkPolicies; a 403 skips that rule category.

#### Analyzer runtime (ollama)

`telark insights enable` sets `services.analyzer.enabled` and `ollama.enabled` ([CLI](../../docs/CLI.md#telark-insights)). Without a runtime the analyzer still decides every insight by its rules.

- **Network:** only analyzer pods reach port 11434; HTTPS egress only while `app.ollama.autoPull=true`.
- **Pulls:** the analyzer pulls the Settings model (default `granite4:350m-h`, 366 MB), retrying every 30 s; until then insights keep the rule text. Leave `ollama.ollama.models.pull` empty: the subchart's pull ignores `autoPull` and a failure crash-loops it.
- **Volume:** 6Gi with `helm.sh/resource-policy: keep`, for the default model plus one catalog model (a switch deletes the others, never on a `runtimeUrl`); 20Gi for 8B models.
- **Memory:** no limit, since Ollama counts page cache as used. Guaranteed QoS needs requests = limits ≥ 3 × model size + 1Gi.
- **Security:** read-only root, no capabilities, but root (models under `/root/.ollama`): the namespace meets Pod Security `baseline` only.

In `fast` mode, rules build insight cards in about 2 s; one short model call rewrites title and summary, else the rule text stays.

Profiles (`telark insights enable --profile tiny|cpu4|cpu8|gpu`; `cpu8` requests cpu 2, 8Gi, limit cpu 8). Mode and context are Helm values:

| Profile | Model | Requests / limits | Other values | Latency |
|---|---|---|---|---|
| tiny (default) | `granite4:350m-h` | cpu 250m, 1536Mi / cpu 2 | none | p50 3 s, p95 7 s |
| cpu4 | `qwen3:1.7b` | cpu 1, 4Gi / cpu 4 | `ANALYZER_NUM_THREAD=4` | 20–45 s |
| gpu / deep | `qwen3:4b-instruct` | cpu 1, 3Gi, 1 GPU / cpu 2, 1 GPU | `ollama.ollama.gpu.enabled=true`, `ANALYZER_MODE=deep`, `ANALYZER_CONTEXT_TOKENS` and `OLLAMA_CONTEXT_LENGTH` `8192` | seconds on GPU |

Settings offers and pulls only these models (generated by `make models-docs`). A model above twice the runtime's memory request asks first; one needing a missing GPU or more free disk is refused (409 `insufficient_disk`). A changed **ID** (digest prefix at license check) means the tag moved. Deep mode needs the `tools` capability.

<!-- models:start -->
| Model | License | Download | Memory | ID | Note |
|---|---|---|---|---|---|
| `granite4:350m-h` | Apache-2.0 | 366 MB | 1.0 GiB | `7145075ed3d6` | Default; CPU tiny |
| `granite4:350m` | Apache-2.0 | 708 MB | 0.9 GiB | `5eee845b49c4` | CPU tiny |
| `qwen3:1.7b` | Apache-2.0 | 1.4 GB | 2.4 GiB | `8f68893c685c` | CPU 4 vCPU; better prose |
| `qwen3:4b-instruct` | Apache-2.0 | 2.5 GB | 3.6 GiB | `0edcdef34593` | GPU / deep |
| `qwen2.5:7b` | Apache-2.0 | 4.7 GB | 8.0 GiB | `845dbda0ea48` | Deprecated: kept for installs that run it, no longer offered |

Never pulled, and checking one in Settings shows a license warning: `qwen2.5:3b` (Qwen Research (non-commercial)), `command-r7b` (CC-BY-NC-4.0 (non-commercial)), `exaone3.5` (EXAONE AI Model License (non-commercial)), `exaone-deep` (EXAONE AI Model License (non-commercial)), `codestral` (Mistral AI Non-Production License).
<!-- models:end -->

Ways to provide models:

- **Connected** (`autoPull=true`): Ollama gets port-443 egress to internet addresses only.
- **Air-gapped** (`autoPull=false`): a claim holding `models/` from `~/.ollama/models` (`ollama.persistentVolume.existingClaim`), or an image `FROM ollama/ollama:0.40.17` with `COPY models /models`, `ollama.persistentVolume.enabled=false` and `OLLAMA_MODELS=/models` in `ollama.extraEnv` (repeat the chart's entries). Never bake under `/root/.ollama`, which the volume hides.
- **Self-hosted** (`app.ollama.runtimeUrl`, `ollama.enabled=false`): any Ollama-API endpoint, no key, no ollama NetworkPolicy. Set `ANALYZER_NUM_THREAD` to its cores.

#### Recommendations

The analyzer also reviews each app's setup with deterministic rules, never the model, and shows recommendation cards on the Insights page.

- **When:** after each analysis, and from a 2-minute sweep (changed apps first, then any not reviewed for `ANALYZER_REVIEW_INTERVAL_SEC`) while the analyzer is enabled.
- **Production** apps get single-replica and missing-budget findings as warnings, plus the protection-plan rules. Per-workload rules use the workload's own namespace.
- **Usage** rules need 12 hourly samples from discovery's [usage rollups](../../docs/IMAGES.md#image-usage-and-version-comparison), so metrics-server or a metrics API.
- A rule fires only on complete reads. Insights contributors triage cards unless `insights.triageinsights.deny`.

#### Insights page

Discovery filters and pages every app's incidents and recommendations (`GET /api/v1/insights/get`, Read on insights, excluded namespaces hidden) from an in-memory index refreshed every 15 s, so the page works while the analyzer is off (503 until the first load).

#### `services.auth.env`

- `REDIS_DB` / `REDIS_POOL_SIZE` (`1` / `16`): keep the pool well above the cleanup workers (three types).
- `CLEANUP_WORKERS_PER_TYPE` (`2`): cleanup workers per type.
- `BOOTSTRAP_ADMIN` (`features.rbac.adminEmail`): bare-email passkey registration refuses it.
- `ENROLL_INVITE_TTL_SEC` (`3600`): enrollment link lifetime; a new link revokes the old ([Enrollment links](../../docs/CONFIGURATION.md#enrollment-links)).
- `SESSION_EXPIRY` (`24`): session hours; also bounds bootstrap sessions.
- `RATE_LIMIT_PER_CLIENT` / `GLOBAL` (`30` / `3000`): public sign-in starts per minute, then 429 ([Sign-in rate limits](../../docs/CONFIGURATION.md#sign-in-rate-limits)).
- `RATE_LIMIT_TRUSTED_HOPS` (`1` with ingress or gateway, else `0`): proxies appending to `X-Forwarded-For`; add one per L7 proxy in front.

#### `services.ui.env`

`TELARK_ANALYZER_INSTALLED` follows `services.analyzer.enabled`: nginx proxies to the analyzer only when its Service exists.

#### `services.registry.env`

The [registry reader](../../docs/IMAGES.md#registry-metadata), off by default, one replica, no Valkey.

- `REGISTRY_READER_INTERVAL_SEC` (`30`): cycle, one image per registry each, 10–3600.
- `REGISTRY_READER_DOCKER_HUB_GAP_SEC` (`600`): gap between Docker Hub reads (shared pull quota), ≤ 86400, `0` = none.

#### `services.scanner.env`

The [image scanner](../../docs/IMAGES.md#image-vulnerability-scanning), off by default; it runs in its own pod, without a Kubernetes token, and its egress reaches only DNS, Valkey and the registries outside the cluster.

- `SCANNER_DB_REPOSITORY` / `SCANNER_JAVA_DB_REPOSITORY` (`""`): mirrors of `ghcr.io/aquasecurity/trivy-db:2` / `trivy-java-db:1`.
- `SCANNER_IMAGE_TIMEOUT_SEC` (`900`): pull and read time per image.
- `SCANNER_MAX_IMAGE_MB` (`1024`): largest compressed image; larger ones are reported too large.
