/* Atoms 中文站前端逻辑 —— 原生 JS，无构建步骤。
   页面：导航下拉 / Hero 星点与模拟生成进度 / 搭建工坊（模板、生成、草稿）。 */
(function () {
  "use strict";

  const API = "/api/atoms";
  const $ = (id) => document.getElementById(id);

  const state = {
    templates: [],
    selectedTemplate: null,
    skills: [],
    rules: [],
    agent: null,
    saving: false,
  };

  // ------------------------------------------------------------ 工具
  async function api(path, options) {
    const res = await fetch(API + path, Object.assign({ credentials: "same-origin", headers: { "Content-Type": "application/json" } }, options || {}));
    let data = null;
    try { data = await res.json(); } catch (e) { /* ignore */ }
    if (!res.ok) {
      const msg = (data && (data.detail || data.message)) || `请求失败（${res.status}）`;
      throw new Error(typeof msg === "string" ? msg : "请求失败");
    }
    return data;
  }

  function esc(str) {
    return String(str == null ? "" : str).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  let toastTimer = null;
  function toast(msg) {
    const el = $("toast");
    el.textContent = msg;
    el.classList.add("show");
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => el.classList.remove("show"), 2600);
  }

  function setMsg(text, type) {
    const el = $("formMsg");
    el.textContent = text || "";
    el.className = "form-msg" + (type ? " " + type : "");
  }

  function formatTime(iso) {
    if (!iso) return "";
    const d = new Date(iso);
    if (isNaN(d)) return "";
    const pad = (n) => String(n).padStart(2, "0");
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
  }

  function splitTags(text) {
    return String(text || "").split(/[、,，\n]/).map((s) => s.trim()).filter(Boolean);
  }
  function dedupe(list) { return Array.from(new Set(list)); }
  function scrollToEl(sel) {
    const el = document.querySelector(sel);
    if (el) el.scrollIntoView({ behavior: "smooth" });
  }

  // ------------------------------------------------------------ 导航 / 星点 / 点阵地球
  function initNav() {
    const burger = $("navBurger");
    const links = $("navLinks");
    burger.addEventListener("click", () => {
      const open = links.classList.toggle("open");
      burger.setAttribute("aria-expanded", String(open));
    });
    document.querySelectorAll(".nav-item.has-menu").forEach((item) => {
      const btn = item.querySelector(".nav-menu-btn");
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const open = item.classList.toggle("open");
        btn.setAttribute("aria-expanded", String(open));
      });
    });
    document.querySelectorAll(".nav-links a").forEach((a) => {
      a.addEventListener("click", () => {
        links.classList.remove("open");
        burger.setAttribute("aria-expanded", "false");
      });
    });
    document.addEventListener("click", () => {
      document.querySelectorAll(".nav-item.has-menu.open").forEach((i) => i.classList.remove("open"));
    });
  }

  function initStars() {
    const box = $("heroStars");
    if (!box) return;
    const frag = document.createDocumentFragment();
    for (let i = 0; i < 110; i++) {
      const s = document.createElement("span");
      const x = Math.random() * 100;
      const y = Math.random() * 100;
      s.style.left = x + "%";
      s.style.top = y + "%";
      s.style.setProperty("--dur", (2 + Math.random() * 4).toFixed(1) + "s");
      s.style.setProperty("--delay", (Math.random() * 4).toFixed(1) + "s");
      if (Math.random() > 0.86) s.className = "big";
      s.style.opacity = String(0.2 + Math.random() * 0.5);
      frag.appendChild(s);
    }
    box.appendChild(frag);
  }

  function initDotGlobe() {
    const svg = $("dotGlobe");
    if (!svg) return;
    const NS = "http://www.w3.org/2000/svg";
    const cx = 110, cy = 110, R = 86;
    // 球面均匀点阵
    const pts = [];
    const N = 260;
    for (let i = 0; i < N; i++) {
      const phi = Math.acos(1 - 2 * (i + 0.5) / N);
      const theta = Math.PI * (1 + Math.sqrt(5)) * i;
      const x = cx + R * Math.sin(phi) * Math.cos(theta);
      const y = cy + R * Math.cos(phi);
      const z = Math.sin(phi) * Math.sin(theta);
      pts.push({ x, y, z });
    }
    pts.sort((a, b) => a.z - b.z);
    pts.forEach((p) => {
      const c = document.createElementNS(NS, "circle");
      c.setAttribute("cx", p.x.toFixed(1));
      c.setAttribute("cy", p.y.toFixed(1));
      c.setAttribute("r", (1.1 + (p.z + 1) * 1.05).toFixed(2));
      c.setAttribute("fill", p.z > -0.2 ? "#2F5BFF" : "#9DB4FF");
      c.setAttribute("opacity", (0.28 + (p.z + 1) * 0.36).toFixed(2));
      svg.appendChild(c);
    });
    const ring = document.createElementNS(NS, "circle");
    ring.setAttribute("cx", cx); ring.setAttribute("cy", cy); ring.setAttribute("r", R);
    ring.setAttribute("fill", "none"); ring.setAttribute("stroke", "rgba(47,91,255,.18)"); ring.setAttribute("stroke-width", "1");
    svg.appendChild(ring);
  }

  // ------------------------------------------------------------ 模板
  const TPL_COLORS = ["#2F5BFF", "#FF4FA3", "#E0621F", "#1C8A4A", "#8B3AD9", "#0F7C7C"];

  async function loadTemplates() {
    try {
      const data = await api("/templates");
      state.templates = data.templates || [];
      renderTemplatePicker();
      renderTemplateGrid();
    } catch (err) {
      $("templatePicker").innerHTML = '<p class="loading-line">模板加载失败，仍可直接按提示词生成。</p>';
      $("templateGrid").innerHTML = '<div class="empty-block">模板暂时加载不出来，请刷新页面重试。</div>';
      console.warn(err);
    }
  }

  function renderTemplatePicker() {
    const box = $("templatePicker");
    const none = `
      <button type="button" class="tpl-option tpl-none${state.selectedTemplate ? "" : " active"}" data-tpl="" role="radio" aria-checked="${!state.selectedTemplate}">
        <span class="tpl-tag">AUTO</span>
        <span class="tpl-name">不使用模板</span>
        <span class="tpl-desc">按提示词自动判断场景</span>
      </button>`;
    const cards = state.templates.map((tpl) => `
      <button type="button" class="tpl-option${state.selectedTemplate === tpl.id ? " active" : ""}" data-tpl="${esc(tpl.id)}" role="radio" aria-checked="${state.selectedTemplate === tpl.id}">
        <span class="tpl-tag">${esc(tpl.tag || "模板")}</span>
        <span class="tpl-name">${esc(tpl.name)}</span>
        <span class="tpl-desc">${esc((tpl.summary || "").slice(0, 26))}${(tpl.summary || "").length > 26 ? "…" : ""}</span>
      </button>`).join("");
    box.innerHTML = none + cards;
  }

  function renderTemplateGrid() {
    const grid = $("templateGrid");
    if (!state.templates.length) { grid.innerHTML = '<div class="empty-block">还没有可用模板。</div>'; return; }
    grid.innerHTML = state.templates.map((tpl, i) => {
      const color = TPL_COLORS[i % TPL_COLORS.length];
      const cfg = tpl.config || {};
      const skills = (cfg.skills || []).slice(0, 3).map((s) => `<span>${esc(s)}</span>`).join("");
      return `
        <article class="tpl-card" style="--accent:${color}">
          <div class="card-top">
            <span class="card-tag">${esc(tpl.tag || "模板")}</span>
            <span class="card-index">T-${esc(tpl.id)}</span>
          </div>
          <h3>${esc(tpl.name)}</h3>
          <p>${esc(tpl.summary || "")}</p>
          <div class="card-meta">${skills}<span>${(cfg.steps || []).length} 步流程</span></div>
          <button type="button" class="btn btn-soft btn-sm js-use-tpl" data-tpl-id="${esc(tpl.id)}">用这个模板搭建</button>
        </article>`;
    }).join("");
  }

  function selectTemplate(id, prefill) {
    state.selectedTemplate = id || null;
    renderTemplatePicker();
    const tpl = state.templates.find((t) => t.id === id);
    if (tpl && prefill) {
      const cfg = tpl.config || {};
      $("nameInput").value = tpl.name.split("·")[0].trim();
      $("toneSelect").value = cfg.tone || "";
      $("openingInput").value = cfg.opening || "";
      $("fallbackInput").value = cfg.fallback || "";
      $("promptInput").value = tpl.prompt || "";
      state.skills = (cfg.skills || []).slice();
      state.rules = (cfg.constraints || []).slice();
      renderTags();
      setMsg("已按模板预填，你可以继续修改每一项。", "ok");
    }
    if (!id && prefill) setMsg("已切换为自动判断场景。", "");
  }

  // ------------------------------------------------------------ 标签输入
  function renderTags() {
    const make = (list, key) => list.map((v, i) => `
      <span class="tag">${esc(v)}<button type="button" data-key="${key}" data-idx="${i}" aria-label="移除 ${esc(v)}">×</button></span>`).join("");
    $("skillList").innerHTML = make(state.skills, "skills");
    $("ruleList").innerHTML = make(state.rules, "rules");
  }

  function addTags(kind, text) {
    const list = splitTags(text);
    if (!list.length) return;
    state[kind] = dedupe(state[kind].concat(list));
    renderTags();
  }

  document.addEventListener("click", (e) => {
    const rm = e.target.closest(".tag button");
    if (rm) {
      state[rm.dataset.key].splice(Number(rm.dataset.idx), 1);
      renderTags();
      return;
    }
    const tplBtn = e.target.closest("[data-tpl]");
    if (tplBtn && tplBtn.classList.contains("tpl-option")) {
      selectTemplate(tplBtn.dataset.tpl, true);
      return;
    }
    const useTpl = e.target.closest(".js-use-tpl");
    if (useTpl) {
      selectTemplate(useTpl.dataset.tplId, true);
      scrollToEl("#workshop");
      setTimeout(() => $("generateBtn").click(), 450);
      return;
    }
    const tryBtn = e.target.closest(".js-try");
    if (tryBtn) {
      selectTemplate(tryBtn.dataset.tpl, true);
      scrollToEl("#workshop");
      setTimeout(() => $("generateBtn").click(), 500);
    }
  });

  ["skillInput", "ruleInput"].forEach((id) => {
    const input = $(id);
    const kind = id === "skillInput" ? "skills" : "rules";
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === "、" || e.key === ",") {
        e.preventDefault();
        addTags(kind, input.value);
        input.value = "";
      } else if (e.key === "Backspace" && !input.value && state[kind].length) {
        state[kind].pop();
        renderTags();
      }
    });
    input.addEventListener("blur", () => {
      if (input.value.trim()) {
        const parts = splitTags(input.value);
        if (parts.length > 1) {
          state[kind] = dedupe(state[kind].concat(parts.slice(0, -1)));
          input.value = parts[parts.length - 1];
          renderTags();
        }
      }
    });
  });

  // ------------------------------------------------------------ Hero 输入框 / 模拟生成进度
  function initHero() {
    const composer = $("heroComposer");
    const input = $("heroInput");
    const progress = $("genProgress");
    const fill = $("gpFill");
    const text = $("gpText");

    const prompts = {
      "电商售后客服": "帮我做一个电商售后客服，能查订单物流、处理退换货，遇到投诉要先安抚情绪。",
      "学习教练": "帮我做一个高中物理学习教练，先问学生卡在哪一步，每次只给一个提示，不直接告诉答案。",
      "旅行规划师": "帮我做一个旅行规划师，根据天数预算和同行人排行程，并给出预算拆分。",
      "内容创作": "帮我写小红书和公众号文案，标题给三个备选，语气轻快。",
    };
    const tplFor = {
      "电商售后客服": "customer-service",
      "学习教练": "study-coach",
      "旅行规划师": "travel-planner",
      "内容创作": "content-writer",
    };
    document.querySelectorAll(".hero-chip").forEach((chip) => {
      chip.addEventListener("click", () => {
        input.value = prompts[chip.textContent.trim()] || "";
        input.focus();
      });
    });

    $("heroPlus").addEventListener("click", () => {
      toast("提示：写明「帮谁、解决什么、怎么说话」，生成的配置会更准");
      input.focus();
    });

    function runProgress() {
      progress.hidden = false;
      fill.style.width = "0%";
      text.textContent = "正在拆解你的需求…";
      let step = 0;
      const stages = ["正在拆解你的需求…", "正在匹配角色与流程…", "正在生成智能体配置…", "完成，请查看预览"];
      const timer = setInterval(() => {
        step++;
        fill.style.width = Math.min(100, step * 28) + "%";
        text.textContent = stages[Math.min(step, stages.length - 1)];
        if (step >= 4) {
          clearInterval(timer);
          setTimeout(() => { progress.hidden = true; }, 1800);
        }
      }, 700);
    }

    composer.addEventListener("submit", (e) => {
      e.preventDefault();
      const prompt = input.value.trim();
      if (!prompt) { input.focus(); toast("先写一句提示词，告诉智能体要做什么"); return; }
      runProgress();
      // 把 Hero 里的提示词带进工坊；若能识别渠道则对应选中模板
      $("promptInput").value = prompt;
      const matched = Object.keys(prompts).find((k) => prompt.includes(prompts[k].slice(4, 10)));
      if (matched && state.templates.some((t) => t.id === tplFor[matched])) {
        selectTemplate(tplFor[matched], false);
      } else {
        selectTemplate(null, false);
      }
      scrollToEl("#workshop");
      setTimeout(() => {
        if (!$("heroInput").value.trim()) return;
        generate(true);
      }, 900);
    });
  }

  // ------------------------------------------------------------ 生成
  async function generate(startedByHero) {
    const prompt = $("promptInput").value.trim();
    if (!prompt) {
      setMsg("先写一句提示词，告诉智能体要做什么。", "error");
      if (!startedByHero) $("promptInput").focus();
      return;
    }
    if ($("skillInput").value.trim()) { addTags("skills", $("skillInput").value); $("skillInput").value = ""; }
    if ($("ruleInput").value.trim()) { addTags("rules", $("ruleInput").value); $("ruleInput").value = ""; }

    const btn = $("generateBtn");
    const label = btn.querySelector(".btn-label");
    const spinner = btn.querySelector(".btn-spinner");
    btn.disabled = true; label.textContent = "正在拆解…"; spinner.hidden = false;
    setMsg("", "");
    try {
      const payload = {
        prompt,
        template_id: state.selectedTemplate || null,
        name: $("nameInput").value.trim() || null,
        tone: $("toneSelect").value || null,
        skills: state.skills,
        rules: state.rules,
        opening: $("openingInput").value.trim() || null,
        fallback: $("fallbackInput").value.trim() || null,
        save: false,
      };
      const data = await api("/generate", { method: "POST", body: JSON.stringify(payload) });
      state.agent = data.agent;
      renderAgent(state.agent);
      setMsg("已生成智能体，正在新标签页打开对话…（如果被浏览器拦截，可点「与智能体对话」）", "ok");
      if (startedByHero) toast("已为你生成智能体，正在打开对话页");
      openChatTab(payload, state.agent);
    } catch (err) {
      setMsg("生成失败：" + err.message, "error");
    } finally {
      btn.disabled = false; label.textContent = "生成智能体"; spinner.hidden = true;
    }
  }

  // ------------------------------------------------------------ 应用问答（SSE）
  let aiAbort = null;
  function stopApplicationAsk() {
    if (aiAbort) { try { aiAbort.abort(); } catch (e) { /* ignore */ } aiAbort = null; }
  }

  function parseSseEvent(raw) {
    // 与后端 merge 一致：增量响应文本来自 response.output_text.delta 等事件
    try { return JSON.parse(raw); } catch (e) { return null; }
  }

  function buildChatContext(payload) {
    const tpl = payload.template_id ? state.templates.find((t) => t.id === payload.template_id) : null;
    const agent = state.agent || {};
    const cfg = agent.config || {};
    return {
      template: tpl ? { id: tpl.id, name: tpl.name, tag: tpl.tag, summary: tpl.summary, prompt: tpl.prompt, config: tpl.config || {} } : null,
      prompt: payload.prompt || "",
      agent: {
        name: agent.name || payload.name || (tpl ? tpl.name : "我的智能体"),
        tag: agent.tag || (tpl ? tpl.tag : "通用助手"),
        summary: agent.summary || "",
        system_prompt: agent.system_prompt || "",
        config: cfg,
      },
    };
  }

  function openChatTab(payload, agent) {
    const ctx = buildChatContext(payload);
    ctx.agent = ctx.agent || {};
    if (agent) ctx.agent.name = agent.name || ctx.agent.name;
    try { sessionStorage.setItem("atoms_chat_ctx", JSON.stringify(ctx)); } catch (e) { /* ignore */ }
    let hash = "";
    try {
      const b64 = btoa(unescape(encodeURIComponent(JSON.stringify(ctx))));
      hash = "#c=" + b64;
    } catch (e) { hash = ""; }
    const url = "./chat.html" + hash;
    // 先尝试直接 window.open 新标签页；被拦截时提示用户点页面上的按钮（保留链接）
    const w = window.open(url, "_blank", "noopener");
    lastChatUrl = url;
    const link = $("openChatLink");
    if (link) { link.href = url; link.hidden = false; }
    if (!w) toast("浏览器拦截了新标签页，请点「与智能体对话」打开");
  }

  let lastChatUrl = "./chat.html";
  function askApplication(_payload) { /* 已改为新标签页对话，保留空实现兼容旧调用 */ }

  function renderAgent(agent) {
    $("emptyState").hidden = true;
    const box = $("agentResult");
    box.hidden = false;
    box.classList.remove("pop-in");
    void box.offsetWidth;
    box.classList.add("pop-in");
    const cfg = agent.config || {};
    $("resTag").textContent = agent.tag || "通用助手";
    $("resName").textContent = agent.name || "我的智能体";
    $("resSummary").textContent = agent.summary || "";
    $("resTone").textContent = cfg.tone || "—";
    $("resSteps").innerHTML = (cfg.steps || []).map((s) => `<li>${esc(s)}</li>`).join("");
    $("resSkills").innerHTML = (cfg.skills || []).map((s) => `<span class="pill">${esc(s)}</span>`).join("") || '<span class="pill">通用对话</span>';
    $("resRules").innerHTML = (cfg.constraints || []).map((s) => `<span class="pill">${esc(s)}</span>`).join("") || '<span class="pill">不编造信息</span>';
    $("resOpening").textContent = cfg.opening || "";
    $("resPrompt").textContent = agent.system_prompt || "";
    $("saveBtn").disabled = false;
    $("saveBtn").textContent = "保存到我的草稿";
  }

  async function saveDraft() {
    if (!state.agent || state.saving) return;
    const btn = $("saveBtn");
    state.saving = true; btn.disabled = true; btn.textContent = "保存中…";
    try {
      const res = await api("/generate", {
        method: "POST",
        body: JSON.stringify({
          prompt: (state.agent.source || {}).prompt || $("promptInput").value.trim(),
          template_id: (state.agent.source || {}).template_id || null,
          name: state.agent.name,
          tone: (state.agent.config || {}).tone,
          skills: (state.agent.config || {}).skills || [],
          rules: (state.agent.config || {}).constraints || [],
          opening: (state.agent.config || {}).opening,
          fallback: (state.agent.config || {}).fallback,
          save: true,
        }),
      });
      if (res.draft_id) { toast("已保存到我的草稿"); loadDrafts(); }
      else toast("保存失败，请重试");
    } catch (err) {
      toast("保存失败：" + err.message);
    } finally {
      state.saving = false; btn.disabled = false; btn.textContent = "保存到我的草稿";
    }
  }

  async function copyText(text, box, okLabel) {
    try { await navigator.clipboard.writeText(text); }
    catch (e) {
      const ta = document.createElement("textarea");
      ta.value = text; ta.style.position = "fixed"; ta.style.opacity = "0";
      document.body.appendChild(ta); ta.select();
      try { document.execCommand("copy"); } catch (err2) { /* ignore */ }
      ta.remove();
    }
    const prev = box.textContent;
    box.textContent = okLabel;
    setTimeout(() => { box.textContent = prev; }, 1400);
  }

  // ------------------------------------------------------------ 草稿
  async function loadDrafts() {
    const wrap = $("draftsWrap");
    try {
      const data = await api("/drafts");
      const drafts = data.drafts || [];
      if (!drafts.length) {
        wrap.innerHTML = '<div class="empty-block">还没有保存过草稿。在上方工坊生成一个智能体，点「保存到我的草稿」就会出现在这里。</div>';
        return;
      }
      wrap.innerHTML = drafts.map(renderDraftCard).join("");
    } catch (err) {
      wrap.innerHTML = '<div class="empty-block">草稿加载失败，请稍后刷新重试。</div>';
    }
  }

  function renderDraftCard(d) {
    const cfg = d.config || {};
    const inner = cfg.config || {};
    const name = cfg.name || d.title || "未命名智能体";
    const tag = cfg.tag || "通用助手";
    const prompt = cfg.source && cfg.source.prompt ? cfg.source.prompt : d.prompt;
    return `
      <article class="draft-card" data-id="${esc(d.id)}">
        <div class="d-top">
          <span class="d-tag">${esc(tag)}</span>
          <span class="d-time">${esc(formatTime(d.created_at))}</span>
        </div>
        <h3>${esc(name)}</h3>
        <p class="d-prompt">${esc(prompt)}</p>
        <div class="card-meta">${(inner.steps || []).slice(0, 2).map((s) => `<span>${esc(s)}</span>`).join("")}</div>
        <div class="d-foot">
          <button type="button" class="btn btn-soft btn-sm js-edit-draft">打开编辑</button>
          <button type="button" class="btn btn-text btn-sm js-del-draft">删除</button>
        </div>
      </article>`;
  }

  function openDraft(d) {
    const cfg = d.config || {};
    const inner = cfg.config || {};
    $("nameInput").value = cfg.name || "";
    $("toneSelect").value = inner.tone || "";
    $("openingInput").value = inner.opening || "";
    $("fallbackInput").value = inner.fallback || "";
    $("promptInput").value = (cfg.source && cfg.source.prompt) || d.prompt || "";
    state.selectedTemplate = (cfg.source && cfg.source.template_id) || null;
    state.skills = (inner.skills || []).slice();
    state.rules = (inner.constraints || []).slice();
    renderTemplatePicker();
    renderTags();
    state.agent = cfg;
    renderAgent(cfg);
    scrollToEl("#workshop");
    toast("已载入草稿，可以修改后重新生成");
  }

  async function deleteDraft(id, cardEl) {
    try {
      await api(`/drafts/${id}`, { method: "DELETE" });
      cardEl.remove();
      toast("已删除");
      if (!$("draftsWrap").querySelector(".draft-card")) loadDrafts();
    } catch (err) {
      toast("删除失败：" + err.message);
    }
  }

  // ------------------------------------------------------------ 事件绑定
  $("generateBtn").addEventListener("click", () => generate(false));
  $("saveBtn").addEventListener("click", saveDraft);
  $("fillBtn").addEventListener("click", () => {
    if (state.selectedTemplate) selectTemplate(state.selectedTemplate, true);
    else if (state.templates.length) selectTemplate(state.templates[0].id, true);
    else toast("模板还没加载好，请稍候");
  });
  $("resetBtn").addEventListener("click", () => {
    ["nameInput", "openingInput", "fallbackInput", "promptInput", "skillInput", "ruleInput"].forEach((id) => { $(id).value = ""; });
    $("toneSelect").value = "";
    state.skills = []; state.rules = []; state.agent = null; state.selectedTemplate = null;
    renderTags();
    renderTemplatePicker();
    $("agentResult").hidden = true;
    $("emptyState").hidden = false;
    stopApplicationAsk();
    if ($("aiReply")) { $("aiReply").textContent = ""; $("aiState").textContent = ""; }
    setMsg("", "");
  });
  $("copyPromptBtn").addEventListener("click", () => { if (state.agent) copyText(state.agent.system_prompt || "", $("copyPromptBtn"), "已复制 ✓"); });
  // 「与智能体对话」按钮：在新标签页打开对话
  document.addEventListener("click", (e) => {
    const link = e.target.closest("#openChatLinkBtn, .js-open-chat");
    if (!link) return;
    e.preventDefault();
    const prompt = $("promptInput").value.trim() || "";
    const payload = { prompt, template_id: state.selectedTemplate || null, name: $("nameInput").value.trim() || null };
    openChatTab(payload, state.agent);
  });
  $("copyAllBtn").addEventListener("click", () => { if (state.agent) copyText(JSON.stringify(state.agent, null, 2), $("copyAllBtn"), "已复制 ✓"); });

  $("draftsWrap").addEventListener("click", (e) => {
    const card = e.target.closest(".draft-card");
    if (!card) return;
    const id = card.dataset.id;
    if (e.target.closest(".js-edit-draft")) {
      api(`/drafts/${id}`).then((data) => { if (data.draft) openDraft(data.draft); }).catch((err) => toast("打开失败：" + err.message));
    } else if (e.target.closest(".js-del-draft")) {
      deleteDraft(id, card);
    }
  });

  // 普通导航链接：平滑滚动
  document.querySelectorAll('a[href^="#"]').forEach((a) => {
    a.addEventListener("click", (e) => {
      const href = a.getAttribute("href");
      if (href.length > 1 && document.querySelector(href)) { e.preventDefault(); scrollToEl(href); }
    });
  });

  $("globeBtn").addEventListener("click", () => scrollToEl("#workshop"));

  function mountAssistant() {
    if (window.__atomsAssistantMounted) return;
    if (!window.ADPChatUI) { setTimeout(mountAssistant, 50); return; }
    window.__atomsAssistantMounted = true;
    window.ADPChatUI.mount(null, { mode: "bubble" });
  }

  initNav();
  initStars();
  initDotGlobe();
  initHero();
  loadTemplates();
  loadDrafts();
  mountAssistant();
})();
