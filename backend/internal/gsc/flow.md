# Search Console: request path and cost

Every call below is a **free** Search Console read. No provider that charges
money is called anywhere in this package, so nothing here is spend-guarded.

| Screen | Route | Search Console reads |
| --- | --- | --- |
| Search Console Page | `report` | up to 9 in parallel (daily, previous daily, pages and queries for both periods, query+page, countries, devices); 5 when the previous period is outside Google's 16 months. Google News and Google Lens have no queries: 6 (3 when out of range). Discover has no queries and no devices: 5 (2 when out of range). White-label reports call `GetPerformance` without devices: up to 8 |
| Tables | `table` | 1 per page turn |
| Brand and Search appearance tabs | `breakdown` | 2 in parallel (this period and the comparison window: the one before, or the dates the caller chose); 1 when the previous period is outside Google's 16 months. Only while that tab is open |
| Export | `export` | 1 |
| Indexing tab | `indexing` | sitemap list 1 + the customer's own sitemap files (max 20 files, 5,000 addresses, no Google call) + 1 Search Analytics read (none without a sitemap). Cached 1 hour per project; a cache hit makes 0 calls |
| Indexing tab, "Check with Google" | `inspect` | 1 URL Inspection call per page not checked in the last 24 hours (max 10 pages); cached pages and a refused (over 1,800 a day) click make 0 |
| Sitemaps tab | `sitemaps` | 1 (list) |
| Submit or Resubmit | `sitemaps/submit` | 1 PUT; 0 for a read-only grant or an address off the property |

## Report flow

screen -> `POST .../report` (filters) -> `Service.GetPerformance` ->
`fetchSearchAnalyticsRows` (parallel reads) -> one JSON answer with totals,
daily rows, losses and gains, quick-win searches, countries and devices.

- Discover and Google News have no query data and no position. `report`
  never sends a query read for them (`SearchTypeHasQueries`), `table` and
  `export` refuse the `query` dimension, and `ValidateSearchRequest` refuses
  it before Google is called. The list of search types lives once in
  `SearchTypes` (client.go) and is used by the handler and the client.
- The country read drops the country filter and the device read drops the
  device filter, so those tables always list every country or device.
- If any read fails the whole answer fails; there is no partial result.
- Nothing retries automatically.
- The `insights` route (`Service.GetInsights`) has no screen of its own. The
  weekly opportunities call the same analysis through
  `Service.GetOpportunityInputs` (last three months, up to six free reads, the
  site's non-brand searches, its own click-through curve per position, and the
  CTR-gap, cannibalization and decay findings) and `Service.GetQueryMetrics`
  (one free read of one search over the last 28 days, to mark a card done and
  to prove it later). Neither calls a paid provider; see
  `backend/internal/opportunities/flow.md`.

## Breakdown flow

Brand or Search appearance tab -> `POST .../breakdown` (filters + `dimension`
of `brandedClassification` or `searchAppearance`) -> `Service.GetBreakdown` ->
`fetchSearchAnalyticsRows` (current and previous period) -> rows with their
previous numbers. A brand split with a keyword filter, or on Discover and
Google News, is refused with HTTP 400 before any read. Google returns zero
rows (not an error) for the brand split on non-domain properties or low
volume, and has it only from 21 Feb 2026; the screen explains that.
Position is null for Discover and Google News.
`TestBreakdownReadsOncePerPeriod` asserts the 2 and 1 read counts.

## Paid calls per user action

0. Every read above is a free Search Console read.
`TestGetPerformanceIncludesDevicesBuildRequestWithoutDeviceFilter` (9 reads)
and `TestGetPerformanceBuildsLegacyReportAndOmitsCountryFilterForCountryRows`
(8 reads, no devices) assert the counts; `sitereport` caps a report at 10.

## Indexing flow

Indexing tab -> `POST .../indexing` -> `Service.GetIndexing` -> Redis hit, or
(one flight per project) `ListSitemaps` -> `sitemapFetcher` (the customer's
own server through the guarded client; only the property's host; max 20
files, 5,000 addresses, 10 MiB a file, 10 s a file) -> one `page` Search
Analytics read over the last 3 months (3, not the page's range: a quiet page
in a short window is not "unseen"; up to 25,000 rows, flagged when full) ->
join on host + path (scheme, slash and case ignored) -> cached 1 hour.
Cached inspection results are added on every call.

`inspect`: validate (1-10 pages, all on the property) before any call ->
per page: cache, else one flight per project+page -> daily counter +1
(refused above 1,800 and given back) -> `InspectURL` (never retried) ->
cached 24 hours. An open Google circuit breaker answers 503 `gsc_busy` and
gives the counter back. The MCP `inspect_urls` tool calls the same `InspectIndexing` (0 extra paid calls; a cached page makes 0 Google calls). Tests: `TestInspectIndexing*`, `TestGetIndexing*`, `TestMCPInspectUsesTheDailyCounterAndTheCache`, `TestUnlimitedURLInspectionRouteIsGone`.

`submit`: validate the address -> write-scope check on the saved grant ->
10 per project per hour -> one PUT -> clear the cached indexing answer.
Tests: `TestSubmitSitemap*`, `TestThereIsNoSitemapDeleteRoute`.

Paid calls per user action: 0. Everything above is free Search Console use.

Brand filter: the filter bar's "All / Brand / Non-brand searches" adds
`brand` to the same `report`, `table` and `export` calls. It adds no read:
each read gets one more filter. For properties Google gives no brand split
(non-domain properties, low volume, before 21 Feb 2026) every read comes back
empty, and the page says so once instead of showing zeros.
