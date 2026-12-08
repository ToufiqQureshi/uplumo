-- +goose Up
-- Google's Maps (local) pack from the SERP a rank check already paid for: the
-- tracked domain's position in it and the first few businesses. NULL means the
-- SERP had no Maps pack, or the snapshot is older than this column.
ALTER TABLE go_rank_snapshots
    ADD COLUMN map_pack jsonb;

-- +goose Down
ALTER TABLE go_rank_snapshots
    DROP COLUMN map_pack;
