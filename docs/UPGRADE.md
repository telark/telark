# Upgrade Telark

## Upgrade

1. **Back up.** An exporter two or more releases older than a migration step refuses to start on the migrated data, so the backup is the only way back that far. Where you run the control plane, take an etcd snapshot (`etcdctl snapshot save`). Elsewhere, or as well, back up the namespace with [Velero](https://velero.io/):

   ```sh
   velero backup create telark-before-upgrade --include-namespaces telark --wait
   ```

2. **Read the [upgrade notes](#upgrade-notes)** of every version after yours, up to the target, and do their "Before you upgrade" steps.

3. **Upgrade with the [CLI](CLI.md#telark-upgrade).** It keeps the values of the release, checks the upgrade before anything changes, and copies the data a new chart keeps on other volumes:

   ```sh
   telark upgrade --dry-run
   telark upgrade
   ```

   The target is the CLI's own version, unless you pass `--version <version>`. It upgrades one release at a time and refuses to skip a published one.

   **Or with plain Helm**, one release at a time too:

   ```sh
   helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark \
     --version <version> --reset-then-reuse-values
   ```

   Without `--reset-then-reuse-values`, pass every `--set` and `-f` flag you installed with, `--set app.mode=<mode>` included: as soon as you pass one value, Helm drops the others. Helm copies no data, so the notes mark what is yours to do. It also prints five `kyverno.io` deprecation warnings (`ClusterPolicy`, `Policy`, `CleanupPolicy`, `ClusterCleanupPolicy`, `PolicyException`) about the bundled Kyverno chart: ignore them.

4. **Check.** `telark upgrade` ends with `telark check`. After plain Helm, run it yourself. If the exporter doesn't start, its log names the [migration step](CRDS.md#migrations) that failed, which it retries on every restart: `kubectl logs -n telark deploy/telark-exporter-service`.

5. **Roll back if you must**, one release back, after the "Rolling back" notes of the version you leave:

   ```sh
   helm history telark -n telark
   helm rollback telark <revision> -n telark
   ```

   It works after a migration step too: the older exporter logs `lowered the record`, and the next upgrade runs the newer steps again. To go back further, [restore the backup](#restore-a-backup).

**CRDs you manage yourself** (`crds.enabled=false`): upgrade `telark-crds` before `telark`, every time ([chart README](../charts/telark/README.md#upgrade-order)). Otherwise the chart upgrades them with the app.

### Rolling back to an install revision of 0.1.0 to 0.2.3

Roll back to a revision an upgrade made, not to the install itself. Those install revisions name no storage class, so Helm would remove it from the exporter's claims, and the rollback fails with `PersistentVolumeClaim "telark-exporter-snapshots-pvc" is invalid: spec: Forbidden: spec is immutable`, and the same for the reports claim. Install revisions from 0.3.0 on roll back cleanly.

If you already ran it, no data is lost and everything else rolled back, but the release stays `failed`. Upgrade again to the version you rolled back to, which ends `deployed`. Helm doesn't delete what a later revision added: after 0.3.0, see [its rollback notes](#after-a-failed-rollback).

### Volume sizes

These stop an upgrade, with the CLI and with Helm:

| Change | What to do |
|---|---|
| `nats.config.jetstream.fileStore.pvc.size`, any change | Keep the installed size on every upgrade, or run the printed command once and upgrade again: `kubectl delete statefulset -n telark telark-nats-server --cascade=orphan`. The pod, claim and data stay, and the claim keeps its size |
| A smaller `valkey.persistence.size` | Keep the claim's size. It can grow where its storage class allows it |
| A smaller `ollama.persistentVolume.size` | Keep the size the error names |

Cluster-less renders can't see the live sizes: run the NATS command before the sync ([GitOps](CONFIGURATION.md#gitops-cluster-less-renders)).

### Turning on the VPA later

Helm installs a subchart's CRDs only on `helm install`. Before an upgrade that sets `vpa.enabled=true`, apply them, at the `vpa` version in `charts/telark/Chart.yaml`, or no service gets a VerticalPodAutoscaler:

```sh
helm pull vpa --repo https://charts.fairwinds.com/stable --version 5.1.0 --untar --untardir /tmp/telark-vpa
kubectl apply --server-side -f /tmp/telark-vpa/vpa/crds/
```

## Restore a backup

1. **Remove the installed release and its namespace.** Into a running release, the policy `telark-bootstrap-anchor` refuses the `TelarkConfig` status, migration record included, and the restore ends `PartiallyFailed`:

   ```sh
   telark uninstall
   kubectl delete namespace telark
   ```

2. **Restore**, with the status of the three kinds that keep state there, which Velero otherwise leaves out:

   ```sh
   velero restore create telark-restore --from-backup telark-before-upgrade \
     --status-include-resources applications.telark.io,protectionplans.telark.io,telarkconfigs.telark.io \
     --exclude-resources authrequests.telark.io,sessions.telark.io --wait
   ```

   Keep both exclusions: a restored `AuthRequest` runs again, so a past `telark auth reset` would remove the bootstrap account's passkeys once more, and a restored `Session` brings back one that was signed out. Everyone signs in again, and `telark auth enroll` continues a request that was open.

3. **Install the Telark version the backup came from.**

4. **Remove old bootstrap passkeys.** A passkey of the bootstrap account deleted since the backup is trusted again. Delete each one again, or run `telark auth reset` and enroll again ([Recovery requests](CONFIGURATION.md#recovery-requests)).

To restore other objects into a namespace where Telark runs, add Velero's ServiceAccount to `app.security.crdGuard.extraAllowedUsers` while the [CRD write guard](CONFIGURATION.md#crd-write-guard) is on.

## Upgrade notes

A version not listed changes no CRD schema and has no migration step. **Helm only** marks what `telark upgrade` does for you. Every other step is yours with both.

### 0.3.1

#### In short

Adds the [image scanner](CONFIGURATION.md#image-vulnerability-scanning), off by default: `telark scan enable` turns it on. Only a Valkey Secret of your own needs a step first.

#### Before you upgrade

**With `valkey.auth.usersExistingSecret` set**, add a key for the new Valkey user `scanner`, also while the scanner is off, or Valkey doesn't start. The Secret the chart generates gets it by itself. With your Secret's name:

```sh
kubectl patch secret telark-gitops-valkey-users -n telark --type merge \
  -p "{\"stringData\":{\"scanner\":\"$(openssl rand -hex 24)\"}}"
```

#### What changes

- With the scanner on, discovery queues each running image version for a scan once, and the Images pages and the version comparison show the findings. Anyone with Contributor on Images can ask for a new scan of a version.
- A new deny rule, `settings.editimagesettings.deny`, keeps a Settings Owner from changing `spec.images`, the registry reader's Secret included. No stored role has it, so nobody's access changes.

#### Rolling back

Remove that rule from your roles first. 0.3.0 doesn't know it: it would no longer deny anything, and every save of such a role's rules would answer 400. Lower the role's Settings level if its users must not change the image settings.

#### CRD fields and migrations

No migration step. New optional fields on `TelarkConfig`: `spec.images.scanning` (`enabled`, `rescanIntervalHours`, `skipRegistries`).

### 0.3.0

#### In short

Needs Kubernetes 1.34. Valkey replaces Redis, NATS moves to its official chart, and each service gets its own identity. `telark upgrade` copies Redis' keys and moves most values. Telark's API is down from the copy until the upgrade is through.

#### Before you upgrade

1. **Run Kubernetes 1.34 or newer.** On an older cluster the upgrade stops with `chart requires kubeVersion` (`>=1.34.0-0`), and `telark check --pre` fails. Upgrade the cluster first, while 0.2.x runs: its Kyverno 1.19 supports 1.33 to 1.36. A cluster-less `helm template` from an older Helm needs `--kube-version`.

2. **Upgrade CRDs you manage yourself first** (`crds.enabled=false`). On the older schemas every sign-in of the bootstrap account fails, `telark auth enroll` and `telark auth reset` can't run, and a recovery stops with "upgrade the telark-crds chart first".

3. **Delete the legacy Kyverno policies.** Kyverno 1.20 doesn't run the `kyverno.io` kinds `ClusterPolicy`, `Policy`, `CleanupPolicy`, `ClusterCleanupPolicy` and `PolicyException`, and the upgrade stops while any exists, listing them.

   - **Telark's own** remain only on an install that started on 0.1.x. Upgrade to 0.2.3 first and wait until every active plan reads Healthy, since on 0.1.x they enforce the plans. Then delete them:

     ```sh
     kubectl delete policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
     kubectl delete clusterpolicies.kyverno.io telark-inject-modifier --ignore-not-found
     ```

   - **Yours** stop enforcing: migrate them to the `policies.kyverno.io` kinds ([Kyverno's guide](https://kyverno.io/docs/guides/migration-to-cel/)), or accept that with `--set kyverno.upgrade.acknowledgeLegacyPoliciesNotEnforced=true`. Kyverno 1.20 also refuses to create or update them, so a GitOps app that still applies them fails.
   - **Air-gapped clusters** need the image `kyverno/kyverno-cli`, for installs too: the hook Job `telark-kyverno-check-legacy-policies` runs it. Cluster-less renders are checked by that Job alone.

4. **Change these values.** `telark upgrade` moves only what the release stores, and says so in `--dry-run` too. A values file you pass is yours to edit.

   | Value | What to do |
   |---|---|
   | `app.security.breakGlass.waitHours` | Rename to `app.auth.request.waitHours`, or the schema refuses it. **Helm only** for a stored value |
   | `services.auth.env.BREAK_GLASS_WAIT_HOURS`, `services.exporter.env.BREAK_GLASS_WAIT_HOURS` | Rename to `AUTH_REQUEST_WAIT_HOURS` |
   | `app.security.serviceToken` | Remove it, or the schema refuses it. When the release stores it, pass `--set app.security.serviceToken=null`. The older `app.serviceToken` is ignored. GitOps renders name two Secrets of their own instead ([GitOps](CONFIGURATION.md#gitops-cluster-less-renders)) |
   | `services.<svc>.serviceAccount.name` | Give each service its own: the exporter and discovery don't start when two share one |
   | `kyverno.nameOverride`, `kyverno.fullnameOverride`, `kyverno.namespaceOverride` | Refused: remove them, as in `--set kyverno.nameOverride=null` |
   | `valkey.auth.aclUsers`, if you set it | Add `~images:*` to discovery's user and the read-only `%R~images:*` to the analyzer's, or discovery's passes fail with `NOPERM` and the image insights stay off |
   | Bitnami's keys under `nats` | [NATS values](#nats-values-in-030) |
   | Any key under `redis` | [Redis values](#redis-values-in-030) |

5. **Let a storage move started on 0.2.x finish.** 0.3.0 has no `migrate-storage` and no init container to run it.

6. **Install the [CLI](CLI.md)**, and grant `app.auth.request.subjects` to whoever besides a cluster admin must run `telark auth enroll`. It replaces `kubectl exec … ./main break-glass` ([First admin](INSTALL.md#2-first-admin)).

7. **Helm only:**
   - Pass `--reset-then-reuse-values` or all your flags, never `--reuse-values`. That keeps the 0.2.x defaults: the render fails without `services.registry`, the guard names NATS keys you never set, the Valkey users lack the `images:*` rules, and the exporter has no `SESSION_EXPIRY`, so it refuses every bootstrap sign-in (403) when auth's value is above 24.
   - [Copy Redis' keys](#copying-redis-keys-by-hand), or the upgrade is refused.
   - Pass `--set ollama.enabled=true` to keep the bundled Ollama, now off by default. Otherwise it is removed, its model volume stays, and Insights goes on with its rules.
   - Copy the exporter's data if you also change its storage class ([Exporter storage](CONFIGURATION.md#exporter-storage)).

#### What changes

**During the rollout.** Old and new pods refuse each other's calls (401), so a sign-in, a dashboard action or `telark auth enroll` can fail for a minute or two: try again once every pod runs 0.3.0. The bootstrap account's sign-in, its approval of a request and its new passkeys (409) can be refused too. The Redis copy stops the services first, so this happens only without it, as with `app.upgrade.startValkeyEmpty=true`.

**Sign-in and the bootstrap account**

- The bootstrap account's sessions end: it signs in again. The exporter now keeps its own copy of that account's passkeys, the anchor, and asks for a confirmation with an existing passkey before it adds one ([security model](security/README.md#the-anchor)).
- A bootstrap session lasts at most `services.auth.env.SESSION_EXPIRY` (24 hours by default). Set it under auth only: the chart passes it to the exporter. Lowering it ends that account's longer sessions at once.
- Break-glass is now called auth: `/api/v1/auth/break-glass-alerts` is `/api/v1/auth/alerts`, the page `/break-glass` is `/auth/request`, and logs and notices say "auth request", with the Kubernetes user who opened it.
- An open recovery or replacement request survives, but its old approval link doesn't: `telark auth enroll` prints a new one. A recovery no longer waits 45 seconds before its link, and the Redis key `auth:webauthn:frozen:<user>` is gone.
- [`telark auth reset`](CONFIGURATION.md#reset) is new and replaces the `kubectl patch` of `status.bootstrap.pinnedAt`, which is now refused. `app.auth.bootstrap.deviceBoundOnly` is new and off ([Device-bound bootstrap passkeys](CONFIGURATION.md#device-bound-bootstrap-passkeys)).

**Service identities and permissions**

- Each service signs its calls with its own ServiceAccount token ([security model](security/README.md#service-identities)). The shared `TELARK_SERVICE_TOKEN` is gone at once.
- New keys in the Secrets `telark-auth-signing-key` and `telark-events-signing-key`, both kept on uninstall, sign auth's entries and the webhook events. Enrollment links and invites from before the upgrade stop working, a sign-in or registration in progress (a pending self-registration too) starts over, and webhook events not yet delivered are dropped.
- `kubectl exec`, `kubectl attach` and `kubectl debug` on pods of the release namespace are refused unless your username is in `app.security.exec.allowedUsers`, empty by default. `kubectl create token` for a Telark ServiceAccount is refused to everyone ([Exec into Telark pods](CONFIGURATION.md#exec-into-telark-pods)). `kubectl logs` and `kubectl port-forward` still work.
- `kubectl delete` of the `TelarkConfig` answers Forbidden while the release is installed ([Full teardown](INSTALL.md#full-teardown)).
- `./main backfill-finalizers`, `BACKFILL_BATCH_SIZE` and `BACKFILL_BATCH_PAUSE_MS` are gone: auth restores a missing cleanup finalizer within a minute. [`telark uninstall`](CLI.md#telark-uninstall) clears them, and a plain `helm uninstall` leaves them to a kubectl command ([Uninstall](INSTALL.md#uninstall)), since the hooks `telark-uninstall-finalizers` and `telark-uninstall-stop-auth` are gone.

| New object | For |
|---|---|
| Policies `telark-auth-request`, `telark-bootstrap-anchor`, `telark-pod-exec`, `telark-service-account-token`, each with a `-binding` | The rules above, with the CRD guard on or off |
| ClusterRole `telark-auth`, with a RoleBinding once `app.auth.request.subjects` is set | Running `telark auth enroll` |
| ClusterRole `telark-auth-reset`, bound to nobody | Running `telark auth reset` |
| ClusterRoleBinding `telark-exporter-service-auth-delegator` (`system:auth-delegator`) | The exporter's token reviews. Discovery's ClusterRole gains `create` on `tokenreviews` |
| `authrequests` and `authrequests/status` in the exporter's Role and the CRD guard | The new CRD |
| Env vars `TELARK_SERVICE_CALLERS` (exporter, discovery), `AUTH_REQUEST_RETENTION_DAYS` (`"30"`), `SESSION_EXPIRY`, `BOOTSTRAP_DEVICE_BOUND_ONLY` (exporter) | Set by the chart |

**Policy engine**

- Kyverno moves from 1.19.2 to 1.20.0 (chart 3.10.0), for Kubernetes 1.34 to 1.37. Plan reports now name a decision's rule `validation`, so a run that spans the upgrade counts each policy's decisions twice, under that name and an empty one.
- The uninstall hook `telark-kyverno-webhook-cleanup` has its own ServiceAccount and roles, only while an uninstall runs, and the Role and RoleBinding `telark-kyverno-scale` are gone. After a failed hook on Helm 3.18 or older, run the uninstall again. An uninstall leaves the five legacy `kyverno.io` CRDs ([Full teardown](INSTALL.md#full-teardown)).

**NATS and Valkey**

- NATS runs from the official chart (`nats` 2.15.3) with the same image, `docker.io/nats:2.12.15-scratch`, and the ServiceAccount `telark-nats`. The StatefulSet `telark-nats-server` on the claim `telark-nats-js-telark-nats-server-0` replaces `telark-nats`, and the Services list only port 4222. It starts with an empty stream, which discovery fills again within minutes.
- Valkey 9.1.3 (official `valkey` chart 1.0.0) replaces Redis, as the Deployment `telark-valkey` on a new claim of that name. The env vars keep their `REDIS_*` names. Each service signs in as its own user, with the passwords in the Secret `telark-valkey-users`, and TLS is available ([Valkey users and TLS](CONFIGURATION.md#valkey-users-and-tls)).
- With `global.imagePullSecrets` in the `{name: ...}` form, the kubelet warns about one Secret name that doesn't exist on the Valkey pod: ignore it. The right ones come from the ServiceAccount `telark-valkey`.

**Insights and images**

- Ollama is off by default (`ollama.enabled=false`), and `telark upgrade` keeps it on a release that runs it from the old default. It moves from 0.17.7 to 0.40.17 (subchart 1.96.0) and loads the models on the volume. One pulled by an older version may be converted at its first load, with the original kept on the volume until you delete it ([Ollama's notes](https://github.com/ollama/ollama/releases/tag/v0.40.2)).
- A fresh install uses `granite4:350m-h` (366 MB). Yours keeps its model, and `granite4:350m` stays in the catalog.
- The [image inventory](CONFIGURATION.md#image-inventory) is new. The built-in roles get its `images` scope.
- [Registry metadata](CONFIGURATION.md#registry-metadata) is new: the Deployment and NetworkPolicy `telark-registry-reader` and the ServiceAccount `telark-registry-reader-sa`, with egress on `services.registry.egressPorts` (443 and 6443) and the resource requests of one more service. Turn it off with `services.registry.enabled=false`.
- [Usage rollups and the version comparison](CONFIGURATION.md#image-usage-and-version-comparison) are new. The usage insights read them, so they stay silent for at least 13 hours after the upgrade, and while the sampler is off.
- A workload's CPU and memory now come from the pods it controls, not from pods with a matching name, so some numbers appear (coredns, Kyverno) and others drop (`web` no longer counts `web-api`).

#### After the upgrade

1. **Helm only:** start the services the copy left stopped ([last step of the copy](#copying-redis-keys-by-hand)).
2. **Turn auth alerts off again** in Settings → Authentication if you had them off: the upgrade resets the switch to on.
3. **Issue open enrollment links and invites again.**
4. **Add the `images` scope to your custom roles** whose users need the Images pages.
5. **Delete the old token Secret:** `kubectl delete secret telark-service-token-secret -n telark`. You may delete the Valkey hash `analyzer:usage` too.
6. **Once you no longer need `helm rollback`**, delete the old claims and Secret. After this, a rollback finds no Redis data:

   ```sh
   kubectl delete pvc data-telark-nats-0 redis-data-telark-redis-master-0 -n telark
   kubectl delete secret telark-redis-secret -n telark
   ```

#### Rolling back

- **Redis comes back as it was at the upgrade**, on its own claim and Secret. What 0.3.0 wrote stays in the claim `telark-valkey` and is not carried back. The next upgrade copies again.
- **NATS** comes back on its claim `data-telark-nats-0` and replays events up to 24 hours old, which does no harm. The new claim stays until you delete it.
- **Service token and auth alerts.** 0.2.x generates a new `telark-service-token-secret`, and 0.2.3 turns the auth alerts on.
- **Bootstrap account.** A recovery the rollback cut ends `Failed`: run `telark auth enroll` again. A passkey added while 0.2.x runs can't sign in after the next upgrade: sign in with another one, delete it and add it again.
- **Images.** 0.2.x drops `spec.images.registrySecret` and `spec.settings.imagesView` on the next write.

##### After a failed rollback

A [rollback to a 0.2.3 install revision](#rolling-back-to-an-install-revision-of-010-to-023) fails and leaves what 0.3.0 added running. Delete the idle NATS server and its claim:

```sh
kubectl delete statefulset telark-nats-server -n telark
kubectl delete pvc telark-nats-js-telark-nats-server-0 -n telark
```

The Deployment `telark-valkey` keeps running too, also through an upgrade back to 0.2.3. The next copy to 0.3.0 stops it first, with `telark upgrade` or by hand.

#### CRD fields and migrations

No migration step. A new CRD, `AuthRequest` (`authrequests.telark.io`), and new optional fields:

| CRD | Field | Holds |
|---|---|---|
| `TelarkConfig` | `spec.authAlerts.notifyAdmins` | The auth alerts switch, in place of `spec.breakGlassAlerts.notifyAdmins` |
| `TelarkConfig` | `spec.images.registrySecret` (`namespace`, `name`) | The pull secret the registry reader uses; unset until someone sets it |
| `TelarkConfig` | `status.bootstrap.requests[].requestedBy` | The Kubernetes user who opened the request; empty on one opened before the upgrade |
| `TelarkConfig` | `status.bootstrap.passkeys`, `generation`, `freeze` | The bootstrap account's anchor and freeze, written only by the exporter. `passkeys[].addedBy` takes the value `co-sign` too |
| `AuthRequest` | `spec.reset`, `status.resetAt` | A `telark auth reset`, and the exporter's mark that it ran: it never resets on that object again |
| `Session` | `spec.proof` | The bootstrap account's sign-in proof |
| `User` | `spec.settings.imagesView` (`packages` or `ledger`) | The Images list's view; unset until someone sets it |

#### NATS values in 0.3.0

An upgrade that still sets a key of Bitnami's chart stops and names it. `telark upgrade` moves the stored ones marked "moves it". For the others, and for all of them with plain Helm, set the new key yourself and drop the stored old one with `--set <key>=null`. Both charts have `nats.service` and `nats.serviceAccount`, so null the key the error names there, never the whole block.

| 0.2.x (Bitnami) | 0.3.0 (official chart) | `telark upgrade` |
|---|---|---|
| `nats.persistence.size` | `nats.config.jetstream.fileStore.pvc.size` | moves it |
| `nats.persistence.storageClass` | `nats.config.jetstream.fileStore.pvc.storageClassName` | moves it, except `-` (no class): set `nats.config.jetstream.fileStore.pvc.merge.spec.storageClassName` to `""` |
| `nats.persistence.enabled` | `nats.config.jetstream.fileStore.pvc.enabled` | moves `true`. `false` has no equivalent: without its claim JetStream has nowhere to write |
| `nats.persistence.accessModes`, `.annotations`, `.selector` | `nats.config.jetstream.fileStore.pvc.merge`, as `spec.accessModes`, `metadata.annotations`, `spec.selector` | stops |
| `nats.persistence.path`, `.existingClaim`, `.labels`, `.dataSource` | none: Bitnami's chart never read them, so drop them | stops |
| `nats.image.registry`, `.repository`, `.tag`, `.digest`, `.pullPolicy` | `nats.container.image.*`, same names | moves it |
| `nats.image.pullSecrets` | `global.imagePullSecrets`, for every Telark pod | stops |
| `nats.image.debug` | none: drop it | stops |
| `nats.nodeSelector`, `.tolerations`, `.affinity`, `.topologySpreadConstraints`, `.priorityClassName`, `.schedulerName`, `.hostAliases`, `.automountServiceAccountToken` | `nats.podTemplate.merge.spec.*`, same names | moves it |
| `nats.podAnnotations`, `nats.podLabels` | `nats.podTemplate.merge.metadata.annotations`, `.labels` | moves it |
| `nats.updateStrategy`, `nats.podManagementPolicy` | `nats.statefulSet.merge.spec.*`, same names | moves it |
| `nats.pdb.create` | `nats.podDisruptionBudget.enabled` | moves it |
| `nats.pdb.maxUnavailable`, `.minAvailable` | `nats.podDisruptionBudget.merge.spec.maxUnavailable`. The chart sets `maxUnavailable: 1`, so `minAvailable` has no home | stops |
| `nats.serviceAccount.create` | `nats.serviceAccount.enabled` | moves it |
| `nats.serviceAccount.annotations`, `.automountServiceAccountToken` | `nats.serviceAccount.merge.metadata.annotations`, `nats.serviceAccount.merge.automountServiceAccountToken` | moves it |
| `nats.service.type`, `.annotations` | `nats.service.merge.spec.type`, `nats.service.merge.metadata.annotations` | moves it |
| `nats.service.clusterIP`, `.ports`, `.nodePorts` and the other `nats.service` keys | `nats.service.merge.spec`, as Service fields. The ports come from `nats.config` | stops |
| `nats.resources` | `nats.container.resources`, which merges into Telark's sizes: set requests and limits together | stops |
| `nats.resourcesPreset` | `nats.container.resources` | stops |
| `nats.podSecurityContext`, `nats.containerSecurityContext` | `nats.podTemplate.merge.spec.securityContext`, `nats.container.merge.securityContext`, without Bitnami's `enabled` | stops |
| `nats.persistentVolumeClaimRetentionPolicy` | `nats.statefulSet.merge.spec.persistentVolumeClaimRetentionPolicy`, without `enabled` | stops |
| `nats.livenessProbe`, `.readinessProbe`, `.startupProbe` and their `custom` forms | `nats.container.merge.livenessProbe`, `.readinessProbe`, `.startupProbe`, without `enabled` and on the port `nats` (Bitnami's was `client`). A handler other than Telark's `tcpSocket` needs `nats.container.patch` | stops |
| `nats.configuration`, `nats.auth`, `.tls`, `.cluster`, `.jetstream`, `.debug`, `.maxConnections`, `.maxControlLine`, `.maxPayload`, `.writeDeadline` | `nats.config`: the chart builds the server config from it, and `nats.config.merge` adds to it | stops |
| `nats.extraEnvVars`, `.extraEnvVarsCM`, `.extraEnvVarsSecret` | `nats.container.env`, a map from each name to its value or `valueFrom`, and `nats.container.merge.envFrom` | stops |
| `nats.extraVolumes`, `.extraVolumeMounts`, `.initContainers`, `.sidecars`, `.lifecycleHooks`, `.command`, `.args` | `nats.podTemplate.patch` and `nats.container.patch`, as JSON patches | stops |
| `nats.metrics` | `nats.promExporter`, which needs `nats.config.monitor`, off because the endpoint is unauthenticated | stops |
| `nats.replicaCount`, `nats.networkPolicy` and any other key | none: Telark runs one NATS server behind its own NetworkPolicy, so drop them | stops |

#### Redis values in 0.3.0

Any key left under `redis` stops the upgrade and is named. Move and drop them as for NATS:

| 0.2.x (Bitnami) | 0.3.0 (Valkey chart) | `telark upgrade` |
|---|---|---|
| `redis.master.persistence.size` | `valkey.persistence.size` | moves |
| `redis.master.persistence.storageClass` | `valkey.persistence.storageClass` (`-` has no equivalent: drop it) | moves, except `-` |
| `redis.master.resources` | `valkey.resources` | moves |
| `redis.master.nodeSelector`, `.tolerations`, `.affinity`, `.topologySpreadConstraints`, `.priorityClassName` | the same names under `valkey` | moves |
| `redis.master.podAnnotations`, `.podLabels` | `valkey.podAnnotations`, `valkey.podLabels` | moves |
| `redis.auth.existingSecret` (key `redis-password`) | `valkey.auth.usersExistingSecret`, a Secret with one key per user ([GitOps](CONFIGURATION.md#gitops-cluster-less-renders)) | stops |
| `redis.image.*` | `valkey.image.*`, for a Valkey image: a Redis image doesn't work | stops |
| `redis.architecture`, `redis.master.disableCommands`, `redis.networkPolicy` and any other key | none: Telark runs one Valkey behind its users and its chart's NetworkPolicy, so drop them | stops |

#### Copying Redis' keys by hand

**Helm only**: `telark upgrade` does all of this ([Moving the keys to Valkey](CLI.md#moving-the-keys-to-valkey)). A plain `helm upgrade` is refused while the StatefulSet `telark-redis-master` runs and its keys aren't copied. A cluster-less render (Argo CD, Flux) can't see it and refuses nothing: copy before the sync.

To skip the copy, pass `--set app.upgrade.startValkeyEmpty=true`. **That loses** the analyzer's insights, bell notifications, pending invites and enrollment links, and queued webhooks. Locks, queues and caches rebuild.

Adapt the commands first:

- **Claim and password:** your own claim size and storage class where you set them, and the Secret and key of `redis.auth.existingSecret` where you named one.
- **Private registry:** your own image names, and your pull Secret in the Job's pod spec (`imagePullSecrets: [{name: <secret>}]`).

The second `kubectl scale` stops a Valkey that a failed rollback left running, since two servers on one claim corrupt its file. Without one it reports `telark-valkey` not found, which is fine. Apply the Job only once `kubectl describe pvc -n telark telark-valkey` shows `Used By: <none>`.

```sh
kubectl apply -n telark -f - <<'EOF'
apiVersion: v1
kind: PersistentVolumeClaim
metadata:
  name: telark-valkey
  labels:
    app.kubernetes.io/managed-by: Helm
  annotations:
    meta.helm.sh/release-name: telark
    meta.helm.sh/release-namespace: telark
    helm.sh/resource-policy: keep
spec:
  accessModes: [ReadWriteOnce]
  resources:
    requests:
      storage: 2Gi
EOF
kubectl scale deployment -n telark --replicas=0 telark-auth-service telark-discovery-service \
  telark-exporter-service telark-notifier-service telark-analyzer-service
kubectl wait -n telark --for=delete pod -l telark-redis-client=true --timeout=2m
kubectl scale deployment -n telark --replicas=0 telark-valkey
kubectl wait -n telark --for=delete pod -l app.kubernetes.io/name=valkey --timeout=2m
kubectl apply -n telark -f - <<'EOF'
apiVersion: batch/v1
kind: Job
metadata:
  name: telark-redis-copy
spec:
  backoffLimit: 2
  template:
    metadata:
      labels:
        telark-redis-client: "true"
    spec:
      restartPolicy: Never
      automountServiceAccountToken: false
      securityContext:
        runAsNonRoot: true
        runAsUser: 1000
        runAsGroup: 1000
        fsGroup: 1000
        seccompProfile:
          type: RuntimeDefault
      initContainers:
        - name: valkey
          image: docker.io/valkey/valkey:9.1.3
          restartPolicy: Always
          command: [valkey-server]
          args: [--dir, /data, --bind, 127.0.0.1, --appendonly, "yes", --save, ""]
          startupProbe:
            exec:
              command: [valkey-cli, ping]
            periodSeconds: 1
            failureThreshold: 60
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: [ALL]
          volumeMounts:
            - name: valkey-data
              mountPath: /data
      containers:
        - name: copy
          image: ghcr.io/telark/exporter:0.3.0
          command: [/app/copy-keys]
          args: ["telark-redis-master:6379", "127.0.0.1:6379"]
          env:
            - name: REDIS_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: telark-redis-secret
                  key: redis-password
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities:
              drop: [ALL]
      volumes:
        - name: valkey-data
          persistentVolumeClaim:
            claimName: telark-valkey
EOF
kubectl wait -n telark --for=condition=complete job/telark-redis-copy --timeout=30m
kubectl annotate pvc telark-valkey -n telark --overwrite \
  telark.io/redis-copied-from="$(kubectl get statefulset telark-redis-master -n telark -o jsonpath='{.metadata.uid}')"
```

Then upgrade, and start the services the upgrade leaves stopped (the autoscaled ones):

```sh
kubectl scale deployment -n telark --replicas=1 telark-auth-service telark-discovery-service \
  telark-exporter-service telark-notifier-service telark-analyzer-service
```

- **Running it twice is safe:** the copy empties the new claim first. It stops on a key type it doesn't know and names the key.
- **A pull error** doesn't end `kubectl wait`. When `kubectl get pods -n telark -l job-name=telark-redis-copy` shows `ImagePullBackOff` or `ErrImagePull`, delete the Job, fix the image or its registry access, and apply it again.
- **If the services ran on Redis again after the copy**, for example because the upgrade stopped and you scaled them back up, remove the annotation and copy again. Otherwise Valkey starts without what Redis got since: `kubectl annotate pvc telark-valkey -n telark telark.io/redis-copied-from-`.

### 0.2.1

#### In short

The CRDs and the API limit the length and count of what people type ([Input validation](security/README.md#input-validation)).

#### Before you upgrade

Shorten every stored value past a limit [below](#limits-in-021): such an object fails its next write until the field is fixed.

#### What changes

- The API trims typed text and answers 400, naming the field, for a value past its limit or with a control or invisible character. That includes role `validity.durationHours` outside 1–8760 and `snapshots.maxPerApp` outside 1–100.
- Full names take letters, marks, spaces, `'`, `-` and `.`. Usernames, group and role names take `[a-zA-Z0-9_-]`. A stored value that breaks this keeps loading, but an edit that resends it answers 400.
- The OIDC key set is capped at 64 KiB.
- A `PATCH` the CRD schema refuses answers 422 instead of 500.

#### Rolling back

0.2.0 brings back its CRDs without the limits. Nothing is lost.

#### CRD fields and migrations

No migration step and no new field, only limits.

##### Limits in 0.2.1

| CRD | Field | Limit |
|---|---|---|
| `AccessRole` | `spec.description` | 1–500 characters (was up to 500) |
| `AccessRole` | `spec.validity.durationHours` | 1–8760 |
| `Passkey` | `spec.deviceName` | 1–64 characters |
| `Session` | `spec.deviceMetadata.browser`, `device`, `os`, `location`, `userAgent` | up to 256 characters each |
| `User` | `spec.email` | up to 254 characters |
| `User` | `spec.avatar.seed` | up to 64 characters |
| `User` | `spec.avatar.style` | one of `avataaars`, `adventurer`, `big-smile`, `bottts`, `fun-emoji`, `identicon`, `lorelei`, `micah`, `miniavs`, `open-peeps`, `personas`, `pixel-art` |
| `TelarkConfig` | `spec.excludedNamespaces` | up to 200 items, each a DNS-1123 label of up to 63 characters |
| `TelarkConfig` | `spec.snapshots.maxPerApp` | 1–100 |
| `TelarkConfig` | `spec.oidc.googleClientID` | up to 256 characters |
| `ProtectionPlan` | `spec.participantRefs` | up to 50 items |
| `ProtectionPlan` | `spec.scope.applicationRefs`, `spec.scope.namespaces` | up to 200 items each |
| `ProtectionPlan` | `spec.policies[].params.tags`, `spec.policies[].params.imagePatterns` | up to 50 items of up to 256 characters each |
| `ProtectionPlan` | `status.reason` | up to 500 characters (the exporter cuts a longer failure reason) |

### 0.2.0

#### In short

Everyone signs in again once. Plans move to Kyverno's new policy kinds, and 0.1.x's policies are yours to delete afterward. Adds repeating plans, plan kinds and the pinned bootstrap account.

#### Before you upgrade

1. **Upgrade CRDs you manage yourself first:** an older schema refuses `repeating` and silently drops `kindRef`.
2. **Helm only:** pass `--reset-then-reuse-values` or all your flags, never `--reuse-values`, or the render fails (`nil pointer evaluating interface {}.existingSecret`).
3. **Behind another proxy, a NodePort or a LoadBalancer**, check `RATE_LIMIT_TRUSTED_HOPS` and the `ui` Service's `externalTrafficPolicy`: auth now limits sign-in starts per client, then answers 429 ([Sign-in rate limits](CONFIGURATION.md#sign-in-rate-limits)).
4. **Move renamed values.** Neither `telark upgrade` nor Helm moves them. The old paths still work and win over the new ones, a later release removes them, and the install notes list those you still set. While the release stores an old path, a value on the new one has no effect: set the old path, or upgrade with `--reset-values` and all your flags on the new paths.

| Old path | New path |
|---|---|
| `app.crdGuard.*` | `app.security.crdGuard.*` |
| `app.networkPolicy.enabled` | `app.security.networkPolicy.enabled` |
| `app.serviceToken.*` | `app.security.serviceToken.*` |
| `app.kubectlImage` | `app.image.kubectl` |
| `app.kyverno.enabled` | `kyverno.enabled` |
| `app.ollama.enabled` | `ollama.enabled` |
| `app.kyverno.failOpen` | removed: set `kyverno.features.forceFailurePolicyIgnore.enabled`, the one Kyverno reads (a different `failOpen` still fails the render) |

#### What changes

- **Sign-in** uses an HttpOnly cookie instead of `localStorage` ([Passkeys and HTTPS](INSTALL.md#passkeys-and-https)). Upgrade the dashboard and the services together. Sign-in answers no longer carry `sessionToken`: API clients keep sending `X-Session-Token`, and a change that relies on the cookie needs `X-Requested-With`.
- **Enrollment links** from before the upgrade stop working, and a passkey registration in progress starts again.
- **The bootstrap account is pinned** at the exporter's start: the `app.auth.bootstrap.admin` account if it has a passkey, else the oldest bootstrap account that has one. Every other account loses `bootstrap` and keeps its roles. From then on, a new bootstrap admin goes through a request ([Recovery requests](CONFIGURATION.md#recovery-requests)), and administrators see the account as "Bootstrap account".
- **Auth alerts** are on by default ([Auth alerts](CONFIGURATION.md#auth-alerts)).
- **Reports take more room** in `app.persistence.reportsSize`. A deleted plan's kept reports stay in `kept/` until someone deletes them, and each repeating plan keeps its newest 100 window reports of up to 16 MiB each, about 1.6 GiB at most.
- **Plan kinds.** Categories get the `plan-kinds` scope and four built-in kinds (QA, Testing, Release, Maintenance window). Existing plans get no kind and keep their schedule.
- **Deny rules** that aren't `<scope>.<action>.deny` with a known scope and action, such as a bare `rollbackapplication` for `applications.rollbackapplication.deny`, answer 400 on role create and patch. Stored ones keep loading and never denied anything: replace them, since an edit of the role's scopes answers 400 while one stays.
- **Refusal messages** name the plan by its name instead of its ID and end with ` (requested by "<username>")`.
- **`telark.io/last-modified-at`** has fractional seconds (RFC 3339), so a script that reads it must accept them.
- **Plan policies** are now `policies.kyverno.io/v1` `NamespacedValidatingPolicy` objects under the same names, and the last-modified policy a `MutatingPolicy` ([Last-modified annotations](CONFIGURATION.md#last-modified-annotations)). Discovery deploys them by itself.

#### After the upgrade

1. **Check Members** for accounts that lost `bootstrap`.
2. **Create new enrollment links** from Members, and a new one for the bootstrap admin ([First admin](INSTALL.md#2-first-admin)).
3. **Once every active plan reads Healthy, delete 0.1.x's policies**, which `telark upgrade` and Helm both leave. Until then a refusal can show twice in a plan's admission decisions:

   ```sh
   kubectl delete policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
   kubectl delete clusterpolicies.kyverno.io telark-inject-modifier
   ```

   Both must be gone before 0.3.0. These return nothing then: `kubectl get policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark` and `kubectl get clusterpolicies.kyverno.io telark-inject-modifier --ignore-not-found`.

#### Rolling back

Before the rollback to 0.1.x:

1. **Cancel repeating plans or give them another schedule:** 0.1.x treats one as permanent and never opens or closes its windows.
2. **Note each plan's kind.** The rollback brings back 0.1.x's CRDs, whoever manages them: plans show no kind, and an object 0.1.x writes loses the new fields for good.

After it:

1. **Delete the new policies**, which 0.1.x leaves enforcing, once its discovery has deployed the old ones (about a minute):

   ```sh
   kubectl delete namespacedvalidatingpolicies.policies.kyverno.io -A -l app.kubernetes.io/managed-by=telark
   kubectl delete mutatingpolicies.policies.kyverno.io telark-inject-modifier
   ```

2. **Bring back the last-modified annotations.** A rollback doesn't run the hook that creates their policy, so upgrade once to the same 0.1.x chart: `helm upgrade telark oci://ghcr.io/telark/charts/telark --version <0.1.x> -n telark --reset-then-reuse-values`.

The pin, an open auth request and the auth alerts switch are dropped: the next upgrade pins again, with the alerts on. Kept reports stay in `kept/`, and 0.1.x can't list or download them until the next upgrade.

#### CRD fields and migrations

No migration step. New fields:

| CRD | Field |
|---|---|
| `TelarkConfig` | `status.lastMigration`, `status.rollbackMigration`: the [migration record](CRDS.md#migrations) |
| `TelarkConfig` | `status.bootstrap`: the pinned bootstrap account and its auth requests |
| `TelarkConfig` | The auth alerts switch, `spec.authAlerts.notifyAdmins` since 0.3.0 |
| `ProtectionPlan` | `spec.kindRef`, `spec.repeat` (with the new `timeMode: repeating`), `status.window` |
