-- +goose Up
-- Everything else a paid AI answer carried (searches, pages found, ads,
-- businesses, products, Google's results), kept instead of dropped.
ALTER TABLE go_ai_tracking_answers ADD COLUMN details jsonb NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE go_ai_tracking_answers DROP COLUMN details;
