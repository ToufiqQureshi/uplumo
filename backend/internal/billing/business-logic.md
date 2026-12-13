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

Why: before this rule a missed cancellation or expiry webhook left a paid
plan running for free with no end (found 13 Dec 2026 on two workspaces).
