-- +goose Up
-- Google's AI Overview from the SERP a rank check already paid for: whether it
-- cites the tracked domain and which pages it cites. NULL means the SERP had
-- no AI Overview, or the snapshot is older than this column.
ALTER TABLE go_rank_snapshots
    ADD COLUMN ai_overview jsonb;

-- +goose Down
ALTER TABLE go_rank_snapshots
    DROP COLUMN ai_overview;
