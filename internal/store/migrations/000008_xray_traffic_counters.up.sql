-- Durable per-account Xray counter baselines. This prevents double counting
-- across polling cycles and preserves the baseline across panel restarts.
CREATE TABLE xray_traffic_counters (
    account_id UUID PRIMARY KEY REFERENCES xray_account_bindings(account_id) ON DELETE CASCADE,
    upload_bytes BIGINT NOT NULL CHECK (upload_bytes >= 0),
    download_bytes BIGINT NOT NULL CHECK (download_bytes >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
