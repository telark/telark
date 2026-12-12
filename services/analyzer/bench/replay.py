"""The replay benchmark of the fast path: a dev tool, kept out of CI and out of the image.

record: runs the real gather for one Application against a live cluster (through `kubectl proxy`) and saves
every Kubernetes answer, scrubbed, as a fixture. run: replays each fixture through the gather and the rules,
then times the narration of their candidates per model against OLLAMA_HOST, with ANALYZER_NUM_THREAD threads.

Run from services/analyzer: `python -m bench.replay record app.json bench/fixtures/pull.json`,
`python -m bench.replay run granite4:350m qwen3:1.7b --out results.json`.
"""

from __future__ import annotations

import argparse
import asyncio
import json
import math
import re
import sys
import time
from collections import Counter
from collections.abc import Callable
from datetime import UTC, datetime
from pathlib import Path
from typing import override
from urllib.parse import urlencode, urlsplit

import httpx

from analysis.analyzer import gather_rules, narrate
from core.app_logger import configure, logger
from core.config import ANALYZER_NUM_THREAD, OLLAMA_HOST
from core.helpers import primary_namespace
from core.models import Candidate, Narrated, Run
from tools.k8s_tools import K8s, K8sError

FIXTURES = Path(__file__).parent / "fixtures"
DEFAULT_PROXY = "http://127.0.0.1:8001"
# kubectl proxy listens on loopback: the recorder never sends a cluster read anywhere else.
PROXY_SCHEMES = frozenset({"http", "https"})
LOOPBACK_HOSTS = frozenset({"127.0.0.1", "::1", "localhost"})
ERROR_NOT_LOOPBACK = "{} is not a loopback kubectl proxy URL"
ERROR_OUTSIDE_CWD = "{} is outside the working directory"
DEFAULT_RUNS = 10
OLLAMA_PS_PATH = "/api/ps"
BYTES_PER_MIB = 1024 * 1024
# Names, addresses and ids that say nothing about the incident.
SCRUBBED_KEYS = frozenset({"managedFields", "annotations", "uid", "resourceVersion", "selfLink", "podIP", "podIPs",
                           "hostIP", "hostIPs", "containerID", "imageID", "changedBy", "lastModifiedBy"})
TIMESTAMP = re.compile(r"^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?Z$")
SECONDS_FORMAT = "%Y-%m-%dT%H:%M:%SZ"
FRACTION_FORMAT = "%Y-%m-%dT%H:%M:%S.%fZ"
# A narration whose JSON didn't decode into the schema; any other reason is a runtime failure or the guard.
DECODE_ERRORS = frozenset({"ValidationError", "JSONDecodeError"})
SUMMARY_LINE = ("{model} threads={threads}: narrated {narrated}% faithful {faithful}% json {validJson}% "
                "p50 {p50}s p95 {p95}s memory {memoryMiB} MiB reasons {reasons}")
SCENARIO_LINE = "{name}: {kinds}"
RECORDED_LINE = "recorded {out}: {kinds}"


def scrub(value):
    if isinstance(value, dict):
        return {k: scrub(v) for k, v in value.items() if k not in SCRUBBED_KEYS}
    if isinstance(value, list):
        return [scrub(v) for v in value]
    return value


def shift(value, delta):
    """Moves every RFC3339 timestamp by delta, so a fixture's events stay inside the gather's window."""
    if isinstance(value, dict):
        return {k: shift(v, delta) for k, v in value.items()}
    if isinstance(value, list):
        return [shift(v, delta) for v in value]
    if isinstance(value, str) and TIMESTAMP.match(value):
        return (datetime.fromisoformat(value) + delta).strftime(FRACTION_FORMAT if "." in value else SECONDS_FORMAT)
    return value


def _local(path: Path) -> Path:
    resolved = path.resolve()
    if not resolved.is_relative_to(Path.cwd().resolve()):
        raise ValueError(ERROR_OUTSIDE_CWD.format(path))
    return resolved


def _loopback(url: str) -> str:
    parts = urlsplit(url)
    if parts.scheme not in PROXY_SCHEMES or parts.hostname not in LOOPBACK_HOSTS:
        raise ValueError(ERROR_NOT_LOOPBACK.format(url))
    # Rebuilt from the constants and the port's number, so no text of the caller's is dialed (Sonar S8703).
    scheme = next(s for s in PROXY_SCHEMES if s == parts.scheme)
    host = next(h for h in LOOPBACK_HOSTS if h == parts.hostname)
    netloc = f"[{host}]" if ":" in host else host
    return f"{scheme}://{netloc}:{int(parts.port)}" if parts.port else f"{scheme}://{netloc}"


def _key(path: str, params: dict | None) -> str:
    return f"{path}?{urlencode(sorted((params or {}).items()))}"


class Recorder:
    """Stands in for tools.k8s_tools.K8s: asks the proxy and keeps each answer, scrubbed."""

    def __init__(self, client: httpx.AsyncClient) -> None:
        self._client = client
        self.answers: dict[str, dict] = {}

    async def get(self, path: str, params: dict | None = None) -> dict:
        resp = await self._client.get(path, params=params)
        if not resp.is_success:
            self.answers[_key(path, params)] = {"status": resp.status_code}
            raise K8sError(resp.status_code)
        body = resp.json() or {}
        self.answers[_key(path, params)] = {"body": scrub(body)}
        return body


class Replay(K8s):
    """Answers the recorded reads; a read the fixture lacks raises KeyError: record it again."""

    def __init__(self, answers: dict[str, dict]) -> None:
        self._answers = answers

    @override
    async def get(self, path: str, params: dict | None = None) -> dict:
        answer = self._answers[_key(path, params)]
        if "status" in answer:
            raise K8sError(answer["status"])
        return answer["body"]


def _kinds(candidates: list[Candidate]) -> str:
    return ", ".join(f"{c.subject} {c.reason or c.kind}" for c in candidates)


async def record(app_path: Path, out: Path, proxy: str) -> None:
    app_path, out, proxy = _local(app_path), _local(out), _loopback(proxy)
    app = scrub(json.loads(app_path.read_text()))
    recorded_at = datetime.now(UTC)
    run = Run(primary_namespace(app), app.get("name") or "", app, [])
    async with httpx.AsyncClient(base_url=proxy) as client:
        recorder = Recorder(client)
        candidates = await gather_rules(run, recorder, recorded_at, {})
    fixture = {"recordedAt": recorded_at.strftime(FRACTION_FORMAT), "namespace": run.namespace, "name": run.name,
               "app": app, "k8s": recorder.answers}
    out.write_text(json.dumps(fixture, indent=1, sort_keys=True) + "\n")
    logger.info(RECORDED_LINE.format(out=out, kinds=_kinds(candidates)))


async def candidates_of(fixture: dict, now: datetime) -> list[Candidate]:
    delta = now - datetime.fromisoformat(fixture["recordedAt"])
    run = Run(fixture["namespace"], fixture["name"], shift(fixture["app"], delta), [])
    return await gather_rules(run, Replay(shift(fixture["k8s"], delta)), now, {})


def percentile(sorted_values: list[float], p: int) -> float:
    """Nearest rank."""
    return round(sorted_values[max(0, math.ceil(p / 100 * len(sorted_values)) - 1)], 1)


def share(part: int, whole: int) -> float:
    return round(100 * part / whole, 1) if whole else 0.0


async def loaded_mib(client: httpx.AsyncClient, model: str) -> int | None:
    """What the runtime holds for the loaded model (weights, cache and buffers)."""
    resp = await client.get(OLLAMA_PS_PATH)
    resp.raise_for_status()
    sizes = [m.get("size") or 0 for m in resp.json().get("models") or [] if model in (m.get("name"), m.get("model"))]
    return math.ceil(sizes[0] / BYTES_PER_MIB) if sizes else None


def sample(scenario: str, seconds: float, items: list[Narrated] | None, reason: str, n: int) -> dict:
    return {"scenario": scenario, "seconds": round(seconds, 2), "narrated": items is not None,
            "faithful": sum(bool(i.title) for i in items or []), "items": n, "reason": reason}


def summarize(model: str, samples: list[dict], memory_mib: int | None) -> dict:
    seconds = sorted(s["seconds"] for s in samples)
    per_scenario = Counter(s["scenario"] for s in samples if s["narrated"])
    return {
        "model": model,
        "threads": ANALYZER_NUM_THREAD,
        "runs": len(samples),
        "narrated": share(sum(s["narrated"] for s in samples), len(samples)),
        "faithful": share(sum(s["faithful"] for s in samples), sum(s["items"] for s in samples)),
        "validJson": share(sum(s["reason"] not in DECODE_ERRORS for s in samples), len(samples)),
        "p50": percentile(seconds, 50),
        "p95": percentile(seconds, 95),
        "memoryMiB": memory_mib,
        "reasons": dict(Counter(s["reason"] for s in samples if s["reason"])),
        "narratedPerScenario": {s["scenario"]: per_scenario[s["scenario"]] for s in samples},
        "samples": samples,
    }


async def bench_model(client: httpx.AsyncClient, model: str, scenarios: list[tuple[str, list[Candidate]]],
                      runs: int, clock: Callable[[], float] = time.monotonic) -> dict:
    # The first call loads the model: its load time is no sample.
    await narrate(client, model, scenarios[0][1])
    memory_mib = await loaded_mib(client, model)
    samples = []
    for _ in range(runs):
        for name, candidates in scenarios:
            start = clock()
            items, reason = await narrate(client, model, candidates)
            samples.append(sample(name, clock() - start, items, reason, len(candidates)))
    return summarize(model, samples, memory_mib)


async def bench(models: list[str], runs: int, fixtures: Path, out: Path) -> None:
    fixtures, out = _local(fixtures), _local(out)
    now = datetime.now(UTC)
    scenarios = []
    for path in sorted(fixtures.glob("*.json")):
        candidates = await candidates_of(json.loads(path.read_text()), now)
        logger.info(SCENARIO_LINE.format(name=path.stem, kinds=_kinds(candidates)))
        scenarios.append((path.stem, candidates))
    async with httpx.AsyncClient(base_url=OLLAMA_HOST) as client:
        results = [await bench_model(client, model, scenarios, runs) for model in models]
    out.write_text(json.dumps(results, indent=1) + "\n")
    for result in results:
        logger.info(SUMMARY_LINE.format(**result))


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="python -m bench.replay")
    commands = parser.add_subparsers(dest="command", required=True)
    rec = commands.add_parser("record", help="save one Application's gather as a fixture")
    rec.add_argument("app", type=Path, help="the exporter's Application JSON (the response's data)")
    rec.add_argument("out", type=Path)
    rec.add_argument("--proxy", default=DEFAULT_PROXY, help="kubectl proxy URL")
    run = commands.add_parser("run", help="time the narration of every fixture per model")
    run.add_argument("models", nargs="+")
    run.add_argument("--out", type=Path, required=True)
    run.add_argument("--runs", type=int, default=DEFAULT_RUNS)
    run.add_argument("--fixtures", type=Path, default=FIXTURES)
    args = parser.parse_args(argv)
    configure()
    if args.command == "record":
        asyncio.run(record(args.app, args.out, args.proxy))
    else:
        asyncio.run(bench(args.models, args.runs, args.fixtures, args.out))
    return 0


if __name__ == "__main__":
    sys.exit(main())
