# Rank tracking: business rules

- **Shown cost = charged cost.** `EstimateCheck` prices every keyword/device
  pair at the full depth, and the provider crawls the full depth
  (`stop_crawl_on_match` is rejected for Google since Dec 2026), so credits
  taken never exceed what the screen showed.
- **No double billing.** Each live lookup carries an idempotency key per run,
  keyword and device; a retried job skips pairs already stored.
- **Stop on errors that repeat.** A billing error or an invalid field ends the
  run early, because every failed task is still billed.
- **Keep what we paid for.** The top 20 organic results and the AI Overview
  citations come in the same response as the position, so they are stored
  instead of thrown away. Keeping them adds no paid call.
- **Maps pack from the same SERP.** The `local_pack` items are stored with the
  snapshot (0 extra paid calls). Only a pack item with a matching domain counts
  as the target; businesses without a website never match, so "Not in Maps"
  means "not found by website", and a SERP without a pack shows nothing.
- **Never guess a citation.** An AI Overview whose sources were not returned
  is "unknown", not "not cited", so the screen never tells a customer they
  are missing from an answer we did not read.
- **Count redirect results.** Queued checks ask DataForSEO to resolve
  `google.com/goto` results (free); a live one is matched by its breadcrumb
  site. Otherwise a ranking customer would read "not ranking".
- **Use what was paid for.** A partial result (40106) is billed for the pages
  returned, so the check reads those pages instead of failing.
- **Google-hosted sources.** Checks resolve google.com/goto redirects; one
  left unresolved makes the citation unknown when the site is not otherwise
  cited, never "not cited". A Google Maps card the overview cites counts as
  citing the site when it carries the site's own Maps pack name ("Cited
  (Maps)"): for local businesses Google often cites the listing, not a page.
  Other Maps cards are left out.
- **AI Overview sources are bought, and priced.** Owner decision 8 Dec 2026:
  every check sets `load_async_ai_overview` (+$0.002 live, +$0.0006 queued per
  task, refunded by DataForSEO when the overview was not asynchronous). The
  estimate (`SerpAIOverviewCostUSD`) holds that extra, so the credits shown before a
  check still cover what it can charge.
- **No poisoned-result check.** DataForSEO turned `resolve_poisoned_results` on
  by default on 21 Dec 2026 and bills one more SERP page for it (a top-40 check
  went from $0.0030 to $0.0036). Every check sends it as false, so the cost is
  the one shown. Trade-off: DataForSEO says 2-3% of result pages can be
  poisoned (other sites in the organic results), so a sudden drop can be false.
- **Never above the estimate.** If DataForSEO bills more than the held
  estimate, the customer pays the estimate and Uplumo the rest.
- **Day-1 report: buy once.** Three Labs calls, held at their ceiling (the
  history request is held at 13 rows, not the 1,000-row default) and shown
  before the click. A report is reused for 30 days per config and market; a
  click while one is being bought buys nothing. Sections that did load are
  kept even when another fails, because they were paid for. Markets Labs does
  not serve are refused before any call.
- **One active run per config**, and scheduled runs use the cheaper queue.
- **Workspace scope.** Every route checks the config belongs to the project in
  the URL.
