# Flow: rank tracking

**Paid calls per click.** "Check now": one DataForSEO Google Organic Live
Advanced call per keyword and device (13 keywords on both devices = 26).
Scheduled checks: the same lookups on the cheaper queued endpoint, posted in
batches of up to 100. "Refresh metrics": the keyword metrics call. "Get
domain report": 3 Labs calls (ranked keywords, 12-month history, competitors),
or 0 when a report under 30 days old exists for the config's market. The
keywords call goes first; a domain with no rankings stops there (1 call), since
its history and competitors would be empty. Opening the
page, switching devices, filters, history, the AI Overview badge and summary:
0 paid calls.

## Check now

Detail screen -> `POST .../estimate-cost` (free) -> confirm when 50+ keywords
-> `POST .../checks/start` -> plan and credit checks, one active run per config
(`go_rank_check_runs_one_active_idx`) -> job queued -> `Checks.Execute` ->
`DataForSEOSerp.CheckLive` per keyword/device with a stable idempotency key, so
a retried job does not buy the same SERP twice -> `parseSerp` -> snapshots.

A billing error or an invalid field (40501) stops the run early: failed tasks
are still billed by DataForSEO.

## Scheduled check

`Scheduler` tick -> due configs, oldest first, capped per tick ->
`PostTasks` (queued) -> `CollectTask` polls -> `parseSerp` -> snapshots.

## What one SERP gives

`parseSerp` reads one response: the target's organic position (`rank_group`)
and URL, the SERP feature types, the top 20 organic results, and the AI
Overview's references (`ai_overview` item, its elements and their
components). The request sets `load_async_ai_overview` (+$0.002 live,
+$0.0006 queued, refunded when not needed), so an overview Google loads after
the page also comes with its sources. One that still has none is stored as
unknown, never as "not cited".

The same response's `local_pack` items become the Maps pack
(`go_rank_snapshots.map_pack`): the target's `rank_group` in the pack with its
rating and reviews, plus the first 5 businesses. Paid calls for this: 0.

The keyword is sent through `dataforseo.EscapeKeyword`: DataForSEO decodes
`%##` and reads `+` as a space, so a raw "c++" would search for "c".

Google serves many results and AI Overview sources, mostly on mobile, as
`google.com/goto` redirects. Live and queued checks set `resolve_goto_urls`
(no extra charge, up to 40 s slower), so DataForSEO returns the real pages;
rank checks use their own client with `SerpTimeout` (5 min, more than DataForSEO's 260 s limit, so a paid call is never cut off before its answer) since they run in
background jobs. `resultSite` still reads the breadcrumb for any redirect left
unresolved, and ignores breadcrumbs that are not a site.

A task that finishes with partial results (40106: some pages could not be
fetched, only the returned pages are billed) is read like a complete one.

## Day-1 domain report

Detail screen -> `report/latest` (free; shows the stored report and the cost,
or nothing where Labs has no data for the market) -> "Get domain report · up to
N credits" -> `report/generate` with `maxCostCredits` -> fresh report? return it
-> paid plan -> cost <= approved -> `ClaimReport` (row lock: a running claim or
a fresh report means no purchase, so five clicks buy once) -> the three Labs
calls at once, each with a stable idempotency key -> parsed sections stored,
failed ones named -> `FinishReport`. "Track" on a report keyword calls
`keywords/add` (free).

## Tabs

`?tab=` picks Rankings (default), keywords, pages, competitors or backlinks.
Keywords and Pages reuse the Domain Overview tables and endpoints for the
config's domain and market; they fetch only after "Load" is clicked (Labs, the
domain research cost), then page from the 12 h server cache. Competitors is
computed in the browser from the latest snapshots: 0 calls. Track calls
`keywords/add` (free).

## Results

`results/latest` reads the newest completed snapshot per keyword and device
plus the one it is compared with. The screen shows position, URL, SERP feature
badges (AI Overview as "Cited" / "Not cited" with the cited pages on hover) and
an AI Overview summary for the device shown, and a Maps column per device
("#2 · 4.1★ (3,100)", "Not in Maps" when a pack has no target, empty without a
pack).
