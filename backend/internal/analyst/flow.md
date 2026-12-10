# Flow

## Preview (button on the Rifza screen)

screen -> `POST /analyst/preview` -> `Service.Preview`

1. Add-on check: the workspace's Rifza add-on is running (`go_rifza_access`).
2. A preview made in the last hour is returned as it is: no reads.
3. Otherwise `Build` reads each source once, each with a 45 s timeout:
   - Search Console: one insights read and two totals reads (free Google API).
   - Google Analytics: one overview batch with a compare range (free Google API).
   - Rank tracking: stored results of up to 3 tracked domains (database).
   - Opportunities: cards of the latest completed run under 14 days old (database).
   - Site audit: issue counts of the latest completed audit (database).
4. `Compose` writes the brief; it is stored with status `ready`.

**Paid calls per click: 0. Credits: 0.** A failing source is left out of
the brief and logged; it never fails the whole brief.

## Weekly email (job, every 10 minutes)

`Service.Run` -> `RunDue`

1. `queue`: for each enabled schedule whose weekday 08:00 UTC has come this
   ISO week, and which was turned on before that time, insert the week's row
   (`ON CONFLICT DO NOTHING`: one per website per week, across replicas).
2. `claim`: one pending row with `FOR UPDATE SKIP LOCKED` and a 15-minute lease.
3. `work`: add-on still running? schedule still on? Build the brief once and store
   it; an empty brief is skipped; email each recipient not yet sent; record
   each send.
4. A failed send is retried after 5 min, doubling to 2 h, at most 6 attempts.
   A retry reuses the stored brief and skips recipients already sent.

**Paid calls per week per website: 0. Credits: 0.** Emails: one per
recipient (max 5) per week.

## Buying or renewing Rifza (one click)

Rifza screen or Billing -> `POST /api/v1/billing/topups/checkout`
`{packId: "rifza_30"}` -> a Razorpay order (₹5,499) or a Paddle transaction
($69 + tax) -> payment window -> signed webhook -> `grantTopUp` ->
`grantRifzaTx`: `active_until = max(active_until, now) + 30 days`,
`credits_left += 15,000` (an ended period's credits are dropped first).
No workspace credits are granted. A second click reuses the open order;
only the signed webhook grants, once per order.

## Renewal reminders (same 10-minute job)

`RemindRenewals`: for add-ons ending within a day (then within three days,
but more than one), claim the reminder with a conditional update of
`reminded_last_for` / `reminded_early_for` to the current end date, email
every owner and admin, and release the claim if nobody was reached. Emails:
at most two per period per owner or admin. Paid calls: 0.
