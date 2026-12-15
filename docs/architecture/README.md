# Architecture: components and flows

How the services depend on each other and how data and control move between them. The [overview](../architecture.md) has the system diagram and each service README its internals; this page is the cross-service map. Paths starting `data/`, `rest/`, `kcore/` or `x-ware/` are in the shared Go packages under `internal/`.

## Components

| Component | Runtime | State it owns | Calls |
|---|---|---|---|
| exporter | Go | every Telark CR (through the Kubernetes API), snapshot and report volumes, in-app notifications (with their change and webhook event streams) and the authz cache in Valkey | Kubernetes API only; no other service |
| discovery | Go | Valkey coordination keys, insights row index (in memory) | exporter; Kubernetes API (informers, rollback writes, Kyverno policies); NATS publish; Valkey |
| auth | Go | WebAuthn challenges, OIDC nonces and JWKS, enrollment tokens, cleanup streams (Valkey DB 1) | exporter; Google (optional); Valkey |
| notifier | Go | webhook consumer groups and retry hints in Valkey | exporter, discovery (reset); NATS consume; Valkey (heartbeat, `notif:events`); webhook targets (egress) |
| analyzer | Python | insights in Valkey (`analyzer:*`) | auth (permissions), exporter (read), Kubernetes API (read), Ollama, Valkey |
| registry reader | Go (a second binary of the discovery image) | none | discovery (registry work and results); Kubernetes API (the one Secret a cluster admin granted); the registries (egress) |
| ui | nginx + SPA (in `ui/`) | none | the service APIs |
| Valkey | subchart, one user per service | coordination, queues, caches | |
| NATS JetStream | subchart, password auth | stream `telark_applications` | |
| Kyverno | subchart | admission webhooks | |
| Ollama | subchart | model files | |

Shared packages: `data` (CRD types, constants, errors, plan templates and Kyverno policy rendering in `data/policies`), `rest` (HTTP clients, endpoint paths, router, server), `kcore` (informers, dynamic client, workload kinds), `x-ware` (authz middleware, CORS, Redis streams, election and locks, NATS).

## Service-to-service calls

- Every `rest` client targets `http://telark-<service>-service:8080/api/v1/<endpoint>` (`rest/base/def.go`); the analyzer's defaults are the same host names (`services/analyzer/core/constants.py`). The chart passes no service URLs, so the service names are fixed by `app.name`.
- All `rest` clients call the exporter, except `ResetApplicationByName`, which calls discovery (`rest/clients/applications/client.go`), and the registry reader's client (`rest/clients/images`), which calls discovery.
- Every client sends its pod's own ServiceAccount token (`X-Service-Token`, audience `telark`). The receiver reviews it with the API server and treats the call as Internal only on the routes its capability map lists for that service, else 403 ([security](../security/README.md#service-identities)).

```
auth      -> exporter   sessions, passkeys, users, groups, access roles, config
discovery -> exporter   applications, snapshots, plans, reports and ledgers, notifications, config, sessions/users/groups/access roles (authz)
notifier  -> exporter   application patch / create
notifier  -> discovery  application reset
registry reader -> discovery  registry work and results
registry reader -> registries  manifests and configs over https (egress)
notifier  -> webhook targets   signed event POSTs (outside the cluster unless allowPrivate)
analyzer  -> auth       GET /api/v1/auth/permissions (every user request)
analyzer  -> exporter   config, applications, plans, categories (read)
```

discovery reaches the exporter through the wrappers in `services/discovery/internal/clients/*.go` (timeouts, circuit breaker).

## Messaging and shared state

**NATS JetStream.** discovery publishes `telark.applications.update` (`services/discovery/internal/publisher/base.go`). notifier consumes `telark.applications.{create,update,delete}` from stream `telark_applications` (work-queue retention, file storage, 24 h max age) with durable pull consumers (`x-ware/nats/streams`). No code publishes `create` or `delete`: application deletes go through discovery's reset (auto-cleanup calls it in process).

**Valkey** (auth uses DB 1 via `REDIS_DB`; the others the default DB):

| Owner | Keys | Purpose |
|---|---|---|
| discovery | `election:prewarm` | leader lease, `SET NX` with 15 s TTL renewed every 5 s (`x-ware/redis/stream/election.go`) |
| discovery | `streams:discovery:operations` (group `telark-discovery-consumer-group`), `lock:app:*`, `dedup:*`, `replica:*` | leader enqueues every application each cycle; workers take a per-app lock ([discovery README](../../services/discovery/README.md#distributed-coordination)) |
| discovery | `forcesync:*`, `lock:plan-name:*`, `lock:plan-decision:*`, `lock:reports:ledger:*`, `lock:rollback:*` | force sync queue and per-object locks |
| discovery | `coalesce:buf:<app>` (5 min TTL) | the app's coalesced informer pre-images and flush deadline, so a new leader finishes the flush; the prewarm tick defers while it exists |
| discovery | `coalesce:held:<app>` (5 min TTL) | pre-images of a flush that found no inputs (every workload deleted), taken once by the app's next event, on this leader or the next |
| discovery | `images:sum`, `images:repo:<repository>`, `images:wc:<ns>/<kind>/<name>`, `images:hist:<repository>`, `images:moved`, `images:meta`, `images:reg`, `images:regaccess`, `images:regissued` | the image inventory the leader collects from Running pods every `DISCOVERY_IMAGES_INTERVAL_SEC`, and the registry metadata the registry reader reports, capped and expiring ([discovery README](../../services/discovery/README.md#api)); the analyzer reads it and never writes it |
| discovery | `history:floor:<app>` (10 min TTL) | last generation the leader published; a stored copy behind it is stale |
| discovery | `history:recorded:<app>` (hash, 24 h TTL, refreshed by the reconcile tick) | per resource, the fingerprint of the object the last flush diffed against |
| discovery | `history:post:<app>` (hash, same TTL as `history:recorded:`) | compared roots of each resource the last flush changed, and the `generation` whose flush wrote them |
| discovery | `snap:pending:<app>` (10 min TTL) | pre-image set written for a generation the store has not recorded yet; a retried flush reuses or reclaims it |
| discovery | `history:deferred:<app>` (10 min TTL) | `<fingerprint>:<ticks>` of a change the tick saw without an informer pre-image; on the second consecutive tick it is recorded against the live state |
| discovery | `lock:gen:<app>:<generation>:processing` (30 s TTL) | one writer builds a generation's history entry |
| discovery | `operation:ops:<app>:<minute>` (5 min TTL, refreshed on each step) | state of each operations-stream job (enqueued, acquiring the lock, completed, failed), read by stale-claim recovery (`x-ware/redis/stream/state.go`) |
| discovery | `incident:state:<app>` (24 h TTL) | `incident` or `healthy`, so a repeated "went bad" or recovery health change is dropped |
| discovery | `grace:scale:<app>` (90 s TTL) | a replica-count change in progress; health "went bad" changes inside that window are dropped (`x-ware/redis/stream/grace.go`) |
| discovery | `rollback:applying:<app>` (60 s TTL) | the rollback whose manifests are being applied; the informer flush adds the changes they cause to that rollback's history entry |
| discovery | `reset:cooldown:<app>` (counter, 60 s TTL) | armed by an application reset; another reset of the app inside the TTL is a no-op, the third logs a reset loop, and a failed reset clears it |
| discovery | `cleanup:empty_streak:<app>` (TTL: cycle interval × (required empty cycles + 5) + grace period) | auto-cleanup's count of consecutive cycles that found the app empty, and when the first one did |
| discovery | `cleanup:auto:inflight:<app>` (60 s TTL) | auto-cleanup is resetting the app, so another cycle doesn't start a second reset |
| discovery → analyzer | `insights:jobs` | analysis jobs (consumer group `analyzer`) |
| discovery → scanner | `images:scan` (group `scanner`), `images:vuln`, `images:scanmeta`, `images:scanconf` | scan jobs, one summary per version, the database's state and the settings ([scanner README](../../services/scanner/README.md#contract)) |
| analyzer → discovery | `analyzer:<ns>:<name>` (7-day TTL), `analyzer:index` (ZSET) | insight documents and the index discovery reads for its insight lists |
| discovery | `insights:notified:<id>` (8-day TTL, renewed on each read), `insights:notified-seeded` | one Critical incident notification per episode ([discovery](../../services/discovery/README.md)); the flag records that the first index load ever latched what was already open |
| analyzer | `analyzer:inflight:<ns>:<name>` (540 s TTL) | one analysis or review run per app at a time; discovery's auto-cleanup does not reset the app while it exists |
| exporter | `notif:user:*`, `notif:item:*` | per-user in-app notifications |
| exporter | `notif:changed` (stream, ~1,000 entries) | one entry per write that changes a user's list; every replica's hub reads it to wake that user's notification streams |
| exporter → notifier | `notif:events` (stream, ~1,000 entries, groups `webhook:<name>`), `notif:event:<sha256>` (10 min TTL) | webhook events, each signed with the events key the exporter and notifier share and queued once per 10 minutes by the first copy written (new or merged into an unread one); the notifier drops what doesn't verify and keeps a consumer group per target |
| notifier | `webhook:retry-after:<name>:<id>` (TTL = the receiver's `Retry-After`, at most 4 h) | holds a delivery's next attempt back |
| exporter | authz generation and signed grant entries | grants cache ([security](../security/README.md#where-each-service-resolves-sessions-and-grants)) |
| exporter | `exporter:snapshot:gc`, `exporter:reports:gc`, list-cache generations | GC tick locks, list cache |
| auth | `auth:webauthn:challenge:*`, `auth:bootstrap:assert:*`, `auth:bootstrap:passkey:*` (120 s), `auth:oidc:nonce:*`, `auth:oidc:jwks:google`, `auth:passkey:enroll-token:*`, `auth:passkey:enroll-tokens-of:*`, `auth:passkey:invite:*`, `auth:passkey:invite-of:*`, `auth:ratelimit:*` (60 s TTL), `auth:request:run`, `auth:cleanup:<users\|groups\|accessroles>` | sign-in, registration and auth request approval ceremonies (one key each, named by the challenge's SHA-256 digest), the bootstrap account's new passkeys while they wait for a co-sign, the lock that lets one auth request run at a time, enrollment links (keyed by the token's SHA-256 digest, never the token), the sign-in starts' per-route and per-client counts and the deletion cleanup streams |

Constants: `services/<svc>/internal/constants/` (discovery `coordination.go`, `forcesync.go`, `informers.go`; auth `config.go`; exporter `config.go`, `authz.go`), `services/analyzer/core/constants.py`.

## Kubernetes access

- discovery runs `kcore` informers over the application workload kinds on every replica; the coalesced flush and the leader loops (plan controller, report checkpoint, rollback controller) run on the leader only (`services/discovery/internal/coordination/leadergate/`).
- The exporter mirrors `Application` and `Session` CRs with informers and writes every Telark CR. discovery also patches `applications/status` directly, from the rollback controller (`services/discovery/internal/handlers/rollback/controller.go`).
- The analyzer issues read-only `GET`s with its ServiceAccount token.
- auth and notifier never call the Kubernetes API.
- RBAC per service: [security](../security/README.md#kubernetes-privileges).

## Flows

**Application discovery.** discovery derives applications from workload labels (`services/discovery/internal/discovery/derivation/`), merges them across namespaces, diffs against the stored application, and publishes `telark.applications.update`. notifier patches the `Application` through the exporter and creates it on 404. Authored incident and recovery changes also `XADD` a job to `insights:jobs`.

**Change history, snapshots and rollback.** On a material change discovery stores sanitized pre-change manifests through the exporter, which writes them to the snapshots volume (`/snapshots/apps/<app>/<ns>/V<generation>.json`, `services/exporter/internal/utils/snapshot/paths.go`). A rollback request appends an intent through the exporter; the leader's rollback controller fetches the snapshot, writes the objects back (create, or update to replace; `services/discovery/internal/handlers/rollback/replace.go`) and patches the rollback status on the CR ([discovery README](../../services/discovery/README.md#rollback)).

**Application delete.** discovery's reset (`POST .../applications/{name}/reset`, from auto-cleanup or the API) clears the app's Valkey state and deletes the CR through the exporter, which deletes its snapshot files.

**Insights.** The analyzer consumes `insights:jobs`, reads the app with read-only tools, applies its detection rules and has the local model reword the cards, writes `analyzer:<ns>:<name>` and indexes it, and streams updates over SSE (`GET /api/v1/insights/events`, in-process broadcaster). The UI reads insight lists through discovery (`insights/applications`, `insights`) and asks the analyzer for analyze, triage, runtime and events. discovery's index also sends each new Critical incident to the bell of every Insights reader, through the exporter. Details: [analyzer ARCHITECTURE.md](../../services/analyzer/ARCHITECTURE.md).

**Notifications.** Producers emit through the exporter's `POST internal/notifications`, one per recipient. The write adds the user to `notif:changed`, and each exporter replica's hub wakes that user's open `GET notifications/events` streams; the bell then refetches its list, and polls every 30 s only while its stream is down. The first copy of a webhook event type, written or merged, is also queued on `notif:events`, signed with the events key (`TELARK_EVENTS_SIGNING_KEY`), and the notifier delivers it to each target that lists the type ([CONFIGURATION.md](../CONFIGURATION.md#webhooks)).

**Protection plans.** [protection-plans.md](protection-plans.md).

**Sign-in.** The UI calls auth; auth verifies the passkey assertion or Google ID token, then creates the `Session` through the exporter and sets it as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https), which no script reads. Every later API call carries the cookie and `X-Requested-With`; each service turns the cookie into `X-Session-Token` and resolves it as described in [security](../security/README.md#authentication). API clients send `X-Session-Token` themselves.

**User, group and access-role deletion.** auth's `DELETE auth/{users,groups,accessroles}/{id}` route runs the deletion guard, deletes through the exporter (a finalizer keeps the record), and queues a job on `auth:cleanup:<kind>`. The cleanup reconciler deletes a deleted user's sessions, strips back-references from other records, then removes the finalizer (`services/auth/internal/controllers/cleanup/`, [auth README](../../services/auth/README.md)). The exporter's delete already strips group membership on the other side, so for membership the reconciler is the backstop.

## Startup and health

| Service | Order in `main` | Probes (`/api/v1/status/...`) |
|---|---|---|
| exporter | snapshot and report directories → Valkey → `TelarkConfig` `default` only if absent → migration steps (exits on a failed step or on data two or more releases newer, [CRDS.md](../CRDS.md#migrations)) → bootstrap pin (pins the enrolled bootstrap account, clears other markers) → seed built-ins (access roles upserted, categories merged) → GC loops → application, session, `AuthRequest` and `TelarkConfig` informers → authz → HTTP | `live`, `ready` (Valkey and the application mirror synced) |
| discovery | authz → HTTP server with a self-supervisor → async bootstrap: Valkey, consumer group, informers, insights index, leader loop, consumer, force sync, rollback, plans, auto-cleanup | `live`, `ready` (fails only on Valkey; bootstrap, exporter breaker and Kubernetes report degraded) |
| auth | config and bootstrap-admin check → WebAuthn → Valkey → cleanup system → authz → HTTP | `health`, `ready`, `live` |
| notifier | Valkey → NATS (creates the streams) → status server | `live`, `ready` (NATS connected) |
| analyzer | uvicorn; lifespan starts the config poll, the job worker and the review loop | `live`, `ready` (Valkey ping) |

All listen on 8080 in the cluster.
