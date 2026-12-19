// Package adp 负责 ADP WebSocket 对话的准入与建联：
//   1. 换取一次性 WebSocket token（ADP 云 API CreateWebSocketToken 或自建 token 服务）
//   2. 校验会话归属（Optional：通过 ADP 会话列表查询）
//
// 设计说明：ADP 应用调用密钥（ADP_APP_KEY）只保存在服务端，不下发给浏览器。
package adp

import (
	"bytes"
	"context"
	"crypto/hmac"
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

// Client 调用 ADP 相关接口。
type Client struct {
	HTTP *http.Client

	AppKey      string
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
		AppKey:      appKey,
		TokenURL:    tokenURL,
		TCSecretID:  secretID,
		TCSecretKey: secretKey,
		TCRegion:    region,
	}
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
