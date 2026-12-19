# 前端接入 Go 后端（WS 对话）

## 1. 渲染与接口基址
- 工坊模板列表改用 `GET <go>/api/templates?status=1`，响应 `{ok, items[], total}`（字段：id, template_key, name, tag, summary, prompt, config, sort, status）。
- 生成智能体时本地草稿仍可用 `/api/atoms/generate`（站点云函数），或者后续把 `t_prompt` 作为唯一模板源。

## 2. 新标签页对话页（chat.html / chat.js）改接 WS
把现有 `ADPClient.create({apiBase:"/api/chat/agent"})` 替换为自定义 WebSocket 客户端：

```js
function connectChat({ userId, onEvent }) {
  const ws = new WebSocket(`wss://<go-host>/ws/chat?userId=${encodeURIComponent(userId)}`);
  ws.onopen = () => ws.send(JSON.stringify({ type: "ping" }));
  ws.onmessage = (e) => onEvent(JSON.parse(e.data));
  return ws;
}
// 发送一轮
ws.send(JSON.stringify({ type: "chat", requestId: "r1", conversationId, text, templateId }));
// 事件
// conversation -> 记录 conversationId
// delta        -> 追加到助手消息文本
// message      -> raw 事件（可选渲染工具步骤）
// done / error -> 结束本轮 / 提示错误
// 停止：ws.send(JSON.stringify({ type: "stop", requestId: "r1" }))
```

- 历史会话目前由 ADP 留存（按 `userId`），前端刷新后如需回放历史需增加 `GET /api/chat/history?userId=`（后端待实现，可选）。
- 未登录状态下用随机 visitor id（localStorage）作为 `userId` 即可。
