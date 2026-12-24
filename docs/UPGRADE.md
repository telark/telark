# Upgrade Telark

## Upgrade

1. **Back up.** An exporter two releases older than a migration refuses the migrated data, so a backup is the only way back that far: an etcd snapshot (`etcdctl snapshot save`) or [Velero](https://velero.io/):

   ```sh
   velero backup create telark-before-upgrade --include-namespaces telark --wait
   ```

2. **Read the [upgrade notes](#upgrade-notes)** of every version up to the target and do their steps.

3. **Upgrade with Helm**, one release at a time, with `--reset-then-reuse-values` or every value you installed with. Helm copies no data ([by hand](CONFIGURATION.md#exporter-storage)):

   ```sh
   helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark --version <version> --reset-then-reuse-values
   ```

   **Or with the [CLI](CLI.md#telark-upgrade)**, which keeps the release's values, checks first, copies the exporter's data on a storage change, and moves one release at a time to its own version or `--version`:

   ```sh
   telark upgrade --dry-run
   telark upgrade
   ```

4. **Check.** `telark upgrade` ends with `telark check`; run it after Helm. An exporter that won't start logs why (`kubectl logs -n telark deploy/telark-exporter-service`).

5. **Roll back** one release if needed, after its notes: `helm rollback telark <revision> -n telark` (`helm history` lists revisions). Further back, [restore the backup](#restore-a-backup).

With `crds.enabled=false`, upgrade `telark-crds` first, every time, with the same `features.rbac.enabled` and `features.protectionPlans.enabled` values as the app ([features](CONFIGURATION.md#optional-features)). Shrinking `valkey.persistence.size` or `ollama.persistentVolume.size` stops an upgrade: keep the size.

## Restore a backup

1. **Remove the release and namespace** (`telark uninstall`, `kubectl delete namespace telark`): a running release refuses the restored `TelarkConfig` status.
2. **Restore** with the status of the three kinds that keep state there, without auth requests and sessions, which would replay a reset or revive a signed-out session:

   ```sh
   velero restore create telark-restore --from-backup telark-before-upgrade \
     --status-include-resources applications.telark.io,protectionplans.telark.io,telarkconfigs.telark.io \
     --exclude-resources authrequests.telark.io,sessions.telark.io --wait
   ```

3. **Install the backup's Telark version.** Everyone signs in again.
4. **With RBAC on, remove bootstrap passkeys deleted since the backup** again, or run `telark auth reset` ([Recovery requests](CONFIGURATION.md#recovery-requests)).

To restore other objects into a running release, add Velero's ServiceAccount to `crds.guard.extraAllowedUsers`.

## Upgrade notes

The current release is the first supported baseline: install it fresh. Later versions get notes here when they change a CRD schema, add a migration step or need a step from you.

### 0.4.0

- **Protection plans on, with your own Kyverno and `kyverno.enabled` unset:** set `kyverno.enabled=false` in this upgrade. The bundled Kyverno now comes with `features.protectionPlans.enabled`. `helm upgrade` and `telark upgrade` refuse to add it beside another; Argo CD and `helm template` can't check, and would install a second one.
