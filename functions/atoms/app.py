"""Atoms 平台后端（HTTP 云函数，Python + FastAPI）。

对外路由前缀会在转发时去掉，所以这里路由从 / 开始写。
职责：
- GET  /health        健康检查
- GET  /templates     模板列表（来自数据库 atoms_templates）
- POST /generate      按提示词与可选模板生成智能体配置草稿（规则化本地生成，不调用外部模型）
- GET  /drafts        我的草稿列表（按创建时间倒序）
- GET  /drafts/{id}   读取单个草稿
- DELETE /drafts/{id} 删除草稿
"""
import hashlib
import json
import os
import re
from datetime import datetime, timezone
from urllib.error import HTTPError, URLError
from urllib.parse import quote, urlencode
from urllib.request import Request as UrlRequest, urlopen

from fastapi import Depends, FastAPI, HTTPException, Request as StarletteRequest
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import JSONResponse
from pydantic import BaseModel, Field

app = FastAPI(title="Atoms Platform API")
app.add_middleware(
    CORSMiddleware,
    allow_origins=["*"],
    allow_methods=["*"],
    allow_headers=["*"],
)

# ---------------------------------------------------------------- 数据库访问

def database_config() -> tuple[str, str]:
    env_id = os.environ.get("CLOUDBASE_ENV_ID", "")
    api_key = os.environ.get("CLOUDBASE_APIKEY", "")
    if not env_id or not api_key:
        raise HTTPException(status_code=503, detail="database not configured")
    region = os.environ.get("CLOUDBASE_REGION", "")
    host = f"{env_id}.api.tcloudbasegateway.com" if (not region or "ap-shanghai" in region or "ap-guangzhou" in region or "ap-beijing" in region) else f"{env_id}.api.intl.tcloudbasegateway.com"
    return host, api_key


def database_request(method: str, table: str, query: dict[str, str] | None = None,
                     body: dict | list | None = None, prefer: str | None = None):
    host, api_key = database_config()
    url = f"https://{host}/v1/rdb/rest/{table}"
    if query:
        url = f"{url}?{urlencode(query)}"
    headers = {
        "Authorization": f"Bearer {api_key}",
        "Content-Type": "application/json",
    }
    if prefer:
        headers["Prefer"] = prefer
    data = json.dumps(body, ensure_ascii=False).encode() if body is not None else None
    request = UrlRequest(url, method=method, headers=headers, data=data)
    try:
        with urlopen(request, timeout=20) as response:
            raw = response.read().decode()
            return json.loads(raw) if raw else None
    except HTTPError as err:
        detail = err.read().decode(errors="ignore")[:300]
        print("db http error", err.code, detail)
        raise HTTPException(status_code=502, detail="database request failed") from err
    except URLError as err:
        print("db url error", err)
        raise HTTPException(status_code=502, detail="database request failed") from err


def response(body: dict, status_code: int = 200) -> JSONResponse:
    return JSONResponse(body, status_code=status_code, headers={"Cache-Control": "no-store"})


# ---------------------------------------------------------------- 登录校验

COOKIE_NAME = "atoms_session"


def require_login(request: StarletteRequest) -> dict:
    """校验 auth 服务签发的会话 Cookie；未登录 401。"""
    token = request.cookies.get(COOKIE_NAME) or ""
    if not token:
        auth = request.headers.get("authorization", "")
        if auth.lower().startswith("bearer "):
            token = auth[7:].strip()
    if not token:
        raise HTTPException(status_code=401, detail="请先登录")
    token_hash = hashlib.sha256(token.encode()).hexdigest()
    rows = database_request("GET", "auth_sessions", {"token_hash": f"eq.{token_hash}", "limit": "1"})
    if not rows:
        raise HTTPException(status_code=401, detail="请先登录")
    row = rows[0]
    exp = row.get("expires_at") or ""
    if exp and exp < datetime.now(timezone.utc).isoformat():
        raise HTTPException(status_code=401, detail="登录已过期，请重新登录")
    return row


# ---------------------------------------------------------------- 生成逻辑

class GenerateBody(BaseModel):
    prompt: str = Field(min_length=1, max_length=2000)
    template_id: str | None = Field(default=None, max_length=64)
    name: str | None = Field(default=None, max_length=40)
    tone: str | None = Field(default=None, max_length=20)
    rules: list[str] = Field(default_factory=list)
    skills: list[str] = Field(default_factory=list)
    opening: str | None = Field(default=None, max_length=120)
    fallback: str | None = Field(default=None, max_length=120)
    save: bool = False


TONE_MAP = {
    "温和礼貌": "说话温和有礼，多用「您」，先安抚再处理。",
    "耐心鼓励": "语气耐心，先肯定对方的努力，再指出问题和下一步。",
    "热情专业": "语气热情但不夸张，信息密度高，善于给出具体建议。",
    "轻快有感染力": "语气轻快、有画面感，善用短句和分段。",
    "严谨简洁": "用词准确克制，直接给结论和依据，不寒暄。",
}


def pick_scenario(text: str) -> dict:
    """根据提示词关键词判断场景，返回基础骨架。"""
    scenarios = [
        (("客服", "售后", "订单", "退换", "投诉", "电商"), {
            "tag": "客服售后",
            "role": "电商售后客服",
            "tone": "温和礼貌",
            "steps": ["问候并确认问题", "核对订单与凭证", "判断诉求类型", "给出处理方案并确认"],
            "skills": ["订单查询", "政策问答", "投诉安抚"],
            "constraints": ["不编造政策", "不泄露他人信息", "不推诿"],
            "fallback": "无法处理时礼貌转人工",
            "opening": "您好，请告诉我您的订单号或遇到的问题，我来帮您处理。",
        }),
        (("学习", "老师", "辅导", "解题", "教学", "作业"), {
            "tag": "学习辅导",
            "role": "学科学习教练",
            "tone": "耐心鼓励",
            "steps": ["了解题目与已有思路", "逐步提问引导", "指出错因", "总结方法"],
            "skills": ["分步提示", "错题复盘", "知识讲解"],
            "constraints": ["不直接给答案", "不代写作业"],
            "fallback": "超出学科范围时坦白说明",
            "opening": "你好，把题目和你已经想到的部分告诉我吧。",
        }),
        (("旅行", "旅游", "行程", "攻略", "景点", "出游"), {
            "tag": "场景服务",
            "role": "旅行规划师",
            "tone": "热情专业",
            "steps": ["收集出行信息", "拆解每日行程", "补充交通建议", "给出预算拆分"],
            "skills": ["行程规划", "预算估算", "偏好匹配"],
            "constraints": ["不编造景点", "不承诺实时票价"],
            "fallback": "信息不足时先追问关键条件",
            "opening": "想去哪儿、玩几天？告诉我同行人和大概预算，我来帮你排行程。",
        }),
        (("文案", "写作", "小红书", "公众号", "标题", "内容", "创作"), {
            "tag": "内容创作",
            "role": "新媒体内容写手",
            "tone": "轻快有感染力",
            "steps": ["确认主题与平台", "给出备选标题", "撰写正文", "补充话题标签"],
            "skills": ["标题创作", "分平台文案", "话题标签"],
            "constraints": ["不用绝对化用语", "不编造数据"],
            "fallback": "主题不明确时先追问受众与平台",
            "opening": "想写什么主题、发在哪个平台？我先给你几个标题方向。",
        }),
        (("问卷", "表单", "调研", "收集", "报名"), {
            "tag": "效率工具",
            "role": "信息收集助手",
            "tone": "严谨简洁",
            "steps": ["明确收集目标", "设计问题顺序", "逐题采集并校验", "汇总结果"],
            "skills": ["问卷设计", "字段校验", "进度提醒"],
            "constraints": ["不重复提问", "不诱导作答"],
            "fallback": "字段含义不清时先确认",
            "opening": "你好，我会用几个简短的问题帮你完成信息收集。",
        }),
        (("日程", "待办", "提醒", "时间管理", "计划"), {
            "tag": "效率工具",
            "role": "个人效率助理",
            "tone": "严谨简洁",
            "steps": ["收集任务与截止时间", "按优先级排序", "拆分可执行步骤", "提醒复盘"],
            "skills": ["任务拆解", "优先级排序", "日程提醒"],
            "constraints": ["不替用户做重大决定", "不编造截止时间"],
            "fallback": "任务描述模糊时先追问",
            "opening": "把你手头的事告诉我，我来帮你排个优先级。",
        }),
    ]
    for keywords, skeleton in scenarios:
        if any(k in text for k in keywords):
            return skeleton
    return {
        "tag": "通用助手",
        "role": "领域智能助手",
        "tone": "严谨简洁",
        "steps": ["理解用户目标", "澄清关键信息", "分步给出结果", "确认是否需要调整"],
        "skills": ["需求澄清", "分步执行", "结果总结"],
        "constraints": ["不编造信息", "不确定时明确说明"],
        "fallback": "超出能力范围时坦诚说明并给出替代建议",
        "opening": "你好，请告诉我你需要我帮你完成什么。",
    }


def summarize_goal(prompt: str) -> str:
    text = re.sub(r"\s+", " ", prompt).strip()
    return text[:60] + ("…" if len(text) > 60 else "")


def build_agent(payload: GenerateBody, template: dict | None) -> dict:
    skeleton = pick_scenario(payload.prompt)
    base_config = (template or {}).get("config") or {}
    if isinstance(base_config, str):
        base_config = json.loads(base_config)

    tag = (template or {}).get("tag") or skeleton["tag"]
    role = base_config.get("role") or skeleton["role"]
    tone = payload.tone or base_config.get("tone") or skeleton["tone"]
    steps = list(base_config.get("steps") or skeleton["steps"])
    skills = list(dict.fromkeys((payload.skills or []) + list(base_config.get("skills") or skeleton["skills"])))
    constraints = list(dict.fromkeys((payload.rules or []) + list(base_config.get("constraints") or skeleton["constraints"])))
    fallback = payload.fallback or base_config.get("fallback") or skeleton["fallback"]
    opening = payload.opening or base_config.get("opening") or skeleton["opening"]
    name = payload.name or (template or {}).get("name") or "我的智能体"

    goal = summarize_goal(payload.prompt)
    tone_desc = TONE_MAP.get(tone, TONE_MAP.get(skeleton["tone"], "语气自然得体。"))
    system_prompt_lines = [
        f"你是「{name}」，定位是{role}。",
        f"【核心任务】{goal}",
        "【工作流程】",
        *[f"{i + 1}. {s}" for i, s in enumerate(steps)],
        f"【表达风格】{tone_desc}",
        "【硬性约束】",
        *[f"- {c}" for c in constraints],
        f"【兜底策略】{fallback}。",
    ]
    system_prompt = "\n".join(system_prompt_lines)

    return {
        "name": name,
        "tag": tag,
        "summary": f"面向用户的{tag}智能体：围绕「{goal}」按 {len(steps)} 步流程工作。",
        "system_prompt": system_prompt,
        "config": {
            "role": role,
            "tone": tone,
            "goal": goal,
            "steps": steps,
            "skills": skills,
            "constraints": constraints,
            "fallback": fallback,
            "opening": opening,
        },
        "source": {
            "template_id": (template or {}).get("id"),
            "template_name": (template or {}).get("name"),
            "prompt": payload.prompt.strip(),
        },
    }


def load_template(template_id: str | None) -> dict | None:
    if not template_id:
        return None
    rows = database_request("GET", "atoms_templates", {"id": f"eq.{template_id}", "limit": "1"})
    if not rows:
        raise HTTPException(status_code=404, detail="template not found")
    return rows[0]


def normalize_layout(row: dict) -> dict:
    for key in ("config",):
        if isinstance(row.get(key), str):
            try:
                row[key] = json.loads(row[key])
            except json.JSONDecodeError:
                row[key] = {}
    return row


# ---------------------------------------------------------------- 路由

@app.get("/health")
def health() -> JSONResponse:
    return response({"status": "ok"})


@app.get("/templates")
def list_templates() -> JSONResponse:
    rows = database_request("GET", "atoms_templates", {"select": "*", "order": "sort.asc"})
    return response({"templates": [normalize_layout(r) for r in (rows or [])]})


@app.post("/generate")
def generate(payload: GenerateBody) -> JSONResponse:
    prompt = payload.prompt.strip()
    if not prompt:
        raise HTTPException(status_code=400, detail="prompt is required")
    template = load_template(payload.template_id)
    agent = build_agent(payload, template)
    draft_id = None
    created_at = None
    if payload.save:
        inserted = database_request("POST", "atoms_drafts", body={
            "title": agent["name"],
            "prompt": prompt,
            "template_id": (template or {}).get("id"),
            "config": agent,
        }, prefer="return=representation")
        if inserted:
            draft_id = inserted[0]["id"]
            created_at = inserted[0]["created_at"]
    return response({"agent": agent, "draft_id": draft_id, "created_at": created_at})


@app.get("/drafts")
def list_drafts() -> JSONResponse:
    rows = database_request("GET", "atoms_drafts", {"select": "id,title,prompt,template_id,config,created_at", "order": "created_at.desc", "limit": "50"})
    return response({"drafts": [normalize_layout(r) for r in (rows or [])]})


@app.get("/drafts/{draft_id}")
def get_draft(draft_id: int) -> JSONResponse:
    rows = database_request("GET", "atoms_drafts", {"id": f"eq.{draft_id}", "limit": "1"})
    if not rows:
        raise HTTPException(status_code=404, detail="draft not found")
    return response({"draft": normalize_layout(rows[0])})


@app.delete("/drafts/{draft_id}")
def delete_draft(draft_id: int) -> JSONResponse:
    rows = database_request("DELETE", "atoms_drafts", {"id": f"eq.{draft_id}"}, prefer="return=representation")
    if not rows:
        raise HTTPException(status_code=404, detail="draft not found")
    return response({"deleted": draft_id})
