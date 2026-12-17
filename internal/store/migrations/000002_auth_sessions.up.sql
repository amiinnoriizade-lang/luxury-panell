BEGIN;
CREATE TABLE IF NOT EXISTS admin_sessions (
    id UUID PRIMARY KEY,
    administrator_id UUID NOT NULL REFERENCES administrators(id) ON DELETE CASCADE,
    token_hash BYTEA NOT NULL UNIQUE,
    csrf_hash BYTEA NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_sessions_expiry ON admin_sessions(expires_at);
CREATE INDEX IF NOT EXISTS idx_api_tokens_admin_created ON api_tokens(administrator_id, created_at DESC);
COMMIT;
