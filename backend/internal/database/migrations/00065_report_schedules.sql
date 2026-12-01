-- +goose Up
-- One monthly emailed client report per project. The layout is the builder's
-- layout at the time the schedule was saved.
CREATE TABLE go_report_schedules (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    layout jsonb NOT NULL,
    title_prefix text NOT NULL,
    recipients text[] NOT NULL CHECK (cardinality(recipients) BETWEEN 1 AND 5),
    reply_to text NOT NULL,
    created_by_user_id text NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    -- When the schedule last became active. A month is only sent when the
    -- schedule was active before its send date, so saving a schedule never
    -- emails last month at once.
    active_since timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (project_id)
);

-- One row per schedule and reported month: UNIQUE makes sure a month is built
-- and emailed once, even with two server replicas.
CREATE TABLE go_report_schedule_runs (
    id text PRIMARY KEY,
    schedule_id text NOT NULL REFERENCES go_report_schedules(id) ON DELETE CASCADE,
    month date NOT NULL,
    report_id text,
    share_token text,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0,
    last_error text NOT NULL DEFAULT '',
    next_attempt_at timestamptz NOT NULL,
    headlines text[] NOT NULL DEFAULT '{}',
    sent_recipients text[] NOT NULL DEFAULT '{}',
    sent_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (schedule_id, month)
);

CREATE INDEX go_report_schedule_runs_due_idx ON go_report_schedule_runs (next_attempt_at) WHERE status = 'pending';

ALTER TABLE go_report_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_report_schedule_runs ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_report_schedules FROM PUBLIC;
REVOKE ALL ON go_report_schedule_runs FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_report_schedules FROM %I', client_role);
        EXECUTE format('REVOKE ALL ON TABLE go_report_schedule_runs FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_report_schedule_runs;
DROP TABLE go_report_schedules;
