# Security model

How Telark authenticates people and services, authorizes each request, and what it may do in the cluster. Every statement points at the code that implements it; when the code changes, this page changes in the same diff. Vulnerability reporting is in [SECURITY.md](../../SECURITY.md). Paths starting `x-ware/`, `data/` or `rest/` are in the shared Go packages under `internal/`.

## Trust boundaries

| Boundary | Credential | Enforced by |
|---|---|---|
| Browser → auth, discovery, exporter, analyzer | the session cookie (HttpOnly, Secure, SameSite=Strict), `__Host-telark_session` when every passkey origin is https and `telark_session` otherwise, which the service turns into `X-Session-Token`; API clients send that header | `x-ware/authz/handler.go` in every Go service; `SessionCookie` and `services/analyzer/api/authz.py` in the analyzer |
| Service → service | the calling pod's own ServiceAccount token (audience `telark`, 10 minutes) in the `X-Service-Token` header | the same middleware in the exporter and discovery: the API server reviews the token (TokenReview), and the receiver's capability map decides which routes that service may call ([Service identities](#service-identities)) |
| discovery, registry reader → image scanner | an HMAC-SHA256 signature over the method, the path and query, the body and the time, good for 2 minutes, keyed by `TELARK_SCANNER_SIGNING_KEY` in the `X-Scanner-Signature` header | the scanner itself (`x-ware/authz/request.go`), because it has no Kubernetes identity to run a TokenReview with |
| Service → Kubernetes API | the service's own ServiceAccount | chart RBAC, see [Kubernetes privileges](#kubernetes-privileges) |
| Anyone → Telark CRDs directly | Kubernetes identity | CRD write guard (`app.security.crdGuard`), on and enforcing by default |
| Operator → `AuthRequest` (`telark auth enroll`, `telark auth reset`) | Kubernetes identity holding the `telark-auth` ClusterRole, and for a reset the `authrequests/reset` right | Kubernetes RBAC and the admission policy `telark-auth-request`, always on, see [Kubernetes privileges](#kubernetes-privileges) |
| Workload changes → cluster | Kubernetes identity | Kyverno policies rendered from active protection plans |
| Services → Valkey | one ACL user per service (`REDIS_USERNAME`, `REDIS_PASSWORD` from a chart-generated Secret), over TLS when `valkey.tls.enabled` | Valkey itself: each user reaches only its service's keys ([Valkey](#valkey)), the chart refuses `valkey.auth.enabled=false`, and its NetworkPolicy admits the client pods only; still treated as untrusted: authorization cache entries, the auth entries that decide who registers a passkey, and the queued webhook events are HMAC-signed |
| discovery, notifier → NATS | user and password from a chart-generated Secret | NATS server authorization in `charts/telark/values.yaml` (`nats:`) |
| analyzer → Ollama | none | `templates/shared/ollama-networkpolicy.yaml`: only analyzer pods reach port 11434 |
| auth → Google (optional) | none; Google's JWKS verifies ID tokens | only when `TelarkConfig.oidc.egressAllowed` is set |
| notifier → webhook targets (optional) | an HMAC-SHA256 signature per delivery, keyed by the target's `whsec_` secret (Standard Webhooks) | the receiver's check; the notifier's dial-time address guard refuses loopback and link-local always, and private addresses unless the target sets `allowPrivate` ([CONFIGURATION.md](../CONFIGURATION.md#webhooks)) |

The chart exposes only the UI through Ingress or HTTPRoute (`templates/shared/ingress.yaml`, `httproute.yaml`: path `/` to `services.ui`). How the UI reaches the service APIs is defined in [`ui/`](../../ui/).

**The release namespace is the outer boundary.** Anyone who holds any of these on it can act as any Telark user, and Telark cannot tell those actions from the user's own:

- `helm upgrade` of the release: it sets the images, the guard and the admission policies;
- `pods/exec`, `pods/attach` or an ephemeral container in a pod of the release namespace, which the policy `telark-pod-exec` keeps to `app.security.exec.allowedUsers`: a shell in a Telark pod holds its ServiceAccount token, its signing key and its memory ([Kubernetes privileges](#kubernetes-privileges));
- the create of a pod or workload that runs under a Telark ServiceAccount, which namespace `edit` includes: the kubelet mints that service's token for it ([Service identities](#service-identities));
- Secret read, together with a way into Valkey: the auth signing key and auth's Valkey password forge the entries that decide who registers a passkey ([Not provided by the code](#not-provided-by-the-code));
- an entry in the CRD-guard allowlist (`app.security.crdGuard.extraAllowedUsers`): the guard then lets it write `Session`, `User` and `AccessRole` resources directly.

The last two don't reach the pinned bootstrap account once its anchor holds a passkey: its new passkeys and its sessions need a signature of one of its anchored passkeys, which the exporter checks itself ([the anchor](#the-anchor)). The first three still do, since they can run code as the exporter.

Give these rights to cluster operators only, and turn on Kubernetes audit logging for the release namespace, covering at least `pods/exec`, Secret reads and writes (Helm stores its releases in Secrets) and writes to `telark.io` resources. A `pods/exec` or the create of an `AuthRequest` shows in the Kubernetes audit log only when audit logging is on, and a managed control plane such as EKS ships with it off. Without it, an auth request leaves only its `AuthRequest` object, which names who asked in `spec.requestedBy` and is deleted after 30 days, the exporter's log lines for each request change, its notices and the request in `TelarkConfig`.

## Authentication

Unprefixed paths in this section are under `services/auth/internal/`. Every auth route refuses a request body over 1 MiB with 413 (`helpers/shared/http.go`).

### Sign-in rate limits

Four public starts store a Redis key before the caller proves anything, so `ratelimit/` limits them in fixed one-minute windows in Redis ([CONFIGURATION.md](../CONFIGURATION.md#sign-in-rate-limits)):

- **The starts**: passkey sign-in (`POST auth/login/start`), passkey registration (`POST auth/register/start`), the auth request approval (`POST auth/bootstrap/requests/{id}/assert/start`, one route whatever the id) and the Google nonce (`POST auth/oidc/google/nonce`). Finishes, logout and every other route are not limited.
- **The limits**: `RATE_LIMIT_PER_CLIENT` per client (default 30) and `RATE_LIMIT_GLOBAL` per route over all clients (default 3000), then **429** with `Retry-After: 60`. The route's count is read first, so a start refused at it writes no client count, and a start refused by its client's limit spends none of the route's.
- **The client** is the `X-Forwarded-For` entry `RATE_LIMIT_TRUSTED_HOPS` from the right (the ui's nginx appends its peer; the chart sets 1 with an ingress or gateway, else 0), the peer address without one, and a whole /64 for IPv6.
- **Order and outages**: the limit runs after the authz middleware, so a request it refuses (CSRF) never counts. It fails open: without Redis the start fails at its own write.

### Sessions

- **Creation.** Only `CreateUserSession` (`helpers/auth/session.go`) creates one, after a passkey login (`handlers/auth/login.go`) or an OIDC callback (`handlers/oidc/callback.go`). Registration alone creates none, and a non-active account gets none.
- **Token.** 32 bytes from `crypto/rand`, base64url (`helpers/shared/token.go`), valid `SESSION_EXPIRY` hours (default 24, `constants/config.go`) with no sliding refresh. API clients send it in the `X-Session-Token` header (`data/constants/headers.go`), never in a query parameter.
- **Cookie.** A sign-in answers the token only as the session cookie (`SetSessionCookie`), never in the body: `HttpOnly` (no script reads it), `Secure` (auth can't see the browser's scheme behind nginx), `SameSite=Strict`, `Path=/`, host-only, and `Max-Age` up to the session's expiry.
- **Cookie name.** `__Host-telark_session` when every `app.auth.passkey.origin` entry starts with `https://`, else `telark_session`. The chart decides and passes `SESSION_COOKIE_HOST_PREFIX` to every API service, which then reads that one name only (`x-ware/authz` `SessionCookieName`, the analyzer's `SESSION_COOKIE`).
- **Storage.** A `Session` CR named `session-<sha256(token)>` (`data/auth/session.go`). The exporter blanks the raw token before persisting (`services/exporter/internal/utils/auth/session/extract.go`) and rejects a raw token in a path (`name.go` there): clients address a session by that name or by `self`.
- **End.** Logout deletes the session, clears the cookie and always answers 200 (`handlers/auth/logout.go`). Expired sessions are purged per user whenever that user gets a new session (`services/exporter/internal/utils/auth/session/cleanup.go`); there is no global sweeper.

#### The bootstrap account's sessions

The pinned account's sign-in signs for the session it opens (`bootstrap/signin.go`, `services/exporter/internal/bootstrap/proof.go`). So a session of that account written straight to the API server, or created on auth's word, resolves to nobody, and the sessions a passkey signed in end at their next request once it leaves the anchor.

- **Start.** Auth makes the session, its token and its two times, at `login/start` and keeps it until the finish in a second cookie, `telark_signin` (`__Host-telark_signin` with the host prefix; HttpOnly, Secure, SameSite=Strict, 60 seconds), never in Redis. The challenge ends in the SHA-256 binding of the session's name, `sign-in` and its two times (`BindingOf` in `data/auth/webauthn.go`).
- **Finish.** It clears the cookie, refuses one that names another session than the signed challenge, and sends the assertion with the session as `spec.proof`. Two sign-ins at once in one browser share the cookie: the older one's finish fails and starts again.
- **Create.** The exporter creates the session only when the proof is a valid assertion of an anchored passkey for that binding, read on the API server's status, and its start is within 5 minutes of the exporter's clock (403 otherwise).
- **Each use.** Each time the exporter turns the session into an identity it checks the proof again on the API server's status: an unproven session answers as expired (410), and a status it can't read as a fault. Its `TelarkConfig` mirror only lets a session without a proof, of an account the mirror doesn't pin, through with no API server call. Every service resolves sessions through the exporter, so each inherits this.
- **Times.** Both checks hold the session's times to auth's: it lasts at most auth's `SESSION_EXPIRY` hours, which the chart passes to the exporter too, and starts no more than 5 minutes ahead of the exporter's clock.
- **Two gaps.** After a replacement completes, the new pinned account's sessions from before carry no proof and resolve until the mirror shows the new pin. Discovery's 30-second cache ([below](#where-each-service-resolves-sessions-and-grants)) keeps a revoked session working on its routes that long.
- **Reads.** Neither the session read nor the device list returns `spec.proof`, which stays in the stored object.
- **A refusal at the finish** answers 403 with the code `bootstrap_session_unproven`, for one of four causes: the passkey isn't in the anchor, it can be synced while `app.auth.bootstrap.deviceBoundOnly` is on, the clocks of auth and the exporter are more than 5 minutes apart, or the exporter's `SESSION_EXPIRY` is below auth's. Auth's WARN line carries the account's identity hash and the exporter's reason. Any other refusal of the create stays a 500.

### Passkeys (WebAuthn)

- **Library and relying party.** `github.com/go-webauthn/webauthn`, with `RP_ID`, `RP_ORIGIN` (comma-separated), `RP_NAME` and `CHALLENGE_TIMEOUT` (`config/config.go`). An empty `RP_ID` or `RP_ORIGIN` is derived from the request's forwarded host, host or origin headers (`helpers/webauthn/webauthn.go`), so production installs set both (`app.auth.passkey.id` and `origin`). The relying-party instance cache is bounded (`MaxWebAuthnInstances`) and rebuilt when a burst of distinct hosts fills it. WebAuthn needs `https://` or `http://localhost` ([INSTALL.md](../INSTALL.md#access-the-dashboard)).
- **Verification.** go-webauthn verifies every registration (`FinishRegistration` in `helpers/webauthn/webauthn.go`) against the credential parameters the ceremony offered: the ceremony type, the challenge, an allowed origin, the relying-party hash, the user-present flag, the public key and its algorithm, the attested credential id and the attestation statement. A credential it refuses is not registered; there is no fallback parser.
- **Storage.** Credentials are `Passkey` CRs written through the exporter's Internal passkey routes (`internal/auth/passkeys`); users reach their own through auth's `auth/passkeys/{credentialId}`. Only the COSE public key is stored, and a key stored before 0.1.2 with the extension outputs that followed it in the authenticator data still signs in.
- **Reads.** Auth reads an account's passkeys with `Cache-Control: no-cache`, past the exporter's Redis response cache, as it reads every authorization input: a cached list would keep a revoked passkey, or one written into Redis, signing in.

#### Challenges and enrollment tokens

- **A challenge is single-use.** Each ceremony has its own Redis key with a short TTL, named by its challenge's SHA-256 digest (`auth:webauthn:challenge:<user>:<digest>`) and holding the bootstrap generation the ceremony started under, signed like the entries below. A finish spends (`GETDEL`) only the key its signed client data names, so a failed or replayed assertion restarts the ceremony (`helpers/webauthn/challenge.go`).
- **Ceremonies don't disturb each other.** Another start or a stray finish for the same account neither replaces nor spends a ceremony, so nobody without a credential can keep an account from signing in.
- **Redis holds no challenge**, only its digest: whoever reads it during a ceremony can't answer that challenge before the browser does.
- **An enrollment token is single-use too**, but `register/start` only reads one and stores its digest with the ceremony; the finish spends it atomically after the credential verifies and before anything is written (`helpers/auth/enroll.go`). A canceled or failed ceremony leaves the link usable, and only one of the ceremonies a link opened can save a passkey. A finish whose token is gone (used, revoked, replaced or expired) gets the answer a refused start gets and writes nothing.
- **The raw token** exists only in the answer that created it (for an auth request, only in the link auth seals into the `AuthRequest` status). Redis is untrusted, so it stores only the token's SHA-256 digest, and no log line carries the token. Links carry it in the URL fragment (`#enroll=`), which browsers never send to a server, so no access log or `Referer` header sees it; the UI still reads links that carry it in the query (`?enroll=`).

#### Signed registration entries

Every Redis entry that decides who registers a passkey is signed (`helpers/redis/signed.go`, `x-ware/authz/signing.go`): enrollment tokens and invites, a ceremony's owner and the enrollment-token digest stored with it, pending self-registrations, and a bootstrap passkey held for its co-sign.

- The entry holds its value with an expiry, HMAC-SHA256 signed with auth's own key (`TELARK_AUTH_SIGNING_KEY`, from the Secret `telark-auth-signing-key`, mounted in auth alone) and bound to its Redis key. The Lua script that spends a token returns the stored entry, and Go verifies it.
- An entry that doesn't verify (planted, edited, copied under another key, expired, stored before 0.2.0, or signed with the shared service token before 0.3.0) reads like no entry at all: a link gets the answer an unknown link gets, and a finish fails before anything is written.
- So writing to Redis enrolls no passkey on an account, the bootstrap one included, and turns no pending self-registration into an Admin.

#### Who may open a registration

- **Three ways in** (`helpers/auth/passkey.go`): a session (own account); a one-time enrollment token (the user's own link for another device, or an invite); or, while self-registration is on, a bare email naming no existing account, created only when the registration finishes.
- **A bare email** never enrolls an existing account, with or without passkeys (a failed passkey lookup counts as "has passkeys"), nor the `BOOTSTRAP_ADMIN` email, which only an [auth request](#users-groups-roles-and-the-bootstrap-admin) enrolls.
- **Self-registration** (`TelarkConfig` `selfRegistration.enabled`, off by default): auth caches it, asking the exporter at most every 5 seconds; a failed read keeps the last value (initially off), and the public `GET auth/config` serves only the cached value (`config/telarkconfig.go`). Only the bootstrap admin can turn it or SSO on, and auth refuses to start without one (`config/bootstrap.go`).

#### Invites

An invite is an enrollment link for another user (`POST`/`DELETE auth/users/{id}/enroll-link`; `GuardEnrollLinkIssue`/`Revoke` in `authz/guard.go`; `helpers/auth/enroll.go`).

- **Who may issue one.** The holder can sign in as the target, so issuing is capped like a role assignment: Owner on `users`, and every level the target holds, directly or through a group, within the caller's own on that scope (403).
- **Refused targets.** The caller's own account (403); an administrator or bootstrap account for a caller below Admin on `ALL` (404, like a missing id); the bootstrap account for everyone else (403, an auth request only); a terminating account (410); a suspended one (409).
- **Recovery.** A link for an account that already has a passkey is an account recovery: it needs the bootstrap account or Admin on `ALL`, and the account is notified when the link is created and when a passkey is added through it.
- **One link per account is live.** A new one revokes the previous in the same Redis script, and revoking deletes it. Any stored passkey closes a pending invite, so a link issued while the account had no passkey cannot add a second one later. An unknown, replaced, used, revoked or expired link, or one whose account is deleted or being deleted, gets the same answer.
- **Expiry.** The Redis TTL and the expiry signed into the entry (`ENROLL_INVITE_TTL_SEC`, default one hour; always 10 minutes for an auth request) are the authority. The user record's `status.invite` (issued, expires and issuer, none for an auth request) is display only and written by auth alone (the exporter refuses it from a session).

#### Auth request approvals

The public `POST auth/bootstrap/requests/{id}/assert/start` and `.../finish`, with `action` `approve` or `deny`, decide an open [auth request](#the-auth-request) (`services/auth/internal/bootstrap/approval.go`). They need no session, because a sign-in would cancel the request.

- **Binding.** The challenge is 32 random bytes followed by the SHA-256 of `telark-bootstrap-request-v1`, the request id and the action, NUL-joined; Redis holds its digest in the key `auth:bootstrap:assert:<id>:<digest>`.
- **Finish.** It spends the key, checks that the signed challenge carries this request and this action, and verifies a user-verified assertion by one of the pinned account's passkeys. So no session or earlier assertion counts, another request's assertion or a replay is refused, another account's passkey is refused whatever user handle it carries, and a Redis writer can't turn a deny into an approval.
- **Approve.** The exporter verifies an approval again itself (`Approve` in `services/exporter/internal/bootstrap/requests.go`): a user-verified assertion of an anchored passkey for the same binding, checked on the status its write replaces, so auth's word approves nothing (403). An approval creates no session and stamps no `lastLoginAt`.
- **Deny.** It needs no such proof, since it only cancels, as a sign-in does. While an auth request holds the account frozen, a deny answers 409 at its start and its finish, so a run ends the way it began.
- **A recovery can only be denied**: its `approve` start answers 409 before any challenge is stored, and the exporter refuses to approve one too.

### OIDC (Google)

- Configured at runtime in the `TelarkConfig` CR `default` (`oidc`: enabled, client ID, egress switch), re-read on every callback. The optional JWK set is the trust anchor, so it lives outside the CR in the Secret `telark-oidc-trust-secret` (key `googleJwkJson`): the exporter writes it, auth reads it as a mounted file (`OIDC_TRUST_FILE`, re-read on change; other replicas see a new value after the kubelet sync, about a minute), and a dedicated admission policy lets only the exporter (and `extraAllowedUsers`) write it ([OIDC.md](../../services/auth/OIDC.md)).
- The UI posts a Google ID token, which auth verifies locally: the RSA signature against Google's keys (fetched and cached only in process memory when egress is allowed, else the configured JWK set; never in Redis), `aud` = client ID, `iss` = `https://accounts.google.com`, `exp`, a single-use nonce from Redis, and `email_verified` (`helpers/oidc/google.go`, `helpers/oidc/nonce.go`, `handlers/oidc/callback.go`). No code exchange, no client secret.
- Changing the OIDC settings (`PATCH auth/oidc/config`, Admin on `settings` plus the `settings.editoidcconfig.deny` rule) the self-registration toggle (`PATCH auth/self-registration`) or the auth alerts switch (`PATCH auth/alerts`) also takes the bootstrap account, read from the caller's own user record rather than its grants, because whoever controls the trust anchor can mint a login for any user (`handlers/oidc/config.go`, `GuardBootstrapCaller`). The exporter accepts these settings only from the one service listed on `PATCH config`, auth, so neither a session nor another service's token can write them past auth.
- Users are matched by provider, issuer and subject, then by a unique email of an account with no identity yet; an ambiguous email, or one whose account already signs in another way, gets 409, and an unknown one creates the user whatever the self-registration setting (`handlers/oidc/provision.go`). Stored emails are not verified, so a Google subject never attaches to an account that already has a passkey or another provider. The bootstrap account is passkey only, even before its first enrollment: a login that resolves to it, by email or by a Google subject bound before its promotion, gets 403 and the reserved-email message (`handlers/oidc/callback.go`).

### Service identities

- **The token.** Every service pod but ui (`services.ui.serviceToken: false`; nginx only proxies) and the image scanner mounts a projected token of its own ServiceAccount, audience `telark`, valid 10 minutes and rotated by the kubelet, at `/var/run/secrets/telark.io/serviceaccount/token` (`TELARK_SERVICE_TOKEN_FILE`, `templates/_deployment.tpl`). auth and notifier get it too, though they mount no Kubernetes API token. Its audience keeps the API server from taking it as a credential for the Kubernetes API. Outgoing `rest` clients and the analyzer read the file on each call and send it as `X-Service-Token` (`rest/clients/shared/servicetoken.go`, `services/analyzer/core/exporter.py`). No Secret holds a token, and no two services share one.
- **The check** (`x-ware/authz/servicetoken.go`): the exporter and discovery send each token to the API server's TokenReview with audience `telark`, require that audience in the answer, and map the user it names, `system:serviceaccount:<release namespace>:<ServiceAccount>`, to a service through `TELARK_SERVICE_CALLERS`, which the chart renders and which follows `serviceAccount.name`. A token of another namespace, ServiceAccount or audience is 401, and so is every service token at auth, which verifies none. A verdict, a refusal included, is cached by the token's SHA-256 for at most 60 seconds (1,024 entries at most), so a deleted pod's token stops working within a minute; a review that fails answers 503 and is not cached. A receiver whose list gives one ServiceAccount to two services refuses to start. The exporter's ClusterRoleBinding `telark-exporter-service-auth-delegator` to `system:auth-delegator`, and `create` on `tokenreviews` in discovery's ClusterRole, allow the reviews.
- **The capability map** (`Callers` in `services/exporter/internal/authz/capabilities.go` and `services/discovery/internal/authz/capabilities.go`): each receiver lists, per route, the services that call it. A verified service on a route that doesn't list it gets 403 before the handler, and so does every service on a route that lists none. Only on a listed route is the caller Internal: its `X-User-ID` names the acting user, the ceremony stamp (`X-Auth-Generation`, `X-Auth-Link`) is kept, and the guards' exemptions for Internal callers apply.
  - **On the exporter**, auth calls the user, group, role, session, passkey, bootstrap, auth request, cleanup, config and notification routes it uses; discovery the application, snapshot, report, plan, category and notification routes, the config read, the `config/cluster` write and the authorization reads; the notifier creates and patches applications; the analyzer reads the config, applications, plans and categories.
  - **Discovery** lists its application reset, for the notifier and another discovery replica, and the registry reader's two routes (`GET images/registry/work`, `POST images/registry/results`), for the registry reader alone.
  - `TestEveryInternalRouteHasACaller` fails on an Internal route that no service lists.
- **The image scanner** mounts neither token. Its callers sign each request with one key of their own edge (Secret `telark-scanner-signing-key`), which opens the scanner and nothing else. It takes a scan only for a version discovery's inventory holds, and a pull token only for a repository a running scan asked for ([Registry credentials](#registry-credentials)).
- **Signing keys.** Three HMAC keys sign the Valkey entries that drive a decision, each known to its signers only: `TELARK_AUTH_SIGNING_KEY` for auth's ceremony entries (Secret `telark-auth-signing-key`, mounted in auth alone), `TELARK_EVENTS_SIGNING_KEY` for the webhook events the exporter queues for the notifier (Secret `telark-events-signing-key`, mounted in those two), and a random key each exporter process makes at start for its grants cache, held in no Secret, so with more than one exporter replica each one's entries are a miss for the others. Without its key a service signs and verifies nothing, so its ceremonies or events fail rather than pass ([Chart-generated secrets](#kubernetes-privileges)).

## Authorization

### Middleware (`x-ware/authz`)

auth, discovery and exporter wrap their router with the same middleware in `main.go` (notifier serves only unauthenticated probes). Per request, in `handler.go`:

1. Read the claimed `X-User-ID` and the ceremony stamp (`X-Auth-Generation`, `X-Auth-Link`), then strip them, `X-Username` and `X-Email` from the request (`constants.go`), so a client can't inject an identity or a stamp. Only a service on a route that lists it gets the user and the stamp back (step 5).
2. With neither `X-Session-Token` nor `X-Service-Token`, the request relies on the install's session cookie (`sessionFromCookie`), and a header beats the cookie. The analyzer applies the same rules (`SessionCookie`).
   - **A change needs `X-Requested-With`** (any method but GET, HEAD and OPTIONS, Public routes included), else **403** with the code `csrf_header_missing`. A page on another origin can add that header only through a CORS preflight, which fails for every origin outside `CORS_ALLOWED_ORIGINS` (empty in production), so this stops cross-site forms, a sibling subdomain (same-site for SameSite) and sign-in CSRF, where a forged form would plant the attacker's session.
   - **The session cookie, if any, becomes `X-Session-Token`.** Two session cookies count as none, and the route decides: a Public one (sign-in, logout, the auth request approval, health) still runs, so logout, which clears the host-only cookie, stays the way out, and one that needs a session, `GET auth/sessions/self` included, answers **401** with the code `session_cookie_duplicate`.
   - **A planted cookie.** A compromised sibling subdomain can plant a same-name cookie with `Domain=`. On an https install the name is `__Host-telark_session`, which a browser takes only from the host itself, and a planted `telark_session` is never read, since no service falls back to the plain name. Over http the prefix is unavailable (Chrome refuses it on `http://localhost`), and nothing stops a planted cookie: a browser holding no session signs in as whoever it names, and one holding a session is refused until it logs out.
3. Look up the route (method + mux path template, `rest/router`). A route without an entry in the service's `internal/authz/requirements.go` is **403**.
4. `Public` routes pass.
5. A present `X-Service-Token` must pass the TokenReview (else 401, and 503 when the review fails) and name a service the route lists (else 403); the caller is then Internal, acting for the claimed `X-User-ID` ([Service identities](#service-identities)). An `Internal` route without it is 401.
6. Otherwise `X-Session-Token` → user id → grants. `Authenticated` routes stop here; scoped routes then need `Allows`.
7. Only a resolver verdict (not found, gone, session expired, user not active or suspended) produces 401/403; any other resolver error is 503, so an outage never looks like a logout (`denialFor`). A suspended account's 403 carries the code `account_suspended` beside its message, the code auth refuses its sign-in with, so the dashboard ends that session at once; every other 403 carries no code.

Requirement helpers (`x-ware/authz/requirement.go`): `Read` = ReadOnly, `Write` = Contributor, `Own` = Owner, `Administer` = Admin on a scope; `Denyable(req, action)` adds a deny-rule key. Each API service's `internal/tests/authz/requirements_test.go` fails when a route has no requirement (`TestRequirementsCoverEveryRoute`) or becomes Public unexpectedly (`TestOnlyProbesArePublic` in discovery and exporter, `TestPublicRoutesArePinned` in auth).

### Grants (`x-ware/authz/grants.go`, `allow.go`)

- Levels (`data/resources/role/def.go`): ReadOnly 1 < Contributor 2 < Owner 3 < Admin 4. A level covers every lower one; an unknown level covers nothing.
- A role is a list of `{scope, level, rules}`; scopes are names such as `applications`, `users`, `settings`, `insights`, `images`, or `ALL` (`roledata.ScopeAll`).
- `CollectGrants`: the user must be active (else `ErrUserNotActive`). Roles come from the user's own role ids plus those of each of its groups. A role counts only if its status is `Active` and it isn't expired; an expiry that doesn't parse counts as expired. Levels merge by maximum per scope; deny rules accumulate per scope. Users, groups and roles being deleted (deletion timestamp set) grant nothing. A missing group or role is skipped with a warning; a backend error fails the whole request.
- `Allows`: **deny first.** If the route's rule key is denied on the route's scope or on `ALL`, the request is refused whatever level any role grants. Then the granted level must cover the required one, taking the stronger of the scope's entry and the `ALL` entry.
- Deny-rule keys are `<scope>.<action>.deny` in lower case (`x-ware/authz/rule.go`); the action names are in `data/resources/role/rules.go`.

### Peer calls (`rest/clients`)

- Path parameters are `url.PathEscape`d before substitution and the shared client never follows redirects (`rest/clients/shared/{utils,client}.go`), so a crafted name or email cannot steer a service-token call to another route.
- The user, group, role and session lookups that feed authorization send `Cache-Control: no-cache`, so a planted exporter response-cache entry in Redis cannot change a peer's grants (`rest/clients/shared/headers.go`).
- Peer 5xx bodies are not relayed to users (`rest/utils/response/def.go`); request bodies over 1 MiB are refused with 413, not truncated (`rest/utils/request/def.go`).

### Where each service resolves sessions and grants

| Service | Session lookup | Grants cache |
|---|---|---|
| exporter | `Session` informer mirror, API-server fallback (`services/exporter/internal/authz/resolver.go`) | Redis, 60 s, HMAC-SHA256 signed with a key the exporter process makes at start and bound to the user, the generation and the issue time. Role and group changes bump a generation counter that invalidates every entry. An entry older than 60 s is a miss even if Redis kept it; a generation lower than one the process has seen counts as a rollback and bypasses the cache (`cache.go`, `x-ware/authz/signing.go`) |
| discovery | exporter session route | in process, 30 s for sessions and grants, errors never cached (`services/discovery/internal/constants/authz.go`); a revocation can take up to 30 s to reach discovery |
| auth | exporter, no cache (`services/auth/internal/authz/resolver.go`) | none |
| analyzer | calls auth `GET /api/v1/auth/permissions` on every request, no cache (`services/analyzer/api/authz.py`) | none |

Long-lived streams (the exporter's `GET notifications/events`, the analyzer's insights events) re-check their session every 60 s and end on a revocation, an expiry or a suspension, never on an outage (`SessionEnded` in `x-ware/authz/handler.go`, `api_server.py`).

The analyzer re-implements the same evaluation in Python (`authz.py`: active and unexpired roles only, deny rule first, stronger of scope and `ALL`). Keep it in step with `x-ware/authz` when either changes.

### Handler-level guards

Route requirements decide who may call a route; guards decide what the caller may change (exporter: `services/exporter/internal/authz/guard.go`, `visibility.go`; auth: `services/auth/internal/authz/guard.go`). Examples:

- `GuardApplicationPatch`: users may change only an application's display name and description.
- Protection plans: the exporter's plan `PATCH` and `DELETE` routes are Internal, and on create `GuardPlanLifecycle` keeps lifecycle, approval and policy fields away from sessions, so users edit, approve and delete through discovery. discovery's approval, requester, `enforce` and `{{`/`}}` rules are in [protection plans](../architecture/protection-plans.md#lifecycle).
- Config guards (`GuardConfigPatch`, `GuardClusterPatch`): on `PATCH config` a session needs a level per field, and no session writes `oidc`, `selfRegistration`, `authAlerts` or `cluster`. The route lists auth alone, and a service's token writes only the first three there (auth writes them for the bootstrap account): any other key answers 403, `cluster` and the session-governed fields included. `cluster` has its own route, `PATCH config/cluster`, Internal and listed for discovery alone, whose body may hold no other key, so discovery's token cannot change who signs in. A session's patch naming no governed field needs Read on `settings`, like `GET config`.
- Snapshot manifests need both the `viewapplicationssnapshots` and the `viewapplicationsnapshotmanifest` rules (`GuardSnapshotView` in the manifest handler).
- The cleanup finalizer routes (`PUT` and `DELETE cleanup/{type}/{id}/finalizer`) are Internal: only auth's cleanup cascade sets or removes finalizers through them. No Job or ServiceAccount of the chart removes them at uninstall: `telark uninstall` does, through the API server and as the person who runs it, after the release, and the CRD write guard with it, is gone ([CLI](../CLI.md#telark-uninstall)). That person needs list and patch on `users`, `groups` and `accessroles` of `telark.io`, and list on pods, in the release namespace, besides what `helm uninstall` needs. The copy Job that `telark upgrade` runs when the exporter's claims move mounts only the two pairs of claims, with no ServiceAccount token ([CLI](../CLI.md#moving-the-exporters-data)).
- `GuardSelfUser`, `GuardSelfSessionToken`: a user reads and deletes only their own sessions and passkeys. The per-user session list (`GET auth/sessions?user={userId}`) is not response-cached, because a cache hit would be served before the owner check.
- `GuardReferencedIDs`: referenced users, groups and roles must exist and not be terminating; a failed lookup refuses.
- Role protection (`GuardRoleDeletion` and `services/exporter/internal/utils/resources/role/protection.go`; 403 whoever calls): `preventDeletion` refuses DELETE; `preventModification` refuses every key besides `protection`; `preventScopeChanges`, `lockName` and `lockCategory` refuse a change to `scopesAndPermissions`, `name` and `categoryRef` (resending the stored value is allowed). A flag the same patch lifts no longer applies, so unlocking and editing can be one save. `softDelete` turns DELETE into `status: Deleted` plus `deletedAt`; the role stays stored and grants nothing. The built-in roles set `preventDeletion`, `preventModification` and `preventScopeChanges`.
- Who may change `protection` (`GuardRoleReservedFields`): on create, the caller, who becomes the creator; on a custom role, only its creator (`createdBy`) or an Admin on `ALL`, on top of the edit rule; on a built-in role, nobody (403). `createdBy` and `lastUpdatedBy` of roles and groups are stamped from the caller; body values are ignored.
- Most exporter guards let Internal callers through, that is a service on a route its capability map lists, so some deny rules can only be enforced at the route (see the comment above `addIdentityProvider` and `addCleanup` in `services/auth/internal/authz/requirements.go`).

### Users, groups, roles and the bootstrap admin

- **Records.** `User` (`roleRefs`, `groupRefs`, account phase in `spec.status`, `bootstrap`), `Group` (`roleRefs`, `userRefs`), `AccessRole` (scope entries, lifecycle `status`, validity, protection flags); types in `data/resources/{user,group,role}`, identity in `metadata.name` ([CRD identity](../CRDS.md#identity)). Group membership is stored on both the user and the group; grants read the user side. The exporter writes the other side first, so a failed request can be retried, and strips the other side right after a user or group delete (auth's cleanup sweep is the backstop). At boot it reconciles both sides from the user side: it adds user-only memberships to the groups and drops group-only ones, references to missing groups and duplicates (`services/exporter/internal/membership/`).
- **Built-in roles** are re-applied on every exporter start (`services/exporter/internal/startup/seed.go`, `data/resources/role/builtin.go`): Admin (Admin on `ALL`), Owner, Contributor and ReadOnly (that level on every built-in scope), each protected against deletion, modification and scope changes. There are no built-in groups.
- **New users** from OIDC (`handlers/oidc/provision.go`) or passkey self-registration (`helpers/auth/jit.go`) get the ReadOnly role, even with the bootstrap email; neither path sets `bootstrap: true`.

#### The bootstrap admin

- **One email**, `BOOTSTRAP_ADMIN` (`app.auth.bootstrap.admin`). `spec.email` of an auth request only selects that account ([invariant 13](#invariants)), so an auth request never creates or promotes another account. Regular admins are ordinary users holding Admin on `ALL`, directly or through a group.
- **Only an auth request makes it.** An `AuthRequest` object the operator creates with `telark auth enroll --email <email>` and auth runs (`services/auth/internal/authrequest/`) grants the account the built-in Admin role and `bootstrap: true`; it creates and recovers the account. It also removes every non-passkey identity from the promoted account, so no OIDC binding survives the promotion.
- **Its link** is an [invite](#invites) with no issuer, valid 10 minutes whatever `ENROLL_INVITE_TTL_SEC` says: a new one revokes the previous, and an account that already has a passkey is notified when it is created and when it is used.

#### The request object

`telark auth enroll` creates an `AuthRequest` (`charts/telark-crds/templates/crds/authrequests.yaml`) in the release namespace with the email, the creator's Kubernetes username (`spec.requestedBy`) and a one-time X25519 public key (`spec.recipientKey`).

- **Who may create one** is Kubernetes RBAC, and an admission policy ties `requestedBy` to the caller ([Kubernetes privileges](#kubernetes-privileges)). A CEL rule keeps `spec` immutable.
- **Auth holds no Kubernetes permission.** The exporter watches the objects with an informer (`services/exporter/internal/authrequests/`) and serves them over two Internal routes: `GET internal/auth/requests/pending` (the objects no run has finished, oldest first, each read back from the API server, since the informer trails a status write) and `PATCH internal/auth/requests/{id}/status`, the only writer of `status`.
- **Phases.** Auth polls the first route every 5 seconds, runs one object at a time and reports each step through the second: `WaitingForApproval`, `Recovering` and `LinkReady`, then `Completed`, `Denied`, `Canceled`, `Expired` or `Failed`. An object found at `Recovering` or `LinkReady` under the run lock is one a stopped auth left, and ends `Failed`.
- **The sealed link.** The enrollment link is a credential, so auth seals it to `spec.recipientKey` with an anonymous NaCl box before it reports it (`link.go` there): only the CLI process that made the key opens it, and whoever reads the object, an etcd backup or an audit log sees ciphertext.
- **Retention.** The exporter deletes objects older than `AUTH_REQUEST_RETENTION_DAYS` (default 30).

#### The pin

`TelarkConfig` `status.bootstrap` pins the one bootstrap account (`services/exporter/internal/bootstrap/`).

- The first passkey of the bootstrap account pins it. At each start the exporter pins the enrolled one if none is, and clears the marker of every other account.
- A pin, an anchor or a freeze the CR didn't keep (an older CRD drops the field with a 200) fails the write, so the run of a recovery stops, and an auth request refuses to act on a marked account that has a passkey but no pin.

#### The auth request

Once the account is pinned, `telark auth enroll` opens a request in the CR instead of acting: a recovery for the pinned account's own email, a replacement for another one.

- **Opening** (`POST bootstrap/requests`, auth only, with the `AuthRequest`'s name): the exporter reads the object back from the API server, refuses a missing one (404) or one that names another email or already ran (409), and records its `requestedBy`. One request is open at a time, decided by a compare-and-swap on the CR's `resourceVersion`.
- **Completing** takes the wait (24 hours by default, `app.auth.request.waitHours`, `AUTH_REQUEST_WAIT_HOURS` on auth and the exporter) after it opened with no sign-in since, read from the account's `lastLoginAt`, or, for a replacement, the pinned account's [passkey approval](#auth-request-approvals). A recovery can't be approved, and an approval one got before that rule counts for nothing.
- **Canceling.** A sign-in of the pinned account cancels a pending request, and so does a deny.
- **One run at a time.** Auth takes a lock in its Redis (`auth:request:run`, its own random value, extended at each step and released only while it is still its own) before it runs any pending `AuthRequest`, and while another replica holds it the objects stay `Pending`. Every freeze first extends that lock, and each later call names its freeze by the generation it set, so a run whose lock lapsed neither extends nor thaws the next run's freeze.
- **One change at a time.** The exporter runs open, cancel and complete one at a time (a lock in its one replica), so a late cancel never runs inside a recovery's last pass.
- **Who reads them.** The requests live only in the CR, which no route deletes and the config route refuses to write. Admins on `ALL` read them (`GET bootstrap`, which also returns `notifyAdmins`); with auth alerts off, only the pinned account and Internal callers get the requests, everyone else an empty list.

#### The freeze and its fence

A recovery freezes the account in the exporter (`POST bootstrap/freeze`, Internal, kept in `status.bootstrap.freeze` for 2 minutes, extended before each step with `PATCH`, and a lapse stops the run).

- **While frozen**, the account starts and finishes no sign-in or registration, no session mints a link, a deny answers 409, and the exporter refuses each passkey, identity or session write for it.
- **A fence, not a wait.** The freeze raises `status.bootstrap.generation` under a lock in the exporter's one replica, which those three writes hold from their check to their end, so once the freeze returns none is in flight. Redis holds no part of the freeze.
- **The stamp.** Auth reads the generation when a ceremony starts, keeps it in the ceremony's signed Redis entry and sends it with each write the ceremony ends in (`X-Auth-Generation`, which x-ware strips from every caller but a service the route lists). The exporter answers 409 to any other value: a write that began before the freeze never lands, however late it arrives.
- **The link's way through.** Once the link is issued, the freeze names its digest for the link's window (its 10 minutes and a ceremony's 60 seconds, capped at 15 minutes by the exporter). Only the registration the link opens gets past the freeze: its writes carry the digest in `X-Auth-Link`, under the freeze's generation.
- **Thawing** is `DELETE bootstrap/freeze`. Auth thaws the account after any refusal (4xx), and at once after a failure before anything was revoked. When auth stops while it waits, the account stays frozen until the link's window ends.
- **An auth pod from before the stamp** (a rolling upgrade) sends none and knows of no freeze: the exporter refuses an unstamped write on the pinned account while it is frozen and for 45 seconds after the freeze ended, the longest a write such a pod sent takes to land, and a later release refuses every unstamped one.

#### A recovery's run

A recovery goes link first, wipe after: the account keeps its passkeys until a passkey is registered with the link the run seals. Once the request completes, the account has no passkey, session or passkey identity but that one, whatever was in flight when the run began.

1. **Freeze.** Auth freezes the account, then drops its enrollment links (`auth:passkey:enroll-tokens-of:<id>` indexes its own links) and open ceremonies.
2. **`revoke`.** The exporter deletes the account's sessions and the passkeys saved after the request's wait, such as one a stopped run's link saved. It leaves those passkeys when no other would remain.
3. **Link.** Auth issues the 10-minute link, the freeze names its digest, and auth polls for its passkey.
4. **`keep`.** Once the passkey shows, auth freezes the account anew and drops its links and ceremonies again. The exporter then deletes every session, every passkey identity but that passkey's and, last, every other passkey, and empties the cached passkey and session lists.
5. **Complete.** Only then does the exporter mark the request completed, in the one write that also makes that passkey the whole anchor, raises the generation and ends the freeze.

What holds when a step fails or the request changes meanwhile:

- **A `keep` that fails halfway** leaves the request open for the next run, with every passkey if it failed before the passkeys. `keep` holds the fence's lock from its first delete to the completing write, so no passkey, identity or session write runs across it, and it completes even if a sign-in was stamped during its deletes.
- **No passkey by the end of the window.** Auth freezes the account again, drops the link, looks once more and thaws it: the account keeps its passkeys, the request stays open and the object ends `Expired`.
- **The request ends while auth waits.** Auth also reads the request at each poll and stops waiting once it is no longer open, since a sign-in that began before the freeze can cancel it late. The same last look follows. The object ends `Canceled`, or `Failed` when the link had registered a passkey: a `keep` refused because the recovery was canceled deletes exactly that passkey, if it is the pinned account's and saved after the mark, never another and never once the recovery completed.
- **A passkey saved after the mark** (the end of the request's wait) of a recovery that is still open signs nothing in: auth refuses the bootstrap account's sign-in with it before any session, and the refusal cancels nothing. The next run's `revoke` deletes it, and so does a recovery that ends without completing (a sign-in, a deny, or the expiry recorded at a later run), again only when another passkey would remain, before the end is written. A failed delete writes nothing, so the next cancel or expiry tries again, and the delete runs once more after the write for a passkey saved meanwhile.
- **Comparing with the mark** reads the `creationTimestamp` auth writes in the `Passkey` spec, which a restore keeps (the metadata's is the restore's). A stamp that doesn't parse is never after the mark: such a passkey is never deleted or kept as the link's.
- **A completed recovery never re-issues** a link.

#### A replacement

A replacement moves the marker and the pin to the account `BOOTSTRAP_ADMIN` names. For 24 hours after it completed, while its account has no passkey, a run re-issues the token, with a notice each time.

#### Notices and logs

- **The pinned account** is notified of each request (`bootstrap.request`), and so is every active Admin on `ALL` while `spec.authAlerts.notifyAdmins` is on (the default, and a missing value reads as on); only the bootstrap account changes it (`PATCH auth/alerts`). The opened notice names the Kubernetes user who asked.
- **Whatever the switch says**, those Admins hear of a link an auth request is issuing, notified before it is sealed (on the last pass before a recovery's link, at the open for a re-issue), and of a completed request, since either can mean the account changed hands.
- **When the Admins can't be listed**, the exporter logs an error and the notice reaches the pinned account alone.
- **The log.** The exporter logs each request change as one INFO line: the request's id, kind, the Kubernetes user who opened it, new state and cause (auth request, passkey, sign-in or the wait in hours).

#### The reset

`telark auth reset` (`services/exporter/internal/bootstrap/reset.go`, `POST bootstrap/reset`, Internal, auth only) is the cluster owner's last resort, with no request, no wait and no approval.

- **What it accepts.** Auth passes only the `AuthRequest`'s name, and the exporter reads the object back from the API server: it runs only one that carries `spec.reset`, names the pinned account's current email, that no run started and that carries no `status.resetAt`, so neither auth's word nor an enrollment's object resets anything. A reset before any account is pinned ends `Denied`: `telark auth enroll` acts at once there.
- **Once per object.** Under the same write lock as a freeze, it first writes `status.resetAt` on the object and checks that the API server kept it, so one object resets once even when auth never reports its phase. A reset that fails after that mark needs a new `telark auth reset`.
- **What it removes.** It deletes the pinned account's sessions, passkey sign-ins and passkeys, then, in one compare-and-swap, empties the anchor, raises the generation and ends a freeze in force. Every write stamped before it answers 409, and the next passkey the account registers becomes the whole anchor. The pin and an open request stay as they are.
- **The link.** Auth drops the account's earlier links and open ceremonies first and then seals a 10-minute link, as for a first enrollment. A failure before the anchor write leaves the anchor and the generation as they were, and auth seals no link.
- **The record** is the audit log entry of the create, the `AuthRequest` object for 30 days, the exporter's log line (the account, the object and its creator) and a notice to the pinned account and every active Admin on `ALL`, whatever `authAlerts.notifyAdmins` says.

#### The anchor

`TelarkConfig` `status.bootstrap.passkeys` holds the public keys of the pinned account's passkeys (`credentialId`, `publicKey`, `addedAt`, `addedBy`, `backupEligible`), at most 50 (`services/exporter/internal/bootstrap/anchor.go`). It decides who the pinned account is:

- its session counts only while an anchored passkey signed in for it ([Sessions](#the-bootstrap-accounts-sessions));
- the exporter approves a request only on an anchored passkey's assertion ([approvals](#auth-request-approvals));
- a passkey joins only on the word of one already in it ([the co-signed add](#the-co-signed-add)).

How it fills and empties:

- **An empty anchor** takes the account's stored passkeys when the account registers its first passkey and at each exporter start, which is trust on first upgrade for a release from before the anchor.
- **A completed recovery** leaves only the passkey it kept, **a replacement** brings the new account's passkeys with the pin (that account's sessions from before carry no proof and end), and **a reset** empties it.
- **A deleted passkey** of the pinned account leaves the anchor at once (`Unanchor`), and the sessions it signed in end with it, the current one too when it is the passkey the admin signed in with.
- **The last entry stays** even when its passkey is deleted (the delete itself goes through): an empty anchor would take the next passkey stored on auth's word alone, so a compromised auth could delete the account's passkeys and plant its own. The account then has no passkey to sign in or co-sign with, and gets one back through a recovery (`telark auth enroll`) or a reset.
- **A stored passkey that isn't anchored** (two first passkeys registered at once, one added while a rollback to 0.2.x ran, or one left out under the device-bound policy) signs nothing in: sign in with an anchored one, delete it and add it again.

What the exporter checks of an assertion: the anchored key's signature, that the challenge ends in the act's binding, the type `webauthn.get`, the user-present flag, and user verification for an approval and a co-sign. The relying party follows the request's host when `RP_ID` is unset, so it can't check the relying-party hash or the origin ([Not provided by the code](#not-provided-by-the-code)).

Who may change it:

- **The always-on ValidatingAdmissionPolicy `telark-bootstrap-anchor`** (`templates/policies/bootstrap-anchor-policy.yaml`) refuses any update of the `TelarkConfig` or its status that changes `status.bootstrap`, and any delete of a `TelarkConfig`, unless the caller is the exporter's ServiceAccount, with `app.security.crdGuard` on or off. A deleted config would make the next exporter start seed an empty anchor from whatever `Passkey` objects are stored.
- **One exception**: anyone may delete the config in a namespace that is already terminating, where no exporter starts again. The policy leaves with the release, so the [full teardown](../INSTALL.md#full-teardown) comes after the uninstall.
- **No exception for a restore**, so a Velero restore goes into a namespace without Telark and brings back the backup's anchor, a passkey deleted since included ([Upgrade](../UPGRADE.md#upgrade)).
- **Whoever can change or delete admission policies or write etcd** still can.
- **Reads.** `GET bootstrap` returns the anchor and the freeze to the pinned account and Internal callers only.

#### The co-signed add

Once the anchor holds a passkey, the exporter refuses the pinned account's passkey create on the plain route with 409 (`GuardUnsignedPasskey`), except for the registration a recovery's link opened. A new passkey joins with the signature of one already there (`services/auth/internal/bootstrap/cosign.go`, `AddPasskey` in `services/exporter/internal/bootstrap/anchor.go`):

1. Auth verifies the new credential as it does any registration, holds it for 120 seconds in a signed Redis entry (`auth:bootstrap:passkey:<credentialId>`, with the time it verified it) and answers 202.
2. The dashboard asks for one of the account's existing passkeys through the approval ceremony, with `action` `add-passkey` and the new credential's id in place of a request id: the challenge binds the credential id, its public key and that issue time.
3. The finish spends the entry and sends the passkey with the assertion to `POST bootstrap/passkeys` (Internal, auth only).
4. The exporter checks that the issue time is within 5 minutes of its clock, so a kept co-sign can't re-add a passkey the owner deleted later, and verifies a user-verified assertion of an anchored passkey for that binding on the status its compare-and-swap replaces (403 otherwise).
5. It adds the passkey to the anchor (`addedBy: co-sign`; 409 when the anchor is full), then stores the `Passkey`, and takes the entry back when the store fails.

An empty anchor (the account's first passkey, after a reset, a replacement's target with none) still takes the plain create and seeds itself from it. The exporter logs each add and each removal as one INFO line naming the passkey, the account and, for an add, the passkey that co-signed.

#### Device-bound only

With `app.auth.bootstrap.deviceBoundOnly` (the exporter's `BOOTSTRAP_DEVICE_BOUND_ONLY`, off by default, [CONFIGURATION.md](../CONFIGURATION.md#device-bound-bootstrap-passkeys)), a passkey that can be synced or backed up is no key of the bootstrap account:

- The exporter anchors none whose `backupEligible` is set (seed, recovery, replacement or co-sign), and stores none for the pinned account, or for the marked account before the first pin (409).
- It accepts no assertion of an anchored passkey recorded as backup-eligible or whose assertion carries that flag: its sign-ins, approvals and co-signs fail, and its sessions end.
- Other accounts keep synced passkeys. Without attestation the flag is the authenticator's own word, so the policy keeps a synced copy out, not a hostile registrant.

#### Privilege edits, administrator accounts and deletion

- **Privilege edits** (`GuardUserPatch`, `GuardUserCreate`, `GuardGroupRolesPatch`, `GuardGroupMembersPatch`, `GuardRoleLevels` in `services/exporter/internal/authz/guard.go`):
  - A patch that touches no privileged field is a profile edit, allowed on your own account only.
  - Roles need Owner on `users`, groups Owner on `groups`, account status Admin on `users` plus the `suspenduser` rule; adding and removing each check their own deny rule.
  - Nobody changes their own roles, groups, status or group membership.
  - Granting is capped at your own level on every scope (`ALL` counts for every scope): a role you assign or author, every role a group carries when you add a member to it (from either side), and a role patch that changes `status`, `validity` or `scopesAndPermissions`, checked against the role as it will be stored, so an inactive or expired role above you can't be switched back on.
  - Taking a role away is capped the same way: removing it from a user, detaching it from a group, removing a member from a group that carries it (from either side), editing `status`, `validity` or `scopesAndPermissions` of a stored role above you, and deleting a role or a group through the exporter's `DELETE accessroles/{id}` and `groups/{id}` (auth's cleanup DELETE routes call these as Internal, so they get the cap once auth checks it itself).
  - Creating a user with roles, groups or a status needs the same rights. A session never sets `bootstrap`, and once an account is pinned no caller does, Internal included: marking another account or unmarking the pinned one answers 409 (`GuardBootstrapMarker`). Before the pin, a service write that marks an account clears every other marker. Only services (Internal) write `identities`, `status.invite` and `status.inviteAcceptedAt`, on create and patch alike (403 from a session), and only the account owner changes `email` and `username`. Resending a stored value unchanged is allowed.
  - Sessions can't create or patch a role with `type: built-in`; `protection` follows the role protection rules above. Deny rules are stored in lower case, and a create or patch that writes a rule outside `DenyableActions` (`data/resources/role/rules.go`) for its entry's scope answers 400. A role stored before that check may hold a malformed rule, such as a bare `rollbackapplication`: it denies nothing, since `Allows` matches only the full key.
  - Bodies on the user, group, role, category, protection-plan and cleanup-finalizer write routes are refused (400) when a key is not exactly a JSON field name of the record (`CheckCanonicalKeys` in `services/exporter/internal/utils/shared/keys.go`): `encoding/json` matches keys case-insensitively but the guards read exact keys, so a case variant must never reach the decoder.
- **Administrators and bootstrap accounts** (`services/exporter/internal/authz/visibility.go`, `services/auth/internal/authz/guard.go`):
  - A caller that is neither Internal nor Admin on `ALL` gets 404 for administrator and bootstrap users and doesn't see them in lists; a role or group it can't read counts as administrative. Its user PATCH of a hidden account answers 404 before the body is parsed; its group patch keeps the hidden members, and naming a hidden id answers 400 like an unknown id.
  - Every caller but the bootstrap account itself and Internal ones reads it as "Bootstrap account": the exporter blanks its email and replaces its username and full name in user reads, lists and `users/names` (`MaskIdentity`), and in `GET bootstrap` (its email and a replacement's target email). Those renders are never cached (`MaskedKey`). Notices name it the same way: auth's enrollment-link issuer, discovery's plan-approval requester, and the auth request notices to Admins on `ALL` (an opened or canceled request's only while auth alerts are on). Names are resolved when a notice is sent, so a notice sent before an account became the bootstrap account keeps its name.
  - Bootstrap accounts are never deleted through the API, and only they may edit their own record. A group create or patch that adds or removes one answers 403 to an Admin on `ALL` (`GuardGroupMembersPatch`). No session caller may give the `BOOTSTRAP_ADMIN` email to another account (by create or move) or move the bootstrap account off it, since an auth request finds the account by that email; an unchanged email is always accepted (`GuardReservedEmail`). Internal callers are exempt, so auth itself refuses the bootstrap email on the bare-email registration path.
  - Any Admin on `ALL` may delete or suspend another (non-bootstrap) administrator, and nobody deletes their own account.
  - A change that would leave no active user holding Admin on `ALL` (the bootstrap account counts) answers 409 for every caller, Internal included, so deletes routed through auth are covered: a user delete, suspension or `roleRefs`/`groupRefs` change; a group delete, `roleRefs` change or member removal; a role delete (soft delete included) or `scopesAndPermissions`, `status` or `validity` change (`GuardUserPatchLastAdmin`, `GuardUserDeleteLastAdmin`, `GuardGroupPatchLastAdmin`, `GuardGroupDeleteLastAdmin`, `GuardRolePatchLastAdmin`, `GuardRoleDeleteLastAdmin`). The check reads the user list and then writes, so two concurrent removals of the last two admins can both pass. The built-in Admin role can't be edited or deleted.
- **Deletion** goes through auth's `DELETE auth/{users,groups,accessroles}/{id}` routes (Owner on the scope plus the `deleteuser`, `deletegroup` or `deleterole` rule). A record being deleted grants nothing and refuses edits (`GuardNotTerminating`, 410); the cleanup cascade purges a deleted user's sessions and strips references to the record before its finalizer is removed (`services/auth/internal/controllers/cleanup/`). For a user it also revokes the enrollment link (`auth:passkey:invite-of:<id>` and `auth:passkey:invite:<digest>`) with the sessions, and once the references are gone it clears the user's notifications through the exporter (`DELETE notifications?userId=`), before the finalizer goes.

## Input validation

Every text field a person types is checked before it is written, by one shared check (`internal/data/text`): `Check` trims the value, refuses invalid UTF-8, control characters (newlines too, unless the field is multiline) and invisible format characters (zero-width spaces and joiners, the byte-order mark, bidi overrides), counts characters (runes, not bytes) against the field's minimum and maximum, and matches an optional character set; `CheckList` also caps the item count. A refusal answers 400 naming the field, and the trimmed value is the one stored. Text nobody typed on purpose, such as browser-reported session metadata and full names derived from an email or an OIDC profile, goes through `Truncate` instead: cleaned and cut to the limit, never refused.

- **Where the limits live.** Each service keeps its per-field limits as constants (the exporter's in `services/exporter/internal/constants/inputs.go`, its field lists in `utils/shared/text.go`, checked as bodies are decoded by `GetSpecFor`), and the CRD schemas in `charts/telark-crds` mirror them with `maxLength`, `maxItems`, `minLength`, `enum` and `pattern`, so a write that skips the handler is still refused.
- **Per service.**
  - auth: login and register email a bare address of up to 254 characters (no `Name <a@b>` form); device name 1–64; a passkey's `lastUsedTimestamp` is set by auth at sign-in and refused from clients (the exporter's passkey routes are Internal); session `deviceMetadata` cut to 256 characters; full names derived from an email or an OIDC profile cut to 100.
  - discovery: plan name 1–64, stored trimmed; description up to 512 characters; participants must be existing users, at most 50; scope namespace and application lists at most 200 each; `tags` and `imagePatterns` params at most 50 entries of up to 256 characters; cancel and sync reasons up to 500; the Insights `q` search up to 200.
  - exporter: the user, group, role, category, plan, application, passkey and config fields of its write routes ([exporter README](../../services/exporter/README.md#api)), role `validity.durationHours` 1–8760 and `snapshots.maxPerApp` 1–100; a plan's failure `reason` is cut to 500.
- **Character sets.** Usernames, group and role names take `[a-zA-Z0-9_-]`; full names take any Unicode letter or mark plus space, `'`, `-` and `.`; namespaces are DNS-1123 labels; the Google client ID ends in `.apps.googleusercontent.com` and holds no whitespace. Other fields take any visible character.
- **Schema rejections.** A create or `PATCH` the CRD schema refuses answers 422 with the API server's field path (the config `PATCH` answers 400 naming the fields), as an answer, not a server error.
- **Body size.** Request bodies stay capped at 1 MiB in the Go services and 64 KiB in the analyzer, and the OIDC key set at 64 KiB.

## Kubernetes privileges

Each service runs under its own ServiceAccount `telark-<service name>-sa`, for example `telark-discovery-service-sa` (`templates/_helpers.tpl`); the rules below come from `charts/telark/templates/<service>/rbac/`.

| Service | Cluster-wide | In the release namespace |
|---|---|---|
| discovery | read core workloads, config and Secrets, events, namespaces, apps, batch, networking, HPA/VPA, pod metrics; **create/update** Services, ConfigMaps, Secrets, PVCs, ServiceAccounts, Deployments, StatefulSets, DaemonSets, CronJobs, Ingresses, NetworkPolicies, HPAs, VPAs (rollback writes snapshots back with create or update, never patch); get/list/watch `applications` (`telark.io`); patch `applications/status` (`telark.io`); create/list/update/patch/delete Kyverno `namespacedvalidatingpolicies` (server-side apply, and an update that replaces a hand-edited spec); create `tokenreviews` (it checks the token of a service that calls its reset) | create `serviceaccounts/token` for `telark-kubelet-reader-sa` only, by name ([Kubelet reads](#kubelet-reads)) |
| exporter | `system:auth-delegator` through the ClusterRoleBinding `telark-exporter-service-auth-delegator`: create `tokenreviews` and `subjectaccessreviews`, which lets it check tokens and nothing more | get, list, watch, create, update, patch and delete on each `telark.io` resource, named with no wildcard (`accessroles`, `applications`, `authrequests`, `categories`, `groups`, `passkeys`, `protectionplans`, `sessions`, `telarkconfigs`, `users`); get, update and patch on `applications/status`, `authrequests/status`, `protectionplans/status` and `telarkconfigs/status`; get, update and patch on the OIDC trust Secret only (by name); PVC get/list/watch (reads the snapshot volume's capacity) |
| analyzer | get/list pods, events, services, apps workloads, PDBs, HPAs, NetworkPolicies (read-only) | none |
| auth, notifier, scanner, ui | none (ServiceAccount only, no Kubernetes API token mounted) | none |
| kubelet reader (`telark-kubelet-reader-sa`, no pod) | get `nodes/stats` and `nodes/metrics`, which each kubelet checks before it answers `/stats/summary` and `/metrics/cadvisor` | none |
| registry reader | none | none: the chart grants it no Secret read. A cluster admin grants `get` on one `kubernetes.io/dockerconfigjson` Secret, by name, in that Secret's namespace, with a Role and a RoleBinding to `telark-registry-reader-sa` ([Registry credentials](#registry-credentials)) |

No service can create RBAC objects, escalate, bind or impersonate. Discovery's write rules still cover every namespace, Secrets and ServiceAccounts included (RBAC cannot exclude namespaces), so a compromised discovery pod is close to cluster-admin; it is the one service to protect first. auth, notifier, scanner and ui set `automountServiceAccountToken: false` on the pod and the ServiceAccount; the other services mount their token. Every service but ui and the scanner also mounts its `telark`-audience token for the calls between services ([Service identities](#service-identities)).

- **Pod security** (`templates/_deployment.tpl`, `app.shared.podSecurityContext` and `containerSecurityContext` in `values.yaml`): every service but ui runs as non-root uid/gid 1001, with no privilege escalation, a read-only root filesystem, all capabilities dropped and seccomp `RuntimeDefault`. ui (nginx) sets `includeSecurity: false` and its own contexts in `services.ui`: the same settings as non-root uid 101, with `emptyDir` on `/var/cache/nginx` and `/tmp`.
- **Plan policies** are created only by discovery: Kyverno `NamespacedValidatingPolicy` objects labeled `telark.io/protection-plan=<plan id>`, applied with server-side apply, validation action `Deny` or `Audit` from the plan. Their messages name the requester, so the Kyverno Events in the target namespace (readable with `get events` there), the denial text and the plan's reports show who tried a refused change (`data/policies/shared.go`, `services/discovery/internal/core/plans/protection/policies/applier.go`; [protection plans](../architecture/protection-plans.md)).
- **Chart-installed Kyverno policy** `telark-inject-modifier` (`templates/policies/mutatingpolicy-inject-modifier.yaml`): a `MutatingPolicy`, `failurePolicy: Ignore`, that stamps the `telark.io/last-modified-{by,at,operation}` annotations on the kinds discovery snapshots, outside the telark and system namespaces. Secrets are excluded, so Kyverno never mutates Secret writes for it. A first install gets it on its first upgrade ([CONFIGURATION.md](../CONFIGURATION.md#last-modified-annotations)).
- **Uninstall hook** (`templates/policies/kyverno-webhook-cleanup.yaml`, with the bundled Kyverno): the pre-delete Job `telark-kyverno-webhook-cleanup` runs under a ServiceAccount of the same name that exists only while an uninstall runs. Its Role allows list and watch on Deployments in the release namespace and get and delete only on Kyverno's four controllers, by name, and its ClusterRole allows list and watch on webhook configurations and get and delete only on Kyverno's own ten, by name. Helm removes the five objects when the hook ends; Helm 3.18 and older keep them after a failed hook until the next uninstall passes.
- **CRD write guard** (`templates/policies/crd-admission-policy.yaml`, `app.security.crdGuard`, on and enforcing by default; `enforce: false` only audits): a ValidatingAdmissionPolicy that matches every resource and subresource of `telark.io` (`*/*`, status writes included) in every namespace (the binding has no namespace selector).
  - It allows writes only from the exporter ServiceAccount (and `extraAllowedUsers`), plus discovery for `applications/status`. It lets one write from anyone through, the create of `authrequests`, which the policy below rules.
  - A second policy guards the Secret `telark-oidc-trust-secret` by name, so namespace `edit` rights (which include Secrets) cannot plant a JWK set and mint OIDC logins.
  - Both let anyone delete in a terminating namespace, so the namespace controller can empty it.
  - The CRD schemas also pin `Session` names to `session-<64 hex>` and `User` `spec.status.phase` to `active`, `inactive` or `suspended`.
- **Auth request permission** (`templates/auth/rbac/auth-request.yaml`, `templates/policies/auth-request-policy.yaml`):
  - **The role.** The ClusterRole `telark-auth` allows create, get, list and watch on `authrequests` and get on `telarkconfigs`. It carries no aggregation label, so the built-in `admin` and `edit` roles never include it. The RoleBinding `telark-auth` binds it in the release namespace only to `app.auth.request.subjects`, empty by default: whoever may bind roles grants it, and a cluster admin can create the object without it.
  - **The policy.** The ValidatingAdmissionPolicy `telark-auth-request` (binding `telark-auth-request-binding`, `Deny`, `failurePolicy: Fail`) is rendered whatever `app.security.crdGuard` says. On create it requires `spec.requestedBy` to equal `request.userInfo.username`, so nobody asks in someone else's name, and refuses finalizers (only the exporter could remove them, and the 30-day cleanup couldn't delete the object).
  - **Updates and deletes.** It lets only the exporter's ServiceAccount update, status included, or delete, with no exception for `extraAllowedUsers`; only in a terminating namespace may anyone delete one, so the namespace controller can empty it.
  - **Scope.** Both this policy and the CRD guard's exemption for creating one apply in the release namespace only: elsewhere the guard refuses the create.
  - **The reset right.** A create with `spec.reset: true` (`telark auth reset`) also has to pass the policy's authorizer check, `create` on the subresource `authrequests/reset` in the release namespace. The ClusterRole `telark-auth-reset` grants exactly that, carries no aggregation label and is bound to nobody by the chart: a cluster admin passes, and anyone else only after the owner binds it by hand, next to `telark-auth`. `spec` is immutable, so an admitted enrollment never becomes a reset.
  - **The audit log.** Clusters log nothing by default, so name the resource in the API server's audit policy:

    ```yaml
    - level: Metadata
      resources:
        - group: telark.io
          resources: ["authrequests"]
    ```

    `Metadata` records who created each request and when. `RequestResponse` would add the object, where the link is still only ciphertext.
- **Token and shell policies** (`templates/policies/service-account-token-policy.yaml`, `pod-exec-policy.yaml`): two ValidatingAdmissionPolicies, always on, in the release namespace only, `failurePolicy: Fail`, `Deny`.
  - `telark-service-account-token`: a token request for one of the seven Telark ServiceAccounts (`kubectl create token`, `serviceaccounts/token`) is admitted only from a node (`system:node:<name>` in `system:nodes`), the kubelet minting a pod's token, so a cluster admin is refused too. It follows `serviceAccount.name`. A legacy token Secret is no token request, but its token lacks the `telark` audience, so the exporter refuses it. The kubelet reader's account is not one of them: discovery requests its tokens ([Kubelet reads](#kubelet-reads)), which the exporter would refuse too.
  - `telark-pod-exec`: `pods/exec`, `pods/attach` and `pods/ephemeralcontainers` (`kubectl exec`, `attach` and `debug`) are admitted only for the exact usernames in `app.security.exec.allowedUsers`, empty by default. An exec request names no pod labels, so the policy covers every pod of the release namespace, Valkey, NATS, Kyverno and Ollama included. `kubectl port-forward` and `kubectl logs` are not affected ([CONFIGURATION.md](../CONFIGURATION.md#exec-into-telark-pods)).
  - Not closed: namespace `edit` can still create a pod or workload that runs under a Telark ServiceAccount, whose token is then that service's, and `kubectl debug --copy-to` creates such a pod. Keep `edit` on the release namespace an owner's right.
- **Network** (`templates/shared/networkpolicy.yaml`, `app.security.networkPolicy.enabled`, on by default): ingress default deny for every Telark pod; the service APIs accept only Telark pods of the same release; ui accepts any source on its port; NATS accepts discovery and notifier on 4222 only (6222 between NATS pods) and runs no monitoring listener. Ollama's policy admits analyzer pods only (egress DNS, plus 443 outside `services.registry.clusterCIDRs` when `app.ollama.autoPull` is on, so a model pull's redirect reaches no in-cluster service); the Valkey subchart's admits clients labeled `<release>-valkey-client`. None of it applies without a CNI that enforces NetworkPolicy.
- **Registry reader egress** (`templates/shared/registry-networkpolicy.yaml`, with `app.security.networkPolicy.enabled` and `services.registry.enabled`): its pod reaches DNS, discovery's API port and the TCP ports in `services.registry.egressPorts` (443 for the registries, 6443 for the API server) at any address outside `services.registry.clusterCIDRs`, the pod and service CIDRs (kubeadm's by default, set per cluster), so a registry that redirects it to an in-cluster address reaches no Valkey, NATS or other API, Telark's or another workload's. A port that a node or a host-network pod serves on its own address stays reachable, since the node addresses lie outside those CIDRs, as the API server's must. An empty port list leaves it DNS and discovery only.
- **Image scanner network** (`templates/shared/scanner-networkpolicy.yaml`, with `services.scanner.enabled`): only discovery and the registry reader reach it, and it reaches DNS, Valkey and the TCP ports in `services.scanner.egressPorts` outside `services.registry.clusterCIDRs`. Trivy parses images anyone can publish and follows its registries' redirects without an address check, so this policy is what keeps it off the cluster's services: it needs a CNI that enforces NetworkPolicy. Trivy runs as a child process with an allowlisted environment, without the Valkey password or the signing key.
- **NATS users**: discovery connects as the publisher (publish `telark.applications.*`, subscribe `_INBOX.>` for JetStream acks), notifier as the consumer (publish `$JS.API.>` and `$JS.ACK.>`, subscribe `telark.applications.*` and `_INBOX.>`), each from its own Secret.
- **Chart-generated secrets** (the auth and events signing keys, NATS users, Valkey users) carry `helm.sh/resource-policy: keep`. A render without cluster access (GitOps) cannot `lookup` them and generates new values each time, so cluster-less renders use `app.security.signingKeys.auth` and `.events`, `nats.existingSecrets` and `valkey.auth.usersExistingSecret` ([CONFIGURATION.md](../CONFIGURATION.md#gitops-cluster-less-renders)).

### Kubelet reads

Discovery's usage sampler reads two kubelet paths on each node, at the node address in a pod's status and port 10250 (`internal/kcore/kubelet`). Every kubelet sees the token, so root on one node could replay it: discovery's own token, which lists Secrets and writes workloads cluster-wide, never goes to a node. Discovery requests a 10-minute token of `telark-kubelet-reader-sa` (TokenRequest, `DISCOVERY_KUBELET_READER_SA`), a ServiceAccount no pod runs under whose only rights are `get` on `nodes/stats` and `nodes/metrics`, renews it with a fifth of its life left, and sends only that; its Role allows `create` on `serviceaccounts/token` for that one name. Without a token no request is sent, and the token is never logged. The kubelet asks the API server whether that token may `get` `nodes/stats` or `nodes/metrics`. Nothing gets `nodes/proxy`, which lets its holder run commands in any pod on the node, and no read goes through the API server's node proxy.

- The kubelet's serving certificate is verified against the cluster CA. `DISCOVERY_KUBELET_INSECURE_TLS=true` turns that check off for kubelets with self-signed certificates (minikube, kind): the kubelet reader's token then goes to whatever answers on a node's address, so anyone who can intercept that traffic can read every node's stats and metrics until it expires. It is off by default and logged at start when on.
- No redirect is followed, since the transport adds the token to every request.
- What a kubelet answers is untrusted: each answer is capped (16 MiB of summary, 32 MiB of cAdvisor text, 64 KiB per line) and must arrive within 10 seconds, a sample's reads end after half the sample interval, a node the first read could not reach is not asked for the second, only the series the sampler uses are parsed, a value that is not a finite, positive number is dropped, and an event message (pull time, image size) is read with a linear pattern and bounded. A failed node is left out of that sample.
- The chart's NetworkPolicies restrict discovery's ingress only, so its egress to port 10250 needs no rule. A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.

### Registry credentials

The registry reader (`services/discovery/cmd/registry-reader`, `services/discovery/internal/registry`) reads image metadata from the registries for the Images pages. It is its own pod, ServiceAccount and NetworkPolicy, so discovery, which holds the wide cluster role, never reaches a registry or parses its answers, and the reader holds no Valkey user and only its two discovery routes. The per-Secret grant below limits the reader only: discovery's ClusterRole already reads every Secret, the registry credential included. Its token is not automounted: the chart mounts the API token, CA and namespace as a projected volume (`kubeApiToken`), the files automount would add.

- **By reference.** `TelarkConfig.spec.images.registrySecret` names a Secret's namespace and name, never its contents. Settings Owner and Admin set it through `PATCH config` (`configFields` in `services/exporter/internal/authz/guard.go`; no service may), and the exporter logs who set it and to what. Nothing is copied into the release namespace.
- **Read in place, per grant.** The reader `get`s that one Secret each cycle (every 30 seconds by default) and keeps nothing of it between cycles. Until a cluster admin grants the Role and RoleBinding, the API server answers 403 and Settings shows "access not granted"; deleting the RoleBinding revokes it. Only a `kubernetes.io/dockerconfigjson` Secret of at most 1 MiB is parsed.
- **Where a credential goes.** A credential is sent only to the registry host its `auths` key names, and to a Bearer token service in that registry's registrable domain (`auth.docker.io` for `registry-1.docker.io`), over https. Redirects are followed by hand, at most 12 requests per image, each https and without `Authorization` unless it returns to that host. The dialer refuses loopback, link-local (cloud metadata), multicast and unspecified addresses, whatever name resolved to them.
- **Reports answer only the work list.** Discovery keeps the `<repository>@<digest>` of the last work list it issued for an hour (`images:regissued`) and refuses a report with any other version, so the reader can't write metadata for a version it wasn't asked to read.
- **Registry answers are untrusted.** Each manifest and config is capped at 4 MiB (a token answer at 256 KiB, headers at 64 KiB) and checked against its sha256 digest before use, every request has a timeout, and discovery stores only a state and plain, length-capped strings (the source label only when it is an https URL). A failure is reported as its state (`authentication`, `not_found`, `unreachable`, `too_large`, `invalid`), never as the registry's text. No credential, token or registry answer appears in a log, a response, Valkey or the UI.

## Valkey

Valkey replaced Redis in 0.3.0. The env vars keep their `REDIS_*` names, and the Go and Python clients are the Redis ones.

- **One user per service** (`valkey.auth.aclUsers` in `charts/telark/values.yaml`, written into Valkey's ACL file when its pod starts). Every service user has `+@all -@admin -@dangerous` and `resetchannels`: no `CONFIG`, `ACL`, `FLUSHALL`, `FLUSHDB`, `KEYS`, `INFO`, `DEBUG` or `MONITOR`, and no pub/sub channel. `SCAN` stays allowed and lists key names of every prefix, so a key name is never a secret. The user `default` is `-@all +ping`, for the pod's probes.

  | User | Keys it may touch |
  |---|---|
  | `auth` | `auth:*` |
  | `discovery` | `lock:*`, `ops:*`, `operation:*`, `dedup:*`, `replica:*`, `election:*`, `prewarm:*`, `reset:*`, `forcesync:*`, `force_sync:*`, `cleanup:*`, `incident:*`, `coalesce:*`, `history:*`, `snap:*`, `rollback:*`, `grace:*`, `streams:discovery:*`, `insights:*` (it queues `insights:jobs`), `analyzer:*` (it reads the insights and deletes an application's on reset) and `images:*` (the image inventory, the usage rollups, the version health scores, the scan jobs and the scan settings it writes, and the scanner's summaries it reads) |
  | `exporter` | `exporter:*`, `notif:*` (it queues `notif:events`), `authz:*` and its response cache `cache:*`, `get:*`, `list:*` |
  | `notifier` | `webhook:*` and the stream `notif:events` it consumes |
  | `analyzer` | `analyzer:*`, the stream `insights:jobs` it consumes, and `images:*` read-only (`%R~images:*`) |
  | `scanner` | the stream `images:scan` it consumes, `images:vuln` and `images:scanmeta`, and read-only `images:scanconf`, `images:repo:*` and `images:meta` |

  The Go services also share `health_check` and `connectivity:service:*`, which hold no decision. A test checks every pattern against the keys the services build and refuses a pattern no key checks (`internal/x-ware/tests/redis/acl_users_test.go`): a new key prefix gets its pattern and its row there in the same change.
- **Passwords** (`templates/shared/valkey-users-secret.yaml`): one Secret, `telark-valkey-users`, with a random password per user, read back on upgrade. Each pod gets only its own user's key as `REDIS_PASSWORD`. Valkey stores SHA-256 hashes, in a memory-backed file.
- **Refusals leave a trace**: a denied command or key answers `NOPERM` and lands in Valkey's ACL log ([reading it](../CONFIGURATION.md#valkey-users-and-tls)).
- **TLS** (`valkey.tls.enabled`, off by default): Valkey serves TLS only, from a Secret you fill or cert-manager fills (`templates/shared/valkey-certificate.yaml`). The clients verify the certificate and its host name against `ca.crt` with TLS 1.2 or later (`internal/x-ware/redis/core/client.go`, the analyzer's `redis_options`), and a client whose CA file is missing or holds no certificate refuses to start. Client pods mount the CA alone, never the server's key. Clients present no certificate.
- **The copy from Redis** (`services/exporter/internal/rediscopy`, run by `telark upgrade` or by hand): the Job's Valkey listens on the pod's loopback only and needs no password there. The Job reads Redis with the old shared password, which goes away with the old Secret.

## Invariants

Never bypass, weaken or work around these. A change that needs to is a design change: raise it with the user.

1. **Every route has an explicit requirement.** Unmapped routes are denied (`x-ware/authz/handler.go`); the per-service requirement tests must keep failing on a missing or newly Public route.
2. **Deny rules win over levels**, on the route's scope and on `ALL` (`x-ware/authz/allow.go`). Don't add a code path that checks a level without the rule.
3. **Only active users and active, unexpired roles grant anything**, and an unparsable expiry is expired (`x-ware/authz/grants.go`). The analyzer's copy (`services/analyzer/api/authz.py`) follows the same rules.
4. **Identity comes from the validated session or a reviewed service token, never from client headers.** The middleware strips `X-User-ID`, `X-Username`, `X-Email` and the ceremony stamp, and gives a service the user it names only on a route that lists it; handlers take the user from the request context, not from the body or path.
5. **A service is named by the API server, never by its own word**: the TokenReview names the ServiceAccount, the release namespace and the receiver's list name the service, and a route that doesn't list that service refuses it. A new service-to-service call needs its entry in the receiver's `capabilities.go`, never a wider exemption. Service tokens and signing keys never appear in logs, responses, Redis or the UI.
6. **Session tokens are never stored or put in a URL**, and a session name is no credential: the session client hashes whatever is presented as a token (`internal/rest/clients/auth/session/client.go`). Only `session-<sha256>` names and `self` are stored or put in a URL (`data/auth/session.go`, `services/exporter/internal/utils/auth/session/name.go`).
7. **Valkey is untrusted.** Its users keep a service out of another's keys, but any Valkey value that drives an authorization decision, the exporter's grants cache and auth's entries that decide who registers a passkey alike, and every webhook event the exporter queues for the notifier, is signed with its signer's own key ([Service identities](#service-identities)), bound to its Redis key and verified (`x-ware/authz/signing.go`); an unsigned, mismatched or expired entry is a miss, never a grant. It holds a WebAuthn challenge only as its digest (`helpers/webauthn/challenge.go`).
8. **An outage is not a denial and not a grant.** Resolver failures return 503 (`denialFor`); discovery never caches errors.
9. **The exporter is the only writer of Telark CRDs** (discovery may patch `applications/status`, and people create `AuthRequest` objects, nothing else); other services go through the exporter's HTTP API with `rest` clients ([AGENTS.md](../../AGENTS.md#go-services)).
10. **Guards run for user callers on every write path**: role levels you can grant are capped at your own, role protection flags hold for everyone, referenced ids must exist.
11. **The analyzer stays local**: open-weight models through Ollama only, no provider API keys, egress only in connected mode ([AGENTS.md](../../AGENTS.md#analyzer-python)).
12. **CRD schema first.** A field added to a Go type before the CRD schema is silently pruned, which can drop security-relevant data such as role rules ([AGENTS.md](../../AGENTS.md#go-services)).
13. **An auth request serves the bootstrap admin only.** Its `spec.email` selects an account and grants nothing: any address but `BOOTSTRAP_ADMIN`, or none configured, is refused before any read or write (`services/auth/internal/authrequest/run.go`).
14. **One bootstrap account, pinned in `TelarkConfig`.** Only a completed replacement request moves it ([Recovery requests](../CONFIGURATION.md#recovery-requests)), and only the exporter writes `status.bootstrap` or deletes the `TelarkConfig` (the policy `telark-bootstrap-anchor`). `telark auth reset` empties the account's passkeys and anchor and keeps the pin.
15. **The bootstrap account answers to its anchor.** Its session counts only with a sign-in proof, an approval only with its assertion, and, once the anchor holds a passkey, a new passkey only with a co-sign, each verified by the exporter itself against the anchor (`services/exporter/internal/bootstrap/proof.go`), never on auth's word.

## Not provided by the code

Facts an operator or reviewer should not assume otherwise:

- No login lockout, and no request rate limiting beyond auth's four public sign-in starts ([Sign-in rate limits](#sign-in-rate-limits)). A flood from many real addresses can hold a start at its per-route limit, so sign-in answers 429 to everyone while it lasts, and a wrong `RATE_LIMIT_TRUSTED_HOPS` weakens the per-client limit only.
- The public `POST auth/login/start` shows which email is the bootstrap account: only that account's start answers the `telark_signin` cookie and a 64-byte challenge. Accepted: the email is no credential, and the sign-in still takes the account's passkey.
- Valkey traffic is not encrypted unless you turn TLS on (`valkey.tls.enabled`, [Valkey](#valkey)); by default it stays inside the release namespace, behind Valkey's users and NetworkPolicy.
- Valkey's users don't separate databases: auth uses database 1, and what keeps the other services out of it is the `auth:` prefix, not the database.
- A cluster admin, or anyone who may delete ValidatingAdmissionPolicies, can remove the CRD write guard and the `telark-bootstrap-anchor`, `telark-auth-request`, `telark-service-account-token` and `telark-pod-exec` policies; no Telark ServiceAccount can.
- The exporter checks the pinned bootstrap account's assertions only: a compromised auth can still create a session for any other account, and so can whoever holds auth's signing key and writes auth's Valkey keys, by forging the entries that decide who registers a passkey. Keep Secret reads, `pods/exec` and the create of pods in the release namespace to cluster operators.
- The exporter can't check an assertion's relying-party hash or origin, since the relying party follows the request's host when `RP_ID` is unset. A compromised auth can relay a real sign-in, approval or co-sign of the bootstrap account while its owner is at the keyboard. The times a proof binds (a session's start, a co-sign's issue time) are auth's, which the exporter only holds to within 5 minutes of its clock.
- The admission policies leave with the release. Between an uninstall and a reinstall, anyone who may edit the release namespace can delete the `TelarkConfig` or plant a `Passkey`, and the next exporter start seeds an empty anchor from the stored passkeys ([Full teardown](../INSTALL.md#full-teardown)).
- The bundled Kyverno fails open unless the operator sets `kyverno.features.forceFailurePolicyIgnore.enabled=false`: while its webhook is unavailable, admission lets requests through, plan policies in `Enforce` included ([CONFIGURATION.md](../CONFIGURATION.md#policy-engine-fail-open)).
- NetworkPolicies restrict egress for the registry reader, the image scanner and Ollama only; egress from every other Telark pod is open. Only the notifier's webhook deliveries and the registry reader check, in process, the address they dial.
- CORS in `x-ware/cors` sends no headers unless `CORS_ALLOWED_ORIGINS` lists exact origins (an entry holding `*` is ignored, in the analyzer too); the dashboard proxies every API on its own origin.
