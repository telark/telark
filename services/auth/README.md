# auth service

The auth service signs people in to Telark. It handles passwordless login with WebAuthn
passkeys and Google OIDC, creates sessions, runs the bootstrap admin's auth requests, and cleans
up references when a user, group or role is deleted. It keeps no database: users, passkeys
and sessions are CRs written through exporter, and the digests of WebAuthn challenges live in Valkey.

## Architecture

```mermaid
%%{init: {"theme":"base","themeVariables":{"fontFamily":"ui-sans-serif, system-ui, -apple-system, Segoe UI, Roboto, sans-serif","fontSize":"13px","lineColor":"#94a3b8","primaryColor":"#eef2ff","primaryBorderColor":"#6366f1","primaryTextColor":"#312e81","edgeLabelBackground":"#ffffff","clusterBkg":"#f8fafc","clusterBorder":"#e2e8f0"},"flowchart":{"curve":"basis","htmlLabels":true,"nodeSpacing":48,"rankSpacing":62,"padding":12}}}%%
flowchart LR
  UI(["ui / operator"])

  subgraph auth["auth"]
    RT(routes) --> H("handlers<br/>auth · passkey · oidc")
    H --> WA(webauthn)
    H --> OI(oidc)
    CL(cleanup controller)
  end

  REDIS[("Valkey<br/>challenges · enroll tokens · cleanup streams")]
  EXP(exporter)
  GOOG{{"Google OIDC<br/>JWKS"}}

  UI -->|login / passkey| RT
  H -->|challenges| REDIS
  CL -->|cleanup jobs| REDIS
  H -->|User · Session · Passkey CRDs| EXP
  OI -.egress.-> GOOG

  classDef svc fill:#eef2ff,stroke:#6366f1,stroke-width:1.5px,color:#312e81;
  classDef peer fill:#f1f5f9,stroke:#94a3b8,stroke-width:1.5px,color:#334155;
  classDef store fill:#fff7ed,stroke:#f59e0b,stroke-width:1.5px,color:#92400e;
  classDef ext fill:#faf5ff,stroke:#a855f7,stroke-width:1.5px,color:#6b21a8;
  class RT,H,WA,OI,CL svc;
  class UI,EXP peer;
  class REDIS store;
  class GOOG ext;
```

## Responsibilities

- **Passkey auth:** WebAuthn registration and assertion (login start/finish), passkey CRUD.
- **Sign-in rate limits:** the four public starts (passkey sign-in and registration, auth request approval, Google nonce) take `RATE_LIMIT_PER_CLIENT` starts per client and `RATE_LIMIT_GLOBAL` per route a minute, counted in Redis, then 429 with `Retry-After: 60`; the client comes from `X-Forwarded-For` past `RATE_LIMIT_TRUSTED_HOPS` proxies, and a Redis outage lets the starts through ([Sign-in rate limits](../../docs/INSTALL.md#sign-in-rate-limits)).
- **Google OIDC:** token verification against Google's JWKS, fetched live (`egressAllowed` in the TelarkConfig `oidc` block) or from a pasted key set for air-gapped clusters (`OIDC_TRUST_FILE`). The token's subject picks the user; a first login with no stored subject attaches the identity by email only when exactly one user carries that email and that account has no identity yet (409 otherwise). A login that resolves to the bootstrap admin, by subject or by email, is refused (403, `the bootstrap administrator signs in with a passkey`). Full admin-config + login flow: **[OIDC.md](OIDC.md)**.
- **Sessions:** issue and validate; a sign-in answers the session only as the HttpOnly session cookie, `__Host-telark_session` when every passkey origin is https and `telark_session` otherwise (`SESSION_COOKIE_HOST_PREFIX`, set by the chart), which x-ware turns into `X-Session-Token` (the header API clients send), and logout clears it. Sessions are `Session` CRs written through exporter. An expired session is refused on use, and a user's expired sessions are deleted when that user gets a new session (there is no global sweeper). A session the exporter reports as expired (410) answers 401, never 503; only an unreachable exporter is an outage. No login path mints a session for a user being deleted or whose account is not active (403); a suspended account is told `user account is suspended`, only once its passkey or Google token has been verified. A login's last-login stamp never writes the account phase. The bootstrap account's sign-in signs for the session it opens (`internal/bootstrap/signin.go`): `login/start` makes the session and keeps its token and two times in a second cookie, `telark_signin` (`__Host-telark_signin` with the host prefix; HttpOnly, Secure, SameSite=Strict, 60 s), never in Redis, and binds them into the challenge; the finish clears it, refuses a cookie that names another session than the signed challenge, and sends the assertion as the session's `spec.proof`, which the exporter verifies against the anchor ([security model](../../docs/security/README.md#sessions)). Two sign-ins at once in one browser: the older one's finish fails and starts again.
- **Cleanup cascade:** deleting a user, group or role through the cleanup API clears every back-reference before the finalizer is dropped; a user's sessions, live enrollment link and passkeys are deleted first, so revoked access does not outlive the deletion, and its notifications are cleared once no back-reference is left (removing it from a group notifies it one last time). The route requires Owner on the scope and honors the `deleteuser` / `deletegroup` / `deleterole` deny rules; an id the exporter no longer has answers 404. A failed pass, and a worker whose stream read fails (Valkey down), is retried with exponential backoff (`RECONCILE_BACKOFF_INITIAL_SECONDS` doubling up to `RECONCILE_BACKOFF_MAX_SECONDS`, capped by `CLEANUP_XCLAIM_MIN_IDLE_SECONDS`), a job whose worker died is reclaimed once it has idled past that threshold, and the dead-letter stream is capped at 1000 entries. The sweep (every `CLEANUP_SWEEPER_INTERVAL_SECONDS`, 60 by default) also adds the cleanup finalizer to any user, group or role that lacks it; `telark uninstall` clears those finalizers once the release is removed and auth is gone, and after a plain `helm uninstall` the kubectl command in `docs/INSTALL.md` (Uninstall) does.
- **User deletion rules:** a user never deletes their own account; bootstrap users (`bootstrap: true` on the user record) are never deleted through the API (403); a caller below Admin targeting either a bootstrap user or an administrator (Admin on ALL, direct or via a group, suspended or not) is answered 404; any other Admin may delete an administrator. Internal callers are not gated here; the exporter refuses (409) a delete that would leave no active Admin.
- **Role and group deletion rules:** deleting a role, or a group, takes its levels from every holder, so each level of the role (or of every role the group assigns) must be within the caller's own on that scope or on ALL; otherwise 403 (`role <name> cannot be changed, removed or deleted: it grants <level> on <scope>, above your own level on that scope`). An Admin on ALL may delete any role or group. A role or group already gone passes to the exporter (404); internal callers are not gated here.
- **Role model:** reconcile authorization resources. OIDC and passkey self-registration always create a ReadOnly account without the `bootstrap` marker, even for the `BOOTSTRAP_ADMIN` email; bare-email passkey registration refuses that email. Only an auth request grants the bootstrap admin its Admin role and marker, and it drops any non-passkey identity from that account, so the bootstrap admin signs in with a passkey only.
- **Provisioning policy:** self-registration (the TelarkConfig `selfRegistration.enabled`, off by default, read through a cache that asks the exporter at most once every 5 seconds and keeps the last value when a read fails) gates the passkey path only; OIDC users are always auto-provisioned. A bare email opens a registration only for an account that does not exist yet, and that account is created only when the ceremony finishes with a verified passkey (an abandoned start leaves nothing behind); an existing account adds a passkey through its session or a one-time enrollment link.
- **Enrollment links for another user:** `POST auth/users/{id}/enroll-link` (201, `{token, expiresAt}`, the token shown once) and `DELETE` (revoke). Owner on users, capped like a role assignment: every level the target holds, directly or through a group, must be within the caller's own (403). Oneself (403), a hidden administrator or bootstrap account (404 below Admin on ALL, 403 for the bootstrap account otherwise), a terminating (410) or suspended (409) account are refused; revoking skips the last two. An account that already has a passkey needs the bootstrap account or Admin on ALL, and its owner is notified when the link is created and when it is used. Redis keeps only the token's SHA-256 digest (`auth:passkey:invite:<digest>`, whose account is signed with auth's signing key, `TELARK_AUTH_SIGNING_KEY`, and `auth:passkey:invite-of:<user>`, both with `ENROLL_INVITE_TTL_SEC`), one live link per user; the user's `status.invite` records issuer and expiry for display and is cleared on revoke and once a passkey is stored; opening the link only reads it, so a canceled or failed ceremony leaves it usable, and the finish that saves a passkey spends it atomically and stamps `status.inviteAcceptedAt` (Members shows "Enrolled").
- **Auth requests:** `telark auth enroll` creates an `AuthRequest` object, and auth, which holds no Kubernetes permission, gets it from the exporter. Every 5 seconds it asks `GET internal/auth/requests/pending` for the objects no run has finished, takes the run lock (`auth:request:run`, one run at a time across replicas), runs them oldest first, and reports each step with `PATCH internal/auth/requests/{id}/status` (`internal/authrequest`): `WaitingForApproval` with the approval page and the time the wait ends, `Recovering`, `LinkReady` with the enrollment link sealed to the object's `recipientKey` (an anonymous NaCl box, so only the CLI that made the key reads it), then `Completed`, `Denied`, `Canceled`, `Expired` or `Failed`. Any email but `BOOTSTRAP_ADMIN` is `Denied` before anything is read or written. Until an account is pinned, a request acts at once: it creates or promotes the account, issues the 10-minute link and waits for its passkey until the link expires. An object a stopped auth left at `Recovering` or `LinkReady` ends `Failed`. Once the bootstrap account is pinned (its first passkey), an auth request opens a request on the exporter instead of acting, recording the Kubernetes user who asked ([Recovery requests](../../docs/INSTALL.md#recovery-requests)). An object with `spec.reset` (`telark auth reset`) opens no request and waits for nothing: auth drops the pinned account's links and open ceremonies, passes the object's name to `POST bootstrap/reset`, where the exporter reads it back and removes the account's passkeys and sessions, then issues the 10-minute link as before the pin. A refusal there fails the run with no link, and a reset before the pin ends `Denied`. `POST auth/bootstrap/requests/{id}/assert/start` and `.../finish` (public, `action` `approve` or `deny`) let the pinned account decide it with a user-verified passkey assertion bound to the request and the action, and no sign-in; they create no session. Auth relays an approval's assertion, and the exporter verifies it again against the anchor. A recovery can only be denied: `approve` on one answers 409 before any challenge is stored. A passkey sign-in by the bootstrap account cancels its pending request (`signed-in`); a failed cancel never fails the sign-in. The account's own enrollment links are indexed (`auth:passkey:enroll-tokens-of:<user>`) so a recovery drops them, with its open ceremonies, while the account is frozen. The freeze is the exporter's (`bootstrap/freeze`, kept in `TelarkConfig` `status.bootstrap`): sign-in, registration, link creation and a deny answer 409, and each passkey, identity or session write of the pinned account carries the bootstrap generation auth read when its ceremony began (`X-Auth-Generation`, kept in the ceremony's signed entry), which the exporter refuses once a freeze or a completed recovery moved it. While a recovery waits for its link, the freeze names that link's digest, and only the registration the link opened (its start, finish and both writes) gets past it. Once the anchor holds a passkey, a new passkey of the pinned account is a co-signed add (`internal/bootstrap/cosign.go`): the passkey create verifies the credential, holds it for 120 s in a signed entry (`auth:bootstrap:passkey:<credentialId>`, with the time it verified it) and answers 202, except for the registration a recovery's link opened; the same assertion ceremony with `action` `add-passkey` and the credential id in place of the request id has an existing passkey sign for the held one's id, key and that time; the finish spends the entry, attaches the passkey identity and relays both to the exporter's `POST bootstrap/passkeys`, which verifies the co-sign and stores the passkey. A self-made enrollment link is spent at the 202, so a canceled co-sign uses it up. A bootstrap sign-in with a passkey saved after the wait (24 hours by default, `app.auth.request.waitHours`) of a recovery that is still open is refused (409) before any session, and cancels nothing.
- **Sign-in settings:** `PATCH auth/oidc/config`, `PATCH auth/self-registration` and `PATCH auth/alerts` are refused (403) to everyone but the bootstrap account, read from the caller's own user record (503 when it cannot be read).

## Layout

| Package | Role |
|---|---|
| `internal/routes` | HTTP route registration |
| `internal/handlers/{auth,passkey,oidc,authorization,config,cleanup,status,bootstrap}` | Request handlers per domain |
| `internal/authrequest` | The auth request loop: polls the exporter for pending `AuthRequest` objects, runs them (first enrollment, recovery, replacement), seals the link and reports each step |
| `internal/bootstrap` | Auth request approval ceremony, the co-signed add, the bootstrap sign-in's session proof, the sign-in cancel and the refusal of a stopped recovery's passkey |
| `internal/ratelimit` | Rate limit middleware on the public sign-in starts |
| `internal/helpers/{webauthn,oidc,auth,redis,shared}` | WebAuthn/OIDC logic, Redis access, shared helpers |
| `internal/controllers/cleanup` · `internal/coordination/cleanup` | Deletion cleanup reconciler (sessions, passkeys, enrollment links, notifications and back-references of deleted users, groups and roles) + its coordination |
| `internal/clients` | Exporter REST client wrappers |
| `internal/authz` | Per-route authorization requirements |

## Dependencies

- **Shared packages:** `data` (auth types, errors), `rest` (exporter client, router, server), `x-ware` (Redis, authz, CORS). **No `kcore`**: auth never touches the K8s API directly; all CRD access is through exporter.
- **Infrastructure:** Valkey (WebAuthn challenge digests, OIDC nonces, enrollment token digests, sign-in rate limit counts, cleanup streams).
- **Peers:** persists CRs through **exporter**; verifies tokens against **Google OIDC** (external, optional egress).

## Configuration

Full reference: [chart README](../../charts/telark/README.md#servicesauthenv). Key vars:

| Variable | Default | Description |
|---|---|---|
| `RP_NAME` | required | WebAuthn relying-party display name |
| `RP_ID` / `RP_ORIGIN` | empty | WebAuthn relying-party id / allowed origins; when empty, both are resolved from the request host |
| `ENROLL_INVITE_TTL_SEC` | `3600` | Lifetime of an enrollment link created for another user (an auth request's link always lives 10 minutes); a zero, negative or malformed value keeps the default |
| `CHALLENGE_TIMEOUT` / `SESSION_EXPIRY` | `60` (s) / `24` (h) | Challenge / session TTLs |
| `BOOTSTRAP_ADMIN` | required | The bootstrap admin's email, enrolled and recovered through auth requests (`telark auth enroll`); auth refuses to start without it |
| `AUTH_REQUEST_WAIT_HOURS` | `24` | Hours an auth request waits with no bootstrap sign-in before it completes on its own (`app.auth.request.waitHours`); anything but a whole number of hours, at least 1, stops auth at start |
| `OIDC_TRUST_FILE` | `/etc/telark/oidc/googleJwkJson` | Pasted Google JWK set, mounted from the Secret `telark-oidc-trust-secret`; re-read when it changes |
| `REDIS_DB` | `0` (chart: `1`) | Redis DB index |

The Redis client signs in to Valkey as `REDIS_USERNAME` (chart: `auth`, a user limited to this service's key prefixes) with
`REDIS_PASSWORD` (the key `auth` of the `telark-valkey-users` Secret), and over TLS when `REDIS_TLS_ENABLED=true`, with
`REDIS_TLS_CA_FILE` as the only trust root ([Valkey users and TLS](../../docs/INSTALL.md#valkey-users-and-tls)).

The Google client id, the egress mode, self-registration and auth alerts are not env vars: they live in the TelarkConfig (`oidc`, `selfRegistration`, `authAlerts`), set through `PATCH auth/oidc/config` ([OIDC.md](OIDC.md)), `PATCH auth/self-registration` (`{"enabled": true}`) and `PATCH auth/alerts` (`{"notifyAdmins": false}`). The cleanup tunables (`RECONCILE_*`, `CLEANUP_*`) take positive integers; a malformed, zero or negative value falls back to its default with a warning.

## API

REST under `/api/v1/auth/`: login `start`/`finish`, `logout`, passkeys (`GET`/`POST auth/passkeys`,
`GET`/`PATCH`/`DELETE auth/passkeys/{credentialId}`, `auth/passkeys/enroll-link`), enrollment links
for another user (`POST`/`DELETE auth/users/{id}/enroll-link`), OIDC login and config, the
self-registration toggle (`PATCH auth/self-registration`), the auth alerts switch
(`PATCH auth/alerts`), permissions, and the deletion cascade
(`DELETE auth/{users,groups,accessroles}/{id}`); status
probes at `/api/v1/status/{live,ready}`. Passkey and session-scoped calls require the session
(the cookie, or the `X-Session-Token` header), except `POST auth/passkeys`, which also finishes a registration opened
by `register/start` (with an enrollment token or a bare email) and requires `X-Device-Name` and
`X-Device-Type`; for the pinned bootstrap account once its anchor holds a passkey, it answers 202
`{credentialId, action: "add-passkey"}` and saves nothing until the co-sign. `PATCH`/`DELETE auth/passkeys/{credentialId}` relay the exporter's refusal: 404
for an unknown credential or another account's (indistinguishable), 400 for the last passkey. A request body over 1 MiB answers 413. Every 403 auth itself refuses carries a stable `code` beside its `message` (for example `enroll_link_recovery`, `account_suspended`, `self_delete`; the list is `Refusal*` in `internal/constants/strings.go`), so clients branch on the code, not the wording. auth
stores passkeys and sessions (`Passkey`, `Session` CRs) through the exporter's `internal/auth/*` routes.

**Input limits** (characters, not bytes; checked before any write, a refusal is a 400 naming the field):

| Input | Rule |
|---|---|
| login and register `email` | trimmed, at most 254, a bare address: the `Name <a@b>` and `<a@b>` forms are refused (`invalid email`) |
| `X-Device-Name`, passkey `deviceName` (`PATCH`) | trimmed, 1–64, no control or invisible character; empty is refused on `PATCH` too |
| passkey `lastUsedTimestamp` | set by auth at each sign-in; a `PATCH` that sends it is refused |
| session `deviceMetadata.*` | browser-filled, so never refused: each value is cleaned and cut to 256 |
| derived full name (self-registration, Google) | never refused: letters, marks, space, `'`, `.` and `-` kept, cut to 100; the Google `name`, else the email local part, else `User` |
| `PATCH auth/oidc/config` `googleClientID`, `googleJwkJson` | client ID trimmed, at most 256, no whitespace, ends in `.apps.googleusercontent.com`; key set at most 64 KiB |

Limits live in `internal/constants/config.go`; the check is the shared `internal/data/text`.

## Build & run

```sh
# from the repo root: the image builds the service together with internal/
go build ./services/auth
docker build -f services/auth/Dockerfile -t ghcr.io/telark/auth:<version> .
```

Runs in-cluster via the [telark chart](../../charts/telark); see [INSTALL](../../docs/INSTALL.md)
and [CONTRIBUTING](../../CONTRIBUTING.md).
