---
name: analyzer-ci-gate
description: Use when changing anything in the Python analyzer service (services/analyzer), and before reporting the change done. Holds the analyzer's module layout, model catalog, benchmark and test rules, and reproduces its CI job locally, covering the syntax check, the two-process pytest run and the combined coverage floor.
---

# Analyzer CI gate

`services/analyzer` passes the `analyzer` job in `.github/workflows/ci.yaml`, the source of truth for Python version, test file lists and coverage floor (copy from it where it differs from below).

## Product constraints

`services/analyzer` (chart key `services.analyzer`, image `analyzer`, off by default); its `README.md` and `ARCHITECTURE.md` describe the pipeline.

Tests don't check these: review the change against them.

- It runs only free, open-weight models on open-source runtimes (Ollama). No commercial AI providers or API keys, not even as an optional or bring-your-own-key tier: the product promise is a free, open-source, privacy-first analyzer, and provider keys were removed on purpose.
- The only deployment switch is air-gapped versus connected. Air-gapped: no egress, models pre-loaded (`app.ollama.autoPull=false`). Connected: egress only to fetch open models or reach the customer's own self-hosted Ollama-API endpoint (`app.ollama.runtimeUrl`, a URL, no key).
- It must answer in seconds on small CPU-only nodes; designs needing minutes, or a GPU by default, don't fit.
- It reaches the same Valkey as the Go services: a setting they refuse to start without (TLS without a readable CA file, for one) stops the analyzer at start too, never falls back to something more open such as the system trust store.

## Analyzer rules

Tuning values and env vars: `go-conventions` → Configuration covers the analyzer too.

- `main.py` is the only root module; the rest sits in domain packages: `api/` (HTTP app, session checks), `analysis/` (incident runs, rules, messages, setup review, recommendations, insight document), `core/` (config, constants, models, helpers, logging, events, exporter client), `providers/` (Ollama client, model runtime), `prompts/`, `tools/`. A new module goes in its domain's package; a new package needs its own Dockerfile `COPY` line (`tests/test_dockerfile_cov.py` fails without it). `bench/` (replay benchmark) is a dev tool that never ships: in `.dockerignore`, skipped by the Dockerfile test, own constants.
- The image puts packages straight under `/app`, so no module derives a path from `__file__`'s parents at import or in a default argument (a missing level crash-loops the pod, invisible to tests from the checkout). Dev-only helpers writing repo files (`write_docs`) take paths as arguments from the Makefile.
- Log through `core/app_logger.py`, not `print()`. Strings keep the `core/constants.py` / `analysis/messages.py` split. No formatter or linter config: match surrounding code.
- Every model tag, with license, digest, size and memory need, lives only in `core/catalog.json` (the default's name also in `DEFAULT_ANALYZER_MODEL`, the Go constant, the CRD and the UI's `MODELS.DEFAULT`). The pull allowlist, validate, `GET runtime/models`, the Settings picker and the chart README's model table read it: after a change, `make models-docs` (`tests/test_catalog_cov.py` fails on a stale table). Its `profiles` equal the CLI's `ValuesProfile*` constants (`TestInsightsEnableSetsTheCatalogsProfileValues` compares).
- A model enters the catalog or becomes default only on replay benchmark numbers (`python -m bench.replay run`, README "Benchmark") from an Ollama node with memory to spare (swapped weights make latencies meaningless). `needs.memoryMiB` = Ollama pod resident memory (cgroup `anon`) with the model loaded on a fresh pod after a bench run, never `/api/ps`, which omits the runner's buffers (`granite4:350m-h`: 406 MiB reported, 995 MiB resident).
- Dev tool CLI input is untrusted (SonarCloud pythonsecurity S8707, S8703): `bench/replay.py` resolves every path it reads or writes, refuses any outside the working directory, and dials only a loopback proxy rebuilt from its constants and the port number (a check that then returns the caller's string still fails S8703). An awaited stand-in (`Replay` for `K8s`) subclasses what it replaces and marks the method `@override`, so an `async` body without `await` keeps its contract (python:S7503).
- New or changed tests: one condition per `assert` (python:S9073, no `assert a and b`); a `pytest.raises` block holds only the raising call, arguments built before (python:S5778).
- Cognitive complexity ≤ 15 per function (python:S3776). No lambda in a loop closing over loop variables (python:S1515: generator with `next`), no nested conditional expressions (S3358), an `async def`'s own timeout parameter is `timeout_s` (S7483), cleanup after a `yield` in `finally` (S9152), `# noqa: <code>` with no trailing text (S7632: reason on the line above).

## Commands

```sh
cd services/analyzer
VENV="${TMPDIR:-/tmp}/analyzer-venv"   # outside the service: compileall walks every subdirectory
python3 -m venv "$VENV"
"$VENV/bin/pip" install --require-hashes -r requirements-test.txt

"$VENV/bin/python" -m compileall -q .
"$VENV/bin/python" -m pytest --cov=. --cov-report= tests/test_*_cov.py -q
"$VENV/bin/python" -m pytest --cov=. --cov-append --cov-report= <real-dependency suites listed in ci.yaml> -q
"$VENV/bin/python" -m coverage report --fail-under=<floor from ci.yaml>
```

## What to check

- Stub-based suites (`tests/test_*_cov.py`) run in their own process, apart from real-dependency suites; `--cov-append` combines both into one coverage gate. The split is historical: no suite replaces `sys.modules` entries, so one pytest process gives the same result.
- The glob picks up new `test_*_cov.py` files; a new real-dependency suite runs in CI only once added to the explicit list in `ci.yaml`.
- Raise the coverage floor as coverage improves; never lower it.
