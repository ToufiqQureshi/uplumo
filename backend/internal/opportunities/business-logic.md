# Weekly opportunities: rules that protect money and trust

- **Nothing paid without the owner of the site asking.** The schedule is off by
  default; the only paid starters are the weekly ticker (for a schedule the
  customer switched on) and the single free button. Page load, tab switch,
  focus and re-render read stored rows only. Tested: an off or never-saved
  schedule makes zero provider calls at any tick; opening the tab makes none.
- **The credits shown are the most that can be charged.** The screen, the run
  row and the spend holds all come from `billing.OpportunityRunMaxCredits`
  (two holds, each rounded up to whole credits). A run charges the provider's
  real cost, never above the holds. Tested for N = 2, 5, 10 against a fake
  provider: exact calls, exact credits, never over the shown maximum.
- **Skipped whole, never partial.** Not enough credits for the run: nothing is
  held, nothing is called, nothing is charged, and the tab says so. The spend
  guard stays the last word if the balance changes after the check.
- **One run per website per ISO week.** The run row is unique by (website,
  week); two servers, two schedulers, a double click or a click racing the
  ticker make one run. A run a restart interrupted is closed as failed and
  never started again (the provider may already have been paid).
- **The first run is free, once ever per site.** Keyed by workspace and the
  site's address, so deleting and re-creating the website does not give
  another. It goes through the spend guard like any run (our cost is recorded
  in `go_provider_spend` and `go_dataforseo_usage`) and charges the customer
  0, and needs no credit balance (sponsored work reserves nothing). A run that
  buys nothing (no connection, no data) gives the free run back, and so does
  one a restart cut short before it saved any card.
- **No automatic retry of paid calls.** One overview task, one SERP task per
  keyword, one read per page; a failure loses only itself.
- **No poisoned-result check.** SERP tasks send `resolve_poisoned_results:
  false`; left out, DataForSEO adds and bills one more page per search.
- **Cache before buying.** Same website + search + market within 7 days is
  reused; a cached run buys nothing and charges 0.
- **Never send what the provider rejects.** A market or language the SERP API
  does not serve is skipped (no call, no charge); a market without Labs skips
  only the overview; searches with advanced operators (5x price), empty, over
  120 characters or with control characters are not enriched.
- **Everything is scoped by workspace and project.** Every query names both;
  another workspace gets "not found" for reads and writes, and cannot read or
  write the enrichment cache.
- **The impressions floor scales with the site.** A search needs at least the
  site's own median impressions per search, never below 3 and never above 20
  (`Rules.FloorPercentile`, `FloorMin`, `FloorMax`). A fixed 20 hid every search
  of a young site; a floor of 3 on a big site is kept from noise by the next
  rule. This floor is the opportunities' own: the free "What changed" and
  insights analysis keeps its own floor of 20, untouched.
- **Nothing worth under a click is shown or bought.** A card must be worth at
  least `Rules.MinImpactClicks` (1) extra click a month. Candidates are
  filtered before enrichment, so a run never buys data for a card it will not
  show. If none passes the run is skipped as "not enough data": no call, no
  charge, the free run given back. A run that has only free cards also gives
  the free run back, as it bought nothing.
- **One page, one card.** Searches that rank almost on page one (positions
  `gsc.StrikingMinPosition` to `StrikingMaxPosition`, 8 to 20, the same on every
  screen) on the same page are one card; its keyword, and the only thing
  bought, is the strongest of them. A search a page of the site already ranks
  for is never "Write a new article": that card is only for a search no page
  shows for. A question ranking beyond 20 on an existing page is "Page ranks
  too low", an edit of that page.
- **Only your own host is edited.** Pages on the project's domain (and its
  www.) become normal cards. Pages on other hosts of the Search Console
  property are excluded from every kind and never enriched; if they had clicks,
  one free warning names them (the hosts come from the data). It has no
  provider call and no plan place.
- **A page Google no longer shows is checked, not refreshed.** When its
  impressions in the newest window are 0, the card is "Page dropped out of
  Google" (free, at most 3 a run, open the address and inspect it), never a
  refresh and never bought for.
- **Estimates come from the site's own numbers.** The extra clicks a month use
  the site's own median click rate per position (`gsc.ctrCurve`). Only when
  the site has fewer than 8 searches at a position are typical click rates
  used (`candidates.go fallbackCTR`), and the card then says so.
- **Words are data, not guesses.** Question and buying words live in one table
  per language (`languages.go`), chosen from the website's language (plus Hindi
  and Hinglish for India). An unlisted language gets the language-free
  long-search bucket only. Brand searches are excluded by the project's own
  name and domain.
- **No model call.** Steps are sentences built from the numbers and the
  bought data.
- **Honest screen.** Empty parts are hidden. "Estimated with typical click
  rates" is shown when it applies. The "Did it work?" card compares the
  customer's own Search Console numbers; it does not claim the change caused
  them.
