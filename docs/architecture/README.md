# Architecture: components and flows

The cross-service map: who calls whom, what Valkey holds, and how the main flows run. The [overview](../architecture.md) has the system diagram, and each service README its internals.

## Components

| Component | State it owns | Calls |
|---|---|---|
| exporter | every Telark CR, the snapshot and report volume, in-app notifications, its grants cache | Kubernetes API |
| discovery | coordination keys, webhook delivery state, the image inventory, the insights index (in memory) | exporter, Kubernetes API, Valkey, webhook targets |
| auth | ceremonies, nonces, enrollment tokens, cleanup streams (Valkey database 1) | exporter, Valkey, Google (optional) |
| analyzer | insights in Valkey | auth (permissions), exporter (read), Kubernetes API (read), Ollama, Valkey |
| registry reader (second binary of the discovery image) | none | discovery, the registries, one granted Secret |
| scanner (optional) | vulnerability database, SBOMs and findings | Valkey, the registries |
| ui | none | the service APIs |

Shared Go packages under `internal/`: `api` (CRD types, policy rendering, HTTP clients, endpoints, router), `kcore` (informers, Kubernetes client), `x-ware` (authorization, CORS, Valkey streams, election, locks).

## Service-to-service calls

Clients call `http://telark-<service>-service:8080/api/v1/...`: the names are fixed by `app.name`, and the chart passes no URLs. Each call carries the pod's own ServiceAccount token, accepted only on the routes the receiver lists for that service ([security](../security/README.md#service-identities)).

```
auth            -> exporter         identities, sessions, passkeys, config
discovery       -> exporter         applications, snapshots, plans, reports, notifications, config, grants
discovery       -> discovery        application reset, forwarded to the leader
registry reader -> discovery        registry work and results
discovery       -> scanner          findings, version diffs, scan requests
registry reader -> scanner          pull tokens
discovery       -> webhook targets  signed event POSTs
analyzer        -> auth             permissions, on every user request
analyzer        -> exporter         config, applications, plans, categories (read)
```

## Valkey keys

| Owner | Keys | Purpose |
|---|---|---|
| discovery | `apps:updates`, `apps:applied:<app>` | signed application updates, applied in order and never after a newer one |
| discovery | `election:prewarm`, `replica:*` | leader lease (15 s, renewed every 5 s) and replica addresses |
| discovery | `lock:plan-name:*`, `lock:plan-decision:*`, `lock:reports:ledger:*`, `lock:rollback:*`, `lock:gen:*` | one writer per object |
| discovery | `lock:app:<app>` | auto-cleanup leaves the app alone while it exists |
| discovery | `coalesce:buf:<app>`, `coalesce:held:<app>`, `snap:pending:<app>`, `history:*` | changes being gathered into one history entry, so a new leader finishes the flush and nothing is recorded twice |
| discovery | `incident:state:<app>`, `grace:scale:<app>` | drop repeated health changes, and those a scale in progress causes |
| discovery | `rollback:applying:<app>` | ties the changes a rollback causes to its history entry |
| discovery | `reset:cooldown:<app>`, `cleanup:*` | reset loops and auto-cleanup's count of empty cycles |
| discovery | `images:*` | image inventory, usage and registry metadata. The analyzer only reads it |
| discovery → analyzer | `insights:jobs` | analysis jobs |
| discovery ↔ scanner | `images:scan`, `images:scanconf`, `images:vuln`, `images:scanmeta` | jobs and settings, then summaries and database state ([contract](../../services/discovery/cmd/scanner/README.md#contract)) |
| analyzer → discovery | `analyzer:<ns>:<name>`, `analyzer:index` | insight documents (7 days) and their index |
| analyzer | `analyzer:inflight:<ns>:<name>` | one run per app, which auto-cleanup waits for |
| discovery | `insights:notified:<id>`, `insights:notified-seeded` | one Critical notification per episode |
| exporter | `notif:user:*`, `notif:item:*`, `notif:changed` | notifications, and the stream that wakes each replica's open bells |
| exporter → discovery | `notif:events`, `notif:event:<sha256>` | signed webhook events, queued once per 10 minutes, one consumer group per target |
| discovery | `webhook:retry-after:<name>:<id>` | honors a receiver's `Retry-After` |
| exporter | `authz:*`, `exporter:*` | signed grants ([security](../security/README.md#where-each-service-resolves-sessions-and-grants)), cleanup tick locks, list cache |
| auth | `auth:*` | ceremonies, enrollment links, rate-limit counts, the auth request lock, `auth:cleanup:<kind>` streams |

## Kubernetes access

- discovery runs its informers on every replica. Only the leader flushes history and runs the plan, report and rollback controllers.
- The exporter writes every Telark CR, except that discovery patches `applications/status`.
- The analyzer only reads, and auth never calls the Kubernetes API. Rights per service: [security](../security/README.md#kubernetes-privileges).

## Flows

**Application discovery.** discovery derives applications from workload labels, merges them across namespaces, compares them with the stored ones and queues each change on `apps:updates`. Its workers patch the `Application` through the exporter, or create it. Incidents and recoveries also queue a job on `insights:jobs`.

**Change history and rollback.** On a material change discovery stores the sanitized manifests from before it through the exporter, on its volume. A rollback request records an intent, and the leader's controller writes the snapshot's objects back and patches the status ([discovery](../../services/discovery/README.md#rollback)).

**Application delete.** discovery's reset, from auto-cleanup or the API, clears the app's Valkey state and deletes the CR through the exporter, which deletes its snapshots.

**Insights.** The analyzer consumes a job, reads the app, applies its rules, has the local model reword incident cards, and stores and streams the result. The UI lists insights through discovery, and asks the analyzer for analysis, triage and events. discovery notifies every Insights reader of a new Critical incident ([analyzer](../../services/analyzer/ARCHITECTURE.md)).

**Notifications.** Producers post one per recipient to the exporter, which wakes that user's open streams. The bell polls only while its stream is down. Webhook event types are also queued on `notif:events`, and discovery verifies and delivers each to the targets that list its type ([webhooks](../CONFIGURATION.md#webhooks)).

**Protection plans.** [protection-plans.md](protection-plans.md). Off by default (`features.protectionPlans.enabled`).

**Sign-in.** With RBAC off, auth passes the `admin` password to the exporter, which verifies it and creates the `Session`. With RBAC on, auth verifies the passkey assertion or Google ID token, creates the `Session` through the exporter and sets the session cookie. Each service resolves that cookie itself ([security](../security/README.md#authentication)).

**User, group and role deletion.** auth deletes through the exporter, where a finalizer keeps the record, and queues `auth:cleanup:<kind>`. Its reconciler deletes the user's sessions, strips references, then removes the finalizer.

## Startup and health

| Service | Order | Probes (`/api/v1/status/...`) |
|---|---|---|
| exporter | directories → Valkey → default `TelarkConfig` if absent → bootstrap pin and anchor (RBAC on) or the admin credential (RBAC off) → built-in roles and categories → informers → HTTP | `live`, `ready` (Valkey and the application mirror) |
| discovery | HTTP, then the rest in the background: Valkey, informers, insights index, leader loops, update and webhook workers | `live`, `ready` (fails only on Valkey, the rest reports degraded) |
| auth | config and bootstrap checks (RBAC on) → WebAuthn → Valkey → cleanup (RBAC on) → HTTP | `health`, `ready`, `live` |
| analyzer | HTTP, then config poll, job worker and review loop | `live`, `ready` (Valkey) |
