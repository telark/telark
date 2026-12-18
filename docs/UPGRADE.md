# Upgrade Telark

## Upgrade

1. **Back up.** An exporter two or more releases older than a migration step refuses to start on the migrated data, so the backup is the only way back that far. Where you run the control plane, take an etcd snapshot (`etcdctl snapshot save`). Elsewhere, or as well, back up the namespace with [Velero](https://velero.io/):

   ```sh
   velero backup create telark-before-upgrade --include-namespaces telark --wait
   ```

2. **Read the [upgrade notes](#upgrade-notes)** of every version after yours, up to the target, and do their "Before you upgrade" steps.

3. **Upgrade with the [CLI](CLI.md#telark-upgrade).** It keeps the values of the release, checks the upgrade before anything changes, and copies the exporter's data when its storage class or access mode changes:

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

   Without `--reset-then-reuse-values`, pass every `--set` and `-f` flag you installed with, `--set app.mode=<mode>` included: as soon as you pass one value, Helm drops the others. Helm copies no data: after a change of storage class or access mode, [copy it by hand](CONFIGURATION.md#exporter-storage). It also prints five `kyverno.io` deprecation warnings (`ClusterPolicy`, `Policy`, `CleanupPolicy`, `ClusterCleanupPolicy`, `PolicyException`) about the bundled Kyverno chart: ignore them.

4. **Check.** `telark upgrade` ends with `telark check`. After plain Helm, run it yourself. If the exporter doesn't start, its log names the [migration step](CRDS.md#migrations) that failed, which it retries on every restart: `kubectl logs -n telark deploy/telark-exporter-service`.

5. **Roll back if you must**, one release back, after the "Rolling back" notes of the version you leave:

   ```sh
   helm history telark -n telark
   helm rollback telark <revision> -n telark
   ```

   It works after a migration step too: the older exporter logs `lowered the record`, and the next upgrade runs the newer steps again. To go back further, [restore the backup](#restore-a-backup).

**CRDs you manage yourself** (`crds.enabled=false`): upgrade `telark-crds` before `telark`, every time ([chart README](../charts/telark/README.md#upgrade-order)). Otherwise the chart upgrades them with the app.

### Volume sizes

These stop an upgrade, with the CLI and with Helm:

| Change | What to do |
|---|---|
| A smaller `valkey.persistence.size` | Keep the claim's size. It can grow where its storage class allows it |
| A smaller `ollama.persistentVolume.size` | Keep the size the error names |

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

0.3.1 is the first supported baseline: install it fresh. Upgrading to it from an older release, or rolling back from it to one, isn't supported.

A later version gets its notes here when it changes a CRD schema, adds a migration step or needs a step from you.
