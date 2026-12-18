-- +goose Up
CREATE UNIQUE INDEX go_google_ads_grant ON account (user_id, provider_id, account_id)
    WHERE provider_id = 'google-ads';

CREATE TABLE go_ads_connections (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    provider text NOT NULL CHECK (provider IN ('google')),
    organization_id text NOT NULL,
    user_id text NOT NULL,
    grant_id text NOT NULL,
    customer_id text NOT NULL CHECK (customer_id ~ '^[0-9]{10}$'),
    manager_id text NOT NULL DEFAULT '' CHECK (manager_id = '' OR manager_id ~ '^[0-9]{10}$'),
    currency text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    time_zone text NOT NULL,
    test_account boolean NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (project_id, provider)
);

CREATE TABLE go_ads_campaigns (
    id text PRIMARY KEY,
    provider text NOT NULL CHECK (provider IN ('google')),
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    organization_id text NOT NULL,
    customer_id text NOT NULL,
    draft jsonb NOT NULL,
    provider_id text,
    state text NOT NULL CHECK (state IN ('draft', 'submitting', 'rejected', 'paused', 'enabled', 'uncertain', 'updating')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    -- The budget counted against the Uplumo Ads tier limit, in the ad
    -- account's currency, and when it was counted.
    launched_at timestamptz,
    launched_budget_micros bigint CHECK (launched_budget_micros > 0),
    launched_currency text CHECK (launched_currency ~ '^[A-Z]{3}$'),
    UNIQUE (provider, customer_id, provider_id)
);

CREATE INDEX go_ads_campaign_project ON go_ads_campaigns (project_id, created_at DESC);

-- The Uplumo Ads add-on, bought 30 days at a time (not workspace credits).
-- periods counts the 30-day purchases of the same tier in a row: each one adds
-- one period of ad spend allowance.
CREATE TABLE go_ads_access (
    organization_id text PRIMARY KEY REFERENCES organization (id) ON DELETE CASCADE,
    pack_id text NOT NULL,
    period_start timestamptz NOT NULL,
    active_until timestamptz NOT NULL,
    periods integer NOT NULL DEFAULT 1 CHECK (periods > 0),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- Google Ads API operations reserved per UTC day. organization_id = ''
-- is the total for the whole developer token. Reserved operations are never
-- given back: Google counts failed calls too.
CREATE TABLE go_ads_api_usage (
    organization_id text NOT NULL,
    provider text NOT NULL CHECK (provider IN ('google')),
    day date NOT NULL,
    ops integer NOT NULL CHECK (ops >= 0),
    PRIMARY KEY (organization_id, provider, day)
);

-- A pack adds credits, websites, or (GrowMy and Uplumo Ads, which grant
-- neither) days of an add-on.
ALTER TABLE go_billing_topups
    DROP CONSTRAINT go_billing_topups_one_kind,
    ADD CONSTRAINT go_billing_topups_one_kind CHECK (
        ((pack_id = 'rifza_30' OR pack_id LIKE 'ads\_%') AND credits = 0 AND sites = 0 AND expires_after_days > 0)
        OR (pack_id <> 'rifza_30' AND pack_id NOT LIKE 'ads\_%' AND (credits > 0) <> (sites > 0)));

CREATE TABLE go_ads_changes (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    campaign_id text NOT NULL REFERENCES go_ads_campaigns(id) ON DELETE CASCADE,
    actor text NOT NULL,
    action text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE go_ads_sales (
    project_id text NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    campaign_id text NOT NULL REFERENCES go_ads_campaigns(id) ON DELETE CASCADE,
    reference text NOT NULL,
    booked_on date NOT NULL,
    stage text NOT NULL CHECK (stage IN ('qualified','won','lost')),
    revenue_micros bigint NOT NULL CHECK (revenue_micros BETWEEN 0 AND 1000000000000000),
    refunds_micros bigint NOT NULL CHECK (refunds_micros BETWEEN 0 AND revenue_micros),
    direct_cost_micros bigint CHECK (direct_cost_micros BETWEEN 0 AND 1000000000000000),
    PRIMARY KEY (project_id, reference)
);


CREATE TABLE go_ads_performance (
    campaign_id text PRIMARY KEY REFERENCES go_ads_campaigns(id) ON DELETE CASCADE,
    spend_micros bigint NOT NULL,
    impressions bigint NOT NULL,
    clicks bigint NOT NULL,
    conversions double precision NOT NULL,
    primary_status text NOT NULL,
    synced_at timestamptz NOT NULL DEFAULT now()
);

-- These tables are read only through the Go server, including on Supabase.
ALTER TABLE go_ads_connections ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_campaigns ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_changes ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_sales ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_performance ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_access ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_ads_api_usage ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON go_ads_connections, go_ads_campaigns, go_ads_changes, go_ads_sales, go_ads_performance, go_ads_access, go_ads_api_usage FROM PUBLIC;
REVOKE ALL ON SEQUENCE go_ads_changes_id_seq FROM PUBLIC;

-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
    FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon', 'authenticated') LOOP
        EXECUTE format('REVOKE ALL ON TABLE go_ads_connections, go_ads_campaigns, go_ads_changes, go_ads_sales, go_ads_performance, go_ads_access, go_ads_api_usage FROM %I', client_role);
        EXECUTE format('REVOKE ALL ON SEQUENCE go_ads_changes_id_seq FROM %I', client_role);
    END LOOP;
END $$;
-- +goose StatementEnd
