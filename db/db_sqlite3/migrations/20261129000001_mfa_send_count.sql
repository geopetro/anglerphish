-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE mfa_codes ADD COLUMN send_count INTEGER NOT NULL DEFAULT 0;
DELETE FROM mfa_codes WHERE id NOT IN (SELECT MAX(id) FROM mfa_codes GROUP BY r_id);
CREATE UNIQUE INDEX idx_mfa_codes_rid_unique ON mfa_codes(r_id);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
-- The bundled SQLite (3.31) cannot DROP COLUMN, so send_count is left in place
DROP INDEX IF EXISTS idx_mfa_codes_rid_unique;
