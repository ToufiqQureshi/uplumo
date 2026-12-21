-- +goose Up
-- Referral program (owner, 21 Dec 2026). A workspace shares its code; a
-- workspace that arrives with it and pays earns the sharer a commission.

-- One code per referring workspace.
CREATE TABLE go_referral_codes (
 organization_id text PRIMARY KEY REFERENCES organization(id) ON DELETE CASCADE,
 code text NOT NULL UNIQUE CHECK (code ~ '^[A-Z0-9]{8}$'),
 created_at timestamptz NOT NULL DEFAULT now()
);

-- Which workspace brought which. A workspace is referred once, before its
-- first payment, and never moves to another referrer. The referred side has
-- no foreign key: erasing that workspace keeps what its payments earned.
CREATE TABLE go_referrals (
 referred_organization_id text PRIMARY KEY,
 referrer_organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK (referred_organization_id <> referrer_organization_id)
);
CREATE INDEX go_referrals_referrer ON go_referrals(referrer_organization_id, created_at);

-- One commission per captured payment. The amount is not stored: it is the
-- payment's amount less its refunds, times rate_bps, so a refund lowers it.
CREATE TABLE go_referral_commissions (
 payment_id text PRIMARY KEY REFERENCES go_billing_payments(payment_id),
 referrer_organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
 referred_organization_id text NOT NULL,
 rate_bps integer NOT NULL CHECK (rate_bps > 0 AND rate_bps <= 10000),
 available_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX go_referral_commissions_referrer ON go_referral_commissions(referrer_organization_id, created_at DESC);
CREATE INDEX go_referral_commissions_referred ON go_referral_commissions(referred_organization_id);

-- Withdrawal requests, paid by hand by Uplumo staff. A requested or paid
-- withdrawal leaves the wallet; a rejected one goes back to it.
CREATE TABLE go_referral_withdrawals (
 id text PRIMARY KEY,
 organization_id text NOT NULL REFERENCES organization(id) ON DELETE CASCADE,
 currency text NOT NULL CHECK (currency IN ('INR','USD')),
 amount bigint NOT NULL CHECK (amount > 0),
 payout_details text NOT NULL CHECK (char_length(payout_details) BETWEEN 3 AND 500),
 status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested','paid','rejected')),
 requested_by text REFERENCES "user"(id) ON DELETE SET NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 decided_at timestamptz,
 decided_by text REFERENCES "user"(id) ON DELETE SET NULL,
 note text NOT NULL DEFAULT '' CHECK (char_length(note) <= 500)
);
CREATE INDEX go_referral_withdrawals_org ON go_referral_withdrawals(organization_id, created_at DESC);
-- One open request per wallet, so two clicks cannot ask for the money twice.
CREATE UNIQUE INDEX go_referral_withdrawals_open ON go_referral_withdrawals(organization_id, currency) WHERE status = 'requested';

ALTER TABLE go_referral_codes ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_referrals ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_referral_commissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE go_referral_withdrawals ENABLE ROW LEVEL SECURITY;
REVOKE ALL ON TABLE go_referral_codes, go_referrals, go_referral_commissions, go_referral_withdrawals FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE client_role text;
BEGIN
 FOR client_role IN SELECT rolname FROM pg_roles WHERE rolname IN ('anon','authenticated') LOOP
  EXECUTE format('REVOKE ALL ON TABLE go_referral_codes, go_referrals, go_referral_commissions, go_referral_withdrawals FROM %I',client_role);
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE go_referral_withdrawals;
DROP TABLE go_referral_commissions;
DROP TABLE go_referrals;
DROP TABLE go_referral_codes;
