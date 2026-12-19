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
//	  握手：收到 "0{...}" → 发送 "40{\"token\":\"<一次性token>\"}"
//	  发送：收到 "40..." → 发送 "42[\"request\",{\"Type\":\"request\",\"Request\":{RequestId,ConversationId,VisitorId,Contents,Incremental:true}}]"
//	  收消息："42[\"<eventName>\",{...event}]" → 解析 event.Type（request_ack / response.created / text.delta / ... / response.completed）
//	  停止："42[\"stop_generation\",{\"Type\":\"stop_generation\",\"StopGeneration\":{\"RecordId\":\"...\"}}]"
//	  心跳："2" → 回复 "3"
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

// startChat 一轮对话：取 token → 建 ADP WS → 发请求 → 转发事件。
func (c *client) startChat(req model.ChatRequest) {
	reqID := req.RequestID
	if reqID == "" {
		reqID = fmt.Sprintf("r-%d", time.Now().UnixNano())
	}

	// 1) 模板上下文：若指定 templateId，则把模板提示词前缀到用户消息
	text := strings.TrimSpace(req.Text)
	contents := req.Contents
	if len(contents) == 0 && text != "" {
		if req.TemplateID != nil && c.h.Store != nil {
			if tpl, err := c.h.Store.GetTemplate(context.Background(), *req.TemplateID); err == nil {
				text = buildTemplateContext(tpl) + "\n\n【用户消息】\n" + text
			}
		}
		contents = []model.ChatContent{{Type: "text", Text: text}}
	}
	if len(contents) == 0 {
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "消息内容为空"})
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

	// 3) 换取一次性 token
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	token, err := c.h.ADP.CreateWebSocketToken(ctx, c.userID)
	cancel()
	if err != nil {
		finish()
		msg := "获取对话令牌失败，请稍后重试"
		if errors.Is(err, adp.ErrUnauthorized) {
			msg = "对话服务鉴权失败，请检查服务端 ADP 配置"
		}
		log.Printf("[ws] token error: %v", err)
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: msg})
		return
	}

	// 4) 连接 ADP WS
	wsURL, err := adp.WSURLWithParams(c.h.ADPWSURL, "zh-CN")
	if err != nil {
		finish()
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "对话服务地址无效"})
		return
	}
	upCtx, upCancel := context.WithTimeout(context.Background(), 15*time.Second)
	upConn, _, err := websocket.DefaultDialer.DialContext(upCtx, wsURL, http.Header{})
	upCancel()
	if err != nil {
		finish()
		log.Printf("[ws] dial adp: %v", err)
		c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "连接对话服务失败，请重试"})
		return
	}

	connID := req.ConversationID
	if connID == "" {
		connID = randomID()
		c.sendEvent(model.WSEvent{Type: "conversation", RequestID: reqID, ConversationID: connID})
	}

	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			c.streamMu.Lock()
			recID := c.recordID
			c.streamMu.Unlock()
			if recID != "" {
				_ = upConn.WriteMessage(websocket.TextMessage, []byte("42"+mustJSON([]any{"stop_generation", map[string]any{
					"Type": "stop_generation", "StopGeneration": map[string]any{"RecordId": recID},
				}})))
				time.Sleep(150 * time.Millisecond)
			}
			_ = upConn.Close()
		})
	}
	c.streamMu.Lock()
	c.stopFn = stop
	c.streamMu.Unlock()

	// 5) 读循环（独立 goroutine）
	go func() {
		defer finish()
		defer upConn.Close()
		upConn.SetReadLimit(8 << 20)

		handshakeSent := false
		requestSent := false

		sendRequest := func() {
			if requestSent {
				return
			}
			requestSent = true
			reqObj := map[string]any{
				"Type": "request",
				"Request": map[string]any{
					"RequestId":      reqID,
					"ConversationId": connID,
					"VisitorId":      "u_" + c.userID,
					"Contents":       contents,
					"Incremental":    true,
				},
			}
			_ = upConn.WriteMessage(websocket.TextMessage, []byte("42"+mustJSON([]any{"request", reqObj})))
		}

		for {
			_, data, err := upConn.ReadMessage()
			if err != nil {
				if !requestSent {
					c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "连接对话服务失败，请重试"})
				} else {
					c.sendEvent(model.WSEvent{Type: "done", RequestID: reqID, ConversationID: connID, Status: "disconnected"})
				}
				return
			}
			msg := string(data)
			switch {
			case msg == "2":
				_ = upConn.WriteMessage(websocket.TextMessage, []byte("3"))
			case strings.HasPrefix(msg, "0"):
				// engine.io open：发送 socket.io connect 并带上一次性 token
				_ = upConn.WriteMessage(websocket.TextMessage, []byte("40"+mustJSON(map[string]any{"token": token})))
				handshakeSent = true
			case strings.HasPrefix(msg, "40"):
				if !handshakeSent {
					_ = upConn.WriteMessage(websocket.TextMessage, []byte("40"+mustJSON(map[string]any{"token": token})))
					handshakeSent = true
				}
				sendRequest()
			case strings.HasPrefix(msg, "44"):
				c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, Error: "对话鉴权失败，请刷新后重试"})
				return
			case strings.HasPrefix(msg, "42"):
				payload := msg[2:]
				var pair []json.RawMessage
				if err := json.Unmarshal([]byte(payload), &pair); err != nil || len(pair) < 1 {
					continue
				}
				var evName string
				_ = json.Unmarshal(pair[0], &evName)
				var ev map[string]any
				if len(pair) > 1 {
					_ = json.Unmarshal(pair[1], &ev)
				}
				if ev == nil {
					ev = map[string]any{}
				}
				if _, ok := ev["Type"]; !ok {
					ev["Type"] = evName
				}
				c.handleUpstreamEvent(reqID, connID, ev)
				if ev["Type"] == "response.completed" {
					c.sendEvent(model.WSEvent{Type: "done", RequestID: reqID, ConversationID: connID, Status: "completed"})
					return
				}
				if ev["Type"] == "error" {
					msg := "回复失败"
					if e, ok := ev["Error"].(map[string]any); ok {
						if m, ok := e["Message"].(string); ok && m != "" {
							msg = m
						}
					}
					c.sendEvent(model.WSEvent{Type: "error", RequestID: reqID, ConversationID: connID, Error: msg})
					return
				}
			}
		}
	}()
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

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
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
