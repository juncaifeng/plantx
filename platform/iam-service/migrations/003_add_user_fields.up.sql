ALTER TABLE users
    ADD COLUMN email         TEXT NOT NULL DEFAULT '',
    ADD COLUMN display_name  TEXT NOT NULL DEFAULT '',
    ADD COLUMN status        TEXT NOT NULL DEFAULT 'ACTIVE',
    ADD COLUMN external_id   TEXT NOT NULL DEFAULT '',
    ADD COLUMN provider      TEXT NOT NULL DEFAULT '';

CREATE INDEX idx_users_external_id_provider ON users(external_id, provider);
CREATE INDEX idx_users_status ON users(status);
