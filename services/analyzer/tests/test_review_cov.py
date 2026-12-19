"""Checks for review.py: the read budget, completeness per family, run-cache reuse, the wall, usage samples.

The review may only resolve what it saw completely, so every failed, truncated,
timed-out or skipped read must leave its family incomplete. The API server is an
httpx.MockTransport; Redis is tests/fakes.FakeRedis; the exporter is monkeypatched.

Run: python -m pytest tests/test_review_cov.py
"""

import asyncio
import base64
import json
import os
import subprocess
import sys
import time
from datetime import UTC, datetime

import httpx
import pytest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from analysis import insights, recommendations, review  # noqa: E402
from core import exporter  # noqa: E402
from core.models import AppInsights, Insight, Run  # noqa: E402
from fakes import FakeRedis  # noqa: E402
from redis import RedisError  # noqa: E402
from tools import k8s_tools  # noqa: E402
from tools.k8s_tools import K8s  # noqa: E402

HERE = os.path.dirname(__file__)


def _app(workloads=(("shop", "Deployment", "api"), ("shop-db", "StatefulSet", "db")), services=(("shop", "api"),),
         metrics=None):
    resources = [{"namespace": ns, "kind": k, "name": n} for ns, k, n in workloads]
    resources += [{"namespace": ns, "kind": "Service", "name": n} for ns, n in services]
    return {"name": "shop", "namespaces": {"items": [{"name": "shop"}, {"name": "shop-db"}, {"name": "infra"}]},
            "resources": resources, "metrics": metrics or {}}


def _workload(name):
    return {"metadata": {"name": name}, "spec": {"replicas": 2, "selector": {
        "matchLabels": {"app": name}, "matchExpressions": [{"key": "tier", "operator": "In", "values": ["a", "b"]},
                                                            {"key": "canary", "operator": "DoesNotExist"}]}}}


class Api:
    """A fake kube-apiserver: routes by path, records every request; `fail` maps a path fragment to a status."""

    def __init__(self, fail=None, cont=(), slow=(), services=None):
        self.requests: list[httpx.Request] = []
        self.fail = fail or {}
        self.cont, self.slow = cont, slow
        self.services = services if services is not None else [
            {"metadata": {"name": "api"}, "spec": {"selector": {"app": "api"}}}]

    async def __call__(self, request):
        self.requests.append(request)
        path = request.url.path
        for fragment, code in self.fail.items():
            if fragment in path:
                return httpx.Response(code)
        if any(fragment in path for fragment in self.slow):
            await asyncio.sleep(0.2)
        meta = {"continue": "tok"} if any(fragment in path for fragment in self.cont) else {}
        if "/services" in path:
            return httpx.Response(200, json={"metadata": meta, "items": self.services})
        if "/pods" in path:
            return httpx.Response(200, json={"metadata": meta, "items": [{"metadata": {"name": "p"}}]})
        if "/apis/apps/v1/" in path:
            return httpx.Response(200, json=_workload(path.rsplit("/", 1)[-1]))
        return httpx.Response(200, json={"metadata": meta, "items": []})

    def paths(self):
        return [r.url.path for r in self.requests]


@pytest.fixture(autouse=True)
def _env(tmp_path, monkeypatch):
    token = tmp_path / "token"
    token.write_text("t")
    monkeypatch.setattr(k8s_tools, "SA_TOKEN_PATH", str(token))
    plans = {"calls": 0, "fail": False}

    async def snapshot(client, now):
        plans["calls"] += 1
        if plans["fail"]:
            raise exporter.ExporterUnavailable(503)
        return [{"id": "p1"}], {"e1": "production"}

    monkeypatch.setattr(exporter, "plans_snapshot", snapshot)
    return plans


def _gather(api=None, app=None, run=None, doc=None, redis=None, clock=None, k8s=True, **kw):
    app = app or _app()
    run = run or Run("shop", "shop", app, ["infra"])
    redis = redis or FakeRedis()
    api = api or Api()

    async def go():
        async with httpx.AsyncClient(transport=httpx.MockTransport(api), base_url="https://k8s") as client:
            extra = {"clock": clock} if clock else {}
            return await review.gather(app, doc or AppInsights(), run, K8s(client) if k8s else None, None, redis,
                                       **kw, **extra)

    return asyncio.run(go()), api


def test_gather_reads_budget():
    inputs, api = _gather()
    # 4 lists x 2 namespaces (infra is excluded) + (GET + pods) x 2 workloads + 1 selector Service.
    assert inputs.gets == 4 * 2 + 2 * 2 + 1 == len(api.requests)
    assert inputs.complete == {"W", "S", "P", "H", "N", "A", "D", "X"}
    assert inputs.namespaces == ["shop", "shop-db"]
    assert not any("/infra/" in p for p in api.paths())
    assert inputs.excluded == ["infra"], "the rules resolve the cards of a namespace excluded later"
    assert set(inputs.workloads) == {("shop", "deployment/api"), ("shop-db", "statefulset/db")}
    pods = [r for r in api.requests if r.url.path.endswith("/pods")]
    assert pods[0].url.params["labelSelector"] == "app=api,tier in (a,b),!canary"
    assert pods[0].url.params["limit"] == "500"
    probe = pods[-1]
    assert (probe.url.params["labelSelector"], probe.url.params["limit"]) == ("app=api", "1")
    assert inputs.selector_pods == {("shop", "api"): 1}
    assert all(r.method == "GET" for r in api.requests), "the review never writes to the cluster"

    # This run's status reads are reused: no workload GET, no pod list for them.
    run = Run("shop", "shop", _app(), ["infra"])
    run.spec_cache[("shop", "deployment/api")] = _workload("api")
    run.pods_cache[("shop", "deployment/api")] = [{"metadata": {"name": "p"}}]
    run.spec_cache[("shop-db", "statefulset/db")] = _workload("db")
    run.pods_cache[("shop-db", "statefulset/db")] = [{"metadata": {"name": "q"}}]
    inputs, api = _gather(run=run)
    assert inputs.gets == 4 * 2 + 1
    assert not any("/apis/apps/" in p for p in api.paths())
    assert inputs.workloads[("shop", "deployment/api")].pods == [{"metadata": {"name": "p"}}]

    # Namespace lists are shared across the apps of one sweep tick.
    cache: dict = {}
    first, _ = _gather(ns_cache=cache)
    second, api = _gather(ns_cache=cache)
    assert first.gets == 13
    assert second.gets == 5
    assert "S" in second.complete


def test_gather_403_marks_family_incomplete():
    inputs, _ = _gather(Api(fail={"poddisruptionbudgets": 403}))
    assert "P" not in inputs.complete
    assert {"S", "H", "N", "W"} <= inputs.complete
    assert inputs.items("P", "shop") is None
    inputs, _ = _gather(Api(fail={"/statefulsets/": 403}))
    assert "W" not in inputs.complete
    assert ("shop", "deployment/api") in inputs.workloads
    inputs, _ = _gather(Api(fail={"/pods": 500}))
    assert "W" not in inputs.complete
    assert inputs.selector_pods == {("shop", "api"): None}


def _pdb_card(namespace):
    card_id = insights.recommendation_id("shop", "shop", "deployment/api", "reliability.no_pdb", namespace)
    return Insight(id=card_id, kind="reliability", subject="deployment/api", status="open", category="recommendation",
                   reason="reliability.no_pdb", params={"namespace": namespace})


def _review(api, app, doc, run=None):
    inputs, api = _gather(api, app=app, doc=doc, run=run)
    findings, evaluated = recommendations.evaluate(inputs, datetime.now(UTC))
    return inputs, insights.merge_recommendations(doc, findings, evaluated, "2026-09-25T12:00:00Z", "shop", "shop"), api


def test_gather_404_workload_is_gone():
    """Discovery keeps an Application's last resources list when its last workload is deleted: a 404 on the
    workload's GET means gone, the review stays complete and the deleted workload's cards resolve."""
    both = _app(workloads=(("shop", "Deployment", "api"), ("shop-db", "Deployment", "api")))
    doc = AppInsights(insights=[_pdb_card("shop"), _pdb_card("shop-db")])
    inputs, stats, _ = _review(Api(fail={"shop-db/deployments/api": 404}), both, doc)
    assert "W" in inputs.complete
    assert inputs.gone == {("shop-db", "deployment", "api")}
    assert set(inputs.workloads) == {("shop", "deployment/api")}
    # Only the deleted copy resolves: the same workload in the other namespace still has no PDB.
    assert stats.resolved == [doc.insights[1].id]
    assert doc.insights[1].status == "resolved"

    # The app's last workload deleted: nothing left to read, and the review is complete.
    doc = AppInsights(insights=[_pdb_card("shop")])
    inputs, stats, _ = _review(Api(fail={"/deployments/api": 404}), _app(workloads=(("shop", "Deployment", "api"),)),
                               doc)
    assert "W" in inputs.complete
    assert inputs.workloads == {}
    assert stats.resolved == [doc.insights[0].id]

    # Any other failure is no verdict: the family stays incomplete and nothing resolves.
    for code in (403, 500):
        doc = AppInsights(insights=[_pdb_card("shop-db")])
        inputs, stats, _ = _review(Api(fail={"shop-db/deployments/api": code}), both, doc)
        assert "W" not in inputs.complete
        assert inputs.gone == set()
        assert stats.resolved == []

    # This run's status read already answered 404: no second GET.
    run = Run("shop", "shop", both, ["infra"])
    run.gone.add(("shop-db", "deployment/api"))
    inputs, _, api = _review(None, both, AppInsights(), run)
    assert inputs.gone == {("shop-db", "deployment", "api")}
    assert "W" in inputs.complete
    assert not any(p.endswith("shop-db/deployments/api") for p in api.paths())


def test_gather_continue_token_incomplete():
    inputs, _ = _gather(Api(cont=("networkpolicies",)))
    assert "N" not in inputs.complete
    assert "S" in inputs.complete


def test_gather_timeout_and_wall(monkeypatch):
    monkeypatch.setattr(review, "TOOL_TIMEOUT_S", 0.05)
    inputs, _ = _gather(Api(slow=("horizontalpodautoscalers",)))
    assert "H" not in inputs.complete
    assert {"S", "P", "N", "W"} <= inputs.complete

    # The wall: after the first reads the clock is past it, every later family is incomplete.
    ticks = iter([0.0] * 3 + [10_000.0] * 100)
    inputs, api = _gather(clock=lambda: next(ticks))
    assert "S" in inputs.complete
    assert not ({"P", "H", "N", "W"} & inputs.complete)
    assert inputs.gets == 2 == len(api.requests)


def test_gather_without_cluster_access(_env):
    _env["fail"] = True
    inputs, api = _gather(k8s=False)
    assert inputs.complete == {"A", "D"}
    assert api.requests == []
    assert inputs.plans is None


def test_events_family_only_in_run():
    run = Run("shop", "shop", _app(), ["infra"])
    run.events_cache.append({"reason": "Unhealthy"})
    assert "E" not in _gather(run=run, in_run=True)[0].complete, "events never read by this run"
    run.calls["get_recent_events"] = 1
    inputs, _ = _gather(run=run, in_run=True)
    assert "E" in inputs.complete
    assert inputs.events == [{"reason": "Unhealthy"}]
    assert "E" not in _gather(run=run)[0].complete, "a sweep review has no events"
    run.truncated = True
    assert "E" not in _gather(run=run, in_run=True)[0].complete


def test_workload_cap_prefers_incident_workloads(monkeypatch):
    monkeypatch.setattr(review, "ANALYZER_REVIEW_WORKLOADS_MAX", 1)
    doc = AppInsights(insights=[Insight(id="i", subject="statefulset/db", status="open", kind="oom"),
                                Insight(id="r", subject="deployment/api", status="open", kind="reliability",
                                        category="recommendation")])
    inputs, _ = _gather(doc=doc)
    assert set(inputs.workloads) == {("shop-db", "statefulset/db")}
    assert inputs.capped
    assert "W" in inputs.complete, "the cap is not a failed read"
    inputs, _ = _gather()
    assert set(inputs.workloads) == {("shop", "deployment/api")}


def test_usage_family_needs_min_samples_and_span(monkeypatch):
    monkeypatch.setattr(review, "ANALYZER_USAGE_MIN_SAMPLES", 3)
    monkeypatch.setattr(review, "ANALYZER_USAGE_MIN_SPAN_SEC", 100)
    assert review.sufficient([{"t": 0}, {"t": 50}, {"t": 100}])
    assert not review.sufficient([{"t": 0}, {"t": 100}]), "too few samples"
    assert not review.sufficient([{"t": 0}, {"t": 50}, {"t": 99}]), "too short a span"
    assert not review.sufficient([])


def _images_redis(last_pass_ago=10, api=None):
    redis = FakeRedis()
    if last_pass_ago is not None:
        redis.hashes["images:meta"] = {"lastPassAt": str(int(time.time()) - last_pass_ago), "complete": "1"}
    if api is not None:
        redis.hashes["images:wc:shop/deployment/api"] = api
    return redis


def _encoded(*fields):
    """A rollup bucket as discovery writes it: unsigned varints in base64 without padding."""
    out = bytearray()
    for value in fields:
        while value >= 0x80:
            out.append(value & 0x7F | 0x80)
            value >>= 7
        out.append(value)
    return base64.b64encode(bytes(out)).decode().rstrip("=")


def _rollup(cpu_p95=50, mem_p95_kib=1024, samples=60):
    return _encoded(3600, samples, 1, 40, cpu_p95, 60, 900, mem_p95_kib, 2000)


NEW_HOURS = "images:ru:h:docker.io/library/nginx|sha256:new|shop|deployment|api|api"
OLD_HOURS = "images:ru:h:docker.io/library/nginx|sha256:old|shop|deployment|api|api"


def _usage_redis(sample_ago=10, hours=None, earlier=None):
    record = {"container": "api", "repository": "docker.io/library/nginx", "digest": "sha256:new", "prevDigest": "sha256:old"}
    redis = _images_redis(api={"c/api": json.dumps(record), "c/unnamed": json.dumps({"digest": "sha256:new"})})
    if sample_ago is not None:
        redis.hashes["images:ru:meta"] = {"lastSampleAt": str(int(time.time()) - sample_ago)}
    redis.hashes[NEW_HOURS] = hours or {}
    redis.hashes[OLD_HOURS] = earlier or {}
    return redis


def test_usage_reads_the_rollups_of_the_current_and_the_earlier_digest(monkeypatch):
    # Skipped: a field that is no hour, no base64, a cut varint, too few fields, an hour without a reading.
    hours = {"100": _rollup(50, 1024), "101": _rollup(70, 2048), "bad": _rollup(), "102": "%%%", "103": "gA",
             "104": _encoded(1, 2), "105": _rollup(samples=0)}
    redis = _usage_redis(hours=hours, earlier={"99": _rollup(10, 512), "100": _rollup(999, 9999)})
    inputs, _ = _gather(redis=redis)
    assert "U" in inputs.complete
    assert inputs.usage == {("shop-db", "statefulset/db"): [], ("shop", "deployment/api"): [
        {"t": 99 * 3600, "containers": {"api": {"cpu_m": 10, "mem_b": 512 * 1024}}},
        {"t": 100 * 3600, "containers": {"api": {"cpu_m": 50, "mem_b": 1024 * 1024}}},
        {"t": 101 * 3600, "containers": {"api": {"cpu_m": 70, "mem_b": 2048 * 1024}}}]}
    monkeypatch.setattr(review, "USAGE_SAMPLES_MAX", 2)
    inputs, _ = _gather(redis=redis)
    assert [s["t"] for s in inputs.usage[("shop", "deployment/api")]] == [100 * 3600, 101 * 3600]


class _FailingRollups(FakeRedis):
    async def hgetall(self, name):
        if name.startswith("images:ru:h:"):
            raise RedisError("NOPERM")
        return await super().hgetall(name)


def _failing_rollups():
    redis = _FailingRollups()
    redis.hashes = _usage_redis().hashes
    return redis


@pytest.mark.parametrize("redis", [
    _usage_redis(sample_ago=None),  # the sampler never ran (or is off)
    _usage_redis(sample_ago=901),  # its last sample is stale
    _usage_redis(sample_ago=-10**12),  # far ahead of this clock
    _failing_rollups(),
], ids=["missing", "stale", "future", "redis error"])
def test_usage_stays_incomplete_without_a_fresh_sample(redis):
    inputs, _ = _gather(redis=redis)
    assert "U" not in inputs.complete
    assert "I" in inputs.complete
    assert "W" in inputs.complete


def test_usage_is_not_read_without_the_image_records():
    redis = _usage_redis()
    del redis.hashes["images:meta"]
    inputs, _ = _gather(redis=redis)
    assert "U" not in inputs.complete
    assert inputs.usage == {}


def test_gather_reads_the_fresh_verdicts_of_each_reviewed_workload():
    fresh = {"container": "api", "at": int(time.time()) - 60, "memory": {"outcome": "higher"}}
    redis = _images_redis(api={})
    redis.hashes["images:cmp:shop/deployment/api"] = {
        "api": json.dumps(fresh), "old": json.dumps({**fresh, "at": int(time.time()) - 4 * 3600}),
        "undated": json.dumps({"container": "x"}), "garbled": "{"}
    inputs, _ = _gather(redis=redis)
    assert inputs.comparisons == {("shop", "deployment/api"): [fresh], ("shop-db", "statefulset/db"): []}


def test_selector_string_and_service_probe_skips():
    assert review.selector_string(None) == ""
    assert review.selector_string({"matchExpressions": [{"key": "a", "operator": "NotIn", "values": ["x"]},
                                                        {"key": "b", "operator": "Exists"},
                                                        {"key": "c", "operator": "Bogus"}]}) == "a notin (x),b"
    # A selector-less (or unknown) Service is never probed.
    inputs, api = _gather(Api(services=[{"metadata": {"name": "api"}, "spec": {}}]))
    assert inputs.selector_pods == {}
    assert inputs.gets == 12
    inputs, _ = _gather(app=_app(services=(("infra", "x"), ("shop", "gone"))))
    assert inputs.selector_pods == {}


def test_gather_reads_the_image_records_of_each_reviewed_workload():
    good = {"container": "api", "tag": "1.27", "newer": {"tag": "1.29", "workloads": 2}}
    redis = _images_redis(api={"c/api": json.dumps(good), "i/big": json.dumps({"x": "y" * 8192}),
                               "c/garbled": "{not json", "c/list": "[1]"})
    inputs, _ = _gather(redis=redis)
    assert "I" in inputs.complete
    # Oversized and garbled values are skipped; the workload without a key has nothing to report.
    assert inputs.images == {("shop", "deployment/api"): [good], ("shop-db", "statefulset/db"): []}


class _FailingHashes(FakeRedis):
    async def hgetall(self, name):
        raise RedisError("NOPERM")


@pytest.mark.parametrize("redis", [
    _images_redis(last_pass_ago=None),  # the collector never ran (or is off)
    _images_redis(last_pass_ago=1801),  # its last pass is stale: off or failing
    _images_redis(last_pass_ago=-10**12),  # far ahead of this clock
], ids=["missing", "stale", "future"])
def test_gather_leaves_images_incomplete_without_a_fresh_pass(redis):
    inputs, _ = _gather(redis=redis)
    assert "I" not in inputs.complete


def test_gather_leaves_images_incomplete_on_a_bad_meta_or_a_redis_error():
    redis = _images_redis()
    redis.hashes["images:meta"]["lastPassAt"] = "-5"
    assert "I" not in _gather(redis=redis)[0].complete
    redis = _FailingHashes()
    redis.hashes["images:meta"] = {"lastPassAt": str(int(time.time()))}
    inputs, _ = _gather(redis=redis)
    assert "I" not in inputs.complete
    assert "W" in inputs.complete


NGINX = "docker.io/library/nginx"


def _summary(critical=1, high=2, fixable=1, **over):
    findings = {"total": critical + high, "counts": {"critical": critical, "high": high},
                "fixable": {"critical": fixable, "high": 0}}
    # The scanner's own repository for the digest, in a namespace nobody may see.
    return json.dumps({"repository": "hidden.example.com/secret", "state": "scanned", "dbUpdatedAt": 500,
                       "findings": findings, **over})


def _version(digest, *namespaces):
    return json.dumps({"digest": digest, "tags": ["1.29"], "workloads": [{"namespace": n} for n in namespaces]})


def _scans_redis(checked_ago=10, conf=None, summaries=None, versions=None):
    redis = _usage_redis()
    if checked_ago is not None:
        redis.hashes["images:scanmeta"] = {"dbCheckedAt": str(int(time.time()) - checked_ago)}
    if conf is not None:
        redis.store["images:scanconf"] = conf
    redis.hashes["images:vuln"] = summaries or {}
    redis.hashes[f"images:repo:{NGINX}"] = versions or {}
    return redis


def test_scans_are_read_for_each_version_and_never_carry_the_scanners_repository():
    redis = _scans_redis(conf='{"enabled": true}', summaries={
        "sha256:new": _summary(), "sha256:old": _summary(osEndOfLife=True), "sha256:other": _summary(0, 0, 0),
        "sha256:hidden": _summary(0, 0, 0), "sha256:unrelated": _summary()},
        versions={"a": _version("sha256:other", "kube-x", "shop"), "b": _version("sha256:hidden", "infra"),
                  "c": _version("sha256:gone"), "d": _version(7, "shop"), "e": '{"digest": "sha256:x"}', "f": "{"})
    inputs, _ = _gather(redis=redis)
    assert "V" in inputs.complete
    assert inputs.scans == {"sha256:new": review.Scan(1, 2, 1, 500, False), "sha256:old": review.Scan(1, 2, 1, 500, True),
                            "sha256:other": review.Scan(0, 0, 0, 500, False)}
    assert [v["digest"] for v in inputs.versions[NGINX]] == ["sha256:other"]
    assert "hidden.example.com" not in repr(inputs)


@pytest.mark.parametrize("raw", [
    None,
    "{",
    _summary(state="failed", reason="timeout"),
    _summary(state="unsupported"),
    _summary(state="failed", findings=None),
    _summary(findings=None),
    _summary(findings={"counts": {}}),
    _summary(critical=0, high=0, dbUpdatedAt="500"),
])
def test_a_version_without_a_usable_scan_has_no_counts(raw):
    inputs, _ = _gather(redis=_scans_redis(summaries={} if raw is None else {"sha256:new": raw}))
    assert "V" in inputs.complete
    assert inputs.scans == {}


class _FailingSummaries(FakeRedis):
    async def hmget(self, name, keys):
        raise RedisError("NOPERM")


def _failing_summaries():
    redis, healthy = _FailingSummaries(), _scans_redis()
    redis.hashes = healthy.hashes
    return redis


@pytest.mark.parametrize("redis", [
    _scans_redis(checked_ago=None),  # the scanner never ran
    _scans_redis(checked_ago=8 * 86400 + 60),  # it was removed
    _scans_redis(conf='{"enabled": false}'),
    _failing_summaries(),
], ids=["missing", "stale", "off", "redis error"])
def test_scans_stay_incomplete_without_a_live_scanner(redis):
    inputs, _ = _gather(redis=redis)
    assert "V" not in inputs.complete
    assert "I" in inputs.complete
    assert inputs.scans == {}


def test_scans_of_workloads_without_records_read_no_summary():
    redis = _failing_summaries()
    redis.hashes["images:wc:shop/deployment/api"] = {}
    inputs, _ = _gather(redis=redis)
    assert "V" in inputs.complete


def test_invalid_production_pattern_fails_import():
    env = {**os.environ, "ANALYZER_PRODUCTION_PATTERN": "(unclosed"}
    code = "import core.config"
    proc = subprocess.run([sys.executable, "-c", code], cwd=os.path.join(HERE, ".."), env=env, capture_output=True)
    assert proc.returncode != 0
    assert b"ANALYZER_PRODUCTION_PATTERN" not in proc.stdout
    ok = subprocess.run([sys.executable, "-c", code], cwd=os.path.join(HERE, ".."),
                        env={**os.environ, "ANALYZER_PRODUCTION_PATTERN": "^live$"}, capture_output=True)
    assert ok.returncode == 0
