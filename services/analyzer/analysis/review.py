"""The review's read-only gather: everything the recommendation rules read, with a completeness flag per family.

GET only, like the tools: the app's workloads and their pods (reused from this run's
status reads when present), four lists per app namespace (Services, PodDisruptionBudgets,
HorizontalPodAutoscalers, NetworkPolicies), one pod probe per selector Service, the
protection plans from the exporter, the analyzer's own usage samples, discovery's image
records of each reviewed workload and the scanner's summaries (Valkey, read-only). A read that
fails, times out, is truncated or comes after the review wall leaves its family
incomplete: its rules then neither create nor resolve a card. A workload GET that
answers 404 is no failure: the workload is gone, and its cards resolve.
"""

from __future__ import annotations

import asyncio
import base64
import json
import time
from collections.abc import Callable, Iterator
from dataclasses import dataclass, field

import httpx
from redis import RedisError

from core import exporter
from core.config import ANALYZER_REVIEW_WORKLOADS_MAX, ANALYZER_USAGE_MIN_SAMPLES, ANALYZER_USAGE_MIN_SPAN_SEC
from core.constants import (
    EVENT_NAMESPACES_MAX,
    FAMILY_APP,
    FAMILY_DOCUMENT,
    FAMILY_EVENTS,
    FAMILY_IMAGES,
    FAMILY_PLANS,
    FAMILY_SCANS,
    FAMILY_SERVICES,
    FAMILY_USAGE,
    FAMILY_WORKLOADS,
    BASE64_QUANTUM,
    IMAGES_BUCKET_CPU_P95,
    IMAGES_BUCKET_HOUR_S,
    IMAGES_BUCKET_KIB,
    IMAGES_BUCKET_MEM_P95_KIB,
    IMAGES_BUCKET_SAMPLES,
    IMAGES_CMP_KEY,
    IMAGES_CMP_STALE_S,
    IMAGES_META_KEY,
    IMAGES_META_LAST_PASS,
    IMAGES_REPOSITORY_KEY,
    IMAGES_SCAN_LAST_CHECK,
    IMAGES_SCAN_META_KEY,
    IMAGES_SCAN_SCANNED,
    IMAGES_SCAN_SETTINGS_KEY,
    IMAGES_SCAN_STALE_S,
    IMAGES_SCAN_SUMMARY_KEY,
    IMAGES_STALE_S,
    IMAGES_USAGE_HOURLY_KEY,
    IMAGES_USAGE_LAST_SAMPLE,
    IMAGES_USAGE_META_KEY,
    IMAGES_USAGE_STALE_S,
    IMAGES_VALUE_MAX_BYTES,
    IMAGES_WC_KEY,
    INSIGHT_CATEGORY_RECOMMENDATION,
    INSIGHT_STATUS_RESOLVED,
    K8S_PARAM_LABEL_SELECTOR,
    K8S_PARAM_LIMIT,
    K8S_PODS_PATH,
    K8S_WORKLOAD_PATH,
    KIND_SERVICE,
    LIST_CONTINUE_FIELD,
    NAMESPACE_LIST_LIMIT,
    NAMESPACE_LISTS,
    REVIEW_WALL_S,
    SELECTOR_EXPRESSION_TEMPLATES,
    SELECTOR_SEPARATOR,
    SUBJECT_TEMPLATE,
    TOOL_GET_RECENT_EVENTS,
    TOOL_TIMEOUT_S,
    USAGE_CPU_MILLI,
    USAGE_MEM_BYTES,
    USAGE_SAMPLE_CONTAINERS,
    USAGE_SAMPLE_TIME,
    USAGE_SAMPLES_MAX,
    VARINT_DATA_MASK,
    VARINT_MORE,
    VARINT_SHIFT,
    WORKLOAD_KINDS,
)
from core.exporter import ExporterUnavailable
from core.models import AppInsights, Run
from tools.app_tools import app_namespaces
from tools.k8s_tools import K8s, K8sError

# A workload GET's answer for a 404, compared by identity.
_GONE: dict = {}


@dataclass
class WorkloadInput:
    kind: str
    name: str
    namespace: str
    subject: str
    obj: dict
    pods: list[dict]


@dataclass(frozen=True)
class Scan:
    critical: int
    high: int
    fixable_critical: int
    database_at: int
    # The distribution stopped its security updates, so the counts may be too low.
    end_of_life: bool


@dataclass
class ReviewInputs:
    app: dict
    doc: AppInsights
    namespaces: list[str]
    excluded: list[str] = field(default_factory=list)
    # (namespace, subject) -> the workload object and its pods
    workloads: dict[tuple[str, str], WorkloadInput] = field(default_factory=dict)
    # (namespace, kind, name) of listed workloads whose GET answered 404: the Application's list outlived them.
    gone: set[tuple[str, str, str]] = field(default_factory=set)
    # True when the app has more workloads than ANALYZER_REVIEW_WORKLOADS_MAX (rules over all of them skip)
    capped: bool = False
    # family -> namespace -> items (None = that list is incomplete)
    lists: dict[str, dict[str, list[dict] | None]] = field(default_factory=dict)
    # (namespace, service) -> pods its selector matches (0 or 1, limit=1); None = unread
    selector_pods: dict[tuple[str, str], int | None] = field(default_factory=dict)
    # (namespace, subject) -> usage samples, oldest first
    usage: dict[tuple[str, str], list[dict]] = field(default_factory=dict)
    # (namespace, subject) -> discovery's container image records ([] = no key: nothing to report)
    images: dict[tuple[str, str], list[dict]] = field(default_factory=dict)
    # (namespace, subject) -> discovery's fresh before-and-after verdicts, one per container whose version changed
    comparisons: dict[tuple[str, str], list[dict]] = field(default_factory=dict)
    # digest -> its vulnerability counts; a pending, failed or unsupported version has no entry, never a zero one
    scans: dict[str, Scan] = field(default_factory=dict)
    # repository -> the inventory's versions running outside the excluded namespaces
    versions: dict[str, list[dict]] = field(default_factory=dict)
    plans: list[dict] | None = None
    env_names: dict[str, str] | None = None
    events: list[dict] = field(default_factory=list)
    complete: set[str] = field(default_factory=set)
    gets: int = 0

    def items(self, family: str, namespace: str) -> list[dict] | None:
        return self.lists.get(family, {}).get(namespace)


class _Reader:
    """K8s.get with the per-read timeout and the review wall; None for any failure, `not_found` for a 404.
    Counts every request."""

    def __init__(self, k8s: K8s, inputs: ReviewInputs, deadline: float, clock: Callable[[], float]) -> None:
        self._k8s, self._inputs, self._deadline, self._clock = k8s, inputs, deadline, clock

    async def get(self, path: str, params: dict | None = None, not_found: dict | None = None) -> dict | None:
        if self._clock() >= self._deadline:
            return None
        self._inputs.gets += 1
        try:
            async with asyncio.timeout(TOOL_TIMEOUT_S):
                return await self._k8s.get(path, params)
        except K8sError as e:
            return not_found if e.status == httpx.codes.NOT_FOUND else None
        except (TimeoutError, httpx.HTTPError, ValueError):
            return None

    async def list(self, path: str, params: dict | None = None) -> list[dict] | None:
        """A list read; truncated (a continue token) counts as failed."""
        body = await self.get(path, {K8S_PARAM_LIMIT: NAMESPACE_LIST_LIMIT, **(params or {})})
        if body is None or (body.get("metadata") or {}).get(LIST_CONTINUE_FIELD):
            return None
        return body.get("items") or []


def selector_string(selector: dict | None) -> str:
    """A metav1.LabelSelector as a labelSelector query; '' for an empty or missing one."""
    selector = selector or {}
    parts = [f"{k}={v}" for k, v in (selector.get("matchLabels") or {}).items()]
    for expr in selector.get("matchExpressions") or []:
        template = SELECTOR_EXPRESSION_TEMPLATES.get(expr.get("operator"))
        if template:
            parts.append(template.format(key=expr.get("key"), values=SELECTOR_SEPARATOR.join(expr.get("values") or [])))
    return SELECTOR_SEPARATOR.join(parts)


def _workload_entries(app: dict, doc: AppInsights, excluded: list[str]) -> list[tuple[str, str, str]]:
    """(namespace, kind, name) of the app's workloads: those with an active incident first, then overview order."""
    entries = list(dict.fromkeys(
        (res.get("namespace"), (res.get("kind") or "").lower(), res.get("name"))
        for res in app.get("resources") or []
        if (res.get("kind") or "").lower() in WORKLOAD_KINDS and res.get("namespace") not in excluded))
    incident = [(c.params.get("namespace"), c.subject) for c in doc.insights
                if c.category != INSIGHT_CATEGORY_RECOMMENDATION and c.status != INSIGHT_STATUS_RESOLVED]
    # A card that names no namespace predates incident ids with one: it matches the workload in any namespace.
    return sorted(entries, key=lambda e: not any(
        subject == SUBJECT_TEMPLATE.format(kind=e[1], name=e[2]) and ns in (None, e[0]) for ns, subject in incident))


async def _workload_pods(reader: _Reader, run: Run, namespace: str, subject: str, obj: dict) -> list[dict] | None:
    pods = run.pods_cache.get((namespace, subject))
    if pods is not None:
        return pods
    selector = selector_string((obj.get("spec") or {}).get("selector"))
    return await reader.list(K8S_PODS_PATH.format(namespace=namespace),
                             {K8S_PARAM_LABEL_SELECTOR: selector}) if selector else []


async def _workloads(inputs: ReviewInputs, reader: _Reader, run: Run, entries: list[tuple[str, str, str]]) -> bool:
    ok = True
    for namespace, kind, name in entries:
        subject = SUBJECT_TEMPLATE.format(kind=kind, name=name)
        # This run's status read of the same workload (same namespace) is reused: no second GET.
        obj = _GONE if (namespace, subject) in run.gone else run.spec_cache.get((namespace, subject))
        if obj is None:
            obj = await reader.get(K8S_WORKLOAD_PATH.format(namespace=namespace, resource=WORKLOAD_KINDS[kind][1],
                                                            name=name), not_found=_GONE)
        if obj is _GONE:
            inputs.gone.add((namespace, kind, name))
            continue
        if obj is None or (pods := await _workload_pods(reader, run, namespace, subject, obj)) is None:
            ok = False
            continue
        inputs.workloads[(namespace, subject)] = WorkloadInput(kind, name, namespace, subject, obj, pods)
    return ok


def _service_selector(inputs: ReviewInputs, namespace: str, name: str) -> dict:
    service = next((s for s in inputs.items(FAMILY_SERVICES, namespace) or []
                    if (s.get("metadata") or {}).get("name") == name), None)
    return ((service or {}).get("spec") or {}).get("selector") or {}


async def _selector_pods(inputs: ReviewInputs, reader: _Reader, excluded: list[str]) -> None:
    for res in inputs.app.get("resources") or []:
        namespace, name = res.get("namespace"), res.get("name")
        if (res.get("kind") or "").lower() != KIND_SERVICE or namespace in excluded:
            continue
        selector = _service_selector(inputs, namespace, name)
        if not selector:
            continue
        body = await reader.get(K8S_PODS_PATH.format(namespace=namespace),
                                {K8S_PARAM_LABEL_SELECTOR: selector_string({"matchLabels": selector}),
                                 K8S_PARAM_LIMIT: 1})
        inputs.selector_pods[(namespace, name)] = None if body is None else len(body.get("items") or [])


def _image_record(raw: str) -> dict | None:
    if len(raw.encode()) > IMAGES_VALUE_MAX_BYTES:
        return None
    try:
        record = json.loads(raw)
    except ValueError:
        return None
    return record if isinstance(record, dict) else None


def _image_records(fields: dict[str, str]) -> list[dict]:
    return [r for raw in fields.values() if (r := _image_record(raw)) is not None]


async def _fresh(redis, key: str, field: str, now_s: float, stale_s: int) -> bool:
    # A stamp far ahead of this clock would keep a dead writer's records complete forever.
    last = await redis.hget(key, field)
    return (last or "").isdigit() and abs(now_s - int(last)) <= stale_s


async def _images(inputs: ReviewInputs, redis, now_s: float) -> bool:
    """The image records of every reviewed workload; False when Valkey fails or the collector's last pass is stale."""
    try:
        if not await _fresh(redis, IMAGES_META_KEY, IMAGES_META_LAST_PASS, now_s, IMAGES_STALE_S):
            return False
        for key, wl in inputs.workloads.items():
            fields = await redis.hgetall(IMAGES_WC_KEY.format(namespace=wl.namespace, kind=wl.kind, name=wl.name))
            inputs.images[key] = _image_records(fields)
            verdicts = await redis.hgetall(IMAGES_CMP_KEY.format(namespace=wl.namespace, kind=wl.kind, name=wl.name))
            inputs.comparisons[key] = [r for r in _image_records(verdicts)
                                       if isinstance(r.get("at"), int) and abs(now_s - r["at"]) <= IMAGES_CMP_STALE_S]
    except RedisError:
        return False
    return True


def _scan(raw: str | None) -> Scan | None:
    """A summary's counts, without its repository: the scanner may have pulled the digest from an excluded one."""
    summary = _image_record(raw or "")
    if summary is None or summary.get("state") != IMAGES_SCAN_SCANNED:
        return None
    try:
        counts, fixable = summary["findings"]["counts"], summary["findings"]["fixable"]
        scan = Scan(counts["critical"], counts["high"], fixable["critical"], summary["dbUpdatedAt"],
                    summary.get("osEndOfLife") is True)
    except (KeyError, TypeError):
        return None
    numbers = (scan.critical, scan.high, scan.fixable_critical, scan.database_at)
    return scan if all(isinstance(n, int) for n in numbers) else None


async def _scanning(redis, now_s: float) -> bool:
    # As the scanner reads its settings: a missing or unreadable copy means enabled.
    conf = _image_record(await redis.get(IMAGES_SCAN_SETTINGS_KEY) or "") or {}
    return (conf.get("enabled") is not False
            and await _fresh(redis, IMAGES_SCAN_META_KEY, IMAGES_SCAN_LAST_CHECK, now_s, IMAGES_SCAN_STALE_S))


def _runs_outside(version: dict, excluded: list[str]) -> bool:
    refs = version.get("workloads")
    return (isinstance(version.get("digest"), str) and isinstance(refs, list)
            and any(isinstance(ref, dict) and ref.get("namespace") not in excluded for ref in refs))


async def _scans(inputs: ReviewInputs, redis, now_s: float) -> bool:
    """The vulnerability counts of the versions the image records name and of the other running versions of their
    repositories; False when Valkey fails, scanning is off or the scanner stopped."""
    records = [r for found in inputs.images.values() for r in found]
    try:
        if not await _scanning(redis, now_s):
            return False
        for repository in sorted({r["repository"] for r in records if isinstance(r.get("repository"), str)}):
            stored = await redis.hgetall(IMAGES_REPOSITORY_KEY.format(repository=repository))
            inputs.versions[repository] = [v for v in _image_records(stored) if _runs_outside(v, inputs.excluded)]
        named = [r.get(key) for r in records for key in ("digest", "prevDigest")]
        named += [v["digest"] for versions in inputs.versions.values() for v in versions]
        digests = sorted({d for d in named if isinstance(d, str) and d})
        summaries = await redis.hmget(IMAGES_SCAN_SUMMARY_KEY, digests) if digests else []
    except RedisError:
        return False
    inputs.scans = {d: scan for d, raw in zip(digests, summaries, strict=True) if (scan := _scan(raw)) is not None}
    return True


def _bucket(raw: str) -> list[int] | None:
    """The fields of one of discovery's rollup buckets (base64 of unsigned varints); None when it is not one."""
    try:
        data = base64.b64decode(raw + "=" * (-len(raw) % BASE64_QUANTUM), validate=True)
    except ValueError:
        return None
    fields, value, shift = [], 0, 0
    for byte in data:
        value |= (byte & VARINT_DATA_MASK) << shift
        shift += VARINT_SHIFT
        if not byte & VARINT_MORE:
            fields.append(value)
            value, shift = 0, 0
    return fields if shift == 0 and len(fields) > IMAGES_BUCKET_MEM_P95_KIB else None


def _hourly_buckets(fields: dict[str, str]) -> Iterator[tuple[int, list[int]]]:
    for hour, raw in fields.items():
        bucket = _bucket(raw)
        if bucket is None or not hour.isdigit() or not bucket[IMAGES_BUCKET_SAMPLES]:
            continue
        yield int(hour), bucket


async def _usage_samples(redis, wl: WorkloadInput, records: list[dict]) -> list[dict]:
    hours: dict[int, dict] = {}
    for record in records:
        # The earlier digest first, so the current one wins the hours both ran in.
        for digest in (record.get("prevDigest"), record.get("digest")):
            if not digest or not record.get("repository") or not record.get("container"):
                continue
            fields = await redis.hgetall(IMAGES_USAGE_HOURLY_KEY.format(
                repository=record["repository"], digest=digest, namespace=wl.namespace, kind=wl.kind,
                name=wl.name, container=record["container"]))
            for hour, bucket in _hourly_buckets(fields):
                hours.setdefault(hour, {})[record["container"]] = {
                    USAGE_CPU_MILLI: bucket[IMAGES_BUCKET_CPU_P95],
                    USAGE_MEM_BYTES: bucket[IMAGES_BUCKET_MEM_P95_KIB] * IMAGES_BUCKET_KIB}
    return [{USAGE_SAMPLE_TIME: hour * IMAGES_BUCKET_HOUR_S, USAGE_SAMPLE_CONTAINERS: containers}
            for hour, containers in sorted(hours.items())][-USAGE_SAMPLES_MAX:]


async def _usage(inputs: ReviewInputs, redis, now_s: float) -> bool:
    """Per reviewed workload, discovery's hourly rollups of the digest each container runs and of the one it ran
    before, as samples (the hour's p95 per replica); False when Valkey fails or the sampler is off or stale."""
    try:
        if not await _fresh(redis, IMAGES_USAGE_META_KEY, IMAGES_USAGE_LAST_SAMPLE, now_s, IMAGES_USAGE_STALE_S):
            return False
        for key, wl in inputs.workloads.items():
            inputs.usage[key] = await _usage_samples(redis, wl, inputs.images.get(key, []))
    except RedisError:
        return False
    return True


def sufficient(samples: list[dict]) -> bool:
    """Enough usage history to judge: ANALYZER_USAGE_MIN_SAMPLES samples over ANALYZER_USAGE_MIN_SPAN_SEC."""
    return (len(samples) >= ANALYZER_USAGE_MIN_SAMPLES
            and samples[-1][USAGE_SAMPLE_TIME] - samples[0][USAGE_SAMPLE_TIME] >= ANALYZER_USAGE_MIN_SPAN_SEC)


async def _namespace_lists(inputs: ReviewInputs, reader: _Reader, cache: dict) -> None:
    for family, path in NAMESPACE_LISTS.items():
        lists = inputs.lists.setdefault(family, {})
        for namespace in inputs.namespaces:
            if (family, namespace) not in cache:
                items = await reader.list(path.format(namespace=namespace))
                # Only a complete list is shared: a failure is this app's, the next one reads again.
                if items is None:
                    lists[namespace] = None
                    continue
                cache[(family, namespace)] = items
            lists[namespace] = cache[(family, namespace)]
        if all(items is not None for items in lists.values()):
            inputs.complete.add(family)


async def gather(app: dict, doc: AppInsights, run: Run, k8s: K8s | None, exporter_client: httpx.AsyncClient,
                 redis, ns_cache: dict | None = None, in_run: bool = False,
                 clock: Callable[[], float] = time.monotonic) -> ReviewInputs:
    """Every input of one app's review. `ns_cache` (one per sweep tick) shares the namespace lists between apps."""
    deadline = clock() + REVIEW_WALL_S
    inputs = ReviewInputs(app=app, doc=doc, namespaces=app_namespaces(run)[:EVENT_NAMESPACES_MAX],
                          excluded=run.excluded)
    inputs.complete |= {FAMILY_APP, FAMILY_DOCUMENT}
    # Only an analysis run read this app's events (fast path, last hour); a sweep review has none.
    if in_run and run.calls[TOOL_GET_RECENT_EVENTS] and not run.truncated:
        inputs.events = list(run.events_cache)
        inputs.complete.add(FAMILY_EVENTS)
    try:
        inputs.plans, inputs.env_names = await exporter.plans_snapshot(exporter_client, time.time())
        inputs.complete.add(FAMILY_PLANS)
    except ExporterUnavailable:
        pass
    if k8s is None:
        return inputs

    reader = _Reader(k8s, inputs, deadline, clock)
    await _namespace_lists(inputs, reader, {} if ns_cache is None else ns_cache)

    entries = _workload_entries(app, doc, run.excluded)
    inputs.capped = len(entries) > ANALYZER_REVIEW_WORKLOADS_MAX
    if await _workloads(inputs, reader, run, entries[:ANALYZER_REVIEW_WORKLOADS_MAX]):
        inputs.complete.add(FAMILY_WORKLOADS)
    if await _images(inputs, redis, time.time()):
        inputs.complete.add(FAMILY_IMAGES)
        # The rollups are keyed by the digests the image records name.
        if await _usage(inputs, redis, time.time()):
            inputs.complete.add(FAMILY_USAGE)
        if await _scans(inputs, redis, time.time()):
            inputs.complete.add(FAMILY_SCANS)
    await _selector_pods(inputs, reader, run.excluded)
    return inputs
