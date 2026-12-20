-- +goose Up
-- Applications candidates send from the careers page, CV included. Staff read
-- them in the staff console; nothing else reads this table.
CREATE TABLE go_job_applications (
 id text PRIMARY KEY,
 role text NOT NULL CHECK (char_length(role) BETWEEN 1 AND 80),
 role_title text NOT NULL CHECK (char_length(role_title) BETWEEN 1 AND 200),
 name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
 email text NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
 phone text NOT NULL CHECK (char_length(phone) BETWEEN 10 AND 30),
 city text NOT NULL CHECK (char_length(city) BETWEEN 1 AND 100),
 experience_years integer NOT NULL CHECK (experience_years BETWEEN 0 AND 50),
 links text NOT NULL DEFAULT '' CHECK (char_length(links) <= 500),
 note text NOT NULL CHECK (char_length(note) BETWEEN 20 AND 3000),
 cv bytea NOT NULL CHECK (octet_length(cv) BETWEEN 5 AND 5242880),
 status text NOT NULL DEFAULT 'new' CHECK (status IN ('new','shortlisted','rejected','hired')),
 status_changed_at timestamptz,
 status_changed_by text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now()
);
-- One application per email per role.
CREATE UNIQUE INDEX go_job_applications_email_role ON go_job_applications(lower(email),role);
CREATE INDEX go_job_applications_created ON go_job_applications(created_at DESC);
ALTER TABLE go_job_applications ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE go_job_applications FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
 FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
  EXECUTE format('REVOKE ALL ON TABLE go_job_applications FROM %I',client_role);
 END LOOP;
END $$;
-- +goose StatementEnd
-- +goose Down
DROP TABLE go_job_applications;
