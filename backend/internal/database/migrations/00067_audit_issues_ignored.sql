-- +goose Up
CREATE TABLE go_audit_issues_ignored (
    id text PRIMARY KEY,
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    issue_type text NOT NULL,
    page_url text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text,
    UNIQUE (project_id, issue_type, page_url)
);

-- The unique key already indexes (project_id, issue_type, page_url).
-- The server reaches this table with its own role; clients never do.
ALTER TABLE go_audit_issues_ignored ENABLE ROW LEVEL SECURITY;

-- +goose Down
DROP TABLE IF EXISTS go_audit_issues_ignored;
