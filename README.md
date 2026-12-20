<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/telark-logo.svg">
    <img src="docs/assets/telark-logo-on-light.svg" alt="Telark" width="240">
  </picture>
</p>

<h3 align="center">Change freezes for Kubernetes</h3>

<p align="center">
  Kubernetes knows who can change production. It doesn't know when nobody should.<br>
  Telark records the changes you name, for the window you set, and with Kyverno blocks them at admission:<br>
  kubectl, Helm, CI, GitOps and AI agents all get the same answer. Self-hosted, in your cluster.
</p>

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

<p align="center">
  <a href="https://telark.io"><img src="https://www.telark.io/readme/hero.gif" alt="Telark gate: an approved change lands with its snapshot and insights, a blocked one is pushed back" width="840"></a>
</p>

## Why Telark

| Today | With Telark |
|---|---|
| A freeze is a chat message | A **protection plan** covers the changes you name (deletion, scaling, image, config, Secrets, storage) for your window, arming and disarming itself |
| "What changed?" costs an hour | Every change recorded field by field, deletions included, with a downloadable snapshot of what it replaced |
| Safeguards may be removed | Tampered policies flagged, a report per window |
| Incidents pieced together by hand | **Insights** names the affected workload and likely cause |
| All-or-nothing namespace access | Opt-in RBAC: roles per area with per-action rules ("may edit plans, not approve them") |

| Freezes with | Stop | Miss |
|---|---|---|
| Argo CD sync windows | Argo CD syncs | kubectl, Helm, CI |
| Flux suspend | One reconciliation, by hand | Everything else; no schedule |
| CI deploy freeze | That pipeline | Terminals, other pipelines |
| Your own Kyverno policy | Everything | Nothing, but you arm, disarm, guard and report on it yourself |

Telark adds schedule, approval, tamper check and report on top of Kyverno.

## How it works

1. **Discover.** Workloads are grouped into applications: protect `checkout`, not seventeen Deployments.
2. **Plan.** Pick changes from templates, the app or namespace, and the window. Add approval when it matters; Production plans always require it.
3. **Record or enforce.** Without Kyverno, plans run *recording only*: changes are recorded, not blocked. With Kyverno 1.18+ (bundled by `kyverno.enabled=true`, or yours), plans refuse them at admission, in audit mode first if you choose.
4. **Verify.** Telark checks the live cluster for its policies and reports what was blocked, audited or tampered with.

All from a dashboard, not policy YAML.

## AI agents

Give agents cluster access, not the final say: plans hold at the Kubernetes API even when an agent ignores its instructions. Record what an agent changes, by service account; with Kyverno, block it. [Guide](https://docs.telark.io/guides/ai-agents).

## Insights: decision support, not autopilot

When an application degrades, Insights writes one card per affected workload with the likely cause, evidence and triggering change, and reviews each application's setup. Deterministic rules decide findings; a small open-weight model only words them. Read-only, in your cluster, no API key, air-gap ready. Off by default: `telark insights enable` turns on the analyzer and its model runtime. [Concepts](docs/concepts.md#insights).

## Quick start

Needs Kubernetes 1.34+ and a default StorageClass. Install with Helm:

```sh
helm install telark oci://ghcr.io/telark/charts/telark -n telark --create-namespace \
  --set features.protectionPlans.enabled=true
```

Or with the `telark` CLI:

```sh
brew install telark/tap/telark   # or: curl -sSfL https://telark.io/install.sh | sh
telark install --set features.protectionPlans.enabled=true
```

The default install runs auth, discovery, exporter, the dashboard and Valkey with one built-in `admin` account. Protection plans, RBAC (users, groups and roles), Kyverno, metrics-server, Insights and the registry reader are opt-in ([Install](docs/INSTALL.md#1-install), [features](docs/CONFIGURATION.md#optional-features)). When pods run, read the `admin` password and open the dashboard:

```sh
kubectl get secret -n telark telark-initial-admin-secret -o jsonpath='{.data.password}' | base64 -d
kubectl port-forward -n telark svc/telark-ui-service 3000:8080
# open http://localhost:3000 and sign in as admin
```

For users, groups and roles, install with `telark install --bootstrap-admin <email>` or `features.rbac.enabled`.

[Getting started](docs/getting-started.md) covers a first plan.

## Documentation

[Getting started](docs/getting-started.md) · [Concepts](docs/concepts.md) · [Install](docs/INSTALL.md) · [Configure](docs/CONFIGURATION.md) · [Images](docs/IMAGES.md) · [Upgrade](docs/UPGRADE.md) · [telark CLI](docs/CLI.md) · [Chart values](charts/telark/VALUES.md) · [Custom resources](docs/CRDS.md) · [Architecture](docs/architecture.md) · [Security model](docs/security/README.md)

## Compatibility

Kubernetes 1.34 to 1.37 on EKS, GKE, AKS, OpenShift or bare metal. Helm enforces the chart's `kubeVersion` floor; CI validates the chart against every release in the range; newer releases install untested. Built-in APIs are GA only, except `metrics.k8s.io/v1beta1` (metrics-server). The optional bundled Kyverno is v1.20.0 (chart 3.10.0).

## Known limitations

- Early access: the API is `telark.io/v1alpha1` and may change before 1.0. Pin the chart version.
- Single cluster per install. [More](docs/INSTALL.md#known-limitations).

## Community

[Discussions](https://github.com/telark/telark/discussions) for questions, [Issues](https://github.com/telark/telark/issues) for bugs, [CONTRIBUTING.md](CONTRIBUTING.md) to contribute (dashboard in [`ui/`](ui/)), [SECURITY.md](SECURITY.md) for private vulnerability reports.

## License

[Apache 2.0](LICENSE.md). Third-party software in the images and chart keeps its license: [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
