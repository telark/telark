# Configure Telark

Pass settings with `-f values.yaml` (or `--set`) on install and every [upgrade](UPGRADE.md#upgrade). The [chart README](../charts/telark/README.md#values-reference) explains the keys that matter, [`VALUES.md`](../charts/telark/VALUES.md) lists all. Images and scanning: [IMAGES.md](IMAGES.md).

## Optional features

The features share one `features` block. Only `releases` is on by default:

```yaml
features:
  rbac:
    enabled: true            # default false
    adminEmail: test@example.com
  protectionPlans:
    enabled: true            # default false
  releases:
    enabled: true            # default true
```

- **`features.rbac`:** off, one built-in account, `admin`, signs in with a password ([Single admin](#single-admin)). On, users, groups and roles, started by the [bootstrap account](#bootstrap-account) of `adminEmail`, which the render requires. `telark install --bootstrap-admin <email>` sets both keys.
- **`features.protectionPlans`:** off, no plan is reconciled, no Kyverno policy is rendered and the plan and report routes answer 403 `protection_plans_disabled`. On, it also installs the bundled Kyverno unless `kyverno.enabled` is set ([your own Kyverno](INSTALL.md#a-cluster-that-already-runs-kyverno)). With RBAC off, plans need no approval.
- **`features.releases`:** on, discovery records every change to the watched objects and the exporter keeps them in a ledger ([Releases](#releases)). Off, nothing is recorded; an existing ledger stays on the claim.
- **Access screens and plan screens** appear in the dashboard only for the features that are on.

**CRDs.** `Group`, `Passkey` and `AuthRequest` install with `features.rbac.enabled`, `ProtectionPlan` with `features.protectionPlans.enabled`. The app chart installs them while `crds.enabled` is true; with `crds.enabled: false`, install the [CRD chart](../charts/telark-crds/README.md) with the same two flags, and before the app (an earlier sync wave in GitOps). Until the kinds exist, enrollment fails (RBAC) or the plan routes return the API server's error (plans). Turning a flag off removes no CRD or object.

**Switching.** Turning RBAC on removes `admin` and its sessions; run `telark auth enroll` for the first link ([First admin](INSTALL.md#2-first-admin)). Turning it off keeps users, groups, roles, passkeys and the pinned bootstrap account stored and dormant; turning it on again restores them. With plans off, the exporter refuses to start while a plan is `scheduled`, `active` or `pending_approval`, naming it: end every plan first. Finished plans and the CRD stay; `kubectl delete crd protectionplans.telark.io` removes both. Your own Kyverno, or the bundled one with `kyverno.enabled: true`, keeps enforcing the existing policies meanwhile. With `kyverno.enabled` unset, the same upgrade removes the bundled Kyverno.

### Single admin

With RBAC off, the exporter generates a password for `admin` on its first start and stores only the bcrypt hash, in the Secret `telark-admin-credential`. The password itself sits in `telark-initial-admin-secret` (key `password`) until the first change empties it; `helm get notes telark -n telark` prints how to read it:

```sh
kubectl get secret -n telark telark-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
```

- **Sign in** on the login page as `admin`. The sign-in is rate-limited ([limits](#sign-in-rate-limits)) and failures answer a generic 401.
- **Change it** in Settings > Profile (12 to 72 bytes). The change empties the initial-admin Secret and ends every `admin` session.
- **Reset** a lost password by clearing the hash and restarting the exporter, which generates a new one and fills the initial-admin Secret again. `helm upgrade --force` or `kubectl replace` of the credential Secret also clears the hash, so either acts as a reset:

```sh
kubectl patch secret telark-admin-credential -n telark --type=json -p '[{"op":"remove","path":"/data/passwordHash"}]'
kubectl rollout restart deployment telark-exporter-service -n telark
```

- **Refused:** passkeys, SSO, registration, invites, auth requests, user creates and deletes, and group and role writes answer 403 `rbac_disabled`. The admin still edits its own profile and settings. Only the exporter and `crds.guard.extraAllowedUsers` can set a hash.

## Bootstrap account

With `features.rbac.enabled`, the account of `features.rbac.adminEmail` belongs to the chart: without it the render fails. Only `telark auth enroll` creates or recovers it ([First admin](INSTALL.md#2-first-admin)).

- **Role:** built-in Admin on `ALL`; the only account that turns on SSO or self-registration.
- **Protected:** can't be deleted or suspended, only it edits its record, and nobody can give its email to another account.
- **Hidden:** shown only as "Bootstrap account".
- **Links** start with `features.rbac.passkey.origin` (else `<dashboard-url>`) and live 10 minutes; the `enroll=` token after `#` never reaches a server. Before the first passkey, an existing account with the chart's email becomes the bootstrap admin.
- **Another device:** confirm with a phone (QR code) or a security key holding an existing passkey; a canceled confirmation uses up the link ([why](security/README.md#the-co-signed-add)).

### Self-registration and SSO

New accounts start as ReadOnly; the login page refuses the bootstrap email.

- **Google SSO:** register `https://<dashboard-host>/auth/google/callback` as a redirect URI of your OAuth client ([Login and SSO](../services/auth/OIDC.md)).
- **Self-registration** is a Settings toggle, off by default. On, anyone who reaches the dashboard can create a ReadOnly account.
- **Admins** on `ALL` can suspend, demote or delete regular admins, but never the last active Admin (409) or themselves.

### AuthRequest objects

`telark auth enroll` needs no Telark login. It creates an `AuthRequest` (`tauth`) in the release namespace holding the email, your Kubernetes username (`spec.requestedBy`) and a one-time public key, then watches it. `status.phase` moves through `Pending` (auth polls every 5 s), `WaitingForApproval` (`status.approvalUrl`, `status.completesAt`), `Recovering` (account frozen, sessions ended) and `LinkReady` (`status.sealedLink` until `status.linkExpiresAt`) to `Completed`, `Denied` (not the bootstrap email, or another request open), `Canceled` (a sign-in or deny), `Expired` or `Failed` (run again); `status.reason` says why.

- Keep the command running until it prints the link: only it holds the key, so the object, etcd backups and audit logs hold ciphertext.
- `kubectl get tauth -n telark` lists requests; `telark auth status` prints the pinned account and newest request.
- The exporter deletes objects after `services.exporter.env.AUTH_REQUEST_RETENTION_DAYS` (`"30"`).
- **Who may ask:** ClusterRole `telark-auth`, bound in the release namespace to `features.rbac.enrollSubjects` (`{kind: User|Group, name: ops-admin}`, default `[]`: cluster admins only). No aggregation label, so `admin` and `edit` never include it.
- The policy `telark-auth-request`, rendered with RBAC on, refuses a create whose `spec.requestedBy` isn't the caller and lets only the exporter update or delete, whatever `crds.guard` says ([how](security/README.md#kubernetes-privileges)).

To audit who created each, add `{level: Metadata, resources: [{group: telark.io, resources: ["authrequests"]}]}` to the API server's audit policy.

### Recovery requests

Once the bootstrap account is pinned (`TelarkConfig` `status.bootstrap`), only a completed request moves the role; changing `features.rbac.adminEmail` creates no second account. `telark auth enroll` opens or continues one of two requests:

- **Recovery** (the pinned email): completes after the wait, can't be approved. Result: one new passkey; every other passkey, passkey sign-in and session gone.
- **Replacement** (a new `features.rbac.adminEmail` email): completes on approval with a bootstrap passkey, or after the wait. The role moves to the new email's account (created or promoted); the old one keeps its roles and passkeys.

A bootstrap sign-in, or a deny on the request page, cancels either.

1. **Open it.** The command prints the request page (`https://<dashboard-host>/auth/request#request=<id>&kind=<recover|replace>`) and when it completes.
2. **Wait** `features.rbac.enrollWaitHours` (default 24); a change applies to open requests.
3. **Run the command again.** It prints a 10-minute link when the account needs a passkey.
4. **Register the passkey.**

During a recovery's run the account can't sign in or deny, and keeps its passkeys until the new one is saved ([protocol](security/README.md#a-recoverys-run)). An unused link (about 11 minutes) leaves the request open (`Expired`). If auth stops, the account stays frozen until the link's window ends (`Failed`); a passkey that link saved can't sign in and is removed by the next run, sign-in, deny or expiry, unless it is the only one. After a replacement, for 24 hours or until the new account has a passkey, each run issues a new link.

The bootstrap account and, with [auth alerts](#auth-alerts) on, every Admin on `ALL` are notified, with the requester's username. Run one exporter replica during a recovery: with two, a rare race can leave the account without a passkey until the next `telark auth enroll`.

#### Auth alerts

A Settings → Authentication switch (`spec.authAlerts.notifyAdmins`), on by default, only the bootstrap account sees and changes. On, Admins on `ALL` see an Auth requests card without Approve and Deny. Off, notices go to the bootstrap account alone, except an issued link and a completed request, which reach every active Admin on `ALL`.

#### Reset

When someone else holds a bootstrap passkey, their sign-ins cancel every request. The cluster owner then runs [`telark auth reset`](CLI.md#telark-auth-reset): with no wait or approval it removes every passkey, passkey sign-in and session of the account, keeps the pin, prints a 10-minute link and notifies every Admin on `ALL`. It needs `create` on `authrequests/reset`, which cluster admins have; the ClusterRole `telark-auth-reset` ships unbound:

```sh
kubectl create rolebinding telark-auth-reset -n telark --clusterrole=telark-auth-reset --user=ops-admin
```

Only the exporter changes `status.bootstrap` (policy `telark-bootstrap-anchor`).

### Enrollment links

Members → "Create enrollment link" lets someone register one passkey on an account an admin created. The link is shown once, survives a canceled prompt, is revoked by a newer link or the row action, and expires after `services.auth.env.ENROLL_INVITE_TTL_SEC` (`"3600"`).

**Who may create one:** an Owner on users, for an account whose permissions are within their own on every scope; never for themselves, the bootstrap admin or a suspended account. For an account that already has a passkey it is a recovery: only the bootstrap admin or an Admin on `ALL` may, and the owner is notified.

### Device-bound bootstrap passkeys

`features.rbac.deviceBoundOnly: true` (default off) makes the bootstrap account refuse passkeys that can be synced (`backupEligible`, the authenticator's own claim): existing ones stop working and their sessions end ([security model](security/README.md#device-bound-only)).

- iCloud Keychain and Google Password Manager passkeys are always synced, so Apple devices need a hardware key; Windows Hello works. Register two: a lost device means a 24-hour [recovery](#recovery-requests).
- Register a device-bound passkey **first**, or the account is locked out until a recovery or [`telark auth reset`](CLI.md#telark-auth-reset).
- Turning it off restores synced passkeys, except any left out of the anchor meanwhile: delete and re-add those.

## Sizing

Every service starts from `app.shared.resources`; `services.<svc>.resources` overrides only the keys it names:

```yaml
app:
  shared:
    resources:
      limits:
        memory: 512Mi        # every service
services:
  discovery:
    resources:
      requests:
        memory: 256Mi        # discovery only
```

Subcharts size under their own keys ([Subcharts](#subcharts)). Containers request `20Mi` ephemeral storage and may use `2Gi` (logs and disk `emptyDir`s, including the exporter's data [without persistence](#exporter-storage)); the kubelet evicts above it.

## Exporter storage

The exporter keeps snapshots, reports and the release ledger on one claim, `telark-exporter-pvc`: one replica, ReadWriteOnce, the default StorageClass (written into the claim so rollbacks stay clean). More replicas need a ReadWriteMany class (`efs-sc` on EKS) and `features.releases.enabled: false`: the ledger has one writer, so the render refuses a second replica while releases are on.

```yaml
services:
  exporter:
    replicas: 2              # default 1; needs features.releases.enabled: false
app:
  persistence:
    storageClass: efs-sc     # default "": the cluster default
    size: 2Gi                # default 512Mi; only grows, where the class allows
```

**Settings > Storage** shows usage; a busy repeating plan can keep about 1.6 GiB of reports.

**Changing the class:** `telark upgrade` with the new class creates the new claim (`telark-exporter-pvc-efs-sc-rwx`), stops the exporter and copies the data ([CLI](CLI.md#moving-the-exporters-data)). Delete the kept old claim after the next upgrade. A plain `helm upgrade` copies nothing; copy by hand with the exporter's image, the claim names from the upgrade notes and your replica count:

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
          args: ["/previous/snapshots", "/snapshots", "/previous/reports", "/reports", "/previous/ledger", "/ledger"]
          securityContext: { allowPrivilegeEscalation: false, readOnlyRootFilesystem: true, capabilities: { drop: ["ALL"] } }
          volumeMounts:
            - { name: previous, mountPath: /previous, readOnly: true }
            - { name: storage, mountPath: /snapshots, subPath: snapshots }
            - { name: storage, mountPath: /reports, subPath: reports }
            - { name: storage, mountPath: /ledger, subPath: ledger }
      volumes:
        - { name: previous, persistentVolumeClaim: { claimName: telark-exporter-pvc, readOnly: true } }
        - { name: storage, persistentVolumeClaim: { claimName: telark-exporter-pvc-efs-sc-rwx } }
YAML
kubectl wait --for=condition=complete job/telark-storage-copy -n telark --timeout=30m
kubectl delete job telark-storage-copy -n telark
kubectl scale deployment telark-exporter-service -n telark --replicas=<replicas>
```

- Apply only once no pod mounts either claim (`kubectl describe pvc`: `Used By: <none>`). The newer file wins, so reruns are safe. Leave out the `/previous/ledger` and `/ledger` arguments when the old claim has no `ledger` directory (it never served a release that keeps one), or the Job fails. On `ImagePullBackOff`, which `kubectl wait` ignores, delete the Job, fix the image and reapply.
- `helm rollback` returns to the old claim, for example when the new one stays `Pending`.
- Uninstall keeps the claim; a reinstall reuses the one matching its storage settings and copies nothing. [Cluster-less renders](#gitops-cluster-less-renders) can't see the live claim: keep your install's class.

**Without persistence** (`app.persistence.enabled: false`), data lives in an emptyDir, lost with the pod and counted against the `2Gi` ephemeral limit, unless a claim already exists.

## Subcharts

Any upstream key works as `<subchart>.<path>`. Common app keys are in [Install](INSTALL.md#your-own-settings).

```yaml
crds:
  enabled: false             # default true; false: manage telark-crds yourself
kyverno:
  enabled: false             # default: follows features.protectionPlans.enabled; false: your own Kyverno
metrics-server:
  enabled: true              # default false; where the cluster has no metrics API
valkey:
  persistence:
    size: 2Gi                # default 1Gi, kept on uninstall, never shrinks
  resources:
    limits:
      memory: 1Gi            # default 512Mi
```

Valkey never evicts and is OOM-killed at its limit; analyzer documents grow with applications, so raise it in proportion.

## Analyzer runtime

The analyzer (Insights) is off by default. Rules decide every insight; a model only rewords titles and summaries. `telark insights enable` turns on the analyzer and the bundled Ollama runtime (`services.analyzer.enabled`, `ollama.enabled`), keeping other values; `--profile tiny|cpu4|cpu8|gpu` also sizes it ([CLI](CLI.md#telark-insights)). With Helm, `helm upgrade` at the installed `--version` with `--reset-then-reuse-values --set services.analyzer.enabled=true,ollama.enabled=true`.

Settings seeds `granite4:350m-h` (seconds on 2 vCPU), automatic analysis off. The runtime requests `250m` CPU and `1536Mi` (2-CPU limit, no memory limit) and keeps models on a 6Gi volume that survives uninstall and never shrinks.

- **Connected:** the analyzer pulls the model (366 MB) through HTTPS egress to internet addresses only ([network policies](#network-policies)); insights keep the rule text until then.
- **Air-gapped** (`app.ollama.autoPull: false`): no pulls or egress; pre-load a volume or image.
- **Your own runtime:** `app.ollama.runtimeUrl: http://<host>:11434`, no key.

Profiles, licenses and air-gapped steps: [chart README](../charts/telark/README.md#analyzer-runtime-ollama).

**Recommendations.** The analyzer also reviews each app's setup into [recommendation cards](concepts.md#setup-review) ([details](../charts/telark/README.md#recommendations)), sweeping every `ANALYZER_REVIEW_INTERVAL_SEC` (`"7200"`, `0` = off) at 20 apps a minute. An app is production when a namespace or covering plan's environment matches `ANALYZER_PRODUCTION_PATTERN` (default `(^|[-_.])(prod|production|prd)($|[-_.])`); per-workload rules use the workload's own namespace.

## Autoscaling (HPA)

auth, discovery and ui can run behind a CPU HorizontalPodAutoscaler (off; needs the metrics API, so `metrics-server.enabled` where the cluster has none). The exporter and analyzer never autoscale.

```yaml
app:
  serviceDefaults:
    autoscaling:
      enabled: true          # all eligible services, 1 to 3 replicas at 80 % CPU
services:
  discovery:
    autoscaling:             # per service
      minReplicas: 2
      maxReplicas: 8
```

An autoscaled service gets no `spec.replicas`, so Helm and the HPA don't conflict.

## Self-monitoring

Discovery skips the release namespace unless `app.selfMonitoring.enabled: true`. Turned off again, auto-cleanup removes those Application CRs within two cycles. Plans never target the release namespace.

## Webhooks

Discovery sends `plan.approval.requested`, `plan.approval.decided` and `incident.critical` events, signed per [Standard Webhooks](https://www.standardwebhooks.com/), to each target listing the type. Other notification types fail the render.

```yaml
app:
  webhooks:
    targets:
      - name: ops                      # lowercase, digits and -, unique
        url: https://hooks.example.com/telark   # https, no credentials
        secret: whsec_REPLACE_ME       # echo "whsec_$(openssl rand -base64 32)"
        # previousSecret: whsec_OLD    # rotation: adds a second signature
        events: [plan.approval.requested, incident.critical]
        # allowPrivate: true           # private or cluster addresses, and http
```

The chart renders them into the Secret `telark-webhooks`, re-read within a minute; one bad target refuses the file. URLs are credentials: for cluster-less renders, create your own Secret (key `targets.json`, the list as JSON) and set `app.webhooks.existingSecret`.

- **Payload:** `POST` JSON `{"version": 1, "id", "type", "timestamp", "data": {"severity", "title", "message", "metadata"}}`; `id` survives retries; `metadata` keys include `applicationId`, `applicationName`, `status`, `planId`, `planName`, `decision`, `insightId` and `targetId`. Ignore unknown fields.
- **Verify:** `webhook-signature` is `v1,` plus the base64 HMAC-SHA256 of `<webhook-id>.<webhook-timestamp>.<body>`, keyed by the decoded secret after `whsec_`. Refuse timestamps over 5 minutes off and replayed ids; record an id only after processing.
- **Retries:** network errors, 10 s timeouts, 408, 429 and 5xx retry, 8 attempts over about 8 h; other non-2xx, redirects included, fail. Deliveries survive restarts, unordered; the queue keeps 1,000 events. Each attempt is logged (`grep 'webhook target='`) without URL or secret.
- **Addresses:** checked after DNS. Loopback, link-local (cloud metadata), multicast, broadcast, unspecified, NAT64 (`64:ff9b::/96`, `64:ff9b:1::/48`) and 6to4 (`2002::/16`) are refused; private ranges need `allowPrivate`. No environment proxy.

## Releases

With `features.releases.enabled`, Telark records who changed what only as far as its inputs allow. The watch alone shows every change but no author.

```yaml
features:
  releases:
    enabled: true
    retentionDays: 400               # days the ledger keeps: a full year plus time to export it; maxDiskMi can cut it short
    maxDiskMi: 256                   # its share of the exporter's claim (app.persistence.size)
    storeFieldValues: true           # the default; false stores no old and new values
    hiddenNames: [license]           # never store the value of these fields and keys
    hiddenPatterns: ['acct-\d{6}']   # nor a value one of these matches
    pairingPolicy:
      enabled: true                  # default false
    audit:
      ingest:
        enabled: true                # default false
        tls:
          secretName: telark-audit-tls   # keys tls.crt, tls.key, ca.crt
        service:
          clusterIP: 10.96.0.44      # or type: NodePort with nodePort
        allowedCIDRs: [10.0.0.10/32] # the API servers' addresses
```

- **Pairing policies** (`features.releases.pairingPolicy.enabled`): two `ValidatingAdmissionPolicy` objects, `pairing.telark.io` and `pairing-digits.telark.io`, that add the replaced version and the UID to each audit event of a watched kind. They only annotate: `failurePolicy: Ignore`, `Audit` action, no validation, so they never refuse a write. They record no object values. A write retried on a conflict makes the API server log one warning line per conflicting annotation. The names are cluster-wide, so only one release per cluster can enable them.
- **Audit listener** (`features.releases.audit.ingest.enabled`): a TLS port, 8444, on the exporter with its own Service `telark-exporter-audit`, for the API server's audit webhook and `telark audit import`. The render fails without `tls.secretName`.
- **Very large events.** With `--audit-webhook-truncate-enabled=true`, the API server cuts the bodies of an event over its size limit, and drops the event if it is still too large. A dropped event never reaches Telark: the change is still recorded, but without proof of its author. [The size limit](CLI.md#known-limits-of-telark-audit).
- **Certificate.** You own it, because the API server reads its CA from a file on the control plane. It must name the address the API server dials: usually the fixed `clusterIP` or a node address, since a control plane on the host network often can't resolve cluster names.
- **Tokens.** The chart generates `telark-audit-webhook-token` and `telark-audit-import-token` (key `token`), keeps them across upgrades and on uninstall.
- **Your own token Secrets** go in `features.releases.audit.ingest.webhookToken.existingSecret` and `features.releases.audit.ingest.importToken.existingSecret`: two Secrets with different tokens, each under the key `token`. The chart then renders none for that token. Create them first: the exporter's pod doesn't start while a Secret it mounts is missing, and the listener refuses to start without both tokens.
- **Who can reach it.** Nobody until `allowedCIDRs` lists the API servers' addresses (with an enforcing CNI). Through a `NodePort` the exporter can see a node's address instead of the caller's, and some CNIs match no host-network traffic with an `ipBlock` ([Network policies](#network-policies)).

**Damaged ledger files** are set aside as `*.damaged-<hash>` in the `ledger` directory of the exporter's claim and count toward `maxDiskMi`. Telark never deletes them, so they can outlive `retentionDays` with the user and object names they hold: delete them by hand once you no longer need them.

### Release values

Old and new values are stored encrypted, apart from the ledger. Names someone chose, such as ConfigMap keys, labels and annotations, are hashed in the ledger, and the readable name is encrypted like a value. [What stays readable, and who can open a value](security/README.md#release-values).

- **Never stored:** any value of a Secret, and a value that looks like a secret by its field name or its shape. The change is still recorded, marked `secret`. These rules can't know every secret, so add your own names and patterns.
- **`hiddenNames`** (at most 50, of up to 64 letters, digits, `.`, `_` and `-`): matched anywhere in a field's path, ignoring case and `.`, `_`, `-`, so `license` also hides the value of `OLD_LICENSE_KEY`. Also matched as a setting inside a value, such as a properties file or a command line. The field name itself is still stored, encrypted.
- **`hiddenPatterns`** (at most 20, of up to 256 characters): [Go regular expressions](https://pkg.go.dev/regexp/syntax), matched against the value and the readable field name. No lookahead or backreferences, and none that matches an empty text.
- **A wrong entry** fails the render. One that still reaches discovery stops its start, with the setting and position in the log and never the entry.
- **Long values** are cut to 4 KiB.
- **Turning storage off** (`features.releases.storeFieldValues: false`) covers values only and affects new changes only: they show the field name and "changed", and that name is still stored, encrypted. Values stored before stay until they expire or you erase them. New hidden names and patterns also apply to new changes only.
- **Erasing** stored values is done with `telark releases erase`, a command that comes later in v0.4.0. It removes the values and the encrypted field names. The change record stays: who, when and which object. For about three minutes after an erase, and after discovery starts, a new value of an erased field is not stored either: Telark can't yet prove that it was written after the erase.

### Release keys

Two Secrets, each with a key in `current`: the base64 text of 32 random bytes. The chart renders them empty and the exporter fills them once, at its first start, so no render, upgrade or GitOps sync makes a new key. They are kept on uninstall.

| Secret | Used for | Without it |
|---|---|---|
| `telark-release-value-key` | Encrypts values and field names. Mounted in discovery and the exporter only | Nobody can open the stored values and names, backups included |
| `telark-release-fingerprint-key` | Hashes objects and hidden field names. Mounted in discovery only | No values are stored, and a new key doesn't change that (see below) |

**Back up both**, apart from the exporter's claim, and keep that backup like a password: [commands](lost-release-key.md#back-up-both-keys-now).

- **A missing or different key** is never replaced by a new one. Telark logs an error, stops storing values and keeps recording changes, marked `no-key` where discovery has no usable key. What to do, with or without a backup: [Lost release key](lost-release-key.md).
- **On a new install** the first changes can be marked `no-key`, until both keys exist and reach discovery (a minute or two).
- **Your own Secrets** go in `features.releases.keys.value.existingSecret` and `features.releases.keys.fingerprint.existingSecret`. Telark never writes to them. Make each key with `openssl rand -base64 32`, and use neither for anything else.

**Rotate the value key** by moving `current` to `previous` and setting a new `current` (with your own Secret, change it at its source instead). No restart is needed: Telark picks the change up within about 3 minutes.

```sh
key() { kubectl get secret telark-release-value-key -n telark -o jsonpath="{.data.$1}" | base64 -d; }
kubectl patch secret telark-release-value-key -n telark \
  -p "{\"stringData\":{\"previous\":\"$(key current) $(key previous)\",\"current\":\"$(openssl rand -base64 32)\"}}"
```

Then [back it up](lost-release-key.md#back-up-both-keys-now) again. Stored values are not encrypted again. Keep an old key in `previous`, separated by spaces, as long as values from its time are kept: once it is gone, nobody can open them.

**The fingerprint key can't be rotated** in v0.4.0. Hashes compare only when the same key made them. With another key, every object would look changed, a hidden field would no longer match its own history, and an erase of that field would miss its next change, so the erased value could be stored again.

Telark therefore remembers the ID of the key (not the key) on the exporter's claim. If the key is replaced, Telark stops storing values and keeps recording changes. Put the original key back to store values again, no restart needed. This also applies to your own Secret.

## Security and cluster integration

Read before production.

### CRD write guard

`crds.guard` (a ValidatingAdmissionPolicy) rejects writes to every `telark.io` resource, in every namespace, from anyone but the exporter's ServiceAccount and `crds.guard.extraAllowedUsers`; `AuthRequest` creates follow [their own policy](#authrequest-objects). A second policy guards the OIDC trust Secret with RBAC on, or the admin credential's password hash with it off. Deletes pass in a terminating namespace. Edit rights elsewhere don't become Telark Admin, but `helm upgrade`, `pods/exec`, Secret read or an allowlist entry in `telark` do ([Trust boundaries](security/README.md#trust-boundaries)).

```yaml
crds:
  guard:
    enabled: true        # false removes it (the install notes warn)
    enforce: true        # false only audits
    extraAllowedUsers: [system:serviceaccount:ops:emergency]
```

### Network policies

`app.security.networkPolicy.enabled` (default `true`) denies ingress to Telark pods by default: the APIs accept only the release's pods, the dashboard anyone, the [scanner](IMAGES.md#image-vulnerability-scanning) discovery and the registry reader, and Valkey and Ollama ship their own. The [audit listener](#releases) accepts only `features.releases.audit.ingest.allowedCIDRs`. Only the [registry reader](IMAGES.md#registry-metadata), scanner and Ollama have egress rules, to internet addresses only. A private registry or mirror is reachable only through its range in `app.security.networkPolicy.privateRegistryCIDRs` (`--set 'app.security.networkPolicy.privateRegistryCIDRs={10.20.0.0/16}'`), on the scanner's and registry reader's `egressPorts` (at most `/8` IPv4, `/32` IPv6); Ollama never gets it. On Cilium an `ipBlock` matches no cluster entity (host, remote node, kube-apiserver), so with the control plane on nodes the API server rule matches nothing unless Cilium runs with `policy-cidr-match-mode: nodes`; a CNI that enforces before Service DNAT sees the `kubernetes` ClusterIP instead, which `apiServerEndpoints` can list (`10.96.0.1:443`). It needs an enforcing CNI.

### Exec into Telark pods

A shell in a Telark pod holds its token, signing key and memory. The always-on policy `telark-pod-exec` refuses `kubectl exec`, `attach` and `debug` in the release namespace, cluster admins included, unless your username is in `app.security.exec.allowedUsers`. `telark-service-account-token` refuses `kubectl create token` for Telark ServiceAccounts ([security model](security/README.md#kubernetes-privileges)).

### Valkey users and TLS

**Users:** each service signs in as its own user, limited by `valkey.auth.aclUsers.<service>.permissions` to its key prefixes, without `@admin`, `@dangerous` or pub/sub; `default` only answers probes. Passwords live in `telark-valkey-users`, each service mounting its own. Disabling auth, an inline `password`, `aclConfig` or a `useRedis` service without a user fails the render ([key map](security/README.md#valkey)).

A cross-service key access logs `NOPERM`. To read Valkey's ACL log, add `valkey.auth.aclUsers.audit.permissions: "resetchannels -@all +acl|log"` (Valkey restarts) and, as an [exec-allowed user](#exec-into-telark-pods), run `valkey-cli --no-auth-warning --user audit --pass <its password> acl log` in `deploy/telark-valkey`.

**TLS** (off) takes a Secret with `tls.crt`, `tls.key` and `ca.crt`, naming `telark-valkey` and `localhost`, or cert-manager fills it:

```yaml
valkey:
  tls:
    enabled: true
    existingSecret: telark-valkey-tls
app:
  security:
    valkeyTLS:
      certManager:
        enabled: true
        issuerRef: {name: my-issuer, kind: ClusterIssuer}   # optional; must fill ca.crt (ACME doesn't)
```

The default is a self-signed ten-year CA and a 90-day certificate renewed 30 days early, which Valkey reloads hourly. Services read `ca.crt` at start: after replacing the CA, `kubectl rollout restart deployment -n telark`. Clients present no certificate.

### Policy engine fail-open

Without Kyverno, plans record changes and block nothing. The bundled Kyverno's webhooks fail open (`kyverno.features.forceFailurePolicyIgnore.enabled`, default `true`): while it is down, writes an `enforce` plan would reject pass. `false` fails closed, blocking every matched write while Kyverno is unavailable. With your own Kyverno, plan policies fail closed unless it forces `Ignore`.

An upgrade that turns the bundled Kyverno off (plans off, or `kyverno.enabled: false`) also deletes its webhooks, in a Job that first waits for Kyverno's pods and Services to go. It leaves the webhooks of any other Kyverno alone. If the Job fails, the upgrade reports a failure with everything else applied: run the same command again to retry, with the same values.

The Job can't run where the chart renders without a cluster (Argo CD, `helm template`), with `--no-hooks`, or for webhooks written before 0.4.0, which lack the label it goes by. Delete them yourself once Kyverno's pods are gone; for webhooks from before 0.4.0, and only without another Kyverno, use the label `webhook.kyverno.io/managed-by=kyverno` instead:

```sh
kubectl delete validatingwebhookconfigurations,mutatingwebhookconfigurations -l telark.io/bundled-kyverno=true
```

### Last-modified annotations

With the bundled Kyverno, a `MutatingPolicy` stamps `telark.io/last-modified-{by,at,operation}` on tracked kinds (not Secrets) outside `telark`, `kyverno` and system namespaces, so history names authors. It renders only once the `policies.kyverno.io/v1` API exists, which a first install doesn't have yet: run `helm upgrade` once more after the release that brings Kyverno. Plans block without it.

### GitOps (cluster-less renders)

The chart generates the signing keys and the six Valkey passwords on install and reads them back with `lookup`, which returns nothing in Argo CD, Flux or `helm template`. Create the Secrets yourself:

```sh
r() { openssl rand -hex "$1"; }
kubectl create secret generic telark-auth-key -n telark --from-literal=key="$(r 32)"
kubectl create secret generic telark-events-key -n telark --from-literal=key="$(r 32)"
kubectl create secret generic telark-gitops-valkey-users -n telark \
  $(for u in default auth discovery exporter analyzer scanner; do echo "--from-literal=$u=$(r 24)"; done)
kubectl create secret generic telark-oidc-trust -n telark --from-literal=googleJwkJson=''   # RBAC only
kubectl create secret generic telark-gitops-audit-webhook -n telark --from-literal=token="$(r 32)"   # audit listener only
kubectl create secret generic telark-gitops-audit-import -n telark --from-literal=token="$(r 32)"    # audit listener only
```

```yaml
app:
  security:
    signingKeys:
      auth: telark-auth-key
      events: telark-events-key
      scanner: ""                    # with the scanner, a third key Secret
features:
  rbac:
    oidc:
      existingSecret: telark-oidc-trust   # RBAC only
  releases:
    audit:
      ingest:                        # audit listener only
        webhookToken:
          existingSecret: telark-gitops-audit-webhook
        importToken:
          existingSecret: telark-gitops-audit-import
valkey:
  auth:
    usersExistingSecret: telark-gitops-valkey-users
kyverno:
  upgrade:
    legacyPolicyCheck:
      enabled: false                 # bundled Kyverno only
```

- The two [release keys](#release-keys) are safe in a cluster-less render: it holds no key. Don't sync these Secrets with `Replace=true`, which empties them.
- With the audit listener, name your own [token Secrets](#releases) as above. Otherwise each cluster-less render generates new tokens, and the exporter refuses the API server's audit webhook, which still sends the old one.
- With the registry reader, set `services.registry.apiServerEndpoints` to the API server's `address:port` pairs (`kubectl get endpointslice kubernetes -n default`), or the render fails ([Registry metadata](IMAGES.md#registry-metadata)).
- Don't name the Valkey Secret `telark-valkey-users`, which the chart renders over. Generated Secrets are kept on uninstall.
- With RBAC, the exporter writes the OIDC trust Secret you name when the bootstrap admin saves the JWK set.
- With `crds.enabled: false`, sync the [CRD chart](../charts/telark-crds/README.md) first, with the same `features.*` values ([Optional features](#optional-features)).
- With a Kyverno already in the cluster, set `kyverno.enabled: false`: the check that refuses a second one needs the cluster, so these renders pass without it.
- Turning the bundled Kyverno off leaves its webhooks in Argo CD, with nothing extra in the app: delete them [by hand](#policy-engine-fail-open).
- Argo CD runs the bundled Kyverno's pre-upgrade Job `telark-kyverno-check-legacy-policies` on every sync, failing while a legacy `kyverno.io` policy exists; the value above turns it off.

### metrics-server kubelet TLS

The bundled metrics-server verifies kubelet certificates. Only where they are self-signed (kind, minikube) set `metrics-server.args: [--kubelet-insecure-tls]`, or HPAs stay `<unknown>`.

### CORS

The APIs send no CORS headers unless `services.{exporter,discovery,auth,analyzer}.env.CORS_ALLOWED_ORIGINS` lists exact origins (`*` is ignored). The dashboard proxies through its own origin, so leave them empty; UI development against a port-forward sets `http://localhost:3000` (`charts/telark/values.dev.yaml`).

### Sign-in rate limits

Auth limits the public sign-in starts (password login, passkey sign-in and registration, auth request approval, Google nonce) and the admin password change per minute: `RATE_LIMIT_PER_CLIENT` (30) per client, `RATE_LIMIT_GLOBAL` (3000) overall, then 429 with `Retry-After: 60`. While Valkey is down, the password login answers 503 and the others pass.

The client is the `X-Forwarded-For` entry `RATE_LIMIT_TRUSTED_HOPS` from the right (IPv6 per /64): 1 with ingress or gateway, else 0, plus one per L7 proxy in front. A wrong count weakens only the per-client limit. With NodePort or LoadBalancer, keep client addresses:

```sh
kubectl patch svc -n telark telark-ui-service -p '{"spec":{"externalTrafficPolicy":"Local"}}'
```
