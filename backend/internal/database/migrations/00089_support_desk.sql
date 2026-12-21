-- +goose Up
-- A support report is open until staff close it.
ALTER TABLE go_support_reports
 ADD COLUMN status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
 ADD COLUMN closed_at timestamptz,
 ADD COLUMN closed_by text REFERENCES "user"(id) ON DELETE SET NULL;

-- Staff replies, sent to the customer from support@uplumo.com. Saved first and
-- sent by the background sender, so a Loops outage never loses a reply and a
-- double click never sends twice (one row per idempotency key).
CREATE TABLE go_support_replies (
 id text PRIMARY KEY,
 report_id text NOT NULL REFERENCES go_support_reports(id) ON DELETE CASCADE,
 staff_user_id text REFERENCES "user"(id) ON DELETE SET NULL,
 staff_email text NOT NULL,
 staff_name text NOT NULL,
 idempotency_key text NOT NULL,
 body text NOT NULL CHECK (char_length(body) BETWEEN 1 AND 10000),
 created_at timestamptz NOT NULL DEFAULT now(),
 sent_at timestamptz,
 send_attempts integer NOT NULL DEFAULT 0,
 next_send_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (report_id, idempotency_key)
);
CREATE INDEX go_support_replies_report ON go_support_replies(report_id, created_at);
CREATE INDEX go_support_replies_due ON go_support_replies(next_send_at) WHERE sent_at IS NULL AND send_attempts<10;
ALTER TABLE go_support_replies ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE go_support_replies FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
 FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
  EXECUTE format('REVOKE ALL ON TABLE go_support_replies FROM %I',client_role);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_support_replies;
ALTER TABLE go_support_reports DROP COLUMN closed_by, DROP COLUMN closed_at, DROP COLUMN status;
