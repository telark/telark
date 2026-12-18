# How the analyzer works

Detection rules decide what is wrong with an application, and a small model inside the cluster only rewords the result. This page covers the pipeline and the rules a change must keep. Configuration, routes and failures: [README](README.md).

```mermaid
flowchart TB
  D[discovery] -->|1 incident or recovery| J[(insights:jobs)]
  U[Analyze button] -->|1 manual| J
  J -->|2 one job at a time| G[gather with 4 read-only tools]
  G -->|3| R[rules]
  R -->|4 save| DOC[(insight document)]
  R -->|5| N[narrate with Ollama]
  N -->|save wording| DOC
  N -->|6| S[setup review]
  S -->|save| DOC
  DOC -->|served by discovery| UI[Insights page]
```

## Step by step

1. **Job.** Discovery queues one per incident or recovery, the Analyze button a manual one. A job is skipped when it is older than 30 minutes, its application is already running or cooling down, or it is automatic while `autoAnalyze` is off. A skipped manual job records why.
2. **Gather.** The worker reads the settings, the application and its workloads. A job can arrive before the exporter holds the change behind it, so the worker re-reads until that generation shows. If it never does, the insight cites no change rather than an older one.
3. **Rules** pick at most one incident per workload and three per run.
4. **First save.** The cards show within a second or two.
5. **Narrate.** One model call rewords titles and summaries.
6. **Review** of the application's setup.

Each step reaches open browsers as a live event. A recovery job resolves the open cards without the model.

## Fast and deep runs

**Rules** (`analysis/rules.py`) take the first match: `oom`, `image_pull`, `crashloop`, `scheduling`, `probe_failure`, `resource_pressure`, `rollout_stuck`, `config_change_regression`, `other`.

- A workload with no ready replica is critical whatever the kind.
- A paused Deployment is no incident unless its pods show a symptom, because the shortfall is intended.
- Events of replaced pods, or from before a pod became Ready, are history. They raise no card and block no resolve.
- A container restarted less than 60 s ago hasn't recovered: a crash loop looks Ready between two back-offs.
- A card cites a change only from the 30 minutes before the incident, since a later one can't be the cause.

**Narration** may change only the wording. A rewrite is dropped when it loses a value the template states (workload, pod, image, exit code) or adds a number, name or symptom the facts don't hold. On any failure the template text stays.

**Deep mode** gives the model the tools in a capped loop, then asks for the insights under a JSON schema. The same code validates and merges them. It takes minutes on a small CPU.

Each run logs one line, with no namespace or name:

```text
run <runId> timings: gather=0.4s rules=0.001s narrate=5.2s total=5.7s narrated=True reason=
```

`reason` says why nothing was narrated: the runtime state, an exception class, `item_count`, or `unfaithful`.

## Tools

Both modes use the same four. A workload must belong to the application, and each result is cut to 2048 bytes.

| Tool | Reads |
|---|---|
| `get_app_overview` | the application, from the exporter |
| `get_change_history` | its change log, newest first |
| `get_workload_status` | one workload and its most restarted pods |
| `get_recent_events` | events of its workloads and pods |

## Messages

Each card carries a `kind`, a `reason` (`image_pull.not_found`) and a small `params` map. Titles and summaries come from templates in `core/constants.py`, and the UI renders the cause and the fix from `reason` and `params`. `params` never holds a secret value or the output of an exec probe. A liveness or startup probe that already restarted the container is a `crashloop`, not a `probe_failure`.

## Recommendations

Setup rules are grouped in families: `reliability`, `resources`, `scaling`, `security`, `images`, `config`, `networking`, `change_risk`, `protection` and `consistency`. Their cards share the incidents' document, one per workload and rule, capped at the 40 most severe. The model never touches them.

- **When.** After every run, and on a sweep that takes changed applications first and yields to queued jobs. Nothing runs while the analyzer is off.
- **Complete reads only.** Each rule names the reads it needs. When one fails, its rules neither create nor resolve a card, so an API error never looks like a fix. A workload that answers 404 is gone, and its cards resolve.
- **Borrowed data.** Usage and version-change rules read discovery's rollups and verdicts, vulnerability rules the scanner's summaries, all read-only. Stale data counts as a failed read. Two versions are compared only when both were matched against the same vulnerability database.
- **Production.** A workload counts as production when its namespace, or the environment of a plan covering it, matches `ANALYZER_PRODUCTION_PATTERN`. That raises some severities and enables the digest-pinning and protection rules.
- **Lifecycle.** A card opens, is `updated` when its facts change, and is `resolved` when a complete review no longer finds it, then kept 7 days. Past the cap it is removed, not resolved, since it is still true.

Each review and each sweep logs one line too:

```text
review review-1790000000000 gets=13 findings=4 secs=0.41 incomplete=U
sweep due=12 reviewed=12 removed=0
```

## Notes for developers

**Valkey keys.** Valkey is untrusted, so a job whose namespace or name isn't a DNS label is dropped.

| Key | Holds |
|---|---|
| `insights:jobs` (stream, group `analyzer`) | jobs |
| `analyzer:<namespace>:<name>` | the document, kept 7 days |
| `analyzer:index` (sorted set) | applications by last write, read by discovery |
| `analyzer:review` (hash) | each application's last review |
| `analyzer:inflight:*`, `analyzer:cooldown:*` | run leases and cooldowns |

- **Order of writes.** The index is written after the document and removed after it, so it never lists a document that isn't there yet.
- **Versions.** Every write raises the document's `version`, and the UI refetches on a newer one. A rebuilt document starts from the clock, so it never falls below what an open page holds.
- **Card identity.** The id hashes the application, the workload's kind and name, and its namespace, so `web` in two namespaces gets two cards.
- **The contract is Go's** (`internal/data/insights`, `internal/rest/endpoints/insights`). `core/constants.py` and `core/models.py` mirror its names.
- **Read-only by construction.** The Kubernetes client has only a `get` method, and the ClusterRole grants no write and no ConfigMap or Secret read ([privileges](../../docs/security/README.md#kubernetes-privileges)).
- **One replica.** Document writes share one in-process lock. More replicas would need a lock in Valkey.
