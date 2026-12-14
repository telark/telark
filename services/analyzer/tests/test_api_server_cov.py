"""Coverage for api_server.py: status probes, the analyzer routes and the SSE stream.

Run: pytest tests/test_api_server_cov.py
"""

import asyncio
import importlib
import os
from contextlib import asynccontextmanager
import sys
from types import SimpleNamespace

import httpx
import pytest
from fastapi import HTTPException
from fastapi.responses import StreamingResponse
from fastapi.routing import APIRoute
from fastapi.testclient import TestClient
from redis import ConnectionError as RedisConnectionError
from redis import RedisError

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from analysis.insights import InsightStore  # noqa: E402
from api import api_server as A  # noqa: E402
from api import authz  # noqa: E402
from core import exporter  # noqa: E402
from core.constants import (  # noqa: E402
    ANALYZE_PATH,
    EVENTS_PATH,
    RUNTIME_MODELS_PATH,
    RUNTIME_PATH,
    RUNTIME_PULL_PATH,
    RUNTIME_VALIDATE_PATH,
    STATUS_LIVE_PATH,
    STATUS_READY_PATH,
    TRIAGE_PATH,
)
from core.events import Broadcaster  # noqa: E402
from core.exporter import AppNotFound, ExporterUnavailable  # noqa: E402
from core.models import AnalyzerConfig, AppInsights, Insight  # noqa: E402
from fakes import FakeOllama, FakeRedis, dns_error  # noqa: E402
from providers import runtime as runtime_module  # noqa: E402
from providers.runtime import Runtime  # noqa: E402

NS, NAME = "shop", "api"
ANALYZE = "/api/v1/insights/applications/shop/api/analyze"
EVENTS = "/api/v1/insights/events"
RUNTIME = "/api/v1/insights/runtime"
VALIDATE = "/api/v1/insights/runtime/validate"
PULL = "/api/v1/insights/runtime/pull"
MODELS = "/api/v1/insights/runtime/models"
STREAM = "insights:jobs"
APP = {"name": NAME, "namespaces": {"items": [{"name": NS}]}, "history": {"generation": 7}}


def _allow():
    return None


def _env(monkeypatch, *, enabled=True, excluded=(), app=None, state="ready", mode="deep",
         session_cookie="telark_session"):
    fake = FakeRedis()
    api = A.create_app(fake, session_cookie=session_cookie)
    s = api.state
    s.store = InsightStore(fake)
    s.broadcaster = Broadcaster()
    s.exporter_client = None
    ollama = FakeOllama()
    s.runtime = Runtime(ollama.client(), s.broadcaster, mode=mode)
    s.runtime.status.state = state
    s.runtime.status.model = "qwen3:4b"
    monkeypatch.setattr(exporter, "_current", AnalyzerConfig(enabled=enabled, excludedNamespaces=list(excluded)))
    calls = []

    async def get_application(client, name):
        calls.append(name)
        if isinstance(app, Exception):
            raise app
        return APP if app is None else app

    monkeypatch.setattr(exporter, "get_application", get_application)
    for route in api.routes:
        for dep in getattr(route, "dependencies", []):
            api.dependency_overrides[dep.dependency] = _allow
    # The dashboard's header, which a change needs once its session rides in the cookie.
    client = TestClient(api, headers={"X-Requested-With": "XMLHttpRequest"})
    return SimpleNamespace(api=api, fake=fake, state=s, ollama=ollama, client=client, exporter_calls=calls)


def _code(r):
    return r.json()["data"]["code"]


def _drain(sub):
    out = []
    while not sub.queue.empty():
        out.append(sub.queue.get_nowait())
    return out


def _doc(env) -> AppInsights:
    return asyncio.run(env.state.store.get(NS, NAME))


def _xlen(env) -> int:
    return asyncio.run(env.fake.xlen(STREAM))


def _endpoint(api, path):
    return next(r.endpoint for r in api.routes if getattr(r, "path", "") == path)


# ---- probes ------------------------------------------------------------------
def test_live_always_200():
    fake = FakeRedis()
    fake.ping_error = RedisConnectionError("down")
    r = TestClient(A.create_app(fake)).get(STATUS_LIVE_PATH)
    assert r.status_code == 200
    assert r.json() == {"status": "alive", "service": "analyzer-service"}


def test_ready_200_when_redis_answers():
    r = TestClient(A.create_app(FakeRedis())).get(STATUS_READY_PATH)
    assert r.status_code == 200
    assert r.json() == {"status": "ready", "service": "analyzer-service"}


def test_ready_503_when_ping_fails():
    fake = FakeRedis()
    fake.ping_error = RedisConnectionError("down")
    r = TestClient(A.create_app(fake)).get(STATUS_READY_PATH)
    assert r.status_code == 503
    assert r.json()["status"] == "not_ready"


def test_ready_503_when_ping_hangs(monkeypatch):
    class Hanging:
        async def ping(self):
            await asyncio.sleep(1)

    monkeypatch.setattr(A, "READY_PING_TIMEOUT_S", 0.01)
    assert TestClient(A.create_app(Hanging())).get(STATUS_READY_PATH).status_code == 503


# ---- route requirements --------------------------------------------------------
def test_route_requirements(monkeypatch):
    def recording_any(*requirements):
        async def dependency():
            return None

        dependency.requirement = requirements
        return dependency

    monkeypatch.setattr(A, "require_any", recording_any)
    api = A.create_app(FakeRedis())
    got = {}
    for route in api.routes:
        if not isinstance(route, APIRoute):
            continue
        if route.path in (STATUS_LIVE_PATH, STATUS_READY_PATH):
            assert route.dependencies == []
            continue
        (dep,) = route.dependencies
        for method in route.methods:
            got[(method, route.path)] = dep.dependency.requirement

    read = (("insights", "ReadOnly", None), ("settings", "Owner", None))
    want = {
        ("POST", "/api/v1/insights/applications/{namespace}/{name}/analyze"): (
            ("insights", "Contributor", "analyzeinsights"),),
        ("GET", "/api/v1/insights/events"): read,
        ("GET", "/api/v1/insights/runtime"): read,
        ("GET", "/api/v1/insights/runtime/models"): read,
        ("POST", "/api/v1/insights/runtime/validate"): (("settings", "Owner", "controlainsights"),),
        ("POST", "/api/v1/insights/runtime/pull"): (("settings", "Owner", "controlainsights"),),
        ("POST", "/api/v1/insights/applications/{namespace}/{name}/insights/{id}/triage"): (
            ("insights", "Contributor", "triageinsights"),),
    }
    assert got == want == A.ROUTE_REQUIREMENTS
    assert not any("token" in getattr(route, "path", "").lower() for route in api.routes)


def test_insights_scope_matrix(monkeypatch):
    guards = A.create_app(FakeRedis()).state.guards
    analyze, triage = ("POST", ANALYZE_PATH), ("POST", TRIAGE_PATH)
    events, runtime, models = ("GET", EVENTS_PATH), ("GET", RUNTIME_PATH), ("GET", RUNTIME_MODELS_PATH)
    validate, pull = ("POST", RUNTIME_VALIDATE_PATH), ("POST", RUNTIME_PULL_PATH)
    no_analyze, no_triage = ["insights.analyzeinsights.deny"], ["insights.triageinsights.deny"]
    cases = [
        ("applications only", ("applications", "Admin", []), set()),
        ("insights reader", ("insights", "ReadOnly", []), {events, runtime, models}),
        ("insights contributor", ("insights", "Contributor", []), {analyze, triage, events, runtime, models}),
        ("settings owner", ("settings", "Owner", []), {events, runtime, models, validate, pull}),
        ("admin via ALL", ("ALL", "Admin", []), set(guards)),
        ("insights admin denied analyze", ("insights", "Admin", no_analyze), {triage, events, runtime, models}),
        ("insights admin denied triage", ("insights", "Admin", no_triage), {analyze, events, runtime, models}),
        ("ALL admin denied analyze", ("ALL", "Admin", no_analyze), set(guards) - {analyze}),
    ]
    for name, (scope, level, rules), want in cases:
        async def resolve(_token, scope=scope, level=level, rules=rules):
            return "u", [{"status": "Active", "isExpired": False,
                          "scopes": [{"scope": scope, "level": level, "rules": rules}]}]

        monkeypatch.setattr(authz, "_resolve", resolve)
        allowed = set()
        for key, guard in guards.items():
            try:
                asyncio.run(guard(session_token="t"))
                allowed.add(key)
            except HTTPException as e:
                assert e.status_code == 403, name
        assert allowed == want, name


def test_denyable_rule_blocks_owner(monkeypatch):
    env = _env(monkeypatch)
    env.api.dependency_overrides.clear()
    rules = []

    async def owner(_token):
        return "u1", [{"status": "Active", "isExpired": False,
                       "scopes": [{"scope": "settings", "level": "Owner", "rules": rules}]}]

    monkeypatch.setattr(authz, "_resolve", owner)
    headers = {"X-Session-Token": "t"}
    assert env.client.post(VALIDATE, json={"model": "qwen3:4b"}, headers=headers).status_code == 200

    rules.append("settings.controlainsights.deny")
    r = env.client.post(VALIDATE, json={"model": "qwen3:4b"}, headers=headers)
    assert r.status_code == 403
    assert r.json() == {"status": 403, "operation": "Error", "message": "you do not have permission to perform this action"}
    assert env.client.post(PULL, json={"model": "qwen3:4b"}, headers=headers).status_code == 403


def test_errors_use_the_envelope(monkeypatch):
    env = _env(monkeypatch)
    r = env.client.post(VALIDATE, json={})
    assert r.status_code == 400
    assert r.json() == {"status": 400, "operation": "Error", "data": {"code": "invalid_request"}}

    env.api.dependency_overrides.clear()
    r = env.client.post(ANALYZE)
    assert r.status_code == 401
    assert r.json() == {"status": 401, "operation": "Error", "message": "a session token is required"}


# ---- analyze -----------------------------------------------------------------------
def test_analyze_disabled_409(monkeypatch):
    env = _env(monkeypatch, enabled=False)
    r = env.client.post(ANALYZE)
    assert r.status_code == 409
    assert r.json() == {"status": 409, "operation": "Error", "data": {"code": "analyzer_disabled"}}
    assert _xlen(env) == 0


def test_analyze_excluded_namespace_404(monkeypatch):
    env = _env(monkeypatch, excluded=[NS])
    r = env.client.post(ANALYZE)
    assert r.status_code == 404
    assert _code(r) == "app_not_found"
    assert env.exporter_calls == []
    assert _xlen(env) == 0


@pytest.mark.parametrize("path, app, state, status, code", [
    ("/api/v1/insights/applications/Shop/api/analyze", None, "ready", 400, "invalid_app"),
    ("/api/v1/insights/applications/shop/api_v2/analyze", None, "ready", 400, "invalid_app"),
    (ANALYZE, AppNotFound(NAME), "ready", 404, "app_not_found"),
    (ANALYZE, {"namespaces": {"items": [{"name": "other"}]}}, "ready", 404, "app_not_found"),
    (ANALYZE, {}, "ready", 404, "app_not_found"),
    (ANALYZE, None, "absent", 503, "runtime_absent"),
    (ANALYZE, None, "pulling", 503, "runtime_pulling"),
    (ANALYZE, ExporterUnavailable(500), "ready", 503, "storage_unavailable"),
])
def test_analyze_rejects(monkeypatch, path, app, state, status, code):
    env = _env(monkeypatch, app=app, state=state)
    r = env.client.post(path)
    assert r.status_code == status
    assert _code(r) == code
    assert _xlen(env) == 0
    assert _doc(env).version == 0


@pytest.mark.parametrize("state", ["absent", "unreachable", "model_missing", "pulling", "unsupported"])
def test_analyze_fast_mode_accepts_unready_runtime(monkeypatch, state):
    # Rules need no model: the run writes rule cards and narrates only once the runtime is ready.
    env = _env(monkeypatch, state=state, mode="fast")
    r = env.client.post(ANALYZE)
    assert r.status_code == 202
    assert r.json()["data"]["status"] == "queued"
    assert _xlen(env) == 1


def test_analyze_deep_mode_503_when_unready(monkeypatch):
    env = _env(monkeypatch, state="model_missing", mode="deep")
    r = env.client.post(ANALYZE)
    assert r.status_code == 503
    assert _code(r) == "runtime_model_missing"
    assert _xlen(env) == 0


def test_analyze_queued_202(monkeypatch):
    env = _env(monkeypatch)
    sub = env.state.broadcaster.subscribe({"shop/api"})
    other = env.state.broadcaster.subscribe({"shop/web"})

    r = env.client.post(ANALYZE)

    assert r.status_code == 202
    run_id = r.json()["data"]["runId"]
    assert r.json() == {"status": 202, "operation": "Success", "data": {"runId": run_id, "status": "queued"}}
    assert _xlen(env) == 1
    assert env.fake.streams[STREAM] == [
        (run_id, {"namespace": NS, "name": NAME, "trigger": "manual", "generation": "7"})]
    doc = _doc(env)
    assert _drain(sub) == [
        ("analysis.queued", {"runId": run_id, "trigger": "manual", "version": doc.version, "app": "shop/api"})]
    assert _drain(other) == []


def test_analyze_writes_queued_last_run(monkeypatch):
    env = _env(monkeypatch)
    card = Insight(id="c1", subject="deployment/api", status="open")
    asyncio.run(env.state.store.put(NS, NAME, AppInsights(insights=[card], version=3)))

    run_id = env.client.post(ANALYZE).json()["data"]["runId"]

    doc = _doc(env)
    assert doc.version == 4
    assert doc.insights == [card]
    last = doc.lastRun
    assert (last.status, last.trigger, last.runId) == ("queued", "manual", run_id)
    assert last.queuedAt
    assert not last.startedAt


def test_analyze_queued_even_when_the_stamp_fails(monkeypatch):
    env = _env(monkeypatch)
    sub = env.state.broadcaster.subscribe({"shop/api"})

    async def broken(*_args):
        raise RedisConnectionError("down")

    monkeypatch.setattr(env.state.store, "update", broken)
    r = env.client.post(ANALYZE)
    assert r.status_code == 202
    assert r.json()["data"]["status"] == "queued"
    assert _xlen(env) == 1
    assert _drain(sub) == []


def test_analyze_cooldown_429(monkeypatch):
    env = _env(monkeypatch)
    assert env.client.post(ANALYZE).status_code == 202
    r = env.client.post(ANALYZE)
    assert r.status_code == 429
    assert _code(r) == "cooldown_active"
    assert _xlen(env) == 1


def test_analyze_queue_full_429(monkeypatch):
    env = _env(monkeypatch)
    for _ in range(100):
        asyncio.run(env.fake.xadd(STREAM, {"namespace": "x", "name": "y", "trigger": "incident", "generation": "1"}))
    r = env.client.post(ANALYZE)
    assert r.status_code == 429
    assert _code(r) == "queue_full"
    assert _xlen(env) == 100
    assert _doc(env).version == 0


def test_queue_full_counts_backlog_only(monkeypatch):
    env = _env(monkeypatch)
    store = env.state.store

    async def fill_and_ack():
        await env.fake.xgroup_create(STREAM, "analyzer", id="0", mkstream=True)
        for _ in range(100):
            await env.fake.xadd(STREAM, {"namespace": "x", "name": "y", "trigger": "incident", "generation": "1"})
        return [msg_id for _s, entries in await env.fake.xreadgroup("analyzer", "w", {STREAM: ">"}, count=100)
                for msg_id, _f in entries]

    delivered = asyncio.run(fill_and_ack())
    # Delivered but unacknowledged messages are backlog too.
    assert env.client.post(ANALYZE).status_code == 429

    async def ack_all():
        for msg_id in delivered:
            await store.ack_job(msg_id)

    asyncio.run(ack_all())
    assert _xlen(env) == 0
    assert env.client.post(ANALYZE).status_code == 202


def test_analyze_running_202_while_inflight(monkeypatch):
    env = _env(monkeypatch)
    env.fake.store["analyzer:inflight:shop:api"] = "5-1"
    r = env.client.post(ANALYZE)
    assert r.status_code == 202
    assert r.json()["data"] == {"runId": "5-1", "status": "running"}
    assert _xlen(env) == 0
    assert "analyzer:cooldown:manual:shop:api" not in env.fake.store


def test_analyze_queues_while_a_sweep_review_holds_the_app(monkeypatch):
    env = _env(monkeypatch)
    env.fake.store["analyzer:inflight:shop:api"] = "review-1790000000000"
    r = env.client.post(ANALYZE)
    # Not the review's id: a real run is queued, and the worker waits for the review to end.
    assert r.status_code == 202
    assert r.json()["data"]["status"] == "queued"
    assert r.json()["data"]["runId"] != "review-1790000000000"
    assert _xlen(env) == 1


def test_analyze_storage_unavailable_503(monkeypatch):
    env = _env(monkeypatch)

    async def down(*_args):
        raise RedisError("down")

    monkeypatch.setattr(env.fake, "xlen", down)
    r = env.client.post(ANALYZE)
    assert r.status_code == 503
    assert _code(r) == "storage_unavailable"


# ---- runtime, validate, pull ---------------------------------------------------------
def test_runtime_get(monkeypatch):
    env = _env(monkeypatch)
    monkeypatch.setattr(exporter, "refresh", lambda client: asyncio.sleep(0))
    monkeypatch.setattr("providers.runtime.OLLAMA_AUTO_PULL", False)  # no download of the newly saved model here
    monkeypatch.setattr(exporter, "_current", AnalyzerConfig(enabled=False, model="qwen3:4b"))
    r = env.client.get(RUNTIME)
    assert r.status_code == 200
    assert r.json() == {"status": 200, "operation": "Success",
                        "data": {"state": "ready", "model": "qwen3:4b", "reason": "", "mode": "deep",
                                 "autoPull": True, "enabled": False}}
    # A save in Settings shows on the next GET, not at the next config poll: ai.enabled (for insights
    # readers who cannot read the settings) and the saved model alike.
    monkeypatch.setattr(exporter, "_current", AnalyzerConfig(enabled=True, model="qwen3:1.7b"))
    data = env.client.get(RUNTIME).json()["data"]
    assert (data["enabled"], data["model"], data["state"]) == (True, "qwen3:1.7b", "model_missing")


def test_validate_codes(monkeypatch):
    env = _env(monkeypatch)

    r = env.client.post(VALIDATE, json={"model": "Bad Name"})
    assert r.status_code == 400
    assert _code(r) == "invalid_model_name"

    r = env.client.post(VALIDATE, json={"model": "qwen2.5:3b"})
    assert r.status_code == 404
    assert _code(r) == "model_not_installed"
    assert r.json()["data"]["license"] == "Qwen Research (non-commercial)"
    assert r.json()["data"]["warning"]

    r = env.client.post(VALIDATE, json={"model": "qwen3:4b"})
    assert r.status_code == 200
    assert r.json()["data"] == {"ok": True, "model": "qwen3:4b", "license": "Apache-2.0",
                                "licenseUrl": "https://www.apache.org/licenses/LICENSE-2.0", "category": 2, "aup": "",
                                "warning": "", "reason": "", "capabilities": ["completion", "tools"]}

    env.ollama.capabilities = ["completion"]
    r = env.client.post(VALIDATE, json={"model": "qwen3:4b"})
    assert r.status_code == 422
    assert _code(r) == "model_lacks_tools"
    assert r.json()["data"]["capabilities"] == ["completion"]

    env.ollama.overrides["/api/tags"] = httpx.Response(500, json={"error": "boom"})
    r = env.client.post(VALIDATE, json={"model": "qwen3:4b"})
    assert r.status_code == 503
    assert _code(r) == "runtime_unreachable"

    env.ollama.overrides["/api/tags"] = dns_error()
    r = env.client.post(VALIDATE, json={"model": "qwen3:4b"})
    assert r.status_code == 503
    assert _code(r) == "runtime_absent"
    # validate never changes the runtime state.
    assert env.state.runtime.status.state == "ready"


def test_pull(monkeypatch):
    env = _env(monkeypatch)
    runtime = env.state.runtime
    started = []

    def start_pull(model):
        started.append(model)
        runtime.status.state, runtime.status.model = "pulling", model

    monkeypatch.setattr(runtime, "start_pull", start_pull)

    r = env.client.post(PULL, json={"model": "Bad Name"})
    assert r.status_code == 400
    assert _code(r) == "invalid_model_name"
    for model in ("llama3.1:405b", "codestral:22b", "qwen3:4b"):
        r = env.client.post(PULL, json={"model": model})
        assert r.status_code == 400
        assert _code(r) == "model_not_allowed"

    monkeypatch.setattr(A, "OLLAMA_AUTO_PULL", False)
    r = env.client.post(PULL, json={"model": "qwen2.5:7b"})
    assert r.status_code == 409
    assert _code(r) == "auto_pull_disabled"
    assert started == []

    monkeypatch.setattr(A, "OLLAMA_AUTO_PULL", True)
    r = env.client.post(PULL, json={"model": "qwen2.5:7b"})
    assert r.status_code == 202
    assert r.json()["data"] == {"state": "pulling", "model": "qwen2.5:7b", "reason": "", "mode": "deep",
                                "autoPull": True, "enabled": False}
    assert started == ["qwen2.5:7b"]


def test_pull_larger_than_the_volume_is_refused_before_it_starts(monkeypatch):
    env = _env(monkeypatch)
    started = []
    monkeypatch.setattr(env.state.runtime, "start_pull", started.append)
    # 4.7 GB plus the kept default never fit a 4Gi volume.
    monkeypatch.setattr(runtime_module, "RUNTIME_VOLUME_MIB", 4096)
    r = env.client.post(PULL, json={"model": "qwen2.5:7b"})
    assert r.status_code == 409
    assert _code(r) == "insufficient_disk"
    assert started == []

    monkeypatch.setattr(runtime_module, "RUNTIME_VOLUME_MIB", 6144)
    assert env.client.post(PULL, json={"model": "qwen2.5:7b"}).status_code == 202
    assert started == ["qwen2.5:7b"]


def test_runtime_models_lists_the_catalog_for_this_runtime(monkeypatch):
    env = _env(monkeypatch)
    monkeypatch.setattr(runtime_module, "RUNTIME_MEMORY_MIB", 1536)
    r = env.client.get(MODELS)
    assert r.status_code == 200
    data = r.json()["data"]
    assert data["managed"] is True
    assert [p["name"] for p in data["profiles"]] == ["tiny", "cpu4", "cpu8", "gpu"]
    rows = {m["tag"]: m for m in data["models"]}
    assert list(rows) == ["granite4:350m-h", "granite4:350m", "qwen3:1.7b", "qwen3:4b-instruct", "qwen3:4b",
                          "qwen2.5:7b"]
    assert rows["granite4:350m-h"] == {
        "tag": "granite4:350m-h", "publisher": "IBM", "tier": "lightweight", "status": "available",
        "license": {"name": "Apache-2.0", "url": "https://www.apache.org/licenses/LICENSE-2.0", "category": 2},
        "aup": "", "warning": "",
        "digest": "sha256:7145075ed3d6da48bd41cafd8bed8171936abe0ece819aa1e516fd98881aa6a4",
        "sizeBytes": 366000000, "memoryMiB": 995, "gpu": False, "capabilities": ["tools"],
        "note": "Default; CPU tiny", "installed": False, "digestMatches": None, "fit": "fits", "profile": "",
        "recommended": True,
    }
    assert rows["qwen3:4b"]["installed"] is True


def test_pull_while_pulling_returns_the_running_pull(monkeypatch):
    env = _env(monkeypatch, state="pulling")

    class Running:
        def done(self):
            return False

    env.state.runtime.pull_task = Running()
    r = env.client.post(PULL, json={"model": "qwen2.5:7b"})
    assert r.status_code == 202
    assert r.json()["data"]["model"] == "qwen3:4b"


# ---- events ----------------------------------------------------------------------------
def test_events_route_is_an_sse_stream(monkeypatch):
    env = _env(monkeypatch, excluded=["b"])
    resp = asyncio.run(_endpoint(env.api, EVENTS)(apps="a/x, b/y", session_token="t", user_id="u1"))
    assert isinstance(resp, StreamingResponse)
    assert resp.media_type == "text/event-stream"
    assert resp.headers["x-accel-buffering"] == "no"
    assert resp.headers["cache-control"] == "no-cache"
    (sub,) = env.state.broadcaster._subs
    assert (sub.apps, sub.user) == ({"a/x"}, "u1")


def test_events_route_caps_streams_per_user_and_rechecks_the_session(monkeypatch):
    env = _env(monkeypatch)
    rechecks = []
    monkeypatch.setattr(A, "event_stream", lambda b, sub, recheck: rechecks.append(recheck) or iter(()))
    endpoint = _endpoint(env.api, EVENTS)
    for _ in range(8):
        assert isinstance(asyncio.run(endpoint(apps="", session_token="t", user_id="u1")), StreamingResponse)
    r = asyncio.run(endpoint(apps="", session_token="t", user_id="u1"))
    assert r.status_code == 429
    assert b"too_many_streams" in r.body

    async def revoked(_token):
        raise HTTPException(401, "gone")

    monkeypatch.setattr(authz, "_resolve", revoked)
    recheck = rechecks[0]()
    with pytest.raises(HTTPException) as e:
        asyncio.run(recheck)
    assert e.value.status_code == 401


def test_event_stream_ends_once_the_session_is_refused():
    async def scenario(outcomes):
        b = Broadcaster()
        sub = b.subscribe(set())
        calls = []

        async def recheck():
            calls.append(1)
            outcome = outcomes[len(calls) - 1]
            if outcome:
                raise HTTPException(outcome, "x")

        stream = A.event_stream(b, sub, ping_s=0.01, recheck=recheck, recheck_s=0)
        out = [await anext(stream)]
        b.publish("runtime.changed", "", {})
        out.append(await anext(stream))
        out.append(await anext(stream))
        with pytest.raises(StopAsyncIteration):
            await anext(stream)
        return out, calls, b._subs

    # Allowed, then an auth outage (the stream stays open), then 403: the stream ends and unsubscribes.
    out, calls, subs = asyncio.run(scenario([None, 503, 403]))
    assert out == [": connected\n\n", 'event: runtime.changed\ndata: {}\n\n', ": ping\n\n"]
    assert len(calls) == 3
    assert not subs


def test_docs_and_schema_are_not_served():
    client = TestClient(A.create_app(FakeRedis()))
    for path in ("/docs", "/redoc", "/openapi.json"):
        assert client.get(path).status_code == 404


def test_cors_only_for_configured_origins():
    origin = {"Origin": "http://localhost:3000"}
    r = TestClient(A.create_app(FakeRedis(), cors_origins=[])).get(STATUS_LIVE_PATH, headers=origin)
    assert "access-control-allow-origin" not in r.headers
    r = TestClient(A.create_app(FakeRedis(), cors_origins=["http://localhost:3000"])).get(
        STATUS_LIVE_PATH, headers=origin)
    assert r.headers["access-control-allow-origin"] == "http://localhost:3000"


def test_cors_answers_credentials():
    r = TestClient(A.create_app(FakeRedis(), cors_origins=["http://localhost:3000"])).options(
        ANALYZE, headers={"Origin": "http://localhost:3000", "Access-Control-Request-Method": "POST",
                          "Access-Control-Request-Headers": "x-requested-with"})
    assert r.headers["access-control-allow-credentials"] == "true"
    assert "x-requested-with" in r.headers["access-control-allow-headers"].lower()


def test_session_cookie_and_csrf(monkeypatch):
    """x-ware's rule: the cookie stands in for X-Session-Token, a header wins, and a change that carries no header
    credential needs X-Requested-With."""
    seen = []

    async def resolve(token):
        seen.append(token)
        return "u1", [{"status": "Active", "scopes": [{"scope": "ALL", "level": "Admin"}]}]

    monkeypatch.setattr(authz, "_resolve", resolve)
    env = _env(monkeypatch)
    env.api.dependency_overrides.clear()
    bare = TestClient(env.api)
    bare.cookies.set("telark_session", "from-cookie")
    assert bare.get(RUNTIME).status_code == 200
    assert seen[-1] == "from-cookie"
    assert bare.get(RUNTIME, headers={"X-Session-Token": "from-header"}).status_code == 200
    assert seen[-1] == "from-header"
    refused = bare.post(VALIDATE, json={"model": "qwen3:4b"})
    assert refused.status_code == 403
    assert refused.json()["data"]["code"] == "csrf_header_missing"
    assert bare.post(VALIDATE, json={"model": "qwen3:4b"}, headers={"X-Requested-With": "XMLHttpRequest"}).status_code != 403
    assert bare.post(VALIDATE, json={"model": "qwen3:4b"}, headers={"X-Session-Token": "t"}).status_code != 403
    assert TestClient(env.api).post(VALIDATE, json={"model": "x"}).status_code == 403


def test_two_session_cookies_count_as_none(monkeypatch):
    """A sibling subdomain can plant a second session cookie, and servers differ on which they read: two are none."""
    env = _env(monkeypatch)
    env.api.dependency_overrides.clear()
    two = {"Cookie": "telark_session=real; telark_session=planted"}
    refused = TestClient(env.api).get(RUNTIME, headers=two)
    assert refused.status_code == 401
    assert refused.json()["data"]["code"] == "session_cookie_duplicate"
    assert TestClient(env.api).get(STATUS_LIVE_PATH, headers=two).status_code == 200


def test_host_prefixed_session_cookie(monkeypatch):
    """An https install reads only __Host-telark_session: a plain cookie alone is no session, and a plain one beside it
    (a sibling host's) is no duplicate."""
    seen = []

    async def resolve(token):
        seen.append(token)
        return "u1", [{"status": "Active", "scopes": [{"scope": "ALL", "level": "Admin"}]}]

    monkeypatch.setattr(authz, "_resolve", resolve)
    env = _env(monkeypatch, session_cookie="__Host-telark_session")
    env.api.dependency_overrides.clear()
    client = TestClient(env.api)
    assert client.get(RUNTIME, headers={"Cookie": "__Host-telark_session=host"}).status_code == 200
    assert seen == ["host"]
    assert client.get(RUNTIME, headers={"Cookie": "telark_session=plain"}).status_code == 401
    assert seen == ["host"]
    both = {"Cookie": "__Host-telark_session=host; telark_session=planted"}
    assert client.get(RUNTIME, headers=both).status_code == 200
    assert seen == ["host", "host"]


def test_session_cookie_name_follows_the_chart(monkeypatch):
    from core import config

    monkeypatch.setenv("SESSION_COOKIE_HOST_PREFIX", "true")
    assert importlib.reload(config).SESSION_COOKIE == "__Host-telark_session"
    monkeypatch.delenv("SESSION_COOKIE_HOST_PREFIX")
    assert importlib.reload(config).SESSION_COOKIE == "telark_session"


def test_redis_settings_follow_the_chart(monkeypatch):
    from core import config

    for name in ("REDIS_URL", "REDIS_USERNAME", "REDIS_TLS_ENABLED", "REDIS_TLS_CA_FILE"):
        monkeypatch.delenv(name, raising=False)
    monkeypatch.setenv("REDIS_HOST", "telark-valkey")
    monkeypatch.setenv("REDIS_PORT", "6379")
    plain = importlib.reload(config)
    assert (plain.REDIS_URL, plain.REDIS_USERNAME, plain.REDIS_TLS_ENABLED, plain.REDIS_TLS_CA_FILE) == (
        "redis://telark-valkey:6379", None, False, None)
    monkeypatch.setenv("REDIS_USERNAME", "analyzer")
    monkeypatch.setenv("REDIS_TLS_ENABLED", "true")
    monkeypatch.setenv("REDIS_TLS_CA_FILE", "/etc/telark/redis-tls/ca.crt")
    secured = importlib.reload(config)
    assert (secured.REDIS_URL, secured.REDIS_USERNAME, secured.REDIS_TLS_ENABLED, secured.REDIS_TLS_CA_FILE) == (
        "rediss://telark-valkey:6379", "analyzer", True, "/etc/telark/redis-tls/ca.crt")
    monkeypatch.setenv("REDIS_URL", "rediss://valkey.example.com:6380")
    assert importlib.reload(config).REDIS_URL == "rediss://valkey.example.com:6380"
    for name in ("REDIS_URL", "REDIS_USERNAME", "REDIS_TLS_ENABLED", "REDIS_TLS_CA_FILE", "REDIS_HOST", "REDIS_PORT"):
        monkeypatch.delenv(name)
    importlib.reload(config)


def test_cors_keeps_exact_origins_only(monkeypatch):
    from core import config

    monkeypatch.setenv("CORS_ALLOWED_ORIGINS", "*,https://*,https://*.example.com, http://localhost:3000 ")
    assert importlib.reload(config).CORS_ALLOWED_ORIGINS == ["http://localhost:3000"]
    monkeypatch.delenv("CORS_ALLOWED_ORIGINS")
    importlib.reload(config)


def test_parse_apps_like_discovery():
    assert A.parse_apps("", []) == set()
    assert A.parse_apps(" a/x , ,b/y,noslash,c/d/e ", []) == {"a/x", "b/y", "c/d/e"}
    assert A.parse_apps("a/x,b/y", ["b"]) == {"a/x"}


def test_events_filters_excluded_apps():
    async def scenario():
        b = Broadcaster()
        sub = b.subscribe(A.parse_apps("a/x,b/y", ["b"]))
        stream = A.event_stream(b, sub, ping_s=0.01)
        assert await anext(stream) == ": connected\n\n"

        b.publish("insight.created", "b/y", {"id": "1", "version": 2, "status": "open"})
        b.publish("insight.created", "a/x", {"id": "2", "version": 3, "status": "open"})
        b.publish("runtime.changed", "", {"state": "ready", "model": "m", "reason": ""})

        assert await anext(stream) == (
            'event: insight.created\ndata: {"id": "2", "version": 3, "status": "open", "app": "a/x"}\n\n')
        assert await anext(stream) == (
            'event: runtime.changed\ndata: {"state": "ready", "model": "m", "reason": ""}\n\n')
        assert await anext(stream) == ": ping\n\n"
        # A ping does not end the stream: the next event still arrives.
        b.publish("resync", "a/x", {})
        assert await anext(stream) == 'event: resync\ndata: {"app": "a/x"}\n\n'

        await stream.aclose()
        b.publish("runtime.changed", "", {})
        assert sub.queue.empty()

    asyncio.run(scenario())


# ---- triage (S11) ------------------------------------------------------------------------------------------------
TRIAGE = "/api/v1/insights/applications/shop/api/insights/{}/triage"
TRIAGE_KEY = ("POST", "/api/v1/insights/applications/{namespace}/{name}/insights/{id}/triage")


def _triage_env(monkeypatch, user="u1", **kw):
    env = _env(monkeypatch, **kw)
    env.api.dependency_overrides[env.api.state.guards[TRIAGE_KEY]] = lambda: user
    rec = Insight(id="r1", kind="reliability", subject="deployment/api", status="open", category="recommendation",
                  reason="reliability.no_pdb", params={"workload": "api"})
    incident = Insight(id="i1", kind="oom", subject="deployment/api", status="open", category="incident")
    resolved = Insight(id="i2", kind="oom", subject="deployment/web", status="resolved", category="incident")
    asyncio.run(env.state.store.put(NS, NAME, AppInsights(insights=[rec, incident, resolved], version=5)))
    env.sub = env.state.broadcaster.subscribe({"shop/api"})
    return env


def test_triage_ok_publishes_updated(monkeypatch):
    env = _triage_env(monkeypatch)
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"})
    assert r.status_code == 200
    card = r.json()["data"]
    assert card["id"] == "r1"
    assert card["triage"]["state"] == "dismissed"
    assert card["triage"]["by"] == "u1"
    doc = _doc(env)
    assert doc.version == 6
    assert doc.insights[0].triage.state == "dismissed"
    assert _drain(env.sub) == [("insight.updated", {"id": "r1", "version": 6, "status": "open", "app": "shop/api"})]
    # The same action again changes nothing: 200, no write, no event.
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"})
    assert r.status_code == 200
    assert _doc(env).version == 6
    assert _drain(env.sub) == []
    # Acknowledge an incident, then reopen it.
    assert env.client.post(TRIAGE.format("i1"), json={"action": "acknowledge"}).json()["data"]["triage"]["state"] == (
        "acknowledged")
    assert "triage" not in env.client.post(TRIAGE.format("i1"), json={"action": "reopen"}).json()["data"]
    # Works while the analyzer is disabled: it only writes the card.
    env = _triage_env(monkeypatch, enabled=False)
    assert env.client.post(TRIAGE.format("r1"), json={"action": "acknowledge"}).status_code == 200


def test_triage_readonly_403(monkeypatch):
    env = _triage_env(monkeypatch)
    env.api.dependency_overrides.clear()

    async def readonly(_token):
        return "u2", [{"status": "Active", "isExpired": False,
                       "scopes": [{"scope": "insights", "level": "ReadOnly"}]}]

    monkeypatch.setattr(authz, "_resolve", readonly)
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"}, headers={"X-Session-Token": "t"})
    assert r.status_code == 403
    assert _doc(env).insights[0].triage is None

    async def contributor(_token):
        return "u3", [{"status": "Active", "isExpired": False,
                       "scopes": [{"scope": "insights", "level": "Contributor"}]}]

    monkeypatch.setattr(authz, "_resolve", contributor)
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"}, headers={"X-Session-Token": "t"})
    assert r.status_code == 200, "the userID comes from auth-service"
    assert r.json()["data"]["triage"]["by"] == "u3", "the userID comes from auth-service"


def test_triage_unknown_id_404(monkeypatch):
    env = _triage_env(monkeypatch)
    r = env.client.post(TRIAGE.format("nope"), json={"action": "acknowledge"})
    assert (r.status_code, _code(r)) == (404, "insight_not_found")
    # An app never analyzed has no card at all.
    env.fake.store.clear()
    r = env.client.post(TRIAGE.format("r1"), json={"action": "acknowledge"})
    assert (r.status_code, _code(r)) == (404, "insight_not_found")


def test_triage_invalid_state_409(monkeypatch):
    env = _triage_env(monkeypatch)
    r = env.client.post(TRIAGE.format("i1"), json={"action": "dismiss"})
    assert (r.status_code, _code(r)) == (409, "invalid_triage")
    r = env.client.post(TRIAGE.format("i2"), json={"action": "acknowledge"})
    assert (r.status_code, _code(r)) == (409, "invalid_triage")
    assert _doc(env).version == 5


def test_triage_bad_body_400(monkeypatch):
    env = _triage_env(monkeypatch)
    for body in ({"action": "snooze"}, {}, None):
        r = env.client.post(TRIAGE.format("r1"), json=body)
        assert (r.status_code, _code(r)) == (400, "invalid_request")
    r = env.client.post("/api/v1/insights/applications/Shop/api/insights/r1/triage", json={"action": "reopen"})
    assert (r.status_code, _code(r)) == (400, "invalid_app")


def test_triage_excluded_namespace_404(monkeypatch):
    env = _triage_env(monkeypatch, excluded=["shop"])
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"})
    assert (r.status_code, _code(r)) == (404, "app_not_found")
    assert env.exporter_calls == []
    for app in (AppNotFound("api"), {**APP, "namespaces": {"items": [{"name": "other"}]}}):
        env = _triage_env(monkeypatch, app=app)
        r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"})
        assert (r.status_code, _code(r)) == (404, "app_not_found")


def test_triage_storage_unavailable_503(monkeypatch):
    env = _triage_env(monkeypatch, app=ExporterUnavailable(503))
    r = env.client.post(TRIAGE.format("r1"), json={"action": "dismiss"})
    assert (r.status_code, _code(r)) == (503, "storage_unavailable")


# ---- request body limit ------------------------------------------------------------------------------------------
def test_body_over_the_limit_is_refused_before_the_session_check(monkeypatch):
    env = _env(monkeypatch)
    env.api.dependency_overrides.clear()
    big = b'{"model": "' + b"a" * (64 * 1024) + b'"}'
    r = env.client.post(VALIDATE, content=big, headers={"Content-Type": "application/json"})
    assert r.status_code == 413
    assert r.json()["message"] == "request body too large"
    r = env.client.post(VALIDATE, content=b"{}", headers={"Content-Length": "nope"})
    assert r.status_code == 413


def test_chunked_body_over_the_limit_is_cut_while_streaming(monkeypatch):
    env = _env(monkeypatch)

    def chunks():
        yield b'{"model": "'
        for _ in range(80):
            yield b"a" * 1024
        yield b'"}'

    r = env.client.post(VALIDATE, content=chunks(), headers={"Content-Type": "application/json"})
    assert "content-length" not in r.request.headers
    assert r.status_code == 413
    assert r.json()["message"] == "request body too large"


def test_model_name_length_is_bounded(monkeypatch):
    env = _env(monkeypatch)
    r = env.client.post(VALIDATE, json={"model": "a" * 129})
    assert r.status_code == 400
    assert _code(r) == "invalid_request"


def test_lifespan_passes_through_the_body_limit():
    started = []

    @asynccontextmanager
    async def lifespan(_app):
        started.append(True)
        yield

    with TestClient(A.create_app(FakeRedis(), lifespan)):
        pass
    assert started == [True]
