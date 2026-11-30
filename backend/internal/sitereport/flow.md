# Flow

```
Reports page -> "Create client report" -> /p/{projectId}/reports/new (builder)
  on open and on period change:
  -> POST /reports/options {periodDays | startDate, endDate, compare}
     <- {sources{section: reason}, pages[], keywords[], competitors[], prompts[]}
  on every layout edit (0.7 s after the last change):
  -> POST /reports/preview {title, period, compare, layout{theme, pages[{widgets[]}]}}
  -> sitereport.Service.Preview
       Store.Project                     (Postgres, scoped to the org)
       in parallel, only the sources the layout's widgets read, each cached
       for 30 minutes per workspace + project + period:
         search    -> gsc.Service.GetPerformance + GetPageRows + GetQueryRows
         search pages (chosen-page widgets) -> gsc GetPageRows for both periods
         traffic   -> ga4.Service.GetExplorerOverview (one batch read)
                      + ga4.Service.LandingPagesIn (earlier numbers of exactly the listed landing pages)
         traffic pages (chosen-page widgets) -> ga4.Service.RunExplorerReport (one batch read)
         analytics -> analytics.Service.SummarizeAgainst (stored aggregates, the exact comparison window)
         rankings, competitors -> ranktracking ResultsAt (positions by the period end vs the newest check by the comparison window end)
         ai_visibility -> aisearch.Tracking.State + Answers (latest and previous check)
         local_visibility -> current business and saved check, grid and review snapshots
         audit     -> go_audits / go_audit_issues / go_audit_lighthouse_results (newest by the period end, and the last one finished on or before the comparison window ends)
         backlinks -> backlink_snapshots (newest by the period end, and the last one captured on or before the comparison window ends)
       Render (html/template, inline SVG and CSS bars)
  <- {html, skipped[{widgetId, section, reason}]}
  Save report:
  -> POST /reports/generate {title, period, layout, share}
     same path, then reports.Service.Save (+ Share when asked)
  -> app opens /p/{projectId}/reports/{reportId}; client opens /s/{token}
  Templates:
  -> POST /reports/layouts/{list,save,delete} (go_report_layouts, per workspace)
```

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
- Editing the layout re-renders from the cache: three previews in a row read
  Search Console once (`TestPreviewReusesReadsButRetriesFailures`).
- The remaining sources read stored rows. No DataForSEO or OpenRouter call is
  made, so nothing goes through the spend guard and no credit moves.
- Opening the report or the public link reads the saved HTML only.
