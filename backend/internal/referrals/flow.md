# Referrals: flow

Paid provider calls on every path below: **0**. No DataForSEO, OpenRouter or
credit use anywhere in the program.

1. **Link click.** `GET /anything?ref=CODE` -> `Capture` sets the `uplumo_ref`
   cookie (60 days, `plans.ReferralLinkDays`) and redirects to the same page
   without `ref`.
2. **Claim.** The signed-in app (`_app` and `_authenticated` layouts) sees the
   cookie and sends `POST /api/v1/referrals/claim` once (TanStack Query,
   `retry: false`). `Service.Claim` inserts `go_referrals` only if the code
   exists, is not the workspace's own, the user is not a member of the
   referrer, and the workspace has no row in `go_billing_payments`. The
   cookie is cleared on any answer but a server error.
3. **Payment.** Razorpay `subscription.charged`, a Razorpay pack payment and a
   Paddle `transaction.completed` all end in `billing.recordPayment`, which
   calls `RecordCommission` in the same transaction or pool. It takes a lock
   on the referred workspace, then one SQL insert,
   `ON CONFLICT (payment_id) DO NOTHING`, so redeliveries count once and a
   failed insert is retried by the provider's redelivery. The staff Razorpay
   payment sync (`SyncSubscriptionPayments`) calls it too for every paid
   invoice, so a charge whose webhook never came still earns, once.
4. **Refund.** Razorpay and Paddle refunds raise
   `go_billing_payments.amount_refunded`; the commission is recomputed from it
   on every read. Paddle chargebacks raise it too, and their reversals lower it.
5. **Page.** `GET /api/v1/referrals` -> `Service.Overview`: code, counts,
   one wallet per currency, last 50 commissions and withdrawals.
6. **Withdraw.** `POST /api/v1/referrals/withdrawals` -> advisory lock per
   workspace, recompute the wallet, insert the whole available balance. The
   partial unique index allows one open request per wallet.
7. **Payout.** Staff open `/staff/payouts`, send the money by hand, then
   `POST /api/v1/staff/referrals/withdrawals/{id}` with `paid` or `rejected`.
