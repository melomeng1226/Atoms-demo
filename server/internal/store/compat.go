package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/melomeng1226/atoms-go-backend/internal/model"
)

// ---- 草稿（兼容 /api/atoms/drafts）

// CreateDraft 保存草稿，返回草稿 id 与创建时间。
func (s *Store) CreateDraft(ctx context.Context, title, prompt, templateID string, config []byte) (int64, time.Time, error) {
	if len(config) == 0 {
		config = []byte("{}")
	}
	var id int64
	var createdAt time.Time
	err := s.pool.QueryRow(ctx, `
		INSERT INTO atoms_drafts (title, prompt, template_id, config, created_at)
		VALUES ($1, $2, $3, $4, now())
		RETURNING id, created_at`,
		title, prompt, templateID, config).Scan(&id, &createdAt)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("create draft: %w", err)
	}
	return id, createdAt, nil
}

// ListDrafts 按创建时间倒序返回草稿列表。
func (s *Store) ListDrafts(ctx context.Context) ([]model.Draft, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, prompt, COALESCE(template_id, ''), config, created_at
		FROM atoms_drafts
		ORDER BY created_at DESC
		LIMIT 50`)
	if err != nil {
		return nil, fmt.Errorf("list drafts: %w", err)
	}
	defer rows.Close()
	out := make([]model.Draft, 0)
	for rows.Next() {
		d, err := scanDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// GetDraft 按 id 读取草稿。
func (s *Store) GetDraft(ctx context.Context, id int64) (model.Draft, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, title, prompt, COALESCE(template_id, ''), config, created_at
		FROM atoms_drafts WHERE id = $1`, id)
	d, err := scanDraft(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// DeleteDraft 删除草稿。
func (s *Store) DeleteDraft(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM atoms_drafts WHERE id = $1`, id)
	if err != nil {
		return false, fmt.Errorf("delete draft: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

func scanDraft(row pgx.Row) (model.Draft, error) {
	var d model.Draft
	var cfg []byte
	err := row.Scan(&d.ID, &d.Title, &d.Prompt, &d.TemplateID, &cfg, &d.CreatedAt)
	if err != nil {
		return d, err
	}
	if len(cfg) > 0 {
		d.Config = json.RawMessage(cfg)
	} else {
		d.Config = json.RawMessage("{}")
	}
	return d, nil
}

// ---- 对话会话与记录（兼容 /api/chat/conversations）

// CreateConversation 新建会话。
func (s *Store) CreateConversation(ctx context.Context, id, owner, title string, contextData []byte) (model.Conversation, error) {
	if len(contextData) == 0 {
		contextData = []byte("{}")
	}
	var c model.Conversation
	var ctxRaw []byte
	err := s.pool.QueryRow(ctx, `
		INSERT INTO adp_chat_conversations (id, owner, title, context_data, created_at, updated_at)
		VALUES ($1, $2, $3, $4, now(), now())
		RETURNING id, owner, title, context_data, created_at, updated_at`,
		id, owner, title, contextData).Scan(&c.ID, &c.Owner, &c.Title, &ctxRaw, &c.CreatedAt, &c.UpdatedAt)
	if err != nil {
		return c, fmt.Errorf("create conversation: %w", err)
	}
	c.ContextData = ctxRaw
	return c, nil
}

// GetConversation 按 id 查询会话。
func (s *Store) GetConversation(ctx context.Context, id string) (model.Conversation, error) {
	var c model.Conversation
	var ctxRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT id, owner, title, context_data, created_at, updated_at
		FROM adp_chat_conversations WHERE id = $1`, id).
		Scan(&c.ID, &c.Owner, &c.Title, &ctxRaw, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	c.ContextData = ctxRaw
	return c, nil
}

// TouchConversation 更新会话最近活跃时间并可选更新上下文。
func (s *Store) TouchConversation(ctx context.Context, id string, contextData []byte) error {
	if len(contextData) > 0 {
		_, err := s.pool.Exec(ctx, `UPDATE adp_chat_conversations SET updated_at = now(), context_data = $2 WHERE id = $1`, id, contextData)
		return err
	}
	_, err := s.pool.Exec(ctx, `UPDATE adp_chat_conversations SET updated_at = now() WHERE id = $1`, id)
	return err
}

// ListConversations 查询某访客的会话列表。
func (s *Store) ListConversations(ctx context.Context, owner string) ([]model.Conversation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, owner, title, context_data, created_at, updated_at
		FROM adp_chat_conversations
		WHERE owner = $1
		ORDER BY updated_at DESC
		LIMIT 200`, owner)
	if err != nil {
		return nil, fmt.Errorf("list conversations: %w", err)
	}
	defer rows.Close()
	out := make([]model.Conversation, 0)
	for rows.Next() {
		var c model.Conversation
		var ctxRaw []byte
		if err := rows.Scan(&c.ID, &c.Owner, &c.Title, &ctxRaw, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.ContextData = ctxRaw
		out = append(out, c)
	}
	return out, rows.Err()
}

// DeleteConversation 删除会话及其消息记录。
func (s *Store) DeleteConversation(ctx context.Context, id string) error {
	if _, err := s.pool.Exec(ctx, `DELETE FROM adp_chat_records WHERE conversation_id = $1`, id); err != nil {
		return fmt.Errorf("delete records: %w", err)
	}
	if _, err := s.pool.Exec(ctx, `DELETE FROM adp_chat_conversations WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete conversation: %w", err)
	}
	return nil
}

// AddChatRecords 批量写入消息记录（data 为 ADP Record JSON）。
func (s *Store) AddChatRecords(ctx context.Context, convID, owner string, records []model.ChatRecord) error {
	for _, r := range records {
		if len(r.Data) == 0 {
			continue
		}
		if _, err := s.pool.Exec(ctx, `
			INSERT INTO adp_chat_records (conversation_id, owner, role, data, created_at)
			VALUES ($1, $2, $3, $4, now())`,
			convID, owner, r.Role, []byte(r.Data)); err != nil {
			return fmt.Errorf("insert chat record: %w", err)
		}
	}
	return nil
}

// ListChatRecords 按写入顺序返回会话的消息记录（原始 JSON）。
func (s *Store) ListChatRecords(ctx context.Context, convID string) ([]json.RawMessage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT data FROM adp_chat_records
		WHERE conversation_id = $1
		ORDER BY id ASC
		LIMIT 1000`, convID)
	if err != nil {
		return nil, fmt.Errorf("list chat records: %w", err)
	}
	defer rows.Close()
	out := make([]json.RawMessage, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		out = append(out, json.RawMessage(raw))
	}
	return out, rows.Err()
}
