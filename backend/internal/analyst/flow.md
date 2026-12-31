# Flow

## The brief (written for the weekly email and the report)

`Service.Build` (called by the weekly job and the report):

1. It reads each source once, each with a 45 s timeout:
   - Search Console: one insights read, two totals reads and one page read
     (top 10 pages by clicks, used by the chat) (free Google API).
   - Google Analytics: one overview batch with a compare range (free Google API).
   - Rank tracking: stored results of up to 3 tracked domains (database).
   - Opportunities: cards of the latest completed run under 14 days old (database).
   - Site audit: issue counts of the latest completed audit (database).
   - AI visibility: the latest finished check and the one before
     (`sitereport.AITracking`, database). It never starts a check.
2. `Compose` writes the brief.

**Paid calls: 0. Credits: 0.** A failing source is left out of
the brief and logged; it never fails the whole brief.

## Weekly email (job, every 10 minutes)

`Service.Run` -> `RunDue`

1. `queue`: for each enabled schedule whose weekday 08:00 UTC has come this
   ISO week, and which was turned on before that time, insert the week's row
   (`ON CONFLICT DO NOTHING`: one per website per week, across replicas).
   Schedules are read 500 at a time by project ID, skipping those already
   queued this week, so every schedule is reached however many there are.
2. `claim`: one pending row with `FOR UPDATE SKIP LOCKED` and a 15-minute lease.
3. `work`: add-on still running? schedule still on? Build the brief once and store
   it; an empty brief is skipped; email each recipient not yet sent; record
   each send.
4. A failed send is retried after 5 min, doubling to 2 h, at most 6 attempts.
   A retry reuses the stored brief and skips recipients already sent.

**Paid calls per week per website: 0. Credits: 0.** Emails: one per
recipient (max 5) per week.

## Buying or renewing GrowMy (one click)

GrowMy screen or Billing -> `POST /api/v1/billing/topups/checkout`
`{packId: "rifza_30"}` -> a Razorpay order (₹5,499) or a Paddle transaction
($69 + tax) -> payment window -> signed webhook -> `grantTopUp` ->
`grantRifzaTx`: `active_until = max(active_until, now) + 30 days`,
`credits_left += 15,000` (an ended period's credits are dropped first).
No workspace credits are granted. A second click reuses the open order;
only the signed webhook grants, once per order.

## Ask GrowMy (chat)

Quick replies ("What should I do first?" and the like) are answered on the
screen from this week's brief: **0 paid calls, 0 credits.**

A typed question: screen -> `POST /analyst/chat/ask` `{question,
idempotencyKey, useWorkspaceCredits, chatId}` -> `Service.Ask` -> a Google
ADK `llmagent` (`adk.go`) whose model is `platform/adkmodel` over the
OpenRouter client and whose tools are GrowMy's own; the runner keeps one
ADK session per question in Postgres (`platform/adksession`), started with
the chat's earlier questions and answers as text only (never their tool
output, so a long chat does not pay for old lookups again). Tools run one
after another in the model's order.

1. Add-on check, question checks (1–2,000 characters), claim the turn row by
   `(project, idempotencyKey)`: a replay returns the stored answer, one still
   running answers 409. Nothing is paid twice.
2. Up to **6 model steps** (ADK `MaxLLMCalls`) on OpenRouter (`deepseek/deepseek-v4-pro-0813`,
   `RIFZA_MODEL` overrides; providers capped at $1 / $5 per million tokens,
   no data collection). Each step is held at its ceiling (`MaxCostUSD`) and
   settled at the cost OpenRouter reports. The last step has no tools, so
   it must answer. Each step may write up to 4,000 tokens, thinking
   included (at 1,500 DeepSeek often thought until the budget ran out). A
   step that runs out before answering fails the question with "ask about
   one page or one search" (422, never retried); an answer stopped at the
   budget ends with a "cut short, ask continue" note.
3. Tools: free reads (Search Console, Analytics, rank checks,
   opportunities, site audit, AI visibility, Local Visibility, the saved
   backlink overview, one page of the website through the content editor's
   SSRF-guarded reader, the Fix it pages; `sitetools.go`), `change_title`
   (Fix it apply after the owner's yes; publishing stays their click) and **at most 3 paid DataForSEO lookups** per
   answer, each a fixed, bounded request:
   - `keyword_metrics`: Labs keyword overview, ≤ 10 keywords, ≤ $0.0132.
   - `competitors`: Labs competitors, limit 10, ≤ $0.0132.
   - `google_results`: live SERP depth 10, $0.002, real page links
     (`resolve_goto_urls`), poisoned-result check off (it would double the price).
   A lookup DataForSEO failed is told to the model as "could not be read",
   never as an empty result; it is not charged.
   Each paid tool needs the owner's yes (ADK tool confirmation): the answer
   stops, the turn is `waiting` with `approval` (the lookups, each priced by
   `dataforseo.EstimateUSD` of the exact request, and their total), and
   nothing is bought. `POST /analyst/chat/approve {turnId, approve}` claims
   the waiting turn once (a second click or tab gets 400) and resumes the
   same ADK session: yes buys them, no answers without them. The six-step
   limit counts the steps before and after the wait (`steps`).
4. Every hold carries `spend.WithRifzaCredits`: the guard spends the GrowMy
   add-on's credits (`go_rifza_holds`), never the workspace's. Out of GrowMy
   credits answers 402 `rifza_credits`; the screen asks, and only a yes
   resends with `useWorkspaceCredits` (new key), spending plan credits.

**Paid calls per answer: 1–6 model steps + 0–3 lookups.** Typical answer
(2–3 steps, no lookup): about $0.01, ~15 GrowMy credits. Worst case (6 steps
at the price cap, 3 lookups): about $0.13, ~170 GrowMy credits. 15,000 GrowMy
credits are ~90 worst-case or several hundred typical answers.

## Weekly report (job, and the Write report button)

The 10-minute job (`RunReports`), for websites whose workspace has a running
add-on with GrowMy credits left and no report this ISO week, at most 5 per
tick; or the screen's `POST /analyst/report/write`.

1. Claim the week: insert `(project, week)` as running. A second replica,
   tick or click finds the row and pays nothing. The job never retries a
   failed week; the owner's button may.
2. Read the sources once (free, as the brief) and write the brief by rules.
   Propose a site audit when there is none or it is over 30 days old.
3. A week with nothing to say is stored without a model call: **0 credits**.
4. Otherwise **one model call**, no tools, JSON format (only providers that
   support it), at most 1,400 output tokens, on
   GrowMy credits (staff: sponsored): the summary and, per finding, why it
   matters and the next step. Only refs that exist are kept; text that is not
   the JSON asked for is dropped. About 10–20 GrowMy credits.

**Paid calls per website per week: 0 or 1.** Opening the page reads rows only.

## GrowMy's work (tasks)

Proposed by the report or by the chat's free `propose_site_audit` tool;
shown under GrowMy's work. `tasks/approve` claims the proposal (status
proposed -> running, once) and starts the audit through the audit service
with the Site Audit screen's plan limits, without JavaScript rendering:
**0 paid calls, 0 credits**. `tasks` reads each running audit's status
(a database read) and marks it done or failed. It also reads the
project's newest completed audit (one row, only when an audit proposal is
open or failed): an audit that finished after the proposal, from any
screen, settles it as done with that audit, so GrowMy never asks for work
already done.

`report` also returns `latestAuditAt` (one row read), so the screen can
say when a newer site audit is not in the report.

## What GrowMy knows (memory)

Screen card -> `POST /analyst/memory`, `memory/add`, `memory/update`,
`memory/delete` -> `memory.go` -> `go_rifza_facts`. Rows only: **0 paid calls,
0 credits.** `add` takes a per-website advisory lock, so the 30-fact limit
holds under concurrent requests. Undo after a delete is one `memory/add`
call with the deleted fact's topic and text.

In the chat, the facts and the still-open questions go into GrowMy's
instructions for every model step. `remember` (free tool, at most 3 per
answer) saves a fact with source `growmy`. Cost: the facts add at most
~3,000 input tokens per step: typically 2–3 GrowMy credits per answer,
at most ~20 (6 steps at the price cap).

## Renewal reminders (same 10-minute job)

`RemindRenewals`: for add-ons ending within a day (then within three days,
but more than one), claim the reminder with a conditional update of
`reminded_last_for` / `reminded_early_for` to the current end date, email
every owner and admin, and release the claim if nobody was reached. Emails:
at most two per period per owner or admin. Paid calls: 0.

## Chats

`chat/turns {chatId}` reads one chat (the latest when empty); `chat/list`
lists the website's chats with their first question; `chat/clear` starts a
new chat and keeps the earlier ones (an unused newest chat is reused).
Rows only: **0 paid calls, 0 credits.**
