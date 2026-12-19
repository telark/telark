# exporter service

The exporter is Telark's system of record. It owns every Telark custom resource, seeds the built-in roles, categories and `TelarkConfig`, stores snapshots and reports on a volume, and serves the REST API through which every other service reads and writes them. It is the only stateful service, and the only writer of Telark resources except `applications/status`, which discovery also patches.

## Architecture

```mermaid
flowchart LR
  C([auth, discovery, analyzer, ui]) -->|REST| E[exporter]
  E <-->|custom resources, OIDC Secret| K[(Kubernetes API)]
  E -->|snapshots, reports| P[(volume)]
  E <-->|notifications, webhook events, caches| V[(Valkey)]
```

## Responsibilities

- **Custom resources.** Reads return `id` (the object's name) and the status fields at the top level ([CRDS.md](../../docs/CRDS.md)). At most 10 creates run at once. One that waits too long answers 503 and creates nothing.
- **Startup.** Seeds the built-ins before it serves, and aligns group membership to the user side, which is the one that grants. With RBAC off it instead [generates the `admin` password](../../docs/security/README.md#single-admin) when none is set and sweeps every non-admin session. With plans off it refuses to start while a plan is `scheduled`, `active` or `pending_approval`.
- **Features.** Reads `RBAC_ENABLED` and `PROTECTION_PLANS_ENABLED` once. A route a mode turns off answers 403 `rbac_disabled`, `single_admin_disabled` or `protection_plans_disabled` in the middleware ([modes](../../docs/security/README.md#modes)).
- **Bootstrap account** (`internal/bootstrap`, RBAC on). Holds the [pin](../../docs/security/README.md#the-pin), the [anchor](../../docs/security/README.md#the-anchor), the [fence](../../docs/security/README.md#the-freeze-and-its-fence) and the [auth requests](../../docs/security/README.md#the-auth-request). It verifies every proof itself against the API server's status, never on auth's word, so a compromised auth can't take the account over.
- **`AuthRequest` objects.** Serves them to auth, which has no Kubernetes access, writes their status, and deletes old ones ([operator view](../../docs/CONFIGURATION.md#authrequest-objects)).
- **Snapshots and reports.** Files on the volume. A sweep, one replica at a time, deletes what no application or plan references. Reports kept after a plan's deletion stay until a user deletes them.
- **Notifications.** Per-user lists in Valkey, pushed to open browsers as server-sent events. Webhook events are signed and queued for discovery to [deliver](../../docs/CONFIGURATION.md#webhooks), one copy per event.
- **Data moves.** The image ships `/app/copy-tree`, which `telark upgrade` runs when the [storage claim changes](../../docs/CONFIGURATION.md#exporter-storage).

## Dependencies

- **Shared packages:** `api`, `kcore`, `x-ware`.
- **Infrastructure:** the Kubernetes API, a PersistentVolume, Valkey. It calls no other service.
- **Valkey keys:**

| Key | Holds |
|---|---|
| `notif:user:*`, `notif:item:*` | notifications |
| `notif:changed` (stream) | whose list changed, read by every replica |
| `notif:events` (stream), `notif:event:*` | webhook events, and their dedup |
| `exporter:snapshot:gc`, `exporter:reports:gc` | sweep locks |

It also caches lists and grants there. Grants are HMAC-signed, because Valkey is untrusted.

## Configuration

Every variable: [chart README](../../charts/telark/README.md#servicesexporterenv). An invalid value of the last three stops the exporter at start.

| Variable | Default | Description |
|---|---|---|
| `SNAPSHOTS_PVC_NAME`, `REPORTS_PVC_NAME` | set by the chart | The claim, shared by both |
| `SNAPSHOT_GC_INTERVAL_SEC` | `3600` | Sweep interval of snapshots and reports. `0` turns both off |
| `EXPORTER_K8S_CLIENT_QPS`, `EXPORTER_K8S_CLIENT_BURST` | `50`, `100` | Kubernetes client limits |
| `RBAC_ENABLED`, `PROTECTION_PLANS_ENABLED` | set by the chart | The two [features](../../docs/CONFIGURATION.md#optional-features) |
| `ADMIN_CREDENTIAL_SECRET_NAME`, `INITIAL_ADMIN_SECRET_NAME` | set by the chart | The admin password hash and the initial password, RBAC off |
| `OIDC_TRUST_SECRET_NAME` | `telark-oidc-trust-secret` | Secret with Google's keys, RBAC on |
| `AUTH_REQUEST_WAIT_HOURS` | `24` | Wait before an unapproved auth request completes |
| `AUTH_REQUEST_RETENTION_DAYS` | `30` | Age at which an `AuthRequest` is deleted |
| `BOOTSTRAP_DEVICE_BOUND_ONLY` | `false` | Refuse [synced passkeys](../../docs/CONFIGURATION.md#device-bound-bootstrap-passkeys) for the bootstrap account |

Valkey access: [users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls).

## API

Under `/api/v1/`. Read, Write and Owner are levels on the route's scope, and Session is any signed-in user, with the handler deciding the rest. Internal is a service, and only on the routes `internal/authz/capabilities.go` lists for it ([service identities](../../docs/security/README.md#service-identities)). Deny rules: `internal/authz/requirements.go`.

| Method | Path | Access | Purpose |
|---|---|---|---|
| `GET` | `applications`, `applications/{name}` | Read | Applications |
| `PATCH` | `applications/{name}` | Write | Display name and description only, for a session |
| `POST` | `applications` | Internal | Create |
| `DELETE` | `applications/{name}` | Internal | Delete. Users go through discovery's reset |
| `GET` | `applications/{name}/rollbacks`, `applications/{name}/rollbacks/{rollbackId}` | Read | Rollbacks |
| `GET` | `snapshots`, `snapshots/{id}`, `snapshots/{id}/manifest` | Read | Snapshots, Secret values masked for sessions |
| `DELETE` | `snapshots/{id}` | Internal | Delete |
| `POST` | `internal/snapshots` | Internal | Store |
| `GET`, `POST` | `users` | Read, Write | List, create |
| `GET`, `PATCH` | `users/{id}` | Session | Own record, or others by level |
| `DELETE` | `users/{id}` | Owner | Delete |
| `GET` | `users/names` | Session | Ids to usernames, for audit fields |
| `GET` | `internal/users/by-email/{email}`, `internal/users/by-username/{username}`, `internal/users/by-identity` | Internal | Look up |
| `GET`, `POST` | `groups`, `accessroles` | Read, Write | List, create |
| `GET`, `PATCH`, `DELETE` | `groups/{id}`, `accessroles/{id}` | Read, Write, Owner | One record |
| `GET`, `POST` | `categories` | Session | List (`scope` filters), create |
| `GET`, `PATCH`, `DELETE` | `categories/{id}` | Session | One category |
| `GET`, `PATCH` | `config` | Read, Session | Settings |
| `PATCH` | `config/cluster` | Internal | Cluster facts, from discovery alone |
| `GET`, `POST` | `protectionplans` | Read, Write | List, create |
| `GET` | `protectionplans/{id}` | Read | One plan |
| `PATCH`, `DELETE` | `protectionplans/{id}` | Internal | Users edit and delete through discovery |
| `GET`, `PUT` | `internal/protectionplans/{id}/ledger` | Internal | Violation ledger |
| `GET` | `reports`, `reports/kept`, `reports/storage` | Read | All reports, those of deleted plans, space used |
| `GET`, `DELETE` | `protectionplans/{id}/reports` | Read, Owner | List, delete one |
| `GET` | `protectionplans/{id}/reports/download` | Read | `html`, `md`, `json` or `csv` |
| `POST` | `internal/reports` | Internal | Store |
| `GET`, `DELETE` | `notifications` | Session | Own list |
| `GET` | `notifications/events` | Session | Live updates (SSE), 8 streams per user |
| `DELETE` | `notifications/{id}` | Session | Delete one |
| `POST` | `notifications/read`, `notifications/{id}/read` | Session | Mark read |
| `POST` | `internal/notifications` | Internal | Send |
| `GET` | `auth/sessions` | Session | Own sessions |
| `GET`, `DELETE` | `auth/sessions/self` | Session | This session |
| `PATCH` | `auth/sessions/self` | Internal | Update |
| `DELETE` | `auth/sessions/{name}` | Session | Revoke another of one's own |
| `POST` | `internal/auth/users/{userId}/sessions` | Internal | Create |
| `POST` | `auth/admin/sessions` | Internal | Verify the `admin` password and create its session, RBAC off |
| `PUT` | `auth/admin/password` | Internal | Change the `admin` password, RBAC off |
| `GET`, `POST` | `internal/auth/passkeys` | Internal | List, store |
| `GET`, `PATCH`, `DELETE` | `internal/auth/passkeys/{credentialId}` | Internal | One passkey |
| `GET` | `internal/auth/requests/pending` | Internal | `AuthRequest` objects to run |
| `PATCH` | `internal/auth/requests/{id}/status` | Internal | Report a step |
| `GET` | `bootstrap` | Admin on `ALL` | Pin and open requests |
| `POST`, `PATCH`, `DELETE` | `bootstrap/freeze` | Internal | Start, extend, end the freeze |
| `POST` | `bootstrap/passkeys` | Internal | Co-signed add |
| `POST` | `bootstrap/requests` | Internal | Open a request |
| `POST` | `bootstrap/requests/{id}/approve`, `bootstrap/requests/{id}/cancel`, `bootstrap/requests/{id}/complete` | Internal | Settle it |
| `POST` | `bootstrap/reset` | Internal | Drop every way in |
| `GET` | `cleanup/{type}`, `cleanup/{type}/{id}` | Read on `settings` | Records being deleted |
| `PUT`, `DELETE` | `cleanup/{type}/{id}/finalizer` | Internal | Finalizers |
| `GET` | `status/live`, `status/ready` | Public | Probes |

**Guards.** Role caps, hidden administrators and the last-admin rule: [security model](../../docs/security/README.md#privilege-edits-administrator-accounts-and-deletion). Specific to these routes:

- **Plans.** A session can't write lifecycle, approval or scope fields, so approval can't be bypassed here.
- **Roles.** A role's `protection` flags block edits and deletion whoever calls. With `softDelete`, a deleted role stays stored and grants nothing. A deny rule must be `<scope>.<action>.deny` with an action in `DenyableActions`.
- **Reports.** `GET reports` filters by `planId`, `trigger`, `from`, `to` and `limit`, and `X-Total-Count` holds the count before the limit. Downloads open in the browser, so they carry `Content-Security-Policy: sandbox`.
- **Categories.** Plan categories follow `protection-plans`: Contributor creates, Owner edits and deletes. Built-in ones can't change.
- **`PATCH config`** checks each field. `excludedNamespaces` and `snapshots` need Contributor on `settings`, `ai` and `images` Owner. `oidc`, `selfRegistration` and `authAlerts` are taken only from auth.
- **Unique names.** Roles, groups, categories, usernames and emails, trimmed and case-insensitive.

**Text limits** ([how fields are checked](../../docs/security/README.md#input-validation)), in characters:

| Resource | Limits |
|---|---|
| User | `username` 3-50, `fullname` 1-100, `email` 254 |
| Group | `name` 1-100, `description` 1-300 |
| Role | `name` 1-100, `description` 1-500, `validity.durationHours` 1-8760 |
| Category | `name` 1-100 |
| Plan | `name` 1-64, `description` 512 |
| Application | `displayName` 200, `description` 1000 |
| Passkey | `deviceName` 1-64 |
| Config | `excludedNamespaces` 200 entries, `oidc.googleClientID` 256 |

## Build & run

From the repository root, since the image includes `internal/`:

```sh
go build -o /tmp/exporter ./services/exporter
go test -race ./services/exporter/...
docker build -f services/exporter/Dockerfile -t ghcr.io/telark/exporter:<version> .
```

Runs in-cluster through the [telark chart](../../charts/telark) ([install](../../docs/INSTALL.md), [contribute](../../CONTRIBUTING.md)).
