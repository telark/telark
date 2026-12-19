"""Checks for the model runtime state: probes, runtime.changed on every change, pulls and validate.

Ollama is tests/fakes.FakeOllama behind an httpx.MockTransport; the throttle clock
is injected, so no test waits.

Run: python -m pytest tests/test_runtime_cov.py
"""

import asyncio
import os
import sys

import httpx
import pytest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from core.catalog import CATALOG  # noqa: E402
from core.events import Broadcaster  # noqa: E402
from core.models import InstalledModel  # noqa: E402
from fakes import FakeOllama, dns_error  # noqa: E402
from providers import runtime as R  # noqa: E402

MODEL = "qwen3:4b"
# The default model.
GRANITE = "granite4:350m-h"
GRANITE_DIGEST = "7145075ed3d6da48bd41cafd8bed8171936abe0ece819aa1e516fd98881aa6a4"
GRANITE_SIZE = 366_000_000


def _drain(sub):
    out = []
    while not sub.queue.empty():
        out.append(sub.queue.get_nowait())
    return out


def _run(fake, scenario, clock=None, mode="deep"):
    """Runs scenario(runtime) on a fresh loop; returns (its result, runtime, published events)."""
    events = Broadcaster()
    sub = events.subscribe(set())

    async def go():
        async with fake.client() as client:
            rt = R.Runtime(client, events, clock=clock, mode=mode) if clock else R.Runtime(client, events, mode=mode)
            result = await scenario(rt)
            if rt.pull_task:
                await rt.pull_task
            return result, rt

    result, rt = asyncio.run(go())
    return result, rt, _drain(sub)


def test_each_transition_publishes_once(monkeypatch):
    fake = FakeOllama(models=())
    warnings = []
    monkeypatch.setattr(R.logger, "warning", lambda *args: warnings.append(args))

    async def scenario(rt):
        seen = []
        for setup in (
            lambda: fake.overrides.update({"/api/tags": dns_error()}),
            lambda: fake.overrides.update({"/api/tags": httpx.ConnectError("refused")}),
            lambda: fake.overrides.clear(),
            lambda: (fake.models.add(MODEL), fake.capabilities.remove("tools")),
            lambda: fake.capabilities.append("tools"),
        ):
            setup()
            seen.append(await rt.check(MODEL))
            seen.append(await rt.check(MODEL))
        return seen

    seen, rt, events = _run(fake, scenario)

    states = ["absent", "unreachable", "model_missing", "unsupported", "ready"]
    assert seen == [s for s in states for _ in range(2)]
    assert [name for name, _ in events] == ["runtime.changed"] * len(states)
    assert [data["state"] for _, data in events] == states
    assert events[0][1] == {"state": "absent", "model": MODEL, "reason": "", "mode": "deep",
                            "autoPull": True, "enabled": False}
    # The error class goes to the log, once per transition, never into the reason the UI shows.
    assert [(state, error) for _, state, error in warnings] == [("absent", "ConnectError"),
                                                             ("unreachable", "ConnectError")]
    assert events[-1][1] == {"state": "ready", "model": MODEL, "reason": "", "mode": "deep", "autoPull": True,
                             "enabled": False}
    assert rt.status.model == MODEL
    # check never pulls.
    assert fake.count("/api/pull") == 0


def test_show_failure_is_unreachable():
    fake = FakeOllama()
    fake.overrides["/api/show"] = httpx.Response(500, text="boom")

    async def scenario(rt):
        return await rt.check(MODEL), rt.status.reason

    (state, reason), _, _ = _run(fake, scenario)
    assert (state, reason) == ("unreachable", "")


def test_pull_progress_is_throttled():
    fake = FakeOllama(models=())
    fake.pull_lines = (
        [{"status": "pulling manifest"}]
        + [{"status": "pulling abc", "total": 100, "completed": i} for i in range(1, 6)]
        + [{"status": "verifying digest"}, {"status": "success"}]
    )
    ticks = iter([0.0, 0.1, 0.2, 0.3, 1.2, 1.3, 1.4, 1.5])

    async def scenario(rt):
        await rt.check(MODEL)
        rt.start_pull(MODEL)
        assert rt.pulling
        assert rt.status.state == "pulling"
        # While the pull runs, check reports pulling without probing.
        assert await rt.check(MODEL) == "pulling"
        return None

    _, rt, events = _run(fake, scenario, clock=lambda: next(ticks))

    pulls = [data for name, data in events if name == "runtime.pull"]
    assert [(p["status"], p["completed"]) for p in pulls] == [
        ("pulling manifest", 0), ("pulling abc", 1), ("pulling abc", 4), ("verifying digest", 0), ("success", 0)]
    assert pulls[0]["model"] == MODEL
    changed = [data["state"] for name, data in events if name == "runtime.changed"]
    assert changed == ["model_missing", "pulling", "ready"]
    assert fake.paths.count("/api/pull") == 1
    assert fake.paths.count("/api/show") == 2
    assert rt.status.pull is None
    assert not rt.pulling


def test_pull_error_sets_reason_until_the_next_pull():
    fake = FakeOllama(models=())
    fake.pull_lines = [{"status": "pulling manifest"}, {"error": "pull model manifest: file does not exist"}]

    async def scenario(rt):
        rt.start_pull(MODEL)
        await rt.pull_task
        after_error = rt.status.model_copy()
        fake.pull_lines = [{"status": "success"}]
        rt.start_pull(MODEL)
        return after_error

    after_error, rt, _ = _run(fake, scenario)
    assert (after_error.state, after_error.reason) == ("model_missing", "pull_failed")
    assert (rt.status.state, rt.status.reason) == ("ready", "")


def test_pull_failure_logs_once_per_streak(monkeypatch):
    fake = FakeOllama(models=())
    failing = [{"error": "registry unreachable"}]
    warnings = []
    monkeypatch.setattr(R.logger, "warning", lambda *args: warnings.append(args))

    async def scenario(rt):
        for lines in (failing, failing, failing, [{"status": "success"}]):
            fake.pull_lines = lines
            rt.start_pull(MODEL)
            await rt.pull_task
        fake.models.clear()
        fake.pull_lines = failing
        rt.start_pull(MODEL)
        return None

    _run(fake, scenario)
    assert fake.count("/api/pull") == 5
    assert len(warnings) == 2, "one per failure streak: the first three pulls, then the one after the success"


def test_pull_transport_failure_reports_type():
    fake = FakeOllama(models=())
    fake.overrides["/api/pull"] = httpx.RemoteProtocolError("reset")

    async def scenario(rt):
        rt.start_pull(MODEL)
        return None

    _, rt, _ = _run(fake, scenario)
    assert (rt.status.state, rt.status.reason) == ("model_missing", "pull_failed")


def test_pull_onto_a_full_volume_reports_disk_full():
    fake = FakeOllama(models=())
    fake.pull_lines = [{"error": "write /root/.ollama/models/blobs/sha256-1-partial: No space left on device"}]

    async def scenario(rt):
        rt.start_pull(MODEL)
        return None

    _, rt, _ = _run(fake, scenario)
    assert (rt.status.state, rt.status.reason) == ("model_missing", "disk_full")


def test_ensure_model_pulls_only_a_missing_model_with_auto_pull(monkeypatch):
    fake = FakeOllama(models=())

    async def scenario(rt):
        rt.ensure_model(MODEL)  # state not known to be model_missing yet
        await rt.check(MODEL)
        monkeypatch.setattr(R, "OLLAMA_AUTO_PULL", False)
        rt.ensure_model(MODEL)
        monkeypatch.setattr(R, "OLLAMA_AUTO_PULL", True)
        rt.ensure_model(MODEL)
        rt.ensure_model(MODEL)  # a pull runs: no second one
        rt.start_pull(MODEL)
        return None

    _, rt, _ = _run(fake, scenario)
    assert fake.count("/api/pull") == 1
    assert rt.status.state == "ready"


def test_pull_started_while_probing_keeps_pulling():
    fake = FakeOllama(models=())
    holder = {}

    def hook(path):
        if path == "/api/show" and "started" not in holder:
            holder["started"] = True
            holder["rt"].start_pull(MODEL)

    fake.hook = hook

    async def scenario(rt):
        holder["rt"] = rt
        return await rt.check(MODEL), rt.status.state

    (state, during), rt, events = _run(fake, scenario)
    assert (state, during) == ("pulling", "pulling")
    assert [d["state"] for n, d in events if n == "runtime.changed"] == ["pulling", "ready"]


def test_validate():
    fake = FakeOllama(models=("qwen3:4b", "gemma3:4b"))

    async def scenario(rt):
        out = {"bad": await rt.validate("Bad Name!")}
        fake.overrides["/api/tags"] = dns_error()
        out["absent"] = await rt.validate(MODEL)
        fake.overrides["/api/tags"] = httpx.ConnectError("refused")
        out["unreachable"] = await rt.validate(MODEL)
        fake.overrides.clear()
        out["missing"] = await rt.validate("qwen2.5:3b")
        fake.capabilities = ["completion", "vision"]
        out["no_tools"] = await rt.validate("gemma3:4b")
        fake.capabilities = ["completion", "tools"]
        out["ok"] = await rt.validate(MODEL)
        return out

    out, rt, events = _run(fake, scenario)

    assert (out["bad"].ok, out["bad"].reason) == (False, "invalid_model_name")
    assert out["absent"].reason == "runtime_absent"
    assert out["unreachable"].reason == "runtime_unreachable"
    missing = out["missing"]
    assert (missing.ok, missing.reason, missing.license) == (False, "model_not_installed", "Qwen Research (non-commercial)")
    assert missing.warning
    no_tools = out["no_tools"]
    assert (no_tools.ok, no_tools.reason, no_tools.license) == (False, "model_lacks_tools", "")
    assert no_tools.capabilities == ["completion", "vision"]
    ok = out["ok"]
    assert (ok.ok, ok.reason, ok.license, ok.warning, ok.model) == (True, "", "Apache-2.0", "", MODEL)
    assert ok.capabilities == ["completion", "tools"]
    # validate reports; it never changes the runtime state.
    assert events == []
    assert rt.status.state == "unreachable"


# ---- modes ------------------------------------------------------------------------------
def test_fast_mode_ignores_tools_capability():
    fake = FakeOllama(capabilities=("completion",))

    async def scenario(rt):
        return await rt.check(MODEL)

    assert _run(fake, scenario, mode="fast")[0] == "ready"


def test_deep_mode_requires_tools():
    fake = FakeOllama(capabilities=("completion",))

    async def scenario(rt):
        return await rt.check(MODEL)

    assert _run(fake, scenario, mode="deep")[0] == "unsupported"


def test_status_carries_mode_and_autopull(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_AUTO_PULL", False)

    async def scenario(rt):
        # Before the first check: a GET must already show the mode and the pull switch.
        return rt.status.model_dump()

    before, _, _ = _run(FakeOllama(), scenario, mode="fast")
    assert before == {"state": "unreachable", "model": "", "reason": "", "mode": "fast", "autoPull": False,
                      "enabled": False}


def test_runtime_changed_carries_mode_and_autopull():
    fake = FakeOllama(models=())

    async def scenario(rt):
        await rt.check(MODEL)
        rt.start_pull(MODEL)
        return None

    _, _, events = _run(fake, scenario, mode="fast")
    changed = [data for name, data in events if name == "runtime.changed"]
    assert [d["state"] for d in changed] == ["model_missing", "pulling", "ready"]
    # The UI replaces its runtime object with this payload: without them the fields would vanish.
    assert all((d["mode"], d["autoPull"]) == ("fast", True) for d in changed)


def test_enabled_change_publishes_once():
    async def scenario(rt):
        rt.set_enabled(True)
        rt.set_enabled(True)
        rt.set_enabled(False)
        return rt.status.enabled

    enabled, _, events = _run(FakeOllama(), scenario, mode="fast")
    assert enabled is False
    assert [(name, data["enabled"]) for name, data in events] == [("runtime.changed", True),
                                                                  ("runtime.changed", False)]
    assert events[0][1]["mode"] == "fast"


def test_validate_fast_ok_without_tools():
    fake = FakeOllama(models=("granite4:350m",), capabilities=("completion",))

    async def scenario(rt):
        return await rt.validate("granite4:350m")

    resp, _, _ = _run(fake, scenario, mode="fast")
    assert (resp.ok, resp.reason, resp.license, resp.capabilities) == (True, "", "Apache-2.0", ["completion"])


def test_validate_research_license_warning_kept():
    fake = FakeOllama(models=("qwen2.5:3b",))

    async def scenario(rt):
        return await rt.validate("qwen2.5:3b")

    resp, _, _ = _run(fake, scenario, mode="fast")
    assert (resp.ok, resp.license, resp.category) == (True, "Qwen Research (non-commercial)", 4)
    assert resp.warning
    for model in ("granite4:350m", "qwen3:1.7b", "qwen3:4b-instruct", "qwen3:4b", "qwen2.5:7b"):
        entry = CATALOG.get(model)
        assert (entry.license.name, entry.license.category, entry.warning) == ("Apache-2.0", 2, "")
        assert entry.license.url == "https://www.apache.org/licenses/LICENSE-2.0"


def test_undecodable_runtime_is_unreachable():
    # A proxy answering HTML in front of a runtimeUrl: a runtime failure, never an exception.
    fake = FakeOllama()
    fake.overrides["/api/tags"] = httpx.Response(200, text="<html>login</html>")

    async def scenario(rt):
        return await rt.check(MODEL), rt.status.reason

    assert _run(fake, scenario, mode="fast")[0] == ("unreachable", "")


def test_ensure_model_pulls_catalog_models_only(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_AUTO_PULL", True)
    fake = FakeOllama(models=())

    async def scenario(rt):
        for model in ("llama3.1:405b", MODEL, "qwen3:4b-instruct"):
            await rt.check(model)
            rt.ensure_model(model)
            if rt.pull_task:
                await rt.pull_task

    _run(fake, scenario)
    assert fake.count("/api/pull") == 1
    assert R.pull_allowed("qwen3:4b-instruct")
    assert not R.pull_allowed("llama3.1:405b")
    assert not R.pull_allowed(MODEL), "a moved alias: known license, never downloaded"
    assert not R.pull_allowed("qwen2.5:3b"), "non-commercial: validate() warns, Telark never downloads it"


def test_every_pullable_tag_has_a_digest_and_a_commercial_license():
    pullable = [m for m in CATALOG.models if R.pull_allowed(m.tag)]
    assert [m.tag for m in pullable] == ["granite4:350m-h", "granite4:350m", "qwen3:1.7b", "qwen3:4b-instruct",
                                         "qwen2.5:7b"]
    for entry in pullable:
        assert entry.digest.startswith("sha256:")
        assert len(entry.digest) == 71
        assert (entry.license.name, entry.warning) == ("Apache-2.0", "")


@pytest.mark.parametrize("model", ["command-r7b", "command-r7b:7b", "exaone3.5:7.8b", "exaone-deep:latest",
                                   "codestral:22b", "qwen2.5:3b"])
def test_non_commercial_tags_warn_and_are_never_pulled(model):
    fake = FakeOllama(models=(model,))

    async def scenario(rt):
        return await rt.validate(model)

    resp, _, _ = _run(fake, scenario, mode="fast")
    assert resp.license
    assert resp.category == 4
    assert resp.warning == "This model's license does not allow commercial use."
    assert not R.pull_allowed(model)


def test_unknown_tag_has_no_license():
    fake = FakeOllama(models=("qwen3:8b",))

    async def scenario(rt):
        return await rt.validate("qwen3:8b")

    resp, _, _ = _run(fake, scenario, mode="fast")
    assert (resp.ok, resp.license, resp.licenseUrl, resp.category, resp.warning) == (True, "", "", 0, "")


def test_pull_past_its_deadline_is_canceled(monkeypatch):
    monkeypatch.setattr(R, "PULL_DEADLINE_S", 0.01)

    async def hang(client, model, on_progress):
        await asyncio.sleep(60)

    monkeypatch.setattr(R.ollama, "pull", hang)
    fake = FakeOllama(models=())

    async def scenario(rt):
        rt.start_pull(MODEL)
        await rt.pull_task
        return rt.status.state, rt.status.reason

    (state, reason), rt, _ = _run(fake, scenario)
    assert (state, reason) == ("model_missing", "pull_failed")
    assert not rt.pulling


def test_pull_first_deletes_other_catalog_models_on_the_bundled_runtime(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
    fake = FakeOllama(models=(GRANITE, "granite4:350m", "qwen2.5:7b", "qwen2.5:3b", "llama3.1:8b"))

    async def scenario(rt):
        rt.start_pull(MODEL)

    _, rt, _ = _run(fake, scenario)
    assert fake.models == {GRANITE, MODEL, "llama3.1:8b"}, "the default and non-catalog models stay"
    last_delete = max(i for i, path in enumerate(fake.paths) if path == "/api/delete")
    assert fake.paths.index("/api/pull") > last_delete, "the old models go before the download"
    assert rt.status.state == "ready"


def test_pull_deletes_nothing_on_a_users_own_runtime(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", False)
    fake = FakeOllama(models=("qwen2.5:7b",))

    async def scenario(rt):
        rt.start_pull(MODEL)

    _run(fake, scenario)
    assert fake.count("/api/delete") == 0
    assert fake.models == {"qwen2.5:7b", MODEL}


def test_prune_waits_until_no_run_uses_a_model(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
    monkeypatch.setattr(R, "MODEL_IN_USE_POLL_S", 0)
    fake = FakeOllama(models=("qwen2.5:7b",))

    async def scenario(rt):
        with rt.using_model():
            rt.start_pull(MODEL)
            for _ in range(5):
                await asyncio.sleep(0)
            return fake.count("/api/delete")

    deleted_while_in_use, rt, _ = _run(fake, scenario)
    assert deleted_while_in_use == 0
    assert fake.models == {MODEL}
    assert rt.status.state == "ready"


def test_prune_404_counts_as_deleted_and_a_failure_ends_the_pull(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
    fake = FakeOllama(models=("qwen2.5:7b",))
    fake.overrides["/api/delete"] = httpx.Response(404, json={"error": "model not found"})

    async def scenario(rt):
        rt.start_pull(MODEL)
        await rt.pull_task
        ready = rt.status.state
        fake.models.discard(MODEL)
        fake.overrides["/api/delete"] = httpx.Response(500, text="disk error")
        rt.start_pull(MODEL)
        return ready

    ready, rt, _ = _run(fake, scenario)
    assert ready == "ready", "the failed delete skips the pull; the poll retries it"
    assert fake.count("/api/pull") == 1, "the failed delete skips the pull; the poll retries it"
    assert (rt.status.state, rt.status.reason) == ("model_missing", "pull_failed")


def test_prune_idle_deletes_leftovers_once_the_configured_model_is_ready(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
    fake = FakeOllama(models=("granite4:350m", "qwen3:1.7b", "llama3.1:8b"))

    async def scenario(rt):
        await rt.prune_idle("granite4:350m")  # state unknown yet: nothing
        untouched = set(fake.models)
        await rt.check("granite4:350m")
        await rt.prune_idle("granite4:350m")
        return untouched

    untouched, _, _ = _run(fake, scenario, mode="fast")
    assert untouched == {"granite4:350m", "qwen3:1.7b", "llama3.1:8b"}
    assert fake.models == {"granite4:350m", "llama3.1:8b"}, "the leftover catalog model goes, the non-catalog one stays"


def test_prune_idle_skips_own_runtime_a_model_in_use_and_another_model(monkeypatch):
    fake = FakeOllama(models=("granite4:350m", "qwen3:1.7b"))

    async def scenario(rt):
        await rt.check("granite4:350m")
        monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", False)
        await rt.prune_idle("granite4:350m")
        monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
        with rt.using_model():
            await rt.prune_idle("granite4:350m")
        await rt.prune_idle("qwen3:1.7b")  # not the model the runtime reports ready

    _run(fake, scenario, mode="fast")
    assert fake.count("/api/delete") == 0


def test_prune_idle_failure_logs_once_per_streak(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_PRUNE_MODELS", True)
    warnings = []
    monkeypatch.setattr(R.logger, "warning", lambda *args: warnings.append(args))
    fake = FakeOllama(models=("granite4:350m", "qwen3:1.7b"))
    fake.overrides["/api/delete"] = httpx.Response(500, text="disk error")

    async def scenario(rt):
        await rt.check("granite4:350m")
        for _ in range(3):
            await rt.prune_idle("granite4:350m")
        del fake.overrides["/api/delete"]
        await rt.prune_idle("granite4:350m")

    _run(fake, scenario, mode="fast")
    assert len(warnings) == 1
    assert fake.models == {"granite4:350m"}


GIB = 1024 ** 3


def _capacity(monkeypatch, memory=1536, volume=6144, gpu=False):
    monkeypatch.setattr(R, "RUNTIME_MEMORY_MIB", memory)
    monkeypatch.setattr(R, "RUNTIME_VOLUME_MIB", volume)
    monkeypatch.setattr(R, "RUNTIME_GPU", gpu)


@pytest.mark.parametrize("memory,gpu,need,needs_gpu,short,want", [
    (None, False, 995, False, False, "unknown"),
    (None, False, 8192, True, True, "unknown"),
    (1536, False, 8192, True, False, "needs_gpu"),
    (1536, False, 8192, True, True, "needs_gpu"),
    (1536, False, 995, False, True, "needs_disk"),
    (1536, False, 1536, False, False, "fits"),
    (1536, False, 1537, False, False, "tight"),
    (1536, False, 3072, False, False, "tight"),
    (1536, False, 3073, False, False, "needs_memory"),
    (1536, False, None, False, False, "unknown"),
    (3072, True, 8192, True, False, "fits"),
    (3072, True, None, False, False, "fits"),
    (3072, True, 8192, True, True, "needs_disk"),
])
def test_fit_rules(monkeypatch, memory, gpu, need, needs_gpu, short, want):
    _capacity(monkeypatch, memory=memory, gpu=gpu)
    assert R.fit_of(need, needs_gpu, short) == want


def test_memory_need_is_the_catalogs_figure_else_an_estimate_from_the_file():
    assert R.memory_need(CATALOG.get(GRANITE), 5 * GIB) == 995
    # 1024 MiB of weights, 512 MiB of runtime and a tenth on top.
    assert R.memory_need(None, GIB) == 1689
    assert R.memory_need(CATALOG.get("qwen3:4b"), GIB) == 1689
    assert R.memory_need(None, 0) is None


def test_disk_short_counts_the_kept_default_and_the_models_a_pull_never_prunes(monkeypatch):
    custom = InstalledModel(name="llama3.2:3b", size=2 * GIB)
    catalog_model = InstalledModel(name="qwen3:1.7b", size=2 * GIB)
    _capacity(monkeypatch, volume=4096)
    # 2.5 GB plus the default's 366 MB fit 4Gi, and a catalog model beside them is pruned first.
    assert not R.volume_short("qwen3:4b-instruct", 2_500_000_000, [catalog_model])
    assert R.volume_short("qwen3:4b-instruct", 2_500_000_000, [custom])
    assert R.volume_short("qwen2.5:7b", 4_700_000_000, [])
    # The default itself needs only its own room, and an installed model needs none.
    _capacity(monkeypatch, volume=1024)
    assert not R.volume_short(GRANITE, GRANITE_SIZE, [])
    assert R.volume_short(GRANITE, GRANITE_SIZE, [InstalledModel(name="llama3.2:3b", size=GIB)])
    assert not R.volume_short("qwen2.5:7b", 4_700_000_000, [InstalledModel(name="qwen2.5:7b", size=5 * GIB)])
    _capacity(monkeypatch, volume=None)
    assert not R.volume_short("qwen2.5:7b", 4_700_000_000, [])


def _models(fake, monkeypatch, **capacity):
    _capacity(monkeypatch, **capacity)

    async def scenario(rt):
        return await rt.models()

    resp, _, _ = _run(fake, scenario)
    return resp, {m.tag: m for m in resp.models}


def test_models_on_the_tiny_profile(monkeypatch):
    fake = FakeOllama(models=(GRANITE, "qwen3:1.7b"))
    fake.details = {GRANITE: {"size": GRANITE_SIZE, "digest": GRANITE_DIGEST},
                    "qwen3:1.7b": {"size": 1_400_000_000, "digest": "sha256:" + "0" * 64}}
    resp, rows = _models(fake, monkeypatch)
    assert resp.managed
    assert [p.name for p in resp.profiles] == ["tiny", "cpu4", "cpu8", "gpu"]
    assert list(rows) == [GRANITE, "granite4:350m", "qwen3:1.7b", "qwen3:4b-instruct", "qwen3:4b", "qwen2.5:7b"]
    got = {tag: (m.status, m.installed, m.digestMatches, m.fit, m.profile, m.recommended) for tag, m in rows.items()}
    assert got == {
        GRANITE: ("available", True, True, "fits", "", True),
        "granite4:350m": ("available", False, None, "fits", "", False),
        # A tag that moved since its license was checked: a warning, never a block.
        "qwen3:1.7b": ("available", True, False, "tight", "cpu4", False),
        "qwen3:4b-instruct": ("available", False, None, "needs_memory", "cpu4", False),
        "qwen3:4b": ("deprecated", False, None, "unknown", "", False),
        "qwen2.5:7b": ("deprecated", False, None, "needs_gpu", "gpu", False),
    }
    assert (rows["qwen2.5:7b"].memoryMiB, rows["qwen2.5:7b"].gpu, rows["qwen2.5:7b"].sizeBytes) == (
        8192, True, 4_700_000_000)


@pytest.mark.parametrize("capacity,recommended,fits", [
    (dict(memory=4096), "qwen3:4b-instruct", ["fits", "fits", "fits"]),
    (dict(memory=3072), "qwen3:1.7b", ["fits", "fits", "tight"]),
    (dict(memory=3072, gpu=True), "qwen3:4b-instruct", ["fits", "fits", "fits"]),
    (dict(memory=512), GRANITE, ["tight", "needs_memory", "needs_memory"]),
    (dict(memory=None), GRANITE, ["unknown", "unknown", "unknown"]),
    (dict(memory=8192, volume=1024), GRANITE, ["fits", "needs_disk", "needs_disk"]),
])
def test_models_recommend_the_largest_offered_model_that_fits(monkeypatch, capacity, recommended, fits):
    resp, rows = _models(FakeOllama(models=()), monkeypatch, **capacity)
    assert [m.tag for m in resp.models if m.recommended] == [recommended]
    assert [rows[tag].fit for tag in (GRANITE, "qwen3:1.7b", "qwen3:4b-instruct")] == fits
    assert resp.managed == (capacity["memory"] is not None)


def test_models_list_installed_tags_the_catalog_does_not(monkeypatch):
    fake = FakeOllama(models=("llama3.2:3b", "command-r7b:7b", "qwen2.5:3b", "phi4:14b"))
    fake.details = {"llama3.2:3b": {"size": 2 * GIB}, "command-r7b:7b": {"size": 5 * GIB}}
    fake.licenses = {"llama3.2:3b": "LLAMA 3.2 COMMUNITY LICENSE AGREEMENT\nVersion Release Date"}
    resp, rows = _models(fake, monkeypatch, memory=4096)
    custom = rows["llama3.2:3b"]
    assert (custom.status, custom.installed, custom.license.name, custom.license.category, custom.warning) == (
        "custom", True, "LLAMA 3.2 COMMUNITY LICENSE AGREEMENT", 0, "")
    assert (custom.sizeBytes, custom.memoryMiB, custom.fit) == (2 * GIB, 2816, "fits")
    family = rows["command-r7b:7b"]
    assert (family.status, family.license.name, family.license.category, family.publisher) == (
        "blocked", "CC-BY-NC-4.0 (non-commercial)", 4, "Cohere")
    assert family.warning == "This model's license does not allow commercial use."
    assert (family.memoryMiB, family.fit, family.profile) == (6195, "tight", "cpu8")
    # A blocked tag is listed only once installed, and a model without a size has no known fit.
    assert (rows["qwen2.5:3b"].status, rows["qwen2.5:3b"].installed) == ("blocked", True)
    assert (rows["phi4:14b"].license.name, rows["phi4:14b"].fit) == ("", "unknown")
    assert "command-r7b" not in rows
    assert "codestral" not in rows


def test_models_without_a_runtime_and_a_license_the_runtime_cannot_show(monkeypatch):
    fake = FakeOllama(models=("llama3.2:3b",))
    fake.overrides["/api/show"] = httpx.Response(500, text="boom")
    _, rows = _models(fake, monkeypatch)
    assert (rows["llama3.2:3b"].status, rows["llama3.2:3b"].license.name) == ("custom", "")
    fake.overrides["/api/tags"] = dns_error()
    resp, rows = _models(fake, monkeypatch)
    assert not any(m.installed for m in resp.models)
    assert "llama3.2:3b" not in rows


def test_auto_pull_skips_a_model_the_volume_cannot_hold(monkeypatch):
    monkeypatch.setattr(R, "OLLAMA_AUTO_PULL", True)
    _capacity(monkeypatch, volume=4096)
    fake = FakeOllama(models=())

    async def scenario(rt):
        await rt.check("qwen2.5:7b")
        rt.ensure_model("qwen2.5:7b")
        blocked = (rt.pull_task, await rt.check("qwen2.5:7b"), rt.status.reason)
        monkeypatch.setattr(R, "RUNTIME_VOLUME_MIB", 6144)
        rt.ensure_model("qwen2.5:7b")
        return blocked

    blocked, rt, _ = _run(fake, scenario)
    assert blocked == (None, "model_missing", "insufficient_disk")
    assert (rt.status.state, rt.status.reason, fake.count("/api/pull")) == ("ready", "", 1)


def test_a_refused_load_is_the_reason_until_one_succeeds():
    async def scenario(rt):
        await rt.check(MODEL)
        rt.set_load_refused(MODEL, True)
        refused = rt.status.reason
        # The next probe keeps it, and another model's result changes nothing here.
        rechecked = (await rt.check(MODEL), rt.status.reason)
        rt.set_load_refused("qwen3:1.7b", True)
        rt.set_load_refused(MODEL, False)
        return refused, rechecked

    (refused, rechecked), rt, events = _run(FakeOllama(), scenario)
    assert refused == "insufficient_memory"
    assert rechecked == ("ready", "insufficient_memory")
    assert (rt.status.state, rt.status.reason) == ("ready", "")
    assert [data["reason"] for _, data in events] == ["", "insufficient_memory", ""]
