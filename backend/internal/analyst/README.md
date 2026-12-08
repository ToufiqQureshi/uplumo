# Rifza, the weekly SEO analyst

Rifza reads what Uplumo already knows about a website and writes a short
weekly brief: the numbers, up to three things to do, up to three wins and
up to three things to watch. The brief shows on the website's Rifza screen
and, when the owner turns it on, is emailed every week.

v1 writes the brief by rules (`compose.go`): no model call and no paid
provider call. Every brief costs 0 credits.

## Code map

| File          | What it holds                                                                 |
| ------------- | ----------------------------------------------------------------------------- |
| `types.go`    | The brief, schedule and overview shapes the screen reads                      |
| `inputs.go`   | The reading window and the `Reader` interface (one method per source)         |
| `reader.go`   | `Services`: reads Search Console, Analytics, rank checks, opportunities, audit |
| `compose.go`  | `Compose`: turns the inputs into a brief, pure and deterministic              |
| `service.go`  | Schedule save, overview, preview (reused for an hour), `Build`                |
| `job.go`      | The ten-minute job: queue the week's brief, claim, write once, email, retry   |
| `handler.go`  | The HTTP routes                                                               |

Also used: `gsc/totals.go` (`GetTotals`) and `audit/summary.go`
(`LatestIssueSummary`).

## Routes (POST, JSON, project access required)

- `/api/v1/projects/{projectId}/analyst/overview`
- `/api/v1/projects/{projectId}/analyst/schedule`
- `/api/v1/projects/{projectId}/analyst/preview`

## Tables

- `go_analyst_schedules`: one row per website (on/off, weekday, up to 5 addresses).
- `go_analyst_briefs`: every brief, scheduled or preview. A partial unique
  index allows one scheduled brief per website per ISO week.

## Configuration

`LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_ANALYST_WEEKLY_ID` (a Loops
transactional template). Without them the screen still previews briefs but
cannot turn the email on, and the job does nothing.
