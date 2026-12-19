# atoms-go-backend

Atoms 智能体定制平台的 Go 后端：
- 模板 CRUD（表 `t_prompt`，PostgreSQL）
- **兼容现有前端协议**：`/api/atoms/*`（模板/生成/草稿）与 `/api/chat/*`、`/api/chat/agent/*`（HTTP SSE 对话、会话与历史）
- 保留 WebSocket 对话（`/ws/chat`）
- 服务端持有 ADP 应用 Key，按腾讯云 ADP 对话端 HTTP SSE 接口（`/adp/v2/chat`）转发流式回复
- 每轮对话把 `prompt`/模板上下文与用户输入统一拼装后写入 `Contents` 提交给 ADP

完整方案见 [`docs/TECH_DESIGN.md`](docs/TECH_DESIGN.md)。

## 快速开始

```bash
# 1. 准备数据库
createdb atoms
psql "$DATABASE_URL" -f migrations/001_t_prompt.sql
psql "$DATABASE_URL" -f migrations/002_atoms_compat.sql

# 2. 依赖（国内用 goproxy.cn）
GOPROXY=https://goproxy.cn,direct go mod tidy

# 3. 配置并启动
cp .env.example .env    # 填 DATABASE_URL、ADP_APP_KEY 等
set -a; . ./.env; set +a
go run ./cmd/server     # 监听 :8080
```

编译：

```bash
make build              # bin/atoms-go
./bin/atoms-go
```

容器：

```bash
docker build -t atoms-go .
docker run -p 8080:8080 --env-file .env atoms-go
```

## 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/health` | 健康检查（含 DB） |
| GET | `/api/templates?tag=&status=&search=&page=&size=` | 模板列表（管理接口） |
| POST | `/api/templates` | 新建模板（`template_key` 唯一） |
| GET/PATCH/PUT/DELETE | `/api/templates/{id}` | 详情 / 更新 / 删除 |
| GET | `/api/atoms/templates` | 旧前端模板列表（`{templates:[...]}`） |
| POST | `/api/atoms/generate` | 旧前端规则化生成智能体（可 `save:true` 存草稿） |
| GET/DELETE | `/api/atoms/drafts`、`/api/atoms/drafts/{id}` | 草稿列表 / 详情 / 删除 |
| GET | `/api/chat/config`、`/api/chat/suggestions`、`/api/chat/health` | 对话配置（`transport=sse`） |
| POST | `/api/chat/chat`、`/api/chat/agent/chat` | HTTP SSE 流式对话（兼容前端 ADPClient） |
| GET/DELETE | `/api/chat/conversations`、`/api/chat/conversations/{id}/records`、`/api/chat/conversations/{id}` | 会话列表 / 历史记录 / 删除 |
| WS | `/ws/chat?userId=` | 附加的 WebSocket 对话（JSON 帧） |

兼容接口同时支持 `/api/chat/agent/*` 前缀（前端新 tab 对话页使用），访客身份取请求头 `X-ADP-Visitor`。

WS 消息：

```json
// 客户端 → 服务端
{"type":"chat","requestId":"r1","text":"帮我解这道题","prompt":"你是学习教练，先给出思路提示","templateId":2}
{"type":"stop","requestId":"r1"}
{"type":"ping"}

// 服务端 → 客户端
{"type":"conversation","conversationId":"..."}
{"type":"delta","requestId":"r1","delta":"文本增量"}
{"type":"message","raw":{...ADP原始事件...}}
{"type":"done","status":"completed"}
{"type":"error","error":"..."}
{"type":"pong"}
```

## 环境变量

见 `.env.example`。关键项：
- `DATABASE_URL`：PostgreSQL DSN
- `ADP_APP_KEY`：ADP 应用调用密钥（仅服务端，HTTP SSE 对话必需）
- `ADP_CHAT_URL`：ADP 对话端 HTTP SSE 地址，默认 `https://wss.lke.cloud.tencent.com/adp/v2/chat`
- `ADP_APP_ID`、`ALLOWED_ORIGINS`、`ADDR`
- `TC_SECRET_ID / TC_SECRET_KEY`、`ADP_WS_URL`、`ADP_TOKEN_URL`：保留配置，SSE 模式下不使用

## 前端对接

现有 `web/frontend`、`web/frontend-node` 无需改协议，直接把 `frontend-node` 的 `BACKEND_ORIGIN` 指向本服务即可：

```bash
cd ../web/frontend-node
BACKEND_ORIGIN=http://127.0.0.1:8080 npm start
```

- 首页/草稿：`/api/atoms/templates|generate|drafts*`
- 对话页/悬浮助手：ADPClient SSE → `/api/chat/agent/chat` 或 `/api/chat/chat`
- 会话历史：`/api/chat/conversations` 等（存 PostgreSQL `adp_chat_conversations` / `adp_chat_records`）
- 附件上传 `/upload` 与文件预览 `/file` 暂未接入对象存储，返回 501 `{detail}`，文本对话不受影响
- 旧的 WebSocket 接入（`/ws/chat`）继续保留
- 安全：密钥不下发浏览器；生产请把 `ALLOWED_ORIGINS` 设为前端域名

## 目录

```text
cmd/server/main.go
internal/config  环境变量
internal/model   结构体
internal/store   t_prompt / 草稿 / 会话 / 记录（pgx v5）
internal/api     模板 CRUD REST API + 健康检查 + CORS
internal/atoms   /api/atoms/* 兼容旧前端接口
internal/chatapi /api/chat/* SSE 兼容旧前端接口（含历史记录）
internal/ws      /ws/chat WebSocket 对话
internal/adp     ADP HTTP SSE 对话客户端（/adp/v2/chat）
migrations/      001_t_prompt.sql、002_atoms_compat.sql
docs/            TECH_DESIGN.md
```
