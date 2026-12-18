# GrowMy, the weekly SEO analyst

GrowMy reads what Uplumo already knows about a website and writes a short
weekly brief: the numbers, up to three things to do, up to three wins and
up to three things to watch. The brief shows on the website's GrowMy screen
and, when the owner turns it on, is emailed every week.

v1 writes the brief by rules (`compose.go`): no model call and no paid
provider call. Every brief costs 0 credits.

GrowMy is a paid add-on (`plans.RifzaPackID`, ₹5,499 / $69 for 30 days and
15,000 GrowMy credits), bought like any pack through
`/api/v1/billing/topups/checkout`. `billing/rifza.go` grants and reads it;
`renew.go` emails owners before it ends.

## Code map

| File          | What it holds                                                                 |
| ------------- | ----------------------------------------------------------------------------- |
| `types.go`    | The brief, schedule and overview shapes the screen reads                      |
| `inputs.go`   | The reading window and the `Reader` interface (one method per source)         |
| `reader.go`   | `Services`: reads Search Console, Analytics, rank checks, opportunities, audit, AI visibility |
| `compose.go`  | `Compose`: turns the inputs into a brief, pure and deterministic              |
| `service.go`  | Schedule save, overview, preview (reused for an hour), `Build`                |
| `job.go`      | The ten-minute job: queue the week's brief, claim, write once, email, retry   |
| `renew.go`    | Renewal reminders: three days before and on the last day, once each           |
| `chat.go`     | Ask GrowMy: model steps, free and paid tools, turns, GrowMy-credit funding      |
| `adk.go`      | The agent on Google ADK: llmagent, tools, one ADK session per question           |
| `sitetools.go`| Free reads of the rest of the website, and Fix it's title change (approved)    |
| `approve.go`  | The owner's yes before a paid lookup or a website change                         |
| `chats.go`    | Chats: New chat keeps the earlier ones; list and open them                      |
| `report.go`   | The weekly report: brief explained by one model call, once per website per week |
| `tasks.go`    | GrowMy's work: proposals (site audit), approve, dismiss, status from the audit; a later audit settles a proposal |
| `memory.go`   | What GrowMy knows: facts, its five questions, the `remember` tool, limits     |
| `handler.go`  | The HTTP routes                                                               |

Also used: `gsc/totals.go` (`GetTotals`) and `audit/summary.go`
(`LatestIssueSummary`).

## Routes (POST, JSON, project access required)

- `/api/v1/projects/{projectId}/analyst/overview`
- `/api/v1/projects/{projectId}/analyst/schedule`
- `/api/v1/projects/{projectId}/analyst/preview`
- `/api/v1/projects/{projectId}/analyst/chat/turns` (`{chatId}`), `chat/ask` (the only one that spends), `chat/clear` (starts a new chat, deletes nothing), `chat/list`
- `/api/v1/projects/{projectId}/analyst/report`, `report/write` (pays one model call per week)
- `/api/v1/projects/{projectId}/analyst/tasks`, `tasks/approve`, `tasks/dismiss`
- `/api/v1/projects/{projectId}/analyst/memory`, `memory/add`, `memory/update`, `memory/delete`

Billing: `GET /api/v1/billing/rifza` (the add-on, its price and whether
this workspace can buy it).

## Tables

- `go_analyst_schedules`: one row per website (on/off, weekday, up to 5 addresses).
- `go_analyst_briefs`: every brief, scheduled or preview. A partial unique
  index allows one scheduled brief per website per ISO week.
- `go_rifza_access`: one row per workspace that ever bought GrowMy: until
  when it runs, GrowMy credits left, and which end date each reminder was
  sent for.
- `go_rifza_holds`: GrowMy credits held for each paid call and what it really cost.
- `go_rifza_turns`: each question and answer, unique per website and idempotency key, in a chat.
- `go_growmy_chats`: the website's chats; New chat adds one, none is ever deleted.
- `go_adk_sessions`, `go_adk_events` (`platform/adksession`): each question's full ADK trace.
- `go_growmy_reports`: one report per website per ISO week (the row is the claim).
- `go_growmy_tasks`: GrowMy's proposals and their status; one open per kind.
- `go_rifza_facts`: what GrowMy knows about a website's business (at most 30,
  300 characters each), from the owner or saved by GrowMy from the chat.

## Configuration

- `LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_ANALYST_WEEKLY_ID` (the weekly
  brief). Without them the screen still previews briefs but cannot turn the
  email on, and the job does nothing.
- `LOOPS_TRANSACTIONAL_RIFZA_RENEW_ID`: the renewal reminder (variables
  `analystName`, `workspaceName`, `timeLeft`, `endsOn`, `renewUrl`).
- `PADDLE_PRICE_ID_RIFZA_30`: a one-time $69 Paddle price, tax added on
  top. **Required before deploying**: without it Paddle selling is turned
  off for every pack and plan (`EnablePaddle` is all or nothing).
- `OPENROUTER_API_KEY` turns typed questions on; `RIFZA_MODEL` overrides the model.
  `DATAFORSEO_API_KEY` turns on the paid lookups.
