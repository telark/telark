# The telark CLI

`telark` works with a Telark installation through the Kubernetes API server, as the user in your kubeconfig, so the cluster's RBAC and audit log cover every action. It needs no Telark login and opens no new way into the cluster.

## Installing the CLI

Every Telark release from 0.3.0 on ships the CLI for Linux, macOS and Windows on amd64 and arm64. Use the CLI of the release you run: `telark install` and `telark upgrade` install the chart of their own version.

- **Homebrew** (macOS and Linux): `brew install telark/tap/telark`, and `brew upgrade telark` later. The tap follows releases without a version suffix: for a pre-release, use the install script with `TELARK_VERSION`.
- **Install script** (Linux and macOS): `curl -sSfL https://telark.io/install.sh | sh` installs the latest release to `/usr/local/bin`, with `sudo` when that needs it. `TELARK_VERSION=0.3.0` picks a release and `TELARK_INSTALL_DIR` another directory. It checks the archive against `checksums.txt` and, when [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) is installed, `checksums.txt` against its signature.
- **The release archives**: `telark_<version>_<os>_<arch>.tar.gz`, and `.zip` for Windows, on the [GitHub Release](https://github.com/telark/telark/releases). Put `telark` (`telark.exe`) on your `PATH`. The binaries aren't notarized or Authenticode-signed yet: macOS blocks a file a browser downloaded until you run `xattr -d com.apple.quarantine telark`, and Windows SmartScreen asks before the first run. Homebrew and the install script need neither.
- **From a checkout**: `make cli` writes `bin/telark` ([make targets](testing/README.md#make-targets)).

### Verifying downloads

Each release has a `checksums.txt` of its archives, signed keyless with cosign from the release workflow's run on the tag, the identity the chart's signature has. Check the signature, then the archive:

```sh
VERSION=0.3.0
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt   # shasum -a 256 --ignore-missing -c on macOS
```

Each archive also has a build provenance attestation, `gh attestation verify telark_${VERSION}_linux_amd64.tar.gz -R telark/telark`, and an SPDX SBOM beside it (`<archive>.sbom.json`). cosign 2.6 or later reads the bundle.

## Common flags and output

- `--kubeconfig` and `--context` select the cluster, in kubectl's order: the flag, then `$KUBECONFIG`, then `~/.kube/config`.
- `-n, --namespace` is the namespace Telark runs in, `telark` by default.
- `-o table|json|yaml` on `version`, `check`, `auth status` and `insights status`.
- Exit code 0 on success, 1 on a failed check or any error, which prints one `Error:` line on stderr.
- Color only on a terminal, never with `NO_COLOR` set.
- Ctrl-C cancels the command: an install or upgrade ends `failed` in Helm instead of staying `pending`, a stopped exporter starts again on its old claims, and a wait stops at once. A second Ctrl-C ends the CLI without that cleanup.

## telark version

Prints the CLI's version, commit, build date and Go version, then the server's release (the chart's `app.kubernetes.io/version` label on the Telark Deployments) and each service's image tag. `--client` skips the server. A warning on stderr says when the CLI and the server differ in major or minor version.

## telark check

Prints one line per check: ✔ passed, ‼ a warning, × failed. Any × makes the command exit 1. A ‼ still exits 0.

On a running Telark:

| Check | Passes when |
|---|---|
| CRDs | Telark's ten CRDs exist and are established. ‼ when they come from several telark-crds versions |
| Workloads | Every Deployment and StatefulSet of the release, subcharts included, is available. The release is the `app.kubernetes.io/instance` label of the Telark services |
| Pod restarts | No pod of the release restarted in the last hour (‼) |
| Versions | The CLI and the server are from the same major and minor release (‼) |
| Kyverno | Kyverno's webhooks are registered and its admission controller (`app.kubernetes.io/name=kyverno-admission-controller`, in any namespace) is available |
| CRD guard | `telark-crd-guard` and its binding exist and deny. ‼ when the guard only audits or is off |
| Bootstrap | `TelarkConfig default` exists and its bootstrap account is pinned. ‼ with the enroll command when it isn't |
| Recovery request | No recovery request is open. ‼ with the time it can complete: when it opened plus `app.auth.request.waitHours` |
| Protection plans | No plan is `drifted` or `degraded` (‼ with their names) |
| Update | No newer Telark release exists (‼, see below) |

It reads Deployments, StatefulSets, pods, Telark's custom resources, CRDs, webhook configurations and admission policies, so it needs read access to them in Telark's namespace and across the cluster.

### Before an install: telark check --pre

| Check | Passes when |
|---|---|
| Kubernetes | The cluster runs 1.34 or newer |
| Permissions | You may create every kind of object the chart installs, asked with one SelfSubjectAccessReview per kind, and the namespace when it doesn't exist yet |
| StorageClass | A default class exists for the volume claims. Under `telark install`, the class `app.persistence.storageClass` names exists, and `-` passes |
| Kyverno | No other Kyverno runs (its webhooks aren't registered). To use the one you run, install with `kyverno.enabled=false`, which `telark install` then requires |
| Earlier install | Telark doesn't run in any namespace. ‼ when an earlier install left Telark's CRDs or volume claims behind, since a reinstall keeps that data |
| Node capacity | The Ready nodes a pod without tolerations can use have room for the mode's requests (‼). With the chart's defaults, which leave Ollama out: `minimal` 1.15 CPU and 1.5 GiB, `standard` 1.5 CPU and 1.9 GiB, `performance` 2.55 CPU and 4.6 GiB. `ollama.enabled=true` adds 0.25 CPU and 1.5 GiB, which `telark install` counts when its values set it |

`--mode minimal|standard|performance` picks the mode to size for, `standard` by default. The checks assume the chart's default values, and `telark install` runs them with its own.

### Flags

- `--wait <duration>` repeats the checks every two seconds until they all pass or the time runs out, and prints the last run.
- `--skip-update-check`, or `TELARK_SKIP_UPDATE_CHECK=1`, turns the update check off.

### The update check

`telark check` sends one GET to `https://api.github.com/repos/telark/telark/releases/latest` from your machine, never from the cluster, with a two-second timeout and a `telark/<version>` User-Agent. When GitHub can't be reached, as on an air-gapped site, the line says the check was skipped and the command still passes.

## telark install

```sh
telark install --bootstrap-admin <email> [--mode minimal|standard|performance] [-f <values>]... [--set <key>=<value>]... \
  [--version <version>] [--chart-directory <dir>] [--wait] [--dry-run]
```

Installs Telark as the Helm release `telark` in the `-n` namespace, which it creates when missing. It drives the Helm 4 SDK, so `helm list`, `helm get values` and `helm upgrade` keep working on the release.

| Flag | Default | Effect |
|---|---|---|
| `--bootstrap-admin` | none | Sets `app.auth.bootstrap.admin`. The chart requires it, so the command stops when neither this flag nor your values set it |
| `--mode` | the chart's, `standard` | Sets `app.mode`: `minimal`, `standard` or `performance` |
| `-f, --values`, `--set` | none | Values, merged the way Helm does. `--bootstrap-admin` and `--mode` go on top. Both repeat |
| `--version` | the CLI's own version | The chart version |
| `--chart-directory` | the registry | Installs a chart checkout, for development or an air-gapped site. Its signature isn't checked, and its subcharts must be built first (`make deps`, or `helm dependency build`) |
| `--wait` | off | Also waits until every object is ready |
| `--dry-run` | off | Changes nothing, see below |

1. It runs the checks of `telark check --pre` with the merged values: the mode, `app.persistence.storageClass`, and `kyverno.enabled=false`, which then requires the Kyverno you run. Any × stops it.
2. It pulls `oci://ghcr.io/telark/charts/telark` and checks its [signature](#the-chart-signature). The pull uses a ghcr.io login saved by `helm` or `docker`, and goes on without it when ghcr.io refuses it (401 or 403): the chart is public.
3. It installs with server-side apply and a five-minute timeout.
4. It prints the next steps: `telark check`, then `telark auth enroll --email <the bootstrap admin>`.

With `--dry-run` the chart renders against the cluster, its lookups and guards included, and the command prints the merged values and how many objects of each kind the install would create. The checks still run first, so a dry run also stops on a cluster where Telark runs.

You need the rights to create everything the chart installs, CRDs and cluster roles included. The permission check asks for each kind before anything is created.

## telark upgrade

```sh
telark upgrade [--version <version>] [-f <values>]... [--set <key>=<value>]... [--reset-values] \
  [--chart-directory <dir>] [--wait] [--dry-run]
```

Upgrades the release `telark` in the `-n` namespace. It keeps the release's values and takes the new chart's defaults, like `helm upgrade --reset-then-reuse-values`, so you don't repeat the flags you installed with.

| Flag | Default | Effect |
|---|---|---|
| `--version` | the CLI's own version | The chart version to upgrade to |
| `-f, --values`, `--set` | none | Values applied on top of the release's. Both repeat |
| `--reset-values` | off | Starts from the chart's defaults instead of the release's values |
| `--chart-directory` | the registry | Upgrades to a chart checkout, without the signature check |
| `--wait` | off | Also waits for every object to be ready, before step 4 |
| `--dry-run` | off | Stops after step 1 |

1. It runs the [checks](#checks-before-an-upgrade) and stops on any ×, before anything changes.
2. It copies the data the new chart keeps on other claims, when there is any: first [Redis' keys to Valkey](#moving-the-keys-to-valkey), then [the exporter's data](#moving-the-exporters-data).
3. It upgrades with Helm, with a five-minute timeout.
4. It runs `telark check` until every check passes or five minutes go by. A check that still fails then makes the command exit 1.

You need the rights of `helm upgrade`, which include reading Helm's release Secrets in the namespace. Each copy needs a few more, listed with it.

### Checks before an upgrade

| Check | Passes when |
|---|---|
| Signature | The chart's [signature](#the-chart-signature) verifies, or a 0.2.x chart has its pinned digest. ‼ without cosign from 0.3.0 on, and for `--chart-directory` |
| Step | The target is the installed release or the next published one. × for a downgrade (go back with `helm rollback`) and when a published release would be skipped, since a rollback works one release back and the exporter refuses data two releases newer. ‼ when the registry can't list its releases |
| Renamed values | Only shown when stored values move to the keys 0.3.0 [renamed](#renamed-values) |
| Model runtime | Only shown when the upgrade [keeps Ollama](#the-model-runtime) for a release that has it from the old default |
| Node capacity | Only shown when `-f` or `--set` sets `ollama.enabled=true` and that adds requests: the nodes have room for what it adds (‼) |
| Server dry run | The chart renders against the cluster, its lookups and guards included, its objects fit the cluster's API schemas, and the server accepts each one as a dry-run server-side apply. × names the [refused objects](#objects-the-server-refuses) |
| Stored objects | Every Telark custom resource in the namespace fits the target's CRDs once their defaults apply: the schema, its CEL rules and its list types. ‼ when the new schemas would drop fields from stored objects, and when the chart installs no CRDs (`crds.enabled=false`) |
| Redis keys | Only shown when the release runs Bitnami Redis and the target renders Valkey's claim (‼): the [copy](#moving-the-keys-to-valkey) runs before the upgrade. ‼ instead when you pass `app.upgrade.startValkeyEmpty=true`, which skips it. × when the release's manifest names no service that reads the Redis password, or the target renders no exporter |
| Exporter storage | Only shown when the exporter's claims change (‼): it names each old and new claim, and the [copy](#moving-the-exporters-data) runs before the upgrade. × when the exporter's Deployment can't be read, or the release doesn't hold it on the claims it mounts |
| Recovery request | No recovery request is open (‼) |
| Protection plans | No plan enforces now (‼). Kyverno restarts during the upgrade, and its failure policy decides what happens to changes meanwhile |

### Renamed values

0.3.0 renamed these keys. The upgrade moves the stored ones to their new names and drops the old ones from the release's values:

- `app.security.breakGlass`: its `waitHours` moves to `app.auth.request.waitHours`, and the old block is dropped.
- Bitnami's NATS keys with a direct home in the official chart: the volume's size, class and switch, the image, the pod's scheduling keys, labels and annotations, and a few StatefulSet, budget, ServiceAccount and Service keys. The [key map](UPGRADE.md#upgrade-notes) lists them.
- Bitnami's Redis keys with a home in the Valkey chart: the claim's size and class, the resources, the pod's scheduling keys, labels and annotations.

A value you pass for the new key with `-f` or `--set`, or one the release already stores, wins. These keys don't move:

- An old key you pass yourself, and a stored one with no direct home: the server dry run then stops on the chart's guard, which names it.
- Every stored key when the target chart is older than 0.3.0 (`--version 0.2.3`), since it doesn't read the new ones.
- With `--reset-values`, which reuses no stored value.

### The model runtime

The charts before 0.3.0 installed Ollama by default, and the chart now leaves it out. For a release that runs it from the old default, the upgrade adds `ollama.enabled=true` to the release's values, so Ollama stays.

A value you set decides instead, on the release or with `-f` or `--set`, under the old key `app.ollama.enabled` too: `--set ollama.enabled=false` removes it. `--reset-values` takes the new default.

### Objects the server refuses

The server dry run tests each object under Helm's field manager, `helm`, which `telark upgrade` also applies with, so `helm upgrade` and `telark upgrade` can take turns on one release. It names an object when:

- **another field manager owns a field**, after a `kubectl set`, `kubectl edit` or `kubectl label`. Make your values match what the cluster runs, for example `--set services.<service>.version=<the running tag>` after a `kubectl set image`. Don't reach for `helm upgrade --force-conflicts`: it takes every such field from its owner, which can put an older CRD schema back and let the API server prune newer fields.
- **Kubernetes can't change the field**, or **an admission policy refuses the object**.

The upgrade applies the way the release was installed, as `helm upgrade` does on Helm 4: server-side when Helm 4 installed it, client-side when Helm 3 did. Client-side apply ignores field ownership, so for such a release the dry run skips the ownership test and still catches the other refusals.

For a release that still runs Redis, this dry run alone sets `app.upgrade.startValkeyEmpty=true`, since the [key copy](#moving-the-keys-to-valkey) the chart asks for comes after it.

### Moving the exporter's data

Kubernetes never changes a claim's class or access mode, so a new `app.persistence.storageClass`, or a replica count that needs ReadWriteMany, makes the chart name new claims ([Exporter storage](CONFIGURATION.md#exporter-storage)). The chart only mounts them. `telark upgrade` compares the claims the target's exporter mounts with the ones the running exporter mounts, and copies the data before it upgrades:

1. It creates the new claims as the chart renders them, under Helm's field manager with Helm's ownership labels, so the upgrade adopts them.
2. It stops the exporter: the release's own Deployment, applied again with `replicas: 0` (after a failed upgrade, the deployed revision's, which still mounts the old claims). Telark's API is unavailable from here until the upgrade is through.
3. It waits up to two minutes for the exporter's pods to go, then as long again until no running pod mounts the old or new claims, such as the pod of an earlier copy that is still ending. A wait that gives up names the pods that still mount them, to delete before the next `telark upgrade`.
4. It runs the Job `telark-storage-copy-<id>`: the target's exporter image with `/app/copy-tree`, the old claims mounted read-only under `/previous`, the new ones at the exporter's paths, the exporter's security context and no ServiceAccount token. A file that is newer on the new claim is kept, so a second copy is safe.
5. It waits up to 30 minutes for the Job, or fails at once when the kubelet can't pull an image of its pod (`ImagePullBackOff`, `ErrImagePull`), naming the pod, the container and the kubelet's message.
6. It upgrades. The chart starts the exporter on the new claims, and the old claims are kept until you delete them.

When the copy fails or times out, nothing is upgraded: the exporter starts again on its old claims, which still hold everything, and the next `telark upgrade` copies again. A failed Job stays for a day (`kubectl logs -n telark job/<name>`), and one that was still running is deleted before the exporter starts. When Helm fails after the copy and before it reached the exporter, the exporter also starts again on the old claims.

On top of `helm upgrade`'s rights you need create, get and delete on Jobs and list on pods in the namespace. A plain `helm upgrade` copies nothing: [Exporter storage](CONFIGURATION.md#exporter-storage) has the Job to apply by hand.

### Moving the keys to Valkey

0.3.0 replaces Bitnami Redis with Valkey, which cannot read Redis' files and so starts on a new claim, `telark-valkey` ([0.3.0 notes](UPGRADE.md#upgrade-notes)). The chart refuses the upgrade while the release still runs the StatefulSet `telark-redis-master`, until that claim names the Redis it was filled from. `telark upgrade` copies the keys before it upgrades:

1. It creates the claim `telark-valkey` as the chart renders it, under Helm's field manager with Helm's ownership labels, so the upgrade adopts it.
2. It stops every service that uses Redis: each Deployment of the release whose pods carry the label `telark-redis-client`, applied again with `replicas: 0`. Telark's API is unavailable from here until the upgrade is through.
3. It stops a Valkey already on the claim, which a failed `helm rollback` to a release before 0.3.0 leaves running: two servers on one append-only file corrupt it. The Deployment `telark-valkey` is applied from the target with `replicas: 0`.
4. It waits up to two minutes for the services' pods to go, then as long again until no running pod mounts the claim.
5. It runs the Job `telark-redis-copy-<id>`, described below, and waits up to 30 minutes. It fails at once on a pull error, as the exporter's copy does.
6. It annotates the claim with the StatefulSet's UID (`telark.io/redis-copied-from`), which is what the chart's guard reads.
7. It upgrades. Helm removes the Redis StatefulSet and starts Valkey on the filled claim, and the services start with their own Valkey users. A service the upgrade leaves at zero replicas, as Helm does for an autoscaled Deployment whose count the chart doesn't render, is applied once more from the new release.

In the Job, a sidecar with the target's Valkey image serves the new claim on `127.0.0.1` only, and the target's exporter image runs `/app/copy-keys` from `telark-redis-master:6379` to it, with the password from the Secret the release's services read. The pod carries the label Redis' NetworkPolicy admits, the exporter's pull secrets and no ServiceAccount token.

- It empties the claim first, so a second copy is safe.
- It copies every database key by key (strings, hashes, sets, sorted sets, lists and streams) with the time each has left to live, and leaves out a key that expires during its copy. It stops on a type it doesn't know and names the key.
- A stream keeps its entry IDs, and each consumer group restarts just before its oldest unacknowledged entry, so that entry is delivered again.

When the copy fails or times out, nothing is upgraded: the claim's annotation is removed, the services start again on Redis, which still holds everything, a Valkey the copy stopped stays stopped, and the next `telark upgrade` copies again. A failed Job stays for a day (`kubectl logs -n telark job/<name>`).

When Helm fails after the copy, the annotation is removed too and the services it didn't reach start again on Redis, so a later plain `helm upgrade` can't start Valkey on a copy that missed their writes.

The old claim `redis-data-telark-redis-master-0` and the Secret `telark-redis-secret` are never touched, so `helm rollback` finds Redis as it was. After a rollback, the next upgrade copies again.

`--set app.upgrade.startValkeyEmpty=true` skips the copy: Valkey starts empty and the analyzer's insights, notifications, pending invites, enrollment links and queued webhooks are lost.

The rights are those of [the exporter's copy](#moving-the-exporters-data), plus get on StatefulSets and patch on claims. A plain `helm upgrade` copies nothing: the [0.3.0 notes](UPGRADE.md#upgrade-notes) have the Job to apply by hand.

### The chart signature

The release workflow signs the telark chart keyless with cosign, from the workflow run on the chart's own tag. `telark install` and `telark upgrade` check the chart by the digest they pulled, so what they install is what was signed. They run `cosign verify ghcr.io/telark/charts/telark@<digest>` with that run's identity, `https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v<version>`, and GitHub's OIDC issuer. A signature that doesn't verify is a ×.

- **cosign:** install [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) 2.6 or later to have this check. Without it the line is a ‼ and the command goes on. The signature is a Sigstore bundle stored beside the chart, which cosign 2.5 and older can't find, so they report "no signatures found". cosign runs with an empty Docker configuration, so a registry login you saved never reaches it.
- **0.2.0 to 0.2.3:** these charts were signed from a branch, an identity the CLI never accepts. The CLI, signed itself, pins each one's digest instead: the chart passes only at that digest, cosign or not, and a different digest is a ×.
- **Older charts**, such as 0.1.x, have no pin and are a ×: install them with `helm`, and check them as [Publishing](PUBLISHING.md#5-sign-with-cosign) shows.

## telark uninstall

```sh
telark uninstall [-y] [--dry-run] [--wait] [--timeout <duration>]
```

Uninstalls the release `telark` in the `-n` namespace, then removes the cleanup finalizers that only auth clears from users, groups and access roles, so a later delete of the CRDs or the namespace doesn't hang. It keeps what `helm uninstall` keeps: the CRDs and custom resources, the Secrets and the volumes ([Uninstall](INSTALL.md#uninstall)).

1. It prints what it will do: the release and its version, and how many objects hold a cleanup finalizer. `--dry-run` stops here.
2. It asks `Proceed? [y/N]`, and anything but `y` or `yes` cancels with exit code 1. `-y, --yes` skips the question, as a script must.
3. It uninstalls the release with the Helm 4 SDK, hooks included. auth and the CRD write guard leave with the release, so nothing restores a finalizer or refuses the next step. `--wait` also waits until every object of the release is deleted.
4. It waits for auth's pods to go, up to `--timeout` (five minutes by default, also Helm's timeout), since auth restores a missing finalizer within a minute. When they stay, it warns and goes on.
5. It removes `telark.io/user-cleanup`, `telark.io/group-cleanup` and `telark.io/role-cleanup` with one merge patch per object, as you, and keeps any other finalizer. It prints how many it removed and how many failed. A failure doesn't undo the uninstall: the command exits 1 and points at the kubectl command that clears them.

Without a release, after a plain `helm uninstall` for example, it only removes the finalizers. With neither a release nor a finalizer it says that Telark isn't installed and exits 0. A kind whose CRD is already deleted counts as holding none.

You need the rights of `helm uninstall`, plus list and patch on `users`, `groups` and `accessroles` of `telark.io` and list on pods in the namespace.

## telark auth enroll

```sh
telark auth enroll --email <the bootstrap admin>
```

Enrolls the bootstrap admin, or recovers it once it is pinned, through an [`AuthRequest` object](CONFIGURATION.md#authrequest-objects), and replaces the in-pod command of releases before 0.3.0. It needs no Telark login, only the `telark-auth` role in the release namespace (`app.auth.request.subjects`, or a cluster admin).

1. It reads your Kubernetes username from the API server (a SelfSubjectReview, as `kubectl auth whoami` does), since the admission policy refuses any other name in `spec.requestedBy`.
2. It makes a one-time X25519 key pair, kept in memory only, and creates the object with `generateName: auth-request-`, the email, your username and the public key.
3. It watches the object and prints each phase auth reports, with its reason:
   - `WaitingForApproval`: a [recovery request](CONFIGURATION.md#recovery-requests) is open and its wait runs. The command prints `approvalUrl`, the request's page, and `completesAt`, then exits 0. The object rests there: run the command again after that time, or after a replacement's approval, and it continues the same request.
   - `LinkReady`: the command opens `status.sealedLink` with its private key and prints the enrollment link and `linkExpiresAt`. Open the link in a browser that isn't signed in to Telark and register a passkey: the command waits for it. Only this run of the command can open the link, so keep it running until the link is printed.
   - `Completed`: the passkey is registered (✔, exit 0).
   - `Denied`, `Canceled`, `Expired` or `Failed`, or the object is deleted: the reason goes to stderr and the command exits 1. Run it again for a new request or link.

When `app.auth.passkey.origin` is empty, the links start with `<dashboard-url>`: replace it with the address you open the dashboard at, `http://localhost:3000` with the port-forward. A Telark older than 0.3.0 serves no `AuthRequest` objects, so the command stops and prints the `kubectl exec` command that release uses instead.

## telark auth reset

```sh
telark auth reset --email <the bootstrap admin> [-y]
```

The cluster owner's last resort, for a bootstrap account that lost every passkey or may be in someone else's hands and can't wait out a [recovery request](CONFIGURATION.md#recovery-requests). It creates the same `AuthRequest` as `enroll` with `spec.reset: true`, and follows it the same way.

- **Who may run it:** the admission policy admits the object only from a caller who may `create` the subresource `authrequests/reset` in the release namespace, next to the `telark-auth` role. A cluster admin may. The chart ships the ClusterRole `telark-auth-reset` for it and binds it to nobody, so anyone else needs the owner to bind it by hand.
- **What it does, at once:** the pinned bootstrap account loses every passkey, passkey sign-in and session, and whatever it began before (a sign-in, a registration, an earlier link) is refused. The command then prints an enrollment link valid 10 minutes and waits for the passkey, which becomes the account's only one. There is no wait and no approval, and an open recovery request stays open.
- **Before it creates anything:** a server dry run of the create shows what the API server would store. An `AuthRequest` CRD from before `spec.reset` drops the field, and the object would run as an enrollment, so the command stops there and tells you to upgrade the `telark-crds` chart first. A caller the policy refuses stops there too. It then says what the account loses and asks `Proceed? [y/N]`: anything but `y` or `yes` cancels with exit code 1, and `-y, --yes` skips the question, as a script must.
- **One reset per object:** the exporter marks the object (`status.resetAt`) before it deletes anything and never resets for it again. A reset that failed after that mark ends `Failed`: run the command again.
- **What it leaves behind:** the API server's audit log entry of the create, the `AuthRequest` object for 30 days, a line in the exporter's log, and a notice to every Admin, whatever the bootstrap account's alert setting says.
- If the link expires unused, the account has no passkey: run `telark auth reset` again. Before any account is pinned there is nothing to reset, and the request ends `Denied`: use `telark auth enroll`.

## telark auth status

```sh
telark auth status [-o table|json|yaml]
```

Prints whether the bootstrap account is pinned and since when, and the newest request in `TelarkConfig` `status.bootstrap`: its id, what it does, its state and reason, when it opened and the Kubernetes user who opened it. It reads `TelarkConfig default` and changes nothing.

## telark insights

```sh
telark insights enable [--profile tiny|cpu4|cpu8|gpu] [--chart-directory <dir>]
telark insights disable [--chart-directory <dir>]
telark insights status [-o table|json|yaml]
```

`enable` and `disable` turn the bundled model runtime of Insights, Ollama (`ollama.enabled`), on and off ([Analyzer runtime](CONFIGURATION.md#analyzer-runtime)). `disable` keeps the runtime's volume, and with it the models already pulled.

| Flag | Default | Effect |
|---|---|---|
| `--profile` (`enable`) | none, the size stays as it is | Also sets the runtime's size, see below |
| `--chart-directory` (`enable`, `disable`) | the registry | Uses a checkout of the installed chart version, without the signature check |

1. Each upgrades the release `telark` in the `-n` namespace as [`telark upgrade`](#telark-upgrade) does, checks included, but to the chart version the release already runs and with every value it stores: only `ollama.enabled` changes, and the size with `--profile`.
2. A release that still stores the old key `app.ollama.enabled` loses it, since it would win over the new one. A release older than 0.2.0 reads only that old key, so the command stops there: run `telark upgrade` first.
3. `enable` also checks that the nodes have room for what it adds, and warns (‼) when they don't: Ollama's own requests when the release runs without it, or only what a bigger profile requests on top when it already runs.
4. Afterward it runs `telark check` until every check passes or five minutes go by, so `enable` waits for the Ollama pod to be ready.

The [profiles](../charts/telark/README.md#analyzer-runtime-ollama) are the ones Settings → Insights names when a model doesn't fit. Each sets `ollama.resources`, `ollama.ollama.gpu.enabled` and the analyzer's `ANALYZER_NUM_THREAD`, so the Ollama and analyzer pods restart:

| Profile | Requests | CPU limit |
|---|---|---|
| `tiny` (the chart default) | 0.25 CPU, 1536Mi | 2 |
| `cpu4` | 1 CPU, 4Gi | 4 |
| `cpu8` | 2 CPU, 8Gi | 8 |
| `gpu` | 1 CPU, 3Gi and one GPU | 2 |

Then pick the model and turn Insights on in Settings → Insights, which shows the runtime status and the model's download. With `app.ollama.runtimeUrl` set, the analyzer uses your own runtime and leaves the bundled one unused.

`status` prints how many of the bundled runtime's pods are ready, or that it isn't installed, and whether Insights is on and with which model (`TelarkConfig` `spec.ai`). It changes nothing. Whether the model is downloaded only the analyzer knows, and it tells a Telark login: Settings → Insights shows it.

`enable` and `disable` need the rights of `telark upgrade`, `status` list on Deployments and get on `telarkconfigs` in the namespace.

## telark scan

```sh
telark scan enable [--chart-directory <dir>]
telark scan disable [--chart-directory <dir>]
```

`enable` and `disable` turn the [image vulnerability scanner](CONFIGURATION.md#image-vulnerability-scanning) (`services.scanner.enabled`) on and off. It is off by default. `--chart-directory` uses a checkout of the installed chart version instead of the registry, without the signature check.

1. Each upgrades the release `telark` in the `-n` namespace as [`telark upgrade`](#telark-upgrade) does, checks included, but to the chart version the release already runs and with every value it stores: only `services.scanner.enabled` changes.
2. A release whose chart ships no scanner (before 0.3.1) stops the command: run `telark upgrade` first.
3. Afterward it runs `telark check` until every check passes or five minutes go by, so `enable` waits for the scanner's pod to be ready.
4. `disable` also removes the scanner's volume claim, if it has one. The claim only caches databases and SBOMs, which a later `enable` downloads again.

## telark completion

```sh
telark completion bash|zsh|fish|powershell
```

Prints the shell completion script for `telark`. `telark completion <shell> --help` says how to load it.
