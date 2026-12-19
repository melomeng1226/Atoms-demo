// Atoms Go 后端入口：
//   - 模板 CRUD：/api/templates（表 t_prompt）
//   - 对话 WS：/ws/chat（前端 ↔ 本服务 ↔ ADP WebSocket）
//   - 健康检查：/health
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/melomeng1226/atoms-go-backend/internal/adp"
	"github.com/melomeng1226/atoms-go-backend/internal/api"
	"github.com/melomeng1226/atoms-go-backend/internal/atoms"
	"github.com/melomeng1226/atoms-go-backend/internal/chatapi"
	"github.com/melomeng1226/atoms-go-backend/internal/config"
	"github.com/melomeng1226/atoms-go-backend/internal/store"
	"github.com/melomeng1226/atoms-go-backend/internal/ws"
)

func main() {
	cfg := config.FromEnv()
	log.Printf("[atoms-go] listen=%s adp_app_id=%s adp_chat=%s", cfg.Addr, cfg.ADPAppID, cfg.ADPChatURL)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	st, err := store.New(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		log.Fatalf("[atoms-go] database unavailable: %v", err)
	}
	defer st.Close()

	apiSrv := api.New(st)
	adpClient := adp.New(cfg.ADPAppKey, cfg.ADPTokenURL, cfg.TCSecretID, cfg.TCSecretKey, cfg.TCRegion)
	adpClient.ChatURL = cfg.ADPChatURL
	wsHandler := ws.NewHandler(st, adpClient, cfg.ADPWSURL)

	mux := http.NewServeMux()
	mux.Handle("/", apiSrv.Handler())
	// 兼容旧前端协议：/api/atoms/*（模板/生成/草稿）与 /api/chat/*（含 /api/chat/agent/* SSE）
	mux.Handle("/api/atoms/", atoms.NewHandler(st))
	mux.Handle("/api/chat/", chatapi.NewHandler(st, adpClient))
	mux.Handle("/ws/chat", wsHandler)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           logging(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[atoms-go] server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("[atoms-go] shutting down…")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	_ = srv.Shutdown(shutdownCtx)
}

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/health" {
			log.Printf("[http] %s %s %s", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
		}
	})
}
