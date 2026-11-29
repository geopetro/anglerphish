-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE mfa_codes ADD COLUMN send_count INT NOT NULL DEFAULT 0;
DELETE older FROM mfa_codes older JOIN mfa_codes newer ON older.r_id = newer.r_id AND older.id < newer.id;
CREATE UNIQUE INDEX idx_mfa_codes_rid_unique ON mfa_codes(r_id);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP INDEX idx_mfa_codes_rid_unique ON mfa_codes;
ALTER TABLE mfa_codes DROP COLUMN send_count;
