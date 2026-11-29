-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE campaigns ADD COLUMN mfa_link_budget INTEGER NOT NULL DEFAULT 50;
ALTER TABLE results ADD COLUMN mfa_link_sent INTEGER NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS mfa_link_codes (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    r_id VARCHAR(255) NOT NULL,
    phone VARCHAR(50) NOT NULL,
    code VARCHAR(20) NOT NULL DEFAULT '',
    send_count INTEGER NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    verified BOOLEAN DEFAULT 0
);
CREATE UNIQUE INDEX idx_mfa_link_codes_rid_phone ON mfa_link_codes(r_id, phone);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
-- The bundled SQLite (3.31) cannot DROP COLUMN, so the two added columns are left in place
DROP INDEX IF EXISTS idx_mfa_link_codes_rid_phone;
DROP TABLE IF EXISTS mfa_link_codes;
