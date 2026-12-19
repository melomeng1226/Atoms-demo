-- 兼容旧前端所需：草稿表与对话会话/消息记录表
CREATE TABLE IF NOT EXISTS atoms_drafts (
  id SERIAL PRIMARY KEY,
  title TEXT NOT NULL,
  prompt TEXT NOT NULL,
  template_id TEXT,
  config JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_atoms_drafts_created ON atoms_drafts (created_at DESC);

CREATE TABLE IF NOT EXISTS adp_chat_conversations (
  id TEXT PRIMARY KEY,
  owner TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  context_data JSONB NOT NULL DEFAULT '{}'::jsonb,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
ALTER TABLE adp_chat_conversations ADD COLUMN IF NOT EXISTS context_data JSONB NOT NULL DEFAULT '{}'::jsonb;
CREATE INDEX IF NOT EXISTS idx_adp_chat_conversations_owner ON adp_chat_conversations (owner, updated_at DESC);

CREATE TABLE IF NOT EXISTS adp_chat_records (
  id BIGSERIAL PRIMARY KEY,
  conversation_id TEXT NOT NULL,
  owner TEXT NOT NULL,
  role TEXT NOT NULL DEFAULT '',
  data JSONB NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_adp_chat_records_conversation ON adp_chat_records (conversation_id, id);
