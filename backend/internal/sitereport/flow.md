# Flow

```
Reports page -> "Create client report" -> /p/{projectId}/reports/new (builder)
  on open and on period change:
  -> POST /reports/options {periodDays | startDate, endDate}
     <- {sources{section: reason}, pages[], keywords[], competitors[], prompts[]}
  on every layout edit (0.7 s after the last change):
  -> POST /reports/preview {title, period, layout{theme, pages[{widgets[]}]}}
  -> sitereport.Service.Preview
       Store.Project                     (Postgres, scoped to the org)
       in parallel, only the sources the layout's widgets read, each cached
       for 30 minutes per workspace + project + period:
         search    -> gsc.Service.GetPerformance + GetPageRows + GetQueryRows
         search pages (chosen-page widgets) -> gsc GetPageRows for both periods
         traffic   -> ga4.Service.GetExplorerOverview (one batch read)
         traffic pages (chosen-page widgets) -> ga4.Service.RunExplorerReport (one batch read)
         analytics -> analytics.Service.Summarize (stored aggregates)
         rankings, competitors -> ranktracking latest-results read
         ai_visibility -> aisearch.Tracking.State + Answers (latest and previous check)
         local_visibility -> current business and saved check, grid and review snapshots
         audit     -> go_audits / go_audit_issues / go_audit_lighthouse_results
         backlinks -> backlink_snapshots (latest stored row)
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

- Search Console: at most 10 reads for the main data plus 2 for chosen pages.
  Google does not bill them. Asserted in `TestGSCSourceReadsAtMostTenFreeRequests`
  and `TestGSCPageRowsReadBothPeriodsOnce`.
- Google Analytics: one batch read for the overview, one more when the layout
  has chosen-page widgets (all of them share it). Not billed. Asserted in
  `TestChosenPagesReadOnceForAllWidgets`.
- Editing the layout re-renders from the cache: three previews in a row read
  Search Console once (`TestPreviewReusesReadsButRetriesFailures`).
- The remaining sources read stored rows. No DataForSEO or OpenRouter call is
  made, so nothing goes through the spend guard and no credit moves.
- Opening the report or the public link reads the saved HTML only.
