# Support reports

A signed-in user sends a bug, billing or suggestion report from
`/support` (`frontend/src/client/features/support/ReportProblemForm.tsx`).
The report is saved first; the email to the team is sent afterwards, so a
Loops outage never loses a report.

## Code map

| File               | Holds                                                                          |
| ------------------ | ------------------------------------------------------------------------------ |
| `handler.go`       | `POST /api/v1/support/reports`, `GET /api/v1/support/reports/{id}/screenshot`, `GET /api/v1/support/screenshots/{id}` (signed), `GET /api/v1/staff/support`, `POST /api/v1/staff/support/{id}/replies`, `POST /api/v1/staff/support/{id}/status` |
| `staff.go`         | Staff list of the newest 200 reports; signed screenshot links                  |
| `support.go`       | Validation, idempotent save (per submission ID), 5 reports per user per hour   |
| `desk.go`          | Staff replies (idempotent per key), open / closed status, reply sender         |
| `notifications.go` | Background sender: emails each saved report to `support@uplumo.com`, and each staff reply to the customer, via Loops |

Tables: `go_support_reports` (`notified_at` is set once the email is
accepted; `status` open / closed) and `go_support_replies` (`sent_at` is set
once the reply email is accepted).

## Staff console

`/staff/support` is the support desk. It lists every report, newest first,
filtered Open / Closed / All: type, sender, workspace, text, screenshot,
page, app version, ticket, whether the team email went out, and every staff
reply. An open report with no reply shows "Waiting for reply". The routes
answer 404 to anyone but verified staff.

- **Reply**: staff write a reply; it is saved, then emailed to the customer
  by the background sender with the Loops template
  `LOOPS_TRANSACTIONAL_SUPPORT_REPLY_ID` (from `support@uplumo.com`, reply-to
  `support@uplumo.com`, subject `Re: <first 70 characters of the report>`).
  The email quotes the customer's message and is signed with the staff
  member's account name and "Team Uplumo" ("Uplumo Support" when the
  account has no name).
- **No double sends**: each draft carries one idempotency key; the same key
  returns the saved reply (a different text with the same key is a 409), so
  a double click or retry emails the customer once.
- **Close / Reopen**: a closed report takes no replies (409) until reopened.

## Screenshot links

Email clients load images with no Uplumo session, so the email carries a
signed link (HMAC-SHA256 with `BETTER_AUTH_SECRET`, report ID and expiry):
it opens the image inline without a login for 30 days; the staff console's
links last an hour. A link signed for one report never opens another.
The Loops template shows the image (`dynamicSrc`) and an "Open screenshot"
button when `screenshotUrl` is not `none`.

## Delivery rules

- Runs only when `LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_SUPPORT_REPORT_ID`
  are set (`cmd/server/main.go`); replies also need
  `LOOPS_TRANSACTIONAL_SUPPORT_REPLY_ID`. Without it replies are saved and
  wait unsent.
- Every template variable is filled; an empty one (no screenshot, no request
  ID) is sent as `none`, because Loops rejects the whole send when a
  required variable is empty.
- A failed send retries with backoff (1 minute doubling, at most 1 hour), up
  to 10 attempts. Each failure is logged as `support notification failed`
  with Loops' own error message (`support reply failed` for replies). A
  reply to a deleted account stops after one try.
- No paid provider calls: 0 DataForSEO / OpenRouter calls, no credits.

## Check delivery

```sql
SELECT id, created_at, notification_attempts, notified_at
FROM go_support_reports WHERE notified_at IS NULL;
```

To resend a stuck report, set `notification_attempts = 0` and
`next_notification_at = now()`; the sender picks it up within a minute.
Stuck replies: `SELECT id, report_id, send_attempts FROM go_support_replies
WHERE sent_at IS NULL;` then set `send_attempts = 0, next_send_at = now()`.
