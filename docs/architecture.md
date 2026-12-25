# Architecture

Telark groups workloads into applications, binds protection plans to them, decides at admission what may change, and records every change with a snapshot. [Concepts](concepts.md) explains the ideas, [Components and flows](architecture/README.md) the cross-service detail.

## System

```mermaid
flowchart LR
  UI(["ui"])

  subgraph services["Services"]
    AUTH(auth)
    DISC(discovery)
    EXP(exporter)
    ANL(analyzer)
    SCAN("scanner (optional)")
  end

  VK[("Valkey")]
  KYV(Kyverno)
  K8S[("Kubernetes API<br/>Telark CRDs")]
  PVC[("Snapshots and<br/>reports volume")]
  LLM{{"Ollama (optional)"}}

  UI --> AUTH & DISC & EXP & ANL
  AUTH & DISC & ANL --> EXP
  ANL -->|permissions| AUTH
  AUTH & DISC & EXP & ANL & SCAN <--> VK
  DISC -->|watch| K8S
  DISC -->|plan policies| KYV
  KYV -->|admit or refuse| K8S
  ANL -->|read| K8S
  ANL --> LLM
  EXP -->|CRDs| K8S
  EXP --> PVC
```

## Services

| Service | Language | Responsibility |
|---|---|---|
| [`exporter`](../services/exporter/README.md) | Go | Writes every Telark custom resource, and stores snapshots, reports and notifications |
| [`discovery`](../services/discovery/README.md) | Go | Groups workloads into applications, records changes, runs protection plans, delivers webhooks. Its registry reader reads image metadata |
| [`auth`](../services/auth/README.md) | Go | Passkey and Google sign-in, and cleanup of deleted users, groups and roles |
| [`analyzer`](../services/analyzer/README.md) | Python | Insights: rules decide each finding, and a local model rewords incident cards |
| [`scanner`](../services/discovery/cmd/scanner/README.md) | Go | Scans running images for vulnerabilities with Trivy, off by default |
| [`ui`](../ui/) | TypeScript | The dashboard |

Subcharts: `valkey`, `kyverno`, `metrics-server` and `ollama`, each off by default (`kyverno` comes with `features.protectionPlans.enabled`; with `kyverno.enabled=false`, Telark uses a Kyverno you already run).

## Data flow

1. `discovery` watches workloads, groups them and queues each change on Valkey. Its workers then store the `Application` through `exporter`.
2. An incident or recovery queues an analysis job. `analyzer`, when enabled, writes its findings to Valkey, and the UI reads them through `discovery`.
3. While a plan is [active](concepts.md#lifecycle), `discovery` deploys its Kyverno policies and checks them against the live cluster.
4. `auth` signs people in. Every service checks the caller's role and deny rules on each route ([security model](security/README.md#authorization)).

Custom resources, labels and finalizers use the fixed group `telark.io`. `app.name` only prefixes object names ([CRD reference](CRDS.md)).

More: [protection plans](architecture/protection-plans.md), [security model](security/README.md), [testing](testing/README.md), [analyzer internals](../services/analyzer/ARCHITECTURE.md), [SSO](../services/auth/OIDC.md).
