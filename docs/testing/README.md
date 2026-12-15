# Testing and validation

How to build, test and validate Telark from a fresh clone, locally or in CI. `.github/workflows/ci.yaml` is the merge gate and the source of truth for versions, test lists and coverage floors; when this page and CI disagree, CI wins.

## What runs where

| Check | Needs | Without a cluster | CI job |
|---|---|---|---|
| Go build, vet, unit tests (per service and shared package) | Go | yes | `go`, test leg |
| `golangci-lint` (per service and shared package) | golangci-lint | yes | `go`, lint leg |
| Helm lint, `VALUES.md` drift, kubeconform | Helm, Go (for helm-docs), kubeconform, network access to chart repos and schemas | yes | `helm` |
| Analyzer syntax check, pytest, coverage | Python 3.15 | yes | `analyzer` |
| UI type-check, lint, tests with coverage, duplication check, build (`ui/`) | Node.js 26 | yes | `ui` |
| Pod readiness, API calls, UI flows, admission behavior | a cluster with the chart installed | no | none |

Every row except the last runs without a cluster; the last row is manual work on a cluster (see [Cluster validation](#cluster-validation)). A pull request that changes only `ui/` skips the Go, Helm and analyzer work, and one that leaves `ui/` alone skips the `ui` job.

## Fresh environment

| Tool | Version | Pinned in |
|---|---|---|
| Go | 1.27.5 | the `go` line of the root `go.mod` (CI: `setup-go` with `go-version-file`) |
| golangci-lint | v2.14.0 | `.github/actions/go-ci/action.yaml` |
| kubeconform | v0.8.0 | `.github/actions/helm-kubeconform-validate/action.yaml` |
| helm-docs | v1.14.2 | `Makefile` (`HELM_DOCS`, run with `go run`; nothing to install) |
| Helm | not pinned; CI installs the latest release (`azure/setup-helm`) | any Helm ≥ 3 with OCI support; checked with v4.3.0 |
| Python | 3.15 | the `analyzer` job in `ci.yaml` |
| git-cliff | not pinned here | only `make changelog` needs it |

Linux x86-64:

```sh
# Go. A Go >= 1.21 already on PATH also works: it downloads the go.mod toolchain unless GOTOOLCHAIN=local.
curl -fsSL https://go.dev/dl/go1.27.5.linux-amd64.tar.gz | sudo tar -C /usr/local -xz
export PATH=/usr/local/go/bin:$HOME/go/bin:$PATH

# golangci-lint, the version CI pins
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b "$(go env GOPATH)/bin" v2.14.0

# kubeconform, as CI installs it (or: go install github.com/yannh/kubeconform/cmd/kubeconform@v0.8.0)
curl -fsSL https://github.com/yannh/kubeconform/releases/download/v0.8.0/kubeconform-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin kubeconform

# Helm
curl -fsSL https://get.helm.sh/helm-v4.3.0-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin --strip-components=1 linux-amd64/helm
```

Python 3.15: use the image's `python3.15` if there is one, otherwise `uv venv --python 3.15 --seed <dir>` downloads it.

## Make targets

The root `Makefile` is the entry point, and `make help` lists every target.

| Target | What it does | When to use |
|---|---|---|
| `make build` | `go build ./...` across the module | after any Go change |
| `make cli` | Builds the `telark` CLI into `bin/telark` with the release flags, stamped with `CLI_VERSION` (default: `git describe` without the `v`), the commit and the build date | to run the CLI against a cluster |
| `make vet` | `go vet ./...` | quick static check |
| `make fmt` | `gofmt -w services internal cmd` | before committing Go |
| `make test` | `go test -ldflags=-linkmode=internal ./...` across the module: Go's own linker, since the host one is slow on the CLI's cgo dependencies | after any Go change |
| `make lint` | `golangci-lint run` per service, shared package and the CLI (`SERVICE=<name>` for one, `SERVICE=telark` for the CLI), then `make helm-lint` | before every PR |
| `make check` | `make lint`, then `make test` | full local gate before a PR |
| `make deps` | `helm repo add` and `helm dependency build`: fetches the git-ignored subchart packages (`charts/*/charts/*.tgz`) | once, or after editing chart dependencies |
| `make helm-lint` | `helm lint` on `telark-crds` (with the app values) and `telark` | after any chart change, once `make deps` ran |
| `make helm-template` | Renders the app chart, `MODE=minimal\|standard\|performance` optional | to inspect the manifests, after `make deps` |
| `make helm-validate` | `make deps`, then renders every mode and checks the schemas with `kubeconform` | after any chart change |
| `make values-docs` | Regenerates each chart's `VALUES.md` with helm-docs | after editing any `values.yaml` (CI fails on drift) |
| `make models-docs` | Regenerates the model table in the chart README and the "Analyzer models" row of `THIRD-PARTY-NOTICES.md` from `services/analyzer/core/catalog.json`, with the analyzer's venv passed as `PYTHON=<venv>/bin/python` | after editing the catalog (the analyzer's tests fail on drift) |
| `make changelog` | Prints the next release's `CHANGELOG.md` section from Conventional Commits (`git-cliff`, format in `cliff.toml`) without writing the file, since the release workflow prepends it. PR links and contributors need `GITHUB_TOKEN`: without it the preview runs offline and leaves them out | to preview release notes |
| `make publish-charts` | `make deps`, then packages, pushes and cosign-signs both charts in the OCI registry ([Publishing](../PUBLISHING.md)) | manual chart publish, after `helm registry login ghcr.io` and `cosign login ghcr.io` |

## Commands

### Go services (`auth`, `discovery`, `exporter`, `notifier`, `scanner`) and shared packages

All Go code is one module (the root `go.mod`, no `go.work`, no `replace`), so Go commands run from the repository root, as in CI:

```sh
go build ./...
go vet ./...
go test -race ./...
golangci-lint run ./services/<svc>/...   # or ./internal/<pkg>/... or ./cmd/telark/...; uses the root .golangci.yml, never --no-config
```

CI's test leg for a service (`./internal/<pkg>/...` for a shared package, `./cmd/telark/...` for the CLI), with the floor from the `go` job matrix (auth 83, discovery 66, exporter 80, notifier 84, scanner 92, data 97, rest 63, kcore 31, x-ware 63, cli 97); every test leg uploads its profile to Codecov:

```sh
go test -race -gcflags=all=-dwarf=false -ldflags='-w -linkmode=internal' -coverpkg=./services/<svc>/... -coverprofile=coverage.out ./services/<svc>/...
go tool cover -func=coverage.out | tail -1
```

- Tests live in `internal/tests/<area>/` (`tests/<area>/` in a shared package) as separate packages, so only `-coverpkg` coverage over the service's packages means anything.
- The test helpers (`internal/tests/testutil`) use miniredis and an embedded NATS server; no Redis, NATS or cluster is needed.
- golangci-lint refuses to start while another golangci-lint holds its lock (`parallel golangci-lint is running`); lint services one after another.
- The full procedure and what to report: the `go-service-change-gate` skill.

#### Go test traps

What makes a Go test flaky, hang or pass for the wrong reason:

- Process-wide state outlives a test run: the cached Redis clients, the excluded-namespace list, the snapshot stats cache and auth's service config (`config.LoadConfig` keeps its first result, a failure included). A test package that binds the cached Redis client starts one embedded server in `TestMain`, and a test that needs such state unset gets its own package, so `go test -count=2 -shuffle=on ./...` stays green. A test that swaps a fake `TestMain` installed puts that fake back, never nil.
- Code that waits real time (the auth request's polls) is tested inside `synctest.Test`, whose fake clock skips the waits: create what every bubble shares (auth's Redis client) in `TestMain`, outside any bubble, date a fixture that must be in the past before 2000 (where a bubble's clock starts), and reach the exporter through `testutil.StubBackend`, which answers in-process because a real server would keep the clock from advancing.
- Every wait in a test has a deadline (a `select` with a timeout, a client `Timeout`), and an `httptest` handler never blocks on a channel the test may leave full or unread: `Server.Close` waits for every handler, so one stuck handler hangs the whole package until `go test`'s 10-minute timeout, and another lane's module-wide run with it.
- Every `httptest.NewTLSServer` serves the same certificate, so a test that a client refuses an unknown CA builds a CA of its own (`otherCA` in `internal/kcore/tests/kubelet`): another test server's certificate verifies.
- A test body that must pass a size cap is built from few long lines (32 KiB, under the line cap), never millions of short ones: a parser under `-race` on a CI runner then outlasts the client's timeout and the test fails on the timeout instead of the cap.
- A test that measures from the moment it starts a goroutine takes that start mark (the clock, a counter) before the `go` statement: the goroutine can act before the next line runs, which a busy CI runner turns into a flake.

### Helm charts

From the repository root, with `kubeconform` on `PATH`:

```sh
helm repo add vpa https://charts.fairwinds.com/stable   # make deps doesn't add this one; CI does
make deps              # adds the other chart repos, then helm dependency build charts/telark
make helm-lint         # telark-crds (with the app values) and telark
make helm-validate     # renders minimal, standard and performance; kubeconform for Kubernetes 1.34-1.37
make values-docs       # regenerates both VALUES.md; CI fails on drift, so check git diff afterwards
```

- In a fresh Helm config, `make deps` fails with `no repository definition for https://charts.fairwinds.com/stable` until the `vpa` repository is added. CI's list is `.github/actions/helm-add-dependency-repos/action.yaml`.
- `make helm-validate` downloads Kubernetes and CRD schemas (cached in `/tmp/kubeconform-cache`). A pass prints `Invalid: 0, Errors: 0` for every mode and version; the skipped resources are kinds without a published schema.
- The make target passes the placeholder class `validate`, so the renders also cover a named class. More than one exporter replica without a class fails by design (`templates/_storage_guard.tpl`).
- The full procedure and the docs that change with a value: the `helm-chart-change` skill.

### Analyzer (`services/analyzer`)

```sh
cd services/analyzer
VENV="${TMPDIR:-/tmp}/analyzer-venv"      # outside the service: compileall walks every subdirectory
python3.15 -m venv "$VENV"
"$VENV/bin/pip" install --require-hashes -r requirements-test.txt
"$VENV/bin/python" -m compileall -q .
"$VENV/bin/python" -m pytest --cov=. --cov-report= tests/test_*_cov.py -q
"$VENV/bin/python" -m pytest --cov=. --cov-append --cov-report= tests/test_authz.py tests/test_insights.py tests/test_exporter.py -q
"$VENV/bin/python" -m coverage report --fail-under=98
```

The stub-based `test_*_cov.py` suites run in their own process, apart from the real-dependency suites listed explicitly in `ci.yaml`. The split is historical: no suite replaces `sys.modules` entries, and one pytest process gives the same result. No Ollama, Redis or cluster is needed. The procedure: the `analyzer-ci-gate` skill.

### Everything at once

```sh
export PATH="$HOME/go/bin:$PATH"
make check             # golangci-lint per service and shared package, go test for the module, plus make helm-lint (after make deps)
make helm-validate
```

`make check` skips the race detector, the coverage floors, the analyzer and `values-docs`; use the per-area commands for CI parity.

## Cluster validation

This needs a Kubernetes cluster (≥ 1.34) with the chart installed. Installing and reaching the dashboard: [INSTALL.md](../INSTALL.md).

### Smoke test

```sh
kubectl -n telark get pods
```

Every pod should be `Running` and `READY`: every service with a health check (all but the UI) is ready only once `/api/v1/status/ready` answers.

### Calling the APIs

In the cluster every service listens on port 8080 (`app.serviceDefaults.port`) under `/api/v1/`. The local port-forward ports are in `charts/telark/values.dev.yaml` (exporter 8002, discovery 8004, auth 8006, analyzer 8007):

```sh
kubectl -n telark port-forward svc/telark-discovery-service 8004:8080 &
curl -fsS localhost:8004/api/v1/status/ready
curl -fsS -H "X-Session-Token: $TOKEN" localhost:8004/api/v1/<route>
```

- The dashboard sends its session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https); a script or curl sends the same token in the `X-Session-Token` header, never in the query string. Sign in through the UI (passkeys need `https://` or `http://localhost`) and copy the cookie's value from DevTools → Application → Cookies. A request with the header needs no `X-Requested-With`; one that relies on the cookie for a change does.
- Route paths: `services/{auth,discovery,exporter}/internal/routes/routes.go` with the path constants in `internal/rest/endpoints/`, and `services/analyzer/api/api_server.py`. Each Go service's access rule per route is in `internal/authz/requirements.go`. Send the opaque ids the UI sends, not display names.
- A 403 for a user who looks authorized usually means a deny rule or a missing grant, not a bug; see [Authorization](../security/README.md#authorization).

### End-to-end: UI → API → backend → Kubernetes

A protection plan crosses every layer. After each step, check the layer below instead of trusting the status code:

1. **UI → discovery.** Create and start a plan from the UI, or through the discovery plan routes with a session token. Expect a 2xx and the plan in the list.
2. **discovery → exporter → CRD.** `kubectl -n telark get protectionplans.telark.io -o yaml` shows the plan, its fields under `spec` and its phase under `.status`. A field accepted by the API but missing here was pruned by the CRD schema ([AGENTS.md](../../AGENTS.md#go-services), CRDs).
3. **discovery → Kyverno.** While the plan is active, `kubectl get namespacedvalidatingpolicies -A -l telark.io/protection-plan=<plan-id>` lists its Kyverno `NamespacedValidatingPolicy` objects.
4. **Admission.** Make a change one of the plan's templates blocks and expect the API server to reject it when the plan enforces (audit mode only records it). Violations are read from Kubernetes Events, which expire; see [Protection plans](../architecture/protection-plans.md).
5. **Terminate or cancel.** The label query from step 3 returns nothing, and the finished plan reports zero live violations, by design; its history is in the reports.

Other flows follow the same pattern: applications land in `applications.telark.io`; users, groups and access roles in `users.telark.io`, `groups.telark.io` and `accessroles.telark.io` (`kubectl get telark -n telark` lists them all); analyzer insights in Redis ([architecture](../architecture/README.md)). Judge latency from inside the cluster, because `kubectl` exec-auth from a laptop adds seconds to every call.

### Dashboard UI

The UI lives in `ui/`, with its own rules in [`ui/AGENTS.md`](../../ui/AGENTS.md). Its gate is `npm ci --ignore-scripts && npm run check-all-and-build` in `ui/`, the same `ui-gate` action CI's `ui` job and `build-ui.yaml` run.
