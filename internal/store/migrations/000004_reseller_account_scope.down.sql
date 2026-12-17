BEGIN;

DROP INDEX IF EXISTS idx_accounts_reseller_expiry;
ALTER TABLE service_accounts
    DROP COLUMN IF EXISTS reseller_admin_id;

COMMIT;
