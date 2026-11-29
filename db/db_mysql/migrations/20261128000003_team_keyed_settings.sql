-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE global_variables RENAME TO global_variables_legacy;
ALTER TABLE non_campaign_stats RENAME TO non_campaign_stats_legacy;

CREATE TABLE global_variables (
    team_id    BIGINT PRIMARY KEY,
    first_name VARCHAR(255) NOT NULL DEFAULT '',
    last_name  VARCHAR(255) NOT NULL DEFAULT '',
    email      VARCHAR(255) NOT NULL DEFAULT '',
    phone      VARCHAR(255) NOT NULL DEFAULT '',
    position   VARCHAR(255) NOT NULL DEFAULT '',
    custom     TEXT NOT NULL
);

CREATE TABLE non_campaign_stats (
    team_id          BIGINT NOT NULL,
    report_count     INT NOT NULL DEFAULT 0,
    last_reported_at DATETIME DEFAULT NULL,
    PRIMARY KEY (team_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

INSERT INTO non_campaign_stats (team_id, report_count, last_reported_at)
SELECT t.id, s.c, s.m
FROM teams t, (SELECT SUM(report_count) AS c, MAX(last_reported_at) AS m, COUNT(*) AS n FROM non_campaign_stats_legacy) s
WHERE t.is_default = 1 AND s.n > 0;

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP TABLE IF EXISTS non_campaign_stats;
DROP TABLE IF EXISTS global_variables;
ALTER TABLE non_campaign_stats_legacy RENAME TO non_campaign_stats;
ALTER TABLE global_variables_legacy RENAME TO global_variables;
