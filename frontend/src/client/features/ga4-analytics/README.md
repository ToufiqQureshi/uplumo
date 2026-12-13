# Analytics (GA4) tab

The second view of the Google Search page (`/p/$projectId/search-performance?view=ga4`).
It shows the customer's own Google Analytics 4 data for the whole site (every
channel), explains what stands out in plain language, and lets the customer
build any report from the property's own dimensions and metrics. The dashboard
"Website visitors" card is a 28-day glance at the same data and links here.

## Code map

| File                       | What it does                                                                                                                   |
| -------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| `Ga4View.tsx`              | The tab: dates, totals, trend, insights, cards, Explore                                                                        |
| `Ga4OverviewCards.tsx`     | Totals tiles, visits-by-source chart, sources, new vs returning, pages that need attention                                     |
| `Ga4DateRange.tsx`         | Date presets (all end yesterday) and previous period / year over year / custom comparison, in `components/DateRangeDialog.tsx` |
| `Ga4Explore.tsx`           | "What do you want to see?" presets, applied selection, report query                                                            |
| `Ga4ExploreControls.tsx`   | Dimension and metric pickers (every field of the property), row filter                                                         |
| `Ga4ReportTable.tsx`       | Report table with whole-site row, change per value, paging, sort                                                               |
| `Ga4InsightsCard.tsx`      | The list of insight lines                                                                                                      |
| `ga4Insights.ts`           | Analysis rules (`RULES`), overview insights, spikes, problem pages, chart data                                                 |
| `ga4ReportInsights.ts`     | What stands out in an Explore report                                                                                           |
| `ga4Fields.ts`             | Formatting by Google's metric type, presets                                                                                    |
| `ga4Api.ts`                | Calls and Zod schemas; `ga4OverviewQueryOptions` shared with the dashboard                                                     |
| `SearchPagesCard.tsx`      | "From Google search to results": top search pages, their searches, organic visits, engagement, key events                      |
| `searchPages.ts`           | Notes on those pages: clicks but no key events, converts well, visitors leave fast, not seen in Analytics                      |
| `../dashboard/Ga4Card.tsx` | Dashboard card, same query as the tab                                                                                          |

## Routes (all `POST`, project access required)

Backend: `backend/internal/ga4/explorer.go`, `explorer_handler.go`.

| Route                                         | What                                                                                                                                        |
| --------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| `/api/v1/projects/{id}/ga4/explorer/overview` | Totals (both periods), daily trend, new vs returning, visits per day per channel (`channelTrend`) and channel totals from it, landing pages |
| `.../explorer/report`                         | 1-4 dimensions, 1-10 metrics, sort, filter, 50 rows a page, both periods and totals                                                         |
| `.../explorer/metadata`                       | Every dimension and metric of the property, custom ones included                                                                            |
| `.../explorer/compatibility`                  | Fields Google cannot combine with the current selection                                                                                     |
| `.../explorer/search-pages`                   | Search Console pages + their top 3 searches joined by page URL with Analytics organic landing pages (`search_pages.go`), top 50 by clicks   |

No tables of our own; nothing is stored.
