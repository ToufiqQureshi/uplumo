-- +goose Up
-- Fix-it: a project's website connected on a platform (Webflow, Wix,
-- Shopify) with the customer's token encrypted, and every title or
-- description Uplumo changed there, with the value it replaced so it can be
-- undone. Calls go to the customer's own platform account: nothing here is
-- billed to Uplumo or charges credits.

CREATE TABLE go_site_fix_connections (
    project_id text PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    platform text NOT NULL CHECK (platform IN ('webflow', 'wix', 'shopify')),
    site_id text NOT NULL,
    site_name text NOT NULL DEFAULT '',
    site_url text NOT NULL DEFAULT '',
    secret_ciphertext text NOT NULL,
    connected_by text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE go_site_fixes (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    platform text NOT NULL,
    site_id text NOT NULL,
    page_id text NOT NULL,
    page_path text NOT NULL DEFAULT '',
    field text NOT NULL CHECK (field IN ('title', 'description')),
    old_value text NOT NULL,
    new_value text NOT NULL,
    status text NOT NULL CHECK (status IN ('applied', 'undone')),
    applied_by text NOT NULL DEFAULT '',
    applied_at timestamptz NOT NULL DEFAULT now(),
    undone_at timestamptz
);

CREATE INDEX go_site_fixes_project_idx ON go_site_fixes (organization_id, project_id, applied_at DESC);

ALTER TABLE go_site_fix_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_site_fixes ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_site_fix_connections, go_site_fixes FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_site_fix_connections, go_site_fixes FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE IF EXISTS go_site_fixes;
DROP TABLE IF EXISTS go_site_fix_connections;
