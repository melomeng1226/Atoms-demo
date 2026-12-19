# Atoms-demo

Atoms 智能体定制平台的 Web 项目：面向 C 端用户，选模板或输入一句提示词生成智能体配置，生成后在新标签页与智能体对话。

## 项目结构

```text
web/                      # 站点全部代码
├── frontend/              # 站点前端（静态托管版：首页 + 新标签页对话页）
│   ├── index.html         # 首页：Hero、搭建工坊、能力展示、Bento 信任区、模板、草稿
│   ├── chat.html / chat.js# 新标签页对话页
│   ├── app.js / styles.css
│   └── adp-chat/          # ADP 对话客户端与 UI 资源
├── frontend-node/         # Node.js 版前端（Express + EJS），用法见其 README
├── atoms-go-backend/      # Go 后端（模板 CRUD 表 t_prompt + WS 对话代理 ADP），见 docs/TECH_DESIGN.md
├── functions/             # 后端（FastAPI 云函数）
│   ├── atoms/             # /api/atoms：模板、生成、草稿
│   ├── chat/              # /api/chat：对话 SSE（/agent/chat 为新标签页对话入口）
│   └── auth/              # /api/auth：登录会话（当前未启用拦截）
├── migrations/            # PostgreSQL 迁移脚本
└── adp-sites.json         # 站点云存储声明
```

## 本地启动（Node.js 版前端）

```bash
cd web/frontend-node
npm install
npm start                  # http://127.0.0.1:3000
```

环境变量：`PORT`（默认 3000）、`BACKEND_ORIGIN`（`/api/*` 代理目标，默认 `https://atoms-studio.adpcloud.site`）。

## 线上部署

站点域名：https://atoms-studio.adpcloud.site

- 前端为静态资源；后端为 `atoms`、`chat`（`auth` 保留）
- 智能体对话调用已发布 ADP 应用 `2061341508430894016`（SSE 流式）

## 接口概览

| 接口 | 说明 |
| --- | --- |
| `GET /api/atoms/templates` | 模板列表 |
| `POST /api/atoms/generate` | 生成智能体配置草稿（`save=true` 写入草稿） |
| `GET/DELETE /api/atoms/drafts[/{id}]` | 草稿列表 / 删除 |
| `POST /api/chat/agent/chat` | 新标签页对话（首轮注入智能体上下文，SSE） |
| `POST /api/chat/chat` | 悬浮助手对话（SSE） |
| `GET /api/chat/config` | 助手配置（名称、欢迎语、示例问题） |
