# atoms-go-backend

Atoms 智能体定制平台的 Go 后端：
- 模板 CRUD（表 `t_prompt`，PostgreSQL）
- 前端 WebSocket 对话接入（`/ws/chat`），服务端持有 ADP 应用 Key，代理到 ADP WebSocket 对话服务

完整方案见 [`docs/TECH_DESIGN.md`](docs/TECH_DESIGN.md)。

## 快速开始

```bash
# 1. 准备数据库
createdb atoms
psql "$DATABASE_URL" -f migrations/001_t_prompt.sql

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
| GET | `/api/templates?tag=&status=&search=&page=&size=` | 模板列表 |
| POST | `/api/templates` | 新建模板（`template_key` 唯一） |
| GET/PATCH/PUT/DELETE | `/api/templates/{id}` | 详情 / 更新 / 删除 |
| WS | `/ws/chat?userId=` | 对话（JSON 帧，SSE 风格事件） |

WS 消息：

```json
// 客户端 → 服务端
{"type":"chat","requestId":"r1","text":"我想做一个高中数学教练","templateId":2}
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
- `ADP_APP_KEY`：ADP 应用调用密钥（仅服务端）
- `TC_SECRET_ID / TC_SECRET_KEY`：可选，腾讯云 API 密钥，用于 `CreateWebSocketToken`（不填则走 `ADP_TOKEN_URL`）
- `ADP_WS_URL`、`ADP_TOKEN_URL`、`ALLOWED_ORIGINS`、`ADDR`

## 前端对接

- REST：`/api/templates*`
- 对话：`new WebSocket(wsOrigin + '/ws/chat?userId=' + visitorId)`，发 `chat`，收 `delta/message/done`
- 安全：密钥不下发浏览器；生产请把 `ALLOWED_ORIGINS` 设为前端域名

## 目录

```text
cmd/server/main.go
internal/config  环境变量
internal/model   结构体
internal/store   t_prompt 增删改查（pgx v5）
internal/api     REST API + 健康检查 + CORS
internal/ws      /ws/chat 与 ADP socket.io WS 代理
internal/adp     CreateWebSocketToken（TC3-HMAC-SHA256）
migrations/      001_t_prompt.sql
docs/            TECH_DESIGN.md
```
