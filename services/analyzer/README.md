# analyzer service

The analyzer fills Telark's Insights page. It explains why an application is unhealthy and reviews each application's setup, reading the cluster read-only. A free, open-weight model runs in the cluster through [Ollama](https://ollama.com), with no provider and no API key. How it works: [ARCHITECTURE.md](ARCHITECTURE.md). User view: [Concepts](../../docs/concepts.md#insights).

The rest of Telark never depends on it: with the analyzer off or failing, discovery keeps serving the last insights.

## Architecture

```mermaid
flowchart LR
  D[discovery] -->|insights:jobs| V[(Valkey)]
  UI[ui] -->|analyze, triage, runtime| A[analyzer]
  V -->|jobs| A
  A -->|insight documents| V
  A -->|GET only| K[(Kubernetes API)]
  A -->|settings, applications, plans| E[exporter]
  A -->|wording| O{{Ollama}}
```

## Responsibilities

- **Fast mode** (default): rules decide every insight, and the model only rewords titles and summaries. Takes seconds on 2 vCPU.
- **Deep mode** (4+ vCPU or a GPU): the model investigates with the read-only tools.
- **Setup review**: rules recommend improvements after each run and on a slow sweep, never with the model.

## Runtime states

`GET insights/runtime` answers `absent`, `unreachable`, `model_missing`, `pulling`, `unsupported` (deep mode, a model without tool calling) or `ready`.

- With `OLLAMA_AUTO_PULL`, a missing model is pulled at the first poll or run that needs it, only when the catalog lists it with a known digest and a license free for commercial use. Every other model must be installed by hand.
- A pull is canceled after an hour. `insufficient_disk`, `disk_full` and `insufficient_memory` mean the volume or the node is too small for the model.
- On the bundled runtime, changing the model deletes the other catalog models except the default, to fit the volume. Telark never deletes models from a runtime you run.
- Air-gapped installs and your own runtime: [Analyzer runtime](../../docs/CONFIGURATION.md#analyzer-runtime).

## Failures

A fast run never fails because of the model: the cards keep their rule text. Other failures land in the document's `lastRun.error`:

| Error | Cause |
|---|---|
| `runtime_unreachable`, `model_not_installed`, `model_unsupported` | deep mode: no usable model |
| `insufficient_memory` | deep mode: the model doesn't fit in memory |
| `model_timeout`, `busy`, `context_overflow`, `invalid_tool_calls`, `invalid_output` | deep mode: the model's answer was late or unusable |
| `app_not_found` | the application was deleted, and its document with it |
| `job_expired`, `run_in_progress`, `job_dropped` | the job was skipped |
| `storage_unavailable` | Valkey is down |
| `internal_error` | anything else |

A failed Kubernetes read never resolves a card, because silence is no proof of recovery.

## Dependencies

- **Runtime:** Python 3.15, FastAPI and httpx. No model SDK, Kubernetes client or agent framework.
- **Pins:** edit `requirements.in` or `requirements-test.in`, never the `.txt` hash locks. Regenerate both with the command in their headers, runtime first.
- **Peers:** the exporter, auth (session checks), the Kubernetes API, discovery (queues jobs, serves the insights).
- **Valkey:** it owns `analyzer:*` ([keys](ARCHITECTURE.md#notes-for-developers)), consumes `insights:jobs`, and reads `images:*`.

## Configuration

On or off, the model, `autoAnalyze` and the excluded namespaces are in Settings (`TelarkConfig`), re-read every 30 s. Every variable: [chart README](../../charts/telark/README.md#servicesanalyzerenv). Only `core/config.py` reads the environment.

| Variable | Default | Description |
|---|---|---|
| `ANALYZER_MODE` | `fast` | `fast` or `deep` |
| `ANALYZER_NUM_THREAD` | `2` | Model threads: the runtime's CPU limit, never above the node's vCPU |
| `ANALYZER_CONTEXT_TOKENS` | `4096` | Model context. Deep mode wants `8192` |
| `ANALYZER_REVIEW_INTERVAL_SEC` | `7200` | Review an unchanged application again after this. `0` turns the sweep off |
| `ANALYZER_REVIEW_APPS_PER_MIN` | `20` | Sweep pace |
| `ANALYZER_PRODUCTION_PATTERN` | matches `prod`, `production`, `prd` | Regex for production namespaces and environments |
| `OLLAMA_HOST` | `http://localhost:11434` | Runtime, from `app.ollama.runtimeUrl` or the bundled one |
| `OLLAMA_AUTO_PULL` | `true` | Pull missing models |
| `OLLAMA_PRUNE_MODELS` | `false` | Delete unused catalog models. The chart sets it for the bundled runtime |
| `LOG_LEVEL` | `INFO` | Log level |
| `CORS_ALLOWED_ORIGINS` | none | Extra browser origins, for local development |

The chart also sets `RUNTIME_MEMORY_REQUEST`, `RUNTIME_VOLUME_SIZE` and `RUNTIME_GPU` (which models fit), `SESSION_COOKIE_HOST_PREFIX`, `TELARK_SERVICE_TOKEN_FILE`, the service URLs and `REDIS_*` ([Valkey users and TLS](../../docs/CONFIGURATION.md#valkey-users-and-tls)).

## API

Under `/api/v1/`, with the session and envelope of the Go services ([sessions](../../docs/security/README.md#sessions)). A change made with the cookie also needs `X-Requested-With`, against CSRF. There are no OpenAPI routes.

| Method | Path | Access | Purpose |
|---|---|---|---|
| `POST` | `insights/applications/{namespace}/{name}/analyze` | `insights` Contributor | Queue a run |
| `POST` | `insights/applications/{namespace}/{name}/insights/{id}/triage` | `insights` Contributor | `acknowledge`, `dismiss` or `reopen` |
| `GET` | `insights/events` | `insights` ReadOnly or `settings` Owner | Live events (SSE) |
| `GET` | `insights/runtime` | same | Runtime state |
| `GET` | `insights/runtime/models` | same | Catalog and installed models, with fit |
| `POST` | `insights/runtime/validate` | `settings` Owner | Check a model and its license |
| `POST` | `insights/runtime/pull` | `settings` Owner | Pull a model |
| `GET` | `status/live`, `status/ready` | public | Probes. Ready needs Valkey, not the model |

Deny rules: `insights.analyzeinsights.deny`, `insights.triageinsights.deny`, `settings.controlainsights.deny`. Only recommendations can be dismissed, and a dismissal ends when the card's facts change.

## Build & run

```sh
python -m venv ~/.venvs/analyzer && . ~/.venvs/analyzer/bin/activate   # outside the tree, which the checks scan
pip install --require-hashes -r requirements-test.txt
python main.py                       # needs Valkey; fast mode runs without a model
python -m pytest --cov=. --cov-report= tests/test_*_cov.py -q
python -m pytest --cov=. --cov-append --cov-report= tests/test_authz.py tests/test_insights.py tests/test_exporter.py -q
python -m coverage report --fail-under=98
docker build -t ghcr.io/telark/analyzer:<version> .
```

- The tests use fakes, so they need neither Valkey nor Ollama.
- A new package folder must be copied in the `Dockerfile`, which a test checks.
- The image has no shell: debug with `kubectl debug`, as a user in `app.security.exec.allowedUsers`.
- `core/catalog.json` is the model catalog. `make models-docs` regenerates the docs' table from it.

Runs in-cluster through the [telark chart](../../charts/telark) ([install](../../docs/INSTALL.md), [contribute](../../CONTRIBUTING.md)).

### Benchmark

A model enters the catalog only after the replay benchmark, which narrates the incidents in `bench/fixtures/` (recorded on a live cluster, scrubbed) against a real Ollama. It isn't in the image or CI.

```sh
kubectl -n telark port-forward svc/telark-ollama 11434:11434 &   # every model named must be installed
ANALYZER_NUM_THREAD=2 python -m bench.replay run granite4:350m granite4:350m-h --out results.json
```

It reports the share of faithful rewrites, valid JSON, latency and memory. To add a scenario, break a workload, save its application JSON from the exporter, start `kubectl proxy` and run `python -m bench.replay record app.json bench/fixtures/<scenario>.json`.
