/**
 * /api 代理路由：把 /api/atoms、/api/chat、/api/auth 原样转发给站点后端。
 *
 * 站点后端约定（见协议）：
 *   /api/atoms/*  → atoms 云函数
 *   /api/chat/*   → chat 云函数（包含 /api/chat/agent/chat 这个 SSE 入口）
 *   /api/auth/*   → auth 云函数
 *
 * 使用原生 http/https 流式转发：不缓冲 SSE（text/event-stream），保留
 * 心跳与增量帧；透传 Cookie、Set-Cookie、Cache-Control 等头。
 */
"use strict";

const http = require("http");
const https = require("https");
const { URL } = require("url");

const HOP_BY_HOP = new Set([
  "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
  "te", "trailer", "transfer-encoding", "upgrade", "host",
]);

function createRouter(defaultOrigin) {
  // 用普通中间件函数而不是 express.Router 的强制 body parser，避免吞掉 SSE 流
  return function apiProxy(req, res) {
    const origin = new URL(defaultOrigin);
    const client = origin.protocol === "https:" ? https : http;
    const target = new URL(req.originalUrl, origin);

    const headers = {};
    for (const [k, v] of Object.entries(req.headers)) {
      if (HOP_BY_HOP.has(k.toLowerCase())) continue;
      headers[k] = v;
    }
    headers.host = origin.host;

    const upstream = client.request(
      target,
      { method: req.method, headers },
      (upRes) => {
        const respHeaders = {};
        for (const [k, v] of Object.entries(upRes.headers)) {
          if (HOP_BY_HOP.has(k.toLowerCase())) continue;
          // 多 Set-Cookie 已是数组，保持原样
          respHeaders[k] = v;
        }
        res.writeHead(upRes.statusCode || 502, respHeaders);
        upRes.pipe(res);
      }
    );

    upstream.setTimeout(900_000, () => upstream.destroy(new Error("upstream timeout")));
    upstream.on("error", (err) => {
      if (res.headersSent) { res.destroy(); return; }
      res.status(502).json({ ok: false, message: `后端服务不可用：${err.message}` });
    });

    req.pipe(upstream);
  };
}

module.exports = { createRouter };
