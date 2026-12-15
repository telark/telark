# Configure Telark

Settings go in a values file, passed with `-f values.yaml` on install and on every [upgrade](UPGRADE.md#upgrade). `--set key=value` takes the same keys. The [chart README](../charts/telark/README.md#values-reference) explains the keys that matter, [`VALUES.md`](../charts/telark/VALUES.md) lists all.

## Bootstrap account

The account of `app.auth.bootstrap.admin` belongs to the chart: without the value the render fails and auth refuses to start. Only `telark auth enroll` creates or recovers it ([First admin](INSTALL.md#2-first-admin)).

- **Role.** Built-in Admin (Admin on `ALL`). Only it turns on SSO or self-registration.
- **Protected.** The API refuses to delete or suspend it. Only it edits its own record. No dashboard user can give its email to another account or change it.
- **Hidden.** Administrators see only "Bootstrap account" (no username, full name or email), the Members page omits it, non-administrators never see any administrator. Admins on `ALL` hear of auth requests only if it allows ([Auth alerts](#auth-alerts)).
- **Links.** Start with `app.auth.passkey.origin`, or `<dashboard-url>` when empty. Live 10 minutes whatever the enrollment link lifetime. Token is the `enroll=` value after the `#`, never sent to a server. Before its first passkey, an existing account with the chart's email becomes the bootstrap admin, any other email is refused.
- **Another device.** Confirm through your own enrollment link with your phone (QR code) or a security key holding an existing passkey. A canceled or failed confirmation uses up the link ([why](security/README.md#the-co-signed-add)).

### Self-registration and SSO

New accounts start as ReadOnly, even with the bootstrap email (grant Admin on the Members page). The login page refuses to register the bootstrap email.

- **Google SSO.** Register `https://<dashboard-host>/auth/google/callback` as an authorized redirect URI of your Google OAuth client ([Login and SSO](../services/auth/OIDC.md)).
- **Self-registration** is a `TelarkConfig` toggle in Settings, not a chart value. Off by default, applies within a few seconds. On, anyone who reaches the dashboard can create a ReadOnly account with a passkey: leave it off unless only people you trust can reach it.
- **Admins.** An Admin on `ALL` can suspend, demote or delete a regular admin. The API refuses a change leaving no active Admin (409). Nobody can delete their own account.

### AuthRequest objects

`telark auth enroll` needs no Telark login. It creates an `AuthRequest` (`authrequests.telark.io`, short name `tauth`) in the release namespace with the email, your Kubernetes username (`spec.requestedBy`) and a one-time public key (`spec.recipientKey`), and watches it. `status.phase` shows auth's step, `status.reason` one sentence why:

| Phase | Meaning |
|---|---|
| `Pending`, or none | Not picked up. Auth looks every 5 seconds, one object at a time |
| `WaitingForApproval` | Request open in `TelarkConfig`, wait running: `status.approvalUrl` is its page, `status.completesAt` when it completes on its own ([Recovery requests](#recovery-requests)) |
| `Recovering` | A recovery freezes the account and ends its sessions |
| `LinkReady` | `status.sealedLink` holds the enrollment link sealed to your key, `status.linkExpiresAt` its expiry. Auth waits for the passkey |
| `Completed` | Passkey registered, or a replacement moved the bootstrap role to an account that already had one |
| `Denied` | Email isn't the bootstrap admin's, or another request is open |
| `Canceled` | A sign-in or a deny ended the request while the link waited |
| `Expired` | Link unused. Run the command again |
| `Failed` | A step failed (`reason` says which) or auth stopped mid-run. Run the command again |

- Keep the command running until it prints the link: it is sealed to a key only the command holds, so the object, etcd backups and audit logs hold only ciphertext.
- `kubectl get tauth -n telark` lists email, requester and phase. `telark auth status` prints the pinned account and newest request.
- The exporter deletes objects older than 30 days: `services.exporter.env.AUTH_REQUEST_RETENTION_DAYS` (default `"30"`).

**Who may ask.** ClusterRole `telark-auth` (create, get, list and watch on `authrequests`, get on `telarkconfigs`), bound in the release namespace by a same-name RoleBinding to `app.auth.request.subjects` (entries `{kind: User|Group, name: ops-admin}`, default `[]`: only a cluster admin can ask until you grant it). No aggregation label: the built-in `admin` and `edit` roles never include it.

The always-on admission policy `telark-auth-request` refuses a create whose `spec.requestedBy` isn't the caller's own username and lets only the exporter update or delete an object ([how](security/README.md#kubernetes-privileges)). `app.security.crdGuard` doesn't turn it off, `kubectl delete namespace` still completes, and `app.auth.request.subjects` never grants the right to reset ([Reset](#reset)).

**Audit.** Clusters log nothing by default. To record who created each object, add to the API server's audit policy (`Metadata` names user and time, `RequestResponse` adds the object):

```yaml
- level: Metadata
  resources:
    - group: telark.io
      resources: ["authrequests"]
```

### Recovery requests

Once the bootstrap account is pinned (`TelarkConfig` `status.bootstrap`), only a completed request moves the bootstrap role, and changing `app.auth.bootstrap.admin` makes no second bootstrap account. `telark auth enroll` opens one of two requests, or continues the open one:

| | Recovery | Replacement |
|---|---|---|
| **For** | the pinned account's own email | the new email, after `app.auth.bootstrap.admin` changed |
| **Completes** | on its own after the wait, can't be approved | when the bootstrap account approves with a passkey, or after the same wait |
| **Canceled by** | a sign-in of the bootstrap account, or a deny on the request's page, signed in or not | the same |
| **Result** | one new passkey, every session, passkey sign-in and other passkey of the account gone | bootstrap role moves to the account with the new email (created or promoted). The previous account keeps its roles, so the new bootstrap admin can demote it. Neither loses a passkey |

1. **Open it.** `telark auth enroll` prints the request's id, its page (`https://<dashboard-host>/auth/request#request=<id>&kind=<recover|replace>`, `kind` only picks what the page shows first) and when it completes on its own. The object rests at `WaitingForApproval`.
2. **Wait.** `app.auth.request.waitHours`, default 24 hours from when the request opened. A change applies to open requests too.
3. **Run the command again** after the wait, or after a replacement's approval. A new object continues the same request and prints a 10-minute link when the account needs a passkey. Another object stays `Pending` until the run before it ends.
4. **Register the passkey** with the link.

**During a recovery's run** the account can't sign in or deny the request, and keeps its passkeys until the new one is saved ([the protocol](security/README.md#a-recoverys-run)):

- **Link expires unused** (auth waits up to about 11 minutes): passkeys stay, request stays open, object ends `Expired`. Run again.
- **Request ends meanwhile** (a sign-in that began before the run cancels it): object ends `Canceled`, or `Failed` when the link had registered a passkey, which is then removed.
- **Auth stops while it waits**: account stays frozen until the link's window ends, object ends `Failed`. Run again. A passkey that link saved can't sign in while the request is open. The next run removes it before issuing a new link. A sign-in, a deny or the expiry removes it too, unless it is the account's only passkey.

**After a replacement**, for 24 hours or until the new account has a passkey, each run issues a new link without a new request, and each one is notified.

**Who hears of it.** The bootstrap account and, while [auth alerts](#auth-alerts) are on, every Admin on `ALL`, naming the Kubernetes user who opened the request (`requestedBy`).

Recoveries are serialized inside one exporter. With two replicas ([Exporter storage](#exporter-storage)) a rare race can leave the bootstrap account with no passkey until the next `telark auth enroll`: scale back to one before a recovery.

#### Auth alerts

A Settings → Authentication switch, on by default, that only the bootstrap account sees and changes (`PATCH auth/alerts` with `{"notifyAdmins": false}`, 403 for everyone else, Admins on `ALL` included). It is a `TelarkConfig` setting (`spec.authAlerts.notifyAdmins`), not a chart value.

- **On**: Admins on `ALL` see an Auth requests card there, without the pinned account, the switch or the Approve and Deny buttons.
- **Off**: opened and canceled notices and the requests go to the bootstrap account alone. A link an auth request is issuing and a completed request still reach every active Admin on `ALL`.

#### Reset

If someone else holds a passkey of the bootstrap account, each of their sign-ins cancels every request, so the owner can't recover through one. The cluster owner then runs [`telark auth reset`](CLI.md#telark-auth-reset), with no request, wait or approval: it removes every passkey, passkey sign-in and session of the bootstrap account, keeps the pin and prints a 10-minute link for a new passkey. Every Admin on `ALL` is notified, whatever the auth alerts say.

It needs `create` on `authrequests/reset` in the release namespace besides `telark-auth`. A cluster admin has it. The chart ships the ClusterRole `telark-auth-reset`, bound to nobody: to let someone else reset, bind it by hand next to `telark-auth`:

```sh
kubectl create rolebinding telark-auth-reset -n telark --clusterrole=telark-auth-reset --user=ops-admin
```

A `kubectl patch` of `status.bootstrap.pinnedAt` is refused: only the exporter changes `status.bootstrap` (the admission policy `telark-bootstrap-anchor`).

### Enrollment links

Lets someone register a passkey on an account an admin created for them (Members, row action "Create enrollment link").

- Shown once. Registers one passkey, for that account only, and fills in its email on the register page.
- A canceled or failed passkey prompt doesn't use it up: valid until a passkey is saved or it expires.
- A new link revokes the previous one, and the same row can revoke it.
- Expires after an hour by default (`services.auth.env.ENROLL_INVITE_TTL_SEC`, seconds, default `"3600"`). An auth request's link always lives 10 minutes.

**Who may create one:** a user with Owner on users, for an account whose permissions, direct and through its groups, are all within their own on every scope. Nobody creates one for themselves (use "Add on another device"), for the bootstrap admin (`telark auth enroll` only) or for a suspended or deleted account. A link for an account that already has a passkey is an account recovery: only the bootstrap admin or an Admin on `ALL` can create it, and the account owner is notified when it is created and when it is used.

### Device-bound bootstrap passkeys

To allow only passkeys that never leave their device, set `app.auth.bootstrap.deviceBoundOnly: true` (default off).

The exporter then takes no passkey that can be synced or backed up (`backupEligible`) for the bootstrap account. An existing one stops signing in, approving and confirming a new passkey, and its sessions end. Other accounts keep their synced passkeys. No attestation is asked, so the flag is the authenticator's own word ([security model](security/README.md#device-bound-only)).

- **Cost.** iCloud Keychain and Google Password Manager passkeys are always backup-eligible, so Apple devices need a hardware security key. Windows Hello works. A lost device means a [recovery](#recovery-requests), which waits 24 hours by default: register two keys.
- **Before turning it on,** register a device-bound passkey on the bootstrap account. With only synced passkeys it locks the account out until a recovery with a device-bound key (`telark auth enroll`, after its wait) or a [`telark auth reset`](CLI.md#telark-auth-reset).
- **A confirmed add** of a synced passkey is refused only after its confirmation, and starts over.
- **A replacement** whose target account has only synced passkeys leaves it pinned with none it can use: it needs a recovery.
- **Turning it off** makes synced passkeys work again, with their unexpired sessions. A synced passkey left out of the anchor while it was on (the copy of the account's passkeys at the first 0.3.0 start, for one) stays out: delete it and add it again.

The value reaches the exporter alone, as `BOOTSTRAP_DEVICE_BOUND_ONLY`. Empty there is off, a non-boolean stops the exporter at start. A `--reuse-values` upgrade from 0.2.x has no such key and leaves it off.

## Sizing modes

`app.mode` (`minimal`, `standard` by default, or `performance`) sizes every Telark service: replicas, resources, client rate limits and disruption budgets.

| Mode | For |
|---|---|
| `minimal` | Development, demos, evaluation. Single replica, no autoscaling, no PDBs |
| `standard` | Small and mid-size production. Services start at 1 replica and scale on CPU up to 3 (HPA), except the exporter ([Exporter storage](#exporter-storage)). `vpa.enabled: true` adds vertical scaling |
| `performance` | Large clusters. As `standard`, with an HPA ceiling of 5, disruption budgets that let a drain take one pod at a time, larger requests and limits, 2 GiB exporter volumes |

Valkey, NATS, Kyverno, metrics-server and Ollama have the same defaults in every mode (Helm resolves subchart values before the mode is known). Size Valkey on large installs ([Subcharts](#subcharts)).

Ephemeral storage is the same in every mode: each service container requests `50Mi` for its logs (the kubelet keeps five 10Mi files by default) and may use up to `2Gi`, which also covers the disk-backed emptyDir volumes (the dashboard's nginx temp files, the exporter's data [without persistence](#exporter-storage)). The kubelet evicts a pod above its limit. Raise it with `app.shared.resources.limits.ephemeral-storage` (for example `4Gi`).

## Exporter storage

The exporter keeps snapshots and protection plan reports on the claims `telark-exporter-snapshots-pvc` and `telark-exporter-reports-pvc`. By default it runs one replica on ReadWriteOnce claims from the cluster's default StorageClass, so an install needs no storage setting. The chart names that class in the claims it creates, so every revision carries it and rolls back cleanly (older installs: [Upgrade](UPGRADE.md#upgrade)).

A second replica (availability through node failures and rolling upgrades) shares the claims, so it needs a ReadWriteMany class (`efs-sc` on EKS with the EFS CSI driver). More than one replica without a class, or a class the cluster doesn't have, fails the render. `minimal` always runs one replica, and recoveries need one ([Recovery requests](#recovery-requests)).

```yaml
services:
  exporter:
    replicas: 2              # default 1
app:
  persistence:
    enabled: true            # false: see "Without persistence" below
    storageClass: efs-sc     # default "": the cluster's default class
    snapshotsSize: 512Mi     # default 512Mi, 2Gi in performance
    reportsSize: 512Mi       # default 512Mi, 2Gi in performance
```

Kubernetes never changes a claim's class or access mode, so upgrades keep the claims. An empty `storageClass` keeps their class. Sizes (also set by the mode) only grow, and only when the class allows volume expansion. A smaller value keeps the current size.

**Changing the class.** Name the new class (and the replica count) on `telark upgrade`. The chart names new claims after it (`telark-exporter-snapshots-pvc-efs-sc-rwx`). Before upgrading, `telark upgrade` creates them, stops the exporter and copies the snapshots and reports with a one-off Job ([CLI](CLI.md#moving-the-exporters-data)). The upgrade's notes list the old claims, which are kept: delete them after the next upgrade:

```sh
kubectl delete pvc -n telark telark-exporter-snapshots-pvc telark-exporter-reports-pvc
```

A plain `helm upgrade` copies nothing: the exporter starts on the new, empty claims. Copy afterward, with the exporter stopped. Set the image to the exporter's (`kubectl get deploy -n telark telark-exporter-service -o jsonpath='{.spec.template.spec.containers[0].image}'`, 0.3.0 or later), the four claim names to the ones in the upgrade's notes, and the last line's replica count to yours:

```sh
kubectl scale deployment telark-exporter-service -n telark --replicas=0
kubectl wait --for=delete pod -n telark -l app.kubernetes.io/component=exporter-service --timeout=120s
kubectl apply -n telark -f - <<'YAML'
apiVersion: batch/v1
kind: Job
metadata:
  name: telark-storage-copy
spec:
  backoffLimit: 2
  template:
    spec:
      restartPolicy: Never
      automountServiceAccountToken: false
      securityContext: { runAsNonRoot: true, runAsUser: 1001, runAsGroup: 1001, fsGroup: 1001, seccompProfile: { type: RuntimeDefault } }
      containers:
        - name: copy
          image: ghcr.io/telark/exporter:<version>
          command: ["/app/copy-tree"]
          args: ["/previous/snapshots", "/snapshots", "/previous/reports", "/reports"]
          securityContext: { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: ["ALL"] } }
          volumeMounts:
            - { name: previous-snapshots, mountPath: /previous/snapshots, readOnly: true }
            - { name: previous-reports, mountPath: /previous/reports, readOnly: true }
            - { name: snapshots, mountPath: /snapshots }
            - { name: reports, mountPath: /reports }
      volumes:
        - { name: previous-snapshots, persistentVolumeClaim: { claimName: telark-exporter-snapshots-pvc, readOnly: true } }
        - { name: previous-reports, persistentVolumeClaim: { claimName: telark-exporter-reports-pvc, readOnly: true } }
        - { name: snapshots, persistentVolumeClaim: { claimName: telark-exporter-snapshots-pvc-efs-sc-rwx } }
        - { name: reports, persistentVolumeClaim: { claimName: telark-exporter-reports-pvc-efs-sc-rwx } }
YAML
kubectl wait --for=condition=complete job/telark-storage-copy -n telark --timeout=30m
kubectl delete job telark-storage-copy -n telark
kubectl scale deployment telark-exporter-service -n telark --replicas=<replicas>
```

The newer copy of each file wins, so what the exporter wrote to the new claims meanwhile is kept and running the Job twice is safe. Apply it only once no pod mounts any of the four claims, an earlier copy's ending pod included (`kubectl describe pvc -n telark <claim>` shows `Used By: <none>`). `kubectl wait` doesn't end on a pull error: when the Job's pod (`kubectl get pods -n telark -l job-name=telark-storage-copy`) shows `ImagePullBackOff` or `ErrImagePull`, delete the Job, fix the image or registry access and apply it again. `telark upgrade` does all this itself.

- `helm rollback telark -n telark` returns the exporter to the old claims as they were at the change, for example when the new claims stay `Pending` (a class that cannot serve the access mode, such as ReadWriteMany on block storage). A later `telark upgrade` back to the new class copies over what the exporter wrote meanwhile (newer copy wins).
- Uninstall keeps the claims. A reinstall picks up the ones named after its storage settings, else the original ones. An install copies nothing, so a reinstall with another class starts on empty claims: copy the kept ones with the Job above. After a class change, reinstall with the same settings, or the original claims come back as they were at the change.
- Cluster-less renders ([GitOps](#gitops-cluster-less-renders)) cannot read the live claims, so they render the original names and the requested class: keep the class you installed with.

**Without persistence.** With `app.persistence.enabled: false` the chart renders no claims. Snapshots and reports live in emptyDir volumes, lost whenever the pod goes and counted against its `2Gi` ephemeral-storage limit ([Sizing modes](#sizing-modes)). A claim that already exists (kept by an earlier install, or made by hand) stays mounted instead. Cluster-less renders cannot see it and always render the emptyDir.

## Install-time flags

The keys most installs touch. Others: `app.mode`, `app.persistence.*` and `services.exporter.replicas` ([Sizing modes](#sizing-modes), [Exporter storage](#exporter-storage)), `app.auth.request.*` ([AuthRequest objects](#authrequest-objects)), `app.security.*` ([Security and cluster integration](#security-and-cluster-integration)) and `app.webhooks.*` ([Webhooks](#webhooks)).

### App

```yaml
app:
  namespace: telark          # must match the release namespace (-n), whatever its name: a mismatch splits Valkey and NATS from the services
  auth:
    bootstrap:
      admin: ""              # required: the one bootstrap admin's email (First admin in INSTALL.md)
    passkey:
      id: ""                 # WebAuthn relying party, required with ingress.enabled or gateway.enabled
      origin: ""             # (see Passkeys and HTTPS in INSTALL.md)
  image:
    registry: ghcr.io/telark # registry and organization of the service images
    pullSecrets: []          # pull secrets for a private registry
```

### Subcharts

Rarely touched. Any upstream key works as `<subchart>.<path>` (options in each dependency's own chart: the official Valkey and NATS charts, Kyverno, metrics-server, Ollama). Under `nats`, a key of Bitnami's chart from 0.2.x or any top-level key the official chart doesn't read fails the render and is named, and so does any key left under `redis`, which `valkey` replaces ([0.3.0 notes](UPGRADE.md#030)).

```yaml
crds:
  enabled: true                       # false: manage the CRDs (the telark-crds subchart) out of band
kyverno:
  enabled: true                       # false: use a Kyverno you already run (INSTALL.md#1-install)
  admissionController:
    replicas: 2
    container:
      extraArgs:
        clientRateLimitQPS: 50        # Kyverno API QPS
ollama:
  enabled: false                      # the local model runtime for the analyzer (Analyzer runtime)
metrics-server:
  enabled: true                       # false if the cluster already has one
  resources:
    limits:
      memory: 400Mi
valkey:
  persistence:
    size: 2Gi                         # kept on uninstall, never shrinks (Upgrade)
  resources:
    limits:
      memory: 512Mi                   # requests 100m / 128Mi
  tls:
    enabled: false                    # see Valkey users and TLS
    existingSecret: ""
nats:
  config:
    jetstream:
      fileStore:
        pvc:
          size: 1Gi                   # fixed once installed (Upgrade)
```

**Sizing Valkey for large installs.** Valkey keeps everything in memory and never evicts, so at its memory limit the pod is OOM-killed. The analyzer's documents are the largest part and grow with the number of applications: raise the limit in proportion, for example `valkey.resources.limits.memory: 1Gi`.

## Analyzer runtime

Rules decide every insight. An installed model only rewords titles and summaries. Ollama, the bundled in-cluster runtime, keeps analysis data in the cluster and is off by default: turn it on with `telark insights enable` or `ollama.enabled`. A fresh install turns the analyzer on with `granite4:350m-h` (answers in seconds on 2 vCPU) and leaves automatic analysis off. Change either, or turn the analyzer off, in Settings. Upgrades keep the existing settings.

The runtime has the same size in every mode ([Sizing modes](#sizing-modes)): requests `250m` CPU and `1536Mi` memory, a 2-CPU limit, no memory limit. That fits `granite4:350m-h`, and `minimal` still fits one 2 vCPU / 8 GiB node. Models live on a 6Gi volume (`ollama.persistentVolume.size`) kept on uninstall, holding the default model plus any one catalog model (a model switch deletes the other catalog models). It never shrinks ([Upgrade](UPGRADE.md#upgrade)).

```yaml
ollama:
  enabled: true              # connected: the analyzer pulls the chosen model right after start when the runtime lacks it
app:
  ollama:
    autoPull: false          # air-gapped: nothing is pulled and the Ollama pod gets no HTTPS egress
    runtimeUrl: http://<host>:11434   # your own Ollama-API endpoint instead (URL only, no key)
```

- **Connected** (`ollama.enabled`): the pull is 366 MB for `granite4:350m-h`, and the Ollama pod gets HTTPS egress for it, outside the pod and service CIDRs in `services.registry.clusterCIDRs` ([Registry metadata](#registry-metadata): set your cluster's). Until it finishes, an analysis shows the rule text without rewording. **Install model** in Settings starts the pull right away.
- **Air-gapped** (`ollama.enabled` with `app.ollama.autoPull: false`): pre-load the model on a seeded volume or a baked image.
- **Your own runtime** (`app.ollama.runtimeUrl`): used instead of the bundled one.

On a running release, `telark insights enable` / `telark insights disable` turn the bundled runtime on or off at the installed chart version, changing only `ollama.enabled`. `telark insights status` shows it ([telark insights](CLI.md#telark-insights)). With Helm, pass the installed version so nothing else changes: `helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark --version <installed version> --reset-then-reuse-values --set ollama.enabled=true`. `telark insights enable --profile cpu4` (or `tiny`, `cpu8`, `gpu`) also resizes the runtime for a bigger model. Larger profiles (4 vCPU CPU, GPU, deep mode), licenses and the air-gapped procedure: [chart README](../charts/telark/README.md#analyzer-runtime-ollama).

**Recommendations.** The analyzer also reviews each app's setup and shows [recommendation cards](concepts.md#setup-review) on the [Insights page](../charts/telark/README.md#insights-page) ([details](../charts/telark/README.md#recommendations)).

```yaml
services:
  analyzer:
    env:
      ANALYZER_REVIEW_INTERVAL_SEC: "7200"   # default 2 hours, 0 disables the sweep
      ANALYZER_PRODUCTION_PATTERN: "^live-"  # default (^|[-_.])(prod|production|prd)($|[-_.]), case-insensitive
```

- A sweep re-reviews every app each interval, at 20 apps per minute (10 in `minimal`, 60 in `performance`).
- The chart grants the analyzer ClusterRole the read-only access the reviews need (`get`, `list` on Services, PodDisruptionBudgets, HorizontalPodAutoscalers and NetworkPolicies).
- An app is production when a namespace or a covering plan's environment matches the pattern.
- Per-workload rules (single replica, missing disruption budget, image digest pinning) judge each workload by its own namespace, so a multi-namespace app's dev namespace isn't held to production rules.

## Autoscaling (HPA)

The stateless services (auth, discovery, notifier, ui) can run behind a HorizontalPodAutoscaler (`autoscaling/v2`, CPU-based). It needs metrics-server, which ships with the chart.

- The exporter ([Exporter storage](#exporter-storage)) and the analyzer (one worker bound to one runtime slot) never autoscale.
- `standard` and `performance` turn it on (start at 1, maximum 3 and 5). `minimal` keeps it off.
- With `vpa.enabled`, the VPA sizes only memory on the services the HPA scales (the HPA measures CPU against the request), both on the exporter and the analyzer. Turning it on with an upgrade needs its CRDs first ([Upgrade](UPGRADE.md#upgrade)).

Enable, disable or tune it per service in any mode, or for every service under `app.serviceDefaults.autoscaling`:

```yaml
services:
  discovery:                          # any service: services.<svc>.autoscaling
    autoscaling:
      enabled: true                   # default by mode
      minReplicas: 2                  # default 1
      maxReplicas: 8                  # default 3
      targetCPUUtilizationPercentage: 70      # default 80
      # targetMemoryUtilizationPercentage: 75 # default unset
```

A service that autoscales gets no `spec.replicas` from the chart, so Helm and the HPA don't conflict.

## Self-monitoring

Discovery skips the release namespace, so Telark's own components (its services, Valkey, NATS, Ollama, Kyverno, metrics-server) don't show under Applications. `app.selfMonitoring.enabled: true` (default false, maps to discovery's `SELF_MONITORING_ENABLED`) discovers them like any application.

- While it is off, auto-cleanup removes Application CRs already created in that namespace. That needs `DISCOVERY_AUTO_CLEANUP_ENABLED` and `DISCOVERY_AUTO_CLEANUP_DELETE_ENABLED` (both `"true"` in the chart by default) and takes about two cleanup cycles.
- Protection plans never target the release namespace, whatever the value.

## Image inventory

The Images page lists every image the cluster's Running pods use, by the digest the runtime reports, with each one's tags, workloads and digest changes. Discovery's leader collects it every five minutes into Valkey. Excluded namespaces are left out, and so is the release namespace unless [self-monitoring](#self-monitoring) is on.

```yaml
services:
  discovery:
    env:
      DISCOVERY_IMAGES_INTERVAL_SEC: "600"      # default 300, held between 60 and 3600, 0 turns the inventory off
      DISCOVERY_IMAGES_RETENTION_HOURS: "72"    # default 168, held between 1 and 720
```

- Off: the page says so, and the two image insights that read it stop firing.
- `DISCOVERY_IMAGES_RETENTION_HOURS` is how long a version no pod runs any more stays listed.
- Bounds: 1000 repositories, 32 versions per repository and 20,000 workload containers. Past one, it keeps the entries with the most pods and the page warns.
- After a change of the excluded namespaces (or of self-monitoring), the page is empty until the next pass, which rebuilds the inventory without them and drops versions no pod runs any more.
- Reading it needs the `images` scope, which the built-in roles hold.
- Each workload shows the names (never the contents) of its pods' pull secrets.
- Each running version shows containers' CPU and memory against requests and limits (from metrics-server, absent without it), and how many newer versions it trails when its tags sort.

## Registry metadata

Each version also shows what its registry says of it: build date, compressed size, OS and architecture, and the `org.opencontainers.image.source`, `org.opencontainers.image.revision` and `org.opencontainers.image.authors` labels. The registry reader (`services.registry`, a second binary of the discovery image) reads them from the image's manifest and config, at most one image per registry each cycle, and hands them to discovery.

```yaml
services:
  registry:
    enabled: true                    # false: air-gapped, or no registry egress wanted
    egressPorts: [443, 6443, 5000]   # default 443 (registries) and 6443 (API server); add a private registry's port (5000) and your API server's port if it differs
    clusterCIDRs: [10.0.0.0/16, 172.20.0.0/16]   # your cluster's pod and service CIDRs; default 10.244.0.0/16 and 10.96.0.0/12
    env:
      REGISTRY_READER_INTERVAL_SEC: "30"          # default 30, held between 10 and 3600
      REGISTRY_READER_DOCKER_HUB_GAP_SEC: "600"   # default 600, at most 86400
```

- **Private registries.** Public images need no setup. An admin names a `kubernetes.io/dockerconfigjson` Secret, by namespace and name, in Settings → Inventory. Telark reads it in place: nothing is copied into the Telark namespace and no credential goes into the install values. Settings Owner and Admin may set or change the reference, and the exporter logs each change with who made it.
- **Access.** The chart grants the reader no Secret read: it gets that Secret only once a cluster admin grants it `get` on it, by name. This limits the reader, not Telark: discovery's ClusterRole already reads every Secret, for snapshots and rollback ([Kubernetes privileges](security/README.md#kubernetes-privileges)). Settings shows the commands for your reference, for example:

  ```sh
  kubectl create role telark-registry-read -n team-a --verb=get --resource=secrets --resource-name=regcred
  kubectl create rolebinding telark-registry-read -n team-a --role=telark-registry-read --serviceaccount=telark:telark-registry-reader-sa
  ```

  Until then Settings shows "access not granted" and that registry's private images show "failed: authentication". Deleting the RoleBinding revokes the access. A registry that signs in only through the node's cloud identity (ECR through IAM, for one) needs such a Secret holding a token you rotate.
- **Token.** The reader's ServiceAccount has `automountServiceAccountToken: false`. The chart projects its API token, the cluster CA and the namespace instead (`services.registry.kubeApiToken`), so a policy requiring automount off passes.
- **Trust.** A credential goes only to the registry it belongs to, over https, and each manifest and config is checked against its digest. Nothing it reads leaves the cluster ([security model](security/README.md#registry-credentials)).
- **Pace.** Docker Hub counts every manifest read against the pull quota your nodes share, so the reader reads one Docker Hub image per `REGISTRY_READER_DOCKER_HUB_GAP_SEC`. A version whose read failed is retried after an hour, and one that failed to authenticate at once when the Secret reference or its access changes.
- **Egress.** With `app.security.networkPolicy.enabled` (the default) the reader reaches only DNS, discovery and the TCP ports in `egressPorts`. Add your API server's port when it listens elsewhere (8443 on minikube), or Settings shows "error" for the reference, and the port of a registry that doesn't serve 443. No Valkey or NATS access.
- **CIDRs.** Those ports are open only outside `clusterCIDRs`, so a registry that redirects the reader to an in-cluster address reaches no in-cluster service. The default is kubeadm, kind and minikube's pod and service CIDRs: set your cluster's (EKS, GKE and AKS differ), and never one holding the API server's endpoint address (`kubectl get endpointslices -n default -l kubernetes.io/service-name=kubernetes`), or Settings shows "error". A registry inside the cluster is then out of reach: read it through an address outside those CIDRs. An empty list keeps no address out. The same list bounds the Ollama pod's HTTPS egress for model pulls ([Analyzer runtime](#analyzer-runtime)).

## Image vulnerability scanning

The scanner (`services.scanner`, off by default) checks the images that run in your cluster for known vulnerabilities with [Trivy](https://trivy.dev). It pulls each version once, keeps its package list (SBOM) and re-matches it whenever Trivy's database changes, with no new pull. The Images pages show the findings.

On a running release, `telark scan enable` turns it on and `telark scan disable` off, with every other value kept ([CLI](CLI.md#telark-scan)). The rest is set in the values file:

```yaml
services:
  scanner:
    enabled: true
    persistence:
      enabled: true           # keep the databases and the SBOMs on a claim (also size, storageClass)
    egressPorts: [443, 5000]  # a private registry or a mirror on port 5000
    env:
      SCANNER_MAX_IMAGE_MB: "2048"        # default 2048, compressed
      SCANNER_IMAGE_TIMEOUT_SEC: "900"    # default 900
```

- **Cost.** One pod, at most 1Gi of memory (`services.scanner.resources`), and disk for the databases: Trivy's takes about 2 GB, and Java images need a second one. Without a claim they sit in an `emptyDir` of at most 10Gi, and a new pod downloads and pulls again. The claim (`persistence.size`, `persistence.storageClass`) holds only refetchable data, so an uninstall deletes it.
- **Egress.** The pod reaches DNS, Valkey and the TCP ports in `services.scanner.egressPorts` outside `services.registry.clusterCIDRs` ([Registry metadata](#registry-metadata)), and only discovery and the registry reader reach it. It downloads `ghcr.io/aquasecurity/trivy-db:2` and `ghcr.io/aquasecurity/trivy-java-db:1`. No image name or package list leaves the cluster, except to the registry an image comes from.
- **Private images.** The scanner holds no credential and no Kubernetes token. When a registry refuses an anonymous pull, the registry reader (Secret from [Registry metadata](#registry-metadata)) hands it a short-lived token that can pull only that repository. With `services.registry.enabled: false`, without that Secret, or with a registry that takes only a user and password (ECR, for one), the image shows "failed: authentication".
- **Limits.** `SCANNER_MAX_IMAGE_MB` and `SCANNER_IMAGE_TIMEOUT_SEC` bound one image. An image past the size limit, or one that twice ends the pod for lack of memory, is reported as too large and isn't tried again by itself. The scanner reads an image as the platform of its own node, and an image with no known OS or package list shows as unsupported, never as zero vulnerabilities.
- **Running settings.** `TelarkConfig` `spec.images.scanning` holds `enabled`, `rescanIntervalHours` (1 to 168, default 24) and `skipRegistries`, the registry hosts whose images are never scanned.

**Air-gapped.** Copy both databases to a registry the pod can reach, outside `services.registry.clusterCIDRs`, on a schedule (findings are only as recent as the copy). The mirror must allow anonymous pulls. A private CA must be in the image: the scanner trusts Mozilla's list.

```sh
oras copy ghcr.io/aquasecurity/trivy-db:2 registry.example.com/trivy-db:2
oras copy ghcr.io/aquasecurity/trivy-java-db:1 registry.example.com/trivy-java-db:1
```

```yaml
services:
  scanner:
    enabled: true
    env:
      SCANNER_DB_REPOSITORY: registry.example.com/trivy-db:2
      SCANNER_JAVA_DB_REPOSITORY: registry.example.com/trivy-java-db:1
```

## Image usage and version comparison

Discovery's leader samples every container of a Deployment, StatefulSet or DaemonSet once a minute (CPU and memory from metrics-server, network, storage and CPU throttling from each node's kubelet, [Kubelet reads](#kubelet-reads)) into hourly and daily Valkey rollups per version (one container of one workload on one image digest). The compare view and the analyzer's usage and version-change insights read them.

```yaml
services:
  discovery:
    env:
      DISCOVERY_IMAGES_USAGE_SAMPLE_SEC: "120"      # default 60, held between 30 and 600, 0 turns the sampler off
      DISCOVERY_IMAGES_USAGE_HOURLY_DAYS: "14"      # default 14, held between 2 and 21
      DISCOVERY_IMAGES_USAGE_DAILY_DAYS: "90"       # default 90, held between 7 and 365
      DISCOVERY_IMAGES_USAGE_MAX_SERIES: "5000"     # default 2000, held between 100 and 20000
```

- With the sampler off, the compare view says so, and the usage insights (near limit, over- and under-provisioned, sustained load) and the three version-change insights stop firing.
- The hourly and daily days are the rollup retention. A version no pod has run for the hourly retention is dropped with its rollups.
- `MAX_SERIES` bounds the versions kept. One takes about 20 KB in Valkey at full retention, and up to 20 KB more for its kubelet readings. Past the bound new versions are not sampled, and the compare view says so.
- **Verdict.** Only for two versions the same workload ran: before and after a change, or side by side for at least a day. Needs 24 hours of data on each side, reports a difference of at least 10% wider than the spread inside each version, says "observed with", never "caused by". Confidence drops when requests or limits, the replica count, a ConfigMap or Secret reference or an autoscaler also changed. Versions only different workloads ran get data, no verdict.
- The first 10 minutes of a pod are left out. Without metrics-server the rollups hold restarts and OOM kills only.
- **From the kubelets**, per replica: bytes and packets received and sent per second and their ratio, network errors and drops, ephemeral and claim storage in use, read and write IOPS, the share of CPU periods throttled (containers with a CPU limit), and the page cache beside the working set. A hostNetwork pod is left out of the network numbers. Where the runtime reports no IO operations, the compare view says "not reported by the runtime".
- **From pod status and the kubelet's Events:** the time from a pod's creation to its containers' start and to Ready, image pull times and sizes, and failed probes per pod-hour. **From the rollups:** the memory trend (a steady rise flags a likely leak), the hours of a rollout, whether it stalled and each return to the older version, and a right-sizing suggestion (requests from the p95 plus 20%, limits with 50%, and the idle cores and GiB it would free).
- **Health score.** 0 to 100 per version over its last day, after 6 hours of samples. The Images list (a repository's lowest), the image detail and the compare view show it with what lowered it: OOM kills, restarts, memory near its limit or rising steadily, CPU throttling, failed probes, network errors, a slow start, ephemeral storage growth, a stalled rollout, requests far above use, and a regression a comparison observed, weighed by its confidence.
- The kubelet reads need `get` on `nodes/stats` and `nodes/metrics`, which the chart grants the ServiceAccount `telark-kubelet-reader-sa`, not discovery.

### Kubelet reads

Discovery reads `/stats/summary` and `/metrics/cadvisor` from each node's kubelet on port 10250, with a 10-minute token of `telark-kubelet-reader-sa` (only `get` on `nodes/stats` and `nodes/metrics`), never its own. It verifies each kubelet's certificate against the cluster CA and leaves a node that fails or takes longer than 10 seconds out of that sample ([security model](security/README.md#kubelet-reads)).

Where kubelets serve self-signed certificates (minikube, kind, kubeadm without `serverTLSBootstrap`), the reads fail and the compare view says the kubelet data is missing. There, and only there, turn the check off:

```yaml
services:
  discovery:
    env:
      DISCOVERY_KUBELET_INSECURE_TLS: "true"
```

Weaker: the reader's token then goes to whatever answers on a node's address, so anyone intercepting that traffic can read every node's stats and metrics for up to 10 minutes. Prefer serving certificates the cluster CA signs (`serverTLSBootstrap: true` in the kubelet configuration, CSRs approved). Discovery logs a warning at start while the check is off.

The chart's NetworkPolicies restrict discovery's ingress only, only. A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.

## Monitoring (Prometheus)

No Telark service serves a Prometheus `/metrics` endpoint, so keep the ServiceMonitor off: it would scrape nothing. The chart can create one if the Prometheus Operator CRDs are already in the cluster (for example from kube-prometheus-stack):

```yaml
monitoring:
  serviceMonitor:
    enabled: false          # default false
    labels:                 # default {}; must match Prometheus's serviceMonitorSelector
      release: kube-prometheus-stack
    path: /metrics
    interval: 30s
```

Prometheus silently ignores a ServiceMonitor whose labels don't match its `serviceMonitorSelector` (`release: <your-release>` for kube-prometheus-stack): set `labels.release` to your Prometheus release name. The monitor selects every Telark service (`app.kubernetes.io/part-of: telark`) on the `http` port. With [network policies](#network-policies) on, a Prometheus outside the namespace also needs an allow rule.

## Webhooks

The notifier sends `rollback.completed`, `plan.approval.requested`, `plan.approval.decided` and `incident.critical` (a new Critical incident) events to endpoints you name, signed the [Standard Webhooks](https://www.standardwebhooks.com/) way. Each event goes once to every target that lists its type. Role, group and enroll-link notifications stay in the bell: a target that lists them fails the render.

```yaml
# webhooks.yaml, passed with -f on install and on every upgrade
app:
  webhooks:
    targets:                           # default []
      - name: ops                      # lowercase letters, digits and -, unique, shown in the notifier log
        url: https://hooks.example.com/telark   # https only, no user or password in it
        secret: whsec_REPLACE_ME       # whsec_ plus at least 32 base64 characters (24 random bytes): echo "whsec_$(openssl rand -base64 32)"
        # previousSecret: whsec_OLD    # optional, while receivers move to a new secret: each delivery then carries a second signature
        events: [rollback.completed, plan.approval.requested, plan.approval.decided, incident.critical]   # one or more
        # allowPrivate: true           # lets the target be a private or cluster address (*.svc, *.cluster.local, single-label names, the private ranges below) and use http
```

The chart renders the list into the Secret `telark-webhooks`. The notifier mounts it and re-reads it about a minute after a change, with no restart. Keep targets out of values files in Git: a URL like Slack's is a credential. For Argo CD, Flux or any cluster-less render, create the Secret yourself (key `targets.json`, the same list as JSON) and name it:

```sh
kubectl create secret generic telark-webhook-targets -n telark --from-file=targets.json
```

```yaml
app:
  webhooks:
    existingSecret: telark-webhook-targets   # default ""
```

One bad target refuses the whole file: the refusal is logged and the targets already running keep going.

**Payload.** A `POST` with `Content-Type: application/json` and `User-Agent: telark-webhooks/1`: `{"version": 1, "id", "type", "timestamp", "data": {"severity", "title", "message", "metadata"}}`. `id` stays the same on every retry, `timestamp` is when the event happened, `message` is the bell's text with `**` around names. The `metadata` keys: `rollback.completed` has `applicationId`, `applicationName`, `status` (`success`, `failure` or `aborted`) and `targetId`. `plan.approval.requested` has `planId`, `planName` and `targetId`, and `plan.approval.decided` adds `decision`. `incident.critical` has `insightId` and `targetId`. Ignore fields you don't know: new fields and new types stay in version 1.

**Verify.** `webhook-id` carries `id`, `webhook-timestamp` the Unix seconds of the attempt, and `webhook-signature` `v1,` followed by the base64 HMAC-SHA256 of `<id>.<timestamp>.<body>`, keyed by the base64-decoded part of the secret after `whsec_`. While `previousSecret` is set, a second `v1,` signature follows after a space. Refuse a timestamp more than 5 minutes off and an `id` already processed within those 5 minutes. Record an `id` only once its event is processed: a retry after your own 5xx carries the same `id` and must not be refused.

**Retries.** A 2xx counts as delivered. A network error, a timeout (10 s per attempt), 408, 429 or a 5xx is retried, 8 attempts in all: after 30 s, 2 min, 10 min, 30 min, 1 h, 2 h and 4 h (each ±10 %), about 8 h, then the event is given up. `Retry-After` can push an attempt later, by 4 h at most. Any other status fails at once, a 3xx included: redirects are never followed. A delivery owed survives a notifier restart. Order isn't guaranteed: sort by `timestamp`. The queue keeps the last 1,000 events, so a receiver down that long loses the oldest ones.

**Log.** One line per attempt, with the target, event id and type, attempt, status, duration and outcome (`delivered`, `retry`, `failed`, `gave_up` or `dropped`), never the URL or a secret:

```sh
kubectl logs -n telark deploy/telark-notifier-service | grep 'webhook target='
```

**Addresses.** The notifier checks the address it actually dials, after DNS. Loopback, link-local (169.254.0.0/16, with the cloud metadata address, and fe80::/10), multicast, broadcast and unspecified addresses are always refused. Private addresses (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10 and fc00::/7) need `allowPrivate: true`. No proxy from the environment is used. No NetworkPolicy restricts the notifier's egress ([Network policies](#network-policies)).

## Security and cluster integration

Safe defaults. Read before a production install.

### CRD write guard

The guard (`app.security.crdGuard`, a ValidatingAdmissionPolicy) rejects writes to every `telark.io` resource and subresource, in every namespace, from anything but the owning service accounts (discovery may write only `applications/status`). One write passes: the create of an `AuthRequest`, ruled by its own always-on policy ([AuthRequest objects](#authrequest-objects)). A second policy does the same for the OIDC trust Secret `telark-oidc-trust-secret`. Both let anyone delete in a terminating namespace, so the namespace controller can empty it. Edit rights on another namespace therefore don't become Telark Admin. Rights on `telark` itself can: `helm upgrade`, `pods/exec`, Secret read and an allowlist entry each let their holder act as any Telark user ([Trust boundaries](security/README.md#trust-boundaries)).

```yaml
app:
  security:
    crdGuard:
      enabled: true        # default; false removes the guard, and the install notes warn when it is off
      enforce: true        # default; false only audits (logs and allows)
      extraAllowedUsers:   # emergency-access identities
        - system:serviceaccount:ops:emergency
```

### Network policies

With `app.security.networkPolicy.enabled` (default `true`) the chart renders ingress NetworkPolicies in the release namespace:

- Default deny for every Telark pod.
- The exporter, discovery, auth, analyzer and notifier APIs accept only Telark pods of the same release.
- The dashboard (`ui`) accepts its port from anywhere (ingress controller, Gateway or port-forward come from outside the release).
- The [image scanner](#image-vulnerability-scanning) accepts only discovery and the registry reader.
- NATS accepts clients only from discovery and notifier on 4222, and serves no monitoring port.
- Valkey accepts only pods labeled `telark-valkey-client` (the services that use it), through its chart's own policy. Ollama keeps its own too.

Egress is restricted for the [registry reader](#registry-metadata), the [image scanner](#image-vulnerability-scanning) and Ollama only: the other services talk to the Kubernetes API, the OIDC issuer, webhook targets and each other. Policies do nothing without a CNI that enforces them (Calico, Cilium, a cloud provider's policy add-on): check yours. A Prometheus outside the namespace needs its own NetworkPolicy to scrape `/metrics` (policies add up): ingress from its namespace to pods labeled `app.kubernetes.io/name: telark` on port `http`.

### Exec into Telark pods

A shell in a Telark pod holds its ServiceAccount token (other services accept it as that service), its signing key and its memory. The always-on admission policy `telark-pod-exec` therefore refuses `kubectl exec`, `kubectl attach` and `kubectl debug` (an ephemeral container) on every pod of the release namespace (Valkey, NATS, Kyverno and Ollama included, cluster admins included) unless your Kubernetes username is in `app.security.exec.allowedUsers` (list, default `[]`, exact match). `kubectl logs` and `kubectl port-forward` are not affected. A second policy, `telark-service-account-token`, refuses `kubectl create token` for the Telark ServiceAccounts to everyone: only the kubelet gets their tokens ([security model](security/README.md#kubernetes-privileges)).

### Valkey users and TLS

Valkey is the store the services share for locks, queues, caches, insights and notifications. Its env vars keep their `REDIS_*` names.

**Users.** Each service signs in as its own Valkey user (`auth`, `discovery`, `exporter`, `notifier`, `analyzer`, `scanner`), and `valkey.auth.aclUsers.<service>.permissions` lists what it may do: every command except the `@admin` and `@dangerous` categories (so no `CONFIG`, `ACL`, `FLUSHALL` or `KEYS`), no pub/sub channel, only the key prefixes that service owns. The user `default` can only answer the pod's probes. Valkey always requires them: `valkey.auth.enabled: false`, an inline `password` or `valkey.auth.aclConfig` fails the render. Passwords live in the Secret `telark-valkey-users`, one key per user, and each service mounts only its own. A service you add under `services` with `useRedis` needs a user of the same name, or the render fails ([key map](security/README.md#valkey)).

A service that reaches for another service's key gets `NOPERM`, logged in Valkey's ACL log. No bundled user may read it: add one that can do nothing else, `valkey.auth.aclUsers.audit.permissions: "resetchannels -@all +acl|log"`, then run `valkey-cli --no-auth-warning --user audit --pass <password from telark-valkey-users, key audit> acl log` through `kubectl exec -n telark deploy/telark-valkey` (your username must be in [`app.security.exec.allowedUsers`](#exec-into-telark-pods)). The chart adds the new user's password to its Secret. Valkey restarts to take a new user and keeps the log in memory only, so it starts empty after.

**TLS** is off by default. Enable it with a Secret holding `tls.crt`, `tls.key` and `ca.crt`, or let cert-manager fill it:

```yaml
valkey:
  tls:
    enabled: true
    existingSecret: telark-valkey-tls
app:
  security:
    valkeyTLS:
      certManager:
        enabled: true             # fills the Secret above
        issuerRef:                # optional: sign with a CA of your own
          name: my-issuer
          kind: ClusterIssuer
```

- cert-manager defaults to a self-signed CA with a ten-year life and a server certificate renewed every 60 days (`duration` 2160h, `renewBefore` 720h). An `issuerRef` issuer must put its CA in the Secret's `ca.crt`, which an ACME issuer doesn't.
- With a Secret you fill yourself, the certificate must name `telark-valkey` (the host the services dial) and `localhost` (the pod's probes).
- Valkey then serves TLS only on 6379 and re-reads the files every hour (`tls-auto-reload-interval` in `valkey.extraConfig`), so a renewed certificate needs no restart. The services verify the server against `ca.crt` (mounted without the key) and read it once at start: after replacing the CA itself, restart them (`kubectl rollout restart deployment -n telark`).
- Clients present no certificate: user and password stay the sign-in.

### Policy engine fail-open

`kyverno.features.forceFailurePolicyIgnore.enabled` (default `true`; `false` for strict enforcement) makes every Kyverno webhook `failurePolicy: Ignore`. While the admission controller is down, rolling out or timing out, the API server admits every request, including ones an `enforce` protection plan would reject: workloads stay deployable but enforcement is best-effort. Fail-closed (`false`) means an unavailable Kyverno blocks writes to everything its webhooks match, so keep its two admission replicas and its disruption budget.

With your own Kyverno (`kyverno.enabled: false`) the key doesn't apply: plan policies (`NamespacedValidatingPolicy`) set no `failurePolicy`, so they fail closed unless your Kyverno runs with `forceFailurePolicyIgnore`.

### Last-modified annotations

A Kyverno `MutatingPolicy` stamps `telark.io/last-modified-{by,at,operation}` on the kinds discovery tracks (Deployments, StatefulSets, DaemonSets, Jobs, CronJobs, ConfigMaps, Services, PVCs, ServiceAccounts, Ingresses, NetworkPolicies, HPAs, VPAs), outside `telark`, `kyverno` and the system namespaces. Change history uses them to name who made a change.

- Secrets are not stamped, so history doesn't name who changed one.
- The policy renders only when the Kyverno `MutatingPolicy` API (`policies.kyverno.io/v1`) exists, which it doesn't on a first install: run `helm upgrade` once after it, with the same values. Earlier changes carry no author.
- 0.1.x installed it as a `ClusterPolicy` of the same name, which the upgrade leaves: delete it yourself ([0.2.0 upgrade notes](UPGRADE.md#020)).
- With your own Kyverno (`kyverno.enabled: false`) the chart doesn't install the policy, so history names no author.

### GitOps (cluster-less renders)

The chart generates the two signing keys (auth's and the events'), the two NATS users' passwords and the six Valkey users' passwords on install and reads them back on upgrade with `lookup`. Argo CD, Flux and other `helm template` pipelines render without a cluster, so `lookup` returns nothing and every sync would produce new values. Create the Secrets yourself and point the chart at them:

```sh
r() { openssl rand -hex "$1"; }
kubectl create secret generic telark-auth-key -n telark --from-literal=key="$(r 32)"
kubectl create secret generic telark-events-key -n telark --from-literal=key="$(r 32)"
kubectl create secret generic telark-nats-publisher -n telark --from-literal=username=publisher --from-literal=password="$(r 24)"
kubectl create secret generic telark-nats-consumer -n telark --from-literal=username=consumer --from-literal=password="$(r 24)"
kubectl create secret generic telark-gitops-valkey-users -n telark \
  $(for u in default auth discovery exporter notifier analyzer scanner; do echo "--from-literal=$u=$(r 24)"; done)
kubectl create secret generic telark-oidc-trust -n telark --from-literal=googleJwkJson=''
```

```yaml
app:
  security:
    signingKeys:
      auth: telark-auth-key
      events: telark-events-key
      scanner: ""                    # with services.scanner.enabled: a Secret with a random key
  auth:
    oidc:
      existingSecret: telark-oidc-trust
nats:
  existingSecrets:
    publisher: telark-nats-publisher
    consumer: telark-nats-consumer
valkey:
  auth:
    usersExistingSecret: telark-gitops-valkey-users
kyverno:
  upgrade:
    legacyPolicyCheck:
      enabled: false                 # see the Argo CD note below
```

- The Valkey Secret holds one key per user of `valkey.auth.aclUsers`. A Secret named `telark-valkey-users` needs no setting but the chart then renders its own on top: give yours another name.
- The OIDC trust Secret (optional Google JWK set, key `googleJwkJson`) is rendered the same way, so every sync would empty it. The exporter updates it when the bootstrap admin saves the JWK set in the dashboard (saving `googleJwkJson: ""` clears it), and the CRD write guard and the exporter's RBAC cover the name you pass.
- The generated Secrets carry `helm.sh/resource-policy: keep`, so an uninstall never drops them.
- Argo CD runs Helm's pre-install and pre-upgrade hooks as PreSync hooks on every sync. With the bundled Kyverno, one is the Job `telark-kyverno-check-legacy-policies` (image `kyverno/kyverno-cli`), which fails the sync while any legacy `kyverno.io` policy exists ([0.3.0 notes](UPGRADE.md#030)). `kyverno.upgrade.legacyPolicyCheck.enabled: false` turns it off.

### metrics-server kubelet TLS

The bundled metrics-server verifies kubelet serving certificates. Where kubelets use self-signed ones (kind, minikube, some bare-metal installs) it cannot scrape and HPAs stay at `<unknown>`. There, and only there, set `metrics-server.args: [--kubelet-insecure-tls]`.

### CORS

No API service sends CORS headers unless its `CORS_ALLOWED_ORIGINS` env var (`services.{exporter,discovery,auth,analyzer}.env`) lists the browser origins allowed to call it directly (comma-separated exact origins, an entry holding `*` is ignored because credentials are allowed). The dashboard reaches every API through its own nginx proxy on the same origin, so installs leave them empty. For UI development against a port-forwarded cluster, set `http://localhost:3000` on all four (`charts/telark/values.dev.yaml` does): the services then allow credentials (the session cookie across ports) and the `X-Requested-With` header the dashboard sends.

### Sign-in rate limits

Auth limits the four sign-in starts anyone can call without a session: passkey sign-in, passkey registration, the auth request approval and the Google sign-in nonce. In each one-minute window a client gets `RATE_LIMIT_PER_CLIENT` starts on each (default 30), all clients together `RATE_LIMIT_GLOBAL` (default 3000). Past either, auth answers 429 with `Retry-After: 60` and "too many attempts right now: wait a minute, then try again". Finishes, logout and every other route aren't limited, and while Redis is down the starts go through.

Auth finds the client in `X-Forwarded-For`: the dashboard's nginx appends the address it got the request from, each proxy in front appends one more, and auth takes the entry `RATE_LIMIT_TRUSTED_HOPS` from the right, ignoring what the client wrote to the left. An IPv6 client counts per /64. The chart sets 1 with `ingress.enabled` or `gateway.enabled`, else 0. Set `services.auth.env.RATE_LIMIT_TRUSTED_HOPS` (for example `"2"`) when your path differs: another L7 proxy or cloud load balancer in front of the ingress controller or gateway adds a hop.

- NodePort or LoadBalancer: keep 0, and keep the client's address on the `ui` Service (and your ingress controller's own Service), or every client counts as the node that forwarded it:

  ```sh
  kubectl patch svc -n telark telark-ui-service -p '{"spec":{"externalTrafficPolicy":"Local"}}'
  ```

A wrong hop count weakens only the per-client limit: too high trusts an address the client wrote, too low counts a proxy as the client. The per-route limit holds either way, and a flood from many addresses can hold a start at it, so sign-in waits for the next minute while the flood lasts.
