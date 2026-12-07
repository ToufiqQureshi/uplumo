# Flow: rank tracking

**Paid calls per click.** "Check now": one DataForSEO Google Organic Live
Advanced call per keyword and device (13 keywords on both devices = 26).
Scheduled checks: the same lookups on the cheaper queued endpoint, posted in
batches of up to 100. "Refresh metrics": the keyword metrics call. Opening the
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
Overview's references (`ai_overview` item and its elements). The request does
not set `load_async_ai_overview` (+$0.002 per call), so an overview Google
loads asynchronously is only seen when DataForSEO has it cached.

## Results

`results/latest` reads the newest completed snapshot per keyword and device
plus the one it is compared with. The screen shows position, URL, SERP feature
badges (AI Overview as "Cited" / "Not cited" with the cited pages on hover) and
an AI Overview summary for the device shown.
