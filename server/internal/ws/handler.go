// Package ws 实现前端 ↔ Go 后端的 WebSocket 对话通道，并将请求代理到 ADP 的
// socket.io(v4) WebSocket 对话服务（engine.io 握手 + 一次性 token 鉴权）。
//
// 前端协议（/ws/chat?userId=...）：
//
//	客户端 → 服务端（JSON，每帧一条消息）：
//	  {"type":"chat","requestId":"r1","conversationId":"","text":"...","templateId":1}
//	  {"type":"stop","requestId":"r1"}
//	  {"type":"ping"}
//	服务端 → 客户端：
//	  {"type":"conversation","conversationId":"...","raw":{...}}          新会话建立
//	  {"type":"delta","requestId":"r1","delta":"文本增量"}                流式文本增量
//	  {"type":"message","requestId":"r1","raw":{...}}                     原始 ADP 事件透传
//	  {"type":"done","requestId":"r1","status":"completed"}               本轮结束
//	  {"type":"error","requestId":"r1","error":"..."}                     出错
//	  {"type":"pong"}
//
// 服务端 → ADP（socket.io v4 over WebSocket）：
//
//	握手：收到 "0{...}" → 发送 "40{\"token\":\"<一次性token>\"}"
//	发送：收到 "40..." → 发送 "42[\"request\",{\"Type\":\"request\",\"Request\":{RequestId,ConversationId,VisitorId,Contents,Incremental:true}}]"
//	收消息："42[\"<eventName>\",{...event}]" → 解析 event.Type（request_ack / response.created / text.delta / ... / response.completed）
//	停止："42[\"stop_generation\",{\"Type\":\"stop_generation\",\"StopGeneration\":{\"RecordId\":\"...\"}}]"
//	心跳："2" → 回复 "3"
package ws

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/melomeng1226/atoms-go-backend/internal/adp"
	"github.com/melomeng1226/atoms-go-backend/internal/model"
	"github.com/melomeng1226/atoms-go-backend/internal/store"
)

// Handler 挂载 /ws/chat。
type Handler struct {
	Upgrader websocket.Upgrader
	ADP      *adp.Client
	Store    *store.Store
	ADPWSURL string
}

// NewHandler 构造 WS 处理器。
func NewHandler(st *store.Store, client *adp.Client, adpWSURL string) *Handler {
	h := &Handler{
		ADP:      client,
		Store:    st,
		ADPWSURL: adpWSURL,
	}
	h.Upgrader = websocket.Upgrader{
		ReadBufferSize:  1 << 14,
		WriteBufferSize: 1 << 14,
		CheckOrigin: func(r *http.Request) bool {
			// 部署时按需收紧到前端域名；本地/演示默认放行
			return true
		},
	}
	return h
}

// ServeHTTP 升级连接并处理会话。
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.URL.Query().Get("userId"))
	if userID == "" {
		userID = strings.TrimSpace(r.URL.Query().Get("visitorId"))
	}
	if userID == "" {
		userID = "anon-" + fmt.Sprint(time.Now().UnixNano())
	}
	userID = trunc(userID, 64)

	conn, err := h.Upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ws] upgrade: %v", err)
		return
	}
	defer conn.Close()

	c := &client{conn: conn, h: h, userID: userID}
	c.serve()
}

type client struct {
	conn   *websocket.Conn
	h      *Handler
	userID string

	// 连接级缓存：后续轮次未显式传 prompt/templateId 时沿用上一次选择
	lastPrompt   string
	lastTemplate int64
	hasLastTpl   bool

	writeMu   sync.Mutex
	streamMu  sync.Mutex
	streaming bool
	stopFn    func()
	recordID  string
}

// serve 前端消息循环。
func (c *client) serve() {
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			return
		}
		var req model.ChatRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			c.sendEvent(model.WSEvent{Type: "error", Error: "消息不是合法 JSON"})
			continue
		}
		switch req.Type {
		case "ping":
			c.sendEvent(model.WSEvent{Type: "pong"})
		case "stop":
			c.streamMu.Lock()
			fn := c.stopFn
			c.streamMu.Unlock()
			if fn != nil {
				fn()
			}
		case "chat":
			c.startChat(req)
		default:
			c.sendEvent(model.WSEvent{Type: "error", RequestID: req.RequestID, Error: "未知的消息类型：" + req.Type})
		}
	}
}

func (c *client) sendEvent(ev model.WSEvent) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if err := c.conn.WriteJSON(ev); err != nil {
		_ = c.conn.Close()
	}
}

// errStopStream 表示流已正常结束或已下发错误，无需再补发结束事件。
var errStopStream = errors.New("stop stream")

// startChat 一轮对话：拼装统一输入（prompt/模板 + 用户输入）→ 调用 ADP HTTP SSE → 转发事件。
func (c *client) startChat(req model.ChatRequest) {
	reqID := req.RequestID
	if reqID == "" {
		reqID = fmt.Sprintf("r-%d", time.Now().UnixNano())
	}

	// 1) 统一输入：prompt/模板信息 + 用户输入
	contents, convID, err := c.prepareChatInput(req)
	if err != nil {
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: err.Error()})
		return
	}

	// 2) 前端同会话仅允许一个进行中的回复
	c.streamMu.Lock()
	if c.streaming {
		c.streamMu.Unlock()
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "上一条消息还在回复中，请先停止或等待完成"})
		return
	}
	c.streaming = true
	c.streamMu.Unlock()
	finish := func() {
		c.streamMu.Lock()
		c.streaming = false
		c.stopFn = nil
		c.recordID = ""
		c.streamMu.Unlock()
	}

	if c.h.ADP == nil {
		finish()
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "ADP 对话服务未配置"})
		return
	}

	if strings.TrimSpace(req.ConversationID) == "" {
		c.sendEvent(model.WSEvent{Type: "conversation", RequestID: reqID, ConversationID: convID})
	}

	ctx, cancel := context.WithCancel(context.Background())
	c.streamMu.Lock()
	c.stopFn = cancel
	c.streamMu.Unlock()

	go c.runADPChat(ctx, cancel, reqID, convID, contents, finish)
}

// prepareChatInput 把 prompt/模板上下文与用户输入统一后，构造 ADP Contents。
func (c *client) prepareChatInput(req model.ChatRequest) ([]adp.ChatContent, string, error) {
	convID := strings.TrimSpace(req.ConversationID)
	if convID == "" {
		convID = randomID()
	}

	prompt := strings.TrimSpace(req.Prompt)
	if prompt != "" {
		c.lastPrompt = prompt
	} else {
		prompt = c.lastPrompt
	}

	templateID := req.TemplateID
	if templateID == nil && c.hasLastTpl {
		id := c.lastTemplate
		templateID = &id
	}
	if templateID != nil {
		c.lastTemplate = *templateID
		c.hasLastTpl = true
	}

	var tpl *model.PromptTemplate
	if templateID != nil && c.h.Store != nil {
		t, err := c.h.Store.GetTemplate(context.Background(), *templateID)
		if err != nil {
			log.Printf("[ws] load template %d: %v", *templateID, err)
		} else {
			tpl = &t
		}
	}
	promptCtx := buildPromptContext(tpl, prompt)

	contents := make([]adp.ChatContent, 0, len(req.Contents)+1)
	if len(req.Contents) > 0 {
		for _, item := range req.Contents {
			contents = append(contents, adp.ChatContent{"Type": item.Type, "Text": item.Text})
		}
		if promptCtx != "" {
			merged := false
			for i := range contents {
				if t, _ := contents[i]["Type"].(string); t == "text" {
					oldText, _ := contents[i]["Text"].(string)
					contents[i]["Text"] = promptCtx + "\n\n【用户消息】\n" + oldText
					merged = true
					break
				}
			}
			if !merged {
				contents = append([]adp.ChatContent{adp.TextChatContent(promptCtx)}, contents...)
			}
		}
	} else {
		text := strings.TrimSpace(req.Text)
		if text == "" {
			return nil, convID, errors.New("消息内容为空")
		}
		contents = append(contents, adp.TextChatContent(buildUnifiedInput(tpl, req.Prompt, text)))
	}
	if len(contents) == 0 {
		return nil, convID, errors.New("消息内容为空")
	}
	return contents, convID, nil
}

// runADPChat 调用 ADP HTTP SSE 接口并把事件转换为前端 WS 事件。
func (c *client) runADPChat(ctx context.Context, cancel context.CancelFunc, reqID, convID string, contents []adp.ChatContent, finish func()) {
	defer finish()
	defer cancel()

	adpReq := adp.ChatRequest{
		ConversationID: convID,
		UserID:         c.userID,
		VisitorID:      c.userID,
		Contents:       contents,
		Incremental:    true,
		Stream:         "enable",
	}

	err := c.h.ADP.ChatSSE(ctx, adpReq, func(ev map[string]any) error {
		evType, _ := ev["Type"].(string)
		if evType == "response.created" {
			if resp, ok := ev["Response"].(map[string]any); ok {
				if rid, _ := resp["RecordId"].(string); rid != "" {
					c.streamMu.Lock()
					c.recordID = rid
					c.streamMu.Unlock()
				}
			}
		}
		c.handleUpstreamEvent(reqID, convID, ev)
		switch evType {
		case "response.completed":
			c.sendEvent(model.WSEvent{Type: "done", RequestID: reqID, ConversationID: convID, Status: "completed"})
			return errStopStream
		case "error":
			msg := "回复失败"
			if e, ok := ev["Error"].(map[string]any); ok {
				if m, ok := e["Message"].(string); ok && m != "" {
					msg = m
				}
			}
			c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, ConversationID: convID, Error: msg})
			return errStopStream
		}
		return nil
	})
	if errors.Is(err, errStopStream) {
		return
	}
	if ctx.Err() != nil {
		c.sendEvent(model.WSEvent{Type: "done", RequestID: reqID, ConversationID: convID, Status: "stopped"})
		return
	}
	if err != nil {
		log.Printf("[ws] adp chat error: %v", err)
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, ConversationID: convID, Error: "连接对话服务失败，请重试"})
	}
}

func (c *client) handleUpstreamEvent(reqID, connID string, ev map[string]any) {
	switch ev["Type"] {
	case "adp.conversation":
		if cv, ok := ev["Conversation"].(map[string]any); ok {
			if id, _ := cv["Id"].(string); id != "" {
				c.sendEvent(model.WSEvent{Type: "conversation", RequestID: reqID, ConversationID: id, Raw: ev})
			}
		}
	case "response.created":
		if resp, ok := ev["Response"].(map[string]any); ok {
			if rid, _ := resp["RecordId"].(string); rid != "" {
				c.streamMu.Lock()
				c.recordID = rid
				c.streamMu.Unlock()
			}
		}
		c.sendEvent(model.WSEvent{Type: "message", RequestID: reqID, ConversationID: connID, Raw: ev})
	case "text.delta":
		delta, _ := ev["Text"].(string)
		if delta == "" {
			if d, ok := ev["Delta"].(string); ok {
				delta = d
			}
		}
		if delta != "" {
			c.sendEvent(model.WSEvent{Type: "delta", RequestID: reqID, ConversationID: connID, Delta: delta, Raw: ev})
		}
	case "response.completed", "message.done":
		c.sendEvent(model.WSEvent{Type: "message", RequestID: reqID, ConversationID: connID, Raw: ev})
	default:
		c.sendEvent(model.WSEvent{Type: "message", RequestID: reqID, ConversationID: connID, Raw: ev})
	}
}

func randomID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		n := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(n >> uint((i%8)*8))
		}
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ParseWSURL 校验来自环境变量的 WS 地址（避免误连未知主机）。
func ParseWSURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "wss" && u.Scheme != "ws" {
		return nil, fmt.Errorf("unsupported scheme: %s", u.Scheme)
	}
	return u, nil
}
