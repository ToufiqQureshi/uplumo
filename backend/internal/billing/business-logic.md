# Billing: business logic

Rules that protect money, written from `service.go`.

## When a paid plan ends

- A plan is paid only while its subscription state is `authenticated`,
  `active` or `pending` (`proStatuses`). `pending` is Razorpay retrying a
  failed charge, a grace period.
- The stored state comes from provider webhooks. A webhook can be missed, so
  the plan also ends by date (`Service.lapsed`):
  - cancelled at period end: Free from `current_period_end`;
  - renewing: Free from `current_period_end` + `renewalGrace` (3 days)
    when no renewal webhook moved the period on. Razorpay redelivers a
    failed webhook for 24 hours, so a real renewal arrives well inside it.
- A lapsed plan reads as status `expired` and plan Free everywhere that
  goes through `Service.Status` (limits, features, packs). A later
  `subscription.charged` with a new period end makes it paid again.
- A subscription with no period end yet (just authenticated) is not lapsed.
- A lapsed workspace can subscribe again. Checkout first cancels a renewing
  lapsed subscription at Razorpay or Paddle (`endLapsed`), so the old and
  new subscription can never both charge; if the provider refuses, no new
  subscription is made. One cancelled at period end is not asked again.
- Staff console and customer reports use `billing.PaidNowSQL`, the same
  rule in SQL, so a lapsed plan is not counted as paying or in MRR.
- Deleting a user from the staff console still refuses any subscription in
  a paying state, lapsed or not: Razorpay may still charge it.

Why: before this rule a missed cancellation or expiry webhook left a paid
plan running for free with no end (found 13 Dec 2026 on two workspaces).

## Monthly credits reset

- Each paid month (`subscription.charged`, or a Paddle subscription
  payment) first ends every live plan grant (`resetPlanCreditsTx`), then
  grants exactly the plan's `MonthlyCredits`. Unused plan credits do not
  carry over. The removed amount is a ledger `expire` row,
  `monthly plan credits reset`.
- Bought credit packs (`top_up` grants) are kept; they end with the plan.
- An ended grant takes no refund: credits held from last month by a job
  that fails after the reset are not given back on top of the new month.
- A replayed or duplicate charge is dropped by its event and payment
  identities before the reset, so it cannot refill spent credits.

Why: the owner wants a plan to give one month of credits per month (14 Dec
2026). The earlier rule rolled unused credits over up to two months, so a
Pro customer saw 16,584 credits after their second payment.

## A provider call never costs more than the estimate

- `dataforseo.Client.Do` settles the customer at the provider's real cost, at
  most the estimate held before the call. `DoBudgeted` caps at its ceiling the
  same way. Anything above is Uplumo's: it is recorded in `go_provider_spend`
  and logged as "provider billed work that was not charged to the customer".

Why: on 21 Dec 2026 DataForSEO turned on a paid option by default and four rank
checks charged one workspace 179 credits more than shown (returned 28 Dec).

## Referral commissions

- Every captured payment that `recordPayment` stores also goes to
  `referrals.RecordCommission`, also on a redelivery, so a commission that
  failed to save is retried by the provider's next delivery and still counts
  once (keyed by payment id). The Razorpay payment sync calls it for every
  paid invoice it reads, stored before or not. Rules: `backend/internal/referrals/business-logic.md`.
