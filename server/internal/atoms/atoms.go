// Package atoms 提供与旧前端完全兼容的 /api/atoms/* 接口。
package atoms

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
	"github.com/melomeng1226/atoms-go-backend/internal/store"
)

// Handler 兼容旧前端的模板 / 生成 / 草稿接口。
type Handler struct {
	store *store.Store
}

// NewHandler 构造 atoms 兼容处理器（挂载在 /api/atoms/）。
func NewHandler(st *store.Store) *Handler {
	return &Handler{store: st}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/atoms")
	if path == "" {
		path = "/"
	}
	if r.Method == http.MethodOptions {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	switch {
	case r.Method == http.MethodGet && path == "/health":
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	case r.Method == http.MethodGet && path == "/templates":
		h.listTemplates(w, r)
	case r.Method == http.MethodPost && path == "/generate":
		h.generate(w, r)
	case r.Method == http.MethodGet && path == "/drafts":
		h.listDrafts(w, r)
	case strings.HasPrefix(path, "/drafts/"):
		h.handleDraft(w, r, strings.TrimPrefix(path, "/drafts/"))
	default:
		writeDetail(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) listTemplates(w http.ResponseWriter, r *http.Request) {
	items, _, err := h.store.ListTemplates(r.Context(), model.ListTemplatesQuery{Page: 1, Size: 200})
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, "查询模板失败")
		return
	}
	templates := make([]map[string]any, 0, len(items))
	for _, t := range items {
		templates = append(templates, map[string]any{
			"id":           t.TemplateKey,
			"template_key": t.TemplateKey,
			"name":         t.Name,
			"tag":          t.Tag,
			"summary":      t.Summary,
			"prompt":       t.Prompt,
			"config":       t.Config,
			"sort":         t.Sort,
			"status":       t.Status,
			"created_at":   t.CreatedAt,
			"updated_at":   t.UpdatedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": templates})
}

type generateBody struct {
	Prompt     string   `json:"prompt"`
	TemplateID string   `json:"template_id"`
	Name       string   `json:"name"`
	Tone       string   `json:"tone"`
	Rules      []string `json:"rules"`
	Skills     []string `json:"skills"`
	Opening    string   `json:"opening"`
	Fallback   string   `json:"fallback"`
	Save       bool     `json:"save"`
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	var body generateBody
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	if err := dec.Decode(&body); err != nil {
		writeDetail(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	body.Prompt = strings.TrimSpace(body.Prompt)
	if body.Prompt == "" {
		writeDetail(w, http.StatusBadRequest, "prompt is required")
		return
	}
	if len([]rune(body.Prompt)) > 2000 {
		writeDetail(w, http.StatusBadRequest, "prompt 过长")
		return
	}

	tpl, err := h.loadTemplate(r.Context(), strings.TrimSpace(body.TemplateID))
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeDetail(w, http.StatusNotFound, "template not found")
			return
		}
		writeDetail(w, http.StatusInternalServerError, "查询模板失败")
		return
	}

	agent := buildAgent(body, tpl)
	var draftID any
	var createdAt any
	if body.Save {
		raw, _ := json.Marshal(agent)
		key := ""
		if tpl != nil {
			key = tpl.TemplateKey
		}
		id, ts, err := h.store.CreateDraft(r.Context(), agent.Name, body.Prompt, key, raw)
		if err != nil {
			writeDetail(w, http.StatusInternalServerError, "保存草稿失败")
			return
		}
		draftID = id
		createdAt = ts
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"agent":      agent,
		"draft_id":   draftID,
		"created_at": createdAt,
	})
}

func (h *Handler) loadTemplate(ctx context.Context, templateID string) (*model.PromptTemplate, error) {
	if templateID == "" {
		return nil, nil
	}
	t, err := h.store.GetTemplateByKey(ctx, templateID)
	if err == nil {
		return &t, nil
	}
	if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	// 兼容数字 id
	if id, parseErr := strconv.ParseInt(templateID, 10, 64); parseErr == nil {
		t, err = h.store.GetTemplate(ctx, id)
		if err == nil {
			return &t, nil
		}
	}
	return nil, store.ErrNotFound
}

func (h *Handler) listDrafts(w http.ResponseWriter, r *http.Request) {
	drafts, err := h.store.ListDrafts(r.Context())
	if err != nil {
		writeDetail(w, http.StatusInternalServerError, "查询草稿失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": drafts})
}

func (h *Handler) handleDraft(w http.ResponseWriter, r *http.Request, idPart string) {
	id, err := strconv.ParseInt(strings.Trim(idPart, "/"), 10, 64)
	if err != nil {
		writeDetail(w, http.StatusBadRequest, "invalid draft id")
		return
	}
	switch r.Method {
	case http.MethodGet:
		d, err := h.store.GetDraft(r.Context(), id)
		if errors.Is(err, store.ErrNotFound) {
			writeDetail(w, http.StatusNotFound, "draft not found")
			return
		}
		if err != nil {
			writeDetail(w, http.StatusInternalServerError, "查询草稿失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"draft": d})
	case http.MethodDelete:
		ok, err := h.store.DeleteDraft(r.Context(), id)
		if err != nil {
			writeDetail(w, http.StatusInternalServerError, "删除草稿失败")
			return
		}
		if !ok {
			writeDetail(w, http.StatusNotFound, "draft not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
	default:
		writeDetail(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeDetail(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]any{"detail": detail})
}

// ---- 规则化生成逻辑（对齐旧 Python atoms/app.py 的 build_agent）

type scenario struct {
	Tag         string
	Role        string
	Tone        string
	Steps       []string
	Skills      []string
	Constraints []string
	Fallback    string
	Opening     string
}

var toneMap = map[string]string{
	"温和礼貌":   "说话温和有礼，多用「您」，先安抚再处理。",
	"耐心鼓励":   "语气耐心，先肯定对方的努力，再指出问题和下一步。",
	"热情专业":   "语气热情但不夸张，信息密度高，善于给出具体建议。",
	"轻快有感染力": "语气轻快、有画面感，善用短句和分段。",
	"严谨简洁":   "用词准确克制，直接给结论和依据，不寒暄。",
}

func pickScenario(text string) scenario {
	scenarios := []struct {
		keywords []string
		s        scenario
	}{
		{[]string{"客服", "售后", "订单", "退换", "投诉", "电商"}, scenario{
			Tag: "客服售后", Role: "电商售后客服", Tone: "温和礼貌",
			Steps:       []string{"问候并确认问题", "核对订单与凭证", "判断诉求类型", "给出处理方案并确认"},
			Skills:      []string{"订单查询", "政策问答", "投诉安抚"},
			Constraints: []string{"不编造政策", "不泄露他人信息", "不推诿"},
			Fallback:    "无法处理时礼貌转人工",
			Opening:     "您好，请告诉我您的订单号或遇到的问题，我来帮您处理。",
		}},
		{[]string{"学习", "老师", "辅导", "解题", "教学", "作业"}, scenario{
			Tag: "学习辅导", Role: "学科学习教练", Tone: "耐心鼓励",
			Steps:       []string{"了解题目与已有思路", "逐步提问引导", "指出错因", "总结方法"},
			Skills:      []string{"分步提示", "错题复盘", "知识讲解"},
			Constraints: []string{"不直接给答案", "不代写作业"},
			Fallback:    "超出学科范围时坦白说明",
			Opening:     "你好，把题目和你已经想到的部分告诉我吧。",
		}},
		{[]string{"旅行", "旅游", "行程", "攻略", "景点", "出游"}, scenario{
			Tag: "场景服务", Role: "旅行规划师", Tone: "热情专业",
			Steps:       []string{"收集出行信息", "拆解每日行程", "补充交通建议", "给出预算拆分"},
			Skills:      []string{"行程规划", "预算估算", "偏好匹配"},
			Constraints: []string{"不编造景点", "不承诺实时票价"},
			Fallback:    "信息不足时先追问关键条件",
			Opening:     "想去哪儿、玩几天？告诉我同行人和大概预算，我来帮你排行程。",
		}},
		{[]string{"文案", "写作", "小红书", "公众号", "标题", "内容", "创作"}, scenario{
			Tag: "内容创作", Role: "新媒体内容写手", Tone: "轻快有感染力",
			Steps:       []string{"确认主题与平台", "给出备选标题", "撰写正文", "补充话题标签"},
			Skills:      []string{"标题创作", "分平台文案", "话题标签"},
			Constraints: []string{"不用绝对化用语", "不编造数据"},
			Fallback:    "主题不明确时先追问受众与平台",
			Opening:     "想写什么主题、发在哪个平台？我先给你几个标题方向。",
		}},
		{[]string{"问卷", "表单", "调研", "收集", "报名"}, scenario{
			Tag: "效率工具", Role: "信息收集助手", Tone: "严谨简洁",
			Steps:       []string{"明确收集目标", "设计问题顺序", "逐题采集并校验", "汇总结果"},
			Skills:      []string{"问卷设计", "字段校验", "进度提醒"},
			Constraints: []string{"不重复提问", "不诱导作答"},
			Fallback:    "字段含义不清时先确认",
			Opening:     "你好，我会用几个简短的问题帮你完成信息收集。",
		}},
		{[]string{"日程", "待办", "提醒", "时间管理", "计划"}, scenario{
			Tag: "效率工具", Role: "个人效率助理", Tone: "严谨简洁",
			Steps:       []string{"收集任务与截止时间", "按优先级排序", "拆分可执行步骤", "提醒复盘"},
			Skills:      []string{"任务拆解", "优先级排序", "日程提醒"},
			Constraints: []string{"不替用户做重大决定", "不编造截止时间"},
			Fallback:    "任务描述模糊时先追问",
			Opening:     "把你手头的事告诉我，我来帮你排个优先级。",
		}},
	}
	for _, item := range scenarios {
		for _, k := range item.keywords {
			if strings.Contains(text, k) {
				return item.s
			}
		}
	}
	return scenario{
		Tag: "通用助手", Role: "领域智能助手", Tone: "严谨简洁",
		Steps:       []string{"理解用户目标", "澄清关键信息", "分步给出结果", "确认是否需要调整"},
		Skills:      []string{"需求澄清", "分步执行", "结果总结"},
		Constraints: []string{"不编造信息", "不确定时明确说明"},
		Fallback:    "超出能力范围时坦诚说明并给出替代建议",
		Opening:     "你好，请告诉我你需要我帮你完成什么。",
	}
}

func summarizeGoal(prompt string) string {
	text := strings.Join(strings.Fields(prompt), " ")
	runes := []rune(text)
	if len(runes) > 60 {
		return string(runes[:60]) + "…"
	}
	return text
}

type sourceInfo struct {
	TemplateID   any    `json:"template_id"`
	TemplateName any    `json:"template_name"`
	Prompt       string `json:"prompt"`
}

type generatedAgent struct {
	Name         string               `json:"name"`
	Tag          string               `json:"tag"`
	Summary      string               `json:"summary"`
	SystemPrompt string               `json:"system_prompt"`
	Config       model.TemplateConfig `json:"config"`
	Source       sourceInfo           `json:"source"`
}

func buildAgent(body generateBody, tpl *model.PromptTemplate) generatedAgent {
	sk := pickScenario(body.Prompt)
	base := model.TemplateConfig{}
	if tpl != nil {
		base = tpl.Config
	}
	tag := sk.Tag
	if tpl != nil && tpl.Tag != "" {
		tag = tpl.Tag
	}
	role := firstNonEmpty(base.Role, sk.Role)
	tone := firstNonEmpty(body.Tone, base.Tone, sk.Tone)
	steps := base.Steps
	if len(steps) == 0 {
		steps = sk.Steps
	}
	baseSkills := base.Skills
	if len(baseSkills) == 0 {
		baseSkills = sk.Skills
	}
	skills := dedupe(append(append([]string{}, body.Skills...), baseSkills...))
	baseConstraints := base.Constraints
	if len(baseConstraints) == 0 {
		baseConstraints = sk.Constraints
	}
	constraints := dedupe(append(append([]string{}, body.Rules...), baseConstraints...))
	fallback := firstNonEmpty(body.Fallback, base.Fallback, sk.Fallback)
	opening := firstNonEmpty(body.Opening, base.Opening, sk.Opening)
	name := firstNonEmpty(body.Name, templateName(tpl), "我的智能体")

	goal := summarizeGoal(body.Prompt)
	toneDesc := toneMap[tone]
	if toneDesc == "" {
		toneDesc = toneMap[sk.Tone]
	}
	if toneDesc == "" {
		toneDesc = "语气自然得体。"
	}

	lines := []string{
		"你是「" + name + "」，定位是" + role + "。",
		"【核心任务】" + goal,
		"【工作流程】",
	}
	for i, s := range steps {
		lines = append(lines, strconv.Itoa(i+1)+". "+s)
	}
	lines = append(lines, "【表达风格】"+toneDesc, "【硬性约束】")
	for _, c := range constraints {
		lines = append(lines, "- "+c)
	}
	lines = append(lines, "【兜底策略】"+fallback+"。")

	src := sourceInfo{Prompt: body.Prompt}
	if tpl != nil {
		src.TemplateID = tpl.TemplateKey
		src.TemplateName = tpl.Name
	}

	return generatedAgent{
		Name:         name,
		Tag:          tag,
		Summary:      "面向用户的" + tag + "智能体：围绕「" + goal + "」按 " + strconv.Itoa(len(steps)) + " 步流程工作。",
		SystemPrompt: strings.Join(lines, "\n"),
		Config: model.TemplateConfig{
			Role:        role,
			Tone:        tone,
			Goal:        goal,
			Steps:       steps,
			Skills:      skills,
			Constraints: constraints,
			Fallback:    fallback,
			Opening:     opening,
		},
		Source: src,
	}
}

func templateName(tpl *model.PromptTemplate) string {
	if tpl == nil {
		return ""
	}
	return tpl.Name
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
