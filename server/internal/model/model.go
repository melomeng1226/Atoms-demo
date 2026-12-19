// Package model 定义接口请求/响应与数据模型。
package model

import (
	"encoding/json"
	"time"
)

// TemplateConfig 是 t_prompt.config 的结构化视图（JSONB）。
// 字段与前端工坊的智能体配置一致。
type TemplateConfig struct {
	Role        string   `json:"role"`
	Tone        string   `json:"tone"`
	Goal        string   `json:"goal,omitempty"`
	Steps       []string `json:"steps"`
	Skills      []string `json:"skills"`
	Constraints []string `json:"constraints"`
	Fallback    string   `json:"fallback"`
	Opening     string   `json:"opening"`
}

// PromptTemplate 对应表 t_prompt 的一行。
type PromptTemplate struct {
	ID          int64          `json:"id"`
	TemplateKey string         `json:"template_key"`
	Name        string         `json:"name"`
	Tag         string         `json:"tag"`
	Summary     string         `json:"summary"`
	Prompt      string         `json:"prompt"`
	Config      TemplateConfig `json:"config"`
	Sort        int            `json:"sort"`
	Status      int            `json:"status"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// CreateTemplateRequest 新建模板（POST /api/templates）。
type CreateTemplateRequest struct {
	TemplateKey string         `json:"template_key"`
	Name        string         `json:"name"`
	Tag         string         `json:"tag"`
	Summary     string         `json:"summary"`
	Prompt      string         `json:"prompt"`
	Config      TemplateConfig `json:"config"`
	Sort        *int           `json:"sort,omitempty"`
	Status      *int           `json:"status,omitempty"`
}

// UpdateTemplateRequest 更新模板（PUT/PATCH /api/templates/{id}），全部字段可选。
type UpdateTemplateRequest struct {
	Name    *string         `json:"name"`
	Tag     *string         `json:"tag"`
	Summary *string         `json:"summary"`
	Prompt  *string         `json:"prompt"`
	Config  *TemplateConfig `json:"config"`
	Sort    *int            `json:"sort"`
	Status  *int            `json:"status"`
}

// ListTemplatesQuery 列表查询参数。
type ListTemplatesQuery struct {
	Tag    string
	Status *int
	Search string
	Page   int
	Size   int
}

// ChatContent 是 ADP chat 消息内容项。
type ChatContent struct {
	Type string `json:"Type"`
	Text string `json:"Text,omitempty"`
}

// ChatRequest 前端 WS 发来的对话请求（客户端 → 服务端）。
type ChatRequest struct {
	Type           string        `json:"type"` // "chat" | "stop" | "ping"
	RequestID      string        `json:"requestId"`
	ConversationID string        `json:"conversationId"`
	Text           string        `json:"text"`
	Prompt         string        `json:"prompt,omitempty"`     // 可选：智能体提示词，与用户输入统一后提交给 ADP
	TemplateID     *int64        `json:"templateId,omitempty"` // 可选：绑定的模板（服务端注入上下文）
	Contents       []ChatContent `json:"contents,omitempty"`   // 兼容：直接给 ADP Contents
}

// WSEvent 服务端推送给前端的事件（服务端 → 客户端，统一 {type, ...} 结构）。
type WSEvent struct {
	Type           string `json:"type"`
	RequestID      string `json:"requestId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
	// chat 事件
	Text  string `json:"text,omitempty"`  // delta / reply 文本
	Delta string `json:"delta,omitempty"` // 文本增量
	// 状态事件
	Status string `json:"status,omitempty"` // ok | error | done | stopped
	Error  string `json:"error,omitempty"`
	// 透传的原始 ADP 事件（Type + 负载），便于前端做完整渲染
	Raw map[string]any `json:"raw,omitempty"`
}

// Draft 对应 atoms_drafts 表（兼容旧前端草稿接口）。
type Draft struct {
	ID         int64           `json:"id"`
	Title      string          `json:"title"`
	Prompt     string          `json:"prompt"`
	TemplateID string          `json:"template_id"`
	Config     json.RawMessage `json:"config"`
	CreatedAt  time.Time       `json:"created_at"`
}

// Conversation 对应 adp_chat_conversations 表。
type Conversation struct {
	ID          string
	Owner       string
	Title       string
	ContextData json.RawMessage
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ChatRecord 对应 adp_chat_records 表。
type ChatRecord struct {
	ID             int64
	ConversationID string
	Owner          string
	Role           string
	Data           json.RawMessage
	CreatedAt      time.Time
}

// ConversationView 兼容前端 HistoryList 使用的 ChatConversation 结构。
type ConversationView struct {
	Id            string `json:"Id"`
	AccountId     string `json:"AccountId"`
	Title         string `json:"Title"`
	CreatedAt     int64  `json:"CreatedAt"`
	LastActiveAt  int64  `json:"LastActiveAt"`
	ApplicationId string `json:"ApplicationId"`
}
