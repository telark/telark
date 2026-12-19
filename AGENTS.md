# Agent instructions for telark

Rules for coding agents. `CLAUDE.md` only imports this file; `.claude/skills/` hold the step-by-step procedures. [CONVENTIONS.md](CONVENTIONS.md) is the authority for coding standards; this file adds agent-specific detail. Machine-enforced rules (`.golangci.yml`, `.github/workflows/ci.yaml`, `Makefile`) win: report drift, don't work around it.

## Repository map

| Path | Contents |
|---|---|
| `services/auth`, `services/discovery`, `services/exporter` | Go services in the root module `github.com/telark/telark`: `main.go`, single-purpose packages under `internal/`, tests under `internal/tests/<area>/` |
| `internal/api`, `internal/kcore`, `internal/x-ware` | Shared Go packages (tests under `tests/<area>/`): `api` CRD types, constants, Kyverno policy rendering, HTTP clients, endpoints, router; `kcore` Kubernetes client helpers; `x-ware` authorization middleware, CORS, Redis helpers |
| `cmd/telark` | The operators' `telark` CLI, working through the API server with the caller's kubeconfig. Laid out like a service; the Go service rules apply |
| `services/analyzer` | The analyzer (Python/FastAPI, local open-weight models through Ollama) |
| `charts/telark` | Application chart, subcharts, and `values.dev.yaml` (local port-forward settings Helm never loads) |
| `charts/telark-crds` | CRDs, a standalone OCI chart; `charts/telark` pins its exact version (re-pinned by `release-charts` on `chart=both`) |
| `ui/` | Dashboard SPA with its own `package.json` (and version); rules in [`ui/AGENTS.md`](ui/AGENTS.md) |
| `docs/` | `INSTALL.md`, `CONFIGURATION.md`, `IMAGES.md`, `UPGRADE.md`, `CLI.md`, `PUBLISHING.md`, `CRDS.md`; `architecture/`, `security/`, `testing/` for contributors |
| `.github/` | Workflows, composite actions (`actions/`) and their scripts (`scripts/`) |

`make help` lists the Makefile targets; [docs/testing](docs/testing/README.md#make-targets) says when to use each.

## System map

Facts to know before touching code. Linked docs hold the detail; the code wins over any doc.

### What telark is

A control plane for **protection plans** over Kubernetes workloads: it groups workloads into applications, binds policy templates to a scope (applications or namespaces) and a time window, verifies them against live cluster state, and records change history with rollback. Plans are enforced at admission through Kyverno only when Kyverno is installed (off by default); without it they are recording only (see [Protection plans](#protection-plans)).

### Services

The default install runs 5 pods: `auth`, `discovery`, `exporter`, `ui`, `valkey`. The analyzer, Kyverno, metrics-server, scanner, registry reader and autoscaling are off; without the analyzer, nginx answers `/api/analyzer/` with 503 `{"error":"analyzer_not_installed"}`, so the UI tells "not installed" from "down".

- `exporter` (Go): owns every telark CRD and the snapshot and report volume; seeds built-in access roles, categories and the `TelarkConfig`. The only stateful service.
- `discovery` (Go): groups workloads into applications; change history and rollback, the protection-plan lifecycle, approvals, violations, reports, Kyverno policies. Also upserts `Application` through the exporter from the updates it queues on `apps:updates`, and delivers the signed webhooks the exporter queues on `notif:events`.
- `auth` (Go): the single admin's password login (RBAC off) or passkey and Google OIDC login (RBAC on), sessions, cleanup on user, group and role deletion.
- `scanner` (Go, off by default; `services/discovery/cmd/scanner`, in discovery's image, its own pod): scans running images with Trivy from the stream `images:scan`. It parses untrusted images, so its pod mounts no Kubernetes token, its egress policy reaches only DNS, Valkey and registries on internet addresses, and it stores no registry credential: callers sign each request (`authz.SignRequest`), and the registry reader hands it one-repository pull tokens (ghcr.io's is the login itself) only for what discovery's inventory holds. Keep it so.
- `analyzer` (Python): local incident analysis. `ui` (TypeScript/React): the dashboard SPA, served by nginx.

Read the service's `README.md` first (auth: also `OIDC.md`; analyzer: `ARCHITECTURE.md`). Flows: [docs/architecture/](docs/architecture/README.md).

### How it fits together

- Everything persisted goes through the **exporter's HTTP API** (`api` clients, `/api/v1/...`, port 8080). Only the exporter writes telark CRDs, except discovery's `applications/status` patches and the `AuthRequest` objects people create with `telark auth enroll` or `telark auth reset` (whose status only the exporter writes).
- **discovery** queues application updates on the Valkey stream `apps:updates` (signed with the events key), pushes analysis jobs to the stream `insights:jobs`, and creates and deletes active plans' Kyverno `NamespacedValidatingPolicy` objects when Kyverno is installed.
- **auth** produces sessions; every other API service validates them through the same `x-ware` middleware (the analyzer asks auth).
- Valkey (the `valkey` subchart; env vars and client libraries keep the Redis name) is shared coordination and cache (leader locks, queues, dedup, insights, authz cache). Each service signs in as its own ACL user (`valkey.auth.aclUsers`, passwords in the chart-generated `<release>-valkey-users` Secret) limited to its own key prefixes, but Valkey stays **untrusted**: authorization cache entries are HMAC-signed.

### Security model (essentials)

Full model, RBAC table and invariants: [docs/security/](docs/security/README.md).

- **Features**: `features.rbac.enabled` (default off) picks a password-only `admin` or users, groups, roles and the bootstrap account; `features.protectionPlans.enabled` (default off) gates the plan engine. Each service reads its flag once at start. A route a mode turns off carries `Requirement.Disabled` and answers 403 `rbac_disabled`, `single_admin_disabled` or `protection_plans_disabled` in the middleware, so a new route in a gated group gets that mark. The `Group`, `Passkey` and `AuthRequest` CRDs follow the first flag and `ProtectionPlan` the second ([docs/CONFIGURATION.md](docs/CONFIGURATION.md#optional-features)).
- **Browsers** send the session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https; one name per install), which x-ware turns into the `X-Session-Token` header API clients send. A change relying on the cookie alone also needs `X-Requested-With`. The token is 32 random bytes and never appears in a URL; only `session-<sha256>` is stored (a `Session` CR), and that name is no credential.
- **Services** send `X-Service-Token`: their own projected ServiceAccount token (audience `telark`, read from `TELARK_SERVICE_TOKEN_FILE` on each call), which the exporter and discovery check by TokenReview and map to a service by ServiceAccount (`TELARK_SERVICE_CALLERS`). No shared token. Redis entries are HMAC-signed with per-signer keys, never a token: `TELARK_AUTH_SIGNING_KEY`, `TELARK_EVENTS_SIGNING_KEY`, `TELARK_SCANNER_SIGNING_KEY` (calls to the scanner), and a per-process key for the exporter's grants cache.
- **Every route** has an explicit requirement in `services/<svc>/internal/authz/requirements.go` (Public, Authenticated, Internal, or a level on a scope, optionally with a deny rule); unmapped routes are denied. A service token counts only on routes that list that service in the receiver's `internal/authz/capabilities.go` (exporter, discovery): a new service call needs its entry there, or it gets 403. The exporter's `tests/authz/called_routes_test.go` scans each Go service's source for the exporter routes its `api` clients can reach and fails on one missing from its list, even if another service lists it; the analyzer's Python calls are checked by hand.
- **Grants** (`x-ware/authz`): levels ReadOnly < Contributor < Owner < Admin per scope, `ALL` covers every scope; roles come from the user and their groups; only active users and active, unexpired roles count; **deny rules beat any level**.
- **Guards** in handlers limit what a caller may change (no granting a role above your own level, no editing your own roles): `services/exporter/internal/authz/`, `services/auth/internal/authz/guard.go`.
- **Kubernetes**: one ServiceAccount per service. discovery (wide write for rollback and plan policies) and the analyzer (read-only) have ClusterRoles; the exporter has a namespaced Role naming each `telark.io` resource, plus `system:auth-delegator` for TokenReview; auth, ui and the scanner have none. The optional CRD write guard (`crds.guard`) restricts direct CRD writes. With RBAC on, policies keep `status.bootstrap` and `TelarkConfig` deletes to the exporter (`telark-bootstrap-anchor`) and rule `AuthRequest` creates (`telark-auth-request`). Always on, others leave token requests for Telark ServiceAccounts to the kubelet (`telark-service-account-token`) and limit exec into the release namespace to `app.security.exec.allowedUsers` (`telark-pod-exec`).

### Kubernetes objects

- One CRD group, `telark.io` `v1alpha1`, all kinds namespaced in the release namespace. The object name is the identity (no `spec.id`). Use FQ names (`applications.telark.io`) or short names (`tapp`). Kinds and fields: [docs/CRDS.md](docs/CRDS.md#kinds).

### Protection plans

Off by default (`features.protectionPlans.enabled`): with it off, no plan is reconciled, no policy is rendered and the plan and report routes answer 403 `protection_plans_disabled`. Phases `draft`, `pending_approval`, `scheduled`, `active`, `terminated`, `canceled`, `failed` (`internal/api/plans/protectionplan.go`). Approval is `automatic` or `required` (always for Production). An active plan's templates render into Kyverno policies labeled `telark.io/protection-plan=<id>`, in `audit` or `enforce` mode, minus scope exclusions. Kyverno is off by default (`kyverno.enabled`): without it an active plan is recording only. Discovery keeps its rendered policy names without deploying them, its health reads `recording_only` (`HealthRecordingOnly`), and the plan templates response is `{templates, enforcementAvailable}`. Discovery re-asks the API server whether Kyverno serves `NamespacedValidatingPolicy` every `KyvernoPresenceRecheck` (`policies.Presence`); once it does, the health loop deploys active plans' policies, no restart needed. Detail: [docs/architecture/protection-plans.md](docs/architecture/protection-plans.md).

### Build, test, validate

All Go code is one module with one root `go.mod`; run every Go command from the repository root. No `go.work`, nested `go.mod` or `replace` directives, so every machine and CI build alike. `go.mod`'s `ignore ./ui` keeps `./...` out of the UI, whose `node_modules` ships a `.go` file. Build a single main package with `-o <path outside the repo>`: a bare `go build ./services/<svc>/cmd/<bin>` drops the binary in the repository root.

```sh
go build ./... && go vet ./... && go test -race ./... && golangci-lint run ./services/<svc>/...   # lint one service or ./internal/<pkg>/... or ./cmd/telark/... at a time
make deps && make helm-lint && make helm-validate && make values-docs
# analyzer: the analyzer-ci-gate skill (venv, two pytest runs, coverage floor)
```

Tool versions, installs, coverage floors and cluster validation: [docs/testing/](docs/testing/README.md). All but cluster validation runs without a cluster (a cloud session has none).

## Working agreements

### 1. Surface assumptions

Don't assume, don't hide confusion, surface tradeoffs. Before implementing:

- State assumptions explicitly. Minor choices (naming, formatting, default values, which of equivalent approaches): pick one and note it. Scope changes, destructive or irreversible actions, or requirements you can't infer from the request or the code: ask first.
- Present multiple interpretations; don't pick silently. Name a simpler approach when one exists, and push back when warranted.

### 2. Simplicity first

Minimum code that solves the problem, nothing speculative: no unrequested features, "flexibility" or "configurability", no abstractions for single-use code, no error handling for impossible scenarios. If 200 lines could be 50, or a senior engineer would call it overcomplicated, rewrite it.

### 3. Surgical changes

Touch only what you must: every changed line traces directly to the user's request.

- Don't "improve" adjacent code, comments or formatting or refactor what isn't broken; match existing style, even if you'd do it differently.
- Mention unrelated dead code; don't remove it unless asked. Remove imports, variables and functions your own changes made unused.

### 4. Goal-driven execution

Turn the task into verifiable success criteria and loop until each holds before moving on: "add validation" → write tests for invalid inputs, then make them pass; "fix the bug" → write a test that reproduces it, then make it pass; "refactor X" → tests pass before and after.

### In this repository

- **Comments** explain only a non-obvious why (hidden constraint, invariant, workaround) in at most two lines, in every language, template and `values.yaml`; needing more usually means the code needs simplifying. No header comments above functions, types or fields.
- **New code ships tested.** Every new or changed line of Go, Python or UI TypeScript gets covering tests in the same change, so Codecov's patch check passes; a line no test can reach is named in your report with the reason, never left uncovered silently. Better, remove the branch that can't run: drop an error our own helper never sets from its signature and every caller (`_` with a one-line why only for a function we don't own, such as `crypto/rand`), and pass a value straight to the function that already refuses a wrong type instead of asserting it first (`revive` rejects `v, _ := x.(T)`). The rewritten lines get tests too.
- **Gates stay strict.** Lint with the checked-in config: no `--no-config`, override flags or `//nolint` (they hide real issues and diverge from CI); when a finding is unclear, read the config. Don't weaken a test to make a change pass (flag one that asserts wrong behavior) or relax a CI check.
- **Auth and security code** (service identities, sessions, passkeys, the bootstrap anchor, admission policies, RBAC) has the strictest bar: only what the design needs, through the existing mechanism, failing closed on every decision. No second authorization path, no copy of a verification routine, no test seam or test-only export in production code, nothing added just to tick a task. When the clean change is unclear or bigger than planned, stop and report instead of patching around it. Every such change gets an independent review before it counts as done.
- **Learn from every finding.** When a review, a QA tool (SonarCloud, Codecov, CI) or the user flags a defect, fix it and, in the same change, add the rule that prevents it in the narrowest home that loads for that work (a skill, `ui/AGENTS.md`, `docs/testing/README.md`; this file only when it applies to every change). State the rule and its why, not the incident. A rule overlapping an existing one replaces it or points to it; a change that retires a pattern a rule or skill names updates those mentions in the same diff. Sweep the repo for every form a new rule names, and fix each breach in the same change or list it in your report.
- **Sub-agents** start without your context: brief them with the rules for their task (test location, constants, no version bumps, the lint gate) and check their output against those rules before reporting done.
- **Truncated output.** Some agent shells filter long output, even through a `>` redirect. When completeness matters (`helm template`, multi-document YAML, long greps, file dumps), compare counts with what you expect and re-run unfiltered before concluding something is broken.
- **Code navigation.** If the code-review-graph MCP server has this repository indexed (`list_graph_stats`), prefer it for callers, impact radius and test coverage (the `graph-*` skills).
- **Scripted edits.** Never delete code with a multi-line regex (a greedy match silently cuts live code): use exact-string replacements and check each scripted change with `git diff HEAD -- <file>` before moving on.
- **Unused parameters.** Remove one from the signature and every caller rather than renaming it `_`; `_ Type` is only for signatures fixed by an interface you don't own.
- **Spelling** is American English everywhere: code, comments, docs, UI copy, CRD descriptions ("enrollment", "behavior", "canceled"). `misspell` (`locale: US`) enforces it in Go.
- **Regex.** No nested or overlapping quantifiers on the same characters (`(a+)+`, `\s+\d.*$`) in Python or TypeScript: SonarCloud rates it a critical vulnerability (S5852, catastrophic backtracking). Use string methods or a linear pattern; Go's `regexp` is linear and safe.

## Go services

Area rules are in the "Go: …" sections below: read the one your change touches.

**Layout and ownership**

- Domain logic (orchestration, validation, Kubernetes operations, business rules) lives in its own package under `services/<svc>/internal/<domain>/`, reused by controllers and background loops. Handlers only decode the request, call it and write the response, so they test in isolation.
- A service binary only serves, with no subcommand. What an operator starts (enroll, uninstall cleanup, a storage copy) is a `telark` command working through the API server as the caller; a helper that must run in a pod is its own small binary in the image (`services/exporter/cmd/copy-tree`), started by the CLI.
- The exporter owns CRD operations and their storage; other services reach them over HTTP through `api` clients. The exporter never calls an `api` client (a circular dependency; reusing the module's request and response types is fine).
- Build a new cross-service domain in this order: endpoint constants and types in `api` (`endpoints/<domain>/`), handlers in the owning service wired to its routes, the `api` client (`clients/<domain>/`), then the callers. The handler defines the wire contract; a client without a server is dead code.
- Discovery uses `api` clients only through wrappers in `services/discovery/internal/clients/<domain>.go` (see `applications.go`), which hold its timeouts, circuit breaker and error classification. Don't extend the few older call sites that construct clients directly.
- A shared package change (`internal/{api,kcore,x-ware}`) lands in the same diff as its callers, with no service-specific logic. New Kubernetes client logic (informers, dynamic watchers, listers, informer factories) belongs in `kcore`; read it first, it likely has what you need.

**Code**

- Constants, not literals ([CONVENTIONS.md](CONVENTIONS.md#go)): for `""`, `0` or `1` use the named constants (`constants.EmptyString`, `constants.DefaultInitValue`, `constants.DefaultIncrementValue`, …; check the service's `constants/` first); `revive`'s `add-constant` fails lint on magic numbers and repeated strings. A literal repeated in two or more files of a package (operation or kind names, JMESPath expressions, operators, label keys, regexes, format strings) moves to one shared constants file.
- A constant in a feature's own `constants.go` that another feature needs moves to the service's root `constants/` package (original removed, every caller updated); never import one feature's constants from another (false coupling). If it really belongs to that feature, define your own.
- All `type` declarations of a package go in one `types.go`; methods and functions stay in their domain files. No empty or doc-only files.
- Match the naming, structure and style of the file you edit. Over a complexity or function-length limit (`.golangci.yml`), extract a helper instead of relaxing it. Naming, error and logging rules: [CONVENTIONS.md](CONVENTIONS.md).
- Error wrapping and comparison: [CONVENTIONS.md](CONVENTIONS.md#errors--logging). A file importing `internal/api/errors` as `errors` imports the standard package as `stderrors`. Error names: [CONVENTIONS.md](CONVENTIONS.md#naming).
- A constant holding `%` verbs is only ever a `fmt` format. As a `%s`/`%v` argument or a plain message (`errors.New`, a log line, a response message), its verbs print raw and the cause is lost: build each message in one call that names its context and wraps the cause with `%w`, and test its full text. The cause is never nil there (`%!w(<nil>)`): a failure branch without an error (a nil result, a missing ack) sets its own first.
- A refused `api` call's `resp.Message`, and the client error built from it, reads `HTTP 409: {json}`. Every path relaying a peer's 4xx body goes through `FailedStatusMessage`, which cuts it at `PeerErrorMessageLimit` and drops control characters, the closing newline included. Anything auth shows a person (a response, an `AuthRequest`'s `status.reason`) carries the exporter's own words through `shared.ExporterMessage` (a failed run's `failf` does it for every error); its test has the fake send a message and checks the full text. An exporter refusal auth relays to a person keeps its status and gets a refusal code only when status and message match a text both share from `internal/api/auth` (`authdata.ErrSessionUnproven` for a bootstrap session's create); any other 4xx of that call, a capability or service identity 403 included, stays a fault (500).
- Every HTTP request, listener and dial takes a context (`noctx`): the caller's, `t.Context()` in tests (`httptest.NewRequestWithContext`, `net.ListenConfig`), `context.Background()` only where none exists. `forcetypeassert` (`v, ok := x.(T)` outside `tests/`), `godot` (declaration comments end with a period) and `goimports` (it groups the imports) also apply ([CONVENTIONS.md](CONVENTIONS.md#go)).
- A transport that refuses addresses at dial (the registry reader, webhooks) sets `Proxy: nil`: with `HTTPS_PROXY` it would dial and check the proxy, never the target.
- An Internal route taking results for work the service handed out (`POST inventory/registry/results`) accepts only items of the last work list it issued (kept in Valkey with a TTL), never any item the inventory holds; its test posts an item the list didn't name.
- A caller-controlled value (a decoded request path, a header, a field of a person-created object such as an `AuthRequest`'s `spec.email` and `spec.requestedBy`) goes into a log line with `%q`, never `%s`: decoded, it can hold a newline that forges a line. Its test puts a newline in the value and checks the full text.
- A guard can't tell one service's token from another's: `identity.Internal` only says the capability map listed the caller on the route. A write route whose fields belong to different services gets one route per writer, each listed for that service alone, and its guard lets an Internal caller send only the keys that service writes, refusing any other (`GuardConfigPatch` for auth, `GuardClusterPatch` for discovery, pinned by `TestEachConfigWriteAnswersOneService`). Never `if identity.Internal { return true }` on a body that also holds a field deciding who signs in or what a role grants.
- A handler answering 304 checks `If-None-Match` with `request.MatchesIfNoneMatch` (`internal/api/request`), RFC 9110's weak comparison over a list or `*`, because a gzipping proxy (nginx) turns a strong `"x"` into `W/"x"`. Never use it for `If-Match`, which compares strongly.
- Only the exporter's own writes move a list generation. A Telark CR written past it (discovery's `applications/status` patch, the CLI, kubectl) either moves the generation from an informer event, as Applications do (`informers.RunApplications`), or stays bounded by the list cache: `CachedListHandler.ServeHTTP` writes the 304 only while `blobCached` holds, and `etag` carries the window. A new direct writer or cached list says which covers it, with a test.
- SonarCloud also reads Go: an empty function body (`func() {}`) holds a nested comment saying why (go:S1186); consecutive same-type parameters are grouped, multi-line signatures too (`path, target string`, go:S8209); every function, tests included, stays at cognitive complexity ≤ 15 (go:S3776), well under `gocognit`: extract a helper that keeps the order of the checks. An endpoint path shared by three or more constants is one unexported `base.Endpoint` constant declared above them (go:S1192). In shell, bash tests use `[[ ]]` (shell:S7688) and a function assigns its positional parameters to named variables first (shell:S7679).
- A service's Valkey user holds only its key prefixes in `valkey.auth.aclUsers` and no `@admin` or `@dangerous` command, so `KEYS`, `INFO`, `CONFIG`, `FLUSHDB` and pub/sub answer `NOPERM` at runtime, which miniredis never shows; list keys with `SCAN`. A new key prefix gets, in the same change, its pattern in `charts/telark/values.yaml`, its row in `keyOwners` (`internal/x-ware/tests/redis/acl_users_test.go`) and its line in `docs/security/README.md`. A row whose key has an importable constant or builder (`internal/api`, x-ware's clients) is built from it, so a renamed prefix fails the test; a service's own `internal/` constants can't be imported there, so ACL LOG after a live round is their proof. A service that only reads another's keys gets the read-only rule `%R~<prefix>*`, never `~`, and the ACL test names each read-only rule it allows (`TestChartACLUsers_AnalyzerOnlyReadsImages`).
- `shared.Client.Create` sends the body through the reflection mapper (`internal/api/clients/shared`), which nests an embedded struct under a `""` key: post such a type through `CreateJSON(json.Marshal(…))`, and its client test decodes the sent body back into the type.
- Commands on one key are not atomic, and its TTL runs between them. Code reading a key in several commands (type, value, PTTL) takes `redis.Nil`, an empty collection or a PTTL of -2 as a key that expired meanwhile: it skips the key, and drops it where it already wrote it, never fails on it or leaves it without its expiry.
- makezero, nilerr, dogsled and nestif are left out of the linters on purpose (they flag deliberate patterns). Don't add them without asking.
- An expected 4xx (a refusal, a bad body) is an answer, not a failure: send it with `SendResponse`, since `LogAndSendResponse` logs `[ERROR]` for any non-nil error whatever the status. Exporter handlers decode bodies through `GetSpec`/`GetSpecFor` (`utils/shared/extract.go`), the one place mapping body errors to 413, 422 and 400, never `ParseRequestBody` directly.
- No CRD requires `spec` at its root, so `SpecToStruct` (and each `Extract*FromUnstructured` around it) returns `(nil, nil)` for a stored record without one: a caller using the record first answers 500 `spec field not found`. A handler reading one user, group or role decodes it through `DecodeOrRespond` (`utils/resources/shared`) on every verb, so a cause gets one message.

**Configuration**

- An internal tuning value (timeout, interval, retry count, batch or buffer size, lock time, informer window, token budget, a service-only path) is a plain constant in the service's `constants/` (the analyzer's `core/constants.py`): no env var, loader, `Default*` fallback or chart row. Only what an operator is expected to set (an origin, a retention, a limit, a mirror, a switch, a value the docs tell them to set) is a runtime env var: an `Env*` name and a `Default*` fallback in `constants/`, a loader in `config/`, a row under `services.<svc>.env` in `charts/telark/values.yaml`, and the docs that name it.
- Read an optional string env var with `os.Getenv`: `shared.GetEnvString` fails only for a `Required` key, so its `if err != nil` on an optional one is unreachable.
- A file path from an env var is returned by its own loader and read by the caller: `os.ReadFile(os.Getenv(...))` in one expression fails `gosec` (G703).
- A shipped constant changes in code, with its test. An operator-set variable is tuned, staged or switched in an emergency by overriding its `services.<svc>.env` row in a values file or `--set`, without a new image. Name the env var and recommended value in your report.

**CRDs**

- **CRD schema first.** The CRDs are strict structural schemas: a field added to a Go type before the schema declares it is pruned by the API server (the write returns 200, the data is gone, nothing is logged). Edit the CRD YAML in `charts/telark-crds/templates/crds/` first, then the Go type, and verify with a read-back, not the status code.
- Stored objects outlive releases, and rolling back one release must still work ([CRDS.md](docs/CRDS.md#schema-changes-across-releases)):
  - New fields are optional. Give one a CRD `default:` when its value is fixed, and have code read a missing field as that default.
  - Never remove or rename a field in one release ("expand, then contract"): release N stops writing the old field and migrates the data, release N+1 drops it from the schema.
  - Clients send only the fields they change, never a whole stored object.
  - Data a `default:` cannot fill (a value computed from other data, a renamed field, objects to rewrite so a dropped field leaves storage) needs an idempotent exporter startup step; the exporter has no migration runner yet, so stop and report before adding the first. List every schema change and step in the version's upgrade notes in `docs/UPGRADE.md`.
- A status the exporter writes as a merge patch (`status.bootstrap`) keeps every field code can empty or reset (a list, a string in a nested object) without `omitempty`: an omitted key leaves the stored value in place, and the read-back then fails the write. A field only ever set may keep it. The test resets the field through the route and reads the stored object.
- A new CRD or subresource also goes into the exporter's Role (`charts/telark/templates/rbac/exporter.yaml`), which names each `telark.io` resource and verb, no wildcard: anything missing fails with a 403 at runtime.

**Tests and verification**

- Test layout and seams: tests live under `services/<svc>/internal/tests/<area>/` (`internal/<pkg>/tests/<area>/` for a shared package) as separate, table-driven packages reusing the `testutil` helpers ([CONVENTIONS.md](CONVENTIONS.md#testing)). No `*_test.go` or `*_internal_test.go` beside production code; production packages stay test-free, and each service's tests sit in one tree. No test seams in production code: no `*ForTest` functions, no exported setters or constructors that exist only for tests or mutate package state. Test through the exported API production already uses; export an unexported function only when production calls it the same way, and never rewire production code to make an export look used. The one in-package test file is discovery's `coalesce_internal_test.go`.
- CRD reads in tests go to a fake apiserver: seed `dynamicfake.NewSimpleDynamicClient` and inject it with `k8sclient.SetDynamicClient` (reset with `SetDynamicClient(nil)`). `ConvertToCRDTemplate` drops `id` and `deletionTimestamp` from the spec, so set those in metadata. Clients from `NewDynamicClientWithRateLimit` (rollback controller, informers) ignore the injected one and `rest.InClusterConfig` reads a fixed token path, so the few functions only those paths reach stay exported with a one-line why, and informer-filling tests live in `coalesce_internal_test.go`. Discovery keeps the first excluded-namespace list per process (one list per test package, through `testutil.ExcludedNamespaces`). Stdout-capture tests see only per-call loggers (api `logger.NewCustomLogger`), not cached ones.
- Read the [Go test traps](docs/testing/README.md#go-test-traps) before writing or fixing a Go test.
- Before calling a Go change done, run the `go-service-change-gate` skill, `golangci-lint run` last with zero errors.

**Known pitfall**

- Valkey can come back without its streams and groups (an empty volume) while its clients only reconnect: a stream consumer recreates its group when a read answers `NOGROUP`, not only at start.
- A workload's pods are those its full selector lists (`metav1.LabelSelectorAsSelector`, matchExpressions included) that it also controls: `workload.ListWorkloadPods` keeps a pod only when `workload.OwnedBy` holds, which maps a ReplicaSet named `<deployment>-<pod-template-hash>` to its Deployment. PodMetrics are listed with that selector and kept by owned pod name. Never match pods by label values or name prefixes: `web` would count `web-api`'s pods.
- A startup step (a sweep, a purge, a refusal) runs while old replicas still serve during a rolling update, and a replica of the other mode can write after it. The request path enforces the same rule on every read (`ServedInMode` refuses another account's session in single-admin mode), so the sweep is only cleanup.

## Go: bootstrap account, sessions and auth requests

- The exporter fences the pinned bootstrap account's writes (`services/exporter/internal/bootstrap/freeze.go`): a handler that creates a `Passkey` or `Session`, or patches a user's `identities`, calls `authz.GuardFence` before the write and releases it after, so a freeze finds none in flight and a stale `X-Auth-Generation` answers 409. A new write path for any of those three takes the fence too, with a test; auth passes it the ceremony's `Stamp`. Lock order: requests lock, then fence, then per-object lock, never the reverse. A freeze call taking a duration refuses a non-positive one (`ErrFreezeWindow`), since writing it would end the freeze with a 200.
- An empty bootstrap anchor seeds itself from the pinned account's stored `Passkey` objects (`SeedAnchor`, at each exporter start and passkey create), so code that empties it (`bootstrap.Reset`) first deletes those passkeys through `dropWaysIn`, under the fence's write lock, and writes the anchor last. An `AuthRequest` field asking for more than an enrollment (`spec.reset`) gets an authorizer check on its own subresource in the `telark-auth-request` policy, and the exporter acts on it only after reading the object back from the API server, never on auth's word. Auth also reports the phase, so a once-per-object action gets the exporter's own mark in the status (`status.resetAt`, written and read back before the first delete, in a field auth's status route can't set), and the route refuses a marked object. The CLI can't delete an `AuthRequest` (only the exporter may), so what it must refuse about one (a field an older CRD would prune) it learns from a server dry run before the create.
- Once the anchor holds a passkey, the pinned account's next one joins only through `POST bootstrap/passkeys` (`bootstrap.AddPasskey`): the exporter itself verifies an anchored passkey's assertion (`proven`) on the status its compare-and-swap replaces, and takes it back (`Unanchor`) if the `Passkey` then fails to store. The plain passkey route takes `authz.GuardUnsignedPasskey` (the fence plus that refusal), and a passkey delete ends in `bootstrap.Unanchor`, which never removes the last entry: only a reset or a completed replacement empties a pinned account's anchor, never a call auth can make alone, since an empty anchor seeds from the next stored passkey. Auth and the exporter derive a challenge's binding with `authdata.BindingOf` and check it with `authdata.Bound` (`internal/api/auth`), never a second derivation; each new thing a signature must pin down is one more part of that binding. A check that proves or refuses the pinned account on every request reads the API server's status, never the mirror: the mirror may only let through what needs no proof (`ProveSession` passes a proofless session of an account the synced mirror doesn't pin), and an unreadable status is a fault, never a verdict. With `features.rbac.deviceBoundOnly` (the exporter's `BOOTSTRAP_DEVICE_BOUND_ONLY`), a syncable passkey is no key of the bootstrap account: every path that anchors one (`anchorOf`, `addable`), stores one to be anchored (`refuseSynced`) or accepts its assertion (`proven`) asks `synced`, and so does any new such path, tested with the policy on and off.
- A pinned-account `Session` lives on its proof (`spec.proof`, the sign-in's assertion, bound to the session's name, `createdTimestamp` and `expiresTimestamp`). The create checks it with `bootstrap.OpenSession`, on the API server's status and only for a start within `BootstrapCoSignWindow`; each read that turns a session into an identity (`Resolver.UserIDForToken`, `GetSessionByToken`) checks it with `bootstrap.ProveSession`, which answers an unproven one as expired (410) and an unreadable status as a fault. Both hold the session's times to what auth makes (start at most `BootstrapCoSignWindow` ahead, end at most the exporter's `SESSION_EXPIRY`, auth's value, after it), so a relayed proof can't buy a longer or later session. A new path that creates or resolves a session calls the same two, and nothing rewrites a proven session's name or times. `spec.proof` never leaves the exporter in a read: the get clears it on the decoded copy, a list deletes it from the view's clone (`FilterData`), never from the stored or informer object. Auth makes that session at the sign-in's start and keeps it in the `telark_signin` cookie until the finish, never in Redis, which stores only digests. A pinned-account decision the exporter acts on (an approval) reaches it with its assertion, which the exporter verifies itself (`proven`) on the status the write replaces.
- A route taking a guessable credential (the password login) is rate-limited and fails closed: when Valkey can't count, auth answers 503, never lets the attempt through (`ratelimit`). Other limited starts fail open, since they then fail at their own write. Its test stops the store and checks the 503.

## Go: Kyverno policies and plan violations

- Kyverno policies are `policies.kyverno.io/v1` CEL policies built with Kyverno's own types from `github.com/kyverno/api`, the light API module; the protection health check decodes live specs into the same types, so a hand-added field still counts as drift. Every user- or cluster-controlled string reaches CEL through `CELString`/`CELList` (`internal/api/policies/cel.go`). Nothing imports `github.com/kyverno/kyverno`, tests included: it links cosign and three cloud SDKs, all listed in `go.mod`. Discovery's `kyverno_accepts` and behavior tests compile and judge every template with the light `github.com/kyverno/sdk` compiler, pinned to the commit Kyverno's release uses, in Kyverno's vpol environment (`kyvernoEnvOptions`; compare it with Kyverno's on each bump) and with the apiserver's rule matcher.
- Protection-plan violations are Kubernetes Events filtered against the plan's rendered policies. A finished plan reports zero, because `Terminate` and `Cancel` call `CleanupByPlanID` (deleting the policies) and blank the rendered-policy list; Events also expire after an hour (`RetentionWindow`). Anything needing a finished plan's history captures it durably before `CleanupByPlanID` runs and states the window it covers, as the run ledger behind reports does (the whole run, served by the violations route with `window=run`).

## Go: kubelet reads

- Read a kubelet only through `kcore/kubelet`, never with the service's own ServiceAccount token: every kubelet sees the token, so root on one node could replay it with the service's rights. Reads send short-lived tokens (`kubelet.NewTokens`, a TokenRequest renewed before expiry, never logged) of a ServiceAccount no pod runs under, holding only `get` on the one subresource the kubelet checks per path (`nodes/stats` for `/stats/…`, `nodes/metrics` for `/metrics/…`); the service's Role allows `create` on `serviceaccounts/token` for that one name. Its test passes a config carrying the service's own token and checks that only the minted one reaches the kubelet. Never `nodes/proxy` (it runs commands in any pod) nor the API server's node proxy. A tick reading every node ends its reads well inside its interval and skips a node's further paths once one is unreachable. The client verifies the serving certificate against the cluster CA (skipping is an off-by-default chart value, documented as weaker), follows no redirect (its transport adds the token to every request), and treats each answer as untrusted: body and line caps, a timeout, only the series it uses parsed. Each path sends its own `Accept`: `/stats/summary` answers 406 to anything but `application/json`, so its test server refuses other types the same way.

## Go: CLI, install and upgrade

- Every CLI client takes its `rest.Config` from `kube.Flags` (`Clientset`, `Dynamic`, `RESTClientGetter` for Helm), whose warning handler prints each distinct API server warning as kubectl does, one `Warning: <text>` line on stderr. A config built another way logs raw klog lines.
- A Helm upgrade reusing stored values edits the values map it is given: it deletes each `null` that drops a stored key and copies the stored values in. Code running Helm twice on the same values (the CLI's server dry run, then the upgrade) hands the first run a deep copy, or the second gets the dropped keys back. Its test passes a `null` to the real upgrade, not only to `--dry-run`.
- `telark upgrade` also runs against older charts: a release more than one behind steps through each release with the newest CLI. A step rewriting stored values for a renamed key runs only when the target chart's default values hold the new key, never by chart version (a checkout keeps the last release's version until the release bump); its tests include a target still reading the old key. A "since this release" bound whose release can still ship candidates compares against `<version>-0` (`TagSignedSince`), since a plain `0.3.0` bound refuses `0.3.0-rc.1`; its test installs such a candidate.
- Helm restores `spec.replicas` only where the chart renders it, and an autoscaled Deployment has none. A `telark upgrade` step that stops Deployments restarts each one still at zero itself, after a failure and after the upgrade; the documented by-hand procedure ends with the `kubectl scale` that does the same.
- `telark upgrade` renders its server dry run before any step that changes the cluster, so a chart guard must not read state such a step creates (a claim, an annotation), or the dry run fails on it.
- A Job or pod the CLI builds takes its pull secrets from a pod Telark renders (the exporter's), never a subchart's: a subchart can print `global.imagePullSecrets` in a form naming no Secret and pull through a ServiceAccount the Job doesn't run under. Its test sets pull secrets on the test chart and checks the Job's list.
- A `telark upgrade` step that writes to a volume (a Job filling a claim) first stops the workload mounting it, applied with `replicas: 0` under Helm's field manager, and waits until no running pod mounts the claim, including one the release doesn't name. The by-hand procedure stops and waits the same way; the test seeds a pod on the claim.
- Every CLI Job goes through `runCopyJob` (`cmd/telark/internal/install/storage.go`), which starts it only once no running pod mounts a claim it mounts (a selector misses an earlier copy's pod still ending). It fails at once, deleting the Job, when its pod waits on `ImagePullBackOff` or `ErrImagePull`, naming the pod, container and kubelet message, because the kubelet retries a pull forever. A wait that can give up names what it still waited on and what to do (`held`), never a bare `context deadline exceeded`; its test ends the wait by canceling the command's context (`testutil.StartUntil`), since a timeout constant can't be waited out.

## Helm chart

- The CRD API group is the constant `telark.io` (version `v1alpha1`); labels, annotations and finalizers use the `telark.io/` domain, in both charts and the Go code.
- Optional components stay off by default (see [Services](#services); `ollama.enabled`: Insights runs on its rules without a model runtime). A default that turns off a component an existing release runs comes with a carry-over in `telark upgrade`, an upgrade note for plain `helm upgrade`, and the sizes in `cmd/telark/internal/constants/check.go` re-rendered from the new defaults. A new on-by-default pod re-renders those sizes too (with their tests and `CLI.md`), or `telark check` and `install` under-count the cluster's needs.
- A NetworkPolicy rule rendered from a values list sits inside `{{- with .Values...list }}`: from an empty list, `ports:` renders empty and the rule allows every port.
- An egress rule to destinations outside the cluster (registries, model pulls) renders its `to` with `telark.outsideClusterTo`, never hand-written ipBlocks or a cluster-specific value: IPv4 and IPv6 blocks excepting every private, shared, link-local, loopback, multicast, reserved and tunnel range. Pods or nodes on other addresses (EKS IPv6 pods, public pod CIDRs) are not excepted. A rule with ports and no `to` reaches every in-cluster service on those ports. An in-cluster destination (the API server) gets its own rule to its exact addresses (`telark.apiServerEgress`).
- An admission policy refusing a DELETE lets it through in a terminating namespace (`has(namespaceObject.metadata.deletionTimestamp)`), or `kubectl delete namespace` hangs on the objects it guards; its live check deletes a namespace that still holds one.
- A ServiceAccount the chart binds to no role sets `automountServiceAccountToken: false` (SonarCloud kubernetes:S6865 rates it a vulnerability); a pod that still calls the API under it, once a cluster admin grants access, mounts its token through `kubeApiToken`.
- The `helm-chart-change` skill holds the other chart rules (names from the `telark.name` and `telark.fullname` helpers, shared sizing in `app.shared.resources` with a per-service `resources:` block only for differing keys, subcharts, lean values, schema keys), the gate, and the docs that change with a value.

## Analyzer (Python)

`services/analyzer` (chart key `services.analyzer`, image `analyzer`, off by default); its `README.md` and `ARCHITECTURE.md` describe the pipeline.

- It runs only free, open-weight models on open-source runtimes (Ollama). No commercial AI providers or API keys, not even as an optional or bring-your-own-key tier: the product promise is a free, open-source, privacy-first analyzer, and provider keys were removed on purpose.
- The only deployment switch is air-gapped versus connected. Air-gapped: no egress, models pre-loaded (`app.ollama.autoPull=false`). Connected: egress only to fetch open models or reach the customer's own self-hosted Ollama-API endpoint (`app.ollama.runtimeUrl`, a URL, no key).
- It must answer in seconds on small CPU-only nodes; designs needing minutes, or a GPU by default, don't fit.
- It reaches the same Valkey as the Go services: a setting they refuse to start without (TLS without a readable CA file, for one) stops the analyzer at start too, never falls back to something more open such as the system trust store.
- Changing it: follow the `analyzer-ci-gate` skill (module layout, model catalog, benchmark and test rules) and run it before calling the change done.

## Images

- Each service `Dockerfile` copies its files root-owned and read-only (`COPY` without `--chown`) and runs as a non-root `USER`; the analyzer's `pip install` reads only the hash lock (`--require-hashes`). SonarCloud rates a copied file the runtime user can write (docker:S6504) and an install without hashes (S8544) as vulnerabilities. The UI's `npm ci` runs with `--ignore-scripts` (S6505).
- A final stage copies the folders it needs from a build stage by name (`COPY --from=build /usr /usr`), never `/` or `.`: SonarCloud rates that critical (docker:S6470), and it ships build leftovers (the apk log, the lock file). `tests/test_dockerfile_cov.py` pins the analyzer's list.
- Changing an image's base or what it links updates, in the same change, the docs listing its contents: the image's `THIRD-PARTY-NOTICES.md`, the source-image and notices sections of `docs/PUBLISHING.md`, and the service lists and coverage floors in `docs/testing/README.md`.
- The Go service images build from the repository root, so its `.dockerignore` decides what every build sends; a new top-level folder they don't compile (`ui/`) gets its line there in the same change.

## Docs

- Docs change with the behavior they describe. Any doc or agent-file edit follows the `docs-change` skill; for a new or changed chart value or flag, the `helm-chart-change` skill lists the docs that change with it.
- User docs use the literal `telark` names and labels, with no "if you changed app.name, replace…" caveats. Operational procedures (uninstall teardown, for example) are copy-paste command blocks in the docs, not scripts.
- Shipped files (docs, code comments, docstrings, test fixtures) never contain a personal email address or a real person's name. Contact, maintainer, disclosure and bootstrap-admin fields use `contact@telark.io`; examples and tests use `test@example.com`, never a person-like placeholder. The repositories and charts are public; a comment ships as publicly as a README.
- Reusable guideline and checklist docs stay feature-agnostic: the general mechanism, not one feature's keys, names or scenarios.
- Generated files are regenerated, never edited: `VALUES.md` (`make values-docs`) and `CHANGELOG.md` (the release workflow prepends each version's section with git-cliff; `make changelog` previews it).
- `docs/security/` changes in the same diff as any change to authentication, authorization, RBAC, service identities or admission policies.
- A new admission policy or RBAC limit refuses commands the docs may still give: grep `docs/`, the chart and service READMEs, the website and `.claude/skills/` for the `kubectl` writes it now blocks (`patch`, `exec`, `create token`…) and replace each in the same change.

## CI and GitHub Actions

- `.github/workflows/ci.yaml` is the merge gate ([what each job runs](docs/testing/README.md#what-runs-where)), including the CLI's release build (every target `.goreleaser.yaml` releases); coverage goes to Codecov, the UI's under the `ui` flag. A PR changing only `ui/` skips the Go, analyzer, Helm and CLI work, and one leaving `ui/` alone skips `ui`; the Go legs are required checks, so they skip their steps, never the job. Build and release workflows run on demand (`workflow_dispatch`; chart publishing starts its own run on the release tag it creates, which also releases the CLI).
- Coverage floors are a ratchet, never lowered. After a round that raises coverage, set each floor to its leg's measured total minus 1, rounded down, in every file that repeats it (`build-images.yaml`, `docs/testing/README.md`, the analyzer README).
- Any edit under `.github/`, or to a pinned tool version, follows the `github-actions-edit` skill (every action pinned to its latest release, all `uses:` lines audited).

## Releases and versions

- `main` is the stable trunk; PRs target it. Check the current branch before editing or building: an old feature branch can lag main's version bumps, so a build from it pushes a stale tag while the cluster keeps the newer one, and the deploy silently does nothing. Not on `main` and the task names no branch: ask. Don't merge, rebase or switch branches on the user's behalf.
- Humans own git: don't commit, push or tag unless asked.
- Don't edit `services.<svc>.version` in `charts/telark/values.yaml`, the `ui/package.json` version or `Chart.yaml` versions; the build and release workflows bump them. Builds create no git tag; only a Telark release is tagged (`v<version>`). Don't build or push images, publish charts or apply changes to a cluster unless asked: "fix the bug" means code, chart values and docs. When a change needs a new image to take effect, or live verification you weren't asked to deploy for, say so in your report.
- Third-party dependency updates (for example `go-redis`) are ordinary work when the user asks. Every version change of a dependency, the Go toolchain or a Docker base image starts with the `dependency-bump` skill.
- Commit messages follow Conventional Commits ([CONVENTIONS.md](CONVENTIONS.md#commits-branches-prs)).

## Skills index

Each skill is `.claude/skills/<name>/SKILL.md`; Claude Code discovers them, other agents open the files directly.

| Skill | When to use |
|---|---|
| `go-service-change-gate` | Before calling any Go change done (a service, a shared package, the CLI) |
| `helm-chart-change` | Changing anything under `charts/`, or a service env var |
| `analyzer-ci-gate` | Changing anything in `services/analyzer`, and before calling it done |
| `github-actions-edit` | Editing anything under `.github/`, or bumping a pinned CI tool version |
| `dependency-bump` | Before changing the version of any dependency, the Go toolchain or a Docker base image |
| `docs-change` | Writing, moving or cutting any doc, README, `AGENTS.md` or skill, or fixing one a code change made stale |
| `verify-ui-change` | Before calling any `ui/` change done, or when its type check, lint or build fails |
| `visual-and-layout-changes` | How the UI looks or moves: colors, fonts, sizes, spacing, alignment, responsive behavior, layout shift |
| `list-and-table-pages` | A UI list page or table, its toolbar, filters, row actions and pills |
| `side-panels-and-forms` | A UI side panel, filter panel or modal dialog, and the form fields inside it |
| `graph-explore-codebase` | Mapping structure with the code-review-graph MCP server, when it has this repo indexed |
| `graph-debug-issue` | Tracing a bug through call chains, flows and recent changes with the graph |
| `graph-review-changes` | Risk-ranked review of a diff with the graph |
| `graph-refactor-safely` | Renames, dead-code checks and refactors with graph previews |

## Related docs

[docs/README.md](docs/README.md) indexes the docs; also [CONTRIBUTING.md](CONTRIBUTING.md) (setup), [docs/architecture.md](docs/architecture.md) (services, flows, startup), [charts/telark/README.md](charts/telark/README.md) and [SECURITY.md](SECURITY.md).
