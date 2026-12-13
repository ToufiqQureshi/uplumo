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
