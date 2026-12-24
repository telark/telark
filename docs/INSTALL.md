# Install Telark

Install Telark, create the first admin and expose the dashboard. A guided demo: [Getting started](getting-started.md).

## Prerequisites

- Kubernetes 1.34+ ([compatibility](../README.md#compatibility)), with rights to create CRDs and cluster roles.
- A default StorageClass ([Exporter storage](CONFIGURATION.md#exporter-storage)); managed clusters, kind, minikube and k3d have one.
- The [telark CLI](CLI.md#installing-the-cli), needed for the first admin with RBAC on.
- Helm 3+, only for Helm installs.

## 1. Install

```sh
brew install telark/tap/telark
# or, on Linux and macOS
curl -sSfL https://telark.io/install.sh | sh
```

Both ways create the release `telark` in namespace `telark`. The default install runs five pods (auth, discovery, exporter, ui, Valkey) with one built-in `admin` account and the [core CRDs](CRDS.md#kinds); RBAC (users, groups and roles), protection plans, Kyverno, metrics-server, Insights and the registry reader are opt-in ([features](CONFIGURATION.md#optional-features)).

### With Helm

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace
```

### With the telark CLI

```sh
telark install
```

`telark install --bootstrap-admin test@example.com` turns RBAC on with that email as the bootstrap admin.

It checks the cluster first, and the chart signature with [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) installed. `telark check --pre` runs the checks alone; `--dry-run` previews ([flags](CLI.md#telark-install)).

Argo CD and Flux need a few more values ([GitOps](CONFIGURATION.md#gitops-cluster-less-renders)).

### Your own settings

Both tools take the same values; put yours in one `values.yaml`:

```yaml
features:
  rbac:
    enabled: true
    adminEmail: test@example.com
  protectionPlans:
    enabled: true
```

Install with `telark install -f values.yaml` or `helm install … -f values.yaml`. Change settings with `telark upgrade -f values.yaml`, which keeps the values already set, or `helm upgrade … --version <installed version> -f values.yaml` with every value.

`telark upgrade` installs its own version unless given `--version`. The chart installs the CRDs and keeps them on uninstall; to manage them yourself, set `crds.enabled=false` and install the [CRD chart](../charts/telark-crds/README.md) first, with the same `features.rbac.enabled` and `features.protectionPlans.enabled` values: each feature needs its CRDs, and the CRD chart syncs before the app.

### A cluster that already runs Kyverno

`features.protectionPlans.enabled=true` also installs the bundled Kyverno v1.20.0. Where another Kyverno runs, set `kyverno.enabled=false` so plans enforce through yours: two overwrite each other's webhooks, so `telark install`, `helm install` and `helm upgrade` refuse the second one. `helm template` and Argo CD can't see the cluster and render it. With `false` and no Kyverno, plans run recording only: they record changes but block none. Yours must:

- be 1.18 or later and serve the `policies.kyverno.io` CRDs, or active plans read Degraded;
- keep `PolicyViolation` Events (default `omitEvents`), the source of admission decisions.

Only the bundled Kyverno records change authors ([Last-modified annotations](CONFIGURATION.md#last-modified-annotations)).

## 2. First admin

The default install has one account, `admin`, with a generated password. Read it, sign in, then change it in Settings > Profile ([Single admin](CONFIGURATION.md#single-admin)):

```sh
kubectl get secret -n telark telark-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
```

With [RBAC](CONFIGURATION.md#optional-features) on, the bootstrap admin is the `features.rbac.adminEmail` you installed with. Create its link from your own terminal, never CI:

```sh
telark auth enroll --email test@example.com
# prints https://<dashboard-host>/register#enroll=<token>&email=test%40example.com
```

1. Open it within 10 minutes in a private window: whoever opens it first gets the passkey. Replace a `<dashboard-url>` prefix with your address, such as `http://localhost:3000` ([port-forward](#port-forward)).
2. Register a passkey. It pins the account: later runs open a [recovery request](CONFIGURATION.md#recovery-requests) instead of a link.
3. Add a second passkey: Settings → Security → Passkeys, "Add on another device", confirmed with an existing passkey.
4. Give at least two regular users Admin, through Members and an [enrollment link](CONFIGURATION.md#enrollment-links).

Recovery and reset: [Bootstrap account](CONFIGURATION.md#bootstrap-account) with RBAC, [Single admin](CONFIGURATION.md#single-admin) without.

## 3. Verify

```sh
telark check
```

It checks CRDs, workloads, Kyverno and, for the features that are on, the bootstrap account and plans, and names fixes ([checks](CLI.md#telark-check)). First pulls take a few minutes.

## Access the dashboard

The dashboard (`ui`) listens on a ClusterIP Service, port 8080. The chart bundles no ingress or gateway controller.

Use a [port-forward](#port-forward) for trials, a [NodePort](#nodeport) or [LoadBalancer](#loadbalancer) with TLS in front for labs, and an [Ingress](#ingress) or [Gateway API](#gateway-api) route in production.

### Passkeys and HTTPS

- **HTTPS:** browsers allow WebAuthn only on `https://` with a trusted certificate, or `http://localhost`.
- **Host-bound:** with RBAC on, passkeys follow the relying party (by default the request host): register again per host or after changing `features.rbac.passkey.id`.
- **Pin it in production:** set `features.rbac.passkey.origin=https://<domain>`, and with RBAC on also `features.rbac.passkey.id=<domain>`. Ingress and Gateway require the origin in both modes and the id with RBAC; set them yourself for NodePort and LoadBalancer.
- **Cookie:** the session cookie is `Secure`: through a port-forward use `localhost`, not `127.0.0.1` (not in Safari). The origin also decides its `__Host-` prefix. Switching the origin between http and https signs everyone out.

### Port-forward

```sh
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
# open http://localhost:3000
```

### NodePort

```yaml
services:
  ui:
    serviceType: NodePort
    nodePort: 30080          # unset: allocated from 30000–32767
```

Open `http://<node-ip>:30080` and allow the port in the nodes' firewall.

### LoadBalancer

```yaml
services:
  ui:
    serviceType: LoadBalancer
```

`kubectl get svc -n telark telark-ui-service` shows the `EXTERNAL-IP`.

### Ingress

Needs an ingress controller, such as [ingress-nginx](https://kubernetes.github.io/ingress-nginx/).

```yaml
features:
  rbac:
    passkey:
      id: telark.example.com       # RBAC only
      origin: https://telark.example.com
ingress:
  enabled: true
  className: nginx
  host: telark.example.com
  tls:
    - secretName: telark-tls
      hosts: [telark.example.com]
```

Without `tls`, sessions travel in plain HTTP: omit it only when TLS ends before the controller. Server-sent event streams ping every 15 s: proxies must not buffer them (ingress-nginx is fine), or the bell falls back to polling.

#### TLS with cert-manager

The DNS name must already resolve to the controller.

```sh
helm upgrade --install cert-manager cert-manager --repo https://charts.jetstack.io \
  --namespace cert-manager --create-namespace --set crds.enabled=true
kubectl apply -f - <<'YAML'
apiVersion: cert-manager.io/v1
kind: ClusterIssuer
metadata:
  name: letsencrypt
spec:
  acme:
    server: https://acme-v02.api.letsencrypt.org/directory
    email: admin@example.com
    privateKeySecretRef:
      name: letsencrypt
    solvers:
      - http01:
          ingress:
            ingressClassName: nginx
YAML
```

Then add `ingress.annotations: {cert-manager.io/cluster-issuer: letsencrypt}`, and cert-manager fills `telark-tls`.

### Gateway API

The chart can attach an `HTTPRoute` v1 to your Gateway (Envoy Gateway, NGINX Gateway Fabric, Cilium, Istio; not ingress-nginx). Without the CRDs:

```sh
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.6.2/standard-install.yaml
```

With the same `features.rbac.passkey` values as the Ingress:

```yaml
gateway:
  enabled: true
  parentRefs:
    - name: <gateway>        # also namespace, sectionName
  hostnames: [telark.example.com]
```

Other keys: [VALUES.md](../charts/telark/VALUES.md).

## Uninstall

With Helm, clear the cleanup finalizers on users, groups and roles once auth stops (drop `groups.telark.io` from the list when RBAC was never on: that kind is not installed):

```sh
helm uninstall telark -n telark
kubectl wait --for=delete pod -n telark -l app.kubernetes.io/component=auth-service --timeout=120s
kubectl get users.telark.io,groups.telark.io,accessroles.telark.io -n telark -o name |
  xargs -r -P 16 -I{} kubectl patch -n telark {} --type merge -p '{"metadata":{"finalizers":null}}'
```

Or with the CLI, which removes the services, the bundled Kyverno with its webhooks and policies (its hooks run `app.image.kubectl`), and those finalizers ([CLI](CLI.md#telark-uninstall)):

```sh
telark uninstall
```

Data stays for a reinstall: CRDs and custom resources, the signing-key, [release-key](CONFIGURATION.md#release-keys), [audit-token](CONFIGURATION.md#releases), Valkey and OIDC Secrets, and the exporter, Valkey and Ollama volumes. With your own Kyverno, also delete the plan policies, which keep enforcing:

```sh
kubectl delete namespacedvalidatingpolicies.policies.kyverno.io -A -l telark.io/protection-plan
```

### Full teardown

After the uninstall, delete all data:

```sh
kubectl delete crd -l app.kubernetes.io/part-of=telark
kubectl delete namespace telark
```

Leftover cleanup finalizers hang these in `Terminating`. With the bundled Kyverno, its five legacy `kyverno.io` CRDs stay, owned by the release, and fail any other Kyverno install; after a `--no-hooks` uninstall its webhooks also keep intercepting writes. Without another Kyverno, delete both:

```sh
kubectl delete validatingwebhookconfigurations,mutatingwebhookconfigurations -l webhook.kyverno.io/managed-by=kyverno
kubectl delete crd clusterpolicies.kyverno.io policies.kyverno.io cleanuppolicies.kyverno.io clustercleanuppolicies.kyverno.io policyexceptions.kyverno.io
```

## Known limitations

- The API is `telark.io/v1alpha1` and may change before 1.0: pin the chart version.
- One cluster per install.
- The bundled Kyverno is tested only within the [compatibility](../README.md#compatibility) range.
