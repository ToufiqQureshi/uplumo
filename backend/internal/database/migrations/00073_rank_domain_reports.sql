-- +goose Up
-- The Day-1 domain report of a tracked domain: Labs ranked keywords, a
-- 12-month history and competitors, bought once and kept 30 days. One row per
-- config; status 'pending' is the claim that stops a double click buying twice.
CREATE TABLE go_rank_domain_reports (
    config_id text PRIMARY KEY REFERENCES go_rank_tracking_configs (id) ON DELETE CASCADE,
    project_id text NOT NULL,
    domain text NOT NULL,
    location_code integer NOT NULL,
    language_code text NOT NULL,
    status text NOT NULL CHECK (status IN ('pending', 'ready', 'failed')),
    payload jsonb,
    error_message text,
    started_at timestamptz NOT NULL DEFAULT now(),
    fetched_at timestamptz
);
ALTER TABLE go_rank_domain_reports ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE go_rank_domain_reports;
