---
name: analyzer-ci-gate
description: Use when changing anything in the Python analyzer service (services/analyzer), and before reporting the change done. Holds the analyzer's module layout, model catalog, benchmark and test rules, and reproduces its CI job locally, covering the syntax check, the two-process pytest run and the combined coverage floor.
---

# Analyzer CI gate

Goal: `services/analyzer` passes the `analyzer` job in `.github/workflows/ci.yaml`. That job is the source of truth for the Python version, the test file lists and the coverage floor; copy from it when it differs from the commands below.

## Analyzer rules

The product constraints (open-weight models only, no API keys, air-gapped versus connected, answers in seconds on CPU-only nodes, TLS never falls back) stay in `AGENTS.md` under "Analyzer (Python)".

- `main.py` is the only root module. The rest sits in domain packages: `api/` (HTTP app, session checks), `analysis/` (incident runs, rules, messages, the setup review, recommendations, the insight document), `core/` (config, constants, models, helpers, logging, events, the exporter client), `providers/` (Ollama client, model runtime), `prompts/` and `tools/`. A new module goes into its domain's package, and a new package needs its own `COPY` line in the Dockerfile (`tests/test_dockerfile_cov.py` fails without it). `bench/`, the replay benchmark, is a dev tool that never ships: `.dockerignore` lists it, the Dockerfile test skips it, and it keeps its own constants.
- The image puts the service's packages straight under `/app`, with no repository around them, so no module derives a path from `__file__`'s parents at import or in a default argument: a missing level crash-loops the pod at start, which no test run from the checkout sees. A dev-only helper that writes repository files (`write_docs`) takes its paths as arguments from the Makefile.
- Log through `core/app_logger.py`, not `print()`, and keep strings in the existing `core/constants.py` and `analysis/messages.py` split. There is no formatter or linter config, so match the surrounding code.
- Every model tag, with its license, digest, size and memory need, lives in `core/catalog.json` only (the default's name also in `DEFAULT_ANALYZER_MODEL`, the Go constant, the CRD and the UI's `MODELS.DEFAULT`). The pull allowlist, validate, `GET runtime/models`, the Settings picker and the chart README's model table all read it: after a catalog change run `make models-docs`, since `tests/test_catalog_cov.py` fails on a stale table. Its `profiles` hold the same values as the CLI's `ValuesProfile*` constants, which the CLI's `TestInsightsEnableSetsTheCatalogsProfileValues` compares.
- A model enters the catalog, or becomes the default, only on the replay benchmark's numbers (`python -m bench.replay run`, README "Benchmark"), measured on an Ollama node with memory to spare: a node under memory pressure swaps the weights and the latencies mean nothing. Its `needs.memoryMiB` is the Ollama pod's resident memory (cgroup `anon`) with the model loaded on a fresh pod after a bench run, never `/api/ps`, which leaves out the runner's buffers (`granite4:350m-h`: 406 MiB reported, 995 MiB resident).
- A dev tool's CLI input is still untrusted (SonarCloud pythonsecurity S8707, S8703): `bench/replay.py` resolves every path it reads or writes and refuses one outside the working directory, and dials only a loopback proxy, rebuilt from its constants and the port's number: a check that then returns the caller's string still fails S8703. An awaited stand-in (`Replay` for `K8s`) subclasses what it replaces and marks the method `@override`, so an `async` body without `await` keeps its contract (python:S7503).
- In new or changed tests, one condition per `assert` (python:S9073: no `assert a and b`), and a `pytest.raises` block holds only the call that raises, its arguments built before it (python:S5778).
- Every function stays at cognitive complexity 15 or less (python:S3776). No lambda in a loop closes over the loop's variables (python:S1515: use a generator with `next`), no conditional expression nests in another (S3358), an `async def` names its own timeout parameter `timeout_s` (S7483), cleanup after a `yield` sits in `finally` (S9152), and a `# noqa: <code>` carries no trailing text (S7632: the reason goes on the line above).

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

- The stub-based suites (`tests/test_*_cov.py`) run in their own process, apart from the suites that use real dependencies; `--cov-append` then combines both into one coverage gate. The split is historical: no suite replaces `sys.modules` entries, and one pytest process gives the same result.
- New `test_*_cov.py` files are picked up by the glob. A new real-dependency suite only runs in CI once it's added to the explicit list in `ci.yaml`.
- Raise the coverage floor as coverage improves; never lower it.
- Review the change against the analyzer constraints in `AGENTS.md` (open-weight models only, no API keys, answers in seconds on small CPU nodes); tests don't check those.
