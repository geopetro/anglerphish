-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
ALTER TABLE global_variables RENAME TO global_variables_legacy;
ALTER TABLE non_campaign_stats RENAME TO non_campaign_stats_legacy;

CREATE TABLE global_variables (
    team_id    INTEGER PRIMARY KEY,
    first_name TEXT NOT NULL DEFAULT '',
    last_name  TEXT NOT NULL DEFAULT '',
    email      TEXT NOT NULL DEFAULT '',
    phone      TEXT NOT NULL DEFAULT '',
    position   TEXT NOT NULL DEFAULT '',
    custom     TEXT NOT NULL DEFAULT ''
);

CREATE TABLE non_campaign_stats (
    team_id          INTEGER PRIMARY KEY,
    report_count     INTEGER NOT NULL DEFAULT 0,
    last_reported_at TIMESTAMP DEFAULT NULL
);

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
