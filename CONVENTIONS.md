# Conventions

The rulebook for coding standards. [AGENTS.md](AGENTS.md) adds the agent workflow. A rule that a file enforces names that file, and the file wins if this doc drifts.

## Repository layout

The directory map is in [CONTRIBUTING.md](CONTRIBUTING.md#repository-layout).

Each Go service is `services/<svc>/main.go` plus `internal/` split into single-purpose packages (such as `constants config routes handlers clients helpers controllers coordination authz tests`), import path `github.com/telark/telark/services/<svc>`. The CLI, `cmd/telark/main.go`, has the same layout, with tests under `internal/tests/`.

**Shared Go packages** (`api`, `x-ware`, `kcore`) live in `internal/` of the same module (`github.com/telark/telark`, one root `go.mod`, **no `go.work`, no `replace` directives**), so a change lands together with its callers. No service-specific logic in them.

The dashboard SPA lives in [`ui/`](ui/), with its conventions in [`ui/AGENTS.md`](ui/AGENTS.md); the chart references its built image (`services.ui`).

## Go

Enforced by the root [`.golangci.yml`](.golangci.yml) (golangci-lint v2, run from the repo root per service and package; **never** `--no-config` or `//nolint`). Hard limits: **cyclomatic complexity ≤ 12** (`gocyclo`), **function length ≤ 60 lines** (`funlen`), `revive` all-rules, plus `errcheck gosec dupl unparam prealloc bodyclose staticcheck errorlint noctx errname godot forcetypeassert` and more, with `goimports` as the import formatter. `run.tests: true`, so tests are linted too.

Beyond the linter:

- **Constants, not literals.** Every static string, config value, log message and error string goes in the package's `constants/` folder, never inline. No bare `""`, `0`, `1` in service code.
- **Outbound calls go through `api` clients**, never direct HTTP. Discovery wraps them in `services/discovery/internal/clients/<domain>.go`.
- **Kubernetes logic lives in `kcore`** (informers, dynamic watchers, listers). Read it before writing new client logic.
- **Domain logic stays out of handlers.** It goes in `services/<svc>/internal/<domain>/`; handlers stay thin.
- Prefer `slices`/`maps` over hand-rolled loops. Match the surrounding file's style.
- **Comments:** only the non-obvious *why*, never restating the code, no header comments above funcs/types. Keep a block to **≤ 2 lines**: needing more usually means the code is too complex. Applies to Go, Python, Helm templates and `values.yaml`.

## Naming

| Thing | Rule | Source |
|---|---|---|
| Packages / files | lowercase, single purpose; follow the package you're editing | layout |
| CRD kinds | PascalCase (`ProtectionPlan`, `TelarkConfig`) | `docs/CRDS.md` |
| CRD group | `telark.io` (constant), version `v1alpha1` | `docs/CRDS.md` |
| API routes | `/api/v1/<domain>/…`; health at `/api/v1/status/{live,ready}` | services |
| Env vars (containers) | `SCREAMING_SNAKE_CASE` | `charts/telark/values.yaml` |
| Helm value keys | `camelCase` | `charts/telark/values.yaml` |
| Go errors | sentinel vars `errXxx` / `ErrXxx`, error types `xxxError` | `errname` |

## Errors & logging

- `errcheck` is on: never drop an error. Wrap with context on the way up, and return rather than panic in request and reconcile paths.
- Wrap with `%w` and compare with `errors.Is` / `errors.As`, never `==` (`errorlint`), so a wrapped `redis.Nil` or sentinel still matches. `%v` only to hide a cause on purpose.
- Every outbound request, listener and dial carries a context (`noctx`): the caller's, `t.Context()` in tests, `context.Background()` only where none exists.
- Use the service's structured logger (the analyzer's `core/app_logger.py`), never `fmt.Print` / `print()` for diagnostics.

## Testing

- **Layout:** tests live in `internal/tests/*` as separate packages, so measure coverage **cross-package**: `go test -coverpkg=./... ./...` (plain `go test ./...` reports ~0%). Commands and CI parity: [docs/testing](docs/testing/README.md#commands).
- **Style:** table-driven; reuse the `testutil` helpers (miniredis, fakes). Don't weaken a test to make a change pass; if it asserts wrong behavior, flag it.
- **Gate:** CI enforces a coverage **ratchet floor** per service and shared package (`.github/workflows/ci.yaml`): raise it, never lower it.
- **Python (analyzer):** `pytest`, with `python -m compileall` as the syntax gate ([commands](docs/testing/README.md#analyzer-servicesanalyzer)). No ruff/black/flake8 config exists, so formatting is by convention.

## Commits, branches, PRs

These rules apply to the whole repository. The short version is in [CONTRIBUTING.md](CONTRIBUTING.md#branches-commits-and-pull-requests).

Branch and commit types:

| Type | For |
|---|---|
| `feat` | new functionality |
| `fix` | bug fixes |
| `refactor` | restructuring without changing behavior |
| `perf` | performance improvements |
| `security` | security fixes and hardening |
| `docs` | documentation-only changes |
| `test` | adding or updating tests |
| `build` | build system or dependency changes |
| `ci` | CI/CD workflow changes |
| `chore` | maintenance and tooling |
| `hotfix` | urgent production fixes (branches only) |
| `revert` | reverting a previous commit (commits only) |

**Branches:** `<type>/<kebab-case-description>`, lowercase and concise, for example `feat/add-auth-layer-using-webauthn` or `fix/apps-and-plans-sync`.

**Commits:** [Conventional Commits](https://www.conventionalcommits.org/), `<type>(<optional-scope>): <description>` (`cliff.toml` builds the changelog from these).

- The description is imperative, lowercase after the prefix, ≤ 50 chars, without unnecessary punctuation, and covers one logical change: `feat(auth): add WebAuthn authentication`, `build(deps): update TypeScript`.
- Mark a breaking change with `!` after the type or scope (`feat(api)!: change dashboard API response handling`) or a `BREAKING CHANGE:` footer.
- No non-standard tags such as `[Major]` or `[Minor]`. Never commit secrets.

**Pull requests:**

- **Trunk-based:** open PRs against `main`; there are no long-lived release branches (releases are `v*` tags).
- Fill in the PR template, keep changes surgical (every changed line traces to the goal), and land with green CI and the required `CODEOWNERS`/maintainer review ([GOVERNANCE.md](GOVERNANCE.md)).
- Do **not** bump chart or service versions in a feature PR, and do not add `replace` directives or a `go.work`: releases own versioning.

## Helm charts

- **Shared sizing:** every service takes `app.shared.resources`, and a `services.<svc>.resources` block overrides only the keys it names. Subcharts size themselves under their own keys.
- **Shared helpers:** workload templates are thin wrappers over them (`_deployment.tpl` etc.), not per-service boilerplate.
- **Subcharts** are declared in `Chart.yaml` and locked in `Chart.lock` (committed). The vendored `charts/*/charts/*.tgz` are **git-ignored** build artifacts that `make deps` rebuilds.
- **Docs are generated:** never hand-edit `VALUES.md`; run `make values-docs` (CI fails on drift). CRDs carry `helm.sh/resource-policy: keep`.
- Keep `values.yaml` lean: per-key prose belongs in the chart README.

## AI coding assistants

Coding assistants are welcome. [AGENTS.md](AGENTS.md) and the skills it routes to hold the rules they follow (Claude Code reads it through `CLAUDE.md`). You stay responsible for what you submit: review and test it yourself, since assisted pull requests meet the same expectations as any other.
