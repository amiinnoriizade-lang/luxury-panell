-- Encrypted secret vault. Application-layer AES-256-GCM encryption is mandatory.
-- The master key is never stored in PostgreSQL.
CREATE TABLE encrypted_secrets (
    id UUID PRIMARY KEY,
    owner_admin_id UUID REFERENCES administrators(id) ON DELETE SET NULL,
    resource_type TEXT NOT NULL CHECK (resource_type <> ''),
    resource_id TEXT NOT NULL CHECK (resource_id <> ''),
    field_name TEXT NOT NULL CHECK (field_name <> ''),
    key_version SMALLINT NOT NULL DEFAULT 1 CHECK (key_version = 1),
    nonce BYTEA NOT NULL CHECK (octet_length(nonce) = 12),
    ciphertext BYTEA NOT NULL CHECK (octet_length(ciphertext) >= 16),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (resource_type, resource_id, field_name)
);
CREATE INDEX idx_encrypted_secrets_owner ON encrypted_secrets(owner_admin_id);
