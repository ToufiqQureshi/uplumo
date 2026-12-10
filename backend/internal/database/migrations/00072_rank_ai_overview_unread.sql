-- +goose Up
-- Before this release an AI Overview Google loaded asynchronously (no sources
-- returned) was stored as "not cited". Its citation is unknown: clear it so the
-- screen says "sources not readable" instead.
UPDATE go_rank_snapshots
SET ai_overview = NULL
WHERE ai_overview = '{"cited": false, "sources": []}'::jsonb
  AND checked_at < '2026-12-08';

-- +goose Down
SELECT 1;
