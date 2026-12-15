# Architecture

Telark is a protection gate for Kubernetes applications. It discovers applications, binds protection plans (policy templates, a scope and a time window) to them, decides at admission what may change them, verifies the result against the live cluster, and records every change with rollback. This page is the one-page overview: [Concepts](concepts.md) explains the product ideas and [Components and flows](architecture/README.md) has the cross-service detail.

## System

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif","fontSize":"13px","lineColor":"#94a3b8","primaryColor":"#eef2ff","primaryBorderColor":"#6366f1","primaryTextColor":"#312e81","edgeLabelBackground":"#ffffff","clusterBkg":"#f8fafc","clusterBorder":"#e2e8f0"},"flowchart":{"curve":"basis","htmlLabels":true,"nodeSpacing":48,"rankSpacing":64,"padding":12}}}%%
flowchart LR
  UI(["ui / operator"])

  subgraph services["Services"]
    AUTH(auth)
    DISC(discovery)
    EXP(exporter)
    ANL(analyzer)
    NTF(notifier)
    SCAN("scanner (optional)")
  end

  subgraph infra["Infrastructure"]
    REDIS[("Valkey")]
    NATS[("NATS JetStream")]
    KYV(kyverno admission)
  end

  subgraph cluster["Cluster"]
    K8S[("Kubernetes API<br/>Telark CRDs")]
    PVC[("Snapshots PVC")]
    RPVC[("Reports PVC")]
  end

  LLM{{"Ollama<br/>local model (optional)"}}

  UI -->|login| AUTH
  UI -->|REST API| DISC
  UI -->|insights SSE| ANL
  UI -->|REST API| EXP

  AUTH -->|CRDs| EXP
  AUTH --> REDIS

  DISC -->|watch| K8S
  DISC -->|read + store| EXP
  DISC -->|publish| NATS --> NTF -->|persist CR| EXP
  DISC -->|XADD insights:jobs| REDIS
  DISC <-->|coordinate| REDIS
  DISC -->|plans| KYV
  KYV -->|admit / reject| K8S

  ANL -->|jobs · insights| REDIS
  ANL -->|TelarkConfig| EXP
  ANL -->|permissions| AUTH
  ANL --> LLM
  ANL -->|GET workloads · events| K8S

  SCAN -->|images:scan · findings| REDIS
  DISC -->|pull tokens| SCAN

  EXP -->|CRDs| K8S
  EXP -->|snapshots| PVC
  EXP -->|reports| RPVC

  classDef svc fill:#eef2ff,stroke:#6366f1,stroke-width:1.5px,color:#312e81;
  classDef infra fill:#ecfdf5,stroke:#10b981,stroke-width:1.5px,color:#065f46;
  classDef store fill:#fff7ed,stroke:#f59e0b,stroke-width:1.5px,color:#92400e;
  classDef peer fill:#f1f5f9,stroke:#94a3b8,stroke-width:1.5px,color:#334155;
  classDef ext fill:#faf5ff,stroke:#a855f7,stroke-width:1.5px,color:#6b21a8;
  class AUTH,DISC,EXP,ANL,NTF,SCAN svc;
  class NATS,KYV infra;
  class REDIS,K8S,PVC,RPVC store;
  class UI peer;
  class LLM ext;
```

Each service's own README carries a focused diagram of its internals: [auth](../services/auth/README.md) · [discovery](../services/discovery/README.md) · [exporter](../services/exporter/README.md) · [analyzer](../services/analyzer/README.md) · [notifier](../services/notifier/README.md) · [scanner](../services/scanner/README.md).

## Services

| Service | Language | Responsibility |
|---|---|---|
| `exporter` | Go | Owns the CRDs and storage; seeds built-in resources; stores workload snapshots and plan reports on its volumes. The only stateful service. |
| `discovery` | Go | Groups workloads into applications; runs the leader-elected reconcile loop; drives protection-plan lifecycle, approvals and reports. |
| `analyzer` | Python / FastAPI | Insights: explains incidents and reviews each app's setup with deterministic rules over read-only cluster reads; a local model rewrites incident wording; writes findings to Valkey and streams updates to the UI (SSE). |
| `auth` | Go | Passkey (WebAuthn) + Google OIDC login; session and role reconciliation. |
| `notifier` | Go | Consumes discovery's application events from NATS and upserts the `Application` CRs through `exporter`. Also delivers signed webhooks to the targets in `app.webhooks`. |
| `scanner` | Go | Optional, off by default: scans the images that run for known vulnerabilities with Trivy, keeps their SBOMs and matches them again when the database changes. |
| `ui` | React / TypeScript | Dashboard SPA in [`ui/`](../ui/); the chart references its image. |

## Shared infrastructure (subcharts)

`valkey` (coordination, queues, dedup), `nats` (messaging), `kyverno` (admission policy engine, on by default; `kyverno.enabled=false` uses one you already run), `metrics-server` (HPAs / `kubectl top`), `vpa` (optional, `vpa.enabled`), `ollama` (the analyzer's model runtime, off by default; `ollama.enabled=true` installs it).

## Data flow (high level)

1. `discovery` watches workloads, groups them into applications and publishes each change as `telark.applications.update` on NATS; `notifier` upserts the `Application` through `exporter`, which writes every Telark custom resource.
2. When a change is an incident or a recovery, `discovery` appends an analysis job to the Valkey stream `insights:jobs`.
3. `analyzer` (when enabled) consumes the job, reads the app with read-only tools, applies its detection rules and has the local model reword the cards, writes the findings to Valkey and streams updates to the UI; the UI reads the insights through `discovery`.
4. `discovery` runs the protection-plan [lifecycle](concepts.md#lifecycle): while a plan is active, it deploys admission policies for the scope minus its exclusions and verifies their health against the live cluster. It renders plan reports and `exporter` stores them on the reports volume.
5. `auth` authenticates operators (passkey/OIDC) and reconciles role custom resources. Each route is gated by the caller's role on its scope and deny rules ([security model](security/README.md#authorization)).

## Identity

Every Telark CRD is in the constant API group `telark.io` (version `v1alpha1`), and labels, annotations and finalizers use the `telark.io/` domain; `app.name` only prefixes object names. See the [CRD reference](CRDS.md).

## Deeper references

- [Components and flows](architecture/README.md): call graph, Valkey and NATS usage, startup, flows
- [Protection plans](architecture/protection-plans.md): lifecycle, policies, violations, reports
- [Security model](security/README.md): authentication, authorization, RBAC, invariants
- [Testing and validation](testing/README.md)
- [Analyzer architecture](../services/analyzer/ARCHITECTURE.md)
- [OIDC / SSO architecture](../services/auth/OIDC.md)
