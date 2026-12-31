# Referrals: business logic

Rules that protect money, written from `referrals.go`.

- **Only real payments earn.** A commission is created from a row in
  `go_billing_payments`, never from a sign-up or a checkout. Why: the owner
  (21 Dec 2026): "referral users paid karenge to hi fayeda hai".
- **Rates live in the catalog.** `plans.ReferralRateBPS`: Pro and Business
  3000 bps, GrowMy (`rifza_30`) 1500 bps, everything else 0. The rate is
  stored on the commission, so a later rate change does not rewrite history.
- **Six months from the first payment.** A payment earns only if it is before
  `min(paid_at) + 6 months` of the referred workspace, and after the
  referral was made. At most `ReferralPlanPayments` (6) plan payments earn,
  so a renewal charged a little early cannot pay a seventh month. The count
  and the insert run under a lock per referred workspace, so two charges
  arriving at once cannot both take the sixth slot. Basic
  starts the clock but earns nothing.
- **Stops when the customer stops.** No payment, no commission.
- **One referrer, before paying.** `go_referrals` is keyed by the referred
  workspace; a claim after any payment, on the workspace's own code, or by a
  member of the referrer is ignored. Why: no self-referral and no claiming
  existing customers.
- **Refunds take it back.** The amount is `(amount - amount_refunded) *
  rate / 10000`, read live, so a refund inside the 7-business-day hold
  cancels the commission and a later one lowers the balance (it may go
  negative, and then nothing can be withdrawn).
- **Chargebacks too.** A Paddle chargeback (or its early warning) counts as a
  refund of the disputed amount; if Paddle wins the dispute, the reversal puts
  it back, in whatever order the two arrive. A lost Razorpay dispute
  (`payment.dispute.lost`) counts by the amount Razorpay deducted.
- **Refund after a request.** An open withdrawal keeps its amount, so the
  staff list shows how much the wallet no longer covers (`shortBy`): reject
  it, and the customer can ask again for what is left. Mark paid still works,
  because money that was already sent must leave the wallet.
- **Hold.** `available_at` = payment time + 7 business days (Mon-Fri, UTC,
  no holidays: the program is global).
- **Withdrawals.** Owner only. The whole available balance of one currency,
  at least $50 or ₹4,000 (separate numbers in the catalog, not a
  conversion). One open request per wallet (unique index + advisory lock);
  rejected goes back to the wallet; paid and decided requests never change.
- **Currencies never mix.** INR earnings stay in the INR wallet, USD in USD.
- **No paid calls.** The program spends no credits and calls no provider.
