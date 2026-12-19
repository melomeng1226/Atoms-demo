-- 站点演示登录：账号口令与登录会话（仅存加盐哈希，不存明文）
CREATE TABLE IF NOT EXISTS auth_users (
  username TEXT PRIMARY KEY,
  password_hash TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS auth_sessions (
  token_hash TEXT PRIMARY KEY,
  username TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_auth_sessions_expires ON auth_sessions (expires_at);

-- 演示账号（口令只存 PBKDF2 加盐哈希）
INSERT INTO auth_users (username, password_hash) VALUES ('100000000', 'pbkdf2_sha256$200000$c095c05c3f483dde1e3464a0f9786a1d$5020ecd725a21e09c4adf9d3a3a2f2ae393a3598841a88bf602a875e28a1287f')
ON CONFLICT (username) DO NOTHING;
