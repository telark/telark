# The telark CLI

`telark` acts through the Kubernetes API server as your kubeconfig user, under the cluster's RBAC and audit log. It needs no Telark login and opens no new way in.

## Installing the CLI

Built for Linux, macOS and Windows, amd64 and arm64. Match the CLI to your release: `install` and `upgrade` use the chart of their own version.

- **Homebrew**: `brew install telark/tap/telark`, no pre-releases.
- **Script** (Linux, macOS): `curl -sSfL https://telark.io/install.sh | sh` installs to `/usr/local/bin`, checking `checksums.txt` and, with cosign, its signature. Set `TELARK_VERSION` (pre-releases too) or `TELARK_INSTALL_DIR`.
- **Archives**: `telark_<version>_<os>_<arch>.tar.gz` (`.zip` on Windows) on the GitHub Release. Not notarized or Authenticode-signed: on macOS, run `xattr -d com.apple.quarantine telark` after a browser download.
- **Checkout**: `make cli` writes `bin/telark`.

### Verifying downloads

The release workflow signs `checksums.txt` keyless with cosign 2.6+ on the tag:

```sh
VERSION=X.Y.Z   # the release you downloaded, without the v
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v$VERSION" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt   # shasum -a 256 --ignore-missing -c on macOS
```

Each archive also has a SLSA Build Level 3 provenance attestation (`gh attestation verify <archive> --owner telark --signer-workflow telark/telark/.github/workflows/release-cli.yaml`) and an SPDX SBOM, `<archive>.sbom.json`.

## Common flags and output

- `--kubeconfig`, `--context`: resolved as kubectl does.
- `-n, --namespace`: default `telark`, home of the Helm release `telark`.
- `-o table|json|yaml`: on `version`, `check`, `auth status`, `insights status`.
- Exit 0 on success, 1 on any failure or declined prompt (one `Error:` line on stderr).
- Color only on a terminal without `NO_COLOR`.
- Ctrl-C leaves Helm `failed`, not `pending`, and restarts a stopped exporter on its old claims; a second skips that.

## telark version

Prints the CLI's version, commit, build date and Go version, the server's release and each service's image tag (`--client`: CLI only). Warns on a major or minor mismatch.

## telark check

```sh
telark check [--pre] [--wait <duration>] [--skip-update-check] [-o table|json|yaml]
```

One line per check: ✔ pass, ‼ warning (exit 0), × fail (exit 1). `--wait` reruns every two seconds until all pass or time runs out. `--skip-update-check` or `TELARK_SKIP_UPDATE_CHECK=1` skips the update check.

| Check | Passes when |
|---|---|
| CRDs | Every CRD the [enabled features](CONFIGURATION.md#optional-features) need is established. ‼ if from mixed telark-crds versions |
| Workloads | Every release Deployment and StatefulSet is available |
| Pod restarts | None in the last hour (‼) |
| Versions | CLI and server share major and minor (‼) |
| Kyverno | Webhooks and admission controller up. ‼ if absent: plans are recording only (record changes, don't block) |
| CRD guard | `telark-crd-guard` denies. ‼ if audit-only or off |
| Bootstrap | With RBAC on, the bootstrap account is pinned. ‼ with the enroll command. Not run with RBAC off |
| Recovery request | With RBAC on, none open. ‼ with its completion time |
| Protection plans | None `drifted` or `degraded` (‼). With plans off, none exist |
| Update | No newer release (‼). One GET from your machine to `api.github.com`, 2 s timeout. Unreachable passes as skipped |

Needs read access to workloads, pods and Telark resources in the namespace, and CRDs, webhooks and admission policies cluster-wide.

### Before an install: telark check --pre

- **Kubernetes**: 1.34 or newer.
- **Permissions**: you may create every kind the chart installs, and the namespace.
- **StorageClass**: a default class exists, or under `install` the one `app.persistence.storageClass` names (`-` passes).
- **Kyverno**: the install brings the bundled one (`kyverno.enabled`, or `features.protectionPlans.enabled` when that is unset) and no other runs, or another runs and it brings none. ‼ neither: plans are recording only. × both: set `kyverno.enabled=false`.
- **Earlier install**: Telark runs nowhere. ‼ on leftover CRDs or claims, whose data a reinstall keeps.
- **Node capacity**: untainted Ready nodes fit the chart's requests (‼). `ollama.enabled=true` adds 0.25 CPU and 1.5 GiB.

`install` runs these with its merged values.

## telark install

```sh
telark install [--bootstrap-admin <email>] [-f <values>]... [--set <key>=<value>]... \
  [--version <version>] [--chart-directory <dir>] [--wait] [--dry-run]
```

Installs the release with the Helm 4 SDK, creating the namespace; `helm` works on it.

| Flag | Effect |
|---|---|
| `--bootstrap-admin` | Turns RBAC on and sets `features.rbac.adminEmail`, over values. Without it the install is single-admin; `features.rbac.enabled=true` in values then requires `features.rbac.adminEmail` |
| `-f, --values`, `--set` | Repeatable, merged as Helm does |
| `--version` | Chart version, default the CLI's |
| `--chart-directory` | Local chart, unverified, after `make deps` |
| `--wait` | Waits for every object to be ready |
| `--dry-run` | Renders against the cluster, prints merged values and objects per kind |

1. Runs the `--pre` checks with the merged values. Any × stops it, a dry run too.
2. Pulls `oci://ghcr.io/telark/charts/telark` and verifies its [signature](#the-chart-signature), using a saved ghcr.io login unless refused.
3. Installs with server-side apply, five-minute timeout.
4. Prints the next steps: `telark check`, then `telark auth enroll` with RBAC on, or `helm get notes` for the admin password without.

Needs rights to create everything the chart installs, CRDs and cluster roles included.

## telark upgrade

```sh
telark upgrade [--version <version>] [-f <values>]... [--set <key>=<value>]... [--reset-values] \
  [--chart-directory <dir>] [--wait] [--dry-run]
```

Keeps the release's values and takes the new chart's defaults, like `helm upgrade --reset-then-reuse-values`. Flags as for `install`, plus `--reset-values` (start from chart defaults). `--wait` waits before step 4; `--dry-run` stops after step 1.

1. Runs the [checks](#checks-before-an-upgrade). Any × stops it unchanged.
2. [Moves the exporter's data](#moving-the-exporters-data) if its claim changes.
3. Upgrades with Helm, five-minute timeout.
4. Runs `telark check` for up to five minutes. A failure exits 1.

Needs the rights of `helm upgrade`.

### Checks before an upgrade

| Check | Passes when |
|---|---|
| Signature | The [signature](#the-chart-signature) verifies. ‼ without cosign or with `--chart-directory` |
| Step | Target is the installed or next release. × on a downgrade (use `helm rollback`) or skip: the exporter refuses data two releases newer. ‼ if releases can't be listed |
| Node capacity | Room for a newly set `ollama.enabled=true` (‼) |
| Server dry run | The chart passes a dry-run server-side apply. × names [refused objects](#objects-the-server-refuses) |
| Stored objects | Telark resources fit the target CRDs (schema, CEL). ‼ if fields would drop, or with `crds.enabled=false` |
| Exporter storage | ‼ when the claim changes. × if the target drops the data (`app.persistence.enabled=false`) or the exporter can't be read |
| Recovery request | None open (‼) |
| Protection plans | None enforcing (‼): Kyverno restarts, and its failure policy applies meanwhile |

### Objects the server refuses

The dry run applies as field manager `helm`, like the upgrade, so `helm upgrade` can alternate with it. It refuses an object when:

- **another manager owns a field** (after `kubectl set`, `edit`, `label`): match your values to the cluster. `--force-conflicts` can restore an older CRD schema that prunes newer fields.
- **the field is immutable**, or **an admission policy refuses it**.

A release Helm 3 installed applies client-side, without the ownership test.

### Moving the exporter's data

Kubernetes can't change a claim's class or access mode, so a new `app.persistence.storageClass`, or replicas needing ReadWriteMany, need a new claim. `telark upgrade`:

1. Creates the new claims with Helm's labels, so the release adopts them.
2. Scales the exporter to 0. Telark's API is down until the upgrade ends.
3. Waits for every pod mounting either claim to go (two minutes, twice), naming any left.
4. Runs Job `telark-storage-copy-<id>` with the exporter image, old claims read-only, no ServiceAccount token. Newer files on the new claim win, so reruns are safe.
5. Waits up to 30 minutes, failing at once on an image pull error.
6. Upgrades. Old claims stay until you delete them.

If the copy or Helm fails before the exporter is upgraded, it restarts on the old claims and the next run copies again. A failed Job stays a day for `kubectl logs`.

Extra rights: create, get and delete Jobs, list pods. A plain `helm upgrade` copies nothing: [Exporter storage](CONFIGURATION.md#exporter-storage) has the manual Job.

### The chart signature

`install` and `upgrade` verify the pulled digest with `cosign verify`, GitHub's OIDC issuer and the identity `https://github.com/telark/telark/.github/workflows/release-charts.yaml@refs/tags/v<version>`. Failure is ×. Without cosign 2.6+ it is ‼ (older cosign finds no bundle). cosign never gets your registry login.

## telark uninstall

```sh
telark uninstall [-y] [--dry-run] [--wait] [--timeout <duration>]
```

Uninstalls the release, then clears auth's cleanup finalizers so deleting CRDs or the namespace doesn't hang. CRDs, custom resources, Secrets and volumes stay ([Uninstall](INSTALL.md#uninstall)).

`--dry-run` stops after step 1, `-y, --yes` skips the prompt, `--wait` awaits deletion, and `--timeout` (default 5m) bounds Helm and the wait for auth.

1. Prints the release, version and finalizer count.
2. Asks `Proceed? [y/N]`. Anything else exits 1.
3. Uninstalls, hooks included, removing auth and the CRD guard.
4. Waits for auth's pods, which restore finalizers within a minute.
5. Removes `telark.io/user-cleanup`, `group-cleanup` and `role-cleanup` as you. Failures exit 1 with the kubectl fix; the uninstall stands.

With no release it only clears finalizers; with neither, it exits 0. Needs `helm uninstall` rights, list and patch on `users`, `groups` and `accessroles`, and list on pods.

## telark auth enroll

```sh
telark auth enroll --email <the bootstrap admin>
```

Enrolls the bootstrap admin, or recovers it once pinned, through an [`AuthRequest` object](CONFIGURATION.md#authrequest-objects). Needs only the `telark-auth` role (`features.rbac.enrollSubjects`) or cluster admin, and `features.rbac.enabled`: with RBAC off the `AuthRequest` kind is not installed and the command fails.

It creates the request under your Kubernetes username with the public key of an in-memory X25519 pair, then follows its phase:

- `WaitingForApproval`: a [recovery request](CONFIGURATION.md#recovery-requests) waits. Prints `approvalUrl` and `completesAt`, exits 0. Rerun after then to continue.
- `LinkReady`: prints the decrypted link and waits. Register a passkey in a browser not signed in. Only this run can decrypt it.
- `Completed`: passkey registered, exit 0.
- `Denied`, `Canceled`, `Expired`, `Failed`, deleted: reason on stderr, exit 1.

With `features.rbac.passkey.origin` empty, replace `<dashboard-url>` in links with your dashboard address.

## telark auth reset

```sh
telark auth reset --email <the bootstrap admin> [-y]
```

The cluster owner's last resort when the bootstrap account lost its passkeys or may be compromised, and a [recovery request](CONFIGURATION.md#recovery-requests) is too slow. Same as `enroll` with `spec.reset: true`.

- **Who:** callers allowed to `create` `authrequests/reset` in the namespace. The ClusterRole `telark-auth-reset` ships unbound.
- **First:** a server dry run stops it if the CRD drops `spec.reset` (upgrade `telark-crds`) or the policy refuses you. Then it asks `Proceed? [y/N]` (`-y` skips).
- **Effect:** the account loses every passkey and session at once, and a 10-minute link registers its only passkey. No wait or approval; an open recovery request stays.
- **Once per object:** a failure after the exporter sets `status.resetAt` ends `Failed`: rerun.
- **Trail:** audit log, the `AuthRequest` (30 days), an exporter log line, a notice to every Admin.
- An expired link leaves no passkey: rerun. With no account pinned, it ends `Denied`: use `enroll`.

## telark auth status

```sh
telark auth status [-o table|json|yaml]
```

Read-only: whether the bootstrap account is pinned, since when, and its newest request.

## telark audit import

```sh
telark audit import <file>
```

Sends an API server audit log (one `audit.k8s.io/v1` event in JSON per line) to the exporter's [audit listener](CONFIGURATION.md#releases), so Telark can name the authors of recorded changes. For a rotated, compressed log: `gunzip -c audit.log.gz | telark audit import /dev/stdin`.

- **Path:** a port-forward to the exporter's pod, TLS checked against `ca.crt` in the listener's Secret, the import token, your Kubernetes username stored as the importer.
- **Rights in the namespace:** `get` on services, `list` on pods, `create` on `pods/portforward`, `get` on the listener's Secret and the import token's (`telark-audit-import-token`, or [your own](CONFIGURATION.md#releases)).
- **Retries:** a batch the exporter couldn't store, or whose answer was lost, is sent again for about two minutes. Importing a file twice is safe: the exporter knows an event by its audit ID.
- **Result:** counts of accepted events, skipped ones (reads, dry runs, failed requests), refused lines and events the API server had cut ([known limits](#known-limits-of-telark-audit)). Exits 1 when a line isn't an audit event (the others are still imported) or the import stopped early.

## telark audit webhook-config

```sh
telark audit webhook-config [--address <host:port>]
```

Prints two YAML documents, separated by `---`: the audit policy rules to merge into the API server's policy, and the webhook kubeconfig with the flags that load it. Only prints: it writes no file and changes no policy.

- **Never replace an existing audit policy with the output:** that can remove other audit logs, because an API server has one policy for all its audit outputs. If `--audit-policy-file` is set, copy the items under `rules:` to the top of that policy's rules, in the printed order: the first matching rule wins. They then set the level of the requests they match in your other audit logs too. Keep your own `omitStages`, without `ResponseComplete`. Save the output as a full policy only when the API server has none.
- **One webhook per API server:** if `--audit-webhook-config-file` is already set, keep it and use `telark audit import`.
- **The kubeconfig holds the webhook token:** keep the output out of logs and tickets, and the file `0600`, owned by root.
- `--address`: where the API server reaches the listener, such as `<node address>:<nodePort>` (default: the Service's cluster IP, port 8444). The command fails when the certificate doesn't name that host.
- **Policy:** opened `exec` and `attach` sessions, Secrets and ConfigMaps at `Metadata`, writes of the other watched kinds at `RequestResponse`, nothing else.
- **Rights in the namespace:** `get` on services, `list` on pods, `get` on the listener's Secret and the webhook token's (`telark-audit-webhook-token`, or [your own](CONFIGURATION.md#releases)).

### Known limits of telark audit

- **Audit policy:** Telark never writes or replaces one. You merge the printed rules by hand, and replacing a policy can remove other audit logs.
- **Events over the API server's size limit** (100 KiB by default for the webhook, with `--audit-webhook-truncate-enabled=true`): the API server cuts their request and response bodies. An event that is still too large after that is dropped by the API server and never reaches Telark. Any other cut event is still sent and counts as evidence: it proves an author only when the annotations of Telark's admission policy do, otherwise the author is approximate. `telark audit import` shows how many were cut.
- **Names:** both commands expect the Service `telark-exporter-audit`, and read the names of the Secrets from the exporter's pod, so your own are found. An install with a custom `app.name` is not supported: the command stops and names the object it expected. It says so separately when you may not read the object.

## telark insights

```sh
telark insights enable [--profile tiny|cpu4|cpu8|gpu] [--chart-directory <dir>]
telark insights disable [--chart-directory <dir>]
telark insights status [-o table|json|yaml]
```

`enable` sets `ollama.enabled=true` and `services.analyzer.enabled=true` ([Analyzer runtime](CONFIGURATION.md#analyzer-runtime)); `disable` sets both false, keeping pulled models. Each runs [`telark upgrade`](#telark-upgrade) at the installed chart version, other values kept, warns (‼) when nodes lack room, then waits up to five minutes for `telark check`. `--chart-directory` takes a checkout of that version.

`--profile` sets `ollama.resources`, `ollama.ollama.gpu.enabled` and `ANALYZER_NUM_THREAD`, restarting both pods: `tiny` (default: 0.25 CPU, 1536Mi, CPU limit 2), `cpu4` (1 CPU, 4Gi, limit 4), `cpu8` (2 CPU, 8Gi, limit 8) or `gpu` (1 CPU, 3Gi, one GPU, limit 2). Settings → Insights suggests one when a model doesn't fit.

Then pick the model and turn Insights on in Settings → Insights. With `app.ollama.runtimeUrl` set, the analyzer uses your runtime instead.

`status` prints ready runtime pods and the Insights model (`TelarkConfig` `spec.ai`), needing list on Deployments and get on `telarkconfigs`. The others need `telark upgrade` rights.

## telark scan

```sh
telark scan enable [--chart-directory <dir>]
telark scan disable [--chart-directory <dir>]
```

Toggles the [image vulnerability scanner](IMAGES.md#image-vulnerability-scanning) (`services.scanner.enabled`, off by default), an optional pod of its own, as `insights` does. `disable` also deletes its cache claim. Settings → Images pauses scanning without removing it.

## telark completion

```sh
telark completion bash|zsh|fish|powershell
```

Prints the completion script; `--help` says how to load it.
