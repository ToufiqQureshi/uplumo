-- +goose Up
-- Everything else a paid AI answer carried (searches, pages found, ads,
-- businesses, products, Google's results), kept instead of dropped.
ALTER TABLE go_ai_tracking_answers ADD COLUMN details jsonb NOT NULL DEFAULT '{}';
-- Credits returned for answers the provider accepted (and billed) but never
-- delivered. NULL until the run's refund is decided, so it happens once.
ALTER TABLE go_ai_tracking_runs ADD COLUMN refunded_credits bigint CHECK (refunded_credits >= 0);

-- +goose Down
ALTER TABLE go_ai_tracking_runs DROP COLUMN refunded_credits;
ALTER TABLE go_ai_tracking_answers DROP COLUMN details;
