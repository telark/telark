<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/telark-logo.svg">
    <img src="docs/assets/telark-logo-on-light.svg" alt="Telark" width="240">
  </picture>
</p>

<h3 align="center">Change history and snapshots for Kubernetes applications, with opt-in change freezes</h3>

<p align="center">
  <a href="docs/getting-started.md"><b>Get started</b></a> ·
  <a href="docs/">Docs</a> ·
  <a href="https://telark.io">Website</a> ·
  <a href="https://github.com/telark/telark/discussions">Discussions</a>
</p>

<p align="center">
  <a href="https://github.com/telark/telark/actions/workflows/ci.yaml"><img src="https://github.com/telark/telark/actions/workflows/ci.yaml/badge.svg" alt="CI"></a>
  <a href="https://codecov.io/gh/telark/telark"><img src="https://codecov.io/gh/telark/telark/graph/badge.svg" alt="Coverage"></a>
  <a href="https://scorecard.dev/viewer/?uri=github.com/telark/telark"><img src="https://api.scorecard.dev/projects/github.com/telark/telark/badge" alt="OpenSSF Scorecard"></a>
  <a href="https://slsa.dev"><img src="https://slsa.dev/images/gh-badge-level3.svg" alt="SLSA 3"></a>
  <a href="https://github.com/telark/telark/releases"><img src="https://img.shields.io/github/v/release/telark/telark?sort=semver&color=2f6feb" alt="Release"></a>
  <a href="https://artifacthub.io/packages/search?repo=telark"><img src="https://img.shields.io/endpoint?url=https://artifacthub.io/badge/repository/telark" alt="Artifact Hub"></a>
  <img src="https://img.shields.io/badge/Kubernetes-%E2%89%A51.34-326ce5?logo=kubernetes&logoColor=white" alt="Kubernetes 1.34+"></p>

## What a default install does

With default values, Telark runs in your cluster and shows:

- **Applications.** Workloads are grouped into applications by their labels ([how](docs/concepts.md#applications)). `default` and system namespaces are skipped (editable in Settings).
- **Change history.** Which fields changed in workloads, their config, Secrets, Services, storage, networking and autoscalers. Created and deleted objects are recorded whole.
- **Snapshots.** The manifests as they were before each change, to view and download. You restore one yourself ([how](docs/restore-from-snapshot.md)).
- **Images.** The images your running pods use.
- **Dashboard.** One built-in `admin` account with a password.

Five pods: dashboard, auth, discovery, exporter, Valkey. Nothing is blocked; no change author is recorded. Discovery reads workloads, config, Secrets and networking cluster-wide, with no cluster-wide write access ([privileges](docs/security/README.md#kubernetes-privileges)).

## Install

Needs Kubernetes 1.34+, a default StorageClass, and rights to create CRDs and cluster roles. With Helm:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace
```

Or with the `telark` CLI ([Install](docs/INSTALL.md#1-install)):

```sh
brew install telark/tap/telark   # or: curl -sSfL https://telark.io/install.sh | sh
telark install
```

## First login

When the pods run, read the `admin` password and open the dashboard ([other ways](docs/INSTALL.md#access-the-dashboard)):

```sh
kubectl get secret -n telark telark-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
# open http://localhost:3000 and sign in as admin
```

## Opt-in features

| Feature | What it does | Value (default) | Needs | When it is on |
|---|---|---|---|---|
| Users, groups and roles | Accounts with roles scoped to parts of the cluster | `features.rbac.enabled` (`false`) and `features.rbac.adminEmail` | An email for the bootstrap account | `admin` is replaced by an enrolled admin ([First admin](docs/INSTALL.md#2-first-admin)). Passkeys, Google sign-in. Plans in the Production environment need a second person's approval |
| Protection plans | Time windows that audit or block the changes you choose | `features.protectionPlans.enabled` (`false`) | Nothing: the bundled Kyverno comes with it. A cluster that already runs Kyverno sets `kyverno.enabled=false` ([your own](docs/INSTALL.md#a-cluster-that-already-runs-kyverno)) | Plan screens, templates, a report per window, edited policies put back. Without Kyverno a plan audits and blocks nothing |
| Bundled Kyverno | Installs Kyverno in the release | `kyverno.enabled` (unset: follows `features.protectionPlans.enabled`) | No other Kyverno in the cluster | Plans audit and block. History names who made a change, except for Secrets and system namespaces |
| Insights | Explains degraded applications, read-only | `services.analyzer.enabled` (`false`) | Nothing: rules find the causes | Cards with the likely cause, evidence and triggering change |
| Insights model | A local model that words the findings by default, no API key | `ollama.enabled` (`false`) | CPU and memory ([Analyzer runtime](docs/CONFIGURATION.md#analyzer-runtime)) | `telark insights enable` turns on both |
| Registry metadata | Reads image details from registries | `services.registry.enabled` (`false`) | Outbound HTTPS | Registry details on the Images page |
| Vulnerability scanning | Scans running images with Trivy | `services.scanner.enabled` (`false`) | Disk for Trivy's database ([scanning](docs/IMAGES.md#image-vulnerability-scanning)) | Findings on the Images page |
| metrics-server | Serves the metrics API | `metrics-server.enabled` (`false`) | A cluster without `metrics.k8s.io` | Container CPU and memory, HPAs, Insights usage rules |
| Webhooks | Sends signed JSON events | `app.webhooks.targets` (`[]`) | An HTTPS receiver ([Webhooks](docs/CONFIGURATION.md#webhooks)) | Events for plan approvals and critical incidents |
| Ingress or Gateway | Exposes the dashboard on a host | `ingress.enabled`, `gateway.enabled` (`false`) | An ingress controller, or Gateway API v1 | The dashboard on your host |

Example with the main features on ([options](docs/CONFIGURATION.md#optional-features)):

```yaml
features:
  rbac: { enabled: true, adminEmail: test@example.com }
  protectionPlans: { enabled: true }
services:
  analyzer: { enabled: true }
ollama: { enabled: true }
```

## Limits

- API `telark.io/v1alpha1` may change before 1.0. One cluster per install.
- No rollback. Snapshots are kept for recent changes only. On the exporter volume they hold Secret values; the dashboard shows them redacted.
- Without RBAC, plans need no approval. Plan report counts are a floor: Kyverno events expire.
- Sign-in with an identity provider is Google only and needs RBAC. Telark sends no email.
- More: [Known limitations](docs/INSTALL.md#known-limitations).

## Documentation

[Getting started](docs/getting-started.md) · [Concepts](docs/concepts.md) · [Install](docs/INSTALL.md) · [Configure](docs/CONFIGURATION.md) · [Images](docs/IMAGES.md) · [Upgrade](docs/UPGRADE.md) · [telark CLI](docs/CLI.md) · [Chart values](charts/telark/VALUES.md) · [Custom resources](docs/CRDS.md) · [Architecture](docs/architecture.md) · [Security model](docs/security/README.md)

## Compatibility

Kubernetes 1.34 to 1.37: CI validates the chart against each, and newer releases install untested. The optional bundled Kyverno is v1.20.0 (chart 3.10.0).

## Community

[Discussions](https://github.com/telark/telark/discussions) for questions, [Issues](https://github.com/telark/telark/issues) for bugs, [CONTRIBUTING.md](CONTRIBUTING.md) to contribute, [SECURITY.md](SECURITY.md) for private vulnerability reports.

## License

[Apache 2.0](LICENSE.md). Third-party software in the images and chart keeps its license: [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
