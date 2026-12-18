# kcore

Kubernetes access for Telark's services. An internal package, changed together with the services.

- `k8sclient`: in-cluster clients with rate limits
- `informers`: dynamic informers and listers
- `crds`: custom-resource reads and writes, and the API view of one
- `manifest`: manifests cleaned for snapshots and rollback
- `resources`, `ops`: core Kubernetes resources and write operations
- `images`: image digests from pods
- `kubelet`: the only way to read a kubelet, with short-lived tokens of a dedicated ServiceAccount
- `metrics`: pod metrics from metrics-server
- `resilience`, `health`, `shared`, `constants`: retries, worker pools, health checks, helpers

Depends on [`data`](../data).
