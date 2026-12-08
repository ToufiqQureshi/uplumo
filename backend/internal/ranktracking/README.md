# Rank tracking

One page per tracked domain, with tabs: Rankings (live checks, Maps pack, AI
Overview, Day-1 report), Keywords you rank for and Pages (the Domain Overview
tables, loaded on a click, with a Track button), Competitors (from the checks,
free) and Backlinks (a link). In the sidebar, Rank Tracking is one row with
tabs: Tracked domains, Any domain (Domain Overview) and Backlinks.

Tracks where a domain ranks on Google for chosen keywords, per device, on a
schedule or on demand, and keeps what the paid SERP returned: the organic top
20 and Google's AI Overview with the pages it cites.

## Code map

| Area | Files |
| --- | --- |
| HTTP routes (`/api/v1/projects/{id}/rank-tracking/...`) | `handler.go` |
| Configs, keywords, estimates, results | `service.go`, `results.go`, `keywords.go` |
| Running a check (live and queued) | `checks.go`, `queued.go` |
| Provider requests and SERP parsing | `serp.go`, `serp_queued.go` |
| Day-1 domain report (Labs) | `report.go`, `store_report.go` |
| Cost estimate | `cost.go` (prices from `platform/dataforseo/pricing.go`) |
| Schedule | `schedule.go`, `scheduler.go`, `store_due.go` |
| Storage | `store*.go` |
| Screen | `frontend/src/client/features/rank-tracking/` |

Routes: `configs/{list,summaries,create,update}`, `keywords/{list,add,remove}`,
`keywords/metrics/refresh`, `estimate-cost`, `checks/start`,
`results/{latest,history,trend,matrix}`, `runs/latest`, `report/{latest,generate}`.

Tables: `go_rank_tracking_configs`, `go_rank_tracking_keywords`,
`go_rank_check_runs`, `go_rank_check_tasks`, `go_rank_domain_reports`, `go_rank_snapshots`
(`competitors`, `ai_overview` jsonb).
