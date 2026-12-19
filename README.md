# Atoms-demo

Atoms 智能体定制平台的 Web 项目：面向 C 端用户，选择模板或输入一句提示词生成智能体配置，生成后在新标签页与智能体对话。

最终用户使用说明见 [`用户使用手册.md`](用户使用手册.md)；Harness 工程化改进项与验收标准见 [`Harness改进方案.md`](Harness改进方案.md)。

## 项目结构

```text
server/                     # Go 后端（推荐）：模板/生成/草稿/对话/会话历史，兼容现有前端协议
├── cmd/server/             # 服务入口
├── internal/api/           # /api/templates 模板 CRUD
├── internal/atoms/         # /api/atoms/* 兼容旧前端接口
├── internal/chatapi/       # /api/chat/*、/api/chat/agent/* SSE 兼容接口
├── internal/adp/           # 腾讯云 ADP 对话服务 HTTP SSE 客户端
├── internal/ws/            # /ws/chat WebSocket 对话（附加能力）
├── internal/store/         # PostgreSQL 存储（pgx v5）
├── migrations/             # 001_t_prompt.sql、002_atoms_compat.sql
└── .env.example            # 后端环境变量模板
web/                        # 前端与旧版 Python 云函数
├── frontend/               # 静态前端（首页 + 新标签页对话页）
├── frontend-node/          # Node.js 前端（Express + EJS，含 /api 流式代理）
├── functions/              # 旧版 FastAPI 云函数：atoms / chat / auth
├── migrations/             # 旧版云数据库迁移：001_init / 002_chat_init / 003_auth
└── adp-sites.json          # 站点云存储声明
```

## 环境要求

- Go 1.22+
- PostgreSQL（Go 后端与旧版 Python 云函数共用表结构时可直接复用库）
- Node.js >= 12（推荐 18+）
- 已发布的腾讯云 ADP 应用及其 `ADP_APP_KEY`（服务端配置，禁止下发浏览器）

## 推荐启动方式（Go 后端 + Node 前端）

### 1. 准备数据库

```bash
createdb atoms
export DATABASE_URL='postgres://atoms:atoms@127.0.0.1:5432/atoms?sslmode=disable'

psql "$DATABASE_URL" -f server/migrations/001_t_prompt.sql
psql "$DATABASE_URL" -f server/migrations/002_atoms_compat.sql
```

`002_atoms_compat.sql` 会创建/补齐 `atoms_drafts`、`adp_chat_conversations`（含 `context_data`）、`adp_chat_records`。

### 2. 配置 Go 后端

```bash
cd server
cp .env.example .env
# 编辑 .env，至少填写 DATABASE_URL、ADP_APP_KEY
```

环境变量说明：

| 变量 | 必填 | 默认值 | 说明 |
| --- | --- | --- | --- |
| `DATABASE_URL` | 是 | — | PostgreSQL DSN |
| `ADP_APP_KEY` | 是（对话） | — | ADP 应用调用密钥，仅服务端持有 |
| `ADP_APP_ID` | 否 | — | ADP 应用 ID，仅用于日志/展示 |
| `ADP_CHAT_URL` | 否 | `https://wss.lke.cloud.tencent.com/adp/v2/chat` | ADP 对话端 HTTP SSE 地址 |
| `ADDR` | 否 | `:8080` | Go 服务监听地址 |
| `ALLOWED_ORIGINS` | 否 | `*` | CORS 允许来源（逗号分隔） |
| `APP_NAME` | 否 | `AI 助手` | 对话助手名称（`/api/chat/config`） |
| `APP_AVATAR` | 否 | 空 | 助手头像 URL |
| `APP_GREETING` | 否 | `你好，有什么可以帮你？` | 欢迎语 |
| `APP_QUESTIONS` | 否 | 空 | 示例问题，用竖线分隔，最多 6 个 |
| `CHAT_MAX_SECONDS` | 否 | `895` | 单次回复最长时长（秒），超时截断并保存历史 |
| `TC_SECRET_ID` / `TC_SECRET_KEY` / `TC_REGION` | 否 | — / `ap-guangzhou` | 保留配置，HTTP SSE 模式不使用 |
| `ADP_WS_URL` / `ADP_TOKEN_URL` | 否 | 官方默认 | 保留配置，HTTP SSE 模式不使用 |

### 3. 启动 Go 后端

```bash
cd server
set -a; . ./.env; set +a
go run ./cmd/server          # 默认监听 :8080
```

编译/容器方式：

```bash
make build                   # 产物 bin/atoms-go
./bin/atoms-go

docker build -t atoms-go .
docker run -p 8080:8080 --env-file .env atoms-go
```

### 4. 配置并启动前端

```bash
cd web/frontend-node
npm install
BACKEND_ORIGIN=http://127.0.0.1:8080 NODE_OPTIONS= npm start
# 访问 http://127.0.0.1:3000
```

前端环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `3000` | Node 前端监听端口 |
| `HOST` | `0.0.0.0` | Node 前端监听地址 |
| `BACKEND_ORIGIN` | `https://atoms-studio.adpcloud.site` | `/api/*` 代理目标；本地指向 Go 后端 `http://127.0.0.1:8080` |

说明：
- 前端页面会请求 `/api/atoms/*` 与 `/api/chat/*`，由 `frontend-node` 流式转发给 `BACKEND_ORIGIN`，SSE 不缓冲。
- 使用 Node 12 时，如终端注入了 `NODE_OPTIONS` 预加载项，请加 `NODE_OPTIONS=` 清空。

### 5. 验证

```bash
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8080/api/atoms/templates
curl http://127.0.0.1:8080/api/chat/config
```

浏览器打开 `http://127.0.0.1:3000`，选择模板生成智能体并进入对话页测试流式回复。

## 旧版 Python 云函数方式（可选）

`web/functions` 为原有 FastAPI 云函数，继续保留以兼容云端部署：

```bash
# 数据库迁移（云数据库或自建 PostgreSQL）
psql "$DATABASE_URL" -f web/migrations/001_init.sql
psql "$DATABASE_URL" -f web/migrations/002_chat_init.sql
psql "$DATABASE_URL" -f web/migrations/003_auth.sql
```

`web/functions/chat` 主要环境变量：

| 变量 | 说明 |
| --- | --- |
| `ADP_APP_KEY` | ADP 应用密钥 |
| `ADP_CHAT_URL` | ADP 对话端地址，默认 `https://wss.lke.cloud.tencent.com/adp/v2/chat` |
| `CHAT_TRANSPORT` | `sse`（默认）或 `ws`；`ws` 需要 `TC_SECRET_ID` / `TC_SECRET_KEY` |
| `CHAT_MAX_SECONDS` / `HEARTBEAT_SECONDS` | SSE 单次回复上限 / 心跳间隔 |
| `APP_NAME` / `APP_AVATAR` / `APP_GREETING` / `APP_QUESTIONS` | `/config` 返回内容 |
| `CLOUDBASE_ENV_ID` / `CLOUDBASE_APIKEY` / `CLOUDBASE_REGION` | 云数据库连接；未配置时设置 `LOCAL_DEV=1` 使用内存存储 |
| `LOCAL_STORAGE_DIR` / `STORAGE_BUCKET` | 本地文件替身目录 / 对象存储桶 |
| `REQUIRE_LOGIN` / `REQUIRE_USER_TOKEN` / `USER_TOKEN_SECRET` | 访客/登录校验策略 |
| `ALLOWED_ORIGINS` | CORS 来源 |

`web/functions/atoms` 与 `web/functions/auth` 通过 `CLOUDBASE_ENV_ID`、`CLOUDBASE_APIKEY` 访问云数据库；本地联调优先使用 Go 后端。

## 接口概览

| 接口 | 说明 |
| --- | --- |
| `GET /health` | Go 服务健康检查（含数据库） |
| `GET /api/templates` | 管理侧模板列表（`t_prompt`） |
| `POST /api/templates`、`GET/PATCH/DELETE /api/templates/{id}` | 管理侧模板 CRUD |
| `GET /api/atoms/templates` | 前端模板列表（`{ "templates": [...] }`） |
| `POST /api/atoms/generate` | 规则化生成智能体配置（`save:true` 保存草稿） |
| `GET/DELETE /api/atoms/drafts[/{id}]` | 草稿列表 / 详情 / 删除 |
| `POST /api/chat/agent/chat` | 新标签页对话（注入智能体上下文，SSE） |
| `POST /api/chat/chat` | 悬浮助手对话（SSE） |
| `GET /api/chat/config` | 助手配置（名称、欢迎语、示例问题、`transport=sse`） |
| `GET /api/chat/conversations`、`GET /api/chat/conversations/{id}/records`、`DELETE /api/chat/conversations/{id}` | 会话列表 / 历史记录 / 删除（按 `X-ADP-Visitor` 隔离） |
| `GET /api/chat/health`、`GET /api/chat/suggestions` | 对话健康检查 / 快捷指令 |
| `WS /ws/chat` | 附加的 WebSocket 对话能力 |

说明：`/api/chat/agent/*` 下同样提供 `/config`、`/conversations`、`/upload` 等镜像路径；`/upload` 与 `/file` 暂未接入对象存储，返回 `501 { "detail": "..." }`，文本对话不受影响。

## 生产部署注意事项

- 所有密钥仅通过环境变量注入，不要提交 `.env` 或真实密钥。
- 设置 `ADP_APP_KEY`、`ADP_APP_ID`，按官方文档确认 `ADP_CHAT_URL`。
- 前端与 Go 后端建议同域部署（反向代理 `/api/*` 与 `/ws/chat` 到 `:8080`），并启用 HTTPS。
- 定期备份 PostgreSQL 中的 `t_prompt`、`atoms_drafts`、`adp_chat_conversations`、`adp_chat_records`。
