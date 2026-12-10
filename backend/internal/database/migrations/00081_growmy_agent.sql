-- +goose Up
-- GrowMy's weekly report for a website: the brief, explained by the model
-- once per ISO week. The unique (project, week) row is the claim, so two
-- server replicas or two clicks never pay for the same week twice.
CREATE TABLE go_growmy_reports (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    week text NOT NULL,
    -- 'job' (the weekly run) or 'owner' (the Write report button).
    trigger text NOT NULL CHECK (trigger IN ('job', 'owner')),
    status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'ready', 'failed')),
    report jsonb,
    credits bigint NOT NULL DEFAULT 0,
    error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE UNIQUE INDEX go_growmy_reports_week_idx ON go_growmy_reports (project_id, week);
CREATE INDEX go_growmy_reports_project_idx ON go_growmy_reports (organization_id, project_id, created_at DESC);

-- Work GrowMy proposes and the owner approves: today a site audit. One open
-- proposal per kind per website.
CREATE TABLE go_growmy_tasks (
    id text PRIMARY KEY,
    -- Creation order, for a stable list even when two tasks share a time.
    seq bigint GENERATED ALWAYS AS IDENTITY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('site_audit')),
    status text NOT NULL DEFAULT 'proposed' CHECK (status IN ('proposed', 'running', 'done', 'failed', 'dismissed')),
    reason text NOT NULL DEFAULT '',
    -- The work it started, such as the audit id.
    ref_id text NOT NULL DEFAULT '',
    error text NOT NULL DEFAULT '',
    approved_by text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX go_growmy_tasks_open_idx ON go_growmy_tasks (project_id, kind) WHERE status IN ('proposed', 'running');
CREATE INDEX go_growmy_tasks_project_idx ON go_growmy_tasks (organization_id, project_id, seq DESC);

ALTER TABLE go_growmy_reports ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_growmy_tasks ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_growmy_reports, go_growmy_tasks FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_growmy_reports, go_growmy_tasks FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_growmy_tasks;
DROP TABLE go_growmy_reports;
