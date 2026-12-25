# Security model

How Telark authenticates people and services, authorizes each request, and what it may do in the cluster. To report a vulnerability, see [SECURITY.md](../../SECURITY.md). Paths starting `x-ware/` or `api/` are under `internal/`.

## Trust boundaries

| Boundary | Credential | Enforced by |
|---|---|---|
| Browser or API client → auth, discovery, exporter, analyzer | session cookie, or the `X-Session-Token` header for API clients ([Sessions](#sessions)) | `x-ware/authz` in every Go service, `services/analyzer/api/authz.py` in the analyzer |
| Service → service | the pod's own ServiceAccount token in `X-Service-Token` | TokenReview and the receiver's capability map ([Service identities](#service-identities)) |
| discovery, registry reader → image scanner | HMAC signature in `X-Scanner-Signature` | the scanner (`x-ware/authz/request.go`) |
| Service → Kubernetes API | the service's own ServiceAccount | chart RBAC ([Kubernetes privileges](#kubernetes-privileges)) |
| Anyone → Telark CRDs directly | Kubernetes identity | CRD write guard, on and enforcing by default |
| Operator → `AuthRequest` (`telark auth enroll`, `telark auth reset`) | Kubernetes identity holding `telark-auth`, and for a reset the `authrequests/reset` right | RBAC and the policy `telark-auth-request`, both with `features.rbac.enabled` |
| Workload changes → cluster | Kubernetes identity | Kyverno policies rendered from active protection plans (`features.protectionPlans.enabled`) |
| Services → Valkey | one ACL user per service, TLS optional | Valkey ACLs and NetworkPolicy, and signatures on what drives a decision ([Valkey](#valkey)) |
| analyzer → Ollama | none | NetworkPolicy: only analyzer pods reach port 11434 |
| auth → Google (optional) | none, Google's JWKS verifies ID tokens | only when `TelarkConfig.oidc.egressAllowed` is set |
| discovery → webhook targets (optional) | HMAC-SHA256 per delivery, keyed by the target's `whsec_` secret | the receiver. Discovery's dial-time guard always refuses loopback, link-local and the NAT64 and 6to4 prefixes, and private addresses unless the target sets `allowPrivate` ([webhooks](../CONFIGURATION.md#webhooks)) |

The chart exposes only the UI through Ingress or HTTPRoute.

**The release namespace is the outer boundary.** Anyone with one of these rights on it can act as any Telark user, and Telark can't tell the difference:

- `helm upgrade` of the release, which sets the images, the guard and the admission policies.
- `pods/exec`, `pods/attach` or ephemeral containers (limited to `app.security.exec.allowedUsers`): a shell in a Telark pod holds its token, signing keys and memory.
- Creating a pod or workload under a Telark ServiceAccount, which namespace `edit` includes.
- Secret read together with a way into Valkey: auth's signing key and Valkey password forge the entries that decide who registers a passkey.
- An entry in `crds.guard.extraAllowedUsers`, which may write `Session`, `User` and `AccessRole` objects directly.

Only the first three reach the pinned bootstrap account once [its anchor](#the-anchor) holds a passkey, since they can run code as the exporter.

**Operator duties.** Give these rights to cluster operators only. Turn on Kubernetes audit logging for the release namespace, covering at least `pods/exec`, Secret reads and writes (Helm stores releases in Secrets) and `telark.io` writes: many clusters, EKS included, ship with it off. Without it, an auth request leaves only its `AuthRequest` object, the exporter's log lines, its notices and the request in `TelarkConfig`.

## Authentication

### Modes

`features.rbac.enabled` picks who can sign in ([features](../CONFIGURATION.md#optional-features)). With it off, the default, one built-in `admin` signs in with a password ([Single admin](#single-admin)). With it on, accounts, passkeys, OIDC, groups, roles and the bootstrap account apply, and the sections below describe that mode unless they say otherwise.

Each service reads `RBAC_ENABLED` and `PROTECTION_PLANS_ENABLED` once at start and exits on a missing or unparsable value. A route a mode turns off stays mapped and is refused in the middleware, before any handler and for every caller, whatever its grants: 403 `rbac_disabled` (passkeys, OIDC, registration, invites, auth requests, user creates and deletes, group and role writes, plan decisions, with RBAC off; user patches stay on, limited to the caller's own profile by `GuardUserPatch`), `single_admin_disabled` (password login and change, with RBAC on) or `protection_plans_disabled` (plan and report routes, with plans off). The chart installs the `Group`, `Passkey` and `AuthRequest` CRDs only with RBAC on, and `ProtectionPlan` only with plans on; turning a flag off removes none.

### Single admin

With RBAC off, the exporter seeds one `User` named `admin` (Active, built-in Admin on `ALL`, no `bootstrap` marker), so the one authorization check, the session cookie and the resolvers serve both modes with no branch.

- **Credential.** The chart renders the Secrets `telark-admin-credential` and `telark-initial-admin-secret` empty, with no `lookup` and no random function. At every start the exporter reads the credential and returns if `passwordHash` is set; the hash is never regenerated or overwritten. Otherwise it draws a password (128 bits from `crypto/rand`), writes the bcrypt hash with the `resourceVersion` it read (a replica that loses the race re-reads), and only the winner writes the password to the initial-admin Secret (key `password`). A failure after the hash is written clears it again, and the exporter exits to retry on the next start.
- **Never exposed.** The password is not logged, put in a values file or ConfigMap, or returned by an API.
- **Login.** `POST /api/v1/auth/login/password` is rate-limited and answers a generic 401 on any failure. Auth forwards to the exporter's Internal route, which verifies the password itself and creates the `Session` through the existing code.
- **Change.** `PUT /api/v1/auth/admin/password` verifies the current password and takes a new one of 12 to 72 bytes (bcrypt's limit). It writes the hash, empties the initial-admin Secret (the Secret stays) and deletes every `admin` session.
- **Guard.** A policy beside the OIDC trust guard lets only the exporter and `crds.guard.extraAllowedUsers` set a non-empty `passwordHash`. Clearing is allowed: removing it and restarting the exporter is the reset ([procedure](../CONFIGURATION.md#single-admin)).
- **Role.** The exporter may get and update the credential and initial-admin Secrets by name, and neither create nor delete a Secret, so a compromised exporter can't mint a ServiceAccount token.
- **Switching.** Turning RBAC on, the exporter deletes `admin` and its sessions, and Helm drops the credential Secret. Turning it off, the exporter deletes every non-admin session and seeds `admin`; the bootstrap account, users, groups, roles and passkeys stay stored and dormant, and the `Group`, `Passkey` and `AuthRequest` CRDs stay.
- **Plans.** With plans on and RBAC off, approval is automatic, since no other account exists to approve.

### Sign-in rate limits

The public starts write to Valkey before the caller proves anything, so auth limits them in one-minute windows ([settings](../CONFIGURATION.md#sign-in-rate-limits)): password login, passkey sign-in, passkey registration, auth request approval and the Google nonce. The admin password change is limited too, against guessing the current password. No other route is limited.

- `RATE_LIMIT_PER_CLIENT` applies per client and `RATE_LIMIT_GLOBAL` per route, then **429** with `Retry-After`.
- The client is the `X-Forwarded-For` entry `RATE_LIMIT_TRUSTED_HOPS` from the right, else the peer address, and a whole /64 for IPv6.
- Without Valkey the password login answers **503**, since its guesses would go uncounted. The others pass, and a start then fails at its own write.

### Sessions

- **Creation.** Only a password login (RBAC off), a passkey login or an OIDC callback of an active account creates one. Registration alone doesn't.
- **Token.** 32 bytes from `crypto/rand`, valid `SESSION_EXPIRY` hours with no sliding refresh, never accepted in a query parameter.
- **Cookie.** The token is returned only as a cookie: `HttpOnly`, `Secure`, `SameSite=Strict`, host-only. Its name is `__Host-telark_session` when every `features.rbac.passkey.origin` is https (read in both modes), else `telark_session`, and each service reads only the name the chart chose (`SESSION_COOKIE_HOST_PREFIX`).
- **Storage.** A `Session` CR named `session-<sha256(token)>`. The raw token is never persisted, and a raw token in a path is refused: clients use that name or `self`.
- **End.** Logout deletes the session, clears the cookie and always answers 200. Expired sessions are refused, and purged only when the same user gets a new one: there is no global sweeper.

#### The bootstrap account's sessions

The pinned account's passkey signs the session it opens, so a session written straight to the API server, or created on auth's word, resolves to nobody (`services/exporter/internal/bootstrap/proof.go`).

- **Start.** Auth creates the session, its token and times at the start and keeps them until the finish in a 60-second cookie, `telark_signin` (same attributes and host prefix), never in Valkey. The challenge binds the session's name and both times (`BindingOf` in `api/auth/webauthn.go`).
- **Finish.** It refuses a cookie naming another session than the signed challenge.
- **Create.** The exporter requires a valid assertion of an anchored passkey for that binding, read on the API server's status, with a start within 5 minutes of its clock and a lifetime of at most `SESSION_EXPIRY` (403 otherwise).
- **Each use.** The exporter checks the proof again whenever it resolves the session: an unproven one is expired (410), and an unreadable status is a fault. A passkey that leaves the anchor therefore ends its sessions at their next request.
- **Reads** never return `spec.proof`.
- **A 403 `bootstrap_session_unproven`** means the passkey isn't anchored or can be synced under [device-bound only](#device-bound-only), the clocks differ by more than 5 minutes, or the exporter's `SESSION_EXPIRY` is below auth's. Auth's WARN line gives the reason.
- **Known gaps.** After a replacement, the new account's earlier sessions resolve until the exporter's config mirror shows the new pin. Discovery's 30-second cache keeps a revoked session working on its routes that long.

### Passkeys (WebAuthn)

- **Relying party.** `RP_ID` and `RP_ORIGIN` (`features.rbac.passkey.id` and `origin`). When empty they are derived from the request's host headers, so set both in production. WebAuthn needs https or `http://localhost` ([INSTALL.md](../INSTALL.md#access-the-dashboard)).
- **Verification.** `go-webauthn` verifies every registration and assertion. A credential it refuses isn't registered, and there is no fallback parser.
- **Storage.** `Passkey` CRs holding only the public key, written through the exporter's Internal routes.
- **Reads** skip the response cache, so a cached or planted list can't keep a revoked passkey signing in.

#### Challenges and enrollment tokens

- **A challenge is single-use.** Valkey holds only its SHA-256 digest, for 60 seconds, so reading Valkey doesn't let anyone answer it. A finish spends only the ceremony its signed data names, so another start or a stray finish can't keep an account from signing in.
- **An enrollment token is single-use.** The finish spends it atomically, after the credential verifies and before anything is written, so a canceled ceremony leaves the link usable and only one ceremony per link saves a passkey.
- **The raw token** is returned only to whoever created it, and Valkey stores its digest. No log line carries it, and links carry it in the URL fragment, which browsers never send to a server.

#### Signed registration entries

Every Valkey entry that decides who registers a passkey (enrollment tokens and invites, ceremony owners, pending self-registrations, passkeys awaiting a co-sign) is HMAC-SHA256 signed with auth's own key, carries an expiry and is bound to its Valkey key. An entry that doesn't verify reads as absent. So a Valkey writer without that key can enroll no passkey and turn no self-registration into an Admin.

#### Who may open a registration

- A session, for its own account.
- A one-time enrollment token: the user's own link for another device, or an invite.
- A bare email naming no existing account, only while self-registration is on (off by default). It never enrolls an existing account, nor the `BOOTSTRAP_ADMIN` email, which only an [auth request](#the-auth-request) enrolls. If the setting can't be read, auth keeps the last value, off at start.

Auth refuses to start without a bootstrap admin.

#### Invites

An invite is an enrollment link for another user. Its holder can sign in as the target, so issuing one is capped like a role assignment.

- **Issuer.** Owner on `users`, with every level the target holds within the issuer's own on that scope.
- **Refused targets.** The caller's own account, the bootstrap account (an auth request only), an administrator unless the caller is Admin on `ALL`, and suspended or terminating accounts.
- **Recovery.** A link for an account that already has a passkey takes the bootstrap account or Admin on `ALL`, and that account is notified when it is created and when it is used.
- **One live link per account.** A new link revokes the previous one, and any stored passkey closes a pending invite. Every dead link gets the same answer.
- **Expiry.** The TTL and the signed expiry decide (`ENROLL_INVITE_TTL_SEC`, always 10 minutes for an auth request). `status.invite` on the user is display only, and no session can write it.

#### Auth request approvals

The public routes `POST auth/bootstrap/requests/{id}/assert/start` and `.../finish` approve or deny an open [auth request](#the-auth-request). They need no session, because a sign-in would cancel the request.

- **Binding.** The challenge binds the request id and the action, and the finish takes a user-verified assertion of one of the pinned account's passkeys. A replay, another request's or account's assertion, or a deny turned into an approval is refused.
- **Approve.** The exporter verifies the assertion again against the anchor, on the status its write replaces, so auth's word alone approves nothing (403). An approval creates no session.
- **Deny** only cancels, so the exporter asks for no proof. It answers 409 while the account is frozen.
- **A recovery can only be denied**, never approved.

### OIDC (Google)

- **Trust anchor.** Settings live in `TelarkConfig` and are re-read on every callback. The optional key set lives in the Secret `telark-oidc-trust-secret`, which only the exporter and `extraAllowedUsers` may write ([OIDC.md](../../services/auth/OIDC.md)). A change reaches every auth replica in about a minute.
- **Verification.** Auth checks the ID token locally: signature, `aud`, `iss`, `exp`, a single-use nonce and `email_verified`. Google's keys are cached in process memory only. There is no code exchange and no client secret.
- **Who may change it.** The OIDC settings, self-registration and auth alerts take the bootstrap account, because whoever controls the trust anchor can mint a login for anyone. OIDC also needs Admin on `settings`. The exporter accepts them from auth alone.
- **Matching.** By provider, issuer and subject, then by the unique email of an account with no identity yet. An ambiguous email, or an account that already has a passkey or another provider, gets 409, because stored emails aren't verified. An unknown email creates a ReadOnly user **whatever the self-registration setting**.
- **The bootstrap account** is passkey only, even before its first enrollment (403).

### Service identities

- **The token.** Each service pod mounts a projected token of its own ServiceAccount, audience `telark`, valid 10 minutes, so it is no credential for the Kubernetes API. ui and the scanner get none. No Secret holds a token and no two services share one.
- **The check** (`x-ware/authz/servicetoken.go`). The exporter and discovery send it to TokenReview and map the named ServiceAccount of the release namespace to a service through `TELARK_SERVICE_CALLERS`. Any other identity is 401, and auth accepts no service token. A verdict is cached for at most 60 seconds, so a deleted pod's token stops working within a minute. A review that fails is 503, never cached. A receiver refuses to start when one ServiceAccount maps to two services.
- **The capability map** (`internal/authz/capabilities.go` in each receiver) lists, per route, the services that may call it. Any other service gets 403 before the handler. Only on a listed route is a caller Internal: it may name the acting user in `X-User-ID`, and the guards' exemptions for Internal callers apply.
  - **On the exporter**, auth gets the identity, bootstrap, cleanup, config and notification routes. Discovery gets the application, snapshot, report, plan, category and notification routes, `config/cluster` and the authorization reads. The analyzer gets config, application, plan and category reads.
  - **On discovery**, another discovery replica gets the application reset, and the registry reader its three `inventory/registry` routes.
- **The image scanner** has no Kubernetes identity. Its callers sign the method, path, query, body, time and a nonce with `TELARK_SCANNER_SIGNING_KEY`, which opens the scanner and nothing else.
  - A signature is good once within 2 minutes. The scanner remembers a bounded set in memory, refuses calls while it is full and **forgets it on a restart**.
  - Its process is non-dumpable, so Trivy, which runs as the same user, can't read its keys from `/proc`.
  - It scans only versions in discovery's inventory, and takes a pull token only for a repository a running scan asked for.
- **Signing keys**, each known to its signers only. A service without its key fails its ceremonies or events rather than passing them.
  - `TELARK_AUTH_SIGNING_KEY` (Secret `telark-auth-signing-key`, auth alone): registration entries.
  - `TELARK_EVENTS_SIGNING_KEY` (Secret `telark-events-signing-key`, exporter and discovery): webhook events, queued application updates, the recorded writes on `release:writes` and the erase epoch in `release:epoch`.
  - A random key per exporter process, in no Secret: its grants cache.

## Authorization

### Middleware (`x-ware/authz`)

auth, discovery and the exporter wrap their router with the same middleware (`handler.go`). Per request:

1. It strips `X-User-ID`, `X-Username`, `X-Email` and the ceremony stamp (`X-Auth-Generation`, `X-Auth-Link`), so a client can't inject an identity. Only a service on a route that lists it gets the user and stamp back.
2. Without a token header, the request relies on the session cookie:
   - **A change needs `X-Requested-With`**, public routes included, else 403 `csrf_header_missing`. Another origin needs a CORS preflight to add it, which fails unless `CORS_ALLOWED_ORIGINS` lists it. This stops cross-site forms, sibling subdomains and sign-in CSRF.
   - **Two session cookies count as none**: public routes still run, so logout stays the way out, and others answer 401 `session_cookie_duplicate`.
   - **Known limit: planted cookies.** On https, browsers take the `__Host-` name only from the host itself. Over http nothing stops a sibling host from planting a cookie: a browser without a session then signs in as whoever it names.
3. A route without an entry in the service's `internal/authz/requirements.go` is 403. `Public` routes pass.
4. A service token must pass TokenReview (401, or 503 when the review fails) and the route's list (403). An `Internal` route without one is 401.
5. Otherwise the session resolves to a user and its grants, and scoped routes check them.
6. Only a verdict (no session, expired, not active, suspended) gives 401 or 403. Any other failure is 503, so an outage never looks like a logout. A suspended account gets the code `account_suspended`, which ends its dashboard session.

### Grants (`x-ware/authz/grants.go`, `allow.go`)

- Levels are ReadOnly < Contributor < Owner < Admin, and each covers the lower ones. An unknown level covers nothing.
- A role is a list of `{scope, level, rules}`. Scopes are names such as `applications` or `users`, or `ALL`.
- The user must be active. Their own roles and their groups' roles count only while `Active` and unexpired, and an expiry that doesn't parse counts as expired. Records being deleted grant nothing. A missing group or role is skipped, while a backend error fails the request.
- **Deny first.** A deny rule (`<scope>.<action>.deny`) on the route's scope or on `ALL` refuses whatever any role grants. Then the stronger of the scope's level and the `ALL` level must cover the route.

### Peer calls (`api/clients`)

- Path parameters are escaped and redirects never followed, so a crafted name can't steer a service-token call to another route.
- Lookups that feed authorization skip the response cache, so a planted entry can't change a grant.
- Peer 5xx bodies aren't relayed to users.

### Where each service resolves sessions and grants

| Service | Session lookup | Grants cache |
|---|---|---|
| exporter | informer mirror, API server fallback | Valkey, 60 s, signed and bound to the user, the generation and the issue time. Role and group changes bump the generation, and an older entry or a rolled-back generation bypasses the cache |
| discovery | exporter | in process, 30 s, errors never cached: **a revocation can take 30 s to reach it** |
| auth | exporter | none |
| analyzer | auth's `GET /api/v1/auth/permissions` on every request | none |

Long-lived streams (notifications, insights) re-check their session every 60 seconds and end on a revocation, expiry or suspension, never on an outage. Keep the analyzer's Python copy of the evaluation in step with `x-ware/authz`.

### Handler-level guards

Requirements decide who may call a route, guards what the caller may change (`authz/guard.go` in the exporter and auth).

- **Applications.** Users change only the display name and description.
- **Protection plans.** Users edit, approve and delete through discovery: the exporter refuses lifecycle, approval and policy fields from a session. Plan rules are in [protection plans](../architecture/protection-plans.md#lifecycle).
- **Config.** Each field has its own level for sessions, and no session writes `oidc`, `selfRegistration`, `authAlerts` or `cluster`. Auth's token writes only the first three. `cluster` has its own route for discovery alone, so discovery can't change who signs in.
- **Snapshot manifests** need both snapshot view rules.
- **Own sessions and passkeys only.** The session list isn't response-cached, since a cache hit would skip the owner check.
- **References.** Referenced users, groups and roles must exist and not be terminating. A failed lookup refuses.
- **Role protection flags** (`preventDeletion`, `preventModification`, `preventScopeChanges`, `lockName`, `lockCategory`) hold for every caller. Only a role's creator or an Admin on `ALL` changes them, and nobody does on a built-in role.
- **Finalizers** are set and removed only by auth's cleanup. At uninstall the CLI removes them as the person who runs it, once the CRD guard is gone, so no Job or ServiceAccount of the chart can ([CLI](../CLI.md#telark-uninstall)). That person also needs list and patch on `users`, `groups` and `accessroles`, and list on pods.
- **Storage moves.** The copy Job of `telark upgrade` mounts only the claims it copies and no ServiceAccount token ([CLI](../CLI.md#moving-the-exporters-data)).
- Most exporter guards let Internal callers through, so some deny rules can only be enforced at auth's route.

### Users, groups, roles and the bootstrap admin

- **Membership** is stored on the user and the group, and grants read the user side. The exporter reconciles both at boot, from the user side.
- **Built-in roles** (Admin on `ALL`, and Owner, Contributor and ReadOnly on every built-in scope) are re-applied at every exporter start and can't be edited or deleted.
- **New users** from OIDC or self-registration get ReadOnly, even with the bootstrap email.

#### The bootstrap admin

There is one with RBAC on, named by `features.rbac.adminEmail` (`BOOTSTRAP_ADMIN`). Only an `AuthRequest` creates, promotes or recovers it: auth grants the Admin role and `bootstrap: true` and removes every non-passkey identity. Other admins are ordinary users with Admin on `ALL`.

#### The request object

`telark auth enroll` creates an `AuthRequest` in the release namespace with the email, the creator's Kubernetes username (`spec.requestedBy`) and a one-time X25519 public key. `spec` is immutable.

- **Auth holds no Kubernetes permission.** The exporter serves it the objects and is the only writer of `status`.
- **The sealed link.** Auth seals the link to that key, so only the CLI process that made it can open it. The object, etcd backups and audit logs hold ciphertext.
- **Retention.** Objects are deleted after `AUTH_REQUEST_RETENTION_DAYS`, 30 by default.

#### The pin

`TelarkConfig` `status.bootstrap` pins the one bootstrap account: its first passkey pins it, and each exporter start clears the marker of every other account. If the CRD drops the pin, anchor or freeze (a schema older than the code), the write fails and the run stops.

#### The auth request

Before the pin, `telark auth enroll` acts at once. After it, it opens a request: a **recovery** for the pinned account's own email, or a **replacement** when `BOOTSTRAP_ADMIN` names another one.

- **Opening.** The exporter reads the object back from the API server and refuses a missing, mismatched or already run one. One request is open at a time.
- **Completing** takes `features.rbac.enrollWaitHours` (24 by default) with no sign-in of the pinned account, or, for a replacement only, its [passkey approval](#auth-request-approvals).
- **Canceling.** A sign-in of the pinned account or a deny cancels it.
- **One run at a time.** Auth holds a lock across replicas, and the exporter serializes open, cancel and complete, so a late cancel never lands inside a recovery's last step.
- **Who reads them.** Admins on `ALL`, or only the pinned account while auth alerts are off. No route deletes one.

#### The freeze and its fence

A recovery freezes the account in the exporter for 2 minutes at a time, extended before each step. A lapse stops the run.

- **While frozen**, the account starts and finishes no sign-in or registration, no session mints a link, and the exporter refuses its passkey, identity and session writes.
- **The fence.** A freeze raises a generation under a lock those writes hold to their end, so none is in flight once it returns. Auth stamps each write with the generation its ceremony began under, and the exporter answers 409 to any other.
- **Unstamped writes** on the pinned account are always refused as stale.
- **The link's way through.** Once the link is issued, only the registration it opens passes the freeze, for the link's 10 minutes plus one ceremony.
- **If auth stops while it waits**, the account stays frozen until that window ends.

#### A recovery's run

The account keeps its passkeys until the link registers a new one, and ends with that one alone.

1. **Freeze** the account, and drop its links and open ceremonies.
2. **Revoke** its sessions, and passkeys saved after the request's wait ended, unless no other would remain.
3. **Link.** Auth seals the 10-minute link and waits for its passkey.
4. **Keep.** Auth freezes again and drops links and ceremonies. The exporter deletes every session and every identity and passkey but the new one.
5. **Complete.** In one write the exporter completes the request, makes that passkey the whole anchor and ends the freeze.

When it doesn't go through:

- **A failed `keep`** leaves the request open for the next run. The other passkeys are deleted last, and no passkey, identity or session write runs across the step.
- **No passkey in time**: the account keeps its passkeys, the request stays open and the object ends `Expired`.
- **Canceled meanwhile**: the run stops and deletes only the passkey its own link registered.
- **A passkey saved after the wait** of a recovery that is still open signs nothing in, and the next run or the request's end deletes it, unless it is the last one.
- **A completed recovery** never issues another link.

#### A replacement

It moves the marker and the pin to the account `BOOTSTRAP_ADMIN` names. For 24 hours, while that account has no passkey, a new run re-issues its link, with a notice each time.

#### Notices and logs

- The pinned account is notified of each request, and so is every active Admin on `ALL` while `spec.authAlerts.notifyAdmins` is on (the default). Only the bootstrap account changes that switch.
- Those Admins always hear of a link about to be issued, a completed request and a reset, whatever the switch says. If they can't be listed, the exporter logs an error and only the pinned account is told.
- The exporter logs each request change, and each anchor add or removal, as one INFO line.

#### The reset

`telark auth reset` is the cluster owner's last resort, with no request, wait or approval.

- **What it accepts.** The exporter reads the object back and runs only one that carries `spec.reset`, names the pinned account's current email and never ran, so neither auth's word nor an enrollment's object resets anything. It marks the object first, so one object resets once, and a failed reset needs a new one.
- **What it does.** It deletes the pinned account's sessions, passkey identities and passkeys, empties the anchor and raises the generation, so earlier writes answer 409. Auth then seals a 10-minute link, and the next passkey becomes the whole anchor. The pin and an open request stay.
- **Trace.** The audit log entry, the object, a log line, and a notice to the pinned account and every active Admin on `ALL`.

#### The anchor

`TelarkConfig` `status.bootstrap.passkeys` holds the public keys of the pinned account's passkeys, at most 50 (`services/exporter/internal/bootstrap/anchor.go`). Its [sessions](#the-bootstrap-accounts-sessions), [approvals](#auth-request-approvals) and [new passkeys](#the-co-signed-add) count only with an anchored passkey's signature.

- **Checked by the exporter**: the signature, the binding, the ceremony type and user presence, plus user verification for an approval and a co-sign. It can't check the relying party or the origin ([limits](#not-provided-by-the-code)).
- **An empty anchor is trust on first use**: it takes the account's stored passkeys when the first one is registered and at each exporter start.
- **Deleting a passkey** removes it from the anchor and ends its sessions, but **the last entry stays**, so a compromised auth can't empty the anchor and plant its own passkey. Deleting the last passkey therefore takes a recovery or a reset to get back in.
- **A stored passkey that isn't anchored** signs nothing in: sign in with an anchored one, delete it and add it again.
- **Who may change it.** The policy `telark-bootstrap-anchor`, rendered with RBAC on, lets only the exporter change `status.bootstrap` or delete a `TelarkConfig`, whatever `crds.guard` says, since a deleted config would seed a new anchor from stored passkeys. Anyone may delete it in a terminating namespace.
- **Restores have no exception**: restore a backup into a namespace without Telark. It brings back the backup's anchor, passkeys deleted since included ([Upgrade](../UPGRADE.md#upgrade)).
- **Not protected** from whoever can change admission policies or write etcd.
- **Reads.** Only the pinned account and Internal callers see the anchor and the freeze.

#### The co-signed add

Once the anchor holds a passkey, the exporter refuses the pinned account's plain passkey create (409), except for a recovery link's registration. A new passkey needs the signature of an anchored one:

1. Auth verifies the new credential and holds it for 120 seconds in a signed entry.
2. The dashboard asks for an existing passkey, over a challenge that binds the new credential's id, public key and issue time.
3. The exporter verifies that user-verified assertion against the anchor (403 otherwise), with an issue time within 5 minutes of its clock, so a kept co-sign can't re-add a deleted passkey.
4. It anchors the passkey, then stores it, and undoes the first when the second fails.

#### Device-bound only

With `features.rbac.deviceBoundOnly` (off by default, [settings](../CONFIGURATION.md#device-bound-bootstrap-passkeys)), the exporter anchors and stores no bootstrap passkey that can be synced, and accepts no assertion of one, so its sessions end too. Without attestation the flag is the authenticator's own word: this keeps a synced copy out, not a hostile registrant.

#### Privilege edits, administrator accounts and deletion

**Privilege edits** (`services/exporter/internal/authz/guard.go`):

- Profile edits are for your own account only, and only its owner changes `email` and `username`.
- Roles need Owner on `users`, groups Owner on `groups`, and account status Admin on `users` plus the `suspenduser` rule. Nobody changes their own roles, groups or status.
- Granting is capped at your own level on every scope: assigning or authoring a role, adding a member to a group that carries one, or re-enabling an expired one. Taking away is capped the same way.
- A session never sets `bootstrap`, `identities` or invite status. Once an account is pinned, nobody moves the marker, Internal included (409).
- Sessions can't write `type: built-in` roles, and an unknown deny rule is refused (400). A stored rule that isn't a full key denies nothing.
- Body keys must match the field names exactly (400), because Go's decoder ignores case and the guards don't.

**Administrators and bootstrap accounts** (`visibility.go`):

- A caller below Admin on `ALL` gets 404 for them and doesn't see them in lists.
- Everyone else reads the bootstrap account as "Bootstrap account", without its email, in reads, lists and notices.
- The bootstrap account is never deleted through the API, and only it edits its own record or group membership. No session may give its email to another account or move it.
- An Admin on `ALL` may delete or suspend another administrator. Nobody deletes their own account.
- A change that leaves no active Admin on `ALL` answers 409 for every caller. The check reads and then writes, so **two concurrent removals of the last two admins can both pass**.

**Deletion** goes through auth and needs Owner on the scope plus the delete rule. A record being deleted grants nothing and refuses edits (410). Cleanup purges a user's sessions, enrollment link, references and notifications before the record goes.

## Input validation

Typed text goes through one shared check (`internal/api/text`), which trims, refuses invalid UTF-8, control characters and invisible format characters (zero-width, bidi overrides), and enforces length, character set and item count. A refusal is a 400 naming the field. Text nobody typed, such as session device metadata, is cleaned and cut instead.

- **Two layers.** Handler limits are constants in each service (the exporter's in `services/exporter/internal/constants/inputs.go`), and the CRD schemas in `charts/telark-crds` mirror them, so a write that skips the handler is still refused (422, or 400 on the config route).
- **Names.** Usernames, group and role names take `[a-zA-Z0-9_-]`, and namespaces are DNS-1123 labels.
- **Body size.** 1 MiB in the Go services, 64 KiB in the analyzer and for the OIDC key set. The Go services answer 413, never truncate.

## Kubernetes privileges

Each service runs under its own ServiceAccount, such as `telark-discovery-service-sa`. The rules are in `charts/telark/templates/rbac/`.

| Service | Cluster-wide | In the release namespace |
|---|---|---|
| discovery | **read** core workloads, ConfigMaps, Secrets, PVCs, ServiceAccounts, events, namespaces, apps, batch, networking, HPAs, VPAs, pod metrics and `applications`; with plans on, create, list, update, patch and delete Kyverno `namespacedvalidatingpolicies`; with the release pairing policies on, read those two and their bindings, by name; create `tokenreviews` | create `serviceaccounts/token` for `telark-kubelet-reader-sa` only |
| exporter | `system:auth-delegator`, to check tokens | full access to each `telark.io` resource, named without a wildcard; get, update and patch on the status of `applications`, `authrequests`, `protectionplans` and `telarkconfigs`, and, by name, on the OIDC trust Secret (RBAC on) or the admin credential Secrets (RBAC off); with releases on, get and update on the release key Secrets the chart made, by name; read PVCs |
| analyzer | get and list pods, events, services, apps workloads, PDBs, HPAs, NetworkPolicies | none |
| auth, scanner, ui | none, and no Kubernetes API token mounted | none |
| kubelet reader (no pod) | get `nodes/stats` and `nodes/metrics` | none |
| registry reader | none | none: a cluster admin grants `get` on one Secret ([Registry credentials](#registry-credentials)) |

No service can create RBAC objects, escalate, bind or impersonate. But discovery writes Secrets, ServiceAccounts and workloads in every namespace, so **a compromised discovery pod is close to cluster-admin**. It also sends the webhooks, so a flaw in that egress path runs with that access. Protect it first.

**Pods.** Every Telark container runs as non-root without privilege escalation, a read-only root filesystem, all capabilities dropped and seccomp `RuntimeDefault`.

**Kyverno objects:**

- **Plan policies** are created only by discovery and labeled `telark.io/protection-plan`. Their messages name the requester, so whoever reads Events in the target namespace sees who tried a refused change.
- **`telark-inject-modifier`** stamps who last changed an object, outside the Telark and system namespaces. It fails open and skips Secrets ([settings](../CONFIGURATION.md#last-modified-annotations)).
- **The uninstall hook** `telark-kyverno-webhook-cleanup`, with the bundled Kyverno, runs under a ServiceAccount that exists only during an uninstall. It may delete only Kyverno's own controllers and webhook configurations, by name. An upgrade that turns the bundled Kyverno off runs the same hook after Kyverno is removed: its ServiceAccount exists only for that Job, may read pods and Kyverno's two Services in the namespace, and may delete only those webhook configurations. It selects the ones labeled `telark.io/bundled-kyverno`.

**CRD write guard** (`crds.guard`, on and enforcing by default, `enforce: false` only audits). It covers every `telark.io` resource and subresource in every namespace.

- Only the exporter and `extraAllowedUsers` write. Creating an `AuthRequest` in the release namespace is left to its own policy.
- A second policy guards the OIDC trust Secret with RBAC on, so namespace `edit` can't plant a key set and mint logins, or the admin credential's `passwordHash` with RBAC off, so it can't plant a hash. Clearing the hash stays allowed (the reset), so someone with `edit` can clear it, restart the exporter and read the new initial password. The guard makes that takeover visible (a new initial password, every `admin` session ends), not impossible: keep namespace write rights with cluster operators.
- Both let anyone delete in a terminating namespace.
- The CRD schemas also pin `Session` names to `session-<64 hex>` and `User` `spec.status.phase` to `active`, `inactive` or `suspended`.

**Auth requests** (`templates/policies/auth-request-policy.yaml`):

- **The role.** The ClusterRole `telark-auth` (create and read `authrequests`, get `telarkconfigs`) isn't aggregated into `admin` or `edit`, and is bound only to `features.rbac.enrollSubjects`, empty by default. A cluster admin needs no binding. The role, its binding and the policies below render only with RBAC on.
- **The policy** `telark-auth-request` fails closed. `spec.requestedBy` must equal the caller's username, finalizers are refused, and only the exporter updates or deletes, with no exception for `extraAllowedUsers`, except in a terminating namespace.
- **A reset** also needs `create` on `authrequests/reset`. The ClusterRole `telark-auth-reset` grants it and the chart binds it to nobody.
- **Audit them** in the API server's audit policy:

  ```yaml
  - level: Metadata
    resources:
      - group: telark.io
        resources: ["authrequests"]
  ```

**Tokens and shells.** Two policies, always on in the release namespace, fail closed:

- `telark-service-account-token` admits a token request for a service's ServiceAccount only from a kubelet, so `kubectl create token` is refused even to a cluster admin.
- `telark-pod-exec` admits exec, attach and ephemeral containers only for `app.security.exec.allowedUsers`, empty by default, on every pod of the namespace ([settings](../CONFIGURATION.md#exec-into-telark-pods)).
- **Not closed:** namespace `edit` can create a pod under a Telark ServiceAccount, also through `kubectl debug --copy-to`. Keep it an owner's right.

**Release pairing policies** (`features.releases.pairingPolicy.enabled`, off by default). `pairing.telark.io` and `pairing-digits.telark.io` match creates, updates and deletes of the kinds discovery watches, in every namespace.

- They only add audit annotations: the replaced version, the UID, whether the object changed, whether it was a dry run, and the digits of the replaced version, which expose a retried request. No object value is recorded.
- They can't refuse a write: no validation, `failurePolicy: Ignore` and an `Audit` binding.
- Whoever may write admission policies can edit or remove them, and so falsify or stop the annotations.

**Network** (`app.security.networkPolicy.enabled`, on by default). **None of it applies without a CNI that enforces NetworkPolicy.**

- Ingress is denied by default. The service APIs accept only Telark pods of the release, ui any source on its port, Ollama only analyzer pods, Valkey only its clients.
- **Audit listener** (`features.releases.audit.ingest.enabled`, off by default): exporter port 8444, over TLS, open only to `features.releases.audit.ingest.allowedCIDRs`; an empty list opens it to nobody. Its callers hold a bearer token, `telark-audit-webhook-token` for the API server or `telark-audit-import-token` for file imports, or the Secrets you name instead. The Secrets are mounted in the exporter, so its role gains nothing. Whoever reads the webhook token can send forged audit events and name a false author when the real event is missing.
- **Registry reader egress**: DNS, discovery, the scanner, the API server's own addresses and port (the `kubernetes` EndpointSlice, looked up only on install and upgrade, so a changed control-plane address blocks its Secret read until the next `helm upgrade` or a pinned `services.registry.apiServerEndpoints`) and `services.registry.egressPorts` on internet addresses only.
- **Scanner**: its own pod and policy (`scanner-networkpolicy`). Only discovery and the registry reader reach its port `8081`; it reaches DNS, Valkey and `services.scanner.egressPorts` (443) on internet addresses only, so a redirect Trivy follows from a public image reaches no cluster service and not the cloud metadata address on port 80. Its pod mounts no Kubernetes token, and its environment holds only its own Valkey user's password and `TELARK_SCANNER_SIGNING_KEY`: no service token, events key or webhooks secret. Trivy runs as a child process with an allowlisted environment, so it gets neither of those two.
- **Ollama egress**: DNS, plus 443 on internet addresses only while `app.ollama.autoPull` is on.
- **Internet addresses** are `0.0.0.0/0` minus `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `100.64.0.0/10`, `169.254.0.0/16`, `127.0.0.0/8`, `0.0.0.0/8`, `168.63.129.16/32` (Azure WireServer), `198.18.0.0/15`, `192.0.0.0/24` and `224.0.0.0/3`, and `::/0` minus `fc00::/7`, `fe80::/10`, `fec0::/10`, `::1/128`, `64:ff9b::/96`, `64:ff9b:1::/48`, `2002::/16`, `2001::/32` and `ff00::/8`, fixed in the chart. Pods, nodes or services on other addresses (EKS IPv6 pods, a public pod CIDR) are not excepted. Private registries are unreachable unless listed in `app.security.networkPolicy.privateRegistryCIDRs`, which the scanner and registry reader reach on their `egressPorts`, never Ollama; an entry wider than `/8` (IPv4) or `/32` (IPv6) fails the render.

**Chart-generated secrets** are kept on uninstall. A render without cluster access (GitOps) generates new values each time, so set `app.security.signingKeys` and `valkey.auth.usersExistingSecret` there ([GitOps](../CONFIGURATION.md#gitops-cluster-less-renders)).

### Release values

With [releases](../CONFIGURATION.md#releases) on, discovery records what each write changed. **A secret Telark does not recognize is stored.** The built-in rules go by field names and by the shape of a value; a password under a neutral name such as `mode` passes them.

- **Where it can be:** encrypted (AES-256-GCM) in the Valkey stream and its disk file, in the value store on the exporter's claim, and in every backup or snapshot of those volumes. The ledger holds only keyed hashes. Each value is bound to its object, version and field, so it opens in no other place.
- **Who can open it:** whoever has that data and the value key. The key is in the Secret `telark-release-value-key`, mounted in discovery and the exporter and in no other service. Secret read or `pods/exec` in `telark` is enough to get it. The chart renders the Secret empty, so the key is not in Helm's release data. The exporter may read and update only this Secret and the fingerprint key's, and no Secret you name yourself.
- **Never stored:** any value of a Secret object, values the rules recognize, and values your own [names and patterns](../CONFIGURATION.md#release-values) match. No fallback writes plain text: without a usable key the value is dropped.
- **Still readable without the key:** object names, field managers, names in lists (containers, environment variables, ports, volumes), Kubernetes field names, and about how long a value is. Don't put a secret in a name.
- **Turn it off** with `features.releases.storeFieldValues: false`. This covers values only, not the encrypted field names, and affects new changes only.
- **Erase** a stored value with `telark releases erase`, a command that comes later in v0.4.0. It also removes the encrypted field name, and the record of who changed which object and when stays. It reaches neither the cluster object nor volume backups, so also rotate the secret itself. Removing an old value key makes every value encrypted with it unreadable, copies in backups included, unless the key was backed up too.

[Keys and rotation](../CONFIGURATION.md#release-keys).

### Kubelet reads

Discovery reads usage from each kubelet on port 10250. Every kubelet sees the token it is sent and root on a node could replay it, so discovery never sends its own: it requests a 10-minute token of `telark-kubelet-reader-sa`, which may only `get` `nodes/stats` and `nodes/metrics`. Nothing gets `nodes/proxy`, which would allow commands in any pod.

- The kubelet's certificate is verified against the cluster CA. `DISCOVERY_KUBELET_INSECURE_TLS=true` (off by default, logged when on) sends the token to whatever answers on a node's address, so anyone intercepting that traffic can read node stats until it expires.
- No redirect is followed. Answers are untrusted: capped in size and time, parsed only for the series used, and a failed node is left out.
- A cluster that denies egress by default must allow TCP 10250 from discovery to the nodes.

### Registry credentials

The registry reader reads image metadata in its own pod, so discovery, with its wide role, never contacts a registry. The reader holds no Valkey user and only its three discovery routes. The per-Secret grant limits the reader only: discovery can already read every Secret.

- **By reference.** `TelarkConfig.spec.images.registrySecret` names a Secret, never its contents. Owner and Admin on `settings` set it, no service may, and the exporter logs who did.
- **Read in place.** The reader gets that one Secret each cycle and keeps nothing of it. It can't until a cluster admin grants `get` with a Role and RoleBinding to `telark-registry-reader-sa`, and deleting the binding revokes it. Only a `kubernetes.io/dockerconfigjson` Secret whose `.dockerconfigjson` is at most 1 MiB is parsed.
- **Where a credential goes.** Over https, only to the registry host its `auths` key names and to a token service in the same registrable domain. Redirects never carry it elsewhere, and the dialer refuses loopback, link-local (cloud metadata), multicast and unspecified addresses.
- **Reports.** Discovery refuses metadata for a version it didn't ask for.
- **Pull tokens for the scanner.** The reader mints one only for a repository discovery confirms is in the inventory. **Accepted risk:** ghcr.io is known to return the login itself as the pull token, so the scanner receives the credential of a private ghcr.io image. Use a classic personal access token with `read:packages` only.
- **Answers are untrusted**: capped, checked against their sha256 digest, stored as plain strings. No credential, token or registry answer appears in a log, a response, Valkey or the UI.

## Valkey

The env vars keep their `REDIS_*` names.

- **One user per service** (`valkey.auth.aclUsers` in [`values.yaml`](../../charts/telark/values.yaml), the source of truth for each service's key prefixes), each with a random password in the Secret `telark-valkey-users` and only its own mounted. Valkey keeps only SHA-256 hashes of them, in a memory-backed file. Every service user has `+@all -@admin -@dangerous` and no pub/sub channel, and `default` is `-@all +ping`, for the pod's probes. `SCAN` lists key names of every prefix, so a key name is never a secret. The chart refuses `valkey.auth.enabled=false`.

  | User | Keys |
  |---|---|
  | `auth` | `auth:*` |
  | `discovery` | its coordination, history and cleanup prefixes, `insights:*`, `analyzer:*`, `images:*`, `webhook:*`, the streams `apps:updates`, `notif:events` and `release:writes`, and read-only `release:epoch` |
  | `exporter` | `exporter:*`, `notif:*`, `authz:*`, its response cache and the stream `release:writes`, which it reads and empties, and `release:epoch` |
  | `analyzer` | `analyzer:*`, `insights:jobs`, `images:*` read-only |
  | `scanner` | `images:scan`, `images:vuln`, `images:scanmeta`, and read-only its settings and the image inventory |

  The Go services also share `health_check` and `connectivity:service:*`, which hold no decision. A test checks every pattern against the keys the services build.
- **TLS** (`valkey.tls.enabled`, off by default): clients verify the certificate and host name with TLS 1.2 or later, and refuse to start without a valid CA. They present no certificate ([settings](../CONFIGURATION.md#valkey-users-and-tls)).

## Invariants

Never bypass, weaken or work around these. A change that needs to is a design change: raise it with the user.

1. **Every route has an explicit requirement**, and an unmapped one is denied. Tests fail on a missing or newly public one.
2. **Deny rules win over levels**, on the route's scope and on `ALL`. No code path checks a level without the rule.
3. **Only active users and active, unexpired roles grant anything**, in Go and in the analyzer's copy.
4. **Identity comes from the validated session or a reviewed service token**, never from client headers, the body or the path.
5. **A service is named by the API server, never by its own word.** A new service-to-service call gets an entry in the receiver's `capabilities.go`, never a wider exemption. Tokens and signing keys never appear in logs, responses, Valkey or the UI.
6. **Session tokens are never stored or put in a URL**, and a session name is no credential.
7. **Valkey is untrusted.** A value that drives an authorization decision, a webhook event or a queued application update is signed with its signer's own key, bound to its Valkey key and verified. A bad entry is a miss, never a grant.
8. **An outage is not a denial and not a grant**: resolver failures are 503.
9. **The exporter is the only writer of Telark CRDs**, except that people create `AuthRequest` objects.
10. **Guards run for user callers on every write path.**
11. **The analyzer stays local**: open-weight models through Ollama only, no provider API keys, egress only in connected mode.
12. **CRD schema first.** A field missing from the schema is silently pruned, which can drop security data such as role rules.
13. **An auth request serves the bootstrap admin only.** Its `spec.email` selects an account and grants nothing: any address but `BOOTSTRAP_ADMIN` is refused before any read or write.
14. **One bootstrap account, pinned in `TelarkConfig`.** Only a completed replacement moves it ([Recovery requests](../CONFIGURATION.md#recovery-requests)). A reset keeps the pin.
15. **The bootstrap account answers to its anchor**, verified by the exporter itself, never on auth's word.
16. **The `admin` password hash has one writer.** Only the exporter sets it, once, and never overwrites a set hash; auth forwards a password and never verifies it.

Invariants 13 to 15 hold with RBAC on, 16 with it off.

## Release provenance

Every released image, chart and CLI archive carries a SLSA v1.0 Build Level 3 provenance attestation, made inside the reusable workflow that builds it. Check one with `gh attestation verify <artifact> --owner telark --signer-workflow telark/telark/.github/workflows/<reusable>.yaml`; the artifacts and their workflows are listed in [Build provenance](../PUBLISHING.md#build-provenance).

## Not provided by the code

- **No login lockout**, and no rate limit beyond the sign-in starts. A flood from many addresses can hold a start at its route limit, so sign-in answers 429 to everyone meanwhile. A wrong `RATE_LIMIT_TRUSTED_HOPS` weakens the per-client limit.
- **`POST auth/login/start` shows which email is the bootstrap account**, since only its start sets the `telark_signin` cookie. Accepted: the email is no credential.
- **Valkey traffic is in clear text** unless you turn TLS on.
- **Valkey's users don't separate databases**: auth uses database 1, but only the key prefixes keep services apart.
- **Whoever may delete ValidatingAdmissionPolicies** can remove the CRD guard and the other Telark policies. No Telark ServiceAccount can.
- **A compromised auth can create a session for any account but the pinned one**, and so can whoever holds auth's signing key and writes its Valkey keys.
- **The exporter can't check an assertion's relying party or origin**, since they follow the request's host when `RP_ID` is unset. A compromised auth can relay a real sign-in, approval or co-sign of the bootstrap account while its owner is at the keyboard, and the bound times are auth's, held to within 5 minutes of the exporter's clock.
- **The policies leave with the release.** Between an uninstall and a reinstall, whoever may edit the namespace can delete the `TelarkConfig` or plant a `Passkey` that seeds the next anchor. Finish with the [full teardown](../INSTALL.md#full-teardown).
- **The bundled Kyverno fails open** unless `kyverno.features.forceFailurePolicyIgnore.enabled=false`: while its webhook is down, requests pass, enforcing plans included ([settings](../CONFIGURATION.md#policy-engine-fail-open)).
- **Egress is restricted for the registry reader (DNS, discovery, the scanner, the API server and registries on internet addresses), the scanner (DNS, Valkey and registries on internet addresses) and Ollama only.** Only webhook deliveries and the registry reader check the address they dial.
- **CORS** sends no headers unless `CORS_ALLOWED_ORIGINS` lists exact origins. An entry with `*` is ignored.
