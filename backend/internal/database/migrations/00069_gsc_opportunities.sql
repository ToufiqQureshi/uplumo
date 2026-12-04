-- +goose Up
-- Weekly SEO opportunities: a per-website schedule (off until the owner turns
-- it on), one run per website per ISO week, the opportunities each run picked,
-- a once-ever free-run ledger and a seven day cache of bought enrichment.

CREATE TABLE go_opportunity_schedules (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    enabled boolean NOT NULL DEFAULT false,
    -- 0 = Sunday ... 6 = Saturday, in UTC.
    weekday smallint NOT NULL DEFAULT 1 CHECK (weekday BETWEEN 0 AND 6),
    -- The ISO week ('2026-W49') that must not start another scheduled run: set
    -- when the schedule is switched on or moved to a day this week already
    -- reached, so turning it on never charges at once.
    skip_week text,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- UNIQUE (project_id, week) is the claim: whoever inserts the row owns the
-- week, so two server replicas never run the same website twice.
CREATE TABLE go_opportunity_runs (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    week text NOT NULL,
    trigger text NOT NULL CHECK (trigger IN ('schedule', 'free_button')),
    status text NOT NULL CHECK (status IN ('running', 'completed', 'skipped', 'failed')),
    free boolean NOT NULL DEFAULT false,
    -- The most credits this run could charge, as shown to the customer.
    max_credits integer NOT NULL DEFAULT 0,
    credits_charged integer NOT NULL DEFAULT 0,
    opportunities integer NOT NULL DEFAULT 0,
    skip_reason text NOT NULL DEFAULT '',
    error text NOT NULL DEFAULT '',
    started_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    UNIQUE (project_id, week)
);

CREATE INDEX go_opportunity_runs_org_idx ON go_opportunity_runs (organization_id, project_id, started_at DESC);

-- A website gets one free run ever. Keyed by the organization and the site's
-- address, not the project id, so deleting a project and creating it again
-- with the same domain does not give another one.
CREATE TABLE go_opportunity_free_runs (
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    site_key text NOT NULL,
    run_id text NOT NULL,
    used_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (organization_id, site_key)
);

CREATE TABLE go_opportunities (
    id text PRIMARY KEY,
    run_id text NOT NULL REFERENCES go_opportunity_runs(id) ON DELETE CASCADE,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    kind text NOT NULL,
    query text NOT NULL,
    page text NOT NULL DEFAULT '',
    -- kind plus the search (or the page, for a decaying page): what "the same
    -- opportunity" means when a done or ignored one must not come back.
    dedupe_key text NOT NULL,
    metrics jsonb NOT NULL,
    enrichment jsonb,
    impact_clicks double precision NOT NULL,
    steps jsonb NOT NULL DEFAULT '[]',
    status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'done', 'ignored')),
    status_at timestamptz,
    baseline jsonb,
    -- The Content Editor draft "Write new article" made for this card, so later
    -- clicks reopen it instead of making another.
    draft_id text,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX go_opportunities_project_idx ON go_opportunities (organization_id, project_id, created_at DESC);
CREATE INDEX go_opportunities_run_idx ON go_opportunities (run_id);
CREATE INDEX go_opportunities_settled_idx ON go_opportunities (project_id, dedupe_key, status_at DESC) WHERE status <> 'new';

CREATE TABLE go_opportunity_enrichment_cache (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    keyword text NOT NULL,
    location_code integer NOT NULL,
    language_code text NOT NULL,
    payload jsonb NOT NULL,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, keyword, location_code, language_code)
);

ALTER TABLE go_opportunity_schedules ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_opportunity_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_opportunity_free_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_opportunities ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_opportunity_enrichment_cache ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_opportunity_schedules, go_opportunity_runs, go_opportunity_free_runs, go_opportunities, go_opportunity_enrichment_cache FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_opportunity_schedules, go_opportunity_runs, go_opportunity_free_runs, go_opportunities, go_opportunity_enrichment_cache FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_opportunity_enrichment_cache;
DROP TABLE go_opportunities;
DROP TABLE go_opportunity_free_runs;
DROP TABLE go_opportunity_runs;
DROP TABLE go_opportunity_schedules;
