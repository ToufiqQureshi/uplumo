# Business rules of the site audit

- **Bill what was used.** A finished or failed audit stores the pages it
  crawled as `pages_total`, and the Lighthouse checks it ran as
  `lighthouse_total`. The free plan's allowance adds these up; it used to add
  the page limit (50) even for a 10-page site. Migration `00081` gave back what
  older audits over-counted.
- **The page limit buys pages.** Photos, PDFs and other files are not
  fetched as pages, and redirects do not use the limit (they are capped at
  the same number again). A 50-page audit of a gallery site used to spend
  half its limit on JPGs.
- **No paid call without a click.** The crawl, the redirect probes and every
  check are free. The off-page card reads the cache only on open
  (`X-Cached-Only`), and buys only after a click that shows the cost from
  `billing/costs.go`; the cost shown equals what the spend guard charges.
  `retry: false`, no refetch on focus or reconnect, a double click is one
  request.
- **Never claim a check that did not run.** Orphan pages need a complete
  crawl (every page found was read) and a sitemap; an incomplete crawl reports
  none, and the shared report does not list the check as passed. The www and
  HTTPS redirect probes are never listed as passed: a skipped probe reports
  nothing. Audits from before these checks (`crawl_complete` null) do not list
  the new checks as passed either.
- **New checks are never "passed" by default.** Missing share tags (Open
  Graph) and JSON-LD that does not parse are reported per page, but older
  audits have no rows for them, so a report never lists them as passed.
- **Report the cause once.** A site served on both www and non-www is one
  critical issue, not dozens of duplicate titles; missing HSTS and missing
  canonical are one site-wide issue each; a broken URL is reported once with
  the pages that link to it.
- **One refusing site does not void a check.** External links on sites that
  block bots are left out; the check is called incomplete only when it ran out
  of time or verified fewer than half of the links. Before this, every audit
  showed "external checks incomplete" and never listed a broken external link.
- **A status is not an issue.** "External link checks are queued" means the
  audit is still working: the results screen shows it as a notice, and it
  is left out of every issue count, the GrowMy brief and reports
  (`LatestIssueSummary`).
- **Show only what the data supports.** No generic advice cards: the action
  plan, owner counts and off-page stats are built from this audit's own rows,
  and fields the provider did not return are hidden.
