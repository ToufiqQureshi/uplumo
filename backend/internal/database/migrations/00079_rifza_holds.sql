-- +goose Up
-- One row per paid call Rifza makes on its own credits: the credits set
-- aside before the call and, once it settles, the credits it really cost.
-- A hold left open by a crash is given back after an hour.
CREATE TABLE go_rifza_holds (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    feature text NOT NULL,
    endpoint text NOT NULL DEFAULT '',
    held_credits bigint NOT NULL CHECK (held_credits > 0),
    charged_credits bigint CHECK (charged_credits >= 0),
    status text NOT NULL DEFAULT 'held' CHECK (status IN ('held', 'settled', 'released')),
    created_at timestamptz NOT NULL DEFAULT now(),
    settled_at timestamptz
);

CREATE INDEX go_rifza_holds_open_idx ON go_rifza_holds (created_at) WHERE status = 'held';
CREATE INDEX go_rifza_holds_org_idx ON go_rifza_holds (organization_id, created_at DESC);

-- One row per question asked to Rifza on a website and its answer. The
-- browser's idempotency key makes a double click or a retry return the same
-- answer instead of paying for a second one.
CREATE TABLE go_rifza_turns (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    idempotency_key text NOT NULL,
    asked_by text NOT NULL,
    question text NOT NULL,
    answer text NOT NULL DEFAULT '',
    -- The tools Rifza used for this answer, by name, for the screen.
    tools text[] NOT NULL DEFAULT '{}',
    credits bigint NOT NULL DEFAULT 0,
    -- 'rifza' (add-on credits) or 'workspace' (the plan's, after a yes).
    funded_by text NOT NULL CHECK (funded_by IN ('rifza', 'workspace')),
    status text NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed')),
    error text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz
);

CREATE UNIQUE INDEX go_rifza_turns_key_idx ON go_rifza_turns (project_id, idempotency_key);
CREATE INDEX go_rifza_turns_project_idx ON go_rifza_turns (organization_id, project_id, created_at DESC);

ALTER TABLE go_rifza_holds ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_rifza_turns ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_rifza_holds, go_rifza_turns FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_rifza_holds, go_rifza_turns FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_rifza_turns;
DROP TABLE go_rifza_holds;
