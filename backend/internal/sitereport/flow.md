# Flow

```
Reports page -> "Create client report" -> /p/{projectId}/reports/new (builder)
  on open and on period change:
  -> POST /reports/options {periodDays | startDate, endDate, compare, compareStartDate, compareEndDate}
     <- {sources{section: reason}, pages[], keywords[], competitors[], prompts[]}
  on every layout edit (0.7 s after the last change):
  -> POST /reports/preview {title, period, compare (+ compareStartDate/compareEndDate when "custom"), layout{theme, pages[{widgets[]}]}}
     resolvePeriod validates the dates; makePeriod fixes the comparison window once
  -> sitereport.Service.Preview
       Store.Project                     (Postgres, scoped to the org)
       in parallel, only the sources the layout's widgets read, each cached
       for 30 minutes per workspace + project + period ("not connected" or
       "nothing saved yet" for 2 minutes):
         search    -> gsc.Service.GetPerformance + GetPageRows + GetQueryRows
         search pages (chosen-page widgets) -> gsc GetPageRows for both periods
         traffic   -> ga4.Service.GetExplorerOverview (one batch read)
                      + ga4.Service.LandingPagesIn (earlier numbers of exactly the listed landing pages)
         traffic pages (chosen-page widgets) -> ga4.Service.RunExplorerReport (one batch read)
         analytics -> analytics.Service.SummarizeAgainst (stored aggregates, the exact comparison window)
         rankings, competitors -> ranktracking ResultsAt (positions by the period end vs the newest check by the comparison window end)
         ai_visibility -> aisearch.Tracking.State + Answers (newest check by the period end, and the one before it)
         local_visibility -> current business and saved check, grid and review snapshots (newest by the period end)
         audit     -> go_audits / go_audit_issues / go_audit_lighthouse_results (newest by the period end, and the last one finished on or before the comparison window ends)
         backlinks -> backlink_snapshots (newest by the period end, and the last one captured on or before the comparison window ends)
       Render (html/template, inline SVG and CSS bars; KPI cards with the earlier value and
       its dates under the current one when there are earlier values; "Why clicks fell" computed from the same snapshot)
  <- {html, skipped[{widgetId, section, reason}]}
  Edit content -> POST /reports/preview with editContent:true and contentEdits
     chart values redraw during rendering; text and links apply to the generated document
     <- content{fields[], missing[]} so the author can restore or resolve edits
  Save report:
  -> POST /reports/generate {title, period, layout, share, contentEdits}
     same path, then reports.Service.Save (+ Share when asked)
     stores the edits with builder input and their rendered output in report HTML
  -> app opens /p/{projectId}/reports/{reportId}; client opens /s/{token}
  Templates:
  -> POST /reports/layouts/{list,save,delete} (go_report_layouts, per workspace)
  Monthly email (builder: "Email every month"):
  -> POST /reports/schedule/{get,save,delete} (go_report_schedules, one per project;
     save needs a paid plan, 5 recipients at most, the layout shown now is stored)
  Every 10 minutes (Scheduler.Run, started in main.go):
  -> from the 4th (UTC): INSERT one go_report_schedule_runs row per enabled schedule
     for last month (UNIQUE schedule+month, ON CONFLICT DO NOTHING)
  -> claim one due pending run (UPDATE ... FOR UPDATE SKIP LOCKED, 10 minute lease)
  -> not yet built: Service.Generate (last month, compare "month", share) once,
     report_id, share_token and headline sentences are stored on the run
  -> per recipient not in sent_recipients: email.LoopsClient.SendTransactional,
     then array_append to sent_recipients
  -> all sent: status sent. Any failure: retry after 1 min doubling to 1 h, status
     failed after 10 attempts; the report is never rebuilt
```

Editing a saved report ("Edit" on the report page):
  -> /p/{projectId}/reports/new?edit={reportId}
  -> POST /reports/load {reportId}   (reads reports.builder_input; no provider call)
  -> builder opens with that period, comparison and layout; preview as above
  -> POST /reports/generate {..., reportId}  (updates the same row, keeps the client link)

## Paid calls per click: 0

- Search Console: exactly 13 reads for the main data (8 for the performance
  numbers in both windows, this period's pages and searches, and the comparison
  window's pages, searches and countries; 10 when there is nothing to compare
  with) plus 2 for chosen pages. Google does not bill them. Asserted in
  `TestGSCSourceReadsThirteenFreeRequestsAndSendsTheComparisonWindow`,
  `TestGSCSourceSkipsComparisonReadsWhenThereIsNothingToCompare` and
  `TestGSCPageRowsReadBothPeriodsOnce`.
- Google Analytics: two free reads. One batch for the overview (totals,
  channels per day and new vs returning for both windows; landing pages for
  this period only, because two windows would share one row limit), then one
  read of the earlier numbers for exactly those landing pages
  (`TestGA4SiteReadsEarlierLandingPagesForExactlyTheListedPages`). One more
  when the layout has chosen-page widgets (all of them share it,
  `TestChosenPagesReadOnceForAllWidgets`). Not billed.
- A custom comparison changes only the dates: the same 13 Search Console and
  2 Google Analytics reads, asserted in
  `TestGSCSourceReadsExactlyTheCustomComparisonDates`. Picking dates, the two
  card rows and the "Why" blocks are computed from data already read.
- Editing the layout re-renders from the cache: three previews in a row read
  Search Console once (`TestPreviewReusesReadsButRetriesFailures`).
- Opening Edit content, applying a correction and saving use the same read
  cache and incur zero paid provider calls or credits.
- The remaining sources read stored rows. No DataForSEO or OpenRouter call is
  made, so nothing goes through the spend guard and no credit moves.
- Opening the report or the public link reads the saved HTML only.

## Monthly email: paid calls per run: 0

Building the report is the same as one click on Save report (free Google reads
and stored rows, see above). Sending one email per recipient (at most 5) is a
Loops transactional call, not a DataForSEO or OpenRouter call, so nothing
goes through the spend guard and no credit moves. Nothing is built or sent on
page load, on opening the dialog or on saving the schedule. Asserted in
`TestMonthlyReportIsDueFromTheFourthAndBuiltOnce` (one report, one email per
recipient for the month) and `TestTwoServersTickingTogetherBuildAndSendOnce`
(four concurrent ticks, still one report and one email each).
