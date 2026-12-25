# Lost release key

[Releases](CONFIGURATION.md#releases) need two keys to store old and new values. This page is for when one is missing, unusable or not the one Telark used before.

## What you see

The exporter logs an error that names the key and its Secret:

```sh
kubectl logs deployment/telark-exporter-service -n telark | grep 'Releases:'
```

**Changes are still recorded, but their values are not stored** until the right key is back. Values not stored in the meantime can't be added later.

| Key | Default Secret | Your own Secret, if set |
|---|---|---|
| Value key: encrypts values and hidden field names | `telark-release-value-key` | `features.releases.keys.value.existingSecret` |
| Fingerprint key: hashes objects and hidden field names | `telark-release-fingerprint-key` | `features.releases.keys.fingerprint.existingSecret` |

## You have a backup

Restoring the Secret fixes it, and nothing stored before is lost.

1. **If the Secret no longer exists,** run your usual [upgrade](UPGRADE.md) at the installed version, or sync it with your GitOps tool. That creates the Secret again, empty. Telark puts no new key in it, because the exporter's volume holds the ID of the lost one.
2. **Put the key back** from the files of [the backup below](#back-up-both-keys-now). Name only the key that is wrong:

   ```sh
   key=value   # or fingerprint
   kubectl patch secret telark-release-$key-key -n telark --type merge --patch-file telark-release-$key-key.json
   ```

   From another backup, copy `current`, and `previous` if there is one, into the Secret. Restore your own Secret at its source, such as your secret store.
3. **Wait.** No restart is needed. Telark looks for the keys every 30 seconds, and Kubernetes can take a minute or two to update the mounted Secret, so allow about 3 minutes. The exporter then logs `the release keys are usable again: values are stored`.

If the log then says the key is a different one, the backup is older than the key. Try a newer backup.

## You have no backup

**Leave everything as it is.** A recovery command arrives in v0.4.0. Until then Telark keeps recording changes, without their values.

- **Don't make a new key by hand.** Telark knows the ID of the lost key and refuses another one, so values stay off. You could also overwrite a key that can still be saved.
- **Don't delete files on the exporter's volume.** They hold your change history and the IDs of the keys. Without the IDs, Telark can't tell a new key from the right one: it would mix hashes that don't compare, and could store again a value you erased.

First look for a copy: a cluster backup (etcd or Velero), your secret store, or another file that holds the Secret.

## What a permanent loss costs

- **Value key:** the values and hidden field names stored with it can never be read again, by anyone. The change records stay: who, when and which object.
- **Fingerprint key:** comparison starts over, because hashes made with different keys don't compare. Erases of hidden fields must be done again. The change records stay, and stored values stay readable with the value key.

## Back up both keys now

Do this while the exporter logs no key error, and again after you rotate the value key:

```sh
umask 077   # files only you can read
for key in value fingerprint; do
  kubectl get secret telark-release-$key-key -n telark \
    -o jsonpath='{"{"}"data":{.data}{"}"}' > telark-release-$key-key.json
done
grep -c '"current"' telark-release-*-key.json   # 1 for each file
```

For your own Secret, back it up at its source or use its name in the command.

**This backup can open the stored values.** Keep it like a password: encrypted, and apart from the backups of the exporter's volume. Never commit it to Git.
