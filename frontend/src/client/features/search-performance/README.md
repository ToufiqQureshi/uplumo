# Google Search page

One screen of the customer's own Google Search Console data: totals and
their change, a daily trend, a short "What changed" list, and Keywords,
Pages, Countries, Devices, Brand and Search appearance tabs, plus an IndexNow tab
(`features/indexnow/IndexNowCard.tsx`, shown even without Search Console). Route: `/p/$projectId/search-performance`.
A second view, **Analytics (GA4)** (`?view=ga4`), shows Google Analytics; see
`features/ga4-analytics/README.md`.

## Code map

| File                                               | What it does                                                                                                                                                                                                                                                 |
| -------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `SearchPerformancePage.tsx`                        | The page: connection card, filter bar, totals, trend, insights                                                                                                                                                                                               |
| `SearchPerformanceTabs.tsx`                        | The tab strip and its content; which tabs show per search type                                                                                                                                                                                               |
| `SearchBrandTab.tsx`                               | Branded vs non-branded clicks, from Google's own classification                                                                                                                                                                                              |
| `SearchAppearanceTab.tsx`                          | Clicks by rich result, video, FAQ, AMP and other appearances                                                                                                                                                                                                 |
| `searchTypeRules.ts`                               | The search type labels, which tabs, columns and numbers a type has, and when a type has no data at all (the page then shows one card with Back to Web) (no keywords or position for Discover and Google News; no keywords for Lens; no devices for Discover) |
| `SearchConsoleOnlyCard.tsx`                        | Reports only Google has (links out); the Core Web Vitals row also links to Site Audit                                                                                                                                                                        |
| `searchBreakdown.ts`                               | Brand share line, readable appearance names                                                                                                                                                                                                                  |
| `SearchPerformanceSelects.tsx`                     | Date presets (rolling and calendar month), custom dates, type/device/country                                                                                                                                                                                 |
| `SearchPerformanceTextFilters.tsx`                 | Page and keyword text filters, including regular expressions                                                                                                                                                                                                 |
| `SearchPerformanceTotals.tsx`                      | Clicks, impressions, CTR, position with change against the previous period                                                                                                                                                                                   |
| `SearchPerformanceTrend.tsx`                       | Daily clicks and impressions chart                                                                                                                                                                                                                           |
| `searchInsights.ts`                                | Up to four "What changed" lines built from the loaded report                                                                                                                                                                                                 |
| `SearchRowsTable.tsx`                              | Paginated Keywords or Pages table with export                                                                                                                                                                                                                |
| `SearchBreakdownTable.tsx`                         | Countries or Devices table with share of clicks                                                                                                                                                                                                              |
| `SearchPerformanceParts.tsx`                       | Keywords/Pages table body and export helpers                                                                                                                                                                                                                 |
| `SearchPerformanceColumns.tsx`                     | Report types, table columns, number formatting                                                                                                                                                                                                               |
| `searchPerformanceApi.ts`                          | `report`, `table`, `breakdown` and `export` calls with Zod response schemas                                                                                                                                                                                  |
| `SearchIndexingTab.tsx`, `IndexingPageActions.tsx` | Indexing tab: sitemap pages Google never showed, "Check with Google", answers grouped by Google's coverage state                                                                                                                                             |
| `SearchSitemapsTab.tsx`                            | Submitted sitemaps with Submit and Resubmit; Reconnect when the grant is read-only                                                                                                                                                                           |
| `SearchConsoleOnlyCard.tsx`, `searchIndexing.ts`   | Links to Search Console-only reports; summary line, advice text, address check                                                                                                                                                                               |
| `searchPerformanceQueries.ts`                      | TanStack Query options for the table and the breakdown                                                                                                                                                                                                       |
| `../../lib/countryNames.ts`                        | Search Console country code (`ind`) to a name in the viewer's language                                                                                                                                                                                       |

## Routes

All under `/api/v1/projects/{id}/gsc/search-performance/`, all free Search
Console reads (see `backend/internal/gsc/flow.md`):

| Route                         | Used for                                                                                             |
| ----------------------------- | ---------------------------------------------------------------------------------------------------- |
| `report`                      | Totals, trend, insights, Countries and Devices (9 reads; 6 for Discover and Google News)             |
| `table`                       | One page of Keywords or Pages (1 read)                                                               |
| `breakdown`                   | Brand or Search appearance (2 reads, 1 beyond 16 months), only while that tab is open                |
| `export`                      | Full Keywords or Pages download (1 read)                                                             |
| `indexing`                    | Sitemap vs pages Google showed (1 list + 1 read, cached 1 hour), only while the Indexing tab is open |
| `inspect`                     | Check up to 10 pages with Google, on click only (1 call per page not checked in 24 hours)            |
| `sitemaps`, `sitemaps/submit` | Submitted sitemaps (1 read); submit or resubmit (1 write, 10 an hour)                                |

No tables of our own; nothing is stored.
