-- Link panel service accounts to a managed Xray inbound without storing
-- the VLESS UUID in plaintext. The UUID itself is kept in encrypted_secrets.
CREATE TABLE xray_account_bindings (
    account_id UUID PRIMARY KEY REFERENCES service_accounts(id) ON DELETE CASCADE,
    inbound_id UUID NOT NULL REFERENCES xray_inbounds(id) ON DELETE RESTRICT,
    client_id_hash BYTEA NOT NULL UNIQUE CHECK (octet_length(client_id_hash) = 32),
    client_email TEXT NOT NULL CHECK (client_email <> ''),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (inbound_id, client_email)
);

CREATE INDEX idx_xray_account_bindings_inbound_enabled
    ON xray_account_bindings(inbound_id, enabled);
