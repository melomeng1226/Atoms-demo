# Atoms 前端 · Node.js 版（Express + EJS）

## 启动

```bash
cd frontend-node
npm install
npm start            # 默认 http://127.0.0.1:3000
```

> 需要 Node.js >= 12（推荐 18+）。如果终端注入了 `NODE_OPTIONS` 且使用 Node 12 启动报语法错误，可用 `NODE_OPTIONS= npm start` 清除预加载项。

可选环境变量：

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `PORT` | `3000` | 监听端口 |
| `HOST` | `0.0.0.0` | 监听地址 |
| `BACKEND_ORIGIN` | `https://atoms-studio.adpcloud.site` | `/api/*` 代理目标（站点后端） |

开发：

```bash
PORT=3100 npm run dev
```

## 页面与接口

- `GET /` 首页（搭建工坊，EJS 视图 `views/index.ejs`）
- `GET /chat` 智能体对话页（`views/chat.ejs`，由工坊新标签页打开 `/#` 携带上下文）
- `GET /api/*` 原样流式代理到 `BACKEND_ORIGIN`（保留 SSE 不缓冲）
- `GET /healthz` Node 服务健康检查
- 静态资源：`/styles.css`、`/app.js`、`/chat.js`、`/adp-chat/**`

## 目录

```text
frontend-node/
├── server.js          # Express 入口
├── routes/api.js      # /api 流式反向代理
├── views/index.ejs    # 首页模板
├── views/chat.ejs     # 对话页模板
└── public/            # styles.css / app.js / chat.js / adp-chat 资源
```
