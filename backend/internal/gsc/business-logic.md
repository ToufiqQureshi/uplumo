# Search Console: rules that protect trust

- **Read by default, write only on request.** The default connection asks for `webmasters.readonly` (the `webmasters` scope is sensitive and the app is not verified for it, so asking at connect would show every new user a Google warning). Only when the user presses Submit or Resubmit without the write scope, the answer is `gsc_write_scope_required` (no call to Google) and the screen offers "Allow Uplumo to submit sitemaps", which asks Google for `webmasters` on top of the existing grant (`include_granted_scopes`). Read features never depend on it. Uplumo has no call that deletes a sitemap; a mis-click must never drop one from Google. Google's "Request indexing" button has no API, and Uplumo does not imitate it.
- **No money on this path.** The analysis uses free reads only. A paid call
  added here must go through the spend guard and be asserted in a test.
- **No guessed brand.** Branded and non-branded exist only when the owner gave
  brand names (at most 20, 100 characters each, checked on the server).
- **No borrowed benchmarks.** "People skip this search" compares a search
  with the median CTR of the same site's other searches at the same rank,
  never with an industry average. A rank needs 8 other searches before it is
  trusted. Possible extra clicks are labelled an estimate.
- **Cut-offs are relative.** A search is judged only above the larger of 20
  impressions and 0.05% of the site's search impressions, so a small and a
  large site are each judged by their own size. All numbers live in
  `DefaultInsightRules`.
- **Real losses before estimates.** The top actions list measured lost clicks
  first, then estimates, then shared searches, at most two of one kind.
- **Branded searches are left out** of the competing-pages and CTR checks when
  brand names are known: a home page and an about page both showing for the
  brand is normal.
- **Say what was not read.** Lists report when the 10,000-row read was full,
  when the date range leaves no earlier period, and that Google hides rare
  searches.
- **Long-tail counts words.** A language written without spaces does not
  reach the long-tail count; the segment simply shows fewer searches.
- **Bad filters never reach Google.** A regex that does not compile is refused
  here, because a request Google rejects is wasted quota.
- **Brand split is Google's, not ours.** The Brand tab uses Google's own
  `brandedClassification`; Uplumo keeps no brand word list. It is never asked
  together with a keyword filter or for Discover and Google News, because
  Google would refuse the read.
- **Checks happen only on a click.** "Check with Google" is a URL Inspection
  call per page. Google allows 2,000 a day per property; Uplumo stops at 1,800
  per property per UTC day, counts once per page even when two tabs click
  together, caches a page for 24 hours per project, and never retries.
- **Never fetch what is not the customer's.** Sitemap files are read only on
  the property's host (any subdomain for a domain property), through the
  address-guarded client, with caps on files, addresses, size and time.
- **Not seen is not the same as not indexed.** "Never appeared" means no
  impressions in 3 months; the screen says so and shows Google's own reason
  only for pages the user checked.
- **No loops.** At most 10 sitemap submits per project per hour.
