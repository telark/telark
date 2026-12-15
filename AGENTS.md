# Agent instructions for telark

Rules for coding agents in this repository. `CLAUDE.md` only imports this file, and the skills under `.claude/skills/` hold the step-by-step procedures. [CONVENTIONS.md](CONVENTIONS.md) is the authority for coding standards; this file adds the agent-specific detail. Where a rule is machine-enforced (`.golangci.yml`, `.github/workflows/ci.yaml`, `Makefile`), the enforcing file wins; report drift instead of working around it.

## Repository map

| Path | Contents |
|---|---|
| `services/auth`, `services/discovery`, `services/exporter`, `services/notifier`, `services/scanner` | Go services, packages of the root module `github.com/telark/telark`: `main.go` plus single-purpose packages under `internal/`, tests under `internal/tests/<area>/` |
| `internal/data`, `internal/rest`, `internal/kcore`, `internal/x-ware` | Shared Go packages, tests under `tests/<area>/`: `data` CRD types, constants and Kyverno policy rendering; `rest` HTTP clients, endpoints and router; `kcore` Kubernetes client helpers; `x-ware` authorization middleware, CORS, Redis and NATS helpers |
| `cmd/telark` | The `telark` CLI operators install: it works through the Kubernetes API server with the caller's kubeconfig. Laid out like a service, and the Go service rules below apply |
| `services/analyzer` | The analyzer (Python/FastAPI, local open-weight models through Ollama) |
| `charts/telark` | Application chart and its subcharts, sizing presets in `modes/`, and `values.dev.yaml` (local port-forward settings that Helm never loads) |
| `charts/telark-crds` | CRDs, a standalone chart published to OCI; `charts/telark` depends on it by exact version (re-pinned by `release-charts` on `chart=both`) |
| `ui/` | The dashboard SPA, with its own `package.json` (its version too) and rules in [`ui/AGENTS.md`](ui/AGENTS.md) |
| `docs/` | `INSTALL.md`, `CONFIGURATION.md`, `UPGRADE.md`, `CLI.md`, `PUBLISHING.md`, `CRDS.md`; `architecture/`, `security/` and `testing/` for agents and contributors |
| `.github/` | Workflows, composite actions in `actions/` and their scripts in `scripts/` |

`make help` lists the Makefile targets; [docs/testing](docs/testing/README.md#make-targets) says when to use each.

## System map

The facts to know before touching code. The linked docs hold the detail, and the code wins over any doc.

### What telark is

A control plane for **protection plans** over Kubernetes workloads: it groups workloads into applications, binds policy templates to a scope (applications or namespaces) and a time window, enforces them at admission through Kyverno, verifies them against live cluster state, and records change history with rollback.

### Services

- `exporter` (Go): owns every telark CRD and the snapshot and report volumes, seeds built-in access roles, categories and the `TelarkConfig`; the only stateful service.
- `discovery` (Go): groups workloads into applications; change history and rollback, the protection-plan lifecycle, approvals, violations, reports and Kyverno policies.
- `auth` (Go): passkey and Google OIDC login, sessions, user, group and role deletion cleanup.
- `notifier` (Go): upserts `Application` through the exporter from discovery's `telark.applications.update` events, and delivers the signed webhooks the exporter queues on `notif:events`.
- `scanner` (Go, optional, off by default): scans the images that run with Trivy, from the stream `images:scan`. It parses untrusted images, so it holds no Kubernetes token and no registry credential: callers sign each request (`authz.SignRequest`), and the registry reader hands it one-repository pull tokens. Keep it so.
- `analyzer` (Python): local incident analysis. `ui` (TypeScript/React): the dashboard SPA, served by nginx.

Read the service's `README.md` first (also `OIDC.md` for auth, `ARCHITECTURE.md` for the analyzer). Relationships and flows: [docs/architecture/](docs/architecture/README.md).

### How it fits together

- Everything that persists goes through the **exporter's HTTP API** (`rest` clients, `/api/v1/...`, port 8080). Only the exporter writes telark CRDs; discovery also patches `applications/status`, and people create `AuthRequest` objects with `telark auth enroll` or `telark auth reset` (the exporter alone writes their status).
- **discovery** publishes application events to NATS, pushes analysis jobs to the Redis stream `insights:jobs`, and creates and deletes the Kyverno `NamespacedValidatingPolicy` objects of active plans.
- **auth** produces sessions; every other API service validates them through the same `x-ware` middleware (the analyzer asks auth).
- Valkey (the `valkey` subchart, which replaced Redis; the env vars and the client libraries keep the Redis name) is shared coordination and cache (leader locks, queues, dedup, insights, authz cache). Each service signs in as its own ACL user (`valkey.auth.aclUsers`, passwords in the chart-generated `<release>-valkey-users` Secret) and reaches only its own key prefixes, but Valkey stays **untrusted**: authorization cache entries are HMAC-signed.

### Security model (essentials)

Full model, RBAC table and invariants: [docs/security/](docs/security/README.md).

- **Browsers** send the session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https, one name per install), which x-ware turns into `X-Session-Token`; API clients send that header. A change that relies on the cookie alone also needs `X-Requested-With`. The token is 32 random bytes; only `session-<sha256>` is stored (a `Session` CR), it never appears in a URL, and that name is no credential.
- **Services** send `X-Service-Token`: their own projected ServiceAccount token (audience `telark`, read from `TELARK_SERVICE_TOKEN_FILE` on each call), which the exporter and discovery check with a TokenReview and map to a service by its ServiceAccount (`TELARK_SERVICE_CALLERS`). There is no shared token. Redis entries are HMAC-signed with per-signer keys (`TELARK_AUTH_SIGNING_KEY`, `TELARK_EVENTS_SIGNING_KEY`, `TELARK_SCANNER_SIGNING_KEY` for the calls to the scanner, and a per-process key for the exporter's grants cache), never with a token.
- **Every route** has an explicit requirement in `services/<svc>/internal/authz/requirements.go` (Public, Authenticated, Internal, or a level on a scope, optionally with a deny rule). Unmapped routes are denied. A service's token counts only on the routes that list that service in the receiver's `internal/authz/capabilities.go` (exporter, discovery), so a new call from a service needs its entry there, or it answers 403. The exporter's `tests/authz/called_routes_test.go` reads each Go service's source for the exporter routes its rest clients can reach and fails on one its list lacks, even when another service lists it; the analyzer's calls, in Python, are checked by hand.
- **Grants** (`x-ware/authz`): levels ReadOnly < Contributor < Owner < Admin per scope, `ALL` covers every scope; roles come from the user and the user's groups; only active users and active, unexpired roles count; **deny rules beat any level**.
- **Guards** in handlers limit what a caller may change (for example, you can't grant a role above your own level or edit your own roles), in `services/exporter/internal/authz/` and `services/auth/internal/authz/guard.go`.
- **Kubernetes**: each service has its own ServiceAccount. discovery and the analyzer have a ClusterRole (discovery has wide write access for rollback and plan policies, the analyzer is read-only), the exporter has a namespaced Role that names each `telark.io` resource plus `system:auth-delegator` for TokenReview, and auth, notifier, scanner and ui have none. The optional CRD write guard (`app.security.crdGuard`) restricts direct CRD writes; the always-on policies `telark-bootstrap-anchor`, `telark-auth-request`, `telark-service-account-token` and `telark-pod-exec` keep `status.bootstrap` and the delete of a `TelarkConfig` to the exporter, rule `AuthRequest` creates, leave token requests for Telark ServiceAccounts to the kubelet and keep exec into the release namespace to `app.security.exec.allowedUsers`.

### Kubernetes objects

- One CRD group, `telark.io` `v1alpha1`, all kinds namespaced in the release namespace. The object name is the identity (no `spec.id`). Use FQ names (`applications.telark.io`) or short names (`tapp`). Kinds and fields: [docs/CRDS.md](docs/CRDS.md#kinds).

### Protection plans

Phases `draft`, `pending_approval`, `scheduled`, `active`, `terminated`, `canceled`, `failed` (`data/plans/protectionplan.go`). Approval is `automatic` or `required` (Production is always required). While a plan is active, discovery renders its templates into Kyverno policies labeled `telark.io/protection-plan=<id>`, in `audit` or `enforce` mode, minus scope exclusions. Detail: [docs/architecture/protection-plans.md](docs/architecture/protection-plans.md).

### Build, test, validate

All Go code is one module with one root `go.mod`, and every Go command runs from the repository root. Don't add a `go.work`, a nested `go.mod` or `replace` directives, so every machine and CI build the same way. `go.mod`'s `ignore ./ui` keeps `./...` out of the UI, whose `node_modules` ships a `.go` file. Build a single main package with `-o <path outside the repo>`: a bare `go build ./services/<svc>/cmd/<bin>` drops the binary in the repository root.

```sh
go build ./... && go vet ./... && go test -race ./... && golangci-lint run ./services/<svc>/...   # lint one service or ./internal/<pkg>/... or ./cmd/telark/... at a time
helm repo add vpa https://charts.fairwinds.com/stable && make deps && make helm-lint && make helm-validate && make values-docs
# analyzer: the analyzer-ci-gate skill (venv, two pytest runs, coverage floor)
```

Tool versions, install commands, coverage floors and cluster validation: [docs/testing/](docs/testing/README.md). Everything but cluster validation runs without a cluster (a cloud session has none).

## Working agreements

### 1. Surface assumptions

Don't assume, don't hide confusion, surface tradeoffs. Before implementing:

- State your assumptions explicitly. Minor choices (naming, formatting, default values, which approach among equivalents): pick a reasonable option and note it. Scope changes, destructive or irreversible actions, or requirements you can't infer from the request or the code: ask first.
- If multiple interpretations exist, present them; don't pick silently. If a simpler approach exists, say so, and push back when warranted.

### 2. Simplicity first

Minimum code that solves the problem, nothing speculative: no features beyond what was asked, no abstractions for single-use code, no "flexibility" or "configurability" that wasn't requested, no error handling for impossible scenarios. If you write 200 lines and it could be 50, or a senior engineer would call it overcomplicated, rewrite it.

### 3. Surgical changes

Touch only what you must: every changed line traces directly to the user's request.

- Don't "improve" adjacent code, comments or formatting, don't refactor things that aren't broken, and match existing style, even if you'd do it differently.
- Mention unrelated dead code; don't remove it unless asked. Remove imports, variables and functions that your own changes made unused.

### 4. Goal-driven execution

Turn the task into verifiable success criteria and loop until each one holds before moving on: "add validation" → write tests for invalid inputs, then make them pass; "fix the bug" → write a test that reproduces it, then make it pass; "refactor X" → tests pass before and after.

### In this repository


- **Comments** explain only a non-obvious why (a hidden constraint, an invariant, a workaround), in at most two lines, in Go, Python, TypeScript, templates and `values.yaml` alike; needing more usually means the code needs simplifying. No header comments above functions, types or fields.
- **New code ships tested.** Every new or changed line of Go or Python comes with tests that cover it, in the same change, so Codecov's patch check passes. A line no test can reach is named in your report with the reason, never left uncovered silently. The UI's TypeScript follows the same rule. Better, remove the branch that can't run: drop an error our own helper never sets from its signature and every caller (`_` with a one-line why only for a function we don't own, such as `crypto/rand`), and pass a value straight to the function that already refuses a wrong type instead of asserting it first (`revive` rejects `v, _ := x.(T)`). The lines such a removal rewrites get a test too.
- **Gates stay strict.** Run linters with the repository's checked-in config: no `--no-config`, override flags or `//nolint`, because they hide real issues and diverge from CI; when a finding is unclear, read the config. Don't weaken a test to make a change pass (if it asserts wrong behavior, flag it), and don't relax a CI check.
- **Auth and security code** (service identities, sessions, passkeys, the bootstrap anchor, admission policies, RBAC) carries the strictest bar. Write only what the design needs, through the existing mechanism, and fail closed on every decision: no second authorization path, no copy of a verification routine, no test seam or test-only export in production code, nothing added just to tick a task. When the clean change is unclear or bigger than planned, stop and report it instead of patching around it. Every such change gets an independent review before it counts as done.
- **Learn from every finding.** When a review, a QA tool (SonarCloud, Codecov, CI) or the user flags a defect, fix it and add the rule that prevents it in the same change, in the narrowest home that loads for that work (a skill, `ui/AGENTS.md`, `docs/testing/README.md`), and in this file only when it applies to every change. State the rule and its why, not the incident. A rule that overlaps an existing one replaces it or points to it, and a change that retires a pattern a rule or skill names updates those mentions in the same diff. Sweep the repo for every form a new rule names, and fix each breach in the same change or list it in your report.
- **Sub-agents** start without your context: brief them with the rules for their task (test location, constants, no version bumps, the lint gate) and check their output against those rules before reporting done.
- **Truncated output.** Some agent shells filter long command output, even through a `>` redirect. When completeness matters (`helm template`, multi-document YAML, long greps, file dumps), compare counts with what you expect and re-run unfiltered before concluding that something is broken.
- **Code navigation.** If the code-review-graph MCP server is available and `list_graph_stats` shows this repository indexed, prefer it for callers, impact radius and test coverage (the `graph-*` skills).
- **Unused parameters.** Remove one from the signature and every caller rather than renaming it `_`. `_ Type` is only for signatures fixed by an interface you don't own.
- **Spelling** is American English everywhere: code, comments, docs, UI copy and CRD descriptions ("enrollment", "behavior", "canceled"). `misspell` enforces it in Go (`locale: US`).
- **Regex.** No nested or overlapping quantifiers on the same characters (`(a+)+`, `\s+\d.*$`), in Python or TypeScript: SonarCloud rates it a critical vulnerability (S5852, catastrophic backtracking). Use string methods or a linear pattern. Go's `regexp` is linear and safe.

## Go services

More Go rules, by area, are in the "Go: …" sections below: read the one your change touches.

**Layout and ownership**

- Domain logic (orchestration, validation, Kubernetes operations, business rules) lives in its own package under `services/<svc>/internal/<domain>/`, which controllers and background loops reuse. Handlers only decode the request, call it and write the response, so they can be tested in isolation.
- A service binary only serves and takes no subcommand. What an operator starts (enroll, uninstall cleanup, a storage copy) is a `telark` command that works through the API server as the caller; a helper that must run in a pod is its own small binary in the image (`services/exporter/cmd/copy-tree`), started by the CLI.
- The exporter owns CRD operations and their storage; other services reach them over HTTP through `rest` clients. The exporter itself never calls a `rest` client, a circular dependency (reusing the module's request and response types is fine).
- Build a new cross-service domain in this order: endpoint constants and types in `rest` (`endpoints/<domain>/`), handlers in the owning service wired to its routes, the `rest` client (`clients/<domain>/`), then the callers. The handler defines the wire contract, and a client without a server is dead code.
- Discovery uses `rest` clients only through wrappers in `services/discovery/internal/clients/<domain>.go` (see `applications.go`), which hold its timeouts, circuit breaker and error classification. Don't extend the few older call sites that construct clients directly.
- A change to a shared package (`internal/{data,rest,kcore,x-ware}`) lands in the same diff as its callers, and no service-specific logic goes in one. New Kubernetes client logic (informers, dynamic watchers, listers, informer factories) belongs in `kcore`; read it first, it likely has what you need.

**Code**

- Every static string, config value, log message and error string goes in the package's `constants/` folder, not inline in logic. No bare `""`, `0` or `1`: use the named constants (`constants.EmptyString`, `constants.DefaultInitValue`, `constants.DefaultIncrementValue`, …; check the service's `constants/` first). `revive`'s `add-constant` fails lint on magic numbers and repeated strings. A literal repeated in two or more files of a package (operation or kind names, JMESPath expressions, operators, label keys, regexes, format strings) moves to one shared constants file.
- A constant in a feature's own `constants.go` that another feature needs moves to the service's root `constants/` package, with the original removed and every caller updated; never import one feature's constants from another (false coupling). If it really belongs to that feature, define your own.
- All `type` declarations of a package go in one `types.go`; methods and functions stay in their domain files. Don't create empty or doc-only files.
- Match the naming, structure and style of the file you're editing. Over a complexity or function-length limit (`.golangci.yml`), extract a helper instead of relaxing it. Naming, error and logging rules are in [CONVENTIONS.md](CONVENTIONS.md).
- Compare errors with `errors.Is`/`errors.As`, never `==`, and wrap a cause with `%w`: a wrapped `redis.Nil` would otherwise turn "not found" into a failure. A file that imports `internal/data/errors` as `errors` imports the standard package as `stderrors`. Error names: [CONVENTIONS.md](CONVENTIONS.md#naming).
- A constant that holds `%` verbs is only ever the format of a `fmt` call. As a `%s`/`%v` argument or a plain message (`errors.New`, a log line, a response message), its verbs print raw and the cause is lost: build each message in one call that names its context and wraps the cause with `%w`, and test its full text. The cause is never nil there (`%!w(<nil>)`): a failure branch without an error (a nil result, a missing ack) sets its own first.
- A refused `rest` call's `resp.Message`, and the error a client builds from it, reads `HTTP 409: {json}`. Every path that relays a peer's 4xx body goes through `FailedStatusMessage`, which cuts it at `PeerErrorMessageLimit` and drops its control characters, the closing newline included. Anything auth shows a person (a response, an `AuthRequest`'s `status.reason`) carries the exporter's own words through `shared.ExporterMessage` (a failed run's `failf` does it for every error), and its test has the fake send a message and checks the full text. An exporter refusal auth relays to a person keeps its status and gets a refusal code only when the status and the exporter's message match a text both share from `internal/data/auth` (`authdata.ErrSessionUnproven` for a bootstrap session's create); any other 4xx of that call, a capability or service identity 403 included, stays a fault (500).
- Every HTTP request, listener and dial takes a context (`noctx`): the caller's, `t.Context()` in tests (`httptest.NewRequestWithContext`, `net.ListenConfig`), and `context.Background()` only where none exists. Type assertions outside `tests/` are checked (`v, ok := x.(T)`, `forcetypeassert`), declaration comments end with a period (`godot`), and `goimports` groups the imports.
- A transport that refuses addresses at dial (the registry reader, webhooks) sets `Proxy: nil`: with `HTTPS_PROXY` it would dial and check the proxy, never the target.
- An Internal route that takes results for work the service handed out (`POST images/registry/results`) accepts only items of the last work list it issued, kept in Valkey with a TTL, never any item the inventory holds, and its test posts an item the list didn't name.
- A value the caller controls (a decoded request path, a header, a field of an object a person creates such as an `AuthRequest`'s `spec.email` and `spec.requestedBy`) goes into a log line with `%q`, never `%s`: decoded, it can hold a newline that starts a forged line. Its test formats the message with a newline in the value and checks the full text.
- A guard can't tell one service's token from another's: `identity.Internal` only says the capability map listed the caller on the route. A write route whose fields belong to different services gets one route per writer, each listed for that service alone, and its guard lets an Internal caller send only the keys that service writes, refusing any other key (`GuardConfigPatch` for auth, `GuardClusterPatch` for discovery, pinned by `TestEachConfigWriteAnswersOneService`). Never `if identity.Internal { return true }` on a body that also holds a field deciding who signs in or what a role grants.
- A handler that answers 304 checks `If-None-Match` with `request.MatchesIfNoneMatch` (`internal/rest/utils/request`), RFC 9110's weak comparison over a list or `*`, because a proxy that gzips the body (nginx) turns a strong `"x"` into `W/"x"`. Never use it for `If-Match`, which compares strongly.
- Only the exporter's own writes move a list generation. A Telark CR written past it (discovery's `applications/status` patch, the CLI, kubectl) either moves the generation from an informer event, as Applications do (`informers.RunApplications`), or stays bounded by the list cache: `CachedListHandler.ServeHTTP` writes the 304 only while `blobCached` holds, and `etag` carries the window. A new direct writer or cached list says which of the two covers it, with a test.
- SonarCloud also reads the Go code: an empty function body (`func() {}`) holds a nested comment that says why (go:S1186), consecutive parameters of one type are grouped, multi-line signatures too (`path, target string`, go:S8209), and every function, tests included, stays at cognitive complexity 15 or less (go:S3776), well under `gocognit`: extract a helper that keeps the order of the checks. An endpoint path that three or more constants share is one unexported `base.Endpoint` constant declared above them (go:S1192). In shell, a bash script tests with `[[ ]]` (shell:S7688) and a function assigns its positional parameters to named variables first (shell:S7679).
- A service's Valkey user holds only the key prefixes listed in `valkey.auth.aclUsers` and no `@admin` or `@dangerous` command, so `KEYS`, `INFO`, `CONFIG`, `FLUSHDB` and pub/sub answer `NOPERM` at runtime, which miniredis never shows. A new key prefix gets its pattern in `charts/telark/values.yaml`, its row in `keyOwners` (`internal/x-ware/tests/redis/acl_users_test.go`) and its line in `docs/security/README.md` in the same change. A row whose key has a constant or builder the test can import (`internal/data`, `internal/rest`, x-ware's clients) is built from it, so a renamed prefix fails the test; a service's own `internal/` constants can't be imported there, which leaves ACL LOG after a live round as their proof. List keys with `SCAN`. A service that only reads another service's keys gets the read-only rule `%R~<prefix>*`, never `~`, and the ACL test names each read-only rule it allows (`TestChartACLUsers_AnalyzerOnlyReadsImages`).
- `shared.Client.Create` sends the body through the reflection mapper (`internal/rest/mappers`), which nests an embedded struct under a `""` key: post a type with one through `CreateJSON(json.Marshal(…))`, and its client test decodes the sent body back into the type.
- Commands on one key are not atomic, and its TTL keeps running between them. Code that reads a key in several commands (type, value, PTTL) takes `redis.Nil`, an empty collection or a PTTL of -2 as a key that expired meanwhile: it skips the key, and drops it where it already wrote it, never fails on it or leaves it without its expiry.
- makezero, nilerr, dogsled and nestif are left out of the linters on purpose, since they flag deliberate patterns. Don't add them without asking.
- An expected 4xx (a refusal, a bad body) is an answer, not a failure: send it with `SendResponse`, because `LogAndSendResponse` logs `[ERROR]` for any non-nil error whatever the status. Exporter handlers decode bodies through `GetSpec`/`GetSpecFor` (`utils/shared/extract.go`), the one place that maps body errors to 413, 422 and 400, never `ParseRequestBody` directly.
- No CRD requires `spec` at its root, so `SpecToStruct` (and each `Extract*FromUnstructured` around it) returns `(nil, nil)` for a stored record without one: a caller that uses the record first answers 500 `spec field not found`. A handler that reads one user, group or role decodes it through `DecodeOrRespond` (`utils/resources/shared`) on every verb, so a cause gets one message.

**Configuration**

- A new configurable value (timeout, interval, size, rate, feature flag) is an env var read at runtime: an `Env*` name and a `Default*` fallback in the service's `constants/`, a loader in `config/`, and the value under `services.<svc>.env` in `charts/telark/values.yaml` (plus `charts/telark/modes/*.yaml` when it varies by mode), even when the Go default is off, so operators can see and flip it.
- Read an optional string env var with `os.Getenv`: `shared.GetEnvString` fails only for a `Required` key, so its `if err != nil` on an optional one is a branch no test can reach.
- A file path that comes from an env var is returned by its own loader function and read by the caller: `os.ReadFile(os.Getenv(...))` in one expression fails `gosec` (G703).
- To tune an existing value, or stage a rollout or an emergency switch, override it in the chart and leave `Env*` and `Default*` untouched: defaults are the conservative baseline every environment inherits, and a chart value changes without a new image. Name the env var and the recommended value in your report.

**CRDs**

- **CRD schema first.** The CRDs are strict structural schemas. A field added to a Go type before the CRD schema declares it is pruned by the API server: the write returns 200, the data is gone, and nothing is logged. Edit the CRD YAML in `charts/telark-crds/templates/crds/` first, then the Go type, and verify with a read-back instead of trusting the status code.
- Stored objects outlive releases, and rolling back one release must still work ([CRDS.md](docs/CRDS.md#schema-changes-across-releases)):
  - New fields are optional. Give one a CRD `default:` when its value is fixed, and have code read a missing field as that default.
  - Never remove or rename a field in one release ("expand, then contract"): release N stops writing the old field and migrates the data, then release N+1 drops it from the schema.
  - Clients send only the fields they change, never a whole stored object.
  - Data a `default:` cannot fill (a value computed from other data, a renamed field, objects to rewrite so a dropped field leaves storage) gets an idempotent step appended to `Steps` in `services/exporter/internal/migrations`, numbered one past the last, with the version that ships it in `Release` (a newest step without one allows no rollback). List every schema change and step in the version's upgrade notes in `docs/UPGRADE.md`.
- A status the exporter writes as a merge patch (`status.bootstrap`) keeps every field that code can empty or reset, a list or a string in a nested object, without `omitempty`: an omitted key leaves the stored value in place, and the read-back then fails the write. A field that is only ever set may keep it. The test resets the field through the route and reads the stored object.
- A new CRD or subresource also goes into the exporter's Role (`charts/telark/templates/exporter/rbac/role.yaml`), which names each `telark.io` resource and verb instead of a wildcard: anything missing fails with a 403 at runtime.

**Tests and verification**

- Tests live under `services/<svc>/internal/tests/<area>/` (`internal/<pkg>/tests/<area>/` for a shared package) as separate packages, table-driven, reusing the `testutil` helpers. Don't add `*_test.go` or `*_internal_test.go` files beside production code. Production packages stay test-free, and each service's tests sit in one tree. Never add test seams to production code: no `*ForTest` functions and no exported setters or constructors that exist only for tests or mutate package state. Test through the exported API production already uses; export an unexported function only when production calls it the same way. The one in-package test file is discovery's `coalesce_internal_test.go`.
- CRD reads in tests go to a fake apiserver: seed `dynamicfake.NewSimpleDynamicClient` and inject it with `k8sclient.SetDynamicClient` (reset with `SetDynamicClient(nil)`). `ConvertToCRDTemplate` drops `id` and `deletionTimestamp` from the spec, so set those in metadata. Clients from `NewDynamicClientWithRateLimit` (rollback controller, informers) ignore the injected one and `rest.InClusterConfig` reads a fixed token path, so the few functions only those paths reach stay exported with a one-line why, and informer-filling tests live in `coalesce_internal_test.go`. Discovery keeps the first excluded-namespace list per process (one list per test package, through `testutil.ExcludedNamespaces`). Stdout-capture tests see only per-call loggers (rest `base.GetLogger()`), not cached ones.
- Read the [Go test traps](docs/testing/README.md#go-test-traps) before writing or fixing a Go test (process-wide state, `synctest`, wait deadlines, `httptest` handlers and certificates, size caps, goroutine start marks).
- Before calling a Go change done, run the `go-service-change-gate` skill, with `golangci-lint run` last and zero errors.

**Known pitfall**

- A NATS server can come back without its JetStream state (a new StatefulSet or claim) while its clients only reconnect: a client that creates streams or consumers creates them again when the server answers no responders, never only at start.
- A workload's pods are the ones its full selector lists (`metav1.LabelSelectorAsSelector`, matchExpressions included) that it also controls: `workload.ListWorkloadPods` keeps a pod only when `workload.OwnedBy` holds, which maps a ReplicaSet named `<deployment>-<pod-template-hash>` to its Deployment. PodMetrics are listed with that selector and kept by owned pod name. Never match pods by label values or name prefixes: `web` would count `web-api`'s pods.

## Go: bootstrap account, sessions and auth requests

- The exporter fences the pinned bootstrap account's writes (`services/exporter/internal/bootstrap/freeze.go`): a handler that creates a `Passkey` or a `Session`, or patches a user's `identities`, calls `authz.GuardFence` before the write and releases it once the write ended, so a freeze finds none in flight and a stale `X-Auth-Generation` answers 409. A new write path of one of those three takes the fence too, with a test, and auth passes it the ceremony's `Stamp`. Lock order: the requests lock, then the fence, then a per-object lock, never the reverse. A freeze call that takes a duration refuses one that isn't positive (`ErrFreezeWindow`), since writing it would end the freeze with a 200.
- An empty bootstrap anchor seeds itself from the pinned account's stored `Passkey` objects (`SeedAnchor`, at each exporter start and each passkey create), so code that empties the anchor (`bootstrap.Reset`) first deletes those passkeys through `dropWaysIn`, under the fence's write lock, and writes the anchor last. An `AuthRequest` field that asks for more than an enrollment (`spec.reset`) gets an authorizer check on its own subresource in the `telark-auth-request` policy, and the exporter acts on it only after reading the object back from the API server, never on auth's word. Auth also reports the phase, so an action that must run once per object gets the exporter's own mark in the status (`status.resetAt`, written and read back before the first delete, in a field auth's status route can't set), and the route refuses a marked object. The CLI can't delete an `AuthRequest` (only the exporter may), so what it must refuse about one (a field an older CRD would prune) it learns from a server dry run of the create, before the create.
- Once the bootstrap anchor holds a passkey, the pinned account's next one joins only through `POST bootstrap/passkeys` (`bootstrap.AddPasskey`): the exporter itself verifies an anchored passkey's assertion (`proven`) on the status its compare-and-swap replaces, and takes it back (`Unanchor`) when the `Passkey` then fails to store. The plain passkey route takes `authz.GuardUnsignedPasskey`, which is the fence plus that refusal, and a passkey delete ends in `bootstrap.Unanchor`, which never removes the last entry: only a reset or a completed replacement leaves a pinned account's anchor empty, never a call auth can make by itself, since an empty anchor seeds from the next stored passkey. Auth and the exporter derive a challenge's binding with `authdata.BindingOf` and check it with `authdata.Bound` (`internal/data/auth`), never with a second derivation, and each new thing a signature must pin down is one more part of that binding. A check that proves or refuses the pinned account on every request reads the API server's status, never the mirror: the mirror may only let through what needs no proof (`ProveSession` passes a proofless session of an account the synced mirror doesn't pin), and an unreadable status is a fault, never a verdict. With `app.auth.bootstrap.deviceBoundOnly` (the exporter's `BOOTSTRAP_DEVICE_BOUND_ONLY`), a passkey that can be synced is no key of the bootstrap account: every path that anchors one (`anchorOf`, `addable`), stores one that will be anchored (`refuseSynced`) or accepts its assertion (`proven`) asks `synced`, and a new such path does too, with a test for the policy on and off.
- A `Session` of the pinned account lives on its proof (`spec.proof`, the sign-in's assertion, bound to the session's name, `createdTimestamp` and `expiresTimestamp`). The create checks it with `bootstrap.OpenSession`, on the API server's status and only for a start within `BootstrapCoSignWindow`, and each read that turns a session into an identity (`Resolver.UserIDForToken`, `GetSessionByToken`) checks it with `bootstrap.ProveSession`, which answers an unproven one as expired (410) and an unreadable status as a fault. Both also hold the session's times to what auth makes (a start no more than `BootstrapCoSignWindow` ahead, an end at most the exporter's `SESSION_EXPIRY`, auth's value, after it), so a relayed proof can't buy a longer or later session. A new path that creates or resolves a session calls the same two, and nothing rewrites a proven session's name or times. A session's `spec.proof` never leaves the exporter in a read: the get clears it on the decoded copy, and a list deletes it from the view's clone (`FilterData`), never from the stored or informer object. Auth makes that session at the sign-in's start and keeps it in the `telark_signin` cookie until the finish, never in Redis, where only digests are stored. A decision of the pinned account that the exporter acts on (an approval) reaches it with its assertion, which the exporter verifies itself (`proven`) on the status the write replaces.

## Go: Kyverno policies and plan violations

- Kyverno policies are `policies.kyverno.io/v1` CEL policies built with Kyverno's own types from `github.com/kyverno/api`, the light API module; the protection health check decodes live specs into the same types, so a hand-added field still counts as drift. Every string a user or the cluster controls reaches CEL through `CELString`/`CELList` (`internal/data/policies/cel.go`). Nothing imports `github.com/kyverno/kyverno`, tests included: it links cosign and three cloud SDKs, and `go.mod` lists them all. Discovery's `kyverno_accepts` and behavior tests compile and judge every template with the light `github.com/kyverno/sdk` compiler, pinned to the commit Kyverno's release uses, in Kyverno's vpol environment (`kyvernoEnvOptions`, compare it with Kyverno's on each bump) and with the apiserver's rule matcher.
- Protection-plan violations are Kubernetes Events filtered against the plan's rendered policies. A finished plan reports zero, because `Terminate` and `Cancel` call `CleanupByPlanID`, which deletes the policies, and blank the rendered-policy list; Events also expire after an hour (`RetentionWindow`). Anything that needs a finished plan's history captures it durably before `CleanupByPlanID` runs and states the window it covers, as the run ledger behind reports does (the whole run, served by the violations route with `window=run`).

## Go: kubelet reads

- A kubelet is read only through `kcore/kubelet`, never with the service's own ServiceAccount token: every kubelet sees the token, so root on one node could replay it with the service's rights. The reads send short-lived tokens (`kubelet.NewTokens`, a TokenRequest renewed before expiry, never logged) of a ServiceAccount no pod runs under that holds only `get` on the one subresource the kubelet checks for each path (`nodes/stats` for `/stats/…`, `nodes/metrics` for `/metrics/…`), and the service's Role allows `create` on `serviceaccounts/token` for that one name; its test passes a config that carries the service's own token and checks that only the minted one reaches the kubelet. Never `nodes/proxy`, which runs commands in any pod, and never the API server's node proxy. A tick that reads every node ends its reads well inside its interval, and skips a node's further paths once one could not reach it. The client verifies the serving certificate against the cluster CA (skipping it is an off-by-default chart value, documented as weaker), follows no redirect, since its transport adds the token to every request, and treats each answer as untrusted: a body and line cap, a timeout, and only the series it uses parsed. Each path sends its own `Accept`: `/stats/summary` answers 406 to anything but `application/json`, so a test server for it refuses other types the same way.

## Go: CLI, install and upgrade

- Every client the CLI builds takes its `rest.Config` from `kube.Flags` (`Clientset`, `Dynamic`, `RESTClientGetter` for Helm), whose warning handler prints each distinct API server warning as kubectl does, one `Warning: <text>` line on stderr. A config built another way logs raw klog lines.
- A Helm upgrade that reuses the stored values edits the values map it is given: it deletes each `null` that drops a stored key and copies the stored values in. Code that runs Helm twice on the same values (the CLI's server dry run, then the upgrade) hands the first run a deep copy, or the second gets the dropped keys back. A test for a value the CLI drops runs the real upgrade, not only `--dry-run`.
- `telark upgrade` also runs against older charts: a release more than one behind steps through each release with the newest CLI. A step that rewrites stored values for a renamed key runs only when the target chart's default values hold the new key, never by the chart's version, which a checkout keeps at the last release until the release bump; its tests include a target that still reads the old key. A command that sets a key at the installed version (`telark insights`) refuses a release from before that key, since an installed chart's version does say what it reads. A "since this release" bound whose release can still ship candidates compares against `<version>-0` (`TagSignedSince`), since a plain `0.3.0` bound refuses `0.3.0-rc.1`, and its test installs such a candidate.
- Helm restores `spec.replicas` only where the chart renders it, and an autoscaled Deployment has none. A `telark upgrade` step that stops Deployments starts each one still at zero again itself, after a failure and after the upgrade, and the by-hand procedure in the docs ends with the `kubectl scale` that does the same.
- `telark upgrade` renders its server dry run before any step that changes the cluster. A chart guard that reads state such a step creates (a claim, an annotation) has a value that turns it off, which the CLI sets on the dry run's own copy of the values and never on the upgrade's. A mark a step sets for the guard (an annotation that says the copy is done) is removed whenever the step puts the old release back to work, in the by-hand procedure too, or a later plain `helm upgrade` passes on a stale copy.
- A Job or pod the CLI builds takes its pull secrets from a pod Telark renders (the exporter's), never from a subchart's pod: a subchart can print `global.imagePullSecrets` in a form that names no Secret and pull through a ServiceAccount the Job doesn't run under. Its test sets pull secrets on the test chart and checks the Job's list.
- A `telark upgrade` step that writes to a volume (a Job that fills a claim) first stops every workload that can mount it, not only the ones the installed release names: Helm deletes nothing after a failed `helm rollback`, so a workload a later revision added keeps running on its claim. It applies each one with `replicas: 0` under Helm's field manager, waits until no running pod mounts the claim, and leaves it stopped when the step puts the old release back to work. The by-hand procedure stops and waits the same way, and the test seeds such a workload with a pod on the claim.
- Every Job the CLI runs goes through `runCopyJob` (`cmd/telark/internal/install/storage.go`), which starts it only once no running pod mounts a claim it mounts (a selector misses an earlier copy's pod that is still ending). It fails at once, deleting the Job, when its pod waits on `ImagePullBackOff` or `ErrImagePull`, naming the pod, the container and the kubelet's message, because the kubelet retries a pull without end. A wait that can give up names what it still waited on and what to do (`held`), never a bare `context deadline exceeded`, and its test ends the wait by canceling the command's context (`testutil.StartUntil`), since a timeout constant can't be waited out.

## Helm chart

- The CRD API group is the constant `telark.io` (version `v1alpha1`), and labels, annotations and finalizers use the `telark.io/` domain, in both charts and in the Go code.
- Optional heavy components stay off by default (`ollama.enabled`: Insights runs on its rules without a model runtime). A default that turns off a component an existing release runs comes with a carry-over in `telark upgrade` (as `keptRuntime` does), an upgrade note for plain `helm upgrade`, and the sizes in `cmd/telark/internal/constants/check.go` re-rendered from the new defaults. A new pod that is on by default re-renders those sizes too (with their tests and `CLI.md`), or `telark check` and `install` under-count the cluster's needs.
- A NetworkPolicy rule rendered from a values list sits inside `{{- with .Values...list }}`: rendered from an empty list, `ports:` comes out empty and the rule allows every port.
- An egress rule for destinations outside the cluster (registries, model pulls) has a `to` of `ipBlock`s that excepts the pod and service CIDRs (`services.registry.clusterCIDRs`), IPv4 and IPv6 in their own blocks: a rule with ports and no `to` lets a redirect reach every in-cluster service on those ports. The API server's endpoint address must stay outside the excepted CIDRs. Render that `to` with `telark.outsideClusterTo` over `services.registry.clusterCIDRs`, never hand-written ipBlocks, so every such rule (the registry reader, Ollama) stays one shape.
- An admission policy that refuses a DELETE lets it through in a terminating namespace (`has(namespaceObject.metadata.deletionTimestamp)`), or `kubectl delete namespace` hangs on the objects it guards; its live check deletes a namespace that still holds one.
- A ServiceAccount the chart binds to no role sets `automountServiceAccountToken: false` (SonarCloud kubernetes:S6865 rates it a vulnerability); a pod that still calls the API under it, once a cluster admin grants it access, mounts its token through `kubeApiToken`.
- Follow the `helm-chart-change` skill for the other chart rules (names from the `telark.name` and `telark.fullname` helpers, shared sizing with no per-service `resources:`, subcharts, lean values, schema keys), the gate, and the docs that change with a value.

## Analyzer (Python)

The analyzer is `services/analyzer` (chart key `services.analyzer`, image `analyzer`). Its `README.md` and `ARCHITECTURE.md` describe the pipeline.

- It runs only free, open-weight models on open-source runtimes (Ollama). No commercial AI providers and no API keys, not even as an optional or bring-your-own-key tier: the product promise is a free, source-available, privacy-first analyzer, and provider keys were removed on purpose.
- The only deployment switch is air-gapped versus connected. Air-gapped: no egress, models pre-loaded (`app.ollama.autoPull=false`). Connected: egress only to fetch open models or to reach the customer's own self-hosted Ollama-API endpoint (`app.ollama.runtimeUrl`, a URL, no key).
- It has to answer in seconds on small CPU-only nodes. Designs that need minutes, or a GPU by default, don't fit.
- The analyzer reaches the same Valkey as the Go services: a setting they refuse to start without (TLS without a readable CA file, for one) stops the analyzer at start too, never falls back to something more open such as the system trust store.
- Changing the analyzer: follow the `analyzer-ci-gate` skill, which holds its module layout, model catalog, benchmark and test rules, and run it before calling the change done.

## Images

- Each service `Dockerfile` copies its files root-owned and read-only (`COPY` without `--chown`) and runs as a non-root `USER`, and the analyzer's `pip install` reads only the hash lock (`--require-hashes`). SonarCloud rates a copied file the runtime user can write (docker:S6504) and an install without hashes (S8544) as vulnerabilities. The UI's `npm ci` runs with `--ignore-scripts` (S6505).
- A final stage copies the folders it needs from a build stage by name (`COPY --from=build /usr /usr`), never `/` or `.`: SonarCloud rates that a critical vulnerability (docker:S6470), and it ships the build's leftovers (the apk log, the lock file). `tests/test_dockerfile_cov.py` pins the analyzer's list.
- A change of an image's base or of what it links sweeps the docs that list its contents in the same change: the image's `THIRD-PARTY-NOTICES.md`, the source-image and notices sections of `docs/PUBLISHING.md`, and the service lists and coverage floors in `docs/testing/README.md`.
- The Go service images build from the repository root, so its `.dockerignore` decides what every build sends. A new top-level folder those images don't compile (`ui/`) gets its line there in the same change.

## Docs

- Docs change in the same change as the behavior they describe. Any edit to a doc or an agent file follows the `docs-change` skill; for a new or changed chart value or flag, the `helm-chart-change` skill lists the docs that change with it.
- User docs use the literal `telark` names and labels, with no "if you changed app.name, replace…" caveats. Operational procedures (uninstall teardown, for example) are copy-paste command blocks in the docs, not scripts.
- Shipped files (docs, code comments, docstrings, test fixtures) never contain a personal email address or a real person's name. Contact, maintainer, disclosure and bootstrap-admin fields use `contact@telark.io`; examples and tests use `test@example.com`, never a person-like placeholder. The repositories and charts are public, and a comment ships as publicly as a README.
- Reusable guideline and checklist docs stay feature-agnostic: describe the general mechanism, not one feature's keys, names or scenarios.
- Generated files are regenerated, never edited: `VALUES.md` (`make values-docs`) and `CHANGELOG.md` (the release workflow prepends each version's section with git-cliff; `make changelog` previews it).
- `docs/security/` changes in the same diff as any change to authentication, authorization, RBAC, service identities or the admission policies.
- A new admission policy or RBAC limit refuses commands the docs may still give: grep `docs/`, the chart and service READMEs, the website and `.claude/skills/` for the `kubectl` writes it now blocks (`patch`, `exec`, `create token`…) and replace each in the same change.

## CI and GitHub Actions

- `.github/workflows/ci.yaml` is the merge gate ([what each job runs](docs/testing/README.md#what-runs-where)), the CLI's release build included (every target `.goreleaser.yaml` releases); coverage goes to Codecov, the UI's under the `ui` flag. A pull request that changes only `ui/` skips the Go, analyzer, Helm and CLI work, and one that leaves `ui/` alone skips `ui`; the Go legs are required checks, so they skip their steps, never the job. Build and release workflows run on demand (`workflow_dispatch`; chart publishing starts its own run on the release tag it creates, which also releases the CLI).
- Coverage floors are a ratchet: raise them as coverage improves, never lower them. After a round that raises coverage, set each floor to its leg's measured total minus 1, rounded down, and update every file that repeats it (`build-service.yaml`, `docs/testing/README.md`, the analyzer README).
- Any edit under `.github/`, or to a pinned tool version, follows the `github-actions-edit` skill: pin every action to its latest released tag and audit all `uses:` lines, not only the ones you touched.

## Releases and versions

- `main` is the stable trunk, and PRs target it. Check the current branch before editing or building: an old feature branch can lag main's version bumps, so a build from it pushes to a stale tag while the cluster keeps running the newer one, and the deploy silently does nothing. If you're not on `main` and the task doesn't say which branch to use, ask. Don't merge, rebase or switch branches on the user's behalf.
- Humans own git: don't commit, push or tag unless asked.
- Don't edit `services.<svc>.version` in `charts/telark/values.yaml`, the `ui/package.json` version or the versions in `Chart.yaml`; the build and release workflows bump them. Builds create no git tag: only a Telark release is tagged (`v<version>`). Don't build or push images, publish charts or apply changes to a cluster unless asked: "fix the bug" means code, chart values and docs. When a change needs a new image to take effect, or live verification you weren't asked to deploy for, say so in your report.
- Third-party dependency updates (for example `go-redis` or `nats.go`) are ordinary work when the user asks for them. Every version change of a dependency, the Go toolchain or a Docker base image starts with the `dependency-bump` skill: the release notes of every version in between, the breaking changes checked against our code, the repo's pin style kept, and the gates of each area it reaches.
- Commit messages follow Conventional Commits ([CONVENTIONS.md](CONVENTIONS.md#commits-branches-prs)).

## Skills index

Each skill is `.claude/skills/<name>/SKILL.md`; Claude Code discovers them, other agents can open the files directly.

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
