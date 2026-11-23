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

-- +goose Down
DROP TABLE go_report_layouts;
