---
name: auth-and-sessions
description: Use when changing login, sessions, passkeys, service identities, a route's requirement or capability, guards, grants, rate limits, RBAC or admission policies, in `services/auth`, any `internal/authz/`, `internal/x-ware`, `internal/api/auth` or the chart's `policies/` and `rbac/` templates.
---

# Auth, sessions and authorization

- **Auth and security code** (service identities, sessions, passkeys, the bootstrap anchor, admission policies, RBAC) has the strictest bar: only what the design needs, through the existing mechanism, failing closed on every decision. No second authorization path, no copy of a verification routine, no test seam or test-only export in production code, nothing added just to tick a task. When the clean change is unclear or bigger than planned, stop and report instead of patching around it. Every such change gets an independent review before it counts as done.

The pinned bootstrap account, its passkeys and sessions, and `AuthRequest` objects: also read `bootstrap-account`. `docs/security/` changes in the same diff.

## Security model (essentials)

Full model, RBAC table and invariants: [docs/security/](../../../docs/security/README.md).

- **Features**: `features.rbac.enabled` (default off) picks a password-only `admin` or users, groups, roles and the bootstrap account; `features.protectionPlans.enabled` (default off) gates the plan engine. Each service reads its flag once at start. A route a mode turns off carries `Requirement.Disabled` and answers 403 `rbac_disabled`, `single_admin_disabled` or `protection_plans_disabled` in the middleware, so a new route in a gated group gets that mark. The `Group`, `Passkey` and `AuthRequest` CRDs follow the first flag and `ProtectionPlan` the second ([docs/CONFIGURATION.md](../../../docs/CONFIGURATION.md#optional-features)).
- **Browsers** send the session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https; one name per install), which x-ware turns into the `X-Session-Token` header API clients send. A change relying on the cookie alone also needs `X-Requested-With`. The token is 32 random bytes and never appears in a URL; only `session-<sha256>` is stored (a `Session` CR), and that name is no credential.
- **Services** send `X-Service-Token`: their own projected ServiceAccount token (audience `telark`, read from `TELARK_SERVICE_TOKEN_FILE` on each call), which the exporter and discovery check by TokenReview and map to a service by ServiceAccount (`TELARK_SERVICE_CALLERS`). No shared token. Redis entries are HMAC-signed with per-signer keys, never a token: `TELARK_AUTH_SIGNING_KEY`, `TELARK_EVENTS_SIGNING_KEY`, `TELARK_SCANNER_SIGNING_KEY` (calls to the scanner), and a per-process key for the exporter's grants cache.
- **Every route** has an explicit requirement in `services/<svc>/internal/authz/requirements.go` (Public, Authenticated, Internal, or a level on a scope, optionally with a deny rule); unmapped routes are denied. A service token counts only on routes that list that service in the receiver's `internal/authz/capabilities.go` (exporter, discovery): a new service call needs its entry there, or it gets 403. The exporter's `tests/authz/called_routes_test.go` scans each Go service's source for the exporter routes its `api` clients can reach and fails on one missing from its list, even if another service lists it; the analyzer's Python calls are checked by hand.
- **Grants** (`x-ware/authz`): levels ReadOnly < Contributor < Owner < Admin per scope, `ALL` covers every scope; roles come from the user and their groups; only active users and active, unexpired roles count; **deny rules beat any level**.
- **Guards** in handlers limit what a caller may change (no granting a role above your own level, no editing your own roles): `services/exporter/internal/authz/`, `services/auth/internal/authz/guard.go`.
- **Kubernetes**: one ServiceAccount per service. discovery (read on workloads, write on plan policies) and the analyzer (read-only) have ClusterRoles; the exporter has a namespaced Role naming each `telark.io` resource, plus `system:auth-delegator` for TokenReview; auth, ui and the scanner have none. The optional CRD write guard (`crds.guard`) restricts direct CRD writes. With RBAC on, policies keep `status.bootstrap` and `TelarkConfig` deletes to the exporter (`telark-bootstrap-anchor`) and rule `AuthRequest` creates (`telark-auth-request`). Always on, others leave token requests for Telark ServiceAccounts to the kubelet (`telark-service-account-token`) and limit exec into the release namespace to `app.security.exec.allowedUsers` (`telark-pod-exec`).

## Internal routes

- A guard can't tell one service's token from another's: `identity.Internal` only says the capability map listed the caller on the route. A write route whose fields belong to different services gets one route per writer, each listed for that service alone, and its guard lets an Internal caller send only the keys that service writes, refusing any other (`GuardConfigPatch` for auth, `GuardClusterPatch` for discovery, pinned by `TestEachConfigWriteAnswersOneService`). Never `if identity.Internal { return true }` on a body that also holds a field deciding who signs in or what a role grants.
- An Internal route taking results for work the service handed out (`POST inventory/registry/results`) accepts only items of the last work list it issued (kept in Valkey with a TTL), never any item the inventory holds; its test posts an item the list didn't name.

## Credential routes

- A route taking a guessable credential (the password login) is rate-limited and fails closed: when Valkey can't count, auth answers 503, never lets the attempt through (`ratelimit`). Other limited starts fail open, since they then fail at their own write. Its test stops the store and checks the 503.
