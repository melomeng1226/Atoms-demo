// Package store 负责 t_prompt 表的持久化访问（PostgreSQL，pgx v5）。
//
// 表结构见 migrations/001_t_prompt.sql。所有 SQL 均为参数化查询。
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
)

// ErrNotFound 记录不存在。
var ErrNotFound = errors.New("not found")

// ErrConflict 唯一键冲突（template_key 重复）。
var ErrConflict = errors.New("conflict")

// Store 模板仓库。
type Store struct {
	pool *pgxpool.Pool
}

// New 创建连接池。
func New(ctx context.Context, dsn string) (*Store, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("DATABASE_URL is empty")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 10
	cfg.MinConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &Store{pool: pool}, nil
}

// Close 关闭连接池。
func (s *Store) Close() { s.pool.Close() }

// DB 暴露底层连接池（健康检查用）。
func (s *Store) DB() *pgxpool.Pool { return s.pool }

const promptColumns = `id, template_key, name, tag, summary, prompt, config, sort, status, created_at, updated_at`

func scanTemplate(row pgx.Row) (model.PromptTemplate, error) {
	var t model.PromptTemplate
	var cfgRaw []byte
	err := row.Scan(&t.ID, &t.TemplateKey, &t.Name, &t.Tag, &t.Summary, &t.Prompt, &cfgRaw,
		&t.Sort, &t.Status, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return t, err
	}
	if len(cfgRaw) > 0 {
		if err := json.Unmarshal(cfgRaw, &t.Config); err != nil {
			return t, fmt.Errorf("decode config: %w", err)
		}
	}
	return t, nil
}

// ListTemplates 列表查询：支持 tag / status / 关键词 过滤，按 sort,id 升序分页。
// 返回 (数据, 总数)。
func (s *Store) ListTemplates(ctx context.Context, q model.ListTemplatesQuery) ([]model.PromptTemplate, int64, error) {
	where := []string{"1=1"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q.Tag != "" {
		where = append(where, "tag = "+arg(q.Tag))
	}
	if q.Status != nil {
		where = append(where, "status = "+arg(*q.Status))
	}
	if q.Search != "" {
		like := "%" + strings.TrimSpace(q.Search) + "%"
		p := arg(like)
		where = append(where, fmt.Sprintf("(name ILIKE %s OR summary ILIKE %s OR prompt ILIKE %s OR template_key ILIKE %s)", p, p, p, p))
	}
	cond := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM t_prompt WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count templates: %w", err)
	}

	if q.Size <= 0 {
		q.Size = 20
	}
	if q.Size > 100 {
		q.Size = 100
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	offset := (q.Page - 1) * q.Size
	listArgs := append(append([]any{}, args...), q.Size, offset)
	sqlStr := fmt.Sprintf("SELECT %s FROM t_prompt WHERE %s ORDER BY sort ASC, id ASC LIMIT $%d OFFSET $%d",
		promptColumns, cond, len(args)+1, len(args)+2)

	rows, err := s.pool.Query(ctx, sqlStr, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list templates: %w", err)
	}
	defer rows.Close()
	out := make([]model.PromptTemplate, 0, q.Size)
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// GetTemplate 按 id 取模板。
func (s *Store) GetTemplate(ctx context.Context, id int64) (model.PromptTemplate, error) {
	row := s.pool.QueryRow(ctx, "SELECT "+promptColumns+" FROM t_prompt WHERE id = $1", id)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// GetTemplateByKey 按 template_key 取模板。
func (s *Store) GetTemplateByKey(ctx context.Context, key string) (model.PromptTemplate, error) {
	row := s.pool.QueryRow(ctx, "SELECT "+promptColumns+" FROM t_prompt WHERE template_key = $1", key)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CreateTemplate 新建模板。config 为空时写入 {}。
func (s *Store) CreateTemplate(ctx context.Context, req model.CreateTemplateRequest) (model.PromptTemplate, error) {
	sortVal := 100
	if req.Sort != nil {
		sortVal = *req.Sort
	}
	statusVal := 1
	if req.Status != nil {
		statusVal = *req.Status
	}
	cfg, err := json.Marshal(req.Config)
	if err != nil {
		return model.PromptTemplate{}, fmt.Errorf("encode config: %w", err)
	}
	row := s.pool.QueryRow(ctx, `
		INSERT INTO t_prompt (template_key, name, tag, summary, prompt, config, sort, status, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8, now(), now())
		RETURNING `+promptColumns,
		req.TemplateKey, req.Name, req.Tag, req.Summary, req.Prompt, cfg, sortVal, statusVal)
	t, err := scanTemplate(row)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "23505") {
			return t, ErrConflict
		}
		return t, fmt.Errorf("create template: %w", err)
	}
	return t, nil
}

// UpdateTemplate 局部更新：只更新传入的非 nil 字段。
func (s *Store) UpdateTemplate(ctx context.Context, id int64, req model.UpdateTemplateRequest) (model.PromptTemplate, error) {
	sets := []string{"updated_at = now()"}
	args := []any{}
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if req.Name != nil {
		sets = append(sets, "name = "+arg(*req.Name))
	}
	if req.Tag != nil {
		sets = append(sets, "tag = "+arg(*req.Tag))
	}
	if req.Summary != nil {
		sets = append(sets, "summary = "+arg(*req.Summary))
	}
	if req.Prompt != nil {
		sets = append(sets, "prompt = "+arg(*req.Prompt))
	}
	if req.Config != nil {
		cfg, err := json.Marshal(*req.Config)
		if err != nil {
			return model.PromptTemplate{}, fmt.Errorf("encode config: %w", err)
		}
		sets = append(sets, "config = "+arg(cfg))
	}
	if req.Sort != nil {
		sets = append(sets, "sort = "+arg(*req.Sort))
	}
	if req.Status != nil {
		sets = append(sets, "status = "+arg(*req.Status))
	}
	idArg := arg(id)
	sqlStr := fmt.Sprintf("UPDATE t_prompt SET %s WHERE id = %s RETURNING %s", strings.Join(sets, ", "), idArg, promptColumns)
	row := s.pool.QueryRow(ctx, sqlStr, args...)
	t, err := scanTemplate(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("update template: %w", err)
	}
	return t, nil
}

// DeleteTemplate 删除模板，返回是否删除到记录。
func (s *Store) DeleteTemplate(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM t_prompt WHERE id = $1", id)
	if err != nil {
		return false, fmt.Errorf("delete template: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// Health 检查数据库可用。
func (s *Store) Health(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return s.pool.Ping(ctx)
}
