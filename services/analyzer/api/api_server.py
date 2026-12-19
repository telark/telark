"""HTTP API for the local analyzer: status probes, manual analyze, triage, runtime status/validate/pull and the SSE
stream."""

from __future__ import annotations

import asyncio
import json
import re
from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import AbstractAsyncContextManager

from fastapi import Depends, FastAPI, Header, Request, status
from fastapi.exceptions import RequestValidationError
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse, Response, StreamingResponse
from pydantic import BaseModel
from redis import RedisError
from starlette.exceptions import HTTPException
from starlette.requests import cookie_parser
from starlette.types import ASGIApp, Message, Receive, Scope, Send

from analysis.insights import TriageError, apply_triage, mark_queued
from api.authz import require_any
from core import exporter
from core.app_logger import logger
from core.config import CORS_ALLOWED_ORIGINS, OLLAMA_AUTO_PULL, SESSION_COOKIE
from core.constants import (
    ACTION_ANALYZE_INSIGHTS,
    ACTION_CONTROL_AI_INSIGHTS,
    ACTION_TRIAGE_INSIGHTS,
    ANALYZER_QUEUE_MAX,
    ANALYZE_PATH,
    API_ERROR_ANALYZER_DISABLED,
    API_ERROR_AUTO_PULL_DISABLED,
    API_ERROR_COOLDOWN_ACTIVE,
    API_ERROR_CSRF_HEADER_MISSING,
    API_ERROR_INVALID_APP,
    API_ERROR_INVALID_REQUEST,
    API_ERROR_INSUFFICIENT_DISK,
    API_ERROR_MODEL_NOT_ALLOWED,
    API_ERROR_QUEUE_FULL,
    API_ERROR_SESSION_COOKIE_DUPLICATE,
    API_ERROR_TOO_MANY_STREAMS,
    APP_KEY_SEPARATOR,
    APPS_SEPARATOR,
    ASGI_FIELD_BODY,
    ASGI_HEADER_COOKIE,
    ASGI_HEADER_REQUESTED_WITH,
    ASGI_HEADER_SERVICE_TOKEN,
    ASGI_HEADER_SESSION_TOKEN,
    ASGI_MESSAGE_HTTP_REQUEST,
    ASGI_SCOPE_HTTP,
    CORS_ALLOWED_HEADERS,
    CORS_ALLOWED_METHODS,
    CORS_MAX_AGE_S,
    DNS1123_LABEL_PATTERN,
    ENVELOPE_CODE,
    ENVELOPE_DATA,
    ENVELOPE_MESSAGE,
    ENVELOPE_OPERATION,
    ENVELOPE_STATUS,
    EVENT_ANALYSIS_QUEUED,
    EVENT_INSIGHT_UPDATED,
    EVENTS_PATH,
    FIELD_GENERATION,
    FIELD_NAME,
    FIELD_NAMESPACE,
    FIELD_TRIGGER,
    HEADER_CONTENT_LENGTH,
    HEADER_SESSION_TOKEN,
    LOG_ANALYZE_FAILED,
    LOG_QUEUED_NOT_STAMPED,
    LOG_TRIAGE_FAILED,
    METHOD_GET,
    METHOD_POST,
    MSG_BODY_TOO_LARGE,
    MODE_DEEP,
    MODEL_NAME_PATTERN,
    OPERATION_ERROR,
    OPERATION_SUCCESS,
    PERMISSION_LEVEL_CONTRIBUTOR,
    PERMISSION_LEVEL_OWNER,
    PERMISSION_LEVEL_READONLY,
    PROBE_KEY_SERVICE,
    PROBE_KEY_STATUS,
    PROBE_PATHS,
    READY_PING_TIMEOUT_S,
    REQUEST_BODY_MAX_BYTES,
    REVIEW_ID_PREFIX,
    RUN_ERROR_APP_NOT_FOUND,
    RUN_ERROR_MODEL_NOT_INSTALLED,
    RUN_ERROR_STORAGE_UNAVAILABLE,
    RUN_STATUS_QUEUED,
    RUN_STATUS_RUNNING,
    RUNTIME_MODELS_PATH,
    RUNTIME_PATH,
    RUNTIME_PULL_PATH,
    RUNTIME_REASON_TEMPLATE,
    RUNTIME_STATE_ABSENT,
    RUNTIME_STATE_READY,
    RUNTIME_STATE_UNREACHABLE,
    RUNTIME_VALIDATE_PATH,
    SAFE_METHODS,
    SCOPE_INSIGHTS,
    SCOPE_SETTINGS,
    SERVICE_NAME,
    SSE_CONNECTED,
    SSE_EVENT_TEMPLATE,
    SSE_HEADERS,
    SSE_MEDIA_TYPE,
    SSE_PING,
    SSE_PING_S,
    SSE_RECHECK_S,
    STATUS_ALIVE,
    STATUS_LIVE_PATH,
    STATUS_NOT_READY,
    STATUS_READY,
    STATUS_READY_PATH,
    STREAM_JOBS,
    STREAM_MAX_LEN,
    TRIAGE_ERROR_INVALID,
    TRIAGE_ERROR_NOT_FOUND,
    TRIAGE_PATH,
    TRIGGER_MANUAL,
    VALIDATE_REASON_INVALID_MODEL_NAME,
    VALIDATE_REASON_MODEL_LACKS_TOOLS,
)
from core.events import Broadcaster
from core.exporter import AppNotFound, ExporterUnavailable
from core.helpers import app_ref, inflight_key, now_rfc3339, primary_namespace
from core.models import AnalyzeResponse, AppInsights, Subscription, TriageRequest, ValidateModelRequest
from providers.runtime import pull_allowed

# (method, path) -> alternatives, any one of which admits the caller. Each is (scope, min level, denyable
# action): an x-ware Read/Write/Own/Denyable requirement. The status probes are public and absent on purpose.
_CONTROL_AI = (SCOPE_SETTINGS, PERMISSION_LEVEL_OWNER, ACTION_CONTROL_AI_INSIGHTS)
# The Settings AI section streams and reads the runtime too, for users who may not see insights.
_INSIGHTS_OR_SETTINGS_READ = (
    (SCOPE_INSIGHTS, PERMISSION_LEVEL_READONLY, None),
    (SCOPE_SETTINGS, PERMISSION_LEVEL_OWNER, None),
)
ROUTE_REQUIREMENTS: dict[tuple[str, str], tuple[tuple[str, str, str | None], ...]] = {
    (METHOD_POST, ANALYZE_PATH): ((SCOPE_INSIGHTS, PERMISSION_LEVEL_CONTRIBUTOR, ACTION_ANALYZE_INSIGHTS),),
    (METHOD_GET, EVENTS_PATH): _INSIGHTS_OR_SETTINGS_READ,
    (METHOD_GET, RUNTIME_PATH): _INSIGHTS_OR_SETTINGS_READ,
    (METHOD_GET, RUNTIME_MODELS_PATH): _INSIGHTS_OR_SETTINGS_READ,
    (METHOD_POST, RUNTIME_VALIDATE_PATH): (_CONTROL_AI,),
    (METHOD_POST, RUNTIME_PULL_PATH): (_CONTROL_AI,),
    (METHOD_POST, TRIAGE_PATH): ((SCOPE_INSIGHTS, PERMISSION_LEVEL_CONTRIBUTOR, ACTION_TRIAGE_INSIGHTS),),
}

_TRIAGE_STATUS = {
    TRIAGE_ERROR_NOT_FOUND: status.HTTP_404_NOT_FOUND,
    TRIAGE_ERROR_INVALID: status.HTTP_409_CONFLICT,
}

# runtime.validate reason -> HTTP status; '' (ready) is 200.
_VALIDATE_STATUS = {
    VALIDATE_REASON_INVALID_MODEL_NAME: status.HTTP_400_BAD_REQUEST,
    RUNTIME_REASON_TEMPLATE.format(RUNTIME_STATE_ABSENT): status.HTTP_503_SERVICE_UNAVAILABLE,
    RUNTIME_REASON_TEMPLATE.format(RUNTIME_STATE_UNREACHABLE): status.HTTP_503_SERVICE_UNAVAILABLE,
    RUN_ERROR_MODEL_NOT_INSTALLED: status.HTTP_404_NOT_FOUND,
    VALIDATE_REASON_MODEL_LACKS_TOOLS: status.HTTP_422_UNPROCESSABLE_CONTENT,
}


def envelope(status_code: int, data: BaseModel | dict | None = None, message: str = "") -> JSONResponse:
    """The Go response envelope (GenericResponse, internal/api/response/base.go); message and data are omitempty."""
    body: dict = {
        ENVELOPE_STATUS: status_code,
        ENVELOPE_OPERATION: OPERATION_SUCCESS if status_code < status.HTTP_400_BAD_REQUEST else OPERATION_ERROR,
    }
    if message:
        body[ENVELOPE_MESSAGE] = message
    if data is not None:
        body[ENVELOPE_DATA] = data.model_dump() if isinstance(data, BaseModel) else data
    return JSONResponse(body, status_code=status_code)


def _error(status_code: int, code: str) -> JSONResponse:
    return envelope(status_code, {ENVELOPE_CODE: code})


def valid_app(namespace: str, name: str) -> bool:
    return bool(re.fullmatch(DNS1123_LABEL_PATTERN, namespace) and re.fullmatch(DNS1123_LABEL_PATTERN, name))


def parse_apps(raw: str, excluded: list[str]) -> set[str]:
    """?apps= exactly as discovery parses it, minus the apps whose namespace is excluded."""
    kept = set()
    for key in (part.strip() for part in raw.split(APPS_SEPARATOR)):
        namespace, sep, _name = key.partition(APP_KEY_SEPARATOR)
        if sep and namespace not in excluded:
            kept.add(key)
    return kept


class BodyLimit:
    """Refuses a request body over max_bytes before FastAPI buffers it (it reads the body before the session check)."""

    def __init__(self, app: ASGIApp, max_bytes: int = REQUEST_BODY_MAX_BYTES) -> None:
        self.app = app
        self.max_bytes = max_bytes

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != ASGI_SCOPE_HTTP:
            await self.app(scope, receive, send)
            return
        length = dict(scope["headers"]).get(HEADER_CONTENT_LENGTH)
        if length is not None and (not length.isdigit() or int(length) > self.max_bytes):
            await envelope(status.HTTP_413_CONTENT_TOO_LARGE, message=MSG_BODY_TOO_LARGE)(scope, receive, send)
            return
        received = 0

        async def limited() -> Message:
            nonlocal received
            message = await receive()
            if message["type"] == ASGI_MESSAGE_HTTP_REQUEST:
                received += len(message.get(ASGI_FIELD_BODY, b""))
                # An HTTPException: FastAPI turns any other error raised while reading the body into a 400.
                if received > self.max_bytes:
                    raise HTTPException(status.HTTP_413_CONTENT_TOO_LARGE, MSG_BODY_TOO_LARGE)
            return message

        await self.app(scope, limited, send)


class SessionCookie:
    """x-ware's session rule: a browser's session rides in the cookie, which becomes X-Session-Token, and an API
    client's header wins. A change that carries no header credential also needs X-Requested-With, which a page on
    another origin can't add without a preflight that fails. Only the install's cookie name counts (SESSION_COOKIE),
    and two such cookies count as none (a sibling subdomain can plant one), so every route but the probes answers 401."""

    def __init__(self, app: ASGIApp, cookie_name: str) -> None:
        self.app = app
        self.cookie_name = cookie_name

    async def __call__(self, scope: Scope, receive: Receive, send: Send) -> None:
        if scope["type"] != ASGI_SCOPE_HTTP:
            await self.app(scope, receive, send)
            return
        headers = dict(scope["headers"])
        if headers.get(ASGI_HEADER_SESSION_TOKEN) or headers.get(ASGI_HEADER_SERVICE_TOKEN):
            await self.app(scope, receive, send)
            return
        if scope["method"] not in SAFE_METHODS and not headers.get(ASGI_HEADER_REQUESTED_WITH):
            await _error(status.HTTP_403_FORBIDDEN, API_ERROR_CSRF_HEADER_MISSING)(scope, receive, send)
            return
        raw = headers.get(ASGI_HEADER_COOKIE, b"").decode("latin-1")
        sent = [part.split("=", 1)[0].strip() for part in raw.split(";")].count(self.cookie_name)
        if sent > 1:
            if scope["path"] not in PROBE_PATHS:
                await _error(status.HTTP_401_UNAUTHORIZED, API_ERROR_SESSION_COOKIE_DUPLICATE)(scope, receive, send)
                return
            await self.app(scope, receive, send)
            return
        token = cookie_parser(raw).get(self.cookie_name)
        if token:
            scope = {**scope, "headers": [*scope["headers"], (ASGI_HEADER_SESSION_TOKEN, token.encode("latin-1"))]}
        await self.app(scope, receive, send)


async def _still_allowed(recheck: Callable[[], Awaitable[object]]) -> bool:
    """False once auth-service refuses the session or its grants; an auth outage keeps the stream open."""
    try:
        await recheck()
    except HTTPException as e:
        return e.status_code not in (status.HTTP_401_UNAUTHORIZED, status.HTTP_403_FORBIDDEN)
    return True


async def event_stream(broadcaster: Broadcaster, sub: Subscription, ping_s: float = SSE_PING_S,
                       recheck: Callable[[], Awaitable[object]] | None = None,
                       recheck_s: float = SSE_RECHECK_S) -> AsyncIterator[str]:
    """The SSE relay of one subscription. Starlette cancels it on client disconnect; finally unsubscribes.

    recheck re-runs the route's guard every recheck_s: a logout, suspension or role removal ends the stream."""
    loop = asyncio.get_running_loop()
    checked_at = loop.time()
    try:
        yield SSE_CONNECTED
        while True:
            try:
                name, data = await asyncio.wait_for(sub.queue.get(), ping_s)
            except TimeoutError:
                name = None
            if recheck is not None and loop.time() - checked_at >= recheck_s:
                if not await _still_allowed(recheck):
                    return
                checked_at = loop.time()
            yield SSE_PING if name is None else SSE_EVENT_TEMPLATE.format(name=name, data=json.dumps(data))
    finally:
        broadcaster.unsubscribe(sub)


async def _stamp_queued(state, namespace: str, name: str, run_id: str) -> None:
    now = now_rfc3339()
    try:
        doc, wrote = await state.store.update(namespace, name, lambda d: mark_queued(d, run_id, now))
    except RedisError as e:
        # The job is queued either way; the worker stamps running when it takes it.
        logger.warning(LOG_QUEUED_NOT_STAMPED, type(e).__name__)
    else:
        if wrote:
            state.broadcaster.publish(EVENT_ANALYSIS_QUEUED, app_ref(namespace, name),
                                      dict(runId=run_id, trigger=TRIGGER_MANUAL, version=doc.version))


async def _analyze(state, namespace: str, name: str) -> JSONResponse:
    cfg = exporter.current()
    if not cfg.enabled:
        return _error(status.HTTP_409_CONFLICT, API_ERROR_ANALYZER_DISABLED)
    if namespace in cfg.excludedNamespaces:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    try:
        app = await exporter.get_application(state.exporter_client, name)
    except AppNotFound:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    if primary_namespace(app) != namespace:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    runtime_state = state.runtime.status.state
    # Fast mode's rules need no model: only the deep loop is refused while the runtime is not ready.
    if state.runtime.status.mode == MODE_DEEP and runtime_state != RUNTIME_STATE_READY:
        return _error(status.HTTP_503_SERVICE_UNAVAILABLE, RUNTIME_REASON_TEMPLATE.format(runtime_state))
    holder = await state.redis.get(inflight_key(namespace, name))
    # A sweep review is not the run the user asked for: the job is queued and waits for the review to end.
    if holder and not holder.startswith(REVIEW_ID_PREFIX):
        return envelope(status.HTTP_202_ACCEPTED, AnalyzeResponse(runId=holder, status=RUN_STATUS_RUNNING))
    # Before the cooldown claim, so a request refused for a full queue does not start a cooldown.
    if await state.store.queue_len() >= ANALYZER_QUEUE_MAX:
        return _error(status.HTTP_429_TOO_MANY_REQUESTS, API_ERROR_QUEUE_FULL)
    if not await state.store.cooldown_manual(namespace, name):
        return _error(status.HTTP_429_TOO_MANY_REQUESTS, API_ERROR_COOLDOWN_ACTIVE)
    generation = str((app.get("history") or {}).get(FIELD_GENERATION) or 0)
    run_id = await state.redis.xadd(
        STREAM_JOBS,
        {FIELD_NAMESPACE: namespace, FIELD_NAME: name, FIELD_TRIGGER: TRIGGER_MANUAL, FIELD_GENERATION: generation},
        maxlen=STREAM_MAX_LEN,
        approximate=True,
    )
    await _stamp_queued(state, namespace, name, run_id)
    return envelope(status.HTTP_202_ACCEPTED, AnalyzeResponse(runId=run_id, status=RUN_STATUS_QUEUED))


async def _triage(state, namespace: str, name: str, iid: str, action: str, user_id: str) -> JSONResponse:
    """Acknowledge, dismiss or reopen one card; the analyzer is the document's only writer, on or off."""
    if namespace in exporter.current().excludedNamespaces:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    try:
        app = await exporter.get_application(state.exporter_client, name)
    except AppNotFound:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    if primary_namespace(app) != namespace:
        return _error(status.HTTP_404_NOT_FOUND, RUN_ERROR_APP_NOT_FOUND)
    now = now_rfc3339()
    result: list = []

    def apply(doc: AppInsights) -> bool:
        card, changed = apply_triage(doc, iid, action, user_id, now)
        result.append(card)
        return changed

    try:
        doc, changed = await state.store.update(namespace, name, apply)
    except TriageError as e:
        return _error(_TRIAGE_STATUS[e.code], e.code)
    (card,) = result
    if changed:
        state.broadcaster.publish(EVENT_INSIGHT_UPDATED, app_ref(namespace, name),
                                  dict(id=card.id, version=doc.version, status=card.status))
    return envelope(status.HTTP_200_OK, card)


def _add_runtime_routes(app: FastAPI, guard: Callable[[str, str], list]) -> None:
    @app.get(RUNTIME_PATH, dependencies=guard(METHOD_GET, RUNTIME_PATH))
    async def runtime_status() -> JSONResponse:
        await app.state.runtime.sync(app.state.exporter_client)
        return envelope(status.HTTP_200_OK, app.state.runtime.status)

    @app.get(RUNTIME_MODELS_PATH, dependencies=guard(METHOD_GET, RUNTIME_MODELS_PATH))
    async def runtime_models() -> JSONResponse:
        return envelope(status.HTTP_200_OK, await app.state.runtime.models())

    @app.post(RUNTIME_VALIDATE_PATH, dependencies=guard(METHOD_POST, RUNTIME_VALIDATE_PATH))
    async def validate_model(body: ValidateModelRequest) -> JSONResponse:
        resp = await app.state.runtime.validate(body.model)
        if resp.ok:
            return envelope(status.HTTP_200_OK, resp)
        # The license and capabilities still go back with the error code.
        return envelope(_VALIDATE_STATUS[resp.reason], {**resp.model_dump(), ENVELOPE_CODE: resp.reason})

    @app.post(RUNTIME_PULL_PATH, dependencies=guard(METHOD_POST, RUNTIME_PULL_PATH))
    async def pull_model(body: ValidateModelRequest) -> JSONResponse:
        if not re.fullmatch(MODEL_NAME_PATTERN, body.model):
            return _error(status.HTTP_400_BAD_REQUEST, VALIDATE_REASON_INVALID_MODEL_NAME)
        if not pull_allowed(body.model):
            return _error(status.HTTP_400_BAD_REQUEST, API_ERROR_MODEL_NOT_ALLOWED)
        if not OLLAMA_AUTO_PULL:
            return _error(status.HTTP_409_CONFLICT, API_ERROR_AUTO_PULL_DISABLED)
        # Refused before any byte is fetched: a pull that fills the volume also breaks the installed models.
        if app.state.runtime.disk_short(body.model):
            return _error(status.HTTP_409_CONFLICT, API_ERROR_INSUFFICIENT_DISK)
        # A no-op while a pull runs: the answer is then that pull's status.
        app.state.runtime.start_pull(body.model)
        return envelope(status.HTTP_202_ACCEPTED, app.state.runtime.status)


def create_app(
    redis_client,
    lifespan: Callable[[FastAPI], AbstractAsyncContextManager[None]] | None = None,
    cors_origins: list[str] = CORS_ALLOWED_ORIGINS,
    session_cookie: str = SESSION_COOKIE,
) -> FastAPI:
    # No interactive docs or schema: /api/analyzer/ is reachable through the UI without a session.
    app = FastAPI(lifespan=lifespan, docs_url=None, redoc_url=None, openapi_url=None)
    app.state.redis = redis_client
    app.add_middleware(SessionCookie, cookie_name=session_cookie)
    app.add_middleware(BodyLimit)
    # Added last, so it is the outermost layer and its headers also reach BodyLimit's refusals. Credentials let the
    # dev UI on another port send the session cookie.
    if cors_origins:
        app.add_middleware(
            CORSMiddleware,
            allow_origins=cors_origins,
            allow_credentials=True,
            allow_methods=CORS_ALLOWED_METHODS,
            allow_headers=CORS_ALLOWED_HEADERS,
            max_age=CORS_MAX_AGE_S,
        )

    @app.exception_handler(HTTPException)
    async def http_error(request: Request, exc: HTTPException) -> JSONResponse:
        return envelope(exc.status_code, message=str(exc.detail))

    @app.exception_handler(RequestValidationError)
    async def invalid_request(request: Request, exc: RequestValidationError) -> JSONResponse:
        return _error(status.HTTP_400_BAD_REQUEST, API_ERROR_INVALID_REQUEST)

    # One dependency per route: a route that also takes its value (the userID) shares the cached call.
    guards = {key: require_any(*alternatives) for key, alternatives in ROUTE_REQUIREMENTS.items()}
    app.state.guards = guards

    def guard(method: str, path: str) -> list:
        return [Depends(guards[(method, path)])]

    # Probes carry no auth: kubelet reaches them with no session.
    @app.get(STATUS_LIVE_PATH)
    async def liveness() -> dict[str, str]:
        return {PROBE_KEY_STATUS: STATUS_ALIVE, PROBE_KEY_SERVICE: SERVICE_NAME}

    # Readiness is Redis only: an absent or failing model runtime must never
    # take the service out of rotation (the runtime state is reported instead).
    @app.get(STATUS_READY_PATH)
    async def readiness() -> JSONResponse:
        try:
            async with asyncio.timeout(READY_PING_TIMEOUT_S):
                await app.state.redis.ping()
        except (RedisError, OSError, TimeoutError):
            return JSONResponse(
                {PROBE_KEY_STATUS: STATUS_NOT_READY, PROBE_KEY_SERVICE: SERVICE_NAME},
                status_code=status.HTTP_503_SERVICE_UNAVAILABLE,
            )
        return JSONResponse({PROBE_KEY_STATUS: STATUS_READY, PROBE_KEY_SERVICE: SERVICE_NAME})

    @app.post(ANALYZE_PATH, dependencies=guard(METHOD_POST, ANALYZE_PATH))
    async def analyze(namespace: str, name: str) -> JSONResponse:
        if not valid_app(namespace, name):
            return _error(status.HTTP_400_BAD_REQUEST, API_ERROR_INVALID_APP)
        try:
            return await _analyze(app.state, namespace, name)
        except (RedisError, ExporterUnavailable) as e:
            logger.warning(LOG_ANALYZE_FAILED, type(e).__name__)
            return _error(status.HTTP_503_SERVICE_UNAVAILABLE, RUN_ERROR_STORAGE_UNAVAILABLE)

    @app.post(TRIAGE_PATH, dependencies=guard(METHOD_POST, TRIAGE_PATH))
    async def triage(namespace: str, name: str, id: str, body: TriageRequest,
                     user_id: str | None = Depends(guards[(METHOD_POST, TRIAGE_PATH)])) -> JSONResponse:
        if not valid_app(namespace, name):
            return _error(status.HTTP_400_BAD_REQUEST, API_ERROR_INVALID_APP)
        try:
            return await _triage(app.state, namespace, name, id, body.action, user_id or "")
        except (RedisError, ExporterUnavailable) as e:
            logger.warning(LOG_TRIAGE_FAILED, type(e).__name__)
            return _error(status.HTTP_503_SERVICE_UNAVAILABLE, RUN_ERROR_STORAGE_UNAVAILABLE)

    @app.get(EVENTS_PATH, dependencies=guard(METHOD_GET, EVENTS_PATH))
    async def events(apps: str = "",
                     session_token: str | None = Header(default=None, alias=HEADER_SESSION_TOKEN),
                     user_id: str | None = Depends(guards[(METHOD_GET, EVENTS_PATH)])) -> Response:
        broadcaster = app.state.broadcaster
        sub = broadcaster.subscribe(parse_apps(apps, exporter.current().excludedNamespaces), user_id or "")
        if sub is None:
            return _error(status.HTTP_429_TOO_MANY_REQUESTS, API_ERROR_TOO_MANY_STREAMS)

        async def recheck() -> str:
            return await guards[(METHOD_GET, EVENTS_PATH)](session_token)

        return StreamingResponse(event_stream(broadcaster, sub, recheck=recheck), media_type=SSE_MEDIA_TYPE,
                                 headers=SSE_HEADERS)

    _add_runtime_routes(app, guard)

    return app
