-- +goose Up
-- A share link is a read-only, expiring, revocable view of one audit for one
-- role. Only the sha256 of the token is stored; the token is shown once.
CREATE TABLE go_audit_report_shares (
    id text PRIMARY KEY,
    organization_id text NOT NULL,
    project_id text NOT NULL,
    audit_id text NOT NULL REFERENCES go_audits (id) ON DELETE CASCADE,
    role text NOT NULL CHECK (role IN ('developer', 'seo', 'content')),
    token_hash text NOT NULL UNIQUE,
    created_by text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz
);

CREATE INDEX idx_audit_report_shares_audit ON go_audit_report_shares (project_id, audit_id, created_at DESC);
ALTER TABLE go_audit_report_shares ENABLE ROW LEVEL SECURITY;
