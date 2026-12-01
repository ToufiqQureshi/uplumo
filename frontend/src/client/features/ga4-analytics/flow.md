# Analytics (GA4): request path and cost

Every call is a **free** Google Analytics Data API read with the customer's own
Google grant (`analytics.readonly`). No paid provider is called; nothing here is
spend-guarded. Reads use the property's Data API quota, so the screen keeps
them few.

| User action                                     | Route                                   | Google calls                                |
| ----------------------------------------------- | --------------------------------------- | ------------------------------------------- |
| Open the tab or the dashboard                   | `explorer/overview`                     | 1 (`batchRunReports` with 5 reports)        |
| Open the tab after the dashboard (same 28 days) | none                                    | 0, same TanStack Query key, 5 min fresh     |
| First Explore render                            | `explorer/metadata` + `explorer/report` | 1 + 1 (`batchRunReports`, 2 reports)        |
| Change dimensions or metrics in a picker        | `explorer/compatibility`                | 1 per new selection, cached for the session |
| Choose a preset, "Show report", sort, page      | `explorer/report`                       | 1                                           |
| Apply dates or a comparison in the dialog       | `explorer/overview` + `explorer/report` | 2 (one Apply, never per radio or keystroke) |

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
