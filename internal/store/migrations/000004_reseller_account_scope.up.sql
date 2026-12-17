-- Reseller ownership is explicit and nullable: NULL means platform-owned.
-- Every account API must filter reseller-owned rows by the authenticated
-- reseller_admin_id; protocol instances inherit scope through account_id.

ALTER TABLE service_accounts
    ADD COLUMN IF NOT EXISTS reseller_admin_id UUID
    REFERENCES administrators(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_accounts_reseller_expiry
    ON service_accounts(reseller_admin_id, expires_at)
    WHERE reseller_admin_id IS NOT NULL;
