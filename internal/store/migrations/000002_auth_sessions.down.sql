BEGIN;
DROP INDEX IF EXISTS idx_api_tokens_admin_created;
DROP INDEX IF EXISTS idx_admin_sessions_expiry;
DROP TABLE IF EXISTS admin_sessions;
COMMIT;
