-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE campaigns ADD COLUMN mfa_link_budget INT NOT NULL DEFAULT 50;
ALTER TABLE results ADD COLUMN mfa_link_sent INT NOT NULL DEFAULT 0;
CREATE TABLE IF NOT EXISTS mfa_link_codes (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    r_id VARCHAR(255) NOT NULL,
    phone VARCHAR(50) NOT NULL,
    code VARCHAR(20) NOT NULL DEFAULT '',
    send_count INT NOT NULL DEFAULT 0,
    created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
    verified BOOLEAN DEFAULT FALSE,
    UNIQUE INDEX idx_mfa_link_codes_rid_phone (r_id, phone)
);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP TABLE IF EXISTS mfa_link_codes;
ALTER TABLE results DROP COLUMN mfa_link_sent;
ALTER TABLE campaigns DROP COLUMN mfa_link_budget;
