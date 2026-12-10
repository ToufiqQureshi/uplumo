# Rifza, the weekly SEO analyst

Rifza reads what Uplumo already knows about a website and writes a short
weekly brief: the numbers, up to three things to do, up to three wins and
up to three things to watch. The brief shows on the website's Rifza screen
and, when the owner turns it on, is emailed every week.

v1 writes the brief by rules (`compose.go`): no model call and no paid
provider call. Every brief costs 0 credits.

Rifza is a paid add-on (`plans.RifzaPackID`, ₹5,499 / $69 for 30 days and
15,000 Rifza credits), bought like any pack through
`/api/v1/billing/topups/checkout`. `billing/rifza.go` grants and reads it;
`renew.go` emails owners before it ends.

## Code map

| File          | What it holds                                                                 |
| ------------- | ----------------------------------------------------------------------------- |
| `types.go`    | The brief, schedule and overview shapes the screen reads                      |
| `inputs.go`   | The reading window and the `Reader` interface (one method per source)         |
| `reader.go`   | `Services`: reads Search Console, Analytics, rank checks, opportunities, audit |
| `compose.go`  | `Compose`: turns the inputs into a brief, pure and deterministic              |
| `service.go`  | Schedule save, overview, preview (reused for an hour), `Build`                |
| `job.go`      | The ten-minute job: queue the week's brief, claim, write once, email, retry   |
| `renew.go`    | Renewal reminders: three days before and on the last day, once each           |
| `handler.go`  | The HTTP routes                                                               |

Also used: `gsc/totals.go` (`GetTotals`) and `audit/summary.go`
(`LatestIssueSummary`).

## Routes (POST, JSON, project access required)

- `/api/v1/projects/{projectId}/analyst/overview`
- `/api/v1/projects/{projectId}/analyst/schedule`
- `/api/v1/projects/{projectId}/analyst/preview`

Billing: `GET /api/v1/billing/rifza` (the add-on, its price and whether
this workspace can buy it).

## Tables

- `go_analyst_schedules`: one row per website (on/off, weekday, up to 5 addresses).
- `go_analyst_briefs`: every brief, scheduled or preview. A partial unique
  index allows one scheduled brief per website per ISO week.
- `go_rifza_access`: one row per workspace that ever bought Rifza: until
  when it runs, Rifza credits left, and which end date each reminder was
  sent for.

## Configuration

- `LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_ANALYST_WEEKLY_ID` (the weekly
  brief). Without them the screen still previews briefs but cannot turn the
  email on, and the job does nothing.
- `LOOPS_TRANSACTIONAL_RIFZA_RENEW_ID`: the renewal reminder (variables
  `analystName`, `workspaceName`, `timeLeft`, `endsOn`, `renewUrl`).
- `PADDLE_PRICE_ID_RIFZA_30`: a one-time $69 Paddle price, tax added on
  top. **Required before deploying**: without it Paddle selling is turned
  off for every pack and plan (`EnablePaddle` is all or nothing).
