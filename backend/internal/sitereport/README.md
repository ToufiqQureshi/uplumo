# Site report

The client report builder. The user lays out pages of widgets (Search
Console, Google Analytics, AI visibility, rankings vs competitors, Uplumo
Analytics, local, audit, backlinks, notes) and a theme; the server fills them
with the project's own data and renders one self-contained HTML document. The
saved report is a normal project report, so it gets the existing viewer, PDF
export, white-label brand bar and public share link.

## Code map

| File                  | What it does                                                                                       |
| --------------------- | -------------------------------------------------------------------------------------------------- |
| `handler.go`          | `POST /api/v1/projects/{projectId}/reports/{preview,generate,options,layouts/list,layouts/save,layouts/delete,schedule/get,schedule/save,schedule/delete}` |
| `layout.go`           | The layout model, widget types, their sources, metrics and views, and validation                   |
| `service.go`          | Loads only the sources a layout uses (in parallel, cached 30 minutes), renders, saves, shares      |
| `cache.go`            | Per workspace + project + period cache of source reads; errors are not cached                      |
| `widgets.go`          | Turns each widget and the data into a view: KPIs, tables, bars, stacked bars, notes                |
| `sources.go`          | Adapters: Search Console (`gsc`), Google Analytics for the whole site (`ga4` explorer), rank tracking |
| `evidence.go`         | Read-only adapters for Uplumo Analytics, AI Visibility (with the previous check) and Local Visibility |
| `repository.go`       | Reads `projects`, `go_audits`, `go_audit_issues`, `go_audit_lighthouse_results`, `backlink_snapshots` |
| `layouts.go`          | `go_report_layouts`: designs saved for the whole workspace                                         |
| `schedule.go`         | `go_report_schedules`: one monthly email per project; validation, plan gate, get/save/delete        |
| `schedule_job.go`     | The job (every 10 minutes): queues last month from the 4th, builds, emails through Loops, retries   |
| `insights.go`         | Base takeaways: changes, low-quality growth, traffic spikes, AI and ranking notes                  |
| `insights_compare.go` | "What happened" groups (Improved, Declined, Next steps) and the Wins block, from numbers only      |
| `period.go`           | The one place that decides the comparison window (previous, month, year) and its labels            |
| `compare.go`          | Earlier-value and change columns for tables, backlink and audit comparisons                        |
| `charts.go`           | Trend charts with totals and a dashed earlier line, the stacked channel chart, sparklines          |
| `cover.go`            | Cover scorecard (up to 4 headline numbers) and the one-sentence takeaway under each page title     |
| `build.go`            | Turns one widget and the data into a view                                                          |
| `render.go`           | Template functions, inline SVG charts and the document view                                        |
| `visuals.go`          | Sparklines under headline numbers, position colours, channel donut, AI share ring, new vs returning bar |
| `layout.html.tmpl`    | The report document: cover, page menu, widget grid (no scripts)                                    |
| `evidence.html.tmpl`  | Uplumo Analytics and Local Visibility blocks reused inside widgets                                 |

Frontend: `frontend/src/client/features/reports/ReportBuilder.tsx` (route
`/p/$projectId/reports/new`), `BuilderOutline.tsx`, `WidgetPicker.tsx`,
`WidgetSettings.tsx`, `BuilderInspector.tsx`, `BuilderActions.tsx`, `ReportScheduleDialog.tsx` (the "Email every month" dialog and the line on the Reports page), `reportScheduleApi.ts`,
`reportLayout.ts`, `widgetCatalog.ts`, `reportBuilderApi.ts`.

Tables: `reports` (through `reports.Service.Save` and `Share`) and
`go_report_layouts` (migration `00063`), `go_report_schedules` and `go_report_schedule_runs` (migration `00065`).

## Comparison

`Input.Compare` is `previous` (default, the same number of days just before),
`month` (the whole month or months before when the period is whole calendar
months, else the same dates one month earlier, day clamped: 31 Mar becomes
28 Feb) or `year` (the same dates one year earlier). `makePeriod` in
`period.go` decides the window once; every source gets those exact dates
(`gsc.PerformanceInput.CompareStartDate/CompareEndDate`,
`ga4.ExplorerDates.CompareStartDate/CompareEndDate`,
`analytics.Service.SummarizeAgainst`, and the audit and backlink lookups).
The cache key includes the window, so modes never share cached reads. The
`wins` widget lists what improved and is left out when nothing did.

## Monthly email

`Scheduler` (in `schedule.go` and `schedule_job.go`) keeps one schedule per
project and, from the 4th of each month (UTC), builds the previous calendar
month with `Service.Generate` (`Compare: "month"`, the saved layout, a share
link) and sends one Loops transactional email per recipient. The job is
started from `cmd/server/main.go` only when `LOOPS_API_KEY` and
`LOOPS_TRANSACTIONAL_MONTHLY_REPORT_ID` are set; until then saving a schedule
answers "not set up on this server" and nothing is built or sent. The Loops
template takes the data variables `agencyName`, `projectName`, `monthLabel`,
`compareLabel`, `line1`, `line2`, `line3`, `reportUrl` and `replyTo`.
