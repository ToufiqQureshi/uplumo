-- +goose Up
CREATE TABLE go_audit_issues_ignored (
    id text PRIMARY KEY,
    project_id text NOT NULL,
    issue_type text NOT NULL,
    page_url text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    created_by text,
    UNIQUE (project_id, issue_type, page_url)
);

CREATE INDEX go_audit_issues_ignored_project_idx ON go_audit_issues_ignored (project_id);
CREATE INDEX go_audit_issues_ignored_lookup_idx ON go_audit_issues_ignored (project_id, issue_type, page_url);

-- +goose Down
DROP TABLE IF EXISTS go_audit_issues_ignored;
