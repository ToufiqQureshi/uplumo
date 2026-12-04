# Search Console (gsc)

Reads a project's Google Search Console data with the owner's own Google
grant, and turns it into the Google Search page. The default grant is
`webmasters.readonly`. Only when the user presses Submit sitemap is the `webmasters` scope asked for, alone (no `include_granted_scopes`, so an earlier Analytics grant never joins that consent). Uplumo never deletes a sitemap.

## Code map

| Part                                                                   | File                                                                  |
| ---------------------------------------------------------------------- | --------------------------------------------------------------------- |
| Search Console client (sites, search analytics, URL inspection)        | `client.go`                                                           |
| Property connection per project                                        | `connections.go`, `connection_handler.go`, `connection_repository.go` |
| Report, tables, export                                                 | `performance.go`, `performance_handler.go`                            |
| Brand and Search appearance split                                      | `breakdown.go`                                                        |
| What lost clicks and why                                               | `page_changes.go`                                                     |
| Free analysis: segments, competing pages, CTR gaps, decay, top actions | `insights.go` (reads), `insights_analysis.go` (rules)                 |
| Submitted sitemaps                                                     | `sitemaps.go`                                                         |
| Growth rows for the GA4 join                                           | `growth_rows.go`                                                      |
| Inputs and one-search metrics for the weekly opportunities | `opportunity_inputs.go`                                         |

## Routes (all `POST`, project access required)

| Route                                                 | What                                                                                                                         |
| ----------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| `/api/v1/projects/{id}/gsc/search-performance/report` | Totals, daily trend, striking distance, countries, devices, top losses and gains                                             |
| `.../table`                                           | One page of queries or pages (25, 50 or 100 rows)                                                                            |
| `.../breakdown`                                       | Clicks split by `brandedClassification` (Google's own branded / non-branded) or `searchAppearance`, with the previous period |
| `.../export`                                          | Up to 25,000 query or page rows                                                                                              |
| `.../insights`                                        | The free analysis. No screen reads it directly: the weekly opportunities (`backend/internal/opportunities`) build on the same engine through `GetOpportunityInputs`; the Google Search page shows them on its Opportunities tab |
| `.../sitemaps`                                        | Submitted sitemaps, up to 200                                                                                                |

Search types: web, image, video, news, discover, googleNews and webMultimodal
(Google Lens). Discover and Google News have no keywords and no position;
Google Lens has position but no keywords (image searches). Discover also has
no device data, so it gets no device read or device filter.

Filters (page, query, device, country, search type, dates) are shared by
every route. A page or query filter can be `contains`, `notContains`,
`equals`, `includingRegex` or `excludingRegex`; a regex that does not compile
is refused before Google is called.

## Tables

`gsc_connections` (the chosen property per project; no `go_` prefix, an older table). No analysis result is
stored: it is computed from Google's data on every read.

## Indexing and Sitemaps tabs

Search Console's API has no Page indexing report, so the Indexing tab builds
the useful part from what the API allows: the sitemap pages compared with the
pages Google showed in the last 3 months, plus Google's own answer for pages
the user chooses to check.

| Route | What |
| --- | --- |
| `.../indexing` | Sitemap addresses (files read from the customer's site) joined with one Search Analytics `page` read; cached inspection results added. Files: `indexing.go`, `sitemap_fetch.go`, `property.go` |
| `.../inspect` | "Check with Google": up to 10 pages, URL Inspection. Files: `inspect.go`. The MCP `inspect_urls` tool calls the same `InspectIndexing`, so it shares the counter and cache. There is no other inspection route |
| `.../sitemaps/submit` | Submit or resubmit a sitemap (PUT). Files: `submit.go`. There is no delete route |

Redis (`cache.go`) holds the hourly indexing answer, 24 hour inspection
results, the daily inspection counter and the hourly submit counter.

Client reports (`sitereport`) pass `compareStartDate` and `compareEndDate` in
`PerformanceInput` to choose the earlier window exactly (both or neither; valid
dates, start on or before end, not in the future). The report then also holds
`prevDaily`, the earlier window's daily rows. The Search Console page sends the
same dates (year over year, custom) to `report` and `breakdown`, so the Brand
and Search appearance tabs compare with the same window; `table` and `export`
ignore them. `GetCountryRows` reads the top
countries of one window (one free read).
