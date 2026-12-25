# Testing and validation

`.github/workflows/ci.yaml` is the merge gate and the source of truth for versions, test lists and coverage floors: where this page disagrees, CI wins.

## What runs where

| Check | Needs | CI job |
|---|---|---|
| Go build, vet, unit tests (per service and shared package) | Go | `go`, test leg |
| Release test harness ([below](#release-test-harness)) | Go, Docker, API server binaries, the subcharts from `make deps` | `release-harness` |
| `golangci-lint` (per service and shared package) | golangci-lint | `go`, lint leg |
| Helm lint, `VALUES.md` drift, kubeconform | Helm, Go (helm-docs), kubeconform, network access to chart repos and schemas | `helm` |
| Analyzer syntax check, pytest, coverage | Python 3.15 | `analyzer` |
| UI type-check, lint, tests with coverage, duplication check, build (`ui/`) | Node.js 26 | `ui` |
| Pod readiness, API calls, UI flows, admission behavior | a cluster with the chart installed | none: manual ([Cluster validation](#cluster-validation)) |

Only the last row needs a cluster. A pull request that changes only `ui/` skips the Go, Helm and analyzer work, and one that leaves `ui/` alone skips the `ui` job.

## Fresh environment

| Tool | Version | Pinned in |
|---|---|---|
| Go | 1.27.5 | `go` line of the root `go.mod` |
| golangci-lint | v2.14.0 | `.github/actions/go-ci/action.yaml` |
| kubeconform | v0.8.0 | `.github/actions/helm-kubeconform-validate/action.yaml` |
| helm-docs | v1.14.2 | `Makefile` (`HELM_DOCS`, `go run`: nothing to install) |
| Helm | unpinned: CI installs the latest (`azure/setup-helm`) | any Helm ≥ 3 with OCI support; checked with v4.3.0 |
| API server and etcd | Kubernetes 1.34.1 | `.github/scripts/ci/envtest.sh` and `APIServerVersion` in the release test harness |
| Python | 3.15 | `analyzer` job in `ci.yaml` |
| git-cliff | unpinned | only `make changelog` needs it |

Linux x86-64:

```sh
# Go (a Go >= 1.21 on PATH also works: it downloads the go.mod toolchain unless GOTOOLCHAIN=local)
curl -fsSL https://go.dev/dl/go1.27.5.linux-amd64.tar.gz | sudo tar -C /usr/local -xz
export PATH=/usr/local/go/bin:$HOME/go/bin:$PATH

# golangci-lint
curl -sSfL https://raw.githubusercontent.com/golangci/golangci-lint/HEAD/install.sh | sh -s -- -b "$(go env GOPATH)/bin" v2.14.0

# kubeconform (or: go install github.com/yannh/kubeconform/cmd/kubeconform@v0.8.0)
curl -fsSL https://github.com/yannh/kubeconform/releases/download/v0.8.0/kubeconform-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin kubeconform

# Helm
curl -fsSL https://get.helm.sh/helm-v4.3.0-linux-amd64.tar.gz | sudo tar -xz -C /usr/local/bin --strip-components=1 linux-amd64/helm
```

Python 3.15: the image's `python3.15`, else `uv venv --python 3.15 --seed <dir>` downloads it.

## Make targets

`make help` lists every target of the root `Makefile`.

| Target | What it does, and when |
|---|---|
| `make build`, `make vet` | `go build ./...`, `go vet ./...`: after any Go change |
| `make cli` | Builds the CLI into `bin/telark`, stamped with `CLI_VERSION` (default: `git describe` without the `v`), the commit and the date |
| `make fmt` | `gofmt -w services internal cmd`, before committing Go |
| `make test` | `go test -ldflags=-linkmode=internal ./...` (Go's own linker, since the host one is slow on the CLI's cgo dependencies), after any Go change |
| `make lint` | `golangci-lint run` per service, shared package and the CLI (`SERVICE=<name>` for one, `SERVICE=telark` for the CLI), then `make helm-lint`: before every PR |
| `make check` | `make lint`, then `make test`: the local gate before a PR. It skips the race detector, the coverage floors, the analyzer and `values-docs`; use the per-area commands for CI parity |
| `make deps` | `helm repo add` and `helm dependency build`, then `telark-crds` packaged from this checkout in place of the published one: fetches the git-ignored subchart packages (`charts/*/charts/*.tgz`), once or after editing chart dependencies |
| `make helm-lint` | `helm lint` on `telark-crds` (with the app values) and `telark`, after any chart change once `make deps` ran |
| `make helm-template` | Renders the app chart with its defaults, to inspect manifests after `make deps` |
| `make helm-validate` | `make deps`, then renders the default, RBAC, plans and full installs (every optional component on) and checks the schemas with `kubeconform`, after any chart change |
| `make values-docs` | Regenerates each chart's `VALUES.md` with helm-docs, after editing any `values.yaml` (CI fails on drift) |
| `make models-docs` | Regenerates the model table in the chart README and the "Analyzer models" row of `THIRD-PARTY-NOTICES.md` from `services/analyzer/core/catalog.json`, after editing it (the analyzer's tests fail on drift). Pass the analyzer's venv as `PYTHON=<venv>/bin/python` |
| `make changelog` | Previews the next release's `CHANGELOG.md` section (`git-cliff`, format in `cliff.toml`) without writing it, since the release workflow prepends it. PR links and contributors need `GITHUB_TOKEN`, else the preview runs offline without them |
| `make publish-charts` | `make deps-published` (every subchart as published), then packages, pushes and cosign-signs both charts in the OCI registry ([Publishing](../PUBLISHING.md)), after `helm registry login ghcr.io` and `cosign login ghcr.io` |

## Commands

### Go services (`auth`, `discovery`, `exporter`) and shared packages

Run from the repository root, as in CI (one module). The second pair is CI's test leg, with the floor from the `go` job matrix (auth 83, discovery 76, exporter 80, internal 64, cli 97) and the profile uploaded to Codecov; use `./internal/...` for the shared packages together and `./cmd/telark/...` for the CLI:

```sh
go build ./...
go vet ./...
go test -race ./...
golangci-lint run ./services/<svc>/...   # or ./internal/<pkg>/... or ./cmd/telark/...; root .golangci.yml

go test -race -gcflags=all=-dwarf=false -ldflags='-w -linkmode=internal' -coverpkg=./services/<svc>/... -coverprofile=coverage.out ./services/<svc>/...
go tool cover -func=coverage.out | tail -1
```

- Tests live in `internal/tests/<area>/` (`tests/<area>/` in a shared package) as separate packages, so only `-coverpkg` coverage over the service's packages means anything. The `testutil` helpers under a service's `internal/tests/` use miniredis: no Redis or cluster needed.
- golangci-lint refuses to start while another one holds its lock (`parallel golangci-lint is running`): lint services one after another.
- Procedure and what to report: the `go-service-change-gate` skill.

#### Go test traps

What makes a Go test flaky, hang or pass for the wrong reason:

- Process-wide state outlives a test run: cached Redis clients, the excluded-namespace list, the snapshot stats cache and auth's service config (`config.LoadConfig` keeps its first result, a failure included). A test package that binds the cached Redis client starts one embedded server in `TestMain`, and a test that needs such state unset gets its own package, so `go test -count=2 -shuffle=on ./...` stays green. A test that swaps a fake `TestMain` installed restores that fake, never nil.
- Code that waits real time (the auth request's polls) is tested inside `synctest.Test`, whose fake clock skips the waits. Create what every bubble shares (auth's Redis client) in `TestMain`, outside any bubble; date a fixture that must be in the past before 2000 (where a bubble's clock starts); reach the exporter through `testutil.StubBackend`, which answers in-process, since a real server would keep the clock from advancing.
- Every wait has a deadline (a `select` with a timeout, a client `Timeout`), and an `httptest` handler never blocks on a channel the test may leave full or unread: `Server.Close` waits for every handler, so one stuck handler hangs the package until `go test`'s 10-minute timeout, and any module-wide run with it.
- Every `httptest.NewTLSServer` serves the same certificate, so a test that a client refuses an unknown CA builds its own CA (`otherCA` in `internal/kcore/tests/kubelet`), or another server's certificate verifies.
- A test body that must pass a size cap is built from few long lines (32 KiB, under the line cap), never millions of short ones: under `-race` on a CI runner a parser outlasts the client's timeout, and the test fails on the timeout instead of the cap.
- A test that measures from when it starts a goroutine takes the start mark (clock, counter) before the `go` statement: the goroutine can act before the next line runs, which a busy CI runner turns into a flake.

### Release test harness

`internal/releases/tests/harness` runs discovery and the exporter as real processes, against a real API server, etcd and Valkey. It shows that:

- discovery restarts, after a normal stop and after a kill, without changing or losing the records in the stream;
- the exporter starts again with releases on, after a normal stop and after a kill;
- while a release key is missing or replaced by another one, changes are recorded without their values, the exporter names the Secret, and the ledger holds the period. Once the right key is back in its Secret, values are stored again without a restart. This runs for both keys, with Telark's own Secrets and with the user's (`existingSecret`), side by side in two releases of the chart. The test changes the mounted files itself, so the times it logs leave out the kubelet's delay;
- the test's marker values and Telark's keys are never readable in the stream, in Valkey's disk file or in the logs;
- markers planted in a ConfigMap, a variable, an annotation, a map key, a Secret and an exec command are never readable in the exporter's folders, in Valkey, in the logs or in the audit listener's answers, also after a crash, a missing key, a damaged file and an audit batch it can't decode (`TestNoMarkerLeaks`);
- the chart's rights are enough for what these tests make both services do. The roles, service accounts, Valkey users, Secrets and the services' variables come from `charts/telark`, rendered at test time. A request that RBAC forbids, or a command that Valkey denies, fails the test and is named in its output.

The audited test (`TestAuditedServer`) also sends the API server's audit events to the exporter, set up with what the `telark` command prints. It writes objects of several kinds while discovery, the exporter or Valkey are stopped and killed, then compares the ledger with what really happened, and checks that a write made while events were missing still names its writer.

The package takes about 8 minutes, nearly all of it the audited test: the exporter gives the API server 5 minutes to deliver before it judges a write. That is close to `go test`'s default limit of 10 minutes, so pass `-timeout`. It needs Docker, the subcharts (`make deps`) and the Kubernetes 1.34.1 binaries. From the repository root:

```sh
make deps
export KUBEBUILDER_ASSETS="$(go run sigs.k8s.io/controller-runtime/tools/setup-envtest@latest use 1.34.1 -p path)"
go test -count=1 -timeout 20m -v ./internal/releases/tests/harness/
```

Without `KUBEBUILDER_ASSETS` the tests that need the API server are skipped. With `TELARK_HARNESS_REQUIRED` set they fail instead: only the CI job `Go · release harness` sets it. That job runs the command above without `-race` or coverage, and the `internal` test leg skips these tests.

The audited test logs `replay with TELARK_HARNESS_SEED=... TELARK_HARNESS_ROUNDS=...`; set both to replay a failed run.

| Variable | Meaning | Default |
|---|---|---|
| `TELARK_HARNESS_SEED` | decides the order of the writes and of the stops | the current time |
| `TELARK_HARNESS_ROUNDS` | how many times something is stopped; 8 stops each of discovery, the exporter, both together and Valkey, each normally and by a kill | 4 |
| `TELARK_HARNESS_WAIT` | `1` waits out a stopped discovery as in a cluster (10 minutes) instead of signing it off: raise `-timeout` | off |

Each test removes its containers, network, processes and files, also when the test process is killed. If Docker or the machine stops first, some can stay. These commands find them:

```sh
docker ps -aq --filter label=io.telark.test=releases
docker network ls -q --filter label=io.telark.test=releases
```

### Helm charts

`make deps`, `make helm-lint`, `make helm-validate`, `make values-docs` (then `git diff`), from the repository root with `kubeconform` on `PATH`.

- `make helm-validate` covers Kubernetes 1.34-1.37 and downloads Kubernetes and CRD schemas (cached in `/tmp/kubeconform-cache`). A pass prints `Invalid: 0, Errors: 0` for every render and version; skipped resources are kinds without a published schema.
- It sets `app.persistence.storageClass=validate`, so the renders cover a named storage class. More than one exporter replica without one fails by design (`templates/_storage_guard.tpl`).
- Procedure and the docs that change with a value: the `helm-chart-change` skill.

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

The stub-based `test_*_cov.py` suites run apart from the real-dependency suites listed in `ci.yaml`. The split is historical: no suite replaces `sys.modules` entries, and one pytest process gives the same result. No Ollama, Redis or cluster needed. Procedure: the `analyzer-ci-gate` skill.

### Everything at once

`make deps`, then `make check` and `make helm-validate`, with `$HOME/go/bin` on `PATH`.

## Cluster validation

Needs a Kubernetes cluster (≥ 1.34) with the chart installed ([INSTALL.md](../INSTALL.md)).

### Smoke test

```sh
kubectl -n telark get pods
```

Every pod should be `Running` and `READY` (every service but the UI only once `/api/v1/status/ready` answers).

### Calling the APIs

Every service listens on port 8080 (`app.serviceDefaults.port`) under `/api/v1/`. Local port-forward ports: `charts/telark/values.dev.yaml` (exporter 8002, discovery 8004, auth 8006, analyzer 8007).

```sh
kubectl -n telark port-forward svc/telark-discovery-service 8004:8080 &
curl -fsS localhost:8004/api/v1/status/ready
curl -fsS -H "X-Session-Token: $TOKEN" localhost:8004/api/v1/<route>
```

- The dashboard sends its session as the HttpOnly `telark_session` cookie (`__Host-telark_session` when every passkey origin is https). A script sends the same token in the `X-Session-Token` header, never in the query string: sign in through the UI (passkeys need `https://` or `http://localhost`) and copy the cookie's value from DevTools → Application → Cookies. A request with the header needs no `X-Requested-With`; one that changes state through the cookie does.
- Routes: `services/{auth,discovery}/internal/routes/routes.go`, `services/exporter/internal/routes/base.go` and `services/analyzer/api/api_server.py`, with path constants in `internal/api/endpoints/`. Each Go service's access rule per route is in `internal/authz/requirements.go`. Send the opaque ids the UI sends, not display names.
- A 403 for a user who looks authorized usually means a deny rule or a missing grant ([Authorization](../security/README.md#authorization)).

### End-to-end: UI → API → backend → Kubernetes

A protection plan crosses every layer. After each step, check the layer below instead of trusting the status code:

1. **UI → discovery.** Create and start a plan from the UI, or through the discovery plan routes with a session token. Expect a 2xx and the plan in the list.
2. **discovery → exporter → CRD.** `kubectl -n telark get protectionplans.telark.io -o yaml` shows the plan under `spec` and its phase under `.status`. A field the API accepted but missing here was pruned by the CRD schema ([crd-changes](../../.claude/skills/crd-changes/SKILL.md)).
3. **discovery → Kyverno.** With Kyverno running (the bundled one, which `features.protectionPlans.enabled=true` installs, or your own; without it the query below is empty and health reads `recording_only`), while the plan is active, `kubectl get namespacedvalidatingpolicies -A -l telark.io/protection-plan=<plan-id>` lists its `NamespacedValidatingPolicy` objects.
4. **Admission.** Make a change one of the plan's templates blocks: the API server rejects it when the plan enforces (audit mode only records it). Violations are read from Kubernetes Events, which expire ([Protection plans](../architecture/protection-plans.md)).
5. **Terminate or cancel.** The step 3 query returns nothing and the finished plan reports zero live violations, by design; its history is in the reports.

Other flows follow the same pattern: applications land in `applications.telark.io`; users, groups and access roles in `users.telark.io`, `groups.telark.io` and `accessroles.telark.io` (`kubectl get telark -n telark` lists them all); analyzer insights in Redis ([architecture](../architecture/README.md)). Judge latency from inside the cluster: `kubectl` exec-auth from a laptop adds seconds per call.

### Dashboard UI

The UI's rules are in [`ui/AGENTS.md`](../../ui/AGENTS.md). Its gate is `npm ci --ignore-scripts && npm run check-all-and-build` in `ui/`, the same `ui-gate` action CI's `ui` job and `build-images.yaml` run.
