# auth service

Sign-in for Telark: the built-in `admin`'s password (`features.rbac.enabled` off, the default) or, with it on, WebAuthn passkeys and Google OIDC; the other mode's routes answer 403 ([modes](../../docs/security/README.md#modes)). It issues sessions, runs the bootstrap admin's auth requests, and clears every reference to a deleted user, group or role. It has no database and no Kubernetes permission: users, passkeys and sessions are custom resources written through the [exporter](../exporter).

## Architecture

```mermaid
flowchart LR
  UI([ui / API client]) -->|sign-in, deletions| A[auth]
  A -->|users, sessions, passkeys| E[exporter]
  E -->|pending auth requests| A
  A <-->|challenges, links, rate limits, cleanup jobs| V[(Valkey)]
  A -.->|signing keys, optional| G{{Google}}
```

## Responsibilities

- **Passkeys.** Registration, sign-in and management. A registration needs a session, a one-time enrollment link or, with self-registration on, the email of no existing account ([who may open one](../../docs/security/README.md#who-may-open-a-registration)).
- **Google OIDC.** Verifies ID tokens locally and provisions ReadOnly accounts. Flow and trust modes: [OIDC.md](OIDC.md).
- **Sessions.** Created only by a sign-in, and answered only as an HttpOnly cookie so that no script reads the token ([sessions](../../docs/security/README.md#sessions)). An expired session is a 401. Only an unreachable exporter is a 503.
- **Enrollment links.** One live link per user. Opening a link doesn't spend it, saving a passkey does ([invites](../../docs/security/README.md#invites)).
- **Auth requests** (`internal/authrequest`). Polls the exporter every 5 s for the `AuthRequest` objects that `telark auth enroll` and `telark auth reset` create, runs one at a time across replicas, and reports each step back ([operator view](../../docs/CONFIGURATION.md#authrequest-objects), [protocol](../../docs/security/README.md#the-request-object)).
- **Bootstrap ceremonies** (`internal/bootstrap`). Collects the pinned account's passkey assertions for a session, an approval or a [co-signed passkey](../../docs/security/README.md#the-co-signed-add) and relays them to the exporter.
- **Deletion cascade.** Revokes a deleted user's sessions, link and passkeys first, so access never outlives the deletion, then clears back-references, then drops the finalizer. Failed passes retry with backoff. A 60 s sweep adds the finalizer to any record that lacks it.

Rules a change must keep:

- The exporter verifies every bootstrap proof itself, so auth's word alone never approves, pins or resets anything.
- Each passkey, identity or session write for the pinned account carries the `X-Auth-Generation` read when the ceremony began, so a [freeze](../../docs/security/README.md#the-freeze-and-its-fence) stops ceremonies in flight.
- Only an auth request grants the Admin role and the `bootstrap` marker. Self-registration and OIDC never do, even for the bootstrap email.
- The sign-in settings (OIDC, self-registration, alerts) answer only the bootstrap account, because whoever sets the trusted keys can sign in as anyone.
- A token or challenge is stored as a digest, never in clear, because Valkey is untrusted.
- A role or group deletion removes its levels from every holder, so it is capped at the caller's own level. Auth checks this because the exporter sees an internal call.
- A suspended account learns so only after its passkey or Google token verifies, so the answer reveals nothing to a stranger.

## Dependencies

- **Shared packages:** `api`, `x-ware`. Never `kcore`, since custom resources go through the exporter.
- **Peers:** the exporter, and Google when egress is allowed.
- **Valkey:** its own database (`REDIS_DB`, `1` in the chart) and these keys, all short-lived but the streams:

| Key | Holds |
|---|---|
| `auth:webauthn:challenge:*`, `auth:bootstrap:assert:*`, `auth:oidc:nonce:*` | open ceremonies |
| `auth:bootstrap:passkey:*` | a new bootstrap passkey waiting for its co-sign |
| `auth:passkey:enroll-token:*`, `auth:passkey:enroll-tokens-of:*` | a user's own links |
| `auth:passkey:invite:*`, `auth:passkey:invite-of:*` | links for another user |
| `auth:ratelimit:*` | sign-in starts per client and route |
| `auth:request:run` | the one-run lock |
| `auth:cleanup:<type>` | deletion streams, one per type, with a dead-letter stream |

## Configuration

Every variable: [chart README](../../charts/telark/README.md#servicesauthenv). The ones an operator changes:

| Variable | Default | Description |
|---|---|---|
| `RBAC_ENABLED`, `PROTECTION_PLANS_ENABLED` | required | The two [features](../../docs/CONFIGURATION.md#optional-features), read once at start. An unparsable value stops auth |
| `BOOTSTRAP_ADMIN` | required with RBAC on | The bootstrap admin's email |
| `RP_NAME` | required | Name a browser shows for the passkey |
| `RP_ID`, `RP_ORIGIN` | request host | Passkey domain and allowed origins |
| `SESSION_EXPIRY` | `24` | Session lifetime in hours |
| `ENROLL_INVITE_TTL_SEC` | `3600` | Lifetime of a link for another user. An auth request's link always lives 10 minutes |
| `AUTH_REQUEST_WAIT_HOURS` | `24` | Wait before an unapproved auth request completes. An invalid value stops auth at start |
| `RATE_LIMIT_PER_CLIENT`, `RATE_LIMIT_GLOBAL`, `RATE_LIMIT_TRUSTED_HOPS` | see link | [Sign-in rate limits](../../docs/CONFIGURATION.md#sign-in-rate-limits) |
| `CLEANUP_WORKERS_PER_TYPE` | `2` | Deletion workers per type |

Valkey access: [users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls). The Google client, self-registration and alerts live in the `TelarkConfig`, set through the routes below.

## API

Under `/api/v1/`. Levels and deny rules: `internal/authz/requirements.go`.

| Method | Path | Purpose |
|---|---|---|
| `GET` | `auth/config` | Public sign-in options |
| `POST` | `auth/login/start`, `auth/login/finish` | Passkey sign-in |
| `POST` | `auth/login/password` | Password sign-in of the built-in `admin`, RBAC off only |
| `PUT` | `auth/admin/password` | Change that password (12 to 72 bytes), RBAC off only |
| `POST` | `auth/logout` | End the session, clear the cookie |
| `POST` | `auth/register/start` | Open a registration by link or email |
| `GET`, `POST` | `auth/passkeys` | List, save a passkey |
| `GET`, `PATCH`, `DELETE` | `auth/passkeys/{credentialId}` | Read, rename, remove |
| `POST` | `auth/passkeys/enroll-link` | Link for the caller's other device |
| `POST`, `DELETE` | `auth/users/{id}/enroll-link` | Issue or revoke a link for another user |
| `POST` | `auth/oidc/google/nonce`, `auth/oidc/google/callback` | Google sign-in |
| `PATCH` | `auth/oidc/config`, `auth/self-registration`, `auth/alerts` | Sign-in settings, bootstrap account only |
| `POST` | `auth/bootstrap/requests/{id}/assert/start`, `auth/bootstrap/requests/{id}/assert/finish` | Approve, deny or co-sign with a bootstrap passkey, no session |
| `GET` | `auth/permissions` | The caller's grants |
| `DELETE` | `auth/users/{id}`, `auth/groups/{id}`, `auth/accessroles/{id}` | Delete with cascade |
| `GET` | `status/live`, `status/ready`, `status/health` | Probes |

- `POST auth/passkeys` requires `X-Device-Name` and `X-Device-Type`. It answers 202 for the pinned account and saves nothing until the co-sign.
- A 403 raised by auth carries a stable `code` (`Refusal*` in `internal/constants/strings.go`). Clients branch on it, not on the message.
- Text fields follow the shared [input validation](../../docs/security/README.md#input-validation).

## Build & run

From the repository root, since the image includes `internal/`:

```sh
go build -o /tmp/auth ./services/auth
go test -race ./services/auth/...
docker build -f services/auth/Dockerfile -t ghcr.io/telark/auth:<version> .
```

Runs in-cluster through the [telark chart](../../charts/telark) ([install](../../docs/INSTALL.md), [contribute](../../CONTRIBUTING.md)).
