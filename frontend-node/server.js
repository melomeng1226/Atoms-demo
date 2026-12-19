/**
 * Atoms 智能体定制平台 · Node.js 前端服务（Express + EJS）
 *
 * 职责：
 *   1. 渲染页面：/            → 首页（搭建工坊）
 *              /chat          → 智能体对话页（新标签页）
 *   2. 托管静态资源：/styles.css、/app.js、/chat.js、/adp-chat/**
 *   3. 代理后端接口：/api/atoms、/api/chat、/api/auth → 环境变量 BACKEND_ORIGIN
 *      （默认指向已部署的线上站点；本地没有后端时也能直接联调）
 *
 * 启动：
 *   npm install
 *   npm start                       # 默认 http://127.0.0.1:3000
 *   PORT=8080 npm start
 *   BACKEND_ORIGIN=http://127.0.0.1:9000 npm run dev   # 指向本地/自定义后端
 */
"use strict";

const path = require("path");
const express = require("express");
const apiRouter = require("./routes/api");

const app = express();
const PORT = Number(process.env.PORT) || 3000;
const HOST = process.env.HOST || "0.0.0.0";
const BACKEND_ORIGIN = (process.env.BACKEND_ORIGIN || "https://atoms-studio.adpcloud.site").replace(/\/+$/, "");

app.disable("x-powered-by");
app.set("view engine", "ejs");
app.set("views", path.join(__dirname, "views"));

// 接口代理必须在静态资源之前注册，且不解析 body（由流式转发）
app.use("/api", apiRouter.createRouter(BACKEND_ORIGIN));

// 静态资源（相对路径 ./styles.css 等都能命中）
app.use(express.static(path.join(__dirname, "public"), { maxAge: 0, etag: true }));

// 页面路由
app.get("/", (req, res) => {
  res.set("Cache-Control", "no-store");
  res.render("index", { page: "home" });
});

app.get("/chat", (req, res) => {
  res.set("Cache-Control", "no-store");
  res.render("chat", { page: "chat" });
});

// 兼容旧的 .html 访问
app.get("/index.html", (req, res) => res.redirect(302, "/"));
app.get("/chat.html", (req, res) => res.redirect(302, "/chat"));

// 健康检查（Node 服务自身）
app.get("/healthz", (req, res) => res.json({ status: "ok", backend: BACKEND_ORIGIN }));

// 404
app.use((req, res) => {
  res.status(404).type("text/plain; charset=utf-8").send("404 · 页面不存在");
});

app.listen(PORT, HOST, () => {
  console.log(`[atoms-frontend-node] http://127.0.0.1:${PORT}  (backend: ${BACKEND_ORIGIN})`);
});
