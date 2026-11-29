-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
CREATE TABLE teams (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(255) NOT NULL UNIQUE,
    is_default BOOLEAN NOT NULL DEFAULT 0,
    created_date DATETIME DEFAULT CURRENT_TIMESTAMP,
    modified_date DATETIME DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE team_members (
    team_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    role VARCHAR(32) NOT NULL DEFAULT 'operator',
    PRIMARY KEY (team_id, user_id)
);

INSERT INTO teams (name, is_default) VALUES ('Default', 1);

ALTER TABLE campaigns ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_campaigns_team_id ON campaigns (team_id);
ALTER TABLE campaign_sets ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_campaign_sets_team_id ON campaign_sets (team_id);
ALTER TABLE draft_campaigns ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_draft_campaigns_team_id ON draft_campaigns (team_id);
ALTER TABLE draft_campaign_sets ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_draft_campaign_sets_team_id ON draft_campaign_sets (team_id);
ALTER TABLE results ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_results_team_id ON results (team_id);
ALTER TABLE mail_logs ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_mail_logs_team_id ON mail_logs (team_id);
ALTER TABLE sms_logs ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_sms_logs_team_id ON sms_logs (team_id);
ALTER TABLE email_requests ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_email_requests_team_id ON email_requests (team_id);
ALTER TABLE sms_requests ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_sms_requests_team_id ON sms_requests (team_id);
ALTER TABLE `groups` ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_groups_team_id ON `groups` (team_id);
ALTER TABLE templates ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_templates_team_id ON templates (team_id);
ALTER TABLE sms_templates ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_sms_templates_team_id ON sms_templates (team_id);
ALTER TABLE pages ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_pages_team_id ON pages (team_id);
ALTER TABLE smtp ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_smtp_team_id ON smtp (team_id);
ALTER TABLE sms_profiles ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_sms_profiles_team_id ON sms_profiles (team_id);
ALTER TABLE url_templates ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_url_templates_team_id ON url_templates (team_id);
ALTER TABLE qr_codes ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_qr_codes_team_id ON qr_codes (team_id);
ALTER TABLE imap ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_imap_team_id ON imap (team_id);
ALTER TABLE non_campaign_reports ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_non_campaign_reports_team_id ON non_campaign_reports (team_id);
ALTER TABLE reports ADD COLUMN team_id BIGINT NOT NULL DEFAULT 0;
CREATE INDEX idx_reports_team_id ON reports (team_id);

UPDATE campaigns SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE campaign_sets SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE draft_campaigns SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE draft_campaign_sets SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE results SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE mail_logs SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE sms_logs SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE email_requests SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE sms_requests SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE `groups` SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE templates SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE sms_templates SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE pages SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE smtp SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE sms_profiles SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE url_templates SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE is_preset = 0 AND user_id IN (SELECT id FROM users);
UPDATE qr_codes SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE imap SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE non_campaign_reports SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);
UPDATE reports SET team_id = (SELECT id FROM teams WHERE is_default = 1) WHERE user_id IN (SELECT id FROM users);

INSERT INTO team_members (team_id, user_id, role)
SELECT d.id, u.id, 'operator' FROM users u JOIN roles r ON r.id = u.role_id, teams d
WHERE d.is_default = 1 AND r.slug <> 'admin';

ALTER TABLE campaigns ADD COLUMN launched_by BIGINT NOT NULL DEFAULT 0;
UPDATE campaigns SET launched_by = user_id;

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
ALTER TABLE campaigns DROP COLUMN launched_by;
DROP INDEX idx_campaigns_team_id ON campaigns;
ALTER TABLE campaigns DROP COLUMN team_id;
DROP INDEX idx_campaign_sets_team_id ON campaign_sets;
ALTER TABLE campaign_sets DROP COLUMN team_id;
DROP INDEX idx_draft_campaigns_team_id ON draft_campaigns;
ALTER TABLE draft_campaigns DROP COLUMN team_id;
DROP INDEX idx_draft_campaign_sets_team_id ON draft_campaign_sets;
ALTER TABLE draft_campaign_sets DROP COLUMN team_id;
DROP INDEX idx_results_team_id ON results;
ALTER TABLE results DROP COLUMN team_id;
DROP INDEX idx_mail_logs_team_id ON mail_logs;
ALTER TABLE mail_logs DROP COLUMN team_id;
DROP INDEX idx_sms_logs_team_id ON sms_logs;
ALTER TABLE sms_logs DROP COLUMN team_id;
DROP INDEX idx_email_requests_team_id ON email_requests;
ALTER TABLE email_requests DROP COLUMN team_id;
DROP INDEX idx_sms_requests_team_id ON sms_requests;
ALTER TABLE sms_requests DROP COLUMN team_id;
DROP INDEX idx_groups_team_id ON `groups`;
ALTER TABLE `groups` DROP COLUMN team_id;
DROP INDEX idx_templates_team_id ON templates;
ALTER TABLE templates DROP COLUMN team_id;
DROP INDEX idx_sms_templates_team_id ON sms_templates;
ALTER TABLE sms_templates DROP COLUMN team_id;
DROP INDEX idx_pages_team_id ON pages;
ALTER TABLE pages DROP COLUMN team_id;
DROP INDEX idx_smtp_team_id ON smtp;
ALTER TABLE smtp DROP COLUMN team_id;
DROP INDEX idx_sms_profiles_team_id ON sms_profiles;
ALTER TABLE sms_profiles DROP COLUMN team_id;
DROP INDEX idx_url_templates_team_id ON url_templates;
ALTER TABLE url_templates DROP COLUMN team_id;
DROP INDEX idx_qr_codes_team_id ON qr_codes;
ALTER TABLE qr_codes DROP COLUMN team_id;
DROP INDEX idx_imap_team_id ON imap;
ALTER TABLE imap DROP COLUMN team_id;
DROP INDEX idx_non_campaign_reports_team_id ON non_campaign_reports;
ALTER TABLE non_campaign_reports DROP COLUMN team_id;
DROP INDEX idx_reports_team_id ON reports;
ALTER TABLE reports DROP COLUMN team_id;
DROP TABLE team_members;
DROP TABLE teams;
