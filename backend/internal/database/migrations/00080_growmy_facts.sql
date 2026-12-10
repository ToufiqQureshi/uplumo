-- +goose Up
-- What GrowMy knows about a website's business: the owner's answers to its
-- questions and the facts GrowMy saved from the chat. Every chat answer
-- reads them, so the list is bounded (30 per website, 300 characters each).
CREATE TABLE go_rifza_facts (
    id text PRIMARY KEY,
    -- Insertion order, for a stable list even when two facts share a time.
    seq bigint GENERATED ALWAYS AS IDENTITY,
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    topic text NOT NULL CHECK (topic IN ('business', 'audience', 'competitors', 'pages', 'conversion', 'other')),
    fact text NOT NULL CHECK (char_length(fact) BETWEEN 1 AND 300),
    -- 'owner' (typed on the screen) or 'growmy' (saved from the chat).
    source text NOT NULL CHECK (source IN ('owner', 'growmy')),
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX go_rifza_facts_project_idx ON go_rifza_facts (organization_id, project_id, seq);

ALTER TABLE go_rifza_facts ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_rifza_facts FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_rifza_facts FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_rifza_facts;
