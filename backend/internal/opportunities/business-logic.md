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
- **Cache before buying.** Same website + search + market within 7 days is
  reused; a cached run buys nothing and charges 0.
- **Never send what the provider rejects.** A market or language the SERP API
  does not serve is skipped (no call, no charge); a market without Labs skips
  only the overview; searches with advanced operators (5x price), empty, over
  120 characters or with control characters are not enriched.
- **Everything is scoped by workspace and project.** Every query names both;
  another workspace gets "not found" for reads and writes, and cannot read or
  write the enrichment cache.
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
