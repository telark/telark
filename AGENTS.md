# Agent instructions for telark

Rules and workflows for coding agents (Claude Code, Codex, Cursor, Copilot, Gemini and others) in this repository. This file is canonical: `CLAUDE.md` only imports it, and the skills under `.claude/skills/` hold the step-by-step procedures. [CONVENTIONS.md](CONVENTIONS.md) is the human rulebook for naming, errors, logging, test layout, commits and PRs. Where a rule is machine-enforced (`.golangci.yml`, `.github/workflows/ci.yaml`, `Makefile`), the enforcing file wins; report drift instead of working around it.

## Repository map

| Path | Contents |
|---|---|
| `services/auth`, `services/discovery`, `services/exporter`, `services/notifier` | Go services (packages of the root module `github.com/telark/telark`): `main.go` plus single-purpose packages under `internal/`; tests under `internal/tests/<area>/` |
| `internal/data`, `internal/rest`, `internal/kcore`, `internal/x-ware` | Shared Go packages the services import: `data` CRD types, constants and Kyverno policy rendering; `rest` the HTTP clients, endpoints and router; `kcore` Kubernetes client helpers; `x-ware` the authorization middleware, CORS, Redis and NATS helpers. Tests under `tests/<area>/` |
| `cmd/telark` | The `telark` CLI that operators install: it works through the Kubernetes API server with the caller's kubeconfig. `main.go` plus packages under `internal/`, tests under `internal/tests/<area>/`, and the Go service rules below apply |
| `services/analyzer` | The analyzer: a Python/FastAPI service that runs local open-weight models through Ollama |
| `charts/telark` | Application chart: services, subcharts (Valkey, NATS JetStream, Kyverno, metrics-server, optional VPA, Ollama), sizing presets in `modes/`, and `values.dev.yaml` (local port-forward settings that Helm never loads) |
| `charts/telark-crds` | CRDs, a standalone chart published to OCI; `charts/telark` depends on it by exact version (re-pinned by `release-charts` on `chart=both`) |
| `ui/` | The dashboard SPA (React, TypeScript, Vite) with its own `package.json`, rules in [`ui/AGENTS.md`](ui/AGENTS.md) and skills in `ui/.claude/skills/`; its version is `ui/package.json`'s |
| `docs/` | `INSTALL.md`, `CLI.md` (the `telark` commands), `DEVELOPMENT.md` (every make target), `PUBLISHING.md`, `CRDS.md`, ADRs; `architecture/`, `security/` and `testing/` for agents and contributors |
| `.github/` | CI (`workflows/ci.yaml`), build and release workflows, composite actions in `actions/` and their scripts in `scripts/` |
| `.claude/` | Agent skills (`skills/`) |

`make help` lists the Makefile targets; `docs/DEVELOPMENT.md` says when to use each.

## System map

What telark is, where things live, and the facts to know before touching code. The linked docs hold the detail, and the code wins over any doc.

### What telark is

A control plane for **protection plans** over Kubernetes workloads. It groups workloads into applications, binds policy templates to a scope (applications or namespaces) and a time window, enforces them at admission through Kyverno, verifies them against live cluster state, and records change history with rollback. It installs as one Helm chart (`charts/telark`) with its CRDs (`charts/telark-crds`).

### Services

| Service | Lang | Role | Reads first |
|---|---|---|---|
| `exporter` | Go | Owns every telark CRD and the snapshot and report volumes; seeds built-in access roles, categories and the `TelarkConfig`; the only stateful service | `services/exporter/README.md` |
| `discovery` | Go | Groups workloads into applications, leader-elected reconcile loop, change history and rollback, protection-plan lifecycle, approvals, violations, reports, Kyverno policies | `services/discovery/README.md` |
| `auth` | Go | Passkey (WebAuthn) and Google OIDC login, sessions, user/group/role deletion cleanup | `services/auth/README.md`, `OIDC.md` |
| `notifier` | Go | Consumes the `telark.applications.update` JetStream events discovery publishes and upserts `Application` through the exporter. Nothing publishes deletes: application deletes go through discovery's reset. Also delivers webhooks: the events the exporter queues on the Redis stream `notif:events` go, signed, to the `app.webhooks` targets | `services/notifier/README.md` |
| `analyzer` | Python/FastAPI | Local incident analysis with an open-weight model (Ollama) over read-only cluster tools; insights in Redis; SSE to the UI | `services/analyzer/README.md`, `ARCHITECTURE.md` |
| `ui` | TypeScript/React | Dashboard SPA in `ui/`, served by nginx; the chart runs its image (`services.ui`) | `ui/AGENTS.md` |

Service relationships and flows: [docs/architecture/](docs/architecture/README.md).

### How it fits together

- Everything that persists goes through the **exporter's HTTP API** (`rest` clients, `/api/v1/...`, port 8080). Only the exporter writes telark CRDs; discovery also patches `applications/status`, and people create `AuthRequest` objects with `telark auth enroll` or `telark auth reset` (the exporter alone writes their status).
- **discovery** watches the cluster, publishes application events to NATS, stores snapshots and history through the exporter, pushes analysis jobs to the Redis stream `insights:jobs`, and creates and deletes the Kyverno `NamespacedValidatingPolicy` objects of active plans.
- **auth** produces sessions; every other API service validates them through the same `x-ware` middleware (the analyzer asks auth).
- Valkey (the `valkey` subchart, which replaced Redis; the env vars and the client libraries keep the Redis name) is shared coordination and cache (leader locks, queues, dedup, insights, authz cache). Each service signs in as its own ACL user (`valkey.auth.aclUsers`, passwords in the chart-generated `<release>-valkey-users` Secret) and reaches only its own key prefixes, but Valkey stays **untrusted**: authorization cache entries are HMAC-signed.

### Security model (essentials)

Full model, RBAC table and invariants: [docs/security/](docs/security/README.md).

- **Browsers** send the session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https, one name per install), which x-ware turns into `X-Session-Token`; API clients send that header. A change that relies on the cookie alone also needs `X-Requested-With`. The token is 32 random bytes; only `session-<sha256>` is stored (a `Session` CR), it never appears in a URL, and that name is no credential.
- **Services** send `X-Service-Token`: their own projected ServiceAccount token (audience `telark`, read from `TELARK_SERVICE_TOKEN_FILE` on each call), which the exporter and discovery check with a TokenReview and map to a service by its ServiceAccount (`TELARK_SERVICE_CALLERS`). There is no shared token. Redis entries are HMAC-signed with per-signer keys (`TELARK_AUTH_SIGNING_KEY`, `TELARK_EVENTS_SIGNING_KEY`, and a per-process key for the exporter's grants cache), never with a token.
- **Every route** has an explicit requirement in `services/<svc>/internal/authz/requirements.go` (Public, Authenticated, Internal, or a level on a scope, optionally with a deny rule). Unmapped routes are denied. A service's token counts only on the routes that list that service in the receiver's `internal/authz/capabilities.go` (exporter, discovery), so a new call from a service needs its entry there, or it answers 403. The exporter's `tests/authz/called_routes_test.go` reads each Go service's source for the exporter routes its rest clients can reach and fails on one its list lacks, even when another service lists it; the analyzer's calls, in Python, are checked by hand.
- **Grants** (`x-ware/authz`): levels ReadOnly < Contributor < Owner < Admin per scope, `ALL` covers every scope; roles come from the user and the user's groups; only active users and active, unexpired roles count; **deny rules beat any level**.
- **Guards** in handlers limit what a caller may change (for example, you can't grant a role above your own level or edit your own roles), in `services/exporter/internal/authz/` and `services/auth/internal/authz/guard.go`.
- **Kubernetes**: each service has its own ServiceAccount. discovery and the analyzer have a ClusterRole (discovery has wide write access for rollback and plan policies, the analyzer is read-only), the exporter has a namespaced Role that names each `telark.io` resource plus `system:auth-delegator` for TokenReview, and auth, notifier and ui have none. The optional CRD write guard (`app.security.crdGuard`) restricts direct CRD writes; the always-on policies `telark-bootstrap-anchor`, `telark-auth-request`, `telark-service-account-token` and `telark-pod-exec` keep `status.bootstrap` and the delete of a `TelarkConfig` to the exporter, rule `AuthRequest` creates, leave token requests for Telark ServiceAccounts to the kubelet and keep exec into the release namespace to `app.security.exec.allowedUsers`.

### Kubernetes objects

- One CRD group, `telark.io` `v1alpha1`: `Application`, `ProtectionPlan`, `TelarkConfig` (these three with a status subresource), `Category`, `User`, `Group`, `AccessRole`, `Passkey`, `Session`, `AuthRequest` (with a status subresource); all namespaced in the release namespace. The object name is the identity (no `spec.id`). Use FQ names (`applications.telark.io`) or short names (`tapp`). Reference: [docs/CRDS.md](docs/CRDS.md).

### Protection plans

Phases `draft`, `pending_approval`, `scheduled`, `active`, `terminated`, `canceled`, `failed` (`data/plans/protectionplan.go`). discovery drives the lifecycle; approval is `automatic` or `required` (Production is always required). While active, discovery renders the plan's templates into Kyverno `NamespacedValidatingPolicy` objects labeled `telark.io/protection-plan=<id>`, in `audit` or `enforce` mode, minus scope exclusions, and checks their health against the cluster. Detail: [docs/architecture/protection-plans.md](docs/architecture/protection-plans.md).

### Build, test, validate

All Go code is one module with one root `go.mod`, and every Go command runs from the repository root. Don't add a `go.work`, a nested `go.mod` or `replace` directives, so every machine and CI build the same way. `go.mod`'s `ignore ./ui` keeps `./...` out of the UI, whose `node_modules` ships a `.go` file.

```sh
go build ./... && go vet ./... && go test -race ./... && golangci-lint run ./services/<svc>/...   # lint one service or ./internal/<pkg>/... or ./cmd/telark/... at a time
helm repo add vpa https://charts.fairwinds.com/stable && make deps && make helm-lint && make helm-validate && make values-docs
# analyzer: see docs/testing (Python 3.15 venv, two pytest runs, coverage >= 98)
```

Tool versions (Go 1.27.4, golangci-lint v2.14.0, kubeconform v0.8.0, Python 3.15), install commands, CI coverage floors and cluster validation (UI → API → backend → Kubernetes): [docs/testing/](docs/testing/README.md). No cluster is available in a cloud session; unit tests, lint, Helm lint and render, kubeconform and the analyzer suite all run without one.

## Working agreements

### 1. Surface assumptions

Don't assume. Don't hide confusion. Surface tradeoffs. Before implementing:

- State your assumptions explicitly. Minor choices (naming, formatting, default values, which approach among equivalents): pick a reasonable option and note it rather than asking. Scope changes, destructive or irreversible actions, or requirements you can't infer from the request or the code: ask first.
- If multiple interpretations exist, present them; don't pick silently.
- If a simpler approach exists, say so. Push back when warranted.

### 2. Simplicity first

Minimum code that solves the problem. Nothing speculative.

- No features beyond what was asked, no abstractions for single-use code, no "flexibility" or "configurability" that wasn't requested, no error handling for impossible scenarios.
- If you write 200 lines and it could be 50, rewrite it. Ask yourself: "Would a senior engineer say this is overcomplicated?" If yes, simplify.

### 3. Surgical changes

Touch only what you must. Clean up only your own mess. The test: every changed line should trace directly to the user's request.

- When editing existing code, don't "improve" adjacent code, comments, or formatting, don't refactor things that aren't broken, and match existing style, even if you'd do it differently.
- If you notice unrelated dead code, mention it; don't remove pre-existing dead code unless asked.
- Remove imports, variables and functions that your changes made unused.

### 4. Goal-driven execution

Define success criteria. Loop until verified. Transform tasks into verifiable goals:

- "Add validation" → "Write tests for invalid inputs, then make them pass"
- "Fix the bug" → "Write a test that reproduces it, then make it pass"
- "Refactor X" → "Ensure tests pass before and after"

Verify each step against its success criterion before moving on. Strong criteria let you loop independently; weak ones ("make it work") need constant clarification.

### In this repository

- **Comments** explain only a non-obvious why (a hidden constraint, an invariant, a workaround), in at most two lines, in Go, Python, templates and `values.yaml` alike. No header comments above functions, types or fields: well-named identifiers already say what the code does, and a comment that needs more than two lines usually means the code needs simplifying.
- **New code ships tested.** Every new or changed line of Go or Python comes with tests that cover it, in the same change, so Codecov's patch check passes. A line no test can reach is named in your report with the reason, never left uncovered silently. Better, remove the branch that can't run: an error our own helper never sets leaves its signature, and every caller's branch with it (a `_` at the callers keeps the dead return; `_` and a one-line why are for a function we don't own, such as `crypto/rand`), and pass a value to the function that already refuses a wrong type instead of asserting it first (`revive` rejects `v, _ := x.(T)`). The lines such a removal rewrites become patch lines, so the path they sit on gets a test in the same change, even one no test reached before.
- **Gates stay strict.** Run linters with the repository's checked-in config: no `--no-config`, override flags or `//nolint`, because they hide real issues and diverge from CI; when a finding is unclear, read the config. Don't weaken a test to make a change pass (if it asserts wrong behavior, flag it), and don't relax a CI check.
- **Auth and security code** (service identities, sessions, passkeys, the bootstrap anchor, admission policies, RBAC) carries the strictest bar. Write only what the design needs, through the existing mechanism, and fail closed on every decision: no second authorization path, no copy of a verification routine, no test seam or test-only export in production code, nothing added just to tick a task. When the clean change is unclear or bigger than planned, stop and report it instead of patching around it. Every such change gets an independent review before it counts as done.
- **Learn from every finding.** When a review, a QA tool (SonarCloud, Codecov, CI) or the user flags a defect, fix it and add the rule that prevents it to this file or the matching skill in the same change, so the same defect never lands twice. A new rule comes with a sweep of the repo for every form it names: fix each breach found in the same change, or list each one in your report as a follow-up.
- **Sub-agents** start without your context. Brief them with the rules that apply to their task (test location, constants, no version bumps, the lint gate) and check their output against those rules before reporting done.
- **Truncated output.** Some agent shells filter long or multi-document command output, sometimes even through a `>` redirect. When completeness matters (`helm template`, multi-document YAML, long greps, file dumps), compare counts with what you expect and re-run unfiltered before concluding that something is broken.
- **Code navigation.** If the code-review-graph MCP server is available and `list_graph_stats` shows this repository indexed, prefer it for callers, impact-radius and test-coverage questions (see the `graph-*` skills); otherwise use normal search.

## Go services

**Layout and ownership**

- Domain logic (orchestration, validation, Kubernetes operations, business rules) lives in its own package under `services/<svc>/internal/<domain>/`. Handlers only decode the request, call the domain package and write the response; controllers and background loops reuse the same package. The logic stays reusable, and handlers stay thin enough to test in isolation.
- A service binary only serves and takes no subcommand. What an operator starts (enroll, uninstall cleanup, a storage copy) is a `telark` command that works through the API server as the caller; a helper that must run in a pod is its own small binary in the image (`services/exporter/cmd/copy-tree`), started by the CLI.
- The exporter owns CRD operations and the storage behind them; other services reach them over HTTP through `rest` clients. The exporter implements those handlers itself and never calls a `rest` client (reusing the module's request and response types is fine), since calling itself over HTTP would be a circular dependency.
- For a new cross-service domain, build in this order: endpoint constants and types in `rest` (`endpoints/<domain>/`), handlers in the owning service wired to its routes, the `rest` client (`clients/<domain>/`), then the callers. A client without a server is dead code, and the handler defines the wire contract.
- Discovery uses `rest` clients only through wrappers in `services/discovery/internal/clients/<domain>.go` (see `applications.go`), which hold its timeouts, circuit breaker and error classification. A few older call sites construct clients directly; don't extend that pattern.
- The shared packages `internal/{data,rest,kcore,x-ware}` belong to the same module as the services, so a change to one lands in the same diff as its callers. No service-specific logic in a shared package. New Kubernetes client logic (informers, dynamic watchers, listers, informer factories) belongs in `kcore`; read it first, it likely has what you need.

**Code**

- Every static string, config value, log message and error string goes in the package's `constants/` folder, not inline in logic. Write no bare `""`, `0` or `1`: use the named constants (`constants.EmptyString`, `constants.DefaultInitValue`, `constants.DefaultIncrementValue`, …; check the service's `constants/` first). `revive`'s `add-constant` rule is on, so magic numbers and repeated strings fail lint.
- A literal repeated in two or more files of a package (operation or kind names, JMESPath expressions, operators, label keys, regexes, format strings) moves to a shared constants file in that package, so there is one place to audit and edit.
- When another feature needs a constant defined in a feature's own `constants.go`, move it to the service's root `constants/` package, remove the original and update the callers; don't import one feature's constants from another, because that creates false coupling. If the constant really belongs to that feature, keep the boundary and define your own.
- All `type` declarations of a package go in one `types.go`; methods and functions stay in their domain files. Don't create empty or doc-only files.
- Remove an unused parameter from the signature and update every caller rather than renaming it `_`. `_ Type` is only for signatures fixed by an interface you don't own.
- Prefer the `slices` and `maps` packages over hand-written loops for membership, index, sort, clone and delete.
- Match the naming, structure and style of the file you're editing. Complexity and function-length limits come from `.golangci.yml`; extract a helper instead of relaxing them. Naming, error and logging rules are in [CONVENTIONS.md](CONVENTIONS.md).
- Spelling is American English everywhere: code, comments, docs, UI copy and CRD descriptions ("enrollment", "behavior", "canceled"). `misspell` enforces it in Go (`locale: US`).
- Compare errors with `errors.Is`/`errors.As`, never `==`, and wrap a cause with `%w` (`errorlint`): a hook or helper that wraps `redis.Nil` would otherwise turn "not found" into a failure. A file that imports `internal/data/errors` as `errors` imports the standard package as `stderrors`. Sentinel errors are named `errXxx`/`ErrXxx`, error types `xxxError` (`errname`).
- A constant that holds `%` verbs is only ever the format of a `fmt` call. Passed as a `%s`/`%v` argument or as a plain message (`errors.New`, a log line, a response message), its verbs print raw and the cause it was meant to carry is lost: build each message in one call that names its context and wraps the cause with `%w`, and test its full text. The cause is never nil there (`%!w(<nil>)`): a failure branch reached without an error, such as a nil result or a missing ack, sets its own cause first.
- A refused `rest` call's `resp.Message`, and the error a client builds from it, reads `HTTP 409: {json}\n`. Anything auth shows a person (a response, an `AuthRequest`'s `status.reason`) carries the exporter's own words through `shared.ExporterMessage`; a failed run's `failf` does it for every error it is given. Its test has the fake send a message and checks the full text.
- Every client the CLI builds takes its `rest.Config` from `kube.Flags` (`Clientset`, `Dynamic`, `RESTClientGetter` for Helm), whose warning handler prints the API server's warnings as kubectl does, one `Warning: <text>` line on stderr per distinct text. A config built another way logs them as raw klog lines.
- Every HTTP request, listener and dial takes a context (`noctx`): the caller's, `t.Context()` in tests (`httptest.NewRequestWithContext`, `net.ListenConfig`), and `context.Background()` only where none exists. Production type assertions are checked (`v, ok := x.(T)`, `forcetypeassert`; `tests/` is excluded, where a panic already fails the test). Declaration comments end with a period (`godot`), and `goimports` groups the imports.
- A value the caller controls (a decoded request path, a header) goes into a log line with `%q`, never `%s`: decoded, it can hold a newline that starts a forged line.
- A handler that answers 304 checks `If-None-Match` with `request.MatchesIfNoneMatch` (`internal/rest/utils/request`), RFC 9110's weak comparison over a list or `*`: a proxy that gzips the body (nginx) turns a strong `"x"` into `W/"x"`. Never use it for `If-Match`, which RFC 9110 compares strongly.
- Only the exporter's own writes move a list generation. A Telark CR written past the exporter (discovery's `applications/status` patch, the CLI, kubectl) either moves the generation from an informer event, as Applications do (`informers.RunApplications`), or stays bounded by the list cache: a list answers 304 only while its blob is cached and its tag's window lasts (`CachedListHandler.notModified`). A new direct writer or a new cached list says which of the two covers it, with a test.
- SonarCloud also reads the Go code. An empty function body, such as a no-op `func() {}` returned as an unlock or cleanup, holds a nested comment that says why it is empty (go:S1186), and consecutive parameters of the same type are grouped (`path, target string`, go:S8209).
- A service's Valkey user holds only the key prefixes listed in `valkey.auth.aclUsers` and no `@admin` or `@dangerous` command, so `KEYS`, `INFO`, `CONFIG`, `FLUSHDB` and pub/sub answer `NOPERM` at runtime, which miniredis never shows. A new key prefix gets its pattern in `charts/telark/values.yaml`, its row in `keyOwners` (`internal/x-ware/tests/redis/acl_users_test.go`) and its line in `docs/security/README.md` in the same change. A row whose key has a constant or builder the test can import (`internal/data`, `internal/rest`, x-ware's clients) is built from it, so a renamed prefix fails the test; a service's own `internal/` constants can't be imported there, which leaves ACL LOG after a live round as their proof. List keys with `SCAN`.
- Commands on one key are not atomic, and its TTL keeps running between them. Code that reads a key in several commands (its type, its value, its PTTL) takes `redis.Nil`, an empty collection or a PTTL of -2 as a key that expired meanwhile: it skips the key, and drops it where it already wrote it, never fails on it or leaves it without its expiry.
- makezero, nilerr, dogsled and nestif were evaluated and left out: they flag `constants.DefaultInitValue` lengths, deliberate fallbacks and multi-return APIs. Don't add them without asking.
- An expected 4xx (a refusal, a bad body) is an answer, not a failure: send it with `SendResponse`, because `LogAndSendResponse` logs `[ERROR]` for any non-nil error whatever the status. Exporter handlers decode bodies through `GetSpec`/`GetSpecFor` (`utils/shared/extract.go`), the one place that maps body errors to 413, 422 and 400; calling `ParseRequestBody` directly bypasses it.
- No CRD requires `spec` at its root, so `SpecToStruct` (and each `Extract*FromUnstructured` around it) returns `(nil, nil)` for a stored record without one: a caller that uses the record answers 500 `spec field not found` first instead of passing the nil on. A handler that reads one user, group or role decodes it through `DecodeOrRespond` (`utils/resources/shared`) on every verb, GET included, so a cause gets one message whatever the route.
- The exporter fences the pinned bootstrap account's writes (`services/exporter/internal/bootstrap/freeze.go`): a handler that creates a `Passkey` or a `Session`, or patches a user's `identities`, calls `authz.GuardFence` before the write and releases it once the write ended, so a freeze finds none in flight and a stale `X-Auth-Generation` answers 409. A new write path of one of those three takes the fence too, with a test, and auth passes it the ceremony's `Stamp`. Lock order: the requests lock, then the fence, then a per-object lock, never the reverse. A freeze call that takes a duration refuses one that isn't positive (`ErrFreezeWindow`), since writing it would end the freeze with a 200.
- An empty bootstrap anchor seeds itself from the pinned account's stored `Passkey` objects (`SeedAnchor`, at each exporter start and each passkey create), so code that empties the anchor (`bootstrap.Reset`) first deletes those passkeys through `dropWaysIn`, under the fence's write lock, and writes the anchor last. An `AuthRequest` field that asks for more than an enrollment (`spec.reset`) gets an authorizer check on its own subresource in the `telark-auth-request` policy, and the exporter acts on it only after reading the object back from the API server, never on auth's word. Auth also reports the phase, so an action that must run once per object gets the exporter's own mark in the status (`status.resetAt`, written and read back before the first delete, in a field auth's status route can't set), and the route refuses a marked object. The CLI can't delete an `AuthRequest` (only the exporter may), so what it must refuse about one (a field an older CRD would prune) it learns from a server dry run of the create, before the create.
- Once the bootstrap anchor holds a passkey, the pinned account's next one joins only through `POST bootstrap/passkeys` (`bootstrap.AddPasskey`): the exporter itself verifies an anchored passkey's assertion (`proven`) on the status its compare-and-swap replaces, and takes it back (`Unanchor`) when the `Passkey` then fails to store. The plain passkey route takes `authz.GuardUnsignedPasskey`, which is the fence plus that refusal, and a passkey delete ends in `bootstrap.Unanchor`, which never removes the last entry: only a reset or a completed replacement leaves a pinned account's anchor empty, never a call auth can make by itself, since an empty anchor seeds from the next stored passkey. Auth and the exporter derive a challenge's binding with `authdata.BindingOf` and check it with `authdata.Bound` (`internal/data/auth`), never with a second derivation, and each new thing a signature must pin down is one more part of that binding. A check of the bootstrap status made on every request reads the mirror through `bootstrap.Proved`, which confirms a refusal once against the API server. With `app.auth.bootstrap.deviceBoundOnly` (the exporter's `BOOTSTRAP_DEVICE_BOUND_ONLY`), a passkey that can be synced is no key of the bootstrap account: every path that anchors one (`anchorOf`, `addable`), stores one that will be anchored (`refuseSynced`) or accepts its assertion (`proven`) asks `synced`, and a new such path does too, with a test for the policy on and off.
- A `Session` of the pinned account lives on its proof (`spec.proof`, the sign-in's assertion, bound to the session's name, `createdTimestamp` and `expiresTimestamp`). The create checks it with `bootstrap.OpenSession`, on the API server's status and only for a start within `BootstrapCoSignWindow`, and each read that turns a session into an identity (`Resolver.UserIDForToken`, `GetSessionByToken`) checks it with `bootstrap.ProveSession`, which answers an unproven one as expired (410) and an unreadable status as a fault. A new path that creates or resolves a session calls the same two, and nothing rewrites a proven session's name or times. Auth makes that session at the sign-in's start and keeps it in the `telark_signin` cookie until the finish, never in Redis, where only digests are stored. A decision of the pinned account that the exporter acts on (an approval) reaches it with its assertion, which the exporter verifies itself (`proven`) on the status the write replaces.
- Kyverno policies are `policies.kyverno.io/v1` CEL policies built with Kyverno's own types from `github.com/kyverno/api`, the light API module; the protection health check decodes live specs into the same types, so a hand-added field still counts as drift. Every string a user or the cluster controls reaches CEL through `CELString`/`CELList` (`internal/data/policies/cel.go`). Nothing imports `github.com/kyverno/kyverno`, tests included: it links cosign and three cloud SDKs, and `go.mod` lists them all. Discovery's `kyverno_accepts` and behavior tests compile and judge every template with the light `github.com/kyverno/sdk` compiler, pinned to the commit Kyverno's release uses, in Kyverno's vpol environment (`kyvernoEnvOptions`, compare it with Kyverno's on each bump) and with the apiserver's rule matcher.
- On a Kyverno bump, take `kyverno/api`, `kyverno/sdk` and `cel-go` from the `require` lines of that release's `go.mod`, never its `replace` lines (a release can build against a fork, and this module takes no `replace`). Also diff what Telark reads at runtime: the `PolicyViolation` Event message (`pkg/event/events.go`) and the vpol engine's rule name, which the violations parser and the reports depend on.

**Configuration**

- A new configurable value (timeout, interval, size, rate, feature flag) is an env var read at runtime: an `Env*` name and a `Default*` fallback in the service's `constants/`, a loader in `config/`, and the cluster-facing value under `services.<svc>.env` in `charts/telark/values.yaml` (plus `charts/telark/modes/*.yaml` when it varies by install mode). Add it to the chart even when the Go default is off, so operators can see and flip it.
- An optional string env var is read with `os.Getenv`: `shared.GetEnvString` fails only for a `Required` key, so its `if err != nil` on an optional one is a branch no test can reach, and Codecov's patch check counts it as uncovered.
- A file path that comes from an env var is returned by its own loader function and read by the caller: `os.ReadFile(os.Getenv(...))` in one expression fails `gosec` (G703, path traversal by taint).
- To tune an existing value, override it in the chart and leave `Env*` and `Default*` untouched; name the env var and the recommended value in your report. `Default*` constants are the conservative baseline every environment inherits. Per-cluster tuning, staged rollouts and emergency switches belong to the deployment layer, so a cluster can change them without a new image.

**CRDs**

- **CRD schema first.** The CRDs are strict structural schemas. A field added to a Go type before the CRD schema declares it is pruned by the API server: the write returns 200, the data is gone, and nothing is logged. Edit the CRD YAML in `charts/telark-crds/templates/crds/` first, then the Go type, and verify with a read-back instead of trusting the status code.
- Stored objects outlive releases, and rolling back one release must still work ([CRDS.md](docs/CRDS.md#schema-changes-across-releases)):
  - New fields are optional. Give one a CRD `default:` when its value is fixed, and have code read a missing field as that default.
  - Never remove or rename a field in one release ("expand, then contract"): release N stops writing the old field and migrates the data, then release N+1 drops it from the schema.
  - Clients send only the fields they change, never a whole stored object.
  - Data a `default:` cannot fill (a value computed from other data, a renamed field, objects to rewrite so a dropped field leaves storage) gets an idempotent step appended to `Steps` in `services/exporter/internal/migrations`, numbered one past the last, with the version that ships it in `Release` (a newest step without one allows no rollback). List every schema change and step in the version's upgrade notes in `docs/INSTALL.md`.
- A status the exporter writes as a merge patch (`status.bootstrap`) keeps every field that code can empty or reset, a list or a string inside a nested object, without `omitempty`: an omitted key leaves the stored value in place (nested objects merge too), and the read-back then fails the write as if the CRD had pruned it. A field that is only ever set may keep `omitempty`. The test resets the field through the route and reads the stored object.
- A new CRD or subresource also goes into the exporter's Role (`charts/telark/templates/exporter/rbac/role.yaml`), which names each `telark.io` resource and verb instead of a wildcard, so anything missing from it fails with a 403 at runtime.

**Tests and verification**

- Tests live under `services/<svc>/internal/tests/<area>/` (`internal/<pkg>/tests/<area>/` for a shared package) as separate packages, table-driven, reusing the `testutil` helpers. Don't add `*_test.go` or `*_internal_test.go` files beside production code. Production packages stay test-free, and each service's tests sit in one tree. Never add test seams to production code: no `*ForTest` functions and no exported setters or constructors that exist only for tests or mutate package state. Test through the exported API production already uses; export an unexported function only when production calls it the same way. The one in-package test file is discovery's `coalesce_internal_test.go`.
- CRD reads in tests go to a fake apiserver: seed `dynamicfake.NewSimpleDynamicClient` and inject it with `k8sclient.SetDynamicClient` (reset with `SetDynamicClient(nil)`). `ConvertToCRDTemplate` drops `id` and `deletionTimestamp` from the spec, so set those in metadata. Clients built with `NewDynamicClientWithRateLimit` (rollback controller, informers) ignore the injected one and `rest.InClusterConfig` reads a fixed token path, so the few functions only those paths reach stay exported with a one-line why, and informer-filling tests live in `coalesce_internal_test.go`. Discovery keeps the first excluded-namespace list per process (one list per test package, through `testutil.ExcludedNamespaces`); stdout-capture tests see only per-call loggers (rest `base.GetLogger()`), not cached ones.
- Process-wide state outlives a test run: the cached Redis clients, the excluded-namespace list, the snapshot stats cache and auth's service config (`config.LoadConfig` keeps its first result, a failure included). A test package that binds the cached Redis client starts one embedded server in `TestMain`, and a test that needs such state unset gets its own package, so `go test -count=2 -shuffle=on ./...` stays green. A test that swaps a fake `TestMain` installed puts that fake back, never nil.
- Code that waits real time (the auth request's polls) is tested inside `synctest.Test`, whose fake clock skips the waits: create what every bubble shares (auth's Redis client) in `TestMain`, outside any bubble, date a fixture that must be in the past before 2000 (where a bubble's clock starts), and reach the exporter through `testutil.StubBackend`, which answers in-process because a real server would keep the clock from advancing.
- Every wait in a test has a deadline (a `select` with a timeout, a client `Timeout`), and an `httptest` handler never blocks on a channel the test may leave full or unread: `Server.Close` waits for every handler, so one stuck handler hangs the whole package until `go test`'s 10-minute timeout, and another lane's module-wide run with it.
- A test that measures from the moment it starts a goroutine takes that start mark (the clock, a counter) before the `go` statement: the goroutine can act before the next line runs, which a busy CI runner turns into a flake.
- Before calling a Go change done, run the `go-service-change-gate` skill: build, vet and test across the module, and `golangci-lint run` per service and shared package last, with zero errors.

**Known pitfall**

- Protection-plan violations come from Kubernetes Events filtered against the plan's rendered policies. `Terminate` and `Cancel` call `CleanupByPlanID`, which deletes the policies, and then blank the rendered-policy list, so a finished plan reports zero violations; Events also expire after an hour (`RetentionWindow` in the violations package). Anything that needs a finished plan's history has to capture it durably before `CleanupByPlanID` runs, and state the window it covers; the run ledger behind reports is that record (it keeps the whole run), and the violations route serves it with `window=run`.
- A Helm upgrade that reuses the stored values edits the values map it is given: it deletes each `null` that drops a stored key and copies the stored values in. Code that runs Helm twice on the same values (the CLI's server dry run, then the upgrade) hands the first run a deep copy, or the second run gets the dropped keys back. A test for a value the CLI drops runs the real upgrade, not only `--dry-run`.
- `telark upgrade` also runs against older charts: a release more than one behind steps through each release with the newest CLI. A step that rewrites stored values for a renamed key runs only when the target chart reads the new key (its default values hold it), never by the chart's version, which a checkout keeps at the last release until the release bump. Its tests include a target that still reads the old key. A command that sets a key at the installed version (`telark insights`) refuses a release from before that key, since an installed chart's version does say what it reads. A "since this release" bound whose release can still ship candidates compares against `<version>-0` (`TagSignedSince`): a pre-release sorts below its release, so a plain `0.3.0` bound refuses `0.3.0-rc.1`, and its test installs such a candidate.
- Helm restores `spec.replicas` only where the chart renders it, and an autoscaled Deployment has none. A `telark upgrade` step that stops Deployments starts each one still at zero again itself, after a failure and after the upgrade, and the matching by-hand procedure in the docs ends with the `kubectl scale` that does the same.
- `telark upgrade` renders its server dry run before any step that changes the cluster. A chart guard that reads state such a step creates (a claim, an annotation) has a value that turns it off, which the CLI sets on the dry run's own copy of the values and never on the upgrade's. A mark such a step sets for the guard (an annotation that says the copy is done) is removed whenever the step puts the old release back to work, and the by-hand procedure says to remove it, or a later plain `helm upgrade` passes on a stale copy.
- A Job or pod the CLI builds takes its pull secrets from a pod Telark renders (the exporter's), never from a subchart's pod: a subchart can print `global.imagePullSecrets` in a form that names no Secret and pull through a ServiceAccount the Job doesn't run under. Its test sets pull secrets on the test chart and checks the Job's list.
- A `telark upgrade` step that writes to a volume (a Job that fills a claim) first stops every workload that can mount it, not only the ones the installed release names: Helm deletes nothing after a failed `helm rollback`, so a workload a later revision added keeps running on its claim. It applies each one with `replicas: 0` under Helm's field manager, waits until no running pod mounts the claim, and leaves it stopped when the step puts the old release back to work. The by-hand procedure in the docs stops and waits the same way, and the test seeds such a workload with a pod on the claim.
- Every Job the CLI runs goes through `runCopyJob` (`cmd/telark/internal/install/storage.go`), which starts it only once no running pod mounts a claim it mounts (a selector misses an earlier copy's pod that is still ending) and fails at once, deleting it, when its pod waits on `ImagePullBackOff` or `ErrImagePull`, naming the pod, the container and the kubelet's message: the kubelet retries a pull without end, so a Job wait would run out its whole timeout. A wait that can give up names what it still waited on and what to do (`held`), never a bare `context deadline exceeded`, and its test ends the wait by canceling the command's context (`testutil.StartUntil`), since a timeout constant can't be waited out.
- A NATS server can come back without its JetStream state (a new StatefulSet or claim) while its clients stay up and reconnect, and a chart upgrade that changes no client image restarts no client. A client that creates streams or consumers creates them again when the server answers no responders, never only at start.

## Helm chart

- The CRD API group is the constant `telark.io` (version `v1alpha1`), and labels, annotations and finalizers use the `telark.io/` domain, in both charts and in the Go code ([ADR 0003](docs/adr/0003-constant-api-group-telark-io.md)). `.Values.app.name` (default `telark`) only prefixes object names: derive resource names with the `telark.name` and `telark.fullname` helpers instead of hardcoding `telark`, and don't source names from `.Chart.Name` (the CRD chart is named `telark-crds`).
- Wire subchart values with the least mechanism that works: nothing when the subchart's own `values.yaml` default is right, a `<subchart>:` block in the parent only to override a default, and `global.*` only when many subcharts need the same value.
- Sizing is shared: `includeResources: true` applies `app.shared.resources`, and the `app.mode` presets (`modes/minimal.yaml`, `modes/performance.yaml`; `standard` is `values.yaml` itself) resize it. Don't add per-service `resources:` blocks or template branches for them, because per-service overrides drift from the shared block and hide where values come from. If one service truly needs different sizing, change the shared value or ask.
- Reuse the existing chart directories and subcharts (for example, install an existing subchart as its own release) instead of creating parallel chart folders.
- Optional heavy components stay off by default: the bundled model runtime (`ollama.enabled`) installs only on request, since Insights runs on its rules without it. A default that turns off a component an existing release runs comes with a carry-over in `telark upgrade` (as `keptRuntime` does), an upgrade note for plain `helm upgrade`, and the sizes in `cmd/telark/internal/constants/check.go` re-rendered from the new defaults.
- Keep `values.yaml` lean, like a product release: a header of about a dozen lines, a one-line inline comment only for a non-obvious why, no dividers and no per-key narration. Per-key documentation goes in the chart's `README.md`.
- An admission policy that refuses a DELETE lets it through in a terminating namespace (`has(namespaceObject.metadata.deletionTimestamp)`), or `kubectl delete namespace` hangs on the objects it guards; its live check deletes a namespace that still holds one.
- `values.schema.json` rejects unknown keys in several blocks, so a new key there needs a schema entry; `make helm-lint` catches a missing one.
- Vendored subcharts (`charts/*/charts/`) are git-ignored and rebuilt by `make deps`; `Chart.lock` is committed.
- Follow the `helm-chart-change` skill for the lint, render and validate gate and for the docs that change with a value.

## Analyzer (Python)

The analyzer is `services/analyzer` (chart key `services.analyzer`, image `analyzer`). Its `README.md` and `ARCHITECTURE.md` describe the pipeline.

- It runs only free, open-weight models on open-source runtimes (Ollama). No commercial AI providers and no API keys, not even as an optional or bring-your-own-key tier: the product promise is a free, source-available, privacy-first analyzer, and provider keys were removed on purpose.
- The only deployment switch is air-gapped versus connected. Air-gapped: no egress, models pre-loaded (`app.ollama.autoPull=false`). Connected: egress only to fetch open models or to reach the customer's own self-hosted Ollama-API endpoint (`app.ollama.runtimeUrl`, a URL, no key).
- It has to answer in seconds on small CPU-only nodes. Designs that need minutes, or a GPU by default, don't fit.
- `main.py` is the only root module. The rest sits in domain packages: `api/` (HTTP app, session checks), `analysis/` (incident runs, rules, messages, the setup review, recommendations, the insight document), `core/` (config, constants, models, helpers, logging, events, the exporter client), `providers/` (Ollama client, model runtime), `prompts/` and `tools/`. A new module goes into its domain's package, and a new package needs its own `COPY` line in the Dockerfile (`tests/test_dockerfile_cov.py` fails without it).
- Log through `core/app_logger.py`, not `print()`, and keep strings in the existing `core/constants.py` and `analysis/messages.py` split. There is no formatter or linter config, so match the surrounding code.
- No regex with nested or overlapping quantifiers on the same characters (`(a+)+`, `\s+\d.*$`): SonarCloud rates it a critical vulnerability (python:S5852, catastrophic backtracking). Prefer `str` methods or a linear pattern. Go's `regexp` is linear and safe.
- The analyzer reaches the same Valkey as the Go services: a setting they refuse to start without (TLS without a readable CA file, for one) stops the analyzer at start too, never falls back to something more open such as the system trust store.
- Before calling a change done, run the `analyzer-ci-gate` skill.

## Images

- Each service `Dockerfile` copies its files root-owned and read-only (`COPY` without `--chown`) and runs as a non-root `USER`, and the analyzer's `pip install` reads only the hash lock (`--require-hashes`). SonarCloud rates a copied file the runtime user can write (docker:S6504) and an install without hashes (S8544) as vulnerabilities.
- A change of an image's base or of what it links sweeps the docs that list its contents in the same change: the image's `THIRD-PARTY-NOTICES.md`, the source-image and notices sections of `docs/PUBLISHING.md`, and the service lists and coverage floors in `docs/testing/README.md`.
- The Go service images build from the repository root, so its `.dockerignore` decides what every build sends. A new top-level folder those images don't compile (`ui/`) gets its line there in the same change.

## Docs

- Docs change in the same change as the behavior they describe; stale docs mislead users and the drift compounds. For a new or changed chart value or flag: usage and non-obvious gotchas in `docs/INSTALL.md`; a value-reference row in `charts/<chart>/README.md` linking to that INSTALL section (check that the anchor resolves); a regenerated `VALUES.md`; then a sweep of `README.md`, `docs/concepts.md`, `docs/PUBLISHING.md`, `CONTRIBUTING.md`, the service READMEs and the website for references the change makes stale (a changed default above all: grep for the component's name, not only the key).
- User docs use the literal `telark` names and labels; don't add "if you changed app.name, replace…" caveats. Operational procedures (uninstall teardown, for example) are copy-paste command blocks in the docs, not scripts.
- Shipped files (docs, code comments, docstrings, test fixtures) never contain a personal email address or a real person's name. Contact, maintainer, disclosure and bootstrap-admin fields use `contact@telark.io`; examples and tests use `test@example.com`, never a person-like placeholder. The repositories and charts are public, and a comment ships as publicly as a README.
- Reusable guideline and checklist docs stay feature-agnostic: describe the general mechanism, not one feature's keys, names or scenarios, so the doc applies to the next feature.
- Generated files are regenerated, never edited: `VALUES.md` (`make values-docs`) and `CHANGELOG.md` (the release workflow prepends each version's section with git-cliff; `make changelog` previews it).
- `docs/security/` changes in the same diff as any change to authentication, authorization, RBAC, service identities or the admission policies.
- A new admission policy or RBAC limit refuses commands the docs may still give: grep `docs/`, the chart and service READMEs, the website and `.claude/skills/` for the `kubectl` writes it now blocks (`patch`, `exec`, `create token` and the like) and replace each in the same change.

## CI and GitHub Actions

- `.github/workflows/ci.yaml` is the merge gate: per Go service, shared package and the CLI, a `test` leg (`go test -race` with a coverage floor, its profile uploaded to Codecov) and a `lint` leg, both run from the module root; the `analyzer` job (syntax check, pytest, coverage floor); the Helm job (dependency build, lint of both charts, `VALUES.md` drift check, kubeconform across modes); the CLI's release build, every target archived as `.goreleaser.yaml` releases it; and the `ui` job (the `ui-gate` action, coverage uploaded under the `ui` flag). A pull request that changes only `ui/` skips the Go, analyzer, Helm and CLI work, and one that leaves `ui/` alone skips `ui`; the Go legs are required checks, so they skip their steps, never the job. Build and release workflows run on demand (`workflow_dispatch`; chart publishing starts its own run on the release tag it creates, which also releases the CLI).
- Coverage floors are a ratchet: raise them as coverage improves, never lower them. After a round that raises coverage, set each floor to its leg's measured total minus 1, rounded down, and update every file that repeats it (`build-service.yaml`, `docs/testing/README.md`, the analyzer README).
- Any edit under `.github/`, or to a pinned tool version, follows the `github-actions-edit` skill: pin every action to its latest released tag and audit all `uses:` lines, not only the ones you touched. Stale action majors run on deprecated Node runtimes and fill every run with warnings.

## Releases and versions

- `main` is the stable trunk, and PRs target it. Check the current branch before editing or building: an old feature branch can lag main's version bumps, so a build from it pushes to a stale tag while the cluster keeps running the newer one, and the deploy silently does nothing. If you're not on `main` and the task doesn't say which branch to use, ask. Don't merge, rebase or switch branches on the user's behalf.
- Humans own git: don't commit, push or tag unless asked.
- Don't edit `services.<svc>.version` in `charts/telark/values.yaml`, the `ui/package.json` version or the versions in `Chart.yaml`; the build and release workflows bump them. Builds create no git tag: only a Telark release is tagged (`v<version>`). Don't build or push images, publish charts or apply changes to a cluster unless asked: "fix the bug" means code, chart values and docs. When a change needs a new image to take effect, or live verification you weren't asked to deploy for, say so in your report.
- Third-party dependency updates (for example `go-redis` or `nats.go`) are ordinary work when the user asks for them.
- Commit messages follow Conventional Commits ([CONVENTIONS.md](CONVENTIONS.md#commits-branches-prs)).

## Skills index

Claude Code discovers these automatically; other agents can open the files directly.

| Skill | When to use | Path |
|---|---|---|
| `go-service-change-gate` | Before calling any change to a Go service done | [`.claude/skills/go-service-change-gate/SKILL.md`](.claude/skills/go-service-change-gate/SKILL.md) |
| `helm-chart-change` | Changing anything under `charts/`, or adding or changing a service env var | [`.claude/skills/helm-chart-change/SKILL.md`](.claude/skills/helm-chart-change/SKILL.md) |
| `analyzer-ci-gate` | Before calling any change to `services/analyzer` done | [`.claude/skills/analyzer-ci-gate/SKILL.md`](.claude/skills/analyzer-ci-gate/SKILL.md) |
| `github-actions-edit` | Editing anything under `.github/`, or bumping a pinned CI tool version | [`.claude/skills/github-actions-edit/SKILL.md`](.claude/skills/github-actions-edit/SKILL.md) |
| `graph-explore-codebase` | Mapping structure with the code-review-graph MCP server, when it has this repo indexed | [`.claude/skills/graph-explore-codebase/SKILL.md`](.claude/skills/graph-explore-codebase/SKILL.md) |
| `graph-debug-issue` | Tracing a bug through call chains, flows and recent changes with the graph | [`.claude/skills/graph-debug-issue/SKILL.md`](.claude/skills/graph-debug-issue/SKILL.md) |
| `graph-review-changes` | Risk-ranked review of a diff with the graph | [`.claude/skills/graph-review-changes/SKILL.md`](.claude/skills/graph-review-changes/SKILL.md) |
| `graph-refactor-safely` | Renames, dead-code checks and refactors with graph previews | [`.claude/skills/graph-refactor-safely/SKILL.md`](.claude/skills/graph-refactor-safely/SKILL.md) |

## Related docs

- [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/DEVELOPMENT.md](docs/DEVELOPMENT.md): setup and every make target.
- [docs/INSTALL.md](docs/INSTALL.md), [charts/telark/README.md](charts/telark/README.md), [docs/CRDS.md](docs/CRDS.md), [docs/PUBLISHING.md](docs/PUBLISHING.md).
- [docs/architecture.md](docs/architecture.md) (services, flows, Redis and NATS, startup) and [SECURITY.md](SECURITY.md).
