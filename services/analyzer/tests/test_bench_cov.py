"""Checks for the replay benchmark (bench/replay.py): record, scrub, replay with shifted times, the summary.

Kubernetes and Ollama are httpx.MockTransports; the gather and the rules are the real ones.

Run: python -m pytest tests/test_bench_cov.py
"""

import asyncio
import functools
import itertools
import json
import os
import runpy
import sys
from datetime import UTC, datetime, timedelta

import httpx
import pytest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from bench import replay  # noqa: E402

MODEL = "granite4:350m"
POD = "api-7d9f8b6c5-x2k4q"
APP = {
    "name": "shop",
    "health": {"status": "down", "readyReplicas": 0, "totalReplicas": 2},
    "namespaces": {"items": [{"name": "shop"}]},
    "resources": [{"namespace": "shop", "kind": "Deployment", "name": n} for n in ("api", "gone")],
    "history": {"generation": 7, "changeLog": []},
    "lastModifiedBy": "test@example.com",
}


def _ts(minutes_ago):
    return (datetime.now(UTC) - timedelta(minutes=minutes_ago)).strftime(replay.SECONDS_FORMAT)


def kube(request):
    path = request.url.path
    if path.endswith("/events"):
        return httpx.Response(200, json={"items": [{
            "metadata": {"uid": "e1", "managedFields": [{"manager": "kubelet"}]},
            "involvedObject": {"kind": "Pod", "name": POD, "uid": "p1"}, "reason": "BackOff", "count": 7,
            "message": f"Back-off restarting failed container api in pod {POD}", "lastTimestamp": _ts(2)}]})
    if path.endswith("/pods"):
        return httpx.Response(200, json={"items": [{
            "metadata": {"name": POD, "uid": "p1"}, "spec": {"nodeName": "n1"},
            "status": {"phase": "Running", "podIP": "10.0.0.7", "containerStatuses": [{
                "name": "api", "restartCount": 7, "state": {"waiting": {"reason": "CrashLoopBackOff"}},
                "lastState": {"terminated": {"reason": "Error", "exitCode": 1, "finishedAt": _ts(1)}}}]}}]})
    if path.endswith("/gone"):
        return httpx.Response(404)
    return httpx.Response(200, json={
        "metadata": {"uid": "d1", "annotations": {"note": "x"}},
        "spec": {"replicas": 2, "selector": {"matchLabels": {"app": "api"}},
                 "template": {"spec": {"containers": [{"name": "api", "image": "reg/api:2"}]}}},
        "status": {"updatedReplicas": 2, "readyReplicas": 0}})


class Ollama:
    """Answers /api/ps, and /api/chat in turn with: the templates back (faithful), no JSON, an unfaithful item."""

    def __init__(self, *replies, loaded=MODEL):
        self.replies = itertools.cycle(replies)
        self.loaded = loaded
        self.chats = 0

    def __call__(self, request):
        if request.url.path == "/api/ps":
            return httpx.Response(200, json={"models": [{"name": self.loaded, "size": 1_100_000_000}]})
        self.chats += 1
        items = json.loads(json.loads(request.content)["messages"][1]["content"])
        reply = next(self.replies)
        content = {
            "echo": json.dumps({"insights": [{"title": i["title"], "summary": i["summary"]} for i in items]}),
            "bad": "no json",
            "made-up": json.dumps({"insights": [{"title": "x", "summary": "y"} for _ in items]}),
        }[reply]
        return httpx.Response(200, json={"model": MODEL, "message": {"role": "assistant", "content": content},
                                         "done": True})


def _patch_client(monkeypatch, transport):
    monkeypatch.setattr(replay.httpx, "AsyncClient", functools.partial(httpx.AsyncClient, transport=transport))


def _record(monkeypatch, tmp_path):
    monkeypatch.chdir(tmp_path)
    app = tmp_path / "app.json"
    app.write_text(json.dumps(APP))
    out = tmp_path / "fixtures" / "crash.json"
    out.parent.mkdir()
    _patch_client(monkeypatch, httpx.MockTransport(kube))
    assert replay.main(["record", str(app), str(out), "--proxy", "http://localhost:8001"]) == 0
    return out


def test_record_scrubs_and_keeps_every_answer(monkeypatch, tmp_path):
    out = _record(monkeypatch, tmp_path)
    text = out.read_text()
    fixture = json.loads(text)
    for private in ("uid", "managedFields", "podIP", "annotations", "lastModifiedBy", "test@example.com", "10.0.0.7"):
        assert private not in text, private
    assert (fixture["namespace"], fixture["name"]) == ("shop", "shop")
    assert fixture["k8s"]["/apis/apps/v1/namespaces/shop/deployments/gone?"] == {"status": 404}
    assert fixture["app"]["resources"] == APP["resources"]
    assert datetime.fromisoformat(fixture["recordedAt"]) <= datetime.now(UTC)


def test_replay_shifts_an_old_fixture_into_the_window(monkeypatch, tmp_path):
    fixture = json.loads(_record(monkeypatch, tmp_path).read_text())
    back = -timedelta(hours=3)
    old = {**fixture, "app": replay.shift(fixture["app"], back), "k8s": replay.shift(fixture["k8s"], back),
           "recordedAt": (datetime.fromisoformat(fixture["recordedAt"]) + back).strftime(replay.FRACTION_FORMAT)}
    assert old["k8s"] != fixture["k8s"]

    (candidate,) = asyncio.run(replay.candidates_of(old, datetime.now(UTC)))
    assert (candidate.subject, candidate.kind) == ("deployment/api", "crashloop")
    # The BackOff event is 3 h old in the file; only the shift keeps it inside the 60-minute window.
    assert any(e.ref.startswith(f"BackOff@Pod/{POD}@") for e in candidate.evidence)


def test_replay_of_a_read_the_fixture_lacks_fails_loudly():
    read = replay.Replay({}).get("/api/v1/namespaces/shop/pods", {"labelSelector": "app=api"})
    with pytest.raises(KeyError):
        asyncio.run(read)


@pytest.mark.parametrize("argv", [
    ["record", "../app.json", "crash.json"],
    ["record", "app.json", "../crash.json"],
    ["record", "app.json", "crash.json", "--proxy", "http://10.0.0.7:8001"],
    ["record", "app.json", "crash.json", "--proxy", "file://localhost/etc/passwd"],
    ["run", MODEL, "--out", "../results.json"],
    ["run", MODEL, "--out", "results.json", "--fixtures", "/"],
])
def test_refuses_a_path_outside_the_working_directory_or_a_proxy_off_loopback(monkeypatch, tmp_path, argv):
    work = tmp_path / "work"
    work.mkdir()
    monkeypatch.chdir(work)
    with pytest.raises(ValueError):
        replay.main(argv)
    assert list(tmp_path.iterdir()) == [work]


@pytest.mark.parametrize(("url", "dialed"), [
    ("http://127.0.0.1:8001/api?x=1#frag", "http://127.0.0.1:8001"),
    ("https://[::1]:8443", "https://[::1]:8443"),
    ("http://localhost", "http://localhost"),
])
def test_loopback_dials_only_the_scheme_host_and_port(url, dialed):
    assert replay._loopback(url) == dialed


def test_shift_keeps_the_timestamp_format_and_other_values():
    hour = timedelta(hours=1)
    assert replay.shift({"a": ["2026-12-07T10:00:00Z", "2026-12-07T10:00:00.123456Z", "10:00", 3]}, hour) == {
        "a": ["2026-12-07T11:00:00Z", "2026-12-07T11:00:00.123456Z", "10:00", 3]}


def test_run_summarizes_each_model(monkeypatch, tmp_path):
    fixtures = _record(monkeypatch, tmp_path).parent
    ollama = Ollama("echo", "bad", "made-up", "echo")
    _patch_client(monkeypatch, httpx.MockTransport(ollama))
    out = tmp_path / "results.json"
    assert replay.main(["run", MODEL, "--runs", "3", "--fixtures", str(fixtures), "--out", str(out)]) == 0

    (result,) = json.loads(out.read_text())
    # One warm-up call, then 3 runs of the one fixture: bad, made-up, echo.
    assert ollama.chats == 4
    assert (result["model"], result["threads"], result["runs"]) == (MODEL, 2, 3)
    assert (result["narrated"], result["faithful"], result["validJson"]) == (33.3, 33.3, 66.7)
    assert result["reasons"] == {"ValidationError": 1, "unfaithful": 1}
    assert result["narratedPerScenario"] == {"crash": 1}
    assert result["memoryMiB"] == 1050
    assert [s["reason"] for s in result["samples"]] == ["ValidationError", "unfaithful", ""]


def test_bench_model_times_each_narration_without_the_load():
    ticks = itertools.count(0, 1.5)
    fixture_candidates = [("crash", [])]

    async def go():
        async with httpx.AsyncClient(transport=httpx.MockTransport(Ollama("echo", loaded="other")),
                                     base_url="http://ollama") as client:
            return await replay.bench_model(client, MODEL, fixture_candidates, 2, clock=lambda: next(ticks))

    result = asyncio.run(go())
    assert (result["p50"], result["p95"], result["memoryMiB"]) == (1.5, 1.5, None)


def test_percentile_and_share():
    values = [1.0, 2.0, 3.0, 4.0, 10.0]
    assert (replay.percentile(values, 50), replay.percentile(values, 95), replay.percentile([7.0], 95)) == (3.0, 10.0,
                                                                                                          7.0)
    assert (replay.share(1, 3), replay.share(0, 0)) == (33.3, 0.0)


def test_runs_as_a_module(monkeypatch):
    monkeypatch.setattr(sys, "argv", ["replay", "--help"])
    monkeypatch.delitem(sys.modules, "bench.replay")
    with pytest.raises(SystemExit) as done:
        runpy.run_module("bench.replay", run_name="__main__")
    assert done.value.code == 0
