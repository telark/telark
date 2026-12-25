# Agent instructions for telark

Rules for coding agents: this file holds what every change needs, the skills in `.claude/skills/<name>/SKILL.md` hold the rest. [CONVENTIONS.md](CONVENTIONS.md) is the authority for coding standards. Machine-enforced rules (`.golangci.yml`, `.github/workflows/ci.yaml`, `Makefile`) win: report drift, don't work around it.

## Read before you edit

Read every skill whose row matches, in full, before the first edit. Claude Code discovers them; other agents open the files directly.

| Touching | Skill |
|---|---|
| Any Go | `go-conventions`, `go-tests`; before calling it done, `go-service-change-gate` |
| A handler, route, `api` client, Valkey key or stream | `go-http-and-valkey` |
| Login, sessions, service identities, a route's requirement or capability, guards, RBAC, admission policies | `auth-and-sessions` |
| The bootstrap account, its passkeys and sessions, `AuthRequest` | `bootstrap-account` and `auth-and-sessions` |
| A CRD, its Go type or its status writes | `crd-changes` |
| Protection plans, violations, Kyverno policies | `plans-and-kyverno` |
| Kubelet or metrics reads, matching pods to workloads | `kubelet-reads` |
| `cmd/telark`, install, upgrade | `cli-install-upgrade` |
| `charts/`, a service env var | `helm-chart-change` |
| `services/analyzer` | `analyzer-ci-gate` |
| `ui/` | [`ui/AGENTS.md`](ui/AGENTS.md), which routes to the UI skills |
| A `Dockerfile`, a version, a branch, build or release | `images-and-releases` |
| `.github/`, a pinned CI tool | `github-actions-edit` |
| The version of a dependency, Go or a base image | `dependency-bump` |
| Any doc, README, `AGENTS.md` or skill | `docs-change` |
| A service or flow you don't know yet | `system-map` |
| Exploring, debugging, reviewing or refactoring with the code graph | `graph-explore-codebase`, `graph-debug-issue`, `graph-review-changes`, `graph-refactor-safely` |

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

## System in brief

- A control plane for **protection plans** over Kubernetes workloads: it groups them into applications, checks plans against live state and records change history with snapshots.
- Only the `exporter` writes telark CRDs (the CLI creates `AuthRequest`s) and owns the volume; `discovery` (applications, plans, scans) and `auth` (login, sessions) go through its HTTP API. Valkey is shared, untrusted coordination and cache.
- Every route has an explicit requirement; unmapped routes are denied. RBAC, protection plans, Kyverno, the analyzer and the scanner are off by default.

## Build and test

One Go module: run every Go command from the repository root, and build a single binary with `-o <path outside the repo>`. No cluster needed. Tools and floors: [docs/testing/](docs/testing/README.md); targets: `make help`.

```sh
go build ./... && go vet ./... && go test -race ./... && golangci-lint run ./services/<svc>/...   # lint one service or ./internal/<pkg>/... or ./cmd/telark/... at a time
make deps && make helm-lint && make helm-validate && make values-docs
```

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
- **New code ships tested.** Every new or changed line of Go, Python or UI TypeScript gets covering tests in the same change; name a line no test can reach, with the reason (`go-tests`).
- **Gates stay strict.** Lint with the checked-in config: no `--no-config`, override flags or `//nolint` (they hide real issues and diverge from CI); when a finding is unclear, read the config. Don't weaken a test to make a change pass (flag one that asserts wrong behavior) or relax a CI check.
- **Auth and security code** has the strictest bar: only what the design needs, failing closed, no second authorization path, an independent review before it counts as done. Read `auth-and-sessions` first.
- **Learn from every finding.** Fix a flagged defect and, in the same change, add the rule that prevents it to the narrowest home (`docs-change` → Agent instructions).
- **Docs** change in the same diff as the behavior they describe. Everything here is public: no personal email or real name anywhere (`contact@telark.io`, `test@example.com`).
- **Sub-agents** start without your context: brief them with the rules for their task (test location, constants, no version bumps, the lint gate) and check their output against those rules before reporting done.
- **Truncated output.** Some agent shells filter long output, even through a `>` redirect. When completeness matters (`helm template`, multi-document YAML, long greps, file dumps), compare counts with what you expect and re-run unfiltered before concluding something is broken.
- **Code navigation.** If the code-review-graph MCP server has this repository indexed (`list_graph_stats`), prefer it for callers, impact radius and test coverage (the `graph-*` skills).
- **Scripted edits.** Never delete code with a multi-line regex (a greedy match silently cuts live code): use exact-string replacements and check each scripted change with `git diff HEAD -- <file>` before moving on.
- **Spelling** is American English everywhere: code, comments, docs, UI copy, CRD descriptions ("enrollment", "behavior", "canceled"). `misspell` (`locale: US`) enforces it in Go.
- **Regex.** No nested or overlapping quantifiers on the same characters (`(a+)+`, `\s+\d.*$`) in Python or TypeScript: SonarCloud rates it a critical vulnerability (S5852, catastrophic backtracking). Use string methods or a linear pattern; Go's `regexp` is linear and safe.
- **Git and releases.** Humans own git: don't commit, push or tag unless asked, nor merge, rebase or switch branches. Check the current branch first; not on `main` and the task names no branch: ask. Don't edit version fields, build or push images, publish charts or touch a cluster unless asked (`images-and-releases`).
