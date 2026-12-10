# Weekly SEO opportunities

Each week, on a day the customer picks, Uplumo chooses the top N things to do
on one website from its own Search Console data, buys DataForSEO detail for
only those N, writes one to three steps per card by rules (no model call) and
shows them on the **Opportunities** tab of the Google Search page. N comes from
the plan (`plans.Definition.WeeklyOpportunities`: Free 0, Basic 2, Pro 5,
Business 10) and is the hard upper bound of what is enriched and billed. Free
cards (a warning about other subdomains, pages that dropped out of Google) are
never enriched and take none of those places.

## Code map

| Part | File |
| --- | --- |
| Kinds, run and card types | `types.go` |
| Question, buying and brand words per language (RE2), long searches, site key | `languages.go` |
| Finding and ranking opportunities from Search Console data (own CTR curve, the site-scaled impressions floor, grouping by page, own-host filter) | `candidates.go` |
| Steps text from data | `steps.go` |
| DataForSEO purchase: keyword overview, queued SERPs, competitor pages | `enrich.go` |
| Tables and every SQL query (all scoped by organization and project) | `store.go` |
| Schedule, runs, free run, cache, done/ignore, proof | `service.go` |
| Weekly ticker (every instance ticks; one run per website per ISO week) | `scheduler.go` |
| Routes | `handler.go` |
| Free Search Console side | `backend/internal/gsc/opportunity_inputs.go` (on top of `insights.go`, `insights_analysis.go`); the "almost on page one" positions are `gsc.StrikingMinPosition` and `StrikingMaxPosition`, shared with the Google Search screens |
| Spend maximums and the Billing line | `backend/internal/billing/costs.go` (`OpportunityRunCeilings`, `OpportunityRunMaxCredits`) |
| Price of a keyword overview | `backend/internal/platform/dataforseo/pricing.go` (`KeywordOverviewCostUSD`) |
| Plan numbers and card line | `backend/internal/plans/catalog.go` (`WeeklyOpportunities`) |
| Free read of the customer's own page headings | `backend/internal/contenteditor/page_headings.go` |
| Screen | `frontend/src/client/features/search-performance/Opportunit*.tsx` |

## Routes (all `POST`, project access required)

| Route | What |
| --- | --- |
| `/api/v1/projects/{id}/opportunities/overview` | Everything the tab shows. Free reads of stored rows and one free connection check |
| `.../schedule` | `{enabled, weekday}`; turning it on needs a plan with opportunities |
| `.../run-free` | The website's one free run; answers at once, the run continues in the background |
| `.../status` | `{id, status: new\|done\|ignored}`; done reads the search once (free) as the "before" |
| `.../draft` | `{id}`; the Content Editor draft for a "Write new article" card: made once (clicks at once share one call, and across servers the draft id is claimed with a compare and set, the loser's draft is deleted), reopened on later clicks, made again only if the customer deleted it |
| `.../proof` | Done cards at least four weeks old, with Search Console now (up to 10 free reads) |

## Tables (migration `00069_gsc_opportunities.sql`)

`go_opportunity_schedules` (per website, off by default), `go_opportunity_runs`
(one per website per ISO week, `UNIQUE (project_id, week)`),
`go_opportunity_free_runs` (once ever per workspace and site address),
`go_opportunities` (the cards), `go_opportunity_enrichment_cache` (7 days).
Row level security is on; the Go server is the only reader.
