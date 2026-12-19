/* Atoms 智能体对话页（新标签页）：读取工坊带过来的上下文，恢复对话 UI 并带上智能体配置。
   - 登录拦截与首页一致
   - 数据从 location.hash 中的 base64 JSON（工坊生成后写入）或 localStorage 兜底
   - 对话走 /api/chat/agent/chat（后端在首轮自动注入智能体上下文） */
(function () {
  "use strict";
  const $ = (id) => document.getElementById(id);

  function readCtx() {
    try {
      const h = location.hash || "";
      const m = h.match(/(?:^#|&)c=([A-Za-z0-9+/=_-]+)/);
      if (m) {
        const raw = m[1].replace(/-/g, "+").replace(/_/g, "/");
        const json = decodeURIComponent(escape(atob(raw)));
        return JSON.parse(json);
      }
    } catch (e) { /* ignore */ }
    try {
      const s = sessionStorage.getItem("atoms_chat_ctx");
      if (s) return JSON.parse(s);
    } catch (e) { /* ignore */ }
    return null;
  }

  const ctx = readCtx() || {};
  const agent = ctx.agent || {};

  function esc(str) {
    return String(str == null ? "" : str).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  function showToast(msg) {
    const el = $("toast");
    if (!el) return;
    el.textContent = msg;
    el.classList.add("show");
    setTimeout(() => el.classList.remove("show"), 2400);
  }

  function renderAgentCard() {
    const cfg = agent.config || {};
    const name = agent.name || "我的智能体";
    document.title = "与 " + name + " 对话 · Atoms";
    $("navTitle").textContent = "与「" + name + "」对话";
    $("agentTag").textContent = agent.tag || "通用助手";
    $("agentName").textContent = name;
    $("agentSummary").textContent = agent.summary || (ctx.prompt ? "面向你的需求生成的智能体。" : "请在下方输入消息开始对话。");
    $("cfgOpening").textContent = cfg.opening || "—";
    $("cfgSteps").innerHTML = (cfg.steps || []).map((s) => `<li>${esc(s)}</li>`).join("");
    $("cfgSkills").innerHTML = (cfg.skills || []).map((s) => `<span class="pill">${esc(s)}</span>`).join("") || '<span class="pill">通用对话</span>';
    $("cfgRules").innerHTML = (cfg.constraints || []).map((s) => `<span class="pill">${esc(s)}</span>`).join("") || '<span class="pill">不编造信息</span>';
    $("cfgPrompt").textContent = agent.system_prompt || (ctx.prompt ? ctx.prompt : "（未生成配置，直接与智能体对话）");
  }

  function mountChat() {
    if (!window.ADPChatUI || window.__atomsChatMounted) return;
    window.__atomsChatMounted = true;
    const cfg = agent.config || {};
    const opening = cfg.opening || "你好，我是你的智能体，有什么可以帮你？";
    const host = $("chat");
    host.innerHTML = "";
    // 对话后端使用 /api/chat/agent/chat 的 SSEClient 兼容入口：客户端请求 /chat，所以 apiBase 指到 /api/chat/agent
    const client = window.ADPClient.create({ apiBase: "/api/chat/agent" });
    // 包装 client.send：首轮附带智能体配置，后续轮次按 conversationId 续聊
    const rawSend = client.send.bind(client);
    client.send = function (input, handlers) {
      const body = input || {};
      // ADPClient 的 apiBase 已指向 /api/chat/agent，发送时路径是 /chat，对应后端 /agent/chat。
      // 首轮把智能体配置送给后端（由后端拼进上下文），并带上开场白/名称。
      if (!body.conversationId) {
        body.options = {
          agentName: agent.name || "我的智能体",
          systemPrompt: agent.system_prompt || "",
          opening: opening,
        };
      }
      return rawSend(body, handlers);
    };
    window.ADPChatUI.mount(host, {
      mode: "inline",
      client: client,
      css: "./adp-chat/adp-chat-ui.css",
      title: agent.name || "我的智能体",
      fixedTitle: true,
      greeting: opening,
      questions: (cfg.skills || []).slice(0, 3).map((s) => "请用「" + s + "」的方式帮我") || [],
      history: true,
      resume: false,
      placeholder: "向「" + (agent.name || "智能体") + "」提问，Enter 发送，Shift+Enter 换行",
    });
  }

  function start() {
    renderAgentCard();
    mountChat();
  }

  // 先把参数从 hash 清理掉，避免刷新丢失？保留 hash 以便刷新恢复对话上下文。
  renderAgentCard();
  $("toggleCfg").addEventListener("click", () => {
    const box = $("agentCfg");
    box.hidden = !box.hidden;
    $("toggleCfg").textContent = box.hidden ? "查看智能体配置" : "收起智能体配置";
  });
  start();
})();
