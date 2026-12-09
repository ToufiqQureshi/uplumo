# Flow

## Preview (button on the Rifza screen)

screen -> `POST /analyst/preview` -> `Service.Preview`

1. Plan check (`GoogleData` feature, every paid plan).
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
   Schedules are read 500 at a time by project ID, skipping those already
   queued this week, so every schedule is reached however many there are.
2. `claim`: one pending row with `FOR UPDATE SKIP LOCKED` and a 15-minute lease.
3. `work`: plan still paid? schedule still on? Build the brief once and store
   it; an empty brief is skipped; email each recipient not yet sent; record
   each send.
4. A failed send is retried after 5 min, doubling to 2 h, at most 6 attempts.
   A retry reuses the stored brief and skips recipients already sent.

**Paid calls per week per website: 0. Credits: 0.** Emails: one per
recipient (max 5) per week.
