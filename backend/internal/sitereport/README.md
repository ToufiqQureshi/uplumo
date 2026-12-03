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
| `handler.go`          | `POST /api/v1/projects/{projectId}/reports/{preview,generate,load,options,layouts/list,layouts/save,layouts/delete,schedule/get,schedule/save,schedule/delete}` |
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
| `insights_compare.go` | "What happened" groups (Improved, Declined, Why, Next steps) and the Wins block, from numbers only |
| `why.go`              | "Why clicks fell/grew" (impressions, click-through rate, position, losers) and "Why visits fell"     |
| `notes.go`            | Chart notes: numbered by date, pinned on every daily chart and listed under it                     |
| `goals.go`            | The goals widget: each target against the period's number, with a progress bar                    |
| `gaps.go`             | Drops a source's earlier numbers when its data starts part way through the comparison window       |
| `period.go`           | The one place that decides the comparison window (previous, month, year, custom) and its labels    |
| `compare.go`          | Earlier-value and change columns for tables, backlink and audit comparisons                        |
| `charts.go`           | Trend charts with totals and a dashed earlier line, the stacked channel chart, sparklines          |
| `cover.go`            | Cover scorecard (up to 4 headline numbers) and the one-sentence takeaway under each page title     |
| `build.go`            | Turns one widget and the data into a view                                                          |
| `render.go`           | Template functions, inline SVG charts and the document view                                        |
| `content.go`          | Editable fields in generated content, with per-report overrides for display text, links and chart values |
| `visuals.go`          | Sparklines under headline numbers, position colours, channel donut, AI share ring, new vs returning bar |
| `layout.html.tmpl`    | The report document: cover, page menu, widget grid (no scripts)                                    |
| `evidence.html.tmpl`  | Uplumo Analytics and Local Visibility blocks reused inside widgets                                 |

Frontend: `frontend/src/client/features/reports/ReportBuilder.tsx` (route
`/p/$projectId/reports/new`), `BuilderOutline.tsx`, `WidgetPicker.tsx`,
`WidgetSettings.tsx`, `BuilderInspector.tsx`, `BuilderActions.tsx`, `ReportContentEditor.tsx`, `ReportScheduleDialog.tsx` (the "Email every month" dialog and the line on the Reports page), `reportScheduleApi.ts`,
`reportLayout.ts`, `widgetCatalog.ts`, `reportBuilderApi.ts`.

Tables: `reports` (through `reports.Service.Save` and `Share`) and
`go_report_layouts` (migration `00063`), `go_report_schedules` and `go_report_schedule_runs` (migration `00065`).

## Comparison

`Input.Compare` is `previous` (default, the same number of days just before),
`month` (the whole month or months before when the period is whole calendar
months, else the same dates one month earlier, day clamped: 31 Mar becomes
28 Feb), `year` (the same dates one year earlier) or `custom` (dates the user
picked on the calendar: `Input.CompareStartDate` and `CompareEndDate`, both
required with `custom` and refused with any other mode; at most 90 days, valid
`YYYY-MM-DD`, ending before the period starts; the two windows may differ in
length, October against November). `resolvePeriod` validates them and `makePeriod` in
`period.go` decides the window once; every source gets those exact dates
(`gsc.PerformanceInput.CompareStartDate/CompareEndDate`,
`ga4.ExplorerDates.CompareStartDate/CompareEndDate`,
`analytics.Service.SummarizeAgainst`, and the audit and backlink lookups).
The cache key includes the window, so modes and two different custom windows
never share cached reads. The monthly email keeps `month`. The `wins` widget
lists what improved and is left out when nothing did.

## Cards with the earlier value inside

With changes on and at least one earlier value in the block, every headline
card (the cover scorecard, Search Console and Google Analytics KPIs) is drawn
by the `kpicard` template like Search Console's own cards: the current value
with its change badge, a caption with the report period under a solid line
mark, then the earlier value (smaller, muted, `kpiView.Before`) with its own
dates under a dashed mark (`kpiView.NowText` / `BeforeText`, set by
`newKPIBlock`; the marks use the colour and dash of the chart lines). A metric
with no earlier value shows a dash and "No earlier data", never a zero. With
changes off, or nothing earlier in the block, a card shows the current value
only. The change badge keeps its rule: no percent when the earlier base is
under `minCompareBase`. AI visibility cards and backlink cards compare with a
saved check (not the window) and keep their "was ..." text. The cards are
CSS only, so they print and work at phone width.

"Where searchers are" names countries (`countryName`, from
`golang.org/x/text`) instead of Search Console's three-letter codes.

## Why it moved

`why.go` adds titled blocks to the "What happened" widget. "Why clicks fell"
(or "grew") compares the Search Console totals of both windows: impressions
(shown more or less), click-through rate and average position, with a
"Mostly because" line for the bigger factor. When clicks fell it also lists
the searches, pages and countries that lost the most. "Why visits fell" names
the channel and landing page that lost the most visits. No block when the
earlier window has fewer than 20 impressions (or visits) or no data.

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

## Editing a saved report

`generate` stores the builder input (period, comparison, layout with the
author's comments, edited lines and page sentences) in `reports.builder_input`
(migration 00066). `load` returns it so the builder opens the report again;
saving with `reportId` updates the same row and keeps its client link. A save
from anywhere else (an agent, the hand-written editor) clears the column,
because the stored input no longer describes the HTML.
