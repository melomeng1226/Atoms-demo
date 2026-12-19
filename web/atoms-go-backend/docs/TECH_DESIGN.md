# Atoms 智能体定制平台 · 系统技术方案

> 版本：v1.0（2026-12-19）
> 范围：前端（静态站 + Node.js 版）、后端（Go 服务：模板 CRUD + WS 对话代理）、数据库（PostgreSQL `t_prompt`）、ADP 应用对话接入。
> 说明：ADP WebSocket 建联细节与 ADP 平台 AI 接口能力在本文档中作为“预留章节”，具体协议参数以平台最新接入文档为准。

---

## 1. 背景与目标

Atoms 是一个面向 C 端用户的**智能体定制平台**：用户选一个模板或直接写一句提示词，平台把它拆成「角色 / 流程 / 能力 / 约束 / 开场白」，生成一份可直接使用的智能体配置；点击生成后，在新标签页里以对话形式与生成出的智能体进行多轮问答。

核心目标：

1. **模板可运营**：4 个内置模板（电商售后客服、学习教练、旅行规划师、内容创作）沉淀在 `t_prompt` 表，支持后台增删改查、排序、上下架。
2. **一句话定制**：前端工坊把「模板信息 + 用户输入」作为上下文，交给 ADP 应用生成智能体配置建议。
3. **真实对话**：新标签页对话页通过 WebSocket 建联后端，后端持 ADP 应用密钥完成鉴权、上下文注入、流式转发。
4. **可独立部署**：Go 后端单二进制 / 容器化；前端可静态托管或 Node.js（Express + EJS）运行。

---

## 2. 总体架构

```text
┌────────────────────────────── 浏览器 ──────────────────────────────┐
│  首页 /（工坊：模板选择、提示词、生成、草稿）                         │
│  对话页 /chat（新标签页，多轮对话）                                  │
│  悬浮助手（气泡，官方 adp-chat 客户端）                               │
└───────────┬─────────────────────────────────┬───────────────────────┘
            │ HTTPS  REST（模板/草稿）         │ WSS  /ws/chat（对话）
            ▼                                 ▼
┌──────────────────────────── Go 后端 atoms-go ──────────────────────┐
│  internal/api     /api/templates  CRUD、/health                     │
│  internal/ws      /ws/chat  前端 WS 接入 + 上下文注入 + 事件转发      │
│  internal/adp     ADP 令牌换取（TC3 签名 / Token 接口）              │
│  internal/store   PostgreSQL（pgx v5）t_prompt 读写                 │
└───────────┬─────────────────────────────────┬───────────────────────┘
            │ pgx (5432)                      │ socket.io v4 over WSS
            ▼                                 ▼
     PostgreSQL  t_prompt              ADP 应用（AI 智能体对话服务）
```

职责边界：

| 层 | 职责 | 不负责 |
| --- | --- | --- |
| 前端 | 交互、模板/草稿展示、对话消息渲染、断线重连 | 不持有任何密钥；不直连数据库 |
| Go 后端 | 模板 CRUD、鉴权、WS 代理、模板上下文拼装、事件转发/过滤 | 不存对话正文（对话由 ADP 侧留存） |
| PostgreSQL | `t_prompt` 模板表 | 不存用户口令 |
| ADP 应用 | 生成智能体配置、对话推理、工具调用、会话留存 | — |

---

## 3. 模块设计

### 3.1 前端

| 页面 | 入口 | 说明 |
| --- | --- | --- |
| 首页 | `frontend/index.html` 或 Node 版 `GET /` | Hero、搭建工坊（模板选择 + 提示词 + 风格/能力/约束/开场白）、能力展示、Bento 信任区、现成模板、我的草稿 |
| 对话页 | `frontend/chat.html` 或 Node 版 `GET /chat` | 通过 URL hash `#c=<base64 ctx>` 接收工坊传入的「模板 + 提示词 + 生成配置」，左侧智能体信息卡，右侧多轮对话 |
| 悬浮助手 | `/adp-chat/*` | 官方对话客户端，气泡模式；适合未选模板的自由问答 |

前端版本：

- **静态版**：`frontend/` 三个文件（`index.html / styles.css / app.js`）+ `chat.html / chat.js` + `adp-chat/` 依赖，直接静态托管。
- **Node 版**：`frontend-node/`（Express + EJS），`server.js` 渲染 EJS 视图并托管静态资源，`routes/api.js` 将 `/api/*` 以流式代理转发到后端 `BACKEND_ORIGIN`；启动 `npm install && npm start`。

### 3.2 Go 后端目录

```text
atoms-go-backend/
├── cmd/server/main.go            入口：加载配置 → 连接 PG → 注册路由 → 优雅退出
├── internal/config/config.go     环境变量配置
├── internal/model/model.go       数据结构（PromptTemplate / 请求 / WS 事件）
├── internal/store/store.go       t_prompt 增删改查（pgxpool 参数化 SQL）
├── internal/api/api.go           REST：/api/templates CRUD + /health + CORS
├── internal/ws/handler.go        /ws/chat：前端 WS ↔ ADP socket.io WS
├── internal/ws/template.go       模板上下文文本拼装
├── internal/adp/adp.go           CreateWebSocketToken（TC3-HMAC-SHA256）或 Token 接口
└── migrations/001_t_prompt.sql   t_prompt 表 + 4 条种子数据
```

### 3.3 路由表

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 服务与数据库健康：`{status,db,db_message}` |
| GET | `/api/templates` | 模板列表；参数 `tag`、`status`、`search`、`page`、`size`；返回 `{ok,items,total,page,size}` |
| POST | `/api/templates` | 新建模板；`template_key` 重复返回 409 |
| GET | `/api/templates/{id}` | 详情；不存在 404 |
| PUT / PATCH | `/api/templates/{id}` | 更新（PATCH 语义，只改传入字段） |
| DELETE | `/api/templates/{id}` | 删除；返回 `{ok,deleted}` |
| GET | `/ws/chat?userId=xxx` | WebSocket 对话入口 |

---

## 4. 数据设计

### 4.1 `t_prompt` 表

```sql
CREATE TABLE IF NOT EXISTS t_prompt (
  id            BIGSERIAL PRIMARY KEY,
  template_key  VARCHAR(64)  NOT NULL UNIQUE,   -- 模板唯一标识（与前端模板 id 对应）
  name          VARCHAR(80)  NOT NULL,          -- 模板名称「电商客服 · 小满」
  tag           VARCHAR(32)  NOT NULL DEFAULT '',-- 场景标签「客服售后」
  summary       VARCHAR(255) NOT NULL DEFAULT '',-- 一句话简介
  prompt        TEXT         NOT NULL DEFAULT '',-- 模板提示词
  config        JSONB        NOT NULL DEFAULT '{}'::jsonb, -- 配置（见下）
  sort          INT          NOT NULL DEFAULT 100, -- 排序权重（小在前）
  status        SMALLINT     NOT NULL DEFAULT 1,   -- 1=启用 0=下架
  created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
  updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_t_prompt_status_sort ON t_prompt (status, sort, id);
CREATE INDEX IF NOT EXISTS idx_t_prompt_tag ON t_prompt (tag);
```

`config` JSONB 结构（与前端工坊字段一一对应）：

```json
{
  "role": "电商售后客服",
  "tone": "温和礼貌",
  "steps": ["问候并索取订单号", "核对订单信息", "判断诉求类型", "给出处理方案"],
  "skills": ["查询订单", "物流追踪", "退换货政策问答"],
  "constraints": ["不编造政策", "不泄露其他用户信息", "遇到投诉先安抚"],
  "fallback": "无法解决时礼貌转人工客服",
  "opening": "您好，我是小满……",
  "goal": "（可选）"
}
```

字段约束：`template_key` 唯一、`name` 必填、`sort` 默认 100、`status` 默认 1；更新时 `updated_at = now()`。所有 SQL 使用参数化查询（`$1, $2 ...`）。

### 4.2 草稿表（站点已有）

`atoms_drafts`（站点既有迁移 `001_init.sql`）：`id, title, prompt, template_id, config JSONB, created_at`，供工坊「保存到我的草稿」使用；与 `t_prompt` 通过 `template_key/id` 关联（弱关联，模板删除不影响既有草稿）。

---

## 5. 接口协议

### 5.1 REST（模板 CRUD，对外 `/api/templates`）

**列表** `GET /api/templates?tag=&status=&search=&page=1&size=20`

```json
{ "ok": true, "items": [PromptTemplate...], "total": 4, "page": 1, "size": 20 }
```

**新建** `POST /api/templates`

```json
{
  "template_key": "math-coach",
  "name": "数学教练",
  "tag": "学习辅导",
  "summary": "分步提示",
  "prompt": "你是数学教练…",
  "config": { "role": "数学教练", "tone": "耐心鼓励", "steps": [], "skills": [], "constraints": [], "fallback": "", "opening": "" },
  "sort": 100,
  "status": 1
}
```
→ `201 {"ok":true,"item":{...含 id/created_at/updated_at...}}`；`template_key` 重复 → `409`；缺必填 → `400`。

**详情** `GET /api/templates/{id}` → `200 {"ok":true,"item":{...}}` / `404`。

**更新** `PATCH /api/templates/{id}`（PUT 等价）→ 只更新非空字段；`200 {"ok":true,"item":{...}}` / `404`。

**删除** `DELETE /api/templates/{id}` → `200 {"ok":true,"deleted":5}` / `404`。

错误统一：`{"ok":false,"error":"中文说明"}`，HTTP 状态码 400/404/409/500。

### 5.2 WebSocket 对话（前端 ↔ Go 后端，`/ws/chat?userId=`）

**客户端 → 服务端**

```json
{"type":"chat","requestId":"r1","conversationId":"","text":"我想做一个高中数学教练","templateId":2}
{"type":"stop","requestId":"r1"}
{"type":"ping"}
```

**服务端 → 客户端**

| type | 字段 | 说明 |
| --- | --- | --- |
| `conversation` | `conversationId` | 新会话（首次对话时生成；ADP 侧真正会话 ID 到达后再次下发） |
| `delta` | `requestId, delta` | 文本增量（对应 ADP `text.delta`） |
| `message` | `raw` | 透传的原始 ADP 事件（`response.created`、`message.added/done`、`response.completed`、`tool_call` 等） |
| `done` | `status: completed \| stopped \| disconnected` | 本轮结束 |
| `error` | `error` | 失败原因（带 `requestId`） |
| `pong` | — | 心跳响应 |

规则：

- 同一连接同时只允许一个进行中的 `requestId`；`stop` 会向 ADP 发送 `stop_generation` 并结束本次流。
- 服务端在 `request_ack`/`response.created` 时记录 `RecordId` 用于停止；`response.completed` 立刻下发 `done` 并结束。
- WS 鉴权：当前按 `userId`（可由前端 visitor id 生成）隔离会话，服务端不把 ADP AppKey/Token 下发到浏览器。

---

## 6. 对话链路与 ADP WebSocket 接入

> 预留章节：以下第 6.1～6.2 为通用流程，**ADP 平台侧的 WebSocket 接入细节（端点/帧格式/Token 换取方式/错误码）与 ADP AI 接口能力（应用/Agent 管理、模型列表等）待平台文档补充后填入 `§6.3 待补充`。**

### 6.1 链路总览

```text
浏览器 ——WS(JSON)——► Go /ws/chat
                        │ 1. 校验 userId，单行一个进行中请求
                        │ 2. 若带 templateId，查 t_prompt 并拼装上下文前缀
                        │ 3. 调用 ADP CreateWebSocketToken（TC3 签名）换取一次性 token
                        │ 4. 以 socket.io v4 over WebSocket 建联 ADP
                        │    · 收到 "0{...}" → 发送 "40{\"token\":\"...\"}"
                        │    · 握手完成后发送 "42[\"request\",{Type:\"request\",Request:{...}}]"
                        │ 5. 解析 "42[\"<event>\",{...}]" → 转成前端事件
                        ▼
                 ADP 智能体应用（流式回复、会话留存）
```

### 6.2 模板上下文注入

当 `chat` 消息带 `templateId` 且未显式给 `contents` 时，服务端将 `text` 改写为：

```text
[Atoms 工坊 · 智能体定制请求]
【所选模板】
名称：学习教练 · 阿知
定位：学习辅导
简介：……
模板提示词：……
角色：…… / 风格：…… / 工作流程：…… / 能力：…… / 约束：…… / 开场白：…… / 兜底策略：……

【用户消息】
<用户原文>
```

与前端工坊的上下文格式保持一致，便于 ADP 应用识别「按模板给配置建议」。

### 6.3 待补充（平台接入章节）

- [ ] ADP WebSocket 建联：正式端点、鉴权头/帧、心跳与超时、断线重连策略、`CreateWebSocketToken` 的返回结构（含 `AppId` 等）
- [ ] ADP 对话事件清单：`request_ack / response.created / message.added / content.added / text.delta / text.replace / tool_call / response.completed / error` 的字段定义与合并规则（参考 `merge.py` 已实现的规则）
- [ ] ADP AI 接口能力：应用管理、Agent 配置、模型清单、会话历史查询/删除（`DescribeConversationList / DescribeConversationMessageList / DeleteConversation`）
- [ ] 模型参数与配额：`deepseek-flash` 等模型名、流式开关、超时与限流

---

## 7. 配置与部署

环境变量（`.env.example`）：

| 变量 | 必填 | 默认 | 说明 |
| --- | --- | --- | --- |
| `ADDR` | 否 | `:8080` | 监听地址 |
| `DATABASE_URL` | 是 | — | PostgreSQL DSN |
| `ADP_APP_KEY` | 是（对话） | — | ADP 应用调用密钥（仅服务端持有） |
| `ADP_APP_ID` | 否 | — | 应用 ID，日志用 |
| `ADP_WS_URL` | 否 | `wss://wss.lke.cloud.tencent.com/adp/v2/chat/conn/` | ADP WS 地址 |
| `ADP_TOKEN_URL` | 否 | `https://wss.lke.cloud.tencent.com/adp/v2/chat/ws/token` | 无 TC 密钥时的 Token 接口 |
| `TC_SECRET_ID / TC_SECRET_KEY / TC_REGION` | 否 | — / `ap-guangzhou` | 腾讯云 API 签名密钥（换取一次性 token） |
| `ALLOWED_ORIGINS` | 否 | `*` | CORS 允许来源（逗号分隔） |

本地运行：

```bash
cd atoms-go-backend
psql "$DATABASE_URL" -f migrations/001_t_prompt.sql
go mod tidy && go run ./cmd/server     # 或 make run
```

容器：

```bash
docker build -t atoms-go .
docker run -p 8080:8080 --env-file .env atoms-go
```

前端对接：

- 静态版/Node 版将接口基址指向 Go 后端（Node 版设置 `BACKEND_ORIGIN=http://127.0.0.1:8080`；或前端直连 `http://<go-host>:8080`，需将前端域名加入 `ALLOWED_ORIGINS`）。
- 对话页把 `/ws/chat` 换成 `ws(s)://<go-host>/ws/chat?userId=<visitorId>`。

---

## 8. 安全设计

1. **密钥只存服务端**：`ADP_APP_KEY`、`TC_SECRET_*` 仅通过环境变量注入，不进入前端、不写日志、不下发 WS。
2. **SQL 注入防护**：全部参数化查询；`search` 用 `ILIKE` 参数绑定。
3. **输入约束**：JSON 请求体上限 1MB；`template_key ≤ 64`、`name ≤ 80`；WS 读取上限 8MB；单连接同时一个请求。
4. **会话隔离**：WS 以 `userId` 区分访客；未在服务端保存对话正文，对话历史由 ADP 侧按 VisitorId 留存。
5. **CORS**：默认 `*` 便于演示；生产应配置为明确的前端域名（并在 `CheckOrigin` 中收敛 WS 跨域）。
6. **限流建议**：`/api/templates` 写接口按 IP 限流；`/ws/chat` 每连接每分钟消息数限制；可接入反向代理层限流（未在代码中实现，属运维层）。

---

## 9. 可观测性

- 结构化日志（标准库 `log`）：`[atoms-go]` 启动信息、`[http]` 请求方法与耗时、`[ws]` token/建联错误（不含密钥）。
- 健康检查 `/health`：数据库连通性 `db: true/false`。
- 建议扩展：Prometheus 指标（会话数、WS 连接数、token 换取失败率、首字延迟）。

---

## 10. 已知限制与后续

- 对话正文不落库（依赖 ADP 会话留存）；如需本地历史，新增 `t_chat_record` 表并在 `ws` 读循环中按事件合并记录。
- 当前 WS 代理为「一请求一上游连接」；若 ADP 支持多轮复用连接，可改为会话级长连接并缓存 token。
- 悬浮助手（/api/chat）仍由站点原有云函数承载，未迁移到 Go 后端；可在后续统一到 Go。
- 登录拦截已下线（按需求），本服务不提供用户体系；如需，可在 `userId` 基础上引入 token 鉴权中间件。
- ADP 平台接入细节见 §6.3（待补充）。

---

## 11. 附录：测试与验收记录

本地冒烟（Go 1.22.2 + PostgreSQL 16 + 模拟 ADP WS 服务）：

- `t_prompt` 迁移成功，种子 4 条模板。
- REST：列表/过滤/新建/重复 409/详情/PATCH/删除/404 全部通过。
- WS：`ping→pong`；带 `templateId=2` 的 `chat` 返回事件序列
  `conversation → response.created → text.delta ×2 → response.completed → done`；
  上游收到的请求文本开头为 `[Atoms 工坊 · 智能体定制请求] 【所选模板】 名称：学习教练 · 阿知 …`，证明模板上下文注入生效。
