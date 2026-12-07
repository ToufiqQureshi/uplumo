-- +goose Up
-- Customers in India pay through Razorpay in rupees; everyone else through
-- Paddle in US dollars. provider names who holds each subscription, pack
-- order and payment, so cancels, refunds and webhooks reach the right one.
-- A Paddle checkout that is not paid yet is stored as its transaction id
-- with status 'created', like an unpaid Razorpay subscription.
ALTER TABLE go_billing_subscriptions RENAME COLUMN razorpay_subscription_id TO provider_subscription_id;
ALTER TABLE go_billing_subscriptions
    ADD COLUMN provider text NOT NULL DEFAULT 'razorpay'
    CONSTRAINT go_billing_subscriptions_provider_check CHECK (provider IN ('razorpay', 'paddle'));
-- order_id holds the Paddle transaction id of a Paddle pack.
ALTER TABLE go_billing_topups
    ADD COLUMN provider text NOT NULL DEFAULT 'razorpay'
    CONSTRAINT go_billing_topups_provider_check CHECK (provider IN ('razorpay', 'paddle'));
-- A Paddle payment's id is its transaction id. Paddle is the seller of
-- record for it and sends the customer its own invoice, so it takes no
-- Uplumo receipt number and leaves no gap in them.
ALTER TABLE go_billing_payments ALTER COLUMN receipt_no DROP NOT NULL;
ALTER TABLE go_billing_payments ADD CONSTRAINT go_billing_payments_receipt_no_check
    CHECK ((source = 'paddle') = (receipt_no IS NULL));
ALTER TABLE go_billing_payments DROP CONSTRAINT go_billing_payments_source_check;
ALTER TABLE go_billing_payments ADD CONSTRAINT go_billing_payments_source_check
    CHECK (source IN ('webhook', 'razorpay_sync', 'topup_backfill', 'paddle'));

-- +goose Down
DELETE FROM go_billing_payments WHERE source = 'paddle';
ALTER TABLE go_billing_payments DROP CONSTRAINT go_billing_payments_receipt_no_check;
ALTER TABLE go_billing_payments ALTER COLUMN receipt_no SET NOT NULL;
ALTER TABLE go_billing_payments DROP CONSTRAINT go_billing_payments_source_check;
ALTER TABLE go_billing_payments ADD CONSTRAINT go_billing_payments_source_check
    CHECK (source IN ('webhook', 'razorpay_sync', 'topup_backfill'));
ALTER TABLE go_billing_topups DROP COLUMN provider;
ALTER TABLE go_billing_subscriptions DROP COLUMN provider;
ALTER TABLE go_billing_subscriptions RENAME COLUMN provider_subscription_id TO razorpay_subscription_id;
