-- +goose Up
-- SQL in section 'Up' is executed when this migration is applied
CREATE TABLE campaign_groups (
    campaign_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    PRIMARY KEY (campaign_id, group_id)
);

-- +goose Down
-- SQL section 'Down' is executed when this migration is rolled back
DROP TABLE campaign_groups;
