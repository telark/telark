# Image inventory and scanning

What Telark reads about the images your workloads run, and the settings behind it. They go in the same values file as the rest of the [configuration](CONFIGURATION.md).

## Image inventory

The Images page lists every image the cluster's Running pods use, by the digest the runtime reports, with each one's tags, workloads and digest changes. Discovery's leader collects it every five minutes into Valkey. Excluded namespaces are left out, and so is the release namespace unless [self-monitoring](CONFIGURATION.md#self-monitoring) is on.

```yaml
services:
  discovery:
    env:
      DISCOVERY_IMAGES_INTERVAL_SEC: "600"      # default 300, held between 60 and 3600, 0 turns the inventory off
      DISCOVERY_IMAGES_RETENTION_HOURS: "72"    # default 168, held between 1 and 720
```

- Off: the page says so, and the two image insights that read it stop firing.
- `DISCOVERY_IMAGES_RETENTION_HOURS` is how long a version no pod runs any more stays listed.
- Bounds: 1000 repositories, 32 versions per repository and 20,000 workload containers. Past one, it keeps the entries with the most pods and the page warns.
- After a change of the excluded namespaces (or of self-monitoring), the page is empty until the next pass, which rebuilds the inventory without them and drops versions no pod runs any more.
- Reading it needs the `images` scope, which the built-in roles hold.
- Each workload shows the names (never the contents) of its pods' pull secrets.
- Each running version shows containers' CPU and memory against requests and limits (from metrics-server, absent without it), and how many newer versions it trails when its tags sort.

## Registry metadata

Each version also shows what its registry says of it: build date, compressed size, OS and architecture, and the `org.opencontainers.image.source`, `org.opencontainers.image.revision` and `org.opencontainers.image.authors` labels. The registry reader (`services.registry`, a second binary of the discovery image) reads them from the image's manifest and config, at most one image per registry each cycle, and hands them to discovery.

```yaml
services:
  registry:
    enabled: true                    # false: air-gapped, or no registry egress wanted
    egressPorts: [443, 6443, 5000]   # default 443 (registries) and 6443 (API server); add a private registry's port (5000) and your API server's port if it differs
    clusterCIDRs: [10.0.0.0/16, 172.20.0.0/16]   # your cluster's pod and service CIDRs; default 10.244.0.0/16 and 10.96.0.0/12
    env:
      REGISTRY_READER_INTERVAL_SEC: "30"          # default 30, held between 10 and 3600
      REGISTRY_READER_DOCKER_HUB_GAP_SEC: "600"   # default 600, at most 86400
```

- **Private registries.** Public images need no setup. An admin names a `kubernetes.io/dockerconfigjson` Secret, by namespace and name, in Settings → Inventory. Telark reads it in place: nothing is copied into the Telark namespace and no credential goes into the install values. Settings Owner and Admin may set or change the reference, and the exporter logs each change with who made it.
- **Access.** The chart grants the reader no Secret read: it gets that Secret only once a cluster admin grants it `get` on it, by name. This limits the reader, not Telark: discovery's ClusterRole already reads every Secret, for snapshots and rollback ([Kubernetes privileges](security/README.md#kubernetes-privileges)). Settings shows the commands for your reference, for example:

  ```sh
  kubectl create role telark-registry-read -n team-a --verb=get --resource=secrets --resource-name=regcred
  kubectl create rolebinding telark-registry-read -n team-a --role=telark-registry-read --serviceaccount=telark:telark-registry-reader-sa
  ```

  Until then Settings shows "access not granted" and that registry's private images show "failed: authentication". Deleting the RoleBinding revokes the access. A registry that signs in only through the node's cloud identity (ECR through IAM, for one) needs such a Secret holding a token you rotate.
- **Token.** The reader's ServiceAccount has `automountServiceAccountToken: false`. The chart projects its API token, the cluster CA and the namespace instead (`services.registry.kubeApiToken`), so a policy requiring automount off passes.
- **Trust.** A credential goes only to the registry it belongs to, over https, and each manifest and config is checked against its digest. Nothing it reads leaves the cluster ([security model](security/README.md#registry-credentials)).
- **Pace.** Docker Hub counts every manifest read against the pull quota your nodes share, so the reader reads one Docker Hub image per `REGISTRY_READER_DOCKER_HUB_GAP_SEC`. A version whose read failed is retried after an hour, and one that failed to authenticate at once when the Secret reference or its access changes.
- **Egress.** With `app.security.networkPolicy.enabled` (the default) the reader reaches only DNS, discovery and the TCP ports in `egressPorts`. Add your API server's port when it listens elsewhere (8443 on minikube), or Settings shows "error" for the reference, and the port of a registry that doesn't serve 443. No Valkey access.
- **CIDRs.** Those ports are open only outside `clusterCIDRs`, so a registry that redirects the reader to an in-cluster address reaches no in-cluster service. The default is kubeadm, kind and minikube's pod and service CIDRs: set your cluster's (EKS, GKE and AKS differ), and never one holding the API server's endpoint address (`kubectl get endpointslices -n default -l kubernetes.io/service-name=kubernetes`), or Settings shows "error". A registry inside the cluster is then out of reach: read it through an address outside those CIDRs. An empty list keeps no address out. The same list bounds the Ollama pod's HTTPS egress for model pulls ([Analyzer runtime](CONFIGURATION.md#analyzer-runtime)).

## Image vulnerability scanning

The scanner (`services.scanner`, off by default) checks the images that run in your cluster for known vulnerabilities with [Trivy](https://trivy.dev). It pulls each version once, keeps its package list (SBOM) and re-matches it whenever Trivy's database changes, with no new pull. The Images pages show the findings.

On a running release, `telark scan enable` turns it on and `telark scan disable` off, with every other value kept ([CLI](CLI.md#telark-scan)). The rest is set in the values file:

```yaml
services:
  scanner:
    enabled: true
    persistence:
      enabled: true           # keep the databases and the SBOMs on a claim (also size, storageClass)
    egressPorts: [443, 5000]  # a private registry or a mirror on port 5000
    env:
      SCANNER_MAX_IMAGE_MB: "2048"        # default 2048, compressed
      SCANNER_IMAGE_TIMEOUT_SEC: "900"    # default 900
```

- **Cost.** A second container in discovery's pod (discovery then runs one replica, `Recreate`, no autoscaler), at most 1Gi of memory (`services.scanner.resources`), and disk for the databases: Trivy's takes about 2 GB, and Java images need a second one. Without a claim they sit in an `emptyDir` of at most 10Gi, and a new pod downloads and pulls again. The claim (`persistence.size`, `persistence.storageClass`) holds only refetchable data, so an uninstall deletes it.
- **Egress.** Network policies apply per pod, so the scanner shares discovery's: no egress limit (the API server, every in-cluster service and the internet), and ingress on its port `8081` only from the registry reader. It mounts no Kubernetes token.
- **Private images.** The scanner stores no credential and holds no Kubernetes token. When a registry refuses an anonymous pull, the registry reader (Secret from [Registry metadata](#registry-metadata)) hands it the pull token the registry issues for that repository, only for one the inventory holds outside `skipRegistries`. Most registries issue a short-lived token for that repository alone, but ghcr.io is known to answer the login itself as its pull token: for a private ghcr.io image the scanner receives the credential, so give the Secret a classic personal access token with `read:packages` only. With `services.registry.enabled: false`, without that Secret, or with a registry that takes only a user and password (ECR, for one), the image shows "failed: authentication".
- **Limits.** `SCANNER_MAX_IMAGE_MB` and `SCANNER_IMAGE_TIMEOUT_SEC` bound one image. An image past the size limit, or one that twice ends the pod for lack of memory, is reported as too large and isn't tried again by itself. The scanner reads an image as the platform of its own node, and an image with no known OS or package list shows as unsupported, never as zero vulnerabilities.
- **Running settings.** `TelarkConfig` `spec.images.scanning` holds `enabled`, `rescanIntervalHours` (1 to 168, default 24) and `skipRegistries`, the registry hosts whose images are never scanned.

**Air-gapped.** Copy both databases to a registry the pod can reach, outside `services.registry.clusterCIDRs`, on a schedule (findings are only as recent as the copy). The mirror must allow anonymous pulls. A private CA must be in the image: the scanner trusts Mozilla's list.

```sh
oras copy ghcr.io/aquasecurity/trivy-db:2 registry.example.com/trivy-db:2
oras copy ghcr.io/aquasecurity/trivy-java-db:1 registry.example.com/trivy-java-db:1
```

```yaml
services:
  scanner:
    enabled: true
    env:
      SCANNER_DB_REPOSITORY: registry.example.com/trivy-db:2
      SCANNER_JAVA_DB_REPOSITORY: registry.example.com/trivy-java-db:1
```

## Image usage and version comparison

Discovery's leader samples every container of a Deployment, StatefulSet or DaemonSet once a minute (CPU and memory from metrics-server, network, storage and CPU throttling from each node's kubelet, [Kubelet reads](#kubelet-reads)) into hourly and daily Valkey rollups per version (one container of one workload on one image digest). The compare view and the analyzer's usage and version-change insights read them.

```yaml
services:
  discovery:
    env:
      DISCOVERY_IMAGES_USAGE_SAMPLE_SEC: "120"      # default 60, held between 30 and 600, 0 turns the sampler off
      DISCOVERY_IMAGES_USAGE_HOURLY_DAYS: "14"      # default 14, held between 2 and 21
      DISCOVERY_IMAGES_USAGE_DAILY_DAYS: "90"       # default 90, held between 7 and 365
      DISCOVERY_IMAGES_USAGE_MAX_SERIES: "5000"     # default 2000, held between 100 and 20000
```

- With the sampler off, the compare view says so, and the usage insights (near limit, over- and under-provisioned, sustained load) and the three version-change insights stop firing.
- The hourly and daily days are the rollup retention. A version no pod has run for the hourly retention is dropped with its rollups.
- `MAX_SERIES` bounds the versions kept. One takes about 20 KB in Valkey at full retention, and up to 20 KB more for its kubelet readings. Past the bound new versions are not sampled, and the compare view says so.
- **Verdict.** Only for two versions the same workload ran: before and after a change, or side by side for at least a day. Needs 24 hours of data on each side, reports a difference of at least 10% wider than the spread inside each version, says "observed with", never "caused by". Confidence drops when requests or limits, the replica count, a ConfigMap or Secret reference or an autoscaler also changed. Versions only different workloads ran get data, no verdict.
- The first 10 minutes of a pod are left out. Without metrics-server the rollups hold restarts and OOM kills only.
- **From the kubelets**, per replica: bytes and packets received and sent per second and their ratio, network errors and drops, ephemeral and claim storage in use, read and write IOPS, the share of CPU periods throttled (containers with a CPU limit), and the page cache beside the working set. A hostNetwork pod is left out of the network numbers. Where the runtime reports no IO operations, the compare view says "not reported by the runtime".
- **From pod status and the kubelet's Events:** the time from a pod's creation to its containers' start and to Ready, image pull times and sizes, and failed probes per pod-hour. **From the rollups:** the memory trend (a steady rise flags a likely leak), the hours of a rollout, whether it stalled and each return to the older version, and a right-sizing suggestion (requests from the p95 plus 20%, limits with 50%, and the idle cores and GiB it would free).
- **Health score.** 0 to 100 per version over its last day, after 6 hours of samples. The Images list (a repository's lowest), the image detail and the compare view show it with what lowered it: OOM kills, restarts, memory near its limit or rising steadily, CPU throttling, failed probes, network errors, a slow start, ephemeral storage growth, a stalled rollout, requests far above use, and a regression a comparison observed, weighed by its confidence.
- The kubelet reads need `get` on `nodes/stats` and `nodes/metrics`, which the chart grants the ServiceAccount `telark-kubelet-reader-sa`, not discovery.

### Kubelet reads

Discovery reads `/stats/summary` and `/metrics/cadvisor` from each node's kubelet on port 10250, with a 10-minute token of `telark-kubelet-reader-sa` (only `get` on `nodes/stats` and `nodes/metrics`), never its own. It verifies each kubelet's certificate against the cluster CA and leaves a node that fails or takes longer than 10 seconds out of that sample ([security model](security/README.md#kubelet-reads)).

Where kubelets serve self-signed certificates (minikube, kind, kubeadm without `serverTLSBootstrap`), the reads fail and the compare view says the kubelet data is missing. There, and only there, turn the check off:

```yaml
services:
  discovery:
    env:
      DISCOVERY_KUBELET_INSECURE_TLS: "true"
```

Weaker: the reader's token then goes to whatever answers on a node's address, so anyone intercepting that traffic can read every node's stats and metrics for up to 10 minutes. Prefer serving certificates the cluster CA signs (`serverTLSBootstrap: true` in the kubelet configuration, CSRs approved). Discovery logs a warning at start while the check is off.

The chart's NetworkPolicies restrict discovery's ingress only, only. A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.
