# Referrals

The referral program (owner, 21 Dec 2026): a workspace shares its link; when a
workspace that arrived through it pays for Pro, Business or GrowMy, the sharer
earns a commission into a wallet it can withdraw from. Staff pay withdrawals
by hand.

## Code map

| File | What it does |
| --- | --- |
| `referrals.go` | Codes, claims, `RecordCommission`, wallets, withdrawals, staff decisions |
| `handler.go` | `Capture` (the `?ref=` link), the API routes |
| `../plans/catalog.go` | Rates, months, hold, link days, minimum withdrawals |
| `../billing/payments.go` | `recordPayment` calls `RecordCommission` for every captured payment |
| `frontend/src/client/features/referrals/` | Refer & earn page, claim hook |
| `frontend/src/client/features/staff-console/PayoutsPage.tsx` | Staff payouts tab |
| `../site/templates/terms.html` | Referral program terms, rendered from the catalog |

## Routes

| Route | Who |
| --- | --- |
| `GET /api/v1/referrals` | Any member: code, counts, wallets, history |
| `POST /api/v1/referrals/claim` | Signed-in app, when the `uplumo_ref` cookie is there |
| `POST /api/v1/referrals/withdrawals` | Workspace owner |
| `GET /api/v1/staff/referrals/withdrawals` | Staff |
| `POST /api/v1/staff/referrals/withdrawals/{id}` | Staff: `paid` or `rejected` |

## Tables (migration 00090)

`go_referral_codes`, `go_referrals`, `go_referral_commissions` (one row per
payment; the amount is computed from `go_billing_payments`, so refunds lower
it), `go_referral_withdrawals`.
