-- +goose Up
-- Report designs an agency saves once and reuses for every client: pages,
-- widgets and theme. The report itself is still stored in reports.
CREATE TABLE go_report_layouts (
    id text PRIMARY KEY,
    organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
    name text NOT NULL,
    layout jsonb NOT NULL,
    created_by_user_id text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (organization_id, name)
);

CREATE INDEX go_report_layouts_org_updated_idx ON go_report_layouts (organization_id, updated_at DESC);

ALTER TABLE go_report_layouts ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_report_layouts FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_report_layouts FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_report_layouts;
