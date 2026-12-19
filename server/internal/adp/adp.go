// Package adp 负责 ADP WebSocket 对话的准入与建联：
//  1. 换取一次性 WebSocket token（ADP 云 API CreateWebSocketToken 或自建 token 服务）
//  2. 校验会话归属（Optional：通过 ADP 会话列表查询）
//
// 设计说明：ADP 应用调用密钥（ADP_APP_KEY）只保存在服务端，不下发给浏览器。
package adp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// DefaultChatURL ADP 对话端 HTTP SSE 接口地址。
const DefaultChatURL = "https://wss.lke.cloud.tencent.com/adp/v2/chat"

// Client 调用 ADP 相关接口。
type Client struct {
	HTTP       *http.Client
	StreamHTTP *http.Client // 用于 SSE 长连接，不设置总超时

	AppKey      string
	ChatURL     string // ADP 对话端 HTTP SSE 地址
	TokenURL    string // 自建 /ai/ws/token（或 ADP 暴露的 token 接口）
	TCSecretID  string
	TCSecretKey string
	TCRegion    string
}

// ErrUnauthorized 凭据/权限不通过。
var ErrUnauthorized = errors.New("adp: unauthorized")

// New 构造客户端。
func New(appKey, tokenURL, secretID, secretKey, region string) *Client {
	return &Client{
		HTTP:        &http.Client{Timeout: 20 * time.Second},
		StreamHTTP:  &http.Client{},
		AppKey:      appKey,
		ChatURL:     DefaultChatURL,
		TokenURL:    tokenURL,
		TCSecretID:  secretID,
		TCSecretKey: secretKey,
		TCRegion:    region,
	}
}

// ChatContent 是 ADP chat 请求 Contents 中的内容项。
// 使用 map 保留原始字段，便于透传 file / widget_action / questionnaire 等 Content。
type ChatContent map[string]any

// TextChatContent 构造文本类型的 Content。
func TextChatContent(text string) ChatContent {
	return ChatContent{"Type": "text", "Text": text}
}

// ChatRequest ADP 对话端 HTTP SSE 请求体（字段名与大小写按官方文档）。
type ChatRequest struct {
	RequestID         string        `json:"RequestId,omitempty"`
	ConversationID    string        `json:"ConversationId"`
	AppKey            string        `json:"AppKey"`
	UserID            string        `json:"UserId,omitempty"`
	UserName          string        `json:"UserName,omitempty"`
	VisitorID         string        `json:"VisitorId,omitempty"`
	Contents          []ChatContent `json:"Contents"`
	StreamingThrottle int           `json:"StreamingThrottle,omitempty"`
	SystemRole        string        `json:"SystemRole,omitempty"`
	Incremental       bool          `json:"Incremental"`
	Stream            string        `json:"Stream,omitempty"`
}

// ChatSSE 调用 ADP 对话端 HTTP SSE 接口，逐个回调 SSE 事件。
// 请求体中的 AppKey、RequestId、Stream 会由客户端自动补齐。
func (c *Client) ChatSSE(ctx context.Context, req ChatRequest, onEvent func(ev map[string]any) error) error {
	if strings.TrimSpace(c.AppKey) == "" {
		return errors.New("adp: app key not configured")
	}
	if strings.TrimSpace(req.ConversationID) == "" {
		return errors.New("adp: conversation id is required")
	}
	if len(req.Contents) == 0 {
		return errors.New("adp: contents is required")
	}
	req.AppKey = c.AppKey
	if strings.TrimSpace(req.RequestID) == "" {
		req.RequestID = randomRequestID()
	}
	if strings.TrimSpace(req.Stream) == "" {
		req.Stream = "enable"
	}

	body, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("encode chat request: %w", err)
	}
	chatURL := strings.TrimSpace(c.ChatURL)
	if chatURL == "" {
		chatURL = DefaultChatURL
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, chatURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")

	client := c.StreamHTTP
	if client == nil {
		client = &http.Client{}
	}
	res, err := client.Do(httpReq)
	if err != nil {
		return fmt.Errorf("adp chat request: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<16))
		return fmt.Errorf("adp chat HTTP %d: %s", res.StatusCode, trunc(strings.TrimSpace(string(raw)), 300))
	}

	scanner := bufio.NewScanner(res.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	var dataLines []string
	eventName := ""

	flush := func() error {
		if len(dataLines) == 0 {
			eventName = ""
			return nil
		}
		payload := strings.Join(dataLines, "\n")
		name := eventName
		dataLines = dataLines[:0]
		eventName = ""
		if strings.TrimSpace(payload) == "[DONE]" {
			return nil
		}
		var ev map[string]any
		if err := json.Unmarshal([]byte(payload), &ev); err != nil {
			return nil
		}
		if ev == nil {
			ev = map[string]any{}
		}
		if _, ok := ev["Type"]; !ok && name != "" {
			ev["Type"] = name
		}
		return onEvent(ev)
	}

	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		switch {
		case line == "":
			if err := flush(); err != nil {
				return err
			}
		case strings.HasPrefix(line, ":"):
			// SSE 注释/心跳
		case strings.HasPrefix(line, "event:"):
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			v := strings.TrimPrefix(line, "data:")
			if strings.HasPrefix(v, " ") {
				v = v[1:]
			}
			dataLines = append(dataLines, v)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read adp sse: %w", err)
	}
	if err := flush(); err != nil {
		return err
	}
	return nil
}

func randomRequestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		n := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(n >> uint((i%8)*8))
		}
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// TokenRequest 换取一次性 WS 令牌的请求体。
type TokenRequest struct {
	UserID   string `json:"userId"`
	ConvID   string `json:"conversationId,omitempty"`
	Template string `json:"templateKey,omitempty"`
}

// TokenResponse /ws/token 响应。
type TokenResponse struct {
	Token          string `json:"token"`
	URL            string `json:"url"`
	ConversationID string `json:"conversationId"`
	VisitorID      string `json:"visitorId"`
}

// CreateWebSocketToken 用腾讯云 API（TC3-HMAC-SHA256）调用 ADP 的 CreateWebSocketToken。
// 若未配置 TC 密钥则回退调用 TokenURL 的 HTTP 接口。
func (c *Client) CreateWebSocketToken(ctx context.Context, userID string) (string, error) {
	if c.TCSecretID == "" || c.TCSecretKey == "" {
		return c.createTokenViaHTTP(ctx, userID)
	}
	payload := map[string]any{"Type": 5, "AppKey": c.AppKey, "UserId": trunc(userID, 64)}
	body, _ := json.Marshal(payload)
	host := "adp.tencentcloudapi.com"
	action := "CreateWebSocketToken"
	service := "adp"
	version := "2026-05-20"
	ts := time.Now().Unix()
	date := time.Unix(ts, 0).UTC().Format("2006-01-02")

	canonical := "POST\n/\n\n" +
		"content-type:application/json\n" +
		"host:" + host + "\n" +
		"x-tc-action:" + strings.ToLower(action) + "\n\n" +
		"content-type;host;x-tc-action\n" +
		sha256Hex(body)
	scope := date + "/" + service + "/tc3_request"
	toSign := "TC3-HMAC-SHA256\n" + fmt.Sprint(ts) + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	secretDate := hmacSHA256([]byte("TC3"+c.TCSecretKey), date)
	secretService := hmacSHA256(secretDate, service)
	secretSigning := hmacSHA256(secretService, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secretSigning, toSign))
	auth := fmt.Sprintf("TC3-HMAC-SHA256 Credential=%s/%s, SignedHeaders=content-type;host;x-tc-action, Signature=%s",
		c.TCSecretID, scope, signature)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+host, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Host", host)
	req.Header.Set("X-TC-Action", action)
	req.Header.Set("X-TC-Version", version)
	req.Header.Set("X-TC-Region", c.TCRegion)
	req.Header.Set("X-TC-Timestamp", fmt.Sprint(ts))
	req.Header.Set("Authorization", auth)

	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("call CreateWebSocketToken: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return "", ErrUnauthorized
	}
	var parsed struct {
		Response struct {
			Token string `json:"Token"`
			Error *struct {
				Code    string `json:"Code"`
				Message string `json:"Message"`
			} `json:"Error"`
		} `json:"Response"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", fmt.Errorf("decode token response: %w", err)
	}
	if parsed.Response.Error != nil {
		if strings.Contains(parsed.Response.Error.Code, "Auth") || strings.Contains(parsed.Response.Error.Code, "Unauthorized") {
			return "", ErrUnauthorized
		}
		return "", fmt.Errorf("adp error %s: %s", parsed.Response.Error.Code, parsed.Response.Error.Message)
	}
	if parsed.Response.Token == "" {
		return "", errors.New("adp: empty token")
	}
	return parsed.Response.Token, nil
}

func (c *Client) createTokenViaHTTP(ctx context.Context, userID string) (string, error) {
	if c.TokenURL == "" {
		return "", errors.New("adp: neither TC keys nor token url configured")
	}
	body, _ := json.Marshal(TokenRequest{UserID: userID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.TokenURL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ADP-App-Key", c.AppKey)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("token service: %w", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden {
		return "", ErrUnauthorized
	}
	if res.StatusCode >= 300 {
		return "", fmt.Errorf("token service HTTP %d: %s", res.StatusCode, trunc(string(raw), 200))
	}
	var out struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Token == "" {
		return "", fmt.Errorf("token service bad response: %s", trunc(string(raw), 200))
	}
	return out.Token, nil
}

// WSURLWithParams 给 ADP WS 地址追加 socket.io 参数。
func WSURLWithParams(base, lang string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	q := u.Query()
	if lang == "" {
		lang = "zh-CN"
	}
	q.Set("language", lang)
	q.Set("EIO", "4")
	q.Set("transport", "websocket")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func hmacSHA256(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// canonicalQuery 用于签名（保留以备扩展）。
func canonicalQuery(q url.Values) string {
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		for _, v := range q[k] {
			b.WriteString(url.QueryEscape(k))
			b.WriteByte('=')
			b.WriteString(url.QueryEscape(v))
			b.WriteByte('&')
		}
	}
	return strings.TrimRight(b.String(), "&")
}
