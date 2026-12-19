// Package api 提供 REST 接口（模板 CRUD）与健康检查。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
	"github.com/melomeng1226/atoms-go-backend/internal/store"
)

// Server HTTP 服务。
type Server struct {
	store *store.Store
	mux   *http.ServeMux
}

// New 构造 HTTP 路由。
func New(st *store.Store) *Server {
	s := &Server{store: st, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /health", s.health)
	s.mux.HandleFunc("GET /api/templates", s.listTemplates)
	s.mux.HandleFunc("POST /api/templates", s.createTemplate)
	s.mux.HandleFunc("GET /api/templates/{id}", s.getTemplate)
	s.mux.HandleFunc("PUT /api/templates/{id}", s.updateTemplate)
	s.mux.HandleFunc("PATCH /api/templates/{id}", s.updateTemplate)
	s.mux.HandleFunc("DELETE /api/templates/{id}", s.deleteTemplate)
	return s
}

// Handler 返回带中间件的 http.Handler。
func (s *Server) Handler() http.Handler {
	return withMiddleware(s.mux)
}

// ---- 响应工具

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}

func parseID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}

// ---- handlers

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	dbOK := true
	dbMsg := "ok"
	if err := s.store.Health(ctx); err != nil {
		dbOK = false
		dbMsg = err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "db": dbOK, "db_message": dbMsg})
}

func (s *Server) listTemplates(w http.ResponseWriter, r *http.Request) {
	q := model.ListTemplatesQuery{
		Tag:    strings.TrimSpace(r.URL.Query().Get("tag")),
		Search: strings.TrimSpace(r.URL.Query().Get("search")),
	}
	if v := r.URL.Query().Get("status"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "status 必须是整数")
			return
		}
		q.Status = &n
	}
	q.Page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	q.Size, _ = strconv.Atoi(r.URL.Query().Get("size"))

	items, total, err := s.store.ListTemplates(r.Context(), q)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询模板失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items, "total": total, "page": maxInt(q.Page, 1), "size": sizeOf(q.Size)})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func sizeOf(n int) int {
	if n <= 0 {
		return 20
	}
	if n > 100 {
		return 100
	}
	return n
}

func (s *Server) getTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id 无效")
		return
	}
	t, err := s.store.GetTemplate(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "查询模板失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": t})
}

func (s *Server) createTemplate(w http.ResponseWriter, r *http.Request) {
	var req model.CreateTemplateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON："+err.Error())
		return
	}
	req.TemplateKey = strings.TrimSpace(req.TemplateKey)
	req.Name = strings.TrimSpace(req.Name)
	if req.TemplateKey == "" || req.Name == "" {
		writeErr(w, http.StatusBadRequest, "template_key 和 name 必填")
		return
	}
	if len(req.TemplateKey) > 64 || len(req.Name) > 80 {
		writeErr(w, http.StatusBadRequest, "template_key 最长 64，name 最长 80")
		return
	}
	t, err := s.store.CreateTemplate(r.Context(), req)
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, http.StatusConflict, "template_key 已存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "创建模板失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "item": t})
}

func (s *Server) updateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id 无效")
		return
	}
	var req model.UpdateTemplateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "请求体不是合法 JSON："+err.Error())
		return
	}
	t, err := s.store.UpdateTemplate(r.Context(), id, req)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "模板不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "更新模板失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "item": t})
}

func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id 无效")
		return
	}
	ok, err := s.store.DeleteTemplate(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "删除模板失败："+err.Error())
		return
	}
	if !ok {
		writeErr(w, http.StatusNotFound, "模板不存在")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "deleted": id})
}

// withMiddleware 统一 CORS 与请求日志。
func withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
