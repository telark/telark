# kcore

Kubernetes access for Telark's services. An internal package, changed together with the services.

- `k8sclient`: in-cluster clients with rate limits, typed lists, the apiserver reachability check
- `informers`: dynamic informers and listers
- `crds/api`: custom-resource reads and writes, and the API view of one
- `manifest`: manifests cleaned for snapshots and rollback, and server-side apply
- `resources`: core, workload and group reads
- `images`: image digests from pods
- `kubelet`: the only way to read a kubelet, with short-lived tokens of a dedicated ServiceAccount
- `metrics`: pod metrics from metrics-server
- `resilience`: retries, timeouts, a rate limiter and a circuit breaker
- `shared`, `constants`: helpers and constants

Depends on [`api`](../api).
