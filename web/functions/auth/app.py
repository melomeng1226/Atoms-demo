"""站点演示登录服务（HTTP 云函数，挂载 /api/auth）。

- POST /login  校验账号口令，签发 HttpOnly 会话 Cookie
- POST /logout 注销当前会话
- GET  /me     当前登录状态（未登录返回 401）
- 其他后端通过 /validate 校验会话（服务端内部调用，带 X-Internal-Secret 可选）
"""
import hashlib
import hmac
import os
import secrets
from datetime import datetime, timedelta, timezone
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urlencode
from urllib.request import Request as UrlRequest, urlopen

from fastapi import FastAPI, HTTPException, Request
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

app = FastAPI(title="Atoms Auth")
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_methods=["GET", "POST", "OPTIONS"],
    allow_headers=["*"],
    allow_credentials=False,
)

COOKIE_NAME = "atoms_session"
SESSION_DAYS = 7


def database_config() -> tuple[str, str]:
    env_id = os.environ.get("CLOUDBASE_ENV_ID", "")
    api_key = os.environ.get("CLOUDBASE_APIKEY", "")
    if not env_id or not api_key:
        raise HTTPException(status_code=503, detail="database not configured")
    region = os.environ.get("CLOUDBASE_REGION", "")
    host = f"{env_id}.api.tcloudbasegateway.com" if (not region or "ap-" in region) else f"{env_id}.api.intl.tcloudbasegateway.com"
    return host, api_key


def db(method: str, table: str, query: dict[str, str] | None = None,
       body: dict | list | None = None, prefer: str | None = None):
    import json as _json
    host, api_key = database_config()
    url = f"https://{host}/v1/rdb/rest/{table}"
    if query:
        url = f"{url}?{urlencode(query)}"
    headers = {"Authorization": f"Bearer {api_key}", "Content-Type": "application/json"}
    if prefer:
        headers["Prefer"] = prefer
    data = None
    if body is not None:
        data = _json.dumps(body, ensure_ascii=False).encode()
    req = UrlRequest(url, method=method, headers=headers, data=data)
    try:
        with urlopen(req, timeout=15) as res:
            raw = res.read().decode()
            return _json.loads(raw) if raw else None
    except HTTPError as err:
        detail = err.read().decode(errors="ignore")[:300]
        print("auth db error", err.code, detail)
        raise HTTPException(status_code=502, detail="database request failed") from err
    except URLError as err:
        print("auth db url error", err)
        raise HTTPException(status_code=502, detail="database request failed") from err


def verify_password(password: str, stored: str) -> bool:
    try:
        algo, iters, salt, digest = stored.split("$")
        if algo != "pbkdf2_sha256":
            return False
        calc = hashlib.pbkdf2_hmac("sha256", password.encode(), bytes.fromhex(salt), int(iters)).hex()
        return hmac.compare_digest(calc, digest)
    except Exception:
        return False


def hash_token(token: str) -> str:
    return hashlib.sha256(token.encode()).hexdigest()


def now_iso(delta_days: int = 0) -> str:
    return (datetime.now(timezone.utc) + timedelta(days=delta_days)).isoformat()


class LoginBody(BaseModel):
    username: str = Field(min_length=1, max_length=64)
    password: str = Field(min_length=1, max_length=128)


def session_from_request(request: Request) -> dict | None:
    token = request.cookies.get(COOKIE_NAME) or ""
    if not token:
        auth = request.headers.get("authorization", "")
        if auth.lower().startswith("bearer "):
            token = auth[7:].strip()
    if not token:
        return None
    rows = db("GET", "auth_sessions", {"token_hash": f"eq.{hash_token(token)}", "limit": "1"})
    if not rows:
        return None
    row = rows[0]
    exp = row.get("expires_at", "")
    if exp and exp < datetime.now(timezone.utc).isoformat():
        return None
    return row


@app.get("/health")
def health():
    return {"status": "ok"}


@app.post("/login")
def login(body: LoginBody, request: Request):
    import traceback
    try:
        return _login(body, request)
    except Exception as exc:
        if isinstance(exc, HTTPException):
            print("login http error", exc.status_code, exc.detail)
            return JSONResponse({"ok": False, "message": str(exc.detail)}, status_code=exc.status_code)
        print("login failed", repr(exc))
        traceback.print_exc()
        return JSONResponse({"ok": False, "message": "登录服务异常，请稍后再试"}, status_code=500)


def _login(body: LoginBody, request: Request):
    rows = db("GET", "auth_users", {"username": f"eq.{body.username.strip()}", "limit": "1"})
    user = rows[0] if rows else None
    if not user or not verify_password(body.password, user["password_hash"]):
        # 统一错误，不暴露账号是否存在
        return JSONResponse({"ok": False, "message": "账号或密码不正确"}, status_code=401)
    token = secrets.token_urlsafe(32)
    db("POST", "auth_sessions", body={
        "token_hash": hash_token(token),
        "username": user["username"],
        "created_at": now_iso(),
        "expires_at": now_iso(SESSION_DAYS),
    })
    resp = JSONResponse({"ok": True, "username": user["username"], "expiresIn": SESSION_DAYS * 86400})
    resp.set_cookie(
        COOKIE_NAME, token, max_age=SESSION_DAYS * 86400, httponly=True, secure=True, samesite="lax", path="/",
    )
    return resp


@app.post("/logout")
def logout(request: Request):
    token = request.cookies.get(COOKIE_NAME) or ""
    if token:
        db("DELETE", "auth_sessions", {"token_hash": f"eq.{hash_token(token)}"})
    resp = JSONResponse({"ok": True})
    resp.delete_cookie(COOKIE_NAME, path="/")
    return resp


@app.get("/me")
def me(request: Request):
    row = session_from_request(request)
    if not row:
        return JSONResponse({"ok": False, "message": "未登录"}, status_code=401)
    return {"ok": True, "username": row["username"]}
