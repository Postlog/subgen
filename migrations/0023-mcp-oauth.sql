-- 0021-mcp-oauth.sql — OAuth 2.1 authorization server tables for MCP clients.
-- Stores only SHA-256 hashes of client secrets, authorization codes, and refresh tokens.

CREATE TABLE IF NOT EXISTS mcp_oauth_clients (
  client_id                  TEXT PRIMARY KEY,
  client_secret_hash         TEXT NOT NULL DEFAULT '',
  client_name                TEXT NOT NULL DEFAULT '',
  redirect_uris              TEXT NOT NULL,
  token_endpoint_auth_method TEXT NOT NULL DEFAULT 'none',
  created_at                 INTEGER NOT NULL,
  last_used_at               INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_clients_unused
  ON mcp_oauth_clients(last_used_at, created_at);

CREATE TABLE IF NOT EXISTS mcp_oauth_codes (
  code_hash      TEXT PRIMARY KEY,
  client_id      TEXT NOT NULL REFERENCES mcp_oauth_clients(client_id) ON DELETE CASCADE,
  redirect_uri   TEXT NOT NULL,
  code_challenge TEXT NOT NULL,
  resource       TEXT NOT NULL,
  scope          TEXT NOT NULL,
  family_id      TEXT NOT NULL DEFAULT '',
  expires_at     INTEGER NOT NULL,
  used_at        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_codes_exp ON mcp_oauth_codes(expires_at);

CREATE TABLE IF NOT EXISTS mcp_oauth_tokens (
  token_hash        TEXT PRIMARY KEY,
  family_id         TEXT NOT NULL,
  client_id         TEXT NOT NULL REFERENCES mcp_oauth_clients(client_id) ON DELETE CASCADE,
  cred_epoch        TEXT NOT NULL,
  resource          TEXT NOT NULL,
  scope             TEXT NOT NULL,
  expires_at        INTEGER NOT NULL,
  family_expires_at INTEGER NOT NULL,
  revoked_at        INTEGER NOT NULL DEFAULT 0,
  replaced_by       TEXT NOT NULL DEFAULT '',
  created_at        INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_tokens_family ON mcp_oauth_tokens(family_id);
CREATE INDEX IF NOT EXISTS idx_mcp_oauth_tokens_exp ON mcp_oauth_tokens(expires_at);
