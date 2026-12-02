-- +goose Up
-- The builder input (period, comparison and layout with the author's own
-- words) a site report was made from, so it can be opened and edited again.
-- NULL for reports written by hand or by an agent.
ALTER TABLE reports ADD COLUMN builder_input jsonb;

-- +goose Down
ALTER TABLE reports DROP COLUMN builder_input;
