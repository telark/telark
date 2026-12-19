"""Coverage for authz.py: session resolution and the scope dependency."""

import asyncio

import httpx
import pytest
from fastapi import HTTPException

from api import authz as AZ


def _resp(status, payload=None):
    return httpx.Response(status, json=payload or {}, request=httpx.Request("GET", "https://x"))


class _FakeAC:
    def __init__(self, resp):
        self._resp = resp

    async def __aenter__(self):
        return self

    async def __aexit__(self, *a):
        return False

    async def get(self, *a, **k):
        return self._resp


def _patch_resp(monkeypatch, resp):
    monkeypatch.setattr(AZ.httpx, "AsyncClient", lambda *a, **k: _FakeAC(resp))


def _raised(coro):
    with pytest.raises(HTTPException) as e:
        asyncio.run(coro)
    return e.value


def _resolves(monkeypatch, user, roles):
    async def fake(_):
        return user, roles

    monkeypatch.setattr(AZ, "_resolve", fake)


def _resolve_raises(monkeypatch, exc):
    async def boom(_):
        raise exc

    monkeypatch.setattr(AZ, "_resolve", boom)


@pytest.mark.parametrize(("status", "detail"), [(401, AZ.MSG_AUTHZ_INVALID_SESSION), (403, AZ.MSG_AUTHZ_FORBIDDEN)])
def test_resolve_verdict(monkeypatch, status, detail):
    # auth-service answers 403 for a suspended or deleted user: a verdict, not an outage.
    _patch_resp(monkeypatch, _resp(status))
    err = _raised(AZ._resolve("t"))
    assert err.status_code == status
    assert err.detail == detail
    assert err.detail != AZ.MSG_AUTHZ_MISSING_SESSION


def test_resolve_ok(monkeypatch):
    _patch_resp(monkeypatch, _resp(200, {"userID": "u", "roles": [{"r": 1}]}))
    assert asyncio.run(AZ._resolve("t")) == ("u", [{"r": 1}])
    _patch_resp(monkeypatch, _resp(200, {}))
    assert asyncio.run(AZ._resolve("t")) == ("", [])


def test_resolve_500_raises(monkeypatch):
    _patch_resp(monkeypatch, _resp(500))
    with pytest.raises(httpx.HTTPStatusError):
        asyncio.run(AZ._resolve("t"))


def test_scope_missing_token():
    check = AZ.require_any(("settings", "Admin", None))(session_token=None)
    assert _raised(check).status_code == 401


@pytest.mark.parametrize(("exc", "status"), [(HTTPException(401, "x"), 401), (RuntimeError("auth down"), 503)])
def test_scope_resolve_failure(monkeypatch, exc, status):
    _resolve_raises(monkeypatch, exc)
    check = AZ.require_any(("s", "Admin", None))(session_token="tok")
    assert _raised(check).status_code == status


def test_scope_forbidden(monkeypatch):
    _resolves(monkeypatch, "u", [])
    check = AZ.require_any(("s", "Admin", None))(session_token="tok")
    assert _raised(check).status_code == 403


def test_scope_granted(monkeypatch):
    _resolves(monkeypatch, "u1", [{"status": "Active", "scopes": [{"scope": "s", "level": "Admin"}]}])
    assert asyncio.run(AZ.require_any(("s", "Admin", None))(session_token="tok")) == "u1"


def test_scope_action_rule_denies(monkeypatch):
    rules = ["settings.controlainsights.deny"]
    scopes = [{"scope": "settings", "level": "Owner", "rules": rules}]
    _resolves(monkeypatch, "u", [{"status": "Active", "scopes": scopes}])
    assert asyncio.run(AZ.require_any(("settings", "Owner", None))(session_token="tok")) == "u"
    check = AZ.require_any(("settings", "Owner", "controlainsights"))(session_token="tok")
    assert _raised(check).status_code == 403


def test_scope_action_granted_without_rule(monkeypatch):
    _resolves(monkeypatch, "u", [{"status": "Active", "scopes": [{"scope": "ALL", "level": "Admin"}]}])
    assert asyncio.run(AZ.require_any(("settings", "Owner", "controlainsights"))(session_token="tok")) == "u"


def test_any_alternative_admits(monkeypatch):
    _resolves(monkeypatch, "u", [{"status": "Active", "scopes": [{"scope": "settings", "level": "Owner"}]}])
    either = AZ.require_any(("insights", "ReadOnly", None), ("settings", "Owner", None))
    assert asyncio.run(either(session_token="tok")) == "u"
    neither = AZ.require_any(("insights", "ReadOnly", None), ("settings", "Admin", None))
    assert _raised(neither(session_token="tok")).status_code == 403
