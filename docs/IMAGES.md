# Image inventory and scanning

What Telark reads about the images your workloads run. Settings go in the values file of the [configuration](CONFIGURATION.md). Every `env` key, with default and bounds, is in the [chart README](../charts/telark/README.md).

## Image inventory

The Images page lists every image the cluster's Running pods use, by runtime digest, with tags, workloads and digest changes. Discovery's leader collects it every five minutes into Valkey, skipping excluded namespaces and the release namespace unless [self-monitoring](CONFIGURATION.md#self-monitoring) is on. `DISCOVERY_IMAGES_INTERVAL_SEC` (`0` = off) and `DISCOVERY_IMAGES_RETENTION_HOURS` (how long an unused version stays listed) sit under `services.discovery.env`.

- Off: the page says so and two image insights stop. Bounds: 1000 repositories, 32 versions each, 20,000 workload containers (past one, entries with the most pods stay and the page warns). A change of excluded namespaces or self-monitoring empties the page until the next pass.
- Needs the `images` scope. Shows pull secret names (never contents), container CPU and memory against requests and limits (metrics-server, off by default), and newer versions a running one trails.

## Registry metadata

Each version shows its registry's build date, compressed size, OS, architecture and the `org.opencontainers.image.source`, `.revision` and `.authors` labels, read from the manifest and config by the registry reader (`services.registry`, off by default, a second binary of the discovery image).
- **Private registries.** An admin names a `kubernetes.io/dockerconfigjson` Secret by namespace and name in Settings → Inventory (Owner and Admin; the exporter logs who). It is read in place and goes only to its registry over https ([security model](security/README.md#registry-credentials)).
- **Access.** No Secret read until a cluster admin grants `get` on it by name (discovery already reads every Secret: [Kubernetes privileges](security/README.md#kubernetes-privileges)). Settings shows the commands. Until then: "access not granted", private images "failed: authentication". Deleting the RoleBinding revokes it. A registry that signs in only through the node's cloud identity (ECR through IAM) needs a Secret with a rotated token.
- **Pace.** One Docker Hub image per `REGISTRY_READER_DOCKER_HUB_GAP_SEC` and one image per registry per cycle. Failures retry after an hour, authentication failures at once when the Secret reference or its access changes.
- **Egress.** With `app.security.networkPolicy.enabled` (the default): DNS, discovery and `egressPorts` only, no Valkey. Add a private registry's port, or Settings shows "error".
- **Addresses.** `egressPorts` open only to internet addresses ([ranges excepted](security/README.md#kubernetes-privileges)), so a registry on a private address is unreachable unless its range is listed in `app.security.networkPolicy.privateRegistryCIDRs`. The API server gets its own rule to the addresses of the `kubernetes` EndpointSlice in `default`, looked up only on `helm install` and `helm upgrade`: when the control plane's address changes, the reader can no longer read its Secret (Settings shows "error") until the next `helm upgrade` or a pinned `apiServerEndpoints`. A render without a cluster (`helm template`, GitOps) fails until `services.registry.apiServerEndpoints` lists them as `address:port` (`kubectl get endpointslice kubernetes -n default`); set, the list wins over the lookup. On Cilium an `ipBlock` matches no cluster entity (host, remote node, kube-apiserver), so with the control plane on nodes the API server rule matches nothing unless Cilium runs with `policy-cidr-match-mode: nodes`; a CNI that enforces before Service DNAT sees the `kubernetes` ClusterIP instead, which `apiServerEndpoints` can list (`10.96.0.1:443`).

## Image vulnerability scanning

The scanner (`services.scanner`, off by default) checks running images for known vulnerabilities with [Trivy](https://trivy.dev): it pulls each version once, keeps its package list (SBOM) and re-matches when Trivy's database changes, with no new pull. Findings show on the Images pages. `telark scan enable` and `telark scan disable` toggle it on a running release ([CLI](CLI.md#telark-scan)).

- **Cost.** One more pod (one replica, `Recreate`, no autoscaler), up to 1Gi of memory (`services.scanner.resources`), about 2 GB of disk for Trivy's database plus a second for Java images. Without a claim (`persistence.*`): an `emptyDir` of 8Gi at most, refetched by a new pod.
- **Egress.** Its own policy: DNS, Valkey and `services.scanner.egressPorts` (443; add 5000 for such a registry or mirror) on internet addresses only; ingress on `8081` only from discovery and the registry reader. No Kubernetes token.
- **Private images.** No stored credential: when a registry refuses an anonymous pull, the registry reader (Secret from [Registry metadata](#registry-metadata)) hands over the repository's pull token, if the inventory holds it outside `skipRegistries`. ghcr.io needs a classic personal access token with `read:packages` only. Without the reader or Secret, or with a user-and-password-only registry (ECR): "failed: authentication".
- **Limits.** `SCANNER_MAX_IMAGE_MB` and `SCANNER_IMAGE_TIMEOUT_SEC` bound one image. One past the size limit, or that twice ends the pod for lack of memory, is reported too large and not retried. An image with no known OS or package list shows unsupported, never zero vulnerabilities.
- **Running settings.** `TelarkConfig` `spec.images.scanning` ([CRDs](CRDS.md)).
- **Air-gapped.** Mirror both databases on a schedule to a registry on an internet address or in `app.security.networkPolicy.privateRegistryCIDRs`, anonymous pulls allowed, then set `SCANNER_DB_REPOSITORY` and `SCANNER_JAVA_DB_REPOSITORY`. A private CA must be in the image: the scanner trusts Mozilla's list.

  ```sh
  oras copy ghcr.io/aquasecurity/trivy-db:2 registry.example.com/trivy-db:2
  oras copy ghcr.io/aquasecurity/trivy-java-db:1 registry.example.com/trivy-java-db:1
  ```

## Image usage and version comparison

Discovery's leader samples every container of a Deployment, StatefulSet or DaemonSet once a minute (metrics-server and each node's kubelet, [Kubelet reads](#kubelet-reads)) into hourly and daily Valkey rollups per version (container, workload, image digest), read by the compare view and the usage and version-change insights. The `DISCOVERY_IMAGES_USAGE_*` keys (`SAMPLE_SEC` `0` = off) sit under `services.discovery.env`.

- Sampler off: the compare view says so and the usage and three version-change insights stop. `HOURLY_DAYS` and `DAILY_DAYS` are rollup retention. `MAX_SERIES` bounds versions (about 20 KB each in Valkey, up to 20 KB more for kubelet readings): past it, new versions go unsampled and the compare view says so.
- **Verdict.** Two versions of one workload only (before and after a change, or side by side for a day), 24 hours of data per side: a difference of at least 10% beyond each version's spread, worded "observed with", never "caused by", at lower confidence when requests, limits, replicas, a ConfigMap or Secret reference or an autoscaler also changed. Others get data, no verdict.
- A pod's first 10 minutes are excluded. Without metrics-server the rollups hold restarts and OOM kills only.
- **Kubelets**, per replica: network (bytes, packets, errors, drops), ephemeral and claim storage, IOPS, throttled CPU periods, page cache. hostNetwork pods are excluded from network numbers. No runtime IO operations: "not reported by the runtime". Needs `get` on `nodes/stats` and `nodes/metrics`, granted to `telark-kubelet-reader-sa`, not discovery.
- **Pod status and Events:** start and Ready times, image pull times and sizes, failed probes per pod-hour. **Rollups:** memory trend (a steady rise flags a leak), rollout hours and stalls, returns to the older version, right-sizing (requests from the p95 plus 20%, limits with 50%).
- **Health score.** 0 to 100 per version over its last day, after 6 hours of samples, with what lowered it (OOM kills, restarts, memory, CPU throttling, failed probes, network errors, slow start, ephemeral storage, stalled rollout, oversized requests, observed regressions).

### Kubelet reads

Discovery reads `/stats/summary` and `/metrics/cadvisor` from each kubelet on port 10250 with a 10-minute token of `telark-kubelet-reader-sa`, never its own, verifying each certificate against the cluster CA and leaving a node that fails or takes over 10 seconds out of that sample ([security model](security/README.md#kubelet-reads)). Self-signed kubelet certificates (minikube, kind, kubeadm without `serverTLSBootstrap`) fail the reads, and the compare view says kubelet data is missing. There only, set `DISCOVERY_KUBELET_INSECURE_TLS: "true"` under `services.discovery.env`: weaker, as an interceptor then reads every node's stats and metrics for up to 10 minutes. Prefer CA-signed certificates (`serverTLSBootstrap: true`, CSRs approved). A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.
