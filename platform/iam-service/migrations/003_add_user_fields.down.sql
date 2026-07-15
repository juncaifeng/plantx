DROP INDEX IF EXISTS idx_users_status;
DROP INDEX IF EXISTS idx_users_external_id_provider;

ALTER TABLE users
    DROP COLUMN IF EXISTS email,
    DROP COLUMN IF EXISTS display_name,
    DROP COLUMN IF EXISTS status,
    DROP COLUMN IF EXISTS external_id,
    DROP COLUMN IF EXISTS provider;
