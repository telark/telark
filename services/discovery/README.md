# discovery service

The discovery service watches the cluster, groups workloads into applications, records each
change and a snapshot of the manifests, and runs rollbacks. It also drives the protection-plan lifecycle: approvals, the
Kyverno policies, health checks, violations and reports. Replicas share the work over Valkey.

Discovery never creates or edits the `Application` CR (`applications.telark.io`) itself: it
publishes to NATS and lets [notifier](../notifier) persist through [exporter](../exporter). The one
exception is the rollback controller, which patches the `applications/status` subresource directly.

## Architecture

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif","fontSize":"13px","lineColor":"#94a3b8","primaryColor":"#eef2ff","primaryBorderColor":"#6366f1","primaryTextColor":"#312e81","edgeLabelBackground":"#ffffff","clusterBkg":"#f8fafc","clusterBorder":"#e2e8f0"},"flowchart":{"curve":"basis","htmlLabels":true,"nodeSpacing":46,"rankSpacing":64,"padding":12}}}%%
flowchart LR
  K8S[("Kubernetes API")]

  subgraph discovery["discovery"]
    INF(informers) --> DER("derive apps<br/>group by labels")
    DER --> DIFF(diff + classify)
    DIFF --> SNAP(snapshot)
    DIFF --> PUB(publisher)
    PLN(protection-plan controller)
    COORD("leader election<br/>claim stream · locks")
  end

  EXP(exporter)
  NATS[("NATS JetStream")]
  NTF(notifier)
  REDIS[("Valkey")]

  K8S -->|watch| INF
  DIFF -->|stored app| EXP
  SNAP -->|manifests| EXP
  PUB -->|publish| NATS --> NTF -->|persist CR| EXP
  COORD <--> REDIS
  PUB -->|XADD insights:jobs| REDIS
  PLN -->|admission policy| K8S

  classDef svc fill:#eef2ff,stroke:#6366f1,stroke-width:1.5px,color:#312e81;
  classDef infra fill:#ecfdf5,stroke:#10b981,stroke-width:1.5px,color:#065f46;
  classDef peer fill:#f1f5f9,stroke:#94a3b8,stroke-width:1.5px,color:#334155;
  classDef store fill:#fff7ed,stroke:#f59e0b,stroke-width:1.5px,color:#92400e;
  class INF,DER,DIFF,SNAP,PUB,PLN,COORD svc;
  class NATS infra;
  class EXP,NTF peer;
  class K8S,REDIS store;
```

## Responsibilities

- **Discover:** watch workloads via `kcore` informers and group them into applications by label
  derivation. The grouping label value names the Application CR, so it is lowercased with `_` as
  `-`; a value that still is not a DNS-1123 subdomain is skipped and logged once. CronJob and Job
  pod specs feed images, ports, env keys and config/secret refs like the other workload kinds. The
  release namespace (Telark's own services, redis, nats, ollama, the policy engine and
  metrics-server) is added to the excluded namespaces unless `SELF_MONITORING_ENABLED=true` (chart
  `app.selfMonitoring.enabled`, default `false`); while it is hidden, auto-cleanup (when enabled)
  purges its stored Application CRs. Plans can never target it either way.
- **Diff & classify:** compare the live app to the last stored spec (from exporter) and pick one
  change class ([How change detection works](#how-change-detection-works)). An entry's
  `detectedAt`/`changedBy` come from the `telark.io/last-modified-*` annotations only when the
  informer flush saw the annotation change with the write; a `/scale` write (annotation unchanged),
  a health-only change (a readiness move is nobody's write) and a tick-recorded change carry the
  detection time and no author. Manifest-level change text names the object as
  `namespace/Kind/name`, so a multi-namespace app's changes are told apart.
- **Snapshot:** on each material change, read and sanitize the workload manifests and store them
  through exporter as the audit trail and rollback targets; each entry carries the class and severity
  of the change it precedes.
  - The pre-image comes from the informer's old object. A health-only change (readiness moved,
    manifests unchanged) snapshots the live manifests, so a recovery is never left unrecorded.
  - An app already down when first seen gets a generation-1 incident entry (health → down) with its
    baseline, so it is analyzed and its recovery is recorded; degraded-at-birth is not.
  - Events that land while a flush is dropped (no inputs, or no stored app yet), or after a
    no-inputs drop (every workload deleted), keep their own flush and inherit its pre-images, so a
    delete and recreate is recorded as one change. The drop's pre-images wait in Valkey
    (`coalesce:held:<app>`, 5 min) past the coalescing window and across a leader change; an app
    reset or force sync clears them.
  - Any other change the tick sees without a pre-image (a resource that joined while discovery was
    down) waits two ticks for the informer flush and is then recorded against the live state, so the
    CR never stays stale.
- **Publish:** emit `telark.applications.update` to NATS; notifier persists the CR via exporter.
  An application reset deletes the CR through exporter and clears the app's Valkey state (a
  re-discovered app also starts from a clean state). `POST applications/{name}/reset` and `POST applications/{name}/sync` answer 404 for an
  application the store does not hold. A non-leader replica forwards a reset to the leader only after
  the Kubernetes API confirms the address advertised in Valkey is the leader pod's IP and that pod
  carries its own component label. The forward carries this replica's own ServiceAccount token and the verified
  `X-User-ID`, never the caller's headers, and only the status, `Content-Type` and body come back.
- **Trigger:** on an authored incident/recovery change-log entry, XADD a job to `insights:jobs`
  (best effort, off the publish path, once the exporter serves that generation, at most 5 s later).
- **Insights:** the windowed per-app read (`GET insights/applications?apps=`, at most 100 keys, 400
  above) skips apps whose document namespace is excluded and drops cards whose workload namespace
  (`params.namespace`, else the document's) is excluded, keeping the stored `version`. The
  cluster-wide list (`GET insights`) comes from a per-replica row index fed from the
  `analyzer:index` ZSET, with no Valkey on the request path ([API](#api)).
- **Protect:** drive the protection-plan lifecycle
  (`pending_approval → scheduled → active → terminated`). While active, deploy admission policies for the plan's scope (one policy per
  template and namespace, so an application spanning several namespaces is covered in each) and
  verify their health against live cluster state. A plan that requires approval waits in
  `pending_approval`, with nothing deployed, until an approver decides.
  - Validation rejects a window that has already ended, targets in the release namespace or in
    TelarkConfig `excludedNamespaces` (the policy engine skips them), a template listed twice and
    unknown template params; repeated targets are deduplicated.
  - Input limits, in characters (not bytes), checked before any write on create, edit and duplicate
    and refused with a 400 that names the field: `name` 1–64 of letters, digits, space, `_` and `-`;
    `description` at most 512 (newlines allowed); at most 50 `participantRefs`, each an existing
    user (an edit looks up only the ones it adds, and a duplicate drops the ones deleted since); at most 200 `scope.namespaces` or
    `scope.applicationRefs`; list params (`imagePatterns`, `tags`) at most 50 entries of 1–256. Name,
    description and list params are stored trimmed, and control or invisible characters are refused
    (`internal/data/text`; limits in `internal/constants/inputs.go`).
  - Plan names are unique (case- and whitespace-insensitive): a taken name is a 409 on create,
    duplicate and rename, and a per-name lock (`lock:plan-name:<name>`) makes parallel creates or
    renames of one name yield one winner and a 409 for the rest.
  - Every phase is editable. An edit that moves the window recomputes the phase: a scheduled plan
    made permanent or whose start has passed deploys at once; an active plan given a future start
    withdraws its policies, gets an end report for the run it closes, and waits for the controller.
    A rename re-renders the live policies, and an edit of a canceled or terminated plan is stored and
    takes effect on reactivation.
  - A repeating plan (`timeMode: repeating`, `repeat`: weekdays, `HH:MM` start and end, an IANA
    zone) has a window on each listed weekday, on that zone's wall clock: a time a daylight-saving
    gap skips takes the offset before the gap, a repeated time is its first occurrence, and a window
    the gap leaves with no length does not run that day. Each
    window activates the plan and closes it again (`active → scheduled`, checkpoint, cleanup, one
    `window` report); time never terminates it, and `status.window` holds the open or next window.
    A scheduled time-range plan whose whole window passed before any controller pass saw it is
    terminated without activating.
  - The scope is validated before the cluster is touched (an empty target list, or namespaces on an
    applications plan, is a 400). Withdrawn policies are deleted only after the exporter patch lands,
    and a refused patch restores a switched mode.
  - An edit requires only the applications it adds (in any phase) and, when it activates a scheduled
    plan, every target. So a plan that references a vanished application stays editable, removing
    that application withdraws its policies, and a duplicate leaves the vanished ones out (400 only
    when none remain). The health repair, violations and reports skip a vanished application of an
    app-scope plan rather than failing every tick.
  - Rules exempt the engine's own `Policy`, `PolicyReport` and `EphemeralReport` writes; audit-mode
    messages read "would be blocked".
  - Every rendered policy carries a `telark.io/render-hash` annotation. The health pass compares it,
    and the live `spec.rules`, with a fresh render and redeploys a policy whose content differs
    (fields the policy engine defaults are not a difference), so an upgrade of the renderer
    re-renders active plans on the next tick without a cancel and reactivate.
- **Rollback:** replace the app's objects with a chosen snapshot under explicit intent, with
  controller-driven status ([Rollback](#rollback)).
- **Report:** render protection plan reports (HTML, Markdown, JSON, CSV) and store them through
  exporter. A final report is captured asynchronously right after a plan ends (after the terminal
  patch removes its policies and records its phase; an edit that parks an active plan ends its run
  the same way), bounded at 10 s and serialized. An edit that withdraws policies checkpoints the
  ledger first, so their denials stay in the run's report. A checkpoint loop
  (`PROTECTION_PLAN_REPORT_CHECKPOINT_SEC`) merges live violation Events into the plan's ledger
  before the 1 h Event retention drops them, on its own rate-limited K8s client that reuses
  `DISCOVERY_ROLLBACK_K8S_CLIENT_QPS` / `_BURST`. On-demand reports merge the ledger with what the
  cluster still holds, then render.

## How change detection works

Discovery compares the stored application to a freshly derived one: images, replica
counts, health transitions, CPU/memory requests and limits, ports, env-var keys, chart
version, resource membership, and counts. Overlapping signals collapse into one
`changeClass` by priority.

| Class | Trigger |
|---|---|
| `topology` | Resource membership changed (objects added/removed) |
| `deployment` | Container image reference changed |
| `scaling` | Replica count changed |
| `resources` | CPU/memory requests or limits changed |
| `config` | Env-var keys or ports changed |
| `incident` | Health degraded or down |
| `recovery` | Health restored after an incident |
| `rollback` | A snapshot was applied to the cluster |
| `drift` | Multiple categories in one detection window |

## Distributed coordination

Valkey coordinates the replicas; it never carries application payloads (that is REST +
NATS). One leader enqueues work; workers consume a stream under a consumer group, each
holding a per-app lock.

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif","fontSize":"13px","actorBkg":"#eef2ff","actorBorder":"#6366f1","actorTextColor":"#312e81","actorLineColor":"#cbd5e1","signalColor":"#64748b","signalTextColor":"#334155","noteBkgColor":"#fff7ed","noteBorderColor":"#f59e0b","noteTextColor":"#92400e"},"sequence":{"mirrorActors":false,"messageAlign":"center"}}}%%
sequenceDiagram
  participant L as Leader replica
  participant R as Valkey
  participant W as Worker replica
  participant NJ as NATS JetStream
  participant NTF as notifier
  participant EXP as exporter

  L->>R: Campaign leader lease (SET NX + TTL)
  L->>R: XADD operations stream (batch)
  W->>R: XREADGROUP (consumer group)
  W->>R: Acquire per-app lock
  W->>W: Derive / diff / snapshot
  W->>NJ: Publish telark.applications.update
  NJ->>NTF: Deliver
  NTF->>EXP: PATCH / CREATE application
  W->>R: Ack, release lock
  Note over L,R: Leader renews its lease, followers skip enqueue
  Note over W,R: On shutdown: reclaim stale claims, delete consumer
```

| Key pattern | Purpose | TTL source |
|---|---|---|
| leader lease | Single writer for batch enqueue | `COORDINATION_ELECTION_TTL_SEC` (15s), renewed every `…_RENEW_SEC` (5s) |
| operations stream + consumer group | Hand work to workers | Valkey retention |
| per-app lock | Serialize processing per app | `COORDINATION_LOCK_TTL_SEC` (120s), heartbeat `…_HEARTBEAT_SEC` (30s) |
| dedup key | Skip duplicate enqueue in a cycle | `COORDINATION_DEDUP_TTL_SEC` (60s) |
| replica heartbeat | Detect dead stream consumers | swept every `COORDINATION_STALE_CLAIM_INTERVAL_SEC` (60s) |

An application is grouped by its identity labels across namespaces. A per-app job, a force sync
and an informer flush each list every namespace where the informer cache holds an object of the
app, besides the namespace in the job message or the ones stored on the CR, so a multi-namespace
app is never rebuilt from part of its namespaces. A namespace-wide refresh leaves multi-namespace
apps to their per-app job. An app whose objects were all relabeled or deleted while their
namespaces live is no longer republished; auto-cleanup treats it as empty once the synced
informers index none of its objects.

## Rollback

Rollback is intent-based: a client appends a pending `rollbacks[]` entry to the Application
CR (via exporter); the in-cluster controller replaces each object with the target snapshot
(a PUT, so fields other managers added after the snapshot go away too) and advances status.
`triggeredBy` is the authenticated caller. The controller records the `rollback` change-log
entry; the informer flush that sees the restored objects completes that same entry with the
field changes and the pre-rollback snapshot, so a rollback is one entry that can itself be
rolled back. A rollback that changed nothing leaves no snapshot of its own. A success records
`restoredGeneration` (the target generation). The caller is notified on success, failure, abort
and when the stale sweep fails an interrupted entry, with `metadata.applicationId` set to the
application name.

Snapshot retention (`snapshots.maxPerApp`) keeps whole generations, every namespace of each; a
generation whose set does not cover one of the app's namespaces is refused as a rollback target
with the namespace named.

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif","fontSize":"13px","actorBkg":"#eef2ff","actorBorder":"#6366f1","actorTextColor":"#312e81","actorLineColor":"#cbd5e1","signalColor":"#64748b","signalTextColor":"#334155","noteBkgColor":"#fff7ed","noteBorderColor":"#f59e0b","noteTextColor":"#92400e"},"sequence":{"mirrorActors":false,"messageAlign":"center"}}}%%
sequenceDiagram
  participant API as Client / discovery API
  participant EXP as exporter
  participant CTRL as Rollback controller
  participant CL as Kubernetes API

  API->>EXP: PATCH application (pending rollback)
  CTRL->>EXP: Watch pending → GET snapshot manifest
  CTRL->>CL: Apply / reconcile resources
  CTRL->>EXP: PATCH status (in_progress → success | failed; pending → aborted)
```

## Layout

| Package | Role |
|---|---|
| `internal/informers` | `kcore` dynamic informers over cluster workloads |
| `internal/discovery/{derivation,listing,prewarm,cache,shared}` | Derive applications from live state |
| `internal/core/{applications,plans}` | Core application + protection-plan domain logic |
| `internal/core/applications/insights` | Best-effort XADD of incident/recovery analysis jobs to `insights:jobs` |
| `internal/core/insightsindex` | Per-replica insights row index (ZSET delta + MGET), plan environments, list query + ETag, Critical incident notifications |
| `internal/core/images` | Image inventory: the leader's pass over Running pods, the Valkey records, the reads, and the registry reader's work list and results |
| `cmd/registry-reader` · `internal/registry` | The registry reader, a second binary of this image: reads the referenced Secret in place and the registries' manifests and configs |
| `internal/core/imageusage` | Image usage: the leader's sampler (PodMetrics, kubelet readings, pod events), the hourly and daily rollups, the comparison engine, the health scores and the compare read |
| `internal/controllers/{plans}` | Protection-plan reconcile |
| `internal/coordination/{forcesync,leadergate}` | Leader election, claim queue, force-sync |
| `internal/publisher` · `internal/helpers/nats` | NATS JetStream publishing |
| `internal/handlers/{analyze,resources,plans,rollback,insights,images,namespaces,cleanup,status}` | HTTP handlers |
| `internal/clients` | Exporter REST client wrappers |
| `internal/state` · `internal/startup` · `internal/circuitbreaker` | Watch state, boot wiring, resiliency |

## Dependencies

- **Shared packages:** `internal/data`, `internal/kcore` (informers/client), `internal/rest` (clients, router, server), `internal/x-ware` (Redis, NATS, authz, CORS).
- **Infrastructure:** Kubernetes API (watch + admission policy), Valkey (coordination), NATS JetStream (publish).
- **Peers:** reads/stores via **exporter**; publishes to **notifier** (NATS).

## Configuration

The full env reference is in the
[chart README](../../charts/telark/README.md#servicesdiscoveryenv): K8s client rate limits,
informer resync/coalescing, coordination TTLs, snapshot writer, protection-plan tick,
force-sync, auto-cleanup, the image inventory (`DISCOVERY_IMAGES_INTERVAL_SEC`, default `300`, `0` = off; `DISCOVERY_IMAGES_RETENTION_HOURS`, default `168`), the image usage sampler (`DISCOVERY_IMAGES_USAGE_SAMPLE_SEC`, default `60`, `0` = off; `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS`, `_DAILY_DAYS` and `_MAX_SERIES`, defaults `14`, `90` and `2000`), the insights row index (`INSIGHTS_INDEX_REFRESH_SEC`, default `15`; `INSIGHTS_INDEX_RESYNC_SEC`, default `300`; `INSIGHTS_STALE_AFTER_SEC`, default `86400`), and protection plan reports (`PROTECTION_PLAN_REPORT_MAX_VIOLATIONS`, default `5000`, bounds the per-plan ledger; `PROTECTION_PLAN_REPORT_CHECKPOINT_SEC`, default `900`, clamped to 60–1800). Per-cluster sizing comes from the
[install mode](../../docs/CONFIGURATION.md#sizing-modes) (`--set app.mode`), not this service's defaults.

**Valkey sign-in:** `REDIS_USERNAME` is `discovery` in the chart, `REDIS_PASSWORD` the key `discovery` of the Secret `telark-valkey-users`, and
`REDIS_TLS_*` turn TLS on ([Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls)).

## API

REST under `/api/v1/`: `cluster/namespaces` and `cluster/namespaces/{ns}/{workloads,resources}`,
`applications/{name}/{sync,reset}`, `applications/{name}/rollbacks` (trigger) and
`applications/{name}/rollbacks/{rollbackId}/abort`, `discovery/status`, `policytemplates`,
`protectionplans/prepare` and `protectionplans/{id}/{cancel,duplicate,reactivate,clear,decision,revise,status,violations,reports}`,
`insights/applications`, `insights`, `images`, `images/repository`, `images/repository/compare`, `images/application`,
`images/registry`, `images/registry/{work,results}` (the registry reader's), and `/api/v1/status/{live,ready}`. Plan and rollback bodies are
capped at 1 MiB (413) and unknown fields are refused (400). A cancel `reason` and the sync
`?reason` are trimmed and at most 500 characters; a longer one, or one with a control or invisible
character, is a 400 naming `reason`.

**Insights list.** `GET insights` (Read on `insights`, like the per-app read) serves every app's
insight cards from a per-replica row index. Every `INSIGHTS_INDEX_REFRESH_SEC` the index reads the
`analyzer:index` members written since its newest score (minus 5 s) and MGETs, in batches of 200,
only the documents whose score moved; every `INSIGHTS_INDEX_RESYNC_SEC` it walks the whole
membership and drops apps removed from the index or whose document expired. Rows keep the card
fields the table needs (no summary, params or evidence). A row's `namespace` is the document's (the
app address `<namespace>/<name>` used for triage, Analyze and document reads); `workloadNamespace`
is the namespace of the workload the card is about (the card's `params.namespace`, else the
document's), and it can differ in a multi-namespace app. Environments come from live plans
(`active`, `scheduled`, `pending_approval`, `draft`), refreshed every 60 s: an applications scope
tags those apps, a namespaces scope tags the rows whose document or workload namespace it covers.

| Query param | Values |
|---|---|
| `category` | `incident` \| `recommendation` |
| `kind` | card kind |
| `severity` | `info,warning,critical` |
| `state` | `open,updated,resolved,stale`; default `open,updated,stale` |
| `namespace` | csv, matches `workloadNamespace` |
| `triage` | `untriaged` \| `acknowledged` \| `dismissed` \| `all`; default hides dismissed |
| `environment` | id, matched per row as above |
| `q` | case-insensitive substring of app, namespace, workload namespace, subject, title; trimmed, at most 200 characters (400 past it) |
| `id` | csv of card ids |
| `app` | csv of `<namespace>/<name>`, the document address |
| `page`, `pageSize` | from 1; 1–100, default 25 |
| `fresh` | `true`: read-your-writes (below) |

There are no sort or group parameters: rows come in one fixed order, most severe then most recently
seen first, and the UI sorts and groups the table itself. The index lags a write by up to
`INSIGHTS_INDEX_REFRESH_SEC`; with `fresh=true` the replica first makes sure an index read that
started after the request arrived has been applied (one incremental read, shared by concurrent
fresh requests), so a write acknowledged before the request is in the answer. The dashboard sends
it on page 1 for 60 s after its own triage; keep `INSIGHTS_INDEX_REFRESH_SEC` well below that.
`stale` is derived: an active card not seen for `INSIGHTS_STALE_AFTER_SEC`. The response
`{items, total, page, pageSize, counts{bySeverity, byCategory, byState, severityFacet}, indexedAt}`
counts the filtered set before paging; `severityFacet` counts it with the `severity` filter left
out. Excluded namespaces never appear, as a document or as a workload namespace, here or in the
per-app read. A weak `ETag` changes with the index, the query, the excluded namespaces and each row
turning stale; `If-None-Match` returns 304. 400 names the invalid parameter; 503 with
`Retry-After: 5` until the replica's first index load (or while the excluded namespaces are
unknown).

**Image inventory.** A leader-gated collector (`internal/core/images`) runs one pass when it takes
leadership and one every `DISCOVERY_IMAGES_INTERVAL_SEC`. A pass lists the Running pods of the
cluster in pages of 500, skips the excluded namespaces, and reads each container's spec image and
the digest in its status `imageID` (`internal/kcore/images`); a container without a sha256 or
sha512 digest counts as unresolved and is not stored. A pod's workload comes from its controller
owner reference (`workload.PodController`). The pass writes, under `images:`:

| Key | Content | Bound |
|---|---|---|
| `images:sum` (hash) | one list row per repository | 1000 repositories |
| `images:repo:<repository>` (hash) | one version per digest: tags, pods, workload refs | 32 versions, 8 tags and 20 refs each |
| `images:wc:<ns>/<kind>/<name>` (hash) | one record per container of a Deployment, StatefulSet or DaemonSet: digest, previous digest, `tagMovedAt`, `newer` | 32 containers, 20,000 in all |
| `images:hist:<repository>` (list) | digest changes, newest first | 50 events, 30 days |
| `images:moved` (sorted set) | workloads whose tag moved, by time | 24 hours |
| `images:meta` (hash) | the last pass: time, counts, `complete`, `truncated`, and a hash of the excluded namespaces it left out | |
| `images:reg` (hash) | per `<repository>@<digest>`, what the registry reader read: state, check time, build date, size, OS, architecture, source and revision labels | versions the inventory holds |
| `images:regaccess` (string) | whether the reader could read the referenced Secret: state, namespace, name, check time | 5 minutes |
| `images:regissued` (string) | the `<repository>@<digest>` of the last work list, the only versions a report may answer | 1 hour |
| `images:scan` (stream), `images:scanconf` (string) | with the scanner deployed (`DISCOVERY_SCANNER_ENABLED`): one job per running version to scan, and `spec.images.scanning` ([scanner contract](../scanner/README.md#contract)) | 5,000 jobs |
| `images:ru:h:<series>`, `images:ru:d:<series>` (hashes) | the usage sampler's hourly and daily rollups of one series (`<repository>\|<digest>\|<ns>\|<kind>\|<name>\|<container>`), one field per hour or day | `DISCOVERY_IMAGES_USAGE_MAX_SERIES` series, `DISCOVERY_IMAGES_USAGE_HOURLY_DAYS` and `_DAILY_DAYS` |
| `images:ru:idx` (sorted set), `images:ru:repo:<repository>` (set) | every series by its last write, and the series of one repository | pruned after the hourly retention without a write |
| `images:ru:x:<series>` (hash) | beside each hourly bucket, what the kubelets and pod events added: network and IO per replica and hour, storage, page cache, throttling, start, Ready and pull timings, probe failures | as `images:ru:h:` |
| `images:ru:health` (hash) | per `<repository>@<digest>` and per `<repository>` (its lowest version), the 0–100 health score and its reasons | replaced every hour, 2 hours |
| `images:ru:meta` (hash) | the last sample: time, whether metrics-server and every kubelet answered, whether the series cap was hit | |
| `images:cmp:<ns>/<kind>/<name>` (hash) | per container whose version changed, the before-and-after verdict the analyzer's version-change rules read | rewritten or removed every hour |

- A value is at most 8 KiB and a pass holds at most 16 MiB. Past a bound the entries with the most
  pods stay, the rest are dropped, and `truncated` is set, which the page shows.
- Every key but the history and `images:moved` expires after `DISCOVERY_IMAGES_RETENTION_HOURS`, and
  a version no pod runs stays that long. Only fields whose value changed are rewritten, and
  `lastSeen` moves once an hour.
- A container's digest is the one most of its pods run, among the pods of its most common spec
  image, so a rollout in progress changes nothing until the new digest holds the majority. A new
  spec image is recorded as a change. The same tag with no `@digest` pin resolving to another
  registry digest is a moved tag: it sets `tagMovedAt`, adds a history event and an `images:moved`
  entry, which the analyzer's `images.tag_moved` rule and review trigger read. `newer` holds the
  highest version of the same flavor (`1.25-alpine` against `1.27-alpine`) that another workload
  runs, as a tag and a count, for `images.version_behind_in_cluster`.
- A pass that can't read the excluded namespaces is skipped. One that fails to list every page
  (an expired continue token included) writes and prunes nothing and sets `complete` to 0. Only a
  complete pass deletes the `images:wc:` keys of workloads it no longer saw.
- A pass also lists PodMetrics once, best effort: each version keeps the average CPU and memory of
  the containers metrics-server reported and the average request and limit of those that set one
  (`usage`, absent without metrics-server); each row names the applications whose workloads run it
  (20 at most, from the exporter, kept from the last pass when it can't be read); and each workload
  record the names of the pull secrets its pods carry.
- With the scanner deployed, a pass starts by writing `spec.images.scanning` to `images:scanconf` when
  the stored copy differs or is gone. After a complete pass, each running sha256 version with neither a
  summary in `images:vuln` nor a waiting job is queued once on `images:scan`, the repositories with the
  most pods first; a full stream leaves the rest to a later pass. `enabled: false` queues nothing, and
  `skipRegistries` is compared with the host a repository starts with (`docker.io` for
  `docker.io/library/nginx`), port included. Settings that can't be read queue nothing.

**Registry metadata.** The registry reader (`cmd/registry-reader`, `internal/registry`) is a second
binary of this image, run as its own Deployment (`services.registry`) with its own ServiceAccount,
no Valkey user and an egress NetworkPolicy. Each `REGISTRY_READER_INTERVAL_SEC` it asks
`GET images/registry/work` (Internal, the reader only) for the Secret reference and at most one
running version per registry host that lacks metadata or failed more than an hour ago, reads that
Secret in place, reads each image's manifest and config, and posts what it read to
`POST images/registry/results` (Internal, the reader only), which refuses more than 50 results,
an unknown state, a malformed name or digest, or a version the last work list did not name, and
stores only versions the inventory holds,
with each string made printable and capped. A change of the reference or its access state drops
the `authentication` failures so they are read again. `GET images/registry` (Read on `settings`)
answers the reference, the reader's ServiceAccount and namespace for the grant commands, and the
state the reader last reported for that reference (`pending` until it does, `off` without a reader).
The reader's limits and credential handling are in the [security model](../../docs/security/README.md#registry-credentials).

**Image usage.** A second leader-gated loop (`internal/core/imageusage`) samples PodMetrics every
`DISCOVERY_IMAGES_USAGE_SAMPLE_SEC` against a pod index it refreshes every five minutes, and writes
each series' current hour at every refresh and when the hour ends. A bucket holds, per replica, the
CPU and memory average, p95 and peak, the pod time, restarts and OOM kills, and the requests,
limits, config-reference mark and autoscaler flag the confidence rules read. Closing an hour adds it
to the day, trims past the retention, prunes idle series and judges each container whose version
changed, then scores each version sampled in it. Each sample also reads `/stats/summary` and
`/metrics/cadvisor` from the kubelet of every node that runs an indexed pod, within half the interval,
with short-lived tokens of the kubelet reader ServiceAccount (`internal/kcore/kubelet`,
[security model](../../docs/security/README.md#kubelet-reads)), and each index reads the `Pulled` and
`Unhealthy` Events and the Deployments' progress.
`GET images/repository/compare?name=<repository>&a=<digest>[&b=<digest>][&workload=<ns>/<kind>/<name>/<container>]`
answers the two sides (with network, storage, throttling, memory trend, start-up, pulls, probes, right-sizing and
health), their chart points, the rollout of the chosen workload and one verdict each for memory, CPU and restarts.
Without `b` it reads version `a` alone: the workloads that ran it are the candidates, side `b` stays empty, the tier
is none and there is no verdict.

`GET images`, `GET images/repository?name=<repository>`, the compare route and `GET images/application?name=<application>` (the containers of
an application's workloads, 404 for one the exporter doesn't hold) need Read on the `images` scope. The repository read adds
`registryUrl` (the registry's web page, derived from the name), `pulls` (the pull secret names per workload), the list
row's `applications`, `oldestSince` and `lineup`, and, per version, its `applications` (from the pass), `registry`,
`health` (the score of its last day with the CPU and memory median and p95, absent before 6 hours of samples) and, when
the order is known, `behind` (the newer versions it trails, from the newest one running). The
list returns every row with its `health` (the lowest of its versions) (the dashboard sorts and filters); the repository read returns its versions, newest first when every version has a
tag that parses with one flavor (`orderKnown`), and its history. Both carry an `ETag`, the hash of the answer the reader
gets, and answer 304 on a matching `If-None-Match`. Stored versions and rows count every namespace the pass listed, so when the excluded namespaces
differ from the ones the last pass left out, the list reads as not collected yet and a repository
as a 404 until the next pass, which then rebuilds the versions and rows from the pods it lists
(earlier versions and first-seen times are dropped). Both also leave out excluded namespaces
(a repository seen only there is a 404) and answer 503 with `Retry-After` when the excluded
namespaces or Valkey can't be read. The repository name is a query parameter because it holds `/`.

**Critical incident notifications.** Each index read also tells every user with Read on `insights`
(the readers of `GET insights`) about each incident that is open or updated at `critical`, once per
episode. An episode runs from the card's creation or reopening until it resolves or its card is
gone. So a card created Critical, or raised to Critical later, notifies once. Updates, Warning and
Info cards, and a Critical card that drops to Warning and back in the same episode notify nobody.
The analyzer keeps one card id per workload, so a card that reopens as Critical, or comes back after
its document was gone, notifies again. Every replica latches each Critical card it reads with one
atomic `SET insights:notified:<id> … GET` (8-day TTL, renewed on each read), so only the replica that
finds no latch notifies, and a resolved or vanished card drops its latch. The first index load ever
(no `insights:notified-seeded` yet, so right after the upgrade that adds this) latches what is
already open without notifying, while a later restart notifies what opened in between. Cards in
excluded namespaces notify nobody, as the list hides them. The notification goes through the
exporter's `POST internal/notifications`, one per reader: type `incident.critical`, severity
`error`, metadata `insightId` (the dashboard opens `/insights?insight=<id>`) and `targetId`. When the
user list or the excluded namespaces can't be read, the latch is released, so the card's next read
notifies instead.

**Namespaces.** `GET cluster/namespaces` feeds the namespace filter of both the Applications and
the Insights pages, so Read on `applications` or on `insights` reaches it. A route requirement
names one scope, so the middleware checks only the session and the handler checks the two scopes
(403 otherwise). The `cluster/namespaces/*` lists refuse excluded namespaces and the release
namespace (403), and every namespace while the excluded list has never loaded (503).

**Plans.** Plan bodies accept optional `environmentRef`, `kindRef` and `tagRefs` (category ids,
metadata only); omitting them on update keeps the stored values, sending `""` / `[]` clears them; a
duplicate copies them, and a repeating plan's `repeat`, unless the request overrides them.
`environmentRef` must be a `plan-environments` category (400 otherwise, 503 when the catalog cannot
be read); `kindRef` names a `plan-kinds` category and is not looked up, so a deleted kind reads as none. `POST protectionplans/{id}/reports`
renders an on-demand report: 400 for a plan that never started, 429 with `Retry-After` when two
on-demand renders are already in flight. `DELETE protectionplans/{id}/clear` removes the plan's
policies, then has the exporter delete the plan and its reports; `?keepReports=true` keeps the
reports, and a value that is not a boolean is refused (400) before anything is removed. The
status route is compute-only; policy repair and the orphan-policy sweep run on the leader tick.

**Approval.** `approvalMode` (`automatic` | `required`) is accepted on prepare and duplicate but
derived server-side: the Production environment is always `required`, elsewhere the default is
`automatic`; `required` is honored from anyone and `automatic` only from an Owner on
`protection-plans`, and a duplicate of a `required` plan stays `required` unless an Owner relaxes
it. It is then immutable on update, and an edit may not move an `automatic` plan into Production.
`POST protectionplans/{id}/decision` with `{decision: approved|rejected, comment?, requestedAt}`
decides a `pending_approval` plan (Owner on `protection-plans`). The requester, and anyone who
reactivated or materially edited the plan since its last approval, cannot decide it (403); a reject
needs a comment; a stale `requestedAt` or a concurrent decision returns 409. Approve activates (or
schedules, for a future start) and deploys; reject cancels. Material edits (policies, scope, mode,
time window) of an approved `required` plan are refused (400: duplicate it, or cancel and
reactivate); a material edit of a pending plan re-requests approval. One approval covers every
window of a repeating plan and never expires: a material edit of it (the rule included) is refused
while a window is open, and between windows it is applied and sent back for approval. A pending
time-range plan expires (terminated) at its `endAt`. In-app notifications go through exporter: `plan.approval.requested` to
every eligible approver except the requester, and `plan.approval.decided` to the requester.
`enforce` mode on a `namespaces` scope needs Owner (403 for a Contributor, who may use `audit`).

**Scope exclusions.** `scope.exclusions.kinds` (any scope) and `scope.exclusions.resources`
(applications scope only, `{kind,name,namespace}`) are appended to every rendered rule's exclude
list; an excluded kind or resource also excludes its scale subresource. Exclusions are a material
edit (approval rules apply) and re-render the whole plan on update, keeping the policy names. On
update, an absent `exclusions` key leaves the stored value untouched; `{}` clears it.

**Permissions.** Every plan route is gated on the `protection-plans` scope, and a custom role can
withhold each action with the deny rule `protection-plans.<action>.deny` (built-in roles carry
none). A new plan route must carry one of these rules (tests/authz TestEveryPlanRouteIsDenyable).

| Route | Level | Deny action |
|---|---|---|
| Templates, status | Read | `viewprotectionplans` |
| Violations | Read | `viewprotectionplanviolations` |
| Prepare | Write | `createprotectionplan` |
| Revise (`POST protectionplans/{id}/revise`, every field including options added later) | Write | `editprotectionplan` |
| Duplicate / reactivate / cancel | Write | `duplicateprotectionplan` / `reactivateprotectionplan` / `cancelprotectionplan` |
| Reports generate | Write | `generateprotectionplanreport` |
| Clear (delete) | Owner | `deleteprotectionplan` |
| Decide | Owner | `approveprotectionplan` (approve), `rejectprotectionplan` (reject) |

Report files include admission decisions, so withholding violations alone does not hide them.

## Build & run

```sh
# from the repo root: the image builds the service together with internal/
go build ./services/discovery
docker build -f services/discovery/Dockerfile -t ghcr.io/telark/discovery:<version> .
```

Runs in-cluster via the [telark chart](../../charts/telark); see [INSTALL](../../docs/INSTALL.md)
and [CONTRIBUTING](../../CONTRIBUTING.md).
