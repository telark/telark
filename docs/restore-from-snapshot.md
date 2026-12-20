# Restore from a snapshot

Telark records each change to an application and keeps a snapshot of its manifests from before the change. It does not restore them: you restore outside Telark, from a download.

## Download a snapshot

Open the application, then Manage Snapshots, and download a generation as YAML or JSON. The file is named `<app>-G<n>-snapshot.yaml` or `.json`, where `G<n>` is the generation. It holds the application's manifests as they were before that change, without the fields the cluster assigns (such as `status`, `resourceVersion`, `uid` and `ownerReferences`).

Secret values in the file are `[redacted]`.

## In a GitOps cluster

If Argo CD or Flux manages the application, restore through Git: change the manifests in the repository and let the controller apply them. A manual `kubectl apply` is reverted by the controller at its next sync. Use the snapshot as a reference for what the manifests looked like.

## Without GitOps

Untested: the commands below follow from how the file is built and have not been run against a cluster.

```sh
kubectl diff -f <app>-G<n>-snapshot.yaml
kubectl apply -f <app>-G<n>-snapshot.yaml
```

Read the diff before you apply. Limits:

- **Secrets.** Remove every Secret from the file, or fill in its values from your secret store. Applied as is, a `data` value of `[redacted]` is rejected (it is not base64), and a `stringData` value would overwrite the live value with the text `[redacted]`.
- **Added fields stay.** `kubectl apply` merges, so fields added after the snapshot remain.
- **New objects stay.** Objects created after the snapshot are not deleted.

No command is given for the JSON file: it is a plain array of objects, which `kubectl` does not take as is. Use the YAML file.
