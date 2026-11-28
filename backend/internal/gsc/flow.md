# Search Console: request path and cost

Every call below is a **free** Search Console read. No provider that charges
money is called anywhere in this package, so nothing here is spend-guarded.

| Screen                           | Route       | Search Console reads                                                                                                                                                                                                                                                                                                                                                                 |
| -------------------------------- | ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Search Console Page              | `report`    | up to 9 in parallel (daily, previous daily, pages and queries for both periods, query+page, countries, devices); 5 when the previous period is outside Google's 16 months. Google News and Google Lens have no queries: 6 (3 when out of range). Discover has no queries and no devices: 5 (2 when out of range). White-label reports call `GetPerformance` without devices: up to 8 |
| Tables                           | `table`     | 1 per page turn                                                                                                                                                                                                                                                                                                                                                                      |
| Brand and Search appearance tabs | `breakdown` | 2 in parallel (this period and the one before); 1 when the previous period is outside Google's 16 months. Only while that tab is open                                                                                                                                                                                                                                                |
| Export                           | `export`    | 1                                                                                                                                                                                                                                                                                                                                                                                    |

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
- The `insights` route (`Service.GetInsights`) has no screen since the
  page was simplified; it is kept until it is removed on purpose.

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
