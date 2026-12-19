// Package config 读取运行配置（全部来自环境变量，不读取配置文件里的明文密钥）。
package config

import (
	"os"
	"strconv"
	"strings"
)

// Config 服务运行配置。
type Config struct {
	// HTTP 监听地址，如 ":8080"
	Addr string
	// 数据库 DSN：postgres://user:pass@host:5432/db?sslmode=disable
	// 说明：本地/自建环境用 PG；部署到 ADP 站点时若只提供 COUDBASE 凭据，
	// 需按站点数据库的 HTTP 事务接口适配 store（见 internal/store）。
	DatabaseURL string

	// ADP 应用调用密钥（HTTP SSE 对话鉴权用）
	ADPAppKey string
	// ADP 应用 ID（应用标识，仅用于日志/展示）
	ADPAppID string
	// ADP 对话端 HTTP SSE 地址
	ADPChatURL string
	// ADP WebSocket 建联地址（保留配置，SSE 模式下不使用）
	ADPWSURL string
	// ADP 对话令牌签发接口（保留配置，SSE 模式下不使用）
	ADPTokenURL string
	// 腾讯云 API 密钥（可选：WS 模式调用 CreateWebSocketToken 用）
	TCSecretID  string
	TCSecretKey string
	TCRegion    string

	// CORS 允许来源，逗号分隔；默认 *
	AllowedOrigins []string
}

// FromEnv 从环境变量加载配置。
func FromEnv() Config {
	c := Config{
		Addr:           envOr("ADDR", ":8080"),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		ADPAppKey:      os.Getenv("ADP_APP_KEY"),
		ADPAppID:       os.Getenv("ADP_APP_ID"),
		ADPChatURL:     envOr("ADP_CHAT_URL", "https://wss.lke.cloud.tencent.com/adp/v2/chat"),
		ADPWSURL:       envOr("ADP_WS_URL", "wss://wss.lke.cloud.tencent.com/adp/v2/chat/conn/"),
		ADPTokenURL:    envOr("ADP_TOKEN_URL", "https://wss.lke.cloud.tencent.com/adp/v2/chat/ws/token"),
		TCSecretID:     os.Getenv("TC_SECRET_ID"),
		TCSecretKey:    os.Getenv("TC_SECRET_KEY"),
		TCRegion:       envOr("TC_REGION", "ap-guangzhou"),
		AllowedOrigins: splitCSV(envOr("ALLOWED_ORIGINS", "*")),
	}
	return c
}

func envOr(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Port 从 Addr 解析端口（用于日志）。
func (c Config) Port() int {
	_, port, ok := strings.Cut(c.Addr, ":")
	if !ok {
		return 0
	}
	n, _ := strconv.Atoi(port)
	return n
}
