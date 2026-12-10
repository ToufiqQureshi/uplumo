# Analytics (GA4): request path and cost

Every call is a **free** Google Analytics Data API read with the customer's own
Google grant (`analytics.readonly`). No paid provider is called; nothing here is
spend-guarded. Reads use the property's Data API quota, so the screen keeps
them few.

| User action                                     | Route                                   | Google calls                                                                      |
| ----------------------------------------------- | --------------------------------------- | --------------------------------------------------------------------------------- |
| Open the tab or the dashboard                   | `explorer/overview`                     | 1 (`batchRunReports` with 5 reports)                                              |
| Open the tab after the dashboard (same 28 days) | none                                    | 0, same TanStack Query key, 5 min fresh                                           |
| First Explore render                            | `explorer/metadata` + `explorer/report` | 1 + 1 (`batchRunReports`, 2 reports)                                              |
| Change dimensions or metrics in a picker        | `explorer/compatibility`                | 1 per new selection, cached for the session                                       |
| Choose a preset, "Show report", sort, page      | `explorer/report`                       | 1                                                                                 |
| Apply dates or a comparison in the dialog       | `explorer/overview` + `explorer/report` | 2 (one Apply, never per radio or keystroke)                                       |
| Tab open with visitors (search pages card)      | `explorer/search-pages`                 | 3: 2 Search Console + 1 Analytics, 5 min fresh; a comparison change reads nothing |

Screen -> `ga4Api.ts` -> handler (`explorer_handler.go`, strict JSON) ->
`Service` (`explorer.go`) -> `google.APIClient.DoJSON` -> Data API.

- Dates: none sent = last 28 complete days in the property's time zone. A
  later end date is clamped to yesterday. The previous period has the same
  length and ends the day before, unless the dialog chose year over year or
  custom dates: then `compareStartDate`/`compareEndDate` go to both routes
  (URL: `gaCompareStart`/`gaCompareEnd`) and replace it. Year over year and
  custom write exact period dates too, so both windows line up.
- Report: the current period (asked page) and the previous period (up to
  1,000 rows, same filter) go in one batch; rows are joined by their
  dimension values. Totals come from Google (`metricAggregations: TOTAL`).
- Every query sets `retry: false`; nothing runs on focus.
- Tests: `backend/internal/ga4/explorer_test.go` asserts one Google call for
  the overview and one for a report; `ga4Insights.test.ts` covers the rules.

Search pages card: `SearchPagesCard.tsx` -> `explorer/search-pages` ->
`Service.GetSearchPages` (`backend/internal/ga4/search_pages.go`) -> Search
Console page rows (`gsc.GetPageRows`), keyword+page rows
(`gsc.GetQueryPageRows`) and the Analytics landing-pages report for Organic
Search. All three read the same days: the tab's period, ending no later than
Search Console's latest full day (3 days back); a period entirely after it is
refused before any read. Pages are joined on the normalized URL (host,
path, no query string); Analytics rows for the same page under another host
spelling are added up, rates weighted by sessions. Hidden when Search Console
or Analytics is not connected. Tested in `search_pages_test.go` (3 reads, date
clamp, errors read nothing more) and `searchPages.test.ts`.
