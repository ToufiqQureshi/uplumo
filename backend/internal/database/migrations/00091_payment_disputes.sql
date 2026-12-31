-- +goose Up
-- What a payment gave back, by cause. amount_refunded stays the total the app
-- reads: refunds plus disputes, between 0 and the payment. disputes can be
-- negative while a won dispute's reversal has arrived before its chargeback.
ALTER TABLE go_billing_payments
 ADD COLUMN refunds bigint NOT NULL DEFAULT 0,
 ADD COLUMN disputes bigint NOT NULL DEFAULT 0;
UPDATE go_billing_payments SET refunds = amount_refunded WHERE amount_refunded > 0;

-- +goose Down
ALTER TABLE go_billing_payments DROP COLUMN refunds, DROP COLUMN disputes;
