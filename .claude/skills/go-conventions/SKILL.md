---
name: go-conventions
description: Use when writing or changing any Go code under `services/`, `internal/` or `cmd/telark`, including its package layout, constants, env vars and tuning values and linter findings.
---

# Go conventions

Standards people follow too: [CONVENTIONS.md](../../../CONVENTIONS.md). HTTP and Valkey code: `go-http-and-valkey`.

## Module

All Go code is one module with one root `go.mod`; run every Go command from the repository root. No `go.work`, nested `go.mod` or `replace` directives, so every machine and CI build alike. `go.mod`'s `ignore ./ui` keeps `./...` out of the UI, whose `node_modules` ships a `.go` file. Build a single main package with `-o <path outside the repo>`: a bare `go build ./services/<svc>/cmd/<bin>` drops the binary in the repository root.

## Layout and ownership

- Domain logic (orchestration, validation, Kubernetes operations, business rules) lives in its own package under `services/<svc>/internal/<domain>/`, reused by controllers and background loops. Handlers only decode the request, call it and write the response, so they test in isolation.
- A service binary only serves, with no subcommand. What an operator starts (enroll, uninstall cleanup, a storage copy) is a `telark` command working through the API server as the caller; a helper that must run in a pod is its own small binary in the image (`services/exporter/cmd/copy-tree`), started by the CLI.
- The exporter owns CRD operations and their storage; other services reach them over HTTP through `api` clients. The exporter never calls an `api` client (a circular dependency; reusing the module's request and response types is fine).
- Build a new cross-service domain in this order: endpoint constants and types in `api` (`endpoints/<domain>/`), handlers in the owning service wired to its routes, the `api` client (`clients/<domain>/`), then the callers. The handler defines the wire contract; a client without a server is dead code.
- Discovery uses `api` clients only through wrappers in `services/discovery/internal/clients/<domain>.go` (see `applications.go`), which hold its timeouts, circuit breaker and error classification. Don't extend the few older call sites that construct clients directly.
- A shared package change (`internal/{api,kcore,x-ware}`) lands in the same diff as its callers, with no service-specific logic. New Kubernetes client logic (informers, dynamic watchers, listers, informer factories) belongs in `kcore`; read it first, it likely has what you need.

## Code

- Constants, not literals ([CONVENTIONS.md](../../../CONVENTIONS.md#go)): for `""`, `0` or `1` use the named constants (`constants.EmptyString`, `constants.DefaultInitValue`, `constants.DefaultIncrementValue`, …; check the service's `constants/` first); `revive`'s `add-constant` fails lint on magic numbers and repeated strings. A literal repeated in two or more files of a package (operation or kind names, JMESPath expressions, operators, label keys, regexes, format strings) moves to one shared constants file.
- A constant in a feature's own `constants.go` that another feature needs moves to the service's root `constants/` package (original removed, every caller updated); never import one feature's constants from another (false coupling). If it really belongs to that feature, define your own.
- All `type` declarations of a package go in one `types.go`; methods and functions stay in their domain files. No empty or doc-only files.
- Match the naming, structure and style of the file you edit. Over a complexity or function-length limit (`.golangci.yml`), extract a helper instead of relaxing it. Naming, error and logging rules: [CONVENTIONS.md](../../../CONVENTIONS.md).
- Error wrapping and comparison: [CONVENTIONS.md](../../../CONVENTIONS.md#errors--logging). A file importing `internal/api/errors` as `errors` imports the standard package as `stderrors`. Error names: [CONVENTIONS.md](../../../CONVENTIONS.md#naming).
- A constant holding `%` verbs is only ever a `fmt` format. As a `%s`/`%v` argument or a plain message (`errors.New`, a log line, a response message), its verbs print raw and the cause is lost: build each message in one call that names its context and wraps the cause with `%w`, and test its full text. The cause is never nil there (`%!w(<nil>)`): a failure branch without an error (a nil result, a missing ack) sets its own first.
- Every HTTP request, listener and dial takes a context (`noctx`): the caller's, `t.Context()` in tests (`httptest.NewRequestWithContext`, `net.ListenConfig`), `context.Background()` only where none exists. `forcetypeassert` (`v, ok := x.(T)` outside `tests/`), `godot` (declaration comments end with a period) and `goimports` (it groups the imports) also apply ([CONVENTIONS.md](../../../CONVENTIONS.md#go)).
- **Unused parameters.** Remove one from the signature and every caller rather than renaming it `_`; `_ Type` is only for signatures fixed by an interface you don't own.
- SonarCloud also reads Go: an empty function body (`func() {}`) holds a nested comment saying why (go:S1186); consecutive same-type parameters are grouped, multi-line signatures too (`path, target string`, go:S8209); every function, tests included, stays at cognitive complexity ≤ 15 (go:S3776), well under `gocognit`: extract a helper that keeps the order of the checks. An endpoint path shared by three or more constants is one unexported `base.Endpoint` constant declared above them (go:S1192). In shell, bash tests use `[[ ]]` (shell:S7688) and a function assigns its positional parameters to named variables first (shell:S7679).
- makezero, nilerr, dogsled and nestif are left out of the linters on purpose (they flag deliberate patterns). Don't add them without asking.
- A startup step (a sweep, a purge, a refusal) runs while old replicas still serve during a rolling update, and a replica of the other mode can write after it. The request path enforces the same rule on every read (`ServedInMode` refuses another account's session in single-admin mode), so the sweep is only cleanup.

## Configuration

- An internal tuning value (timeout, interval, retry count, batch or buffer size, lock time, informer window, token budget, a service-only path) is a plain constant in the service's `constants/` (the analyzer's `core/constants.py`): no env var, loader, `Default*` fallback or chart row. Only what an operator is expected to set (an origin, a retention, a limit, a mirror, a switch, a value the docs tell them to set) is a runtime env var: an `Env*` name and a `Default*` fallback in `constants/`, a loader in `config/`, a row under `services.<svc>.env` in `charts/telark/values.yaml`, and the docs that name it.
- Read an optional string env var with `os.Getenv`: `shared.GetEnvString` fails only for a `Required` key, so its `if err != nil` on an optional one is unreachable.
- A file path from an env var is returned by its own loader and read by the caller: `os.ReadFile(os.Getenv(...))` in one expression fails `gosec` (G703).
- A shipped constant changes in code, with its test. An operator-set variable is tuned, staged or switched in an emergency by overriding its `services.<svc>.env` row in a values file or `--set`, without a new image. Name the env var and recommended value in your report.

## Before calling it done

Test rules: the `go-tests` skill.

- Before calling a Go change done, run the `go-service-change-gate` skill, `golangci-lint run` last with zero errors.
