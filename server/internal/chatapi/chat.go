// Package chatapi 提供与旧前端完全兼容的 /api/chat/* 接口（HTTP SSE）。
package chatapi

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/melomeng1226/atoms-go-backend/internal/adp"
	"github.com/melomeng1226/atoms-go-backend/internal/model"
	"github.com/melomeng1226/atoms-go-backend/internal/store"
)

// Handler 兼容旧前端的对话相关接口（挂载在 /api/chat/，同时兼容 /api/chat/agent/*）。
type Handler struct {
	store *store.Store
	adp   *adp.Client
}

// NewHandler 构造 chat 兼容处理器。
func NewHandler(st *store.Store, adpClient *adp.Client) *Handler {
	return &Handler{store: st, adp: adpClient}
}

var (
	errStopStream = errors.New("stop stream")
	visitorRe     = regexp.MustCompile(`^[0-9a-fA-F-]{32,36}$`)
)

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setCORS(w, r)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	p := strings.TrimPrefix(r.URL.Path, "/api/chat")
	if p == "" {
		p = "/"
	}
	if p == "/agent" {
		p = "/"
	} else if strings.HasPrefix(p, "/agent/") {
		p = strings.TrimPrefix(p, "/agent")
	}
	// 兼容网关把 /api/chat/chat 映射到 /chat/chat 的行为
	if p == "/chat/chat" {
		p = "/chat"
	}

	switch {
	case r.Method == http.MethodGet && p == "/health":
		h.health(w, r)
	case r.Method == http.MethodGet && p == "/config":
		h.config(w, r)
	case r.Method == http.MethodGet && p == "/suggestions":
		writeJSON(w, http.StatusOK, map[string]any{"Response": map[string]any{"GroupList": []any{}}})
	case r.Method == http.MethodPost && p == "/chat":
		h.chat(w, r)
	case r.Method == http.MethodPost && p == "/ws/token":
		writeDetail(w, http.StatusConflict, "当前为 HTTP SSE 模式，请使用 /chat")
	case r.Method == http.MethodGet && p == "/conversations":
		h.listConversations(w, r)
	case strings.HasPrefix(p, "/conversations/"):
		h.handleConversationPath(w, r, strings.TrimPrefix(p, "/conversations/"))
	case r.Method == http.MethodPost && p == "/upload":
		writeDetail(w, http.StatusNotImplemented, "文件上传暂未配置，请先使用文本对话")
	case r.Method == http.MethodGet && p == "/file":
		writeDetail(w, http.StatusNotImplemented, "文件预览暂未配置")
	default:
		writeDetail(w, http.StatusNotFound, "not found")
	}
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if h.adp == nil || strings.TrimSpace(h.adp.AppKey) == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status":  "misconfigured",
			"message": "ADP_APP_KEY 未配置",
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "transport": "sse"})
}

func (h *Handler) config(w http.ResponseWriter, r *http.Request) {
	questions := make([]string, 0)
	for _, q := range strings.Split(os.Getenv("APP_QUESTIONS"), "|") {
		if q = strings.TrimSpace(q); q != "" {
			questions = append(questions, q)
		}
		if len(questions) >= 6 {
			break
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":       envOr("APP_NAME", "AI 助手"),
		"avatar":     envOr("APP_AVATAR", ""),
		"greeting":   envOr("APP_GREETING", "你好，有什么可以帮你？"),
		"questions":  questions,
		"transport":  "sse",
		"history":    "site",
		"maxSeconds": maxChatSeconds(),
	})
}

func (h *Handler) listConversations(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerOf(r, w)
	if !ok {
		return
	}
	convs, err := h.store.ListConversations(r.Context(), owner)
	if err != nil {
		writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
		return
	}
	views := make([]model.ConversationView, 0, len(convs))
	for _, c := range convs {
		views = append(views, toConversationView(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": views})
}

func (h *Handler) handleConversationPath(w http.ResponseWriter, r *http.Request, rest string) {
	owner, ok := ownerOf(r, w)
	if !ok {
		return
	}
	rest = strings.Trim(rest, "/")
	if rest == "" {
		writeDetail(w, http.StatusNotFound, "not found")
		return
	}

	if strings.HasSuffix(rest, "/records") {
		if r.Method != http.MethodGet {
			writeDetail(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		convID := strings.TrimSuffix(rest, "/records")
		if !h.checkOwnConversation(w, r, convID, owner) {
			return
		}
		records, err := h.store.ListChatRecords(r.Context(), convID)
		if err != nil {
			writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
			return
		}
		if records == nil {
			records = []json.RawMessage{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"records": records})
		return
	}

	if strings.Contains(rest, "/") {
		writeDetail(w, http.StatusNotFound, "not found")
		return
	}
	if r.Method != http.MethodDelete {
		writeDetail(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !h.checkOwnConversation(w, r, rest, owner) {
		return
	}
	if err := h.store.DeleteConversation(r.Context(), rest); err != nil {
		writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handler) checkOwnConversation(w http.ResponseWriter, r *http.Request, convID, owner string) bool {
	conv, err := h.store.GetConversation(r.Context(), convID)
	if errors.Is(err, store.ErrNotFound) {
		writeDetail(w, http.StatusNotFound, "会话不存在")
		return false
	}
	if err != nil {
		writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
		return false
	}
	if conv.Owner != owner {
		writeDetail(w, http.StatusNotFound, "会话不存在")
		return false
	}
	return true
}

// ---- 对话

type chatBody struct {
	ConversationID string            `json:"ConversationId"`
	Contents       []adp.ChatContent `json:"Contents"`
	AgentName      string            `json:"agentName"`
	SystemPrompt   string            `json:"systemPrompt"`
	Opening        string            `json:"opening"`
}

type agentContext struct {
	AgentName    string `json:"agentName"`
	SystemPrompt string `json:"systemPrompt"`
	Opening      string `json:"opening"`
}

func (a agentContext) prompt() string {
	if strings.TrimSpace(a.AgentName) == "" && strings.TrimSpace(a.SystemPrompt) == "" && strings.TrimSpace(a.Opening) == "" {
		return ""
	}
	name := strings.TrimSpace(a.AgentName)
	if name == "" {
		name = "自定义智能体"
	}
	lines := []string{"【当前对话使用的智能体】名称：" + name}
	if cfg := strings.TrimSpace(a.SystemPrompt); cfg != "" {
		lines = append(lines, "【智能体配置/系统提示词】\n"+truncateRunes(cfg, 8000))
	}
	if opening := strings.TrimSpace(a.Opening); opening != "" {
		lines = append(lines, "【智能体开场白】"+opening)
	}
	return strings.Join(lines, "\n")
}

func (h *Handler) chat(w http.ResponseWriter, r *http.Request) {
	owner, ok := ownerOf(r, w)
	if !ok {
		return
	}
	if h.adp == nil || strings.TrimSpace(h.adp.AppKey) == "" {
		writeDetail(w, http.StatusServiceUnavailable, "ADP_APP_KEY 未配置")
		return
	}
	var body chatBody
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<20))
	if err := dec.Decode(&body); err != nil {
		writeDetail(w, http.StatusBadRequest, "请求体格式错误")
		return
	}
	contents := cleanContents(body.Contents)
	if len(contents) == 0 {
		writeDetail(w, http.StatusBadRequest, "消息内容为空")
		return
	}

	reqCtx := agentContext{
		AgentName:    strings.TrimSpace(body.AgentName),
		SystemPrompt: strings.TrimSpace(body.SystemPrompt),
		Opening:      strings.TrimSpace(body.Opening),
	}

	convID := strings.TrimSpace(body.ConversationID)
	isNew := convID == ""
	var conv model.Conversation
	if isNew {
		convID = newUUID()
		title := makeTitle(contents)
		if reqCtx.AgentName != "" {
			title = truncateRunes(reqCtx.AgentName, 40)
		}
		ctxRaw, _ := json.Marshal(reqCtx)
		c, err := h.store.CreateConversation(r.Context(), convID, owner, title, ctxRaw)
		if err != nil {
			writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
			return
		}
		conv = c
	} else {
		c, err := h.store.GetConversation(r.Context(), convID)
		if errors.Is(err, store.ErrNotFound) || (err == nil && c.Owner != owner) {
			writeDetail(w, http.StatusNotFound, "会话不存在")
			return
		}
		if err != nil {
			writeDetail(w, http.StatusServiceUnavailable, "数据库暂时不可用")
			return
		}
		conv = c
		stored := decodeAgentContext(c.ContextData)
		if reqCtx.AgentName != "" {
			stored.AgentName = reqCtx.AgentName
		}
		if reqCtx.SystemPrompt != "" {
			stored.SystemPrompt = reqCtx.SystemPrompt
		}
		if reqCtx.Opening != "" {
			stored.Opening = reqCtx.Opening
		}
		reqCtx = stored
	}

	// 每轮都把智能体 prompt 上下文与用户输入统一后提交给 ADP
	if ctxText := reqCtx.prompt(); ctxText != "" {
		contents = applyAgentContext(contents, ctxText)
	}
	if !isNew {
		if ctxRaw, err := json.Marshal(reqCtx); err == nil {
			_ = h.store.TouchConversation(context.Background(), convID, ctxRaw)
		}
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)

	if isNew {
		writeSSE(w, flusher, map[string]any{
			"Type":         "adp.conversation",
			"Conversation": toConversationView(conv),
		})
	}

	maxSeconds := maxChatSeconds()
	runCtx, cancel := context.WithTimeout(r.Context(), time.Duration(maxSeconds)*time.Second)
	defer cancel()

	startedMs := time.Now().UnixMilli()
	var userRec, botRec map[string]any
	status := ""

	adpReq := adp.ChatRequest{
		ConversationID: convID,
		UserID:         owner,
		VisitorID:      owner,
		Contents:       contents,
		Incremental:    true,
		Stream:         "enable",
	}
	err := h.adp.ChatSSE(runCtx, adpReq, func(ev map[string]any) error {
		t, _ := ev["Type"].(string)
		switch t {
		case "request_ack":
			userRec = applyEvent(ev, userRec)
		case "error":
			status = "failed"
		default:
			botRec = applyEvent(ev, botRec)
		}
		writeSSE(w, flusher, ev)
		if t == "response.completed" {
			return errStopStream
		}
		return nil
	})
	if errors.Is(err, errStopStream) {
		err = nil
	}
	if err != nil {
		switch {
		case runCtx.Err() == context.DeadlineExceeded && r.Context().Err() == nil:
			status = "stop"
			writeSSE(w, flusher, map[string]any{
				"Type": "error",
				"Error": map[string]any{
					"Code":    "ReplyTimeLimit",
					"Message": fmt.Sprintf("回复超过 %d 秒时长上限，已截断", maxSeconds),
				},
			})
		case r.Context().Err() != nil:
			status = "stop"
		default:
			status = "failed"
			writeSSE(w, flusher, map[string]any{
				"Type":  "error",
				"Error": map[string]any{"Code": 502, "Message": "对话服务连接中断，请重试"},
			})
		}
	}

	// 保存本轮问答到历史（即使客户端断开也尽量保存）
	saveCtx, saveCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer saveCancel()
	if userRec == nil {
		userRec = fallbackUserRecord(convID, contents)
	}
	h.saveTurn(saveCtx, convID, owner, userRec, botRec, status, startedMs)
}

func (h *Handler) saveTurn(ctx context.Context, convID, owner string, user, bot map[string]any, status string, startedMs int64) {
	records := make([]model.ChatRecord, 0, 2)
	appendRec := func(rec map[string]any) {
		if rec == nil {
			return
		}
		raw, err := json.Marshal(rec)
		if err != nil {
			return
		}
		role, _ := rec["Role"].(string)
		records = append(records, model.ChatRecord{ConversationID: convID, Owner: owner, Role: role, Data: raw})
	}
	appendRec(finalize(user, "", startedMs))
	appendRec(finalize(bot, status, startedMs))
	if len(records) > 0 {
		_ = h.store.AddChatRecords(ctx, convID, owner, records)
	}
	_ = h.store.TouchConversation(ctx, convID, nil)
}

func fallbackUserRecord(convID string, contents []adp.ChatContent) map[string]any {
	return map[string]any{
		"Role":           "user",
		"RecordId":       "local-" + randomHex(16),
		"ConversationId": convID,
		"Status":         "success",
		"StatusDesc":     "",
		"Messages": []any{
			map[string]any{
				"Type":       "question",
				"MessageId":  "q-" + randomHex(16),
				"Name":       "question",
				"Title":      "",
				"Status":     "success",
				"StatusDesc": "",
				"Contents":   contents,
			},
		},
	}
}

func applyAgentContext(contents []adp.ChatContent, ctxText string) []adp.ChatContent {
	if ctxText == "" || len(contents) == 0 {
		return contents
	}
	if strVal(contents[0], "Type") == "text" {
		contents[0]["Text"] = ctxText + "\n\n【用户消息】\n" + strVal(contents[0], "Text")
		return contents
	}
	return append([]adp.ChatContent{adp.TextChatContent(ctxText)}, contents...)
}

func cleanContents(raw []adp.ChatContent) []adp.ChatContent {
	out := make([]adp.ChatContent, 0, len(raw))
	for _, c := range raw {
		if c == nil {
			continue
		}
		switch strVal(c, "Type") {
		case "text":
			if text, ok := c["Text"].(string); ok {
				out = append(out, adp.TextChatContent(truncateRunes(text, 20000)))
			}
		case "file":
			f, _ := c["File"].(map[string]any)
			if f == nil {
				continue
			}
			fileSize := strValText(f["FileSize"])
			if !isDigits(fileSize) {
				fileSize = "0"
			}
			docID := strVal(f, "DocId")
			if docID == "" {
				docID = "0"
			}
			out = append(out, adp.ChatContent{
				"Type": "file",
				"File": map[string]any{
					"DocId":    docID,
					"FileName": strVal(f, "FileName"),
					"FileUrl":  strVal(f, "FileUrl"),
					"FileSize": fileSize,
					"FileType": strVal(f, "FileType"),
				},
			})
		case "widget_action":
			w, _ := c["WidgetAction"].(map[string]any)
			if w == nil {
				continue
			}
			payload := w["Payload"]
			payloadStr, ok := payload.(string)
			if !ok {
				raw, _ := json.Marshal(payload)
				if string(raw) == "null" || len(raw) == 0 {
					raw = []byte("{}")
				}
				payloadStr = string(raw)
			}
			actionType := strVal(w, "ActionType")
			if actionType == "" {
				continue
			}
			out = append(out, adp.ChatContent{
				"Type": "widget_action",
				"WidgetAction": map[string]any{
					"WidgetId":       truncateRunes(strVal(w, "WidgetId"), 200),
					"WidgetRunId":    truncateRunes(strVal(w, "WidgetRunId"), 200),
					"ActionType":     truncateRunes(actionType, 100),
					"Payload":        truncateRunes(payloadStr, 20000),
					"WidgetSnapshot": truncateRunes(strVal(w, "WidgetSnapshot"), 200000),
				},
			})
		case "questionnaire":
			q, _ := c["Questionnaire"].(map[string]any)
			if q == nil {
				continue
			}
			if raw, err := json.Marshal(q); err == nil && len(raw) <= 200000 {
				out = append(out, adp.ChatContent{"Type": "questionnaire", "Questionnaire": q})
			}
		}
		if len(out) >= 20 {
			break
		}
	}
	return out
}

var imgMarkdownRe = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)

func makeTitle(contents []adp.ChatContent) string {
	for _, c := range contents {
		if strVal(c, "Type") == "text" {
			text := imgMarkdownRe.ReplaceAllString(strVal(c, "Text"), " ")
			text = strings.Join(strings.Fields(text), " ")
			if text != "" {
				return truncateRunes(text, 40)
			}
		}
	}
	for _, c := range contents {
		if strVal(c, "Type") == "widget_action" {
			return "卡片交互"
		}
	}
	for _, c := range contents {
		if strVal(c, "Type") == "questionnaire" {
			return "问题澄清"
		}
	}
	names := make([]string, 0)
	for _, c := range contents {
		if strVal(c, "Type") == "file" {
			if f, ok := c["File"].(map[string]any); ok {
				if name := strVal(f, "FileName"); name != "" {
					names = append(names, name)
				}
			}
		}
	}
	if len(names) > 0 {
		return truncateRunes(strings.Join(names, "、"), 40)
	}
	return "新对话"
}

// ---- 通用辅助

func ownerOf(r *http.Request, w http.ResponseWriter) (string, bool) {
	visitor := r.Header.Get("X-ADP-Visitor")
	if !visitorRe.MatchString(visitor) {
		writeDetail(w, http.StatusBadRequest, "缺少访客标识")
		return "", false
	}
	return "v_" + strings.ReplaceAll(strings.ToLower(visitor), "-", ""), true
}

func toConversationView(c model.Conversation) model.ConversationView {
	title := c.Title
	if title == "" {
		title = "新对话"
	}
	// 前端会把 CreatedAt/LastActiveAt 再乘以 1000，因此这里按秒返回（与旧后端一致）
	return model.ConversationView{
		Id:            c.ID,
		AccountId:     "",
		Title:         title,
		CreatedAt:     c.CreatedAt.Unix(),
		LastActiveAt:  c.UpdatedAt.Unix(),
		ApplicationId: "",
	}
}

func decodeAgentContext(raw json.RawMessage) agentContext {
	var ctx agentContext
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &ctx)
	}
	return ctx
}

func writeSSE(w http.ResponseWriter, flusher http.Flusher, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
	if flusher != nil {
		flusher.Flush()
	}
}

func setCORS(w http.ResponseWriter, r *http.Request) {
	origin := r.Header.Get("Origin")
	if origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	} else {
		w.Header().Set("Access-Control-Allow-Origin", "*")
	}
	w.Header().Set("Access-Control-Allow-Credentials", "true")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, X-ADP-Visitor, X-ADP-User-Token")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeDetail(w http.ResponseWriter, status int, detail string) {
	writeJSON(w, status, map[string]any{"detail": detail})
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func maxChatSeconds() int {
	n := 895
	if v := strings.TrimSpace(os.Getenv("CHAT_MAX_SECONDS")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			n = parsed
		}
	}
	return n
}

func newUUID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", time.Now().Unix(), time.Now().UnixMicro()&0xffff, 0x4000|(time.Now().UnixNano()&0x0fff), 0x8000|(time.Now().UnixNano()&0x3fff), time.Now().UnixNano()&0xffffffffffff)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x", b)
}

func strVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	return strValText(m[key])
}

func strValText(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
