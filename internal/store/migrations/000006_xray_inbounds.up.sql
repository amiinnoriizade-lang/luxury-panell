CREATE TABLE xray_inbounds (
    id UUID PRIMARY KEY,
    tag TEXT NOT NULL UNIQUE CHECK (tag <> ''),
    port INTEGER NOT NULL UNIQUE CHECK (port BETWEEN 1 AND 65535),
    transport TEXT NOT NULL CHECK (transport IN ('raw', 'ws', 'grpc')),
    security TEXT NOT NULL CHECK (security IN ('tls', 'reality')),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_xray_inbounds_enabled ON xray_inbounds(enabled, created_at);
