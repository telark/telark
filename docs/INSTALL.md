# Install Telark

This guide installs Telark, creates the first admin and exposes the dashboard. For a guided first run with a demo application, follow [Getting started](getting-started.md).

- [Configure Telark](CONFIGURATION.md): storage, sizing, the analyzer, webhooks, network and security settings.
- [Image inventory and scanning](IMAGES.md): registry metadata, vulnerability scanning and version comparison.
- [Upgrade Telark](UPGRADE.md): the procedure and the notes of each version.

## Prerequisites

- Kubernetes 1.34 or newer ([compatibility](../README.md#compatibility)), and a kubeconfig that may create everything the chart installs, CRDs and cluster roles included.
- A default StorageClass for the exporter's claim ([Exporter storage](CONFIGURATION.md#exporter-storage)). Managed clusters, kind, minikube and k3d have one.
- The [telark CLI](CLI.md#installing-the-cli). The first admin needs it, whichever way you install.
- Helm 3 or newer, only to install with Helm.

## 1. Install

Install the CLI on your machine with Homebrew or the install script ([other ways and signature checks](CLI.md#installing-the-cli)):

```sh
brew install telark/tap/telark
# or, on Linux and macOS without Homebrew
curl -sSfL https://telark.io/install.sh | sh
```

Then install Telark one of the two ways below. Both create the same Helm release, `telark`, in the namespace `telark`, so you can use either tool on it later. Replace `test@example.com` with your own email: the chart ships no admin and requires one.

### With the telark CLI (recommended)

```sh
telark install --bootstrap-admin test@example.com
```

It first checks the cluster (version, permissions, StorageClass, another Kyverno, an earlier install, node capacity) and stops before it changes anything when a check fails. It also checks the chart's signature when [cosign](https://docs.sigstore.dev/cosign/system_config/installation/) is installed. `telark check --pre` runs the cluster checks alone, and `--dry-run` shows what the install would create ([all flags](CLI.md#telark-install)).

### With Helm

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set app.auth.bootstrap.admin=test@example.com
```

Argo CD and Flux need a few more values: see [GitOps](CONFIGURATION.md#gitops-cluster-less-renders).

### Your own settings

Both tools take the same chart values, with `--set` or a file. The rest of this guide shows each setting as YAML: put what you need in one `values.yaml`.

```yaml
app:
  auth:
    bootstrap:
      admin: test@example.com
```

| | First install | Change a setting later |
|---|---|---|
| CLI | `telark install -f values.yaml` | `telark upgrade -f values.yaml`, which keeps the values already set |
| Helm | `helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace -f values.yaml` | `helm upgrade telark oci://ghcr.io/telark/charts/telark --version <installed version> -n telark -f values.yaml`, with every value each time |

`telark upgrade` installs the chart of the CLI's own version. To change a setting without changing the version, use the CLI of the release you run, or add `--version`.

The chart installs the CRDs too, and keeps them on uninstall. To manage them yourself, set `crds.enabled=false` and install the [CRD chart](../charts/telark-crds/README.md) first.

### A cluster that already runs Kyverno

Turn the bundled one off, and Telark uses yours:

```sh
telark install --bootstrap-admin test@example.com --set kyverno.enabled=false
```

With Helm, add `--set kyverno.enabled=false`. Telark is tested with Kyverno v1.20.0, the version the chart bundles. Yours must:

- be 1.18 or later and serve the `policies.kyverno.io` CRDs. Plan policies are `NamespacedValidatingPolicy` objects: without those CRDs every active plan reads Degraded, and discovery logs why.
- keep its `PolicyViolation` Events, as its default `omitEvents` does. A plan's admission decisions come from them.

Change history then names no author, because the chart installs the policy that records authors only with the bundled Kyverno. Before you move your Kyverno to 1.20, upgrade Telark to 0.2.0 or later.

## 2. First admin

Telark has exactly one bootstrap admin: the email you installed with. It holds the built-in Admin role and is the only account that can turn on Google SSO or self-registration. Create its sign-in link from your own terminal, not from CI or a recorded session:

```sh
telark auth enroll --email test@example.com
# prints https://<dashboard-host>/register#enroll=<token>&email=test%40example.com
```

1. Open the link within 10 minutes, in your own browser and in a private window: whoever opens it first gets the passkey. If it starts with `<dashboard-url>`, replace that with the address you open the dashboard at, such as `http://localhost:3000` with a [port-forward](#port-forward).
2. Register a passkey. It pins the account: from then on `telark auth enroll` opens a [recovery request](CONFIGURATION.md#recovery-requests) instead of printing a link. Until a passkey is stored, running the command again replaces the link.
3. Add a second passkey on another device, so a lost device doesn't lock you out: Settings → Security → Passkeys, "Add on another device". The dashboard then asks for a passkey the account already has ("Confirm with a passkey you already have"), and canceling saves nothing.
4. Give at least two regular users the Admin role, directly or through a group, so the platform never depends on one person. Create them on the Members page and send each an [enrollment link](CONFIGURATION.md#enrollment-links).

How the account is protected, recovered and reset: [Bootstrap account](CONFIGURATION.md#bootstrap-account). Other ways to sign up: [Self-registration and SSO](CONFIGURATION.md#self-registration-and-sso).

## 3. Verify

```sh
telark check
```

It checks the CRDs, the workloads, Kyverno, the bootstrap account and the plans, and names what to fix ([each check](CLI.md#telark-check)). The first start pulls several images, so allow a few minutes. With kubectl alone: `kubectl get pods -n telark -l app.kubernetes.io/instance=telark`.

## Access the dashboard

The dashboard (the `ui` service) runs behind a ClusterIP Service on port 8080, reachable only inside the cluster. The chart bundles no ingress or gateway controller; it uses the one your cluster already runs.

| Method | Use it for | Needs |
|---|---|---|
| [Port-forward](#port-forward) (default) | Trying Telark, development | Nothing |
| [NodePort](#nodeport) | Lab clusters | Firewall access to a node port, TLS in front |
| [LoadBalancer](#loadbalancer) | Cloud clusters without an ingress controller | A cloud load balancer or MetalLB, TLS in front |
| [Ingress](#ingress) | Production | An ingress controller |
| [Gateway API](#gateway-api) | Production on Gateway API | A Gateway and a controller that implements `HTTPRoute` v1 |

### Passkeys and HTTPS

- **Passkeys need HTTPS.** Browsers enable WebAuthn only on `https://` or `http://localhost`, so port-forward works without TLS. On a NodePort, LoadBalancer or Ingress host, the dashboard shows a warning and passkey sign-in and registration stay disabled until the host serves a certificate the browser trusts. NodePort and LoadBalancer expose the plain-HTTP `ui` service, so terminate TLS in front of them; the Ingress can get a certificate from [cert-manager](#tls-with-cert-manager).
- **Passkeys are bound to a host.** By default the WebAuthn relying party follows the request host, so a passkey registered on `localhost:3000` is not accepted on the NodePort or Ingress hostname; register again there. Changing `app.auth.passkey.id` later means registering every passkey again.
- **Pin the relying party in production.** Set `app.auth.passkey.id=<domain>` and `app.auth.passkey.origin=https://<domain>` so it never follows client-supplied `Host` or `Origin` headers. With `ingress.enabled` or `gateway.enabled` the chart refuses to render until both are set; pin them yourself for NodePort and LoadBalancer.
- **The session is a `Secure` cookie**, so the dashboard needs `https://`, or `http://localhost` in Chrome, Edge or Firefox (Safari drops such cookies on `localhost`). Open a port-forwarded dashboard at `localhost`, not `127.0.0.1`. Every server on `localhost`, on any port, receives the cookie while you are signed in through a port-forward. Changing `app.auth.passkey.origin` between http and https later signs everyone out once.
- **Signing in on a second host.** While signed in, open Settings → Security → Passkeys, choose "Add on another device", and open the one-time link it shows (valid for 10 minutes) on the other host.

### Port-forward

Maps local port 3000 to the service's 8080:

```sh
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
# open http://localhost:3000
```

### NodePort

Opens the same port on every node, `http://<any-node-ip>:30080` here:

```yaml
services:
  ui:
    serviceType: NodePort
    nodePort: 30080
```

Leave `nodePort` unset and Kubernetes allocates one from 30000–32767 (`kubectl get svc -n telark telark-ui-service`). Allow the port inbound in the nodes' firewall or cloud security group.

### LoadBalancer

Needs a cloud load balancer (EKS, GKE, AKS) or MetalLB on bare metal. `kubectl get svc -n telark telark-ui-service` then shows the `EXTERNAL-IP`:

```yaml
services:
  ui:
    serviceType: LoadBalancer
```

### Ingress

Needs an ingress controller. If you have none, install ingress-nginx:

```sh
helm upgrade --install ingress-nginx ingress-nginx \
  --repo https://kubernetes.github.io/ingress-nginx \
  --namespace ingress-nginx --create-namespace
```

Then enable the chart's Ingress for your hostname:

```yaml
app:
  auth:
    passkey:
      id: telark.example.com
      origin: https://telark.example.com
ingress:
  enabled: true
  className: nginx
  host: telark.example.com
  tls:
    - secretName: telark-tls          # a TLS Secret in Telark's namespace
      hosts: [telark.example.com]
```

Without `ingress.tls` the Ingress serves plain HTTP, session tokens included, and the install notes print a warning: leave it out only when TLS ends in front of the controller.

The notification bell and the insights pages hold server-sent event streams (`text/event-stream`) open. A controller or load balancer in front must not buffer them and must allow more than 15 s of idle time, since the services ping every 15 s. ingress-nginx honors the `X-Accel-Buffering: no` header the services send, and its default 60 s read timeout is enough. Behind a proxy that buffers, the bell falls back to polling every 30 s.

#### TLS with cert-manager

cert-manager can request and renew the certificate from Let's Encrypt. The DNS name must already resolve to the ingress controller (`kubectl get svc -n ingress-nginx ingress-nginx-controller` shows its `EXTERNAL-IP`), or the challenge cannot pass. A self-signed certificate is not enough: Chrome also disables WebAuthn on pages with certificate errors.

1. Install cert-manager:

   ```sh
   helm upgrade --install cert-manager cert-manager \
     --repo https://charts.jetstack.io \
     --namespace cert-manager --create-namespace \
     --set crds.enabled=true
   ```

2. Create an issuer. Replace `admin@example.com` with the address Let's Encrypt should notify about expiring certificates:

   ```yaml
   # issuer.yaml, applied with: kubectl apply -f issuer.yaml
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
   ```

3. Add the annotation to the Ingress values above, and cert-manager fills the Secret `telark-tls`:

   ```yaml
   ingress:
     annotations:
       cert-manager.io/cluster-issuer: letsencrypt
   ```

### Gateway API

Instead of an Ingress, the chart can render an `HTTPRoute` (`gateway.networking.k8s.io/v1`) attached to a Gateway you already run. It needs Gateway API v1.0+ CRDs and a controller that implements `HTTPRoute` v1: Envoy Gateway, NGINX Gateway Fabric, Cilium or Istio. ingress-nginx does **not** implement Gateway API.

Install the CRDs (standard channel) if the cluster has none:

```sh
kubectl apply -f https://github.com/kubernetes-sigs/gateway-api/releases/download/v1.6.2/standard-install.yaml
```

Then attach the route to your Gateway:

```yaml
app:
  auth:
    passkey:
      id: telark.example.com
      origin: https://telark.example.com
gateway:
  enabled: true
  parentRefs:
    - name: <gateway>                 # also takes namespace and sectionName
  hostnames: [telark.example.com]
```

The other keys of both, such as annotations and the route path, are in the [chart README](../charts/telark/README.md#values-reference).

## Uninstall

Let in-progress rollbacks finish.

```sh
telark uninstall
```

This removes every Telark service and the bundled policy engine with its webhooks and plan policies, then the cleanup finalizers on users, groups and roles, so nothing hangs when you delete the CRDs or the namespace later ([CLI](CLI.md#telark-uninstall)). The policy engine's pre-delete hooks run `app.image.kubectl`, so air-gapped clusters must mirror it.

With Helm alone, clear the finalizers yourself once the release is gone. auth restores them while it runs, so wait for its pods first:

```sh
helm uninstall telark -n telark
kubectl wait --for=delete pod -n telark -l app.kubernetes.io/component=auth-service --timeout=120s
kubectl get users.telark.io,groups.telark.io,accessroles.telark.io -n telark -o name |
  xargs -r -P 16 -I{} kubectl patch -n telark {} --type merge -p '{"metadata":{"finalizers":null}}'
```

Your data stays: the CRDs and custom resources (users, roles, plans and the rest), the signing-key, Valkey and OIDC Secrets (and the service-token Secret of a release that started before 0.3.0), the exporter's volume (snapshots and reports), the Valkey volume, and the Ollama model volume. A reinstall picks up where you left off.

With an external policy engine (`kyverno.enabled=false`), also remove the plan policies, which would otherwise keep enforcing:

```sh
kubectl delete namespacedvalidatingpolicies.policies.kyverno.io -A -l telark.io/protection-plan
```

### Full teardown

To also delete all Telark data, run after the uninstall (about 15 seconds). The uninstall removes Telark's admission policies, and until then `telark-bootstrap-anchor` refuses a delete of the `TelarkConfig` from anyone but the exporter:

```sh
kubectl delete crd -l app.kubernetes.io/part-of=telark
kubectl delete namespace telark
```

`telark uninstall`, or the kubectl command above, already cleared the cleanup finalizers on users, groups and roles; a reinstall that keeps the data restores them within a minute. While they are still there, these deletions hang in `Terminating` until you clear them. If a `helm uninstall` ran with `--no-hooks`, the bundled policy engine's webhooks stay behind and keep intercepting API writes; delete them:

```sh
kubectl delete validatingwebhookconfigurations,mutatingwebhookconfigurations -l webhook.kyverno.io/managed-by=kyverno
```

The bundled policy engine keeps its five legacy `kyverno.io` CRDs on uninstall (`helm.sh/resource-policy: keep`), still owned by the `telark` release. A reinstall with the same release name and namespace adopts them, but any other Helm release that installs Kyverno (Telark under another name or namespace, or a Kyverno of your own) fails with `cannot be imported into the current release` while they remain. With no other Kyverno in the cluster, delete them too:

```sh
kubectl delete crd clusterpolicies.kyverno.io policies.kyverno.io cleanuppolicies.kyverno.io clustercleanuppolicies.kyverno.io policyexceptions.kyverno.io
```

## Known limitations

- The API is `telark.io/v1alpha1` and may change before 1.0. Pin the chart version.
- Single cluster per install.
- By default the chart bundles Kyverno, Valkey and metrics-server, and Ollama on request (`ollama.enabled=true`). Turn the bundled Kyverno off to use one you already run ([Install](#1-install)), and the bundled metrics-server with `metrics-server.enabled=false`.
- On a Kubernetes release newer than the range in the [compatibility table](../README.md#compatibility), the bundled Kyverno runs outside its tested range.
