-- +goose Up
-- One saved plagiarism check per website and text: the same text checked
-- again within a week is answered from here, free.
CREATE TABLE go_plagiarism_checks (
    organization_id text NOT NULL REFERENCES organization (id) ON DELETE CASCADE,
    project_id text NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    text_hash text NOT NULL,
    result jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, text_hash)
);

ALTER TABLE go_plagiarism_checks ENABLE ROW LEVEL SECURITY;

-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_plagiarism_checks FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_plagiarism_checks;
