-- +goose Up
-- Rifza is a paid add-on bought 30 days at a time. go_rifza_access holds
-- whether a workspace has it and Rifza's own credits; they are not
-- workspace credits, so Rifza can never spend the plan's credits by itself.
CREATE TABLE go_rifza_access (
    organization_id text PRIMARY KEY REFERENCES organization (id) ON DELETE CASCADE,
    active_until timestamptz NOT NULL,
    credits_left bigint NOT NULL CHECK (credits_left >= 0),
    -- The active_until a renewal reminder was last sent for, so each
    -- reminder goes once per period even with several replicas.
    reminded_early_for timestamptz,
    reminded_last_for timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX go_rifza_access_until_idx ON go_rifza_access (active_until);

-- A pack adds exactly one thing: credits, websites, or (the Rifza add-on,
-- which grants neither) days of Rifza.
ALTER TABLE go_billing_topups
    DROP CONSTRAINT go_billing_topups_one_kind,
    ADD CONSTRAINT go_billing_topups_one_kind CHECK (
        (pack_id = 'rifza_30' AND credits = 0 AND sites = 0 AND expires_after_days > 0)
        OR (pack_id <> 'rifza_30' AND (credits > 0) <> (sites > 0)));

ALTER TABLE go_rifza_access ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_rifza_access FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_rifza_access FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DELETE FROM go_billing_topups WHERE pack_id = 'rifza_30';
ALTER TABLE go_billing_topups
    DROP CONSTRAINT go_billing_topups_one_kind,
    ADD CONSTRAINT go_billing_topups_one_kind CHECK ((credits > 0) <> (sites > 0));
DROP TABLE go_rifza_access;
