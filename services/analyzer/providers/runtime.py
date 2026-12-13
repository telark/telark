"""Model runtime state: the one place that probes Ollama and pulls models.

check() never pulls. start_pull has exactly two callers: ensure_model (the
worker's run path and the config poll) and the runtime/pull route. Every change of state, model,
reason or enabled publishes runtime.changed. On the bundled runtime the other catalog models but the
default are deleted before a pull and, from the config poll, once the configured model is ready.
"""

from __future__ import annotations

import asyncio
import re
import time
from collections.abc import Callable, Iterator
from contextlib import contextmanager

import httpx

from core import exporter
from core.app_logger import logger
from core.catalog import CATALOG, Entry, License, ModelInfo, ModelsResponse
from core.config import (
    ANALYZER_MODE,
    OLLAMA_AUTO_PULL,
    OLLAMA_PRUNE_MODELS,
    RUNTIME_GPU,
    RUNTIME_MEMORY_MIB,
    RUNTIME_VOLUME_MIB,
)
from core.constants import (
    API_ERROR_INSUFFICIENT_DISK,
    BYTES_PER_MIB,
    CAPABILITY_TOOLS,
    CUSTOM_MEMORY_MARGIN,
    CUSTOM_MEMORY_OVERHEAD_MIB,
    DEFAULT_ANALYZER_MODEL,
    DIGEST_PREFIX,
    EVENT_RUNTIME_CHANGED,
    EVENT_RUNTIME_PULL,
    FIT_FITS,
    FIT_NEEDS_DISK,
    FIT_NEEDS_GPU,
    FIT_NEEDS_MEMORY,
    FIT_TIGHT,
    FIT_TIGHT_FACTOR,
    FIT_UNKNOWN,
    LOG_PRUNE_FAILED,
    LOG_PULL_FAILED,
    LOG_RUNTIME_PROBE_FAILED,
    MODE_DEEP,
    MODEL_IN_USE_POLL_S,
    MODEL_NAME_PATTERN,
    MODEL_STATUS_AVAILABLE,
    MODEL_STATUS_BLOCKED,
    MODEL_STATUS_CUSTOM,
    OLLAMA_NO_SPACE_MARKER,
    PULL_DEADLINE_S,
    PULL_PROGRESS_INTERVAL_S,
    RUN_ERROR_INSUFFICIENT_MEMORY,
    RUN_ERROR_MODEL_NOT_INSTALLED,
    RUNTIME_REASON_DISK_FULL,
    RUNTIME_REASON_PULL_FAILED,
    RUNTIME_REASON_TEMPLATE,
    RUNTIME_STATE_ABSENT,
    RUNTIME_STATE_MODEL_MISSING,
    RUNTIME_STATE_PULLING,
    RUNTIME_STATE_READY,
    RUNTIME_STATE_UNREACHABLE,
    RUNTIME_STATE_UNSUPPORTED,
    VALIDATE_REASON_INVALID_MODEL_NAME,
    VALIDATE_REASON_MODEL_LACKS_TOOLS,
)
from core.events import Broadcaster
from core.models import InstalledModel, PullProgress, RuntimeStatus, ValidateModelResponse
from providers import ollama
from providers.ollama import ModelMissing, OllamaAbsent, OllamaError

_VALIDATE_REASONS = {
    RUNTIME_STATE_ABSENT: RUNTIME_REASON_TEMPLATE.format(RUNTIME_STATE_ABSENT),
    RUNTIME_STATE_UNREACHABLE: RUNTIME_REASON_TEMPLATE.format(RUNTIME_STATE_UNREACHABLE),
    RUNTIME_STATE_MODEL_MISSING: RUN_ERROR_MODEL_NOT_INSTALLED,
    RUNTIME_STATE_UNSUPPORTED: VALIDATE_REASON_MODEL_LACKS_TOOLS,
    RUNTIME_STATE_READY: "",
}


def pull_allowed(model: str) -> bool:
    """Only catalog tags are pulled: an arbitrary library model could fill the Ollama volume.
    Entries without a digest (a moved alias, a non-commercial license) are there for validate() only."""
    entry = CATALOG.get(model)
    return entry is not None and entry.pullable


def memory_need(entry: Entry | None, size_bytes: int) -> int | None:
    """MiB the model holds once loaded: the catalog's figure, else an estimate from the file's size."""
    if entry and entry.needs:
        return entry.needs.memoryMiB
    if size_bytes:
        return int((size_bytes / BYTES_PER_MIB + CUSTOM_MEMORY_OVERHEAD_MIB) * CUSTOM_MEMORY_MARGIN)
    return None


def volume_short(tag: str, size_bytes: int, installed: list[InstalledModel]) -> bool:
    """A pull prunes every catalog model but the default, so the volume must hold the default, the models
    the catalog doesn't list and the new one."""
    if RUNTIME_VOLUME_MIB is None or any(m.name == tag for m in installed):
        return False
    kept = sum(m.size for m in installed if CATALOG.get(m.name) is None)
    if tag != DEFAULT_ANALYZER_MODEL:
        kept += CATALOG.get(DEFAULT_ANALYZER_MODEL).sizeBytes
    return kept + size_bytes > RUNTIME_VOLUME_MIB * BYTES_PER_MIB


def fit_of(memory_mib: int | None, needs_gpu: bool, short_of_disk: bool) -> str:
    """How the model fits the bundled runtime. A runtime Telark doesn't size is unknown."""
    if RUNTIME_MEMORY_MIB is None:
        return FIT_UNKNOWN
    if needs_gpu and not RUNTIME_GPU:
        return FIT_NEEDS_GPU
    if short_of_disk:
        return FIT_NEEDS_DISK
    # On a GPU the weights load into its memory, whose size the chart doesn't know.
    if RUNTIME_GPU:
        return FIT_FITS
    if memory_mib is None:
        return FIT_UNKNOWN
    if memory_mib <= RUNTIME_MEMORY_MIB:
        return FIT_FITS
    return FIT_TIGHT if memory_mib <= FIT_TIGHT_FACTOR * RUNTIME_MEMORY_MIB else FIT_NEEDS_MEMORY


def _digest_matches(entry: Entry | None, installed: InstalledModel | None) -> bool | None:
    if not (entry and entry.digest and installed and installed.digest):
        return None
    return installed.digest.removeprefix(DIGEST_PREFIX) == entry.digest.removeprefix(DIGEST_PREFIX)


def _mark_recommended(rows: list[ModelInfo]) -> None:
    """The largest offered model that fits; the default while none does or the fit is unknown."""
    fitting = [r for r in rows if r.status == MODEL_STATUS_AVAILABLE and r.fit == FIT_FITS]
    pick = max(fitting, key=lambda r: r.memoryMiB).tag if fitting else DEFAULT_ANALYZER_MODEL
    for row in rows:
        row.recommended = row.tag == pick


class Runtime:
    def __init__(
        self,
        client: httpx.AsyncClient,
        events: Broadcaster,
        clock: Callable[[], float] = time.monotonic,
        mode: str = ANALYZER_MODE,
    ) -> None:
        self._client = client
        self._events = events
        self._clock = clock
        # Nothing may run before the first check proves the runtime reachable. mode and autoPull are
        # deploy-time: the status carries them so the UI never has to guess.
        self.status = RuntimeStatus(state=RUNTIME_STATE_UNREACHABLE, mode=mode, autoPull=OLLAMA_AUTO_PULL)
        self.pull_task: asyncio.Task | None = None
        self._pull_errors: dict[str, str] = {}
        self._pull_published_at = 0.0
        self._in_use = 0
        self._prune_failed = False
        self._installed: list[InstalledModel] = []
        self._load_refused: set[str] = set()

    @property
    def pulling(self) -> bool:
        return self.pull_task is not None and not self.pull_task.done()

    @contextmanager
    def using_model(self) -> Iterator[None]:
        """Held around every call that runs a model: a pull waits for it before deleting models."""
        self._in_use += 1
        try:
            yield
        finally:
            self._in_use -= 1

    def _publish_changed(self) -> None:
        s = self.status
        # The UI replaces its runtime object with this payload, so it carries every status field.
        self._events.publish(EVENT_RUNTIME_CHANGED, "", dict(
            state=s.state, model=s.model, reason=s.reason, mode=s.mode, autoPull=s.autoPull, enabled=s.enabled))

    def _set(self, state: str, model: str, reason: str) -> str:
        s = self.status
        if (s.state, s.model, s.reason) != (state, model, reason):
            s.state, s.model, s.reason = state, model, reason
            self._publish_changed()
        return state

    def set_enabled(self, enabled: bool) -> None:
        """TelarkConfig ai.enabled, for the users who may read the runtime but not the settings."""
        if self.status.enabled != enabled:
            self.status.enabled = enabled
            self._publish_changed()

    async def _probe(self, model: str) -> tuple[str, str, list[str]]:
        """(state, reason, capabilities); a pull's error stays the reason while its model is missing."""
        try:
            self._installed = await ollama.tags(self._client)
        except OllamaAbsent as e:
            return self._failed(RUNTIME_STATE_ABSENT, str(e))
        except OllamaError as e:
            return self._failed(RUNTIME_STATE_UNREACHABLE, str(e))
        try:
            capabilities = await ollama.show(self._client, model)
        except ModelMissing:
            return RUNTIME_STATE_MODEL_MISSING, self._pull_errors.get(model, ""), []
        except OllamaError as e:
            return self._failed(RUNTIME_STATE_UNREACHABLE, str(e))
        # Only the deep loop calls tools; the fast narration needs just an installed model.
        if self.status.mode == MODE_DEEP and CAPABILITY_TOOLS not in capabilities:
            return RUNTIME_STATE_UNSUPPORTED, "", capabilities
        return RUNTIME_STATE_READY, self._load_reason(model), capabilities

    def _failed(self, state: str, error: str) -> tuple[str, str, list[str]]:
        # An OllamaError holds a class name or HTTP status: logged here, never a reason the UI shows.
        if self.status.state != state:
            logger.warning(LOG_RUNTIME_PROBE_FAILED, state, error)
        return state, "", []

    def _load_reason(self, model: str) -> str:
        return RUN_ERROR_INSUFFICIENT_MEMORY if model in self._load_refused else ""

    def set_load_refused(self, model: str, refused: bool) -> None:
        """After each model call: a load the runtime refused for memory stays the reason until one succeeds."""
        if refused:
            self._load_refused.add(model)
        else:
            self._load_refused.discard(model)
        if (self.status.state, self.status.model) == (RUNTIME_STATE_READY, model):
            self._set(RUNTIME_STATE_READY, model, self._load_reason(model))

    async def check(self, model: str) -> str:
        """Probe and publish any change. While a pull runs the state stays pulling."""
        if not self.pulling:
            state, reason, _caps = await self._probe(model)
            # A pull may have started while probing: it owns the state until it ends.
            if not self.pulling:
                return self._set(state, model, reason)
        return RUNTIME_STATE_PULLING

    def ensure_model(self, model: str) -> None:
        """Pull the model only when it is missing, in the catalog, autoPull is on, no pull runs and the volume
        has room for it."""
        if not (self.status.state == RUNTIME_STATE_MODEL_MISSING and OLLAMA_AUTO_PULL and not self.pulling
                and pull_allowed(model)):
            return
        if self.disk_short(model):
            self._pull_errors[model] = API_ERROR_INSUFFICIENT_DISK
            return
        self.start_pull(model)

    def disk_short(self, model: str) -> bool:
        """For a catalog tag, against the models the last probe listed."""
        return volume_short(model, CATALOG.get(model).sizeBytes, self._installed)

    def start_pull(self, model: str) -> None:
        if self.pulling:
            return
        # The config poll retries a failed pull every tick: only the first failure of a streak is logged.
        retry = self._pull_errors.pop(model, None) is not None
        self._set(RUNTIME_STATE_PULLING, model, "")
        self.pull_task = asyncio.create_task(self._pull(model, quiet=retry))

    async def _pull(self, model: str, quiet: bool = False) -> None:
        try:
            if OLLAMA_PRUNE_MODELS:
                await self._prune(keep=model)
            async with asyncio.timeout(PULL_DEADLINE_S):
                await ollama.pull(self._client, model, self._on_progress)
        except Exception as e:  # any failure ends the pull; the re-check below reports the state
            if not quiet:
                logger.warning(LOG_PULL_FAILED, type(e).__name__)
            full = OLLAMA_NO_SPACE_MARKER in str(e).lower()
            self._pull_errors[model] = RUNTIME_REASON_DISK_FULL if full else RUNTIME_REASON_PULL_FAILED
        self.status.pull = None
        state, reason, _caps = await self._probe(model)
        self._set(state, model, reason)

    async def sync(self, exporter_client: httpx.AsyncClient | None) -> None:
        """One config-poll step. GET runtime runs it too, so a model saved in Settings shows at once."""
        await exporter.refresh(exporter_client)
        cfg = exporter.current()
        self.set_enabled(cfg.enabled)
        await self.check(cfg.model)
        if cfg.enabled:
            self.ensure_model(cfg.model)
        await self.prune_idle(cfg.model)

    async def prune_idle(self, model: str) -> None:
        """A switch to an installed model starts no pull: the config poll deletes the leftovers once it is ready."""
        if (not OLLAMA_PRUNE_MODELS or self.pulling or self._in_use
                or (self.status.state, self.status.model) != (RUNTIME_STATE_READY, model)):
            return
        try:
            await self._prune(keep=model)
        except OllamaError as e:
            # Retried every poll: only the first failure of a streak is logged.
            if not self._prune_failed:
                logger.warning(LOG_PRUNE_FAILED, type(e).__name__)
            self._prune_failed = True
            return
        self._prune_failed = False

    async def _prune(self, keep: str) -> None:
        """The volume holds the default plus one catalog model, never the old one beside the new."""
        while self._in_use:
            await asyncio.sleep(MODEL_IN_USE_POLL_S)
        for installed in await ollama.tags(self._client):
            name = installed.name
            if CATALOG.get(name) is not None and name not in (keep, DEFAULT_ANALYZER_MODEL):
                await ollama.delete(self._client, name)

    def _on_progress(self, progress: PullProgress) -> None:
        last = self.status.pull
        self.status.pull = progress
        now = self._clock()
        # Ollama sends many lines per second; unthrottled they would overflow every SSE queue.
        if last is None or last.status != progress.status or now - self._pull_published_at >= PULL_PROGRESS_INTERVAL_S:
            self._pull_published_at = now
            self._events.publish(EVENT_RUNTIME_PULL, "", progress.model_dump())

    async def validate(self, model: str) -> ValidateModelResponse:
        """Report whether the model can run the analyzer; never changes the runtime state."""
        entry = CATALOG.find(model)
        resp = ValidateModelResponse(model=model)
        if entry:
            resp.license, resp.licenseUrl, resp.category = entry.license.name, entry.license.url, entry.license.category
            resp.aup, resp.warning = entry.aup, entry.warning
        if not re.fullmatch(MODEL_NAME_PATTERN, model):
            resp.reason = VALIDATE_REASON_INVALID_MODEL_NAME
            return resp
        state, _reason, resp.capabilities = await self._probe(model)
        resp.reason = _VALIDATE_REASONS[state]
        resp.ok = state == RUNTIME_STATE_READY
        return resp

    async def models(self) -> ModelsResponse:
        """The catalog as this runtime sees it, plus every installed model the catalog doesn't list."""
        try:
            self._installed = await ollama.tags(self._client)
        except OllamaError:
            self._installed = []
        installed = {m.name: m for m in self._installed}
        rows = [self._row(e.tag, e, e.status, installed.get(e.tag))
                for e in CATALOG.models if e.status != MODEL_STATUS_BLOCKED or e.tag in installed]
        for name, model in installed.items():
            if CATALOG.get(name) is None:
                rows.append(await self._custom_row(name, model))
        _mark_recommended(rows)
        return ModelsResponse(managed=RUNTIME_MEMORY_MIB is not None, models=rows, profiles=CATALOG.profiles)

    def _row(self, tag: str, entry: Entry | None, status: str, installed: InstalledModel | None) -> ModelInfo:
        size = (entry.sizeBytes if entry else 0) or (installed.size if installed else 0)
        need = memory_need(entry, size)
        gpu = bool(entry and entry.needs and entry.needs.gpu)
        fit = fit_of(need, gpu, volume_short(tag, size, self._installed))
        row = ModelInfo(tag=tag, status=status, sizeBytes=size, memoryMiB=need or 0, gpu=gpu, fit=fit,
                        installed=installed is not None, digestMatches=_digest_matches(entry, installed))
        if fit in (FIT_TIGHT, FIT_NEEDS_MEMORY, FIT_NEEDS_GPU):
            row.profile = CATALOG.profile_for(need, gpu)
        if entry:
            row.publisher, row.tier, row.license, row.aup = entry.publisher, entry.tier, entry.license, entry.aup
            row.warning, row.digest, row.capabilities, row.note = entry.warning, entry.digest, entry.capabilities, entry.note
        return row

    async def _custom_row(self, name: str, installed: InstalledModel) -> ModelInfo:
        """An installed tag the catalog names only by its model (a blocked license), or not at all."""
        family = CATALOG.find(name)
        if family:
            row = self._row(name, None, family.status, installed)
            row.license, row.warning, row.publisher = family.license, family.warning, family.publisher
            return row
        row = self._row(name, None, MODEL_STATUS_CUSTOM, installed)
        try:
            row.license = License(name=await ollama.show_license(self._client, name))
        except OllamaError:
            pass
        return row
