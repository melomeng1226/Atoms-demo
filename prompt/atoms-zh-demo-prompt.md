# Atoms.dev（中文站）站点分析与 Demo 提示词

> 参考站点：https://atoms.dev/zh
> 定位：AI 网站 / 应用 / 视频 / 3D 生成平台（vibe coding）营销首页
> 参考截图：首屏 Hero、`为什么大家信任 Atoms?` Bento 信任区

---

## 一、站点特征分析

### 1. 信息架构（自上而下）

| 区块 | 内容 |
|---|---|
| 顶部导航（白底固定） | Logo + 模板 / 产品 / 解决方案 / 提示词 / 资源 / 定价（带粉色 `40% 折扣` 角标）；右侧 `登录`（描边胶囊）+ `注册`（蓝色胶囊） |
| Hero 首屏 | 深红到黑渐变 + 星点背景；左右两侧 3D 透视倾斜的产品/网页/视频卡片；中央黑色胶囊 `最高优惠 40%`；大号白色圆角输入框（占位：`构建一个内部仪表板来管理我的业务数据...`）+ 左下 `+` + 右下蓝色 `开始 →`；底部用大弧线白色曲线切入 |
| 能力展示 | 大标题左对齐 `Atoms 能构建什么？`；下方 3 张等宽大圆角预览卡（品牌落地页 / 电商页 / 3D 场景） |
| 信任背书（Bento Grid） | 标题左 `为什么大家信任 Atoms?`，右侧蓝色胶囊 `探索Atoms`；网格卡片：点阵地球 `169+ 国家/地区`、视频课程卡（`正在创建课程 / 我如何用 Atoms AI 打造可变现的 app / 查看详情`）、`1M+ 社区构建者` + 头像堆叠、`16.8万 GitHub Star`、`Star History` 折线图、`约 30 篇论文` 列表（AOrchestra / MetaGPT / AFlow）、`Product Hunt #1` 渐变卡、右下角悬浮卡 `从模板开始 / 解锁 26 美元启动基金` |
| 内容橱窗（长页滚动） | 依次为 GPT6.3 Astra（游戏/3D）、热门短视频、HAPPYWAN、BUSINESS 模板专区、NANO BANANA 3、广告与营销、ClaudeFable 5.2、3D 渲染、应用即将推出、社区项目、ATOMS OFFICE STUDIO、数据分析；每个区块 = 小标签 + 大标题 + 一句话描述 + `探索/试用/创作同款` 按钮 + 横向卡片流 |
| 页脚 | 产品 / 资源 / 公司 / 社区 四列链接 + 标语 `把想法变成可销售的产品` + 语言切换；无 FAQ 区块 |

### 2. 视觉与设计语言

- **版式**：桌面端 12 列宽容器；头部与区块标题超大号粗体黑字（约 56–80px，紧凑行高、中文无衬线）；正文灰黑小字；大量留白。
- **卡片**：大圆角（20–32px），浅灰/浅蓝渐变填充，少数深色/彩色渐变卡点缀；Bento Grid 拼贴，卡片内数据特大号（`169+`、`1M+`、`16.8万`），数字用高亮蓝或斜体强调。
- **主色**：
  - Hero 背景：深红 `#6E0D12 → #1A0507` 渐变 + 零星星点
  - 主 CTA / 高亮蓝：`#2F5BFF` 附近，胶囊圆角，白字
  - 促销角标：粉紫渐变（`#FF4FA3 → #8B5CF6`）
  - 内容区底色：`#FFFFFF` / `#F5F7FB`；图表线：橙红 + 蓝
- **首屏特殊造型**：中央输入框为视觉焦点；倾斜卡片营造 3D 景深；底部白色大弧线（border-radius 50% 椭圆）切割红色背景。
- **图片策略**：大量项目截图/视频封面（真实位图），Demo 中可用渐变 + 纯 CSS/SVG 占位图、Unsplash 占位或 emoji/图标替代，避免依赖外链图片。
- **交互**：导航下拉菜单、输入框聚焦高亮、卡片 hover 轻微上浮/缩放、按钮 hover 变深、横向卡片流可拖拽/轮播、`开始` 点击可触发演示反馈（toast / 模拟生成中）。

### 3. 文案风格

- 标题用短问句：`Atoms 能构建什么？`、`为什么大家信任 Atoms？`
- 强证据数字：`169+`、`1M+`、`16.8 万`、`约 30 篇论文`、`#1`
- 一句话价值描述 + 统一蓝色胶囊 CTA（`探索Atoms`、`开始 →`、`在 Atoms 中试用`）
- 首屏占位文案即产品示例：`构建一个内部仪表板来管理我的业务数据...`

---

## 二、站点 Demo 提示词（可直接投喂给 AI 建站工具）

```text
请复刻 Atoms.dev 中文首页的风格，生成一个可直接运行的单文件 `index.html`（Tailwind CSS 通过 CDN 引入 + 原生 JS，不要构建步骤，不依赖外部图片；图片用 CSS 渐变 / 内联 SVG / 纯色块占位）。

【品牌设定】
- 品牌名：Atoms（可替换为任意自有品牌）
- 产品定位：AI 创作平台——输入一句话即可生成网站、应用、游戏、视频、幻灯片、3D 场景和数据分析项目。
- 语言：简体中文。

【整体风格】
- 现代科技感、卡片化、Bento Grid；大量留白。
- 字体：system-ui / "PingFang SC" / "Noto Sans SC" / sans-serif。
- 主色：蓝色 #2F5BFF（主 CTA 胶囊按钮）；促销角标粉紫渐变；内容区白底 #FFFFFF / 浅灰 #F5F7FB。
- 圆角：大卡片 24–32px，按钮全圆角胶囊，输入框 20px。
- 大标题超大号粗体（clamp(40px, 6vw, 76px)），行高紧凑；正文 14–16px 灰色 #4B5563。

【页面区块（按顺序）】

0) 登录门禁（与后端联调，优先）
- 页面加载时先展示居中的登录卡片（白色圆角卡片，含账号/密码输入框、登录按钮、错误提示），登录成功后进入首页；右上角提供「退出登录」返回登录卡片
- 默认演示账号：账号 `100000000`，密码 `melo_test.`（密码末尾带英文句点 `.`）；登录卡片底部显示浅色提示「演示账号：100000000 / melo_test.」，方便评审使用
- 点击登录：`POST ${API_BASE}/login`，body：`{"account":"...","password":"..."}`
  - 成功返回 `{code:0, data:{token, token_type:"Bearer", account, expires_at}}`，token 只保存在内存变量中（刷新页面需重新登录，不长期落盘）
  - 失败时在表单下方展示后端返回的 `message`
  - 后端不可达或 `API_BASE` 为空：本地校验同一默认账号密码，通过后进入页面并以「本地演示模式」运行（生成/对话走本地模拟）
- 后续所有 `/agents/*` 请求（generate、chat/stream、chat/cancel、sessions、agui）统一带请求头 `Authorization: Bearer ${token}`；收到 HTTP 401 时清除 token 并回到登录卡片

1) 顶部导航（白底，吸顶，带轻微底边线）
- 左侧：Logo（几何图标 + "Atoms"）
- 中间导航链接：模板、产品 ▾、解决方案 ▾、提示词 ▾、资源 ▾、定价（定价旁带粉紫渐变小角标 "40% 折扣"）
- 右侧：`登录`（白底描边胶囊）、`注册`（蓝底白字胶囊）
- "产品" 下方做 hover 下拉面板（能力：模型/工具/AI Agents；发布与连接：正在发布/集成/Atoms Router），鼠标移入展开、移出收起

2) Hero 首屏
- 背景：深红到黑渐变（#6E0D12 → #1A0507）+ 缓慢闪烁的星点（用 CSS 生成多个 radial-gradient 小点或 JS 随机生成 span）
- 左右两侧各放 2 张倾斜的浮层卡片（perspective + rotateY/rotateZ 约 ±8°），内容分别为：城市街景渐变占位卡、深色仪表板 UI 占位卡、页面排版占位卡、视频占位卡；带柔和阴影
- 中央：黑色/深色小胶囊 "最高优惠 40% ✦"
- 下方：大号白色圆角输入框（宽约 720px，min-height 150px）
  - 占位文案：`构建一个内部仪表板来管理我的业务数据...`
  - 左下角圆形 `+` 按钮（无实际功能或打开提示）
  - 右下角蓝色胶囊按钮 `开始 →`；点击后读取输入框内容：空输入聚焦输入框；非空时若配置了后端 `API_BASE` 则调用 `POST /agents/generate` 并打开智能体对话抽屉（见第 7 条），否则弹出模拟生成中的 toast/进度条（2 秒后显示 "已为你生成站点预览（Demo）"）
- 底部：用白色大椭圆弧线（border-radius: 50% / 100px，或 SVG path）切出白色内容区上沿

3) 能力展示区（白底）
- 左对齐大标题：`Atoms 能构建什么？`，副文案：`从网站、应用、游戏到视频与 3D，一切皆可用一句话生成。`
- 3 张等宽大圆角预览卡（hover 轻微上浮）：
  - 卡 1：品牌落地页占位卡（渐变色块 + 标题 "The Future of Effortless Growth" + "Starters" 小导航）
  - 卡 2：电商页占位卡（"FAIRE" 标题 + 网格占位商品块）
  - 卡 3：3D 场景/游戏占位卡（日落渐变 + 几何剪影）
  - 每张卡右下/底部带小按钮 "创作同款"

4) 信任背书区（浅灰底 #F5F7FB，Bento Grid）
- 头部：左侧大标题 `为什么大家信任 Atoms?`，右侧蓝色胶囊按钮 `探索Atoms`
- 桌面端 4 列网格（移动端单列堆叠），卡片圆角 28px，间距 16px：
  - A 卡（占 1 列 × 2 行，浅蓝渐变）：用 SVG 点阵绘制的世界地图/地球（可简化成 200 个圆点组成的球形点阵），底部文字 `全球触达` / 超大蓝字 `169+` / `使用 Atoms 的国家和地区` / 右下角白色胶囊 `探索Atoms`
  - B 卡右上（竖向）：视频封面占位（人物渐变剪影）+ 底部覆盖文字 `正在创建课程`、`我如何用 Atoms AI 打造可变现的 app`、`查看详情 ›`
  - B 卡右下（浅灰底）：GitHub 图标 + 超大数字 `16.8万` + `GitHub Star` + 小字 `我们团队开源项目累计获得的 GitHub Star`
  - C 卡右上（灰底）：超大斜体 `1M+` + `我们社区中的构建者` / `用 Atoms 让创意落地` + 一排 5 个圆形头像占位 + `...` 圆形
  - C 卡右下（白底）：标题 `Star History`，手写/内联 SVG 折线图（橙红线 + 蓝线，纵轴 0–60K，横轴 2024–2025，带图例）
  - D 卡右上：标题 `约 30 篇论文` + 4 条白色胶囊列表（每行左侧小图标 + 文字）：
    - `AOrchestra  arXiv 2026`
    - `MetaGPT  ICLR 2024 口头报告`
    - `AFlow  ICLR 2025 口头报告`
    - `基础智能体的进展与挑战  arXiv 2025`
  - D 卡右下（蓝→橙粉渐变）：Product Hunt 圆形 P 图标 + 超大 `#1`
  - 右下角悬浮小卡（固定/绝对定位）：左侧缩略图占位 + `从模板开始` / `开始构建，解锁你的 26 美元启动基金`

5) 产品能力橱窗（可选简化版，白底）
- 3 个横向区块，每个：小号全大写标签（如 `GPT6.3 ASTRA` / `HAPPYWAN` / `BUSINESS 专区`）+ 大标题 + 一句话描述 + 蓝色按钮（`在 Atoms 中试用` / `探索用例`）
- 下方一行横向可滚动卡片（4–6 张，圆角 20px，渐变/深色占位 + 项目名 + 按钮 `创作同款`）

6) 页脚（浅灰或白底）
- 四列链接：产品（定价、AI Agents、模型、帮助中心）/ 资源（模板、发现、用例、博客、GitHub）/ 公司（关于我们、加入我们、隐私政策、服务条款）/ 社区（探索者计划、X、LinkedIn、Discord）
- 底部居中或左侧标语：`把想法变成可销售的产品`，右侧语言选择 `简体中文`

7) 智能体对话抽屉（与后端联调，支持 HTTP + SSE 与 WebSocket 两种工作流）
- 常量：`const API_BASE = "http://127.0.0.1:8080"`；`const WS_BASE = API_BASE.replace(/^http/, "ws")`；置空或请求失败时自动退化回本地模拟 toast，保证单文件可离线演示
- 点击 Hero 的 `开始 →` 且输入非空：
  - `POST ${API_BASE}/agents/generate`，请求头带 `Authorization: Bearer ${token}`，body：`{"prompt": 输入内容}`
  - 返回 `{code:0, data:{agent_id, config}}` 后，从右下角滑出圆角对话抽屉（宽约 400px，移动端全屏）：
    - 顶部：config.name / config.role + 在线状态点 + 传输方式切换（`SSE` / `WebSocket` 分段按钮，默认 SSE）+ 关闭按钮
    - 初始展示 config.greeting 作为助手开场消息
    - 可折叠「配置摘要」：role、flow 步骤、tools 名称列表
- 两种工作流共享同一套 agent_id / session_id 与消息渲染逻辑，服务端事件语义一致：

  A. SSE 工作流（默认）：
  - 发送消息：`fetch POST ${API_BASE}/agents/${agent_id}/chat/stream`，请求头带 `Authorization: Bearer ${token}`，body：`{"session_id": 当前会话ID或省略, "content": 消息}`
  - 读取 `ReadableStream`，按 `\n\n` 切分事件块，解析 `data: ` 行，按 `type` 处理：
    - `run_started`：记录 `session_id` / `run_id`
    - `delta`：追加到当前助手气泡文本，自动滚动到底部
    - `tool_call`：在消息流插入「工具调用中：name(args)」小卡片
    - `tool_result`：将卡片更新为「工具结果：result」
    - `state_snapshot`：静默保存
    - `run_finished`：结束 loading；`status=cancelled` 时标记「已取消」，可选展示 usage
    - `error`：在气泡中展示错误消息
  - 取消：`POST ${API_BASE}/agents/${agent_id}/chat/cancel`（带 `Authorization: Bearer ${token}`），body：`{"session_id", "run_id"}`，或直接中断 fetch
  - 恢复历史：`GET ${API_BASE}/agents/${agent_id}/sessions/${session_id}`（带 `Authorization: Bearer ${token}`），按 seq 排序去重

  B. WebSocket 工作流（可选切换）：
  - 建立连接：`new WebSocket(\`${WS_BASE}/agents/${agent_id}/ws?session_id=${session_id || ""}&token=${encodeURIComponent(token)}\`)`（浏览器 WS 无法自定义请求头，token 通过 query 传递）
  - 发送消息：`ws.send(JSON.stringify({type:"user_message", session_id, content, run_id?}))`
  - 服务端帧处理：
    - `session_resumed`：断线重连时回放历史消息（带 seq，按 seq 去重合并）
    - `session_new`：新会话占位
    - `run_started`：记录 `run_id` / `session_id`，开始 loading
    - `delta`：`text` 追加到当前助手气泡
    - `tool_call` / `tool_result`：工具卡片（字段同 SSE）
    - `state_snapshot`：静默保存
    - `run_finished`：结束 loading，`status` 为 `success` / `cancelled`，`usage` 可选展示
    - `error`：展示 `code`/`message`（如已有进行中对话返回 `run_in_progress`）
    - `pong`：忽略
  - 取消：生成中点击取消发送 `{"type":"cancel"}`（或调用 HTTP 取消接口）
  - 保活：每 30 秒发送 `{"type":"ping"}`（可选）
  - 断线重连：使用同一 `session_id` 重新建连并携带 token，收到 `session_resumed` 后恢复历史与状态，可继续发送消息
  - 关闭抽屉/退出登录时关闭 WebSocket 连接

- 传输方式切换时保持同一 `session_id`，一种方式产生的会话可在另一种方式中继续对话
- 生成中：助手气泡显示打字光标，发送按钮变为「取消」
- 网络错误/后端未启动：捕获异常并降级为本地模拟回复，不阻断页面演示

【交互与响应式】
- 登录门禁（默认账号 `100000000` / 密码 `melo_test.`，成功后携带 Bearer token 调用后端；WebSocket 建连使用 `?token=`；401 时回到登录卡片）、SSE / WebSocket 传输方式切换、导航下拉、输入框 `开始` 按钮反馈（优先走后端生成接口，失败降级为 toast + 模拟进度）、对话抽屉滑入/收起、卡片 hover 上浮 4px + 阴影加深、按钮 hover 变深
- 首屏星点缓慢闪烁，浮层卡片 hover 轻微回正
- 响应式：>=1024px 按上述多列；768–1023px 两列；<768px 单列、导航折叠为汉堡菜单（点击展开抽屉）、Hero 倾斜卡片隐藏或只保留 1 张在背景
- 所有内容用中文，数字与文案保持与上面一致
- 代码要求：单个 index.html、语义化标签、无 console 报错、可在浏览器直接打开
```

---

## 三、使用建议

- 想快速验证：直接使用上面提示词，要求输出单文件 `index.html`，浏览器打开即可。
- 若需要更强还原度，可追加："Hero 的首屏截图请以参考图为准，重点是深红背景 + 3D 倾斜卡片 + 白色大圆角输入框 + 底部白色弧线；信任区以 Bento Grid 卡片布局为准。"
- 与后端联调：启动 `Atoms-demo/server`（默认 `http://127.0.0.1:8080`），将生成页面中的 `API_BASE` 指向该地址；登录使用默认演示账号 `100000000` / `melo_test.`（详见 `Atoms-demo/server/doc/账号.md`），即可走 `/login → /agents/generate → SSE (/agents/:id/chat/stream) 或 WebSocket (/agents/:id/ws)` 真实链路，两种工作流共用会话可随时切换；后端未启动时页面自动退化为本地演示模式。
- 真实项目中把占位图替换为项目截图/视频封面，把输入框接真实生成接口即可。
