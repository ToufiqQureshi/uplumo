# Weekly opportunities flow

## Opening the tab: 0 paid calls

`OpportunitiesTab` -> `POST .../opportunities/overview` -> `Service.Overview`:
the project, the plan's number, one Search Console connection lookup, the
schedule, the latest run, the latest run's cards, the credit balance and the
free-run ledger. All database reads. No provider is called, nothing is held.
While a run is `running` the tab reads the overview again every 15 seconds
(still free). Switching tabs or focusing the window never buys anything.
`schedule` (toggle, day) only saves a row. `status` marks a card done, ignored
or new: done makes one free Search Console read (`GetQueryMetrics`). `proof`
makes up to ten free Search Console reads, only after the customer presses
"Show results".

## Find pages to improve

**Find pages to improve** is a read-only preview. The button posts the four
optional page and search patterns to `POST .../opportunities/preview`. The
server validates RE2, scopes the project and plan, and applies all filters in
Google before ranking candidates with the existing rules. It reads up to six
free Search Console reports and uses the page-and-search rows as evidence.
Opening the tab, editing filters, and focusing the window make zero preview
reads. One submitted preview costs 0 credits and creates no weekly run.

## What starts paid work

Only two things, and nothing else:

1. **The weekly ticker** (`Ticker.Tick`, every 10 minutes on every server
   instance, started in `cmd/server/main.go`). It reads enabled schedules whose
   website has no run in this ISO week and is not set to skip it, and starts
   those whose day has come (the chosen UTC weekday from 06:00). The claim is
   the insert of the run row: `UNIQUE (project_id, week)`, so six schedulers
   or two servers start one run.
2. **"Run now (free)"** (`run-free`). It takes the same week row and the free
   ledger row in one transaction. Two clicks, or a click racing the ticker,
   start one run; the others get `already_ran_this_week` / `free_run_used`.

A schedule that is off, or was never saved, is never read as due. Switching a
schedule on (or moving its day) on or after that day this week sets
`skip_week` to this week, so saving never charges at once.

## One run (`Service.execute`)

1. Claim (above). `max_credits` on the row is the exact maximum shown to the
   customer for this website.
2. Read Search Console (free): `GetOpportunityInputs`, brand names from the
   project name and domain, last three months, up to 6 reads.
3. `SelectCandidates`: the impressions floor is worked out from the site's own
   searches; searches on pages of other hosts are set aside; searches almost on
   page one on one page become one card; every paid kind is ranked by extra
   clicks a month from the site's own click-through curve; anything under one
   click a month, and anything done or ignored (last 8 weeks), is removed; the
   top N are kept. The free cards (subdomain warning, pages that dropped out of
   Google) are added on top and are never enriched. No candidates at all: the
   run is skipped as not enough data, 0 calls, free run given back.
4. Reuse cached enrichment (same website + search + market within 7 days).
   Only the N paid cards' keywords are looked up and bought: one keyword per
   card, however many searches the card groups. A run with only free cards
   makes none of the calls below and gives the free run back.
5. Credit pre-check for what is left to buy (skipped whole when short: nothing
   held, nothing charged, the free run is given back).
6. `Enricher.Enrich` for the uncached keywords, in two holds:
   - **Hold A** (`DoBudgeted`, ceiling = overview + queued SERPs):
     1. one `dataforseo_labs/google/keyword_overview/live` task with all the
        keywords (skipped in a market Labs does not serve), then
     2. one `serp/google/organic/task_post` with one task per keyword
        (Standard queue, depth 10).
   - Free reads of each task (`task_get`, unmetered, polled up to six rounds,
     2-3 minutes apart; a task not ready is left without a SERP, never
     re-bought).
   - **Hold B** (`DoBudgeted`, ceiling = the page reads): one
     `on_page/content_parsing/live` per top-3 organic result that is not the
     customer's own site (3 per keyword), sent in parallel (at most 5 at
     once) inside the same hold; the operation waits for all of them before it
     settles, so the charge and the usage rows are exactly those of a serial
     run.
7. Free: read each existing page's own headings (SSRF-guarded fetch).
8. Write the cards with steps, close the run with the credits charged.

## Paid calls per run (billed tasks, N = plan number)

Verified against docs.dataforseo.com on 4 Dec 2026: keyword overview takes up
to 700 keywords of up to 80 characters and bills per request plus a row per
keyword; the Standard-queue SERP post takes up to 100 tasks and bills per 10
results (`load_async_ai_overview` would add $0.0006 and is not sent); content
parsing is one task per request.

| Plan | N | Labs | SERP tasks | Page reads | Billed tasks | Maximum credits |
| --- | --- | --- | --- | --- | --- | --- |
| Basic | 2 | 1 | 2 | 6 | 9 | 20 (18 + 2) |
| Pro | 5 | 1 | 5 | 15 | 21 | 23 (20 + 3) |
| Business | 10 | 1 | 10 | 30 | 41 | 31 (25 + 6) |

HTTP requests: 1 overview, 1 task_post, N free task_get reads per poll round,
3N page reads. The maximum is `billing.OpportunityRunMaxCredits(N, labs)`: the
two holds rounded up to whole credits, exactly as the spend guard reserves
them, and the same function feeds the screen. Prices used: overview $0.012 +
$0.00012 per keyword, queued SERP $0.0006, page read $0.00015. Fewer
opportunities, a cached keyword, a market without Labs or a failed read make
the run cheaper, never dearer: the guard settles at the provider's real cost
and never above the hold. A market DataForSEO does not serve for SERPs
(`SupportsSerp`) makes no paid call at all.

The numbers above are ceilings. A card that groups 52 searches on one page still
buys one keyword: a plan-2 run for that site is 1 overview, 1 task_post with 1
task, 1 task_get and 3 page reads (5 billed tasks, asserted in
`TestAFamilyOfSearchesOnOnePageBuysExactlyOneKeyword`). A run with nothing worth
a click a month, or with only free cards, makes 0 calls and charges 0
(`TestARunWithNothingWorthBuyingIsSkippedAndKeepsTheFreeRun`,
`TestSpamSubdomainsAndADeadPageCostNothing`). The shown maximum is unchanged.

The first run of a website is free and sponsored (`spend.WithSponsored`): the
spend guard reserves no credits for it (a paid-plan workspace with 0 credits
still gets it) and never charges the customer, while the provider cost still
lands in `go_provider_spend` and `go_dataforseo_usage`, still counts against
the global daily limit, and is logged at Info (a real unrecovered cost stays an
Error). A free run that a restart cut short before it saved any card gives the
free run back.

"Write new article" (`.../draft`) saves a Content Editor draft once per card
(0 paid calls); later clicks reopen it. The Billing forecast
(`Service.ScheduledCredits`) counts each switched-on schedule's exact maximum
times the runs in the period, minus the site's unused free run.

Nothing is retried: a failed overview, a failed SERP or an unreadable page
loses only itself and is not requested again in the run. A failed keyword is
not cached, so the next week may buy it again.
