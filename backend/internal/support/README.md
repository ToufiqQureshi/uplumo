# Support reports

A signed-in user sends a bug, billing or suggestion report from
`/support` (`frontend/src/client/features/support/ReportProblemForm.tsx`).
The report is saved first; the email to the team is sent afterwards, so a
Loops outage never loses a report.

## Code map

| File               | Holds                                                                          |
| ------------------ | ------------------------------------------------------------------------------ |
| `handler.go`       | `POST /api/v1/support/reports`, `GET /api/v1/support/reports/{id}/screenshot`, `GET /api/v1/support/screenshots/{id}` (signed), `GET /api/v1/staff/support` |
| `staff.go`         | Staff list of the newest 200 reports; signed screenshot links                  |
| `support.go`       | Validation, idempotent save (per submission ID), 5 reports per user per hour   |
| `notifications.go` | Background sender: emails each saved report to `support@uplumo.com` via Loops  |

Table: `go_support_reports` (`notified_at` is set once the email is accepted).

## Staff console

`/staff/support` lists every report, newest first: type, sender, workspace,
text, screenshot, page, app version, ticket, and whether the email went out.
The route answers 404 to anyone but verified staff.

## Screenshot links

Email clients load images with no Uplumo session, so the email carries a
signed link (HMAC-SHA256 with `BETTER_AUTH_SECRET`, report ID and expiry):
it opens the image inline without a login for 30 days; the staff console's
links last an hour. A link signed for one report never opens another.
The Loops template shows the image (`dynamicSrc`) and an "Open screenshot"
button when `screenshotUrl` is not `none`.

## Delivery rules

- Runs only when `LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_SUPPORT_REPORT_ID`
  are set (`cmd/server/main.go`).
- Every template variable is filled; an empty one (no screenshot, no request
  ID) is sent as `none`, because Loops rejects the whole send when a
  required variable is empty.
- A failed send retries with backoff (1 minute doubling, at most 1 hour), up
  to 10 attempts. Each failure is logged as `support notification failed`
  with Loops' own error message.
- No paid provider calls: 0 DataForSEO / OpenRouter calls, no credits.

## Check delivery

```sql
SELECT id, created_at, notification_attempts, notified_at
FROM go_support_reports WHERE notified_at IS NULL;
```

To resend a stuck report, set `notification_attempts = 0` and
`next_notification_at = now()`; the sender picks it up within a minute.
