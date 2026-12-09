-- +goose Up
-- Rifza, the weekly SEO analyst: a per-website schedule (off until the owner
-- turns it on) and the briefs Rifza wrote, one scheduled brief per website per
-- ISO week plus on-demand previews. A brief is built only from data Uplumo
-- already has or can read for free; it never buys provider work.

CREATE TABLE go_analyst_schedules (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    enabled boolean NOT NULL DEFAULT false,
    -- 0 = Sunday ... 6 = Saturday, in UTC.
    weekday smallint NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 0 AND 6),
    recipients text[] NOT NULL DEFAULT '{}',
    reply_to text NOT NULL DEFAULT '',
    created_by_user_id text NOT NULL DEFAULT '',
    -- When the schedule last turned on: a week whose send time passed before
    -- that is never sent late.
    active_since timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX go_analyst_schedules_enabled_idx ON go_analyst_schedules (weekday) WHERE enabled;

CREATE TABLE go_analyst_briefs (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    -- ISO week ('2026-W50') the brief belongs to.
    week text NOT NULL,
    trigger text NOT NULL CHECK (trigger IN ('schedule', 'preview')),
    status text NOT NULL CHECK (status IN ('pending', 'sent', 'skipped', 'failed', 'ready')),
    brief jsonb,
    recipients text[] NOT NULL DEFAULT '{}',
    sent_recipients text[] NOT NULL DEFAULT '{}',
    attempts integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz
);

-- The claim: whoever inserts the scheduled row owns the week, so two server
-- replicas never email the same website twice in one week.
CREATE UNIQUE INDEX go_analyst_briefs_week_idx ON go_analyst_briefs (project_id, week) WHERE trigger = 'schedule';
CREATE INDEX go_analyst_briefs_project_idx ON go_analyst_briefs (organization_id, project_id, created_at DESC);
CREATE INDEX go_analyst_briefs_due_idx ON go_analyst_briefs (next_attempt_at) WHERE status = 'pending';

ALTER TABLE go_analyst_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_analyst_briefs ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_analyst_schedules, go_analyst_briefs FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_analyst_schedules, go_analyst_briefs FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_analyst_briefs;
DROP TABLE go_analyst_schedules;
