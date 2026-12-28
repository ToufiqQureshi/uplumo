# AI visibility: request flow and paid calls

## Opening any tab: 0 paid calls

Screen → `GET .../ai-search/tracking` (config, runs) → if a run finished,
`GET .../tracking/runs/{runId}` (answers). Overview and Answers compute
everything in the browser from
those answers (`aiVisibilityMetrics.ts`, `insights/*.ts`). Share of voice
comes from the tracked brands in those answers, not from a provider call.

Test a question and Look up any brand read their search from the URL but buy
nothing until the customer submits the form in this page load
(`userRequestedRun.ts`). A reload, bookmark, shared link, redirect from an
old URL or a "recent searches" link only fills the form.

## Question cards: 0 paid calls

Overview builds each question card in the browser (`questionInsights.ts`)
from the saved answers and their `details`. The data arrives with the
answer the check already bought (DataForSEO returns it in the same
`task_get`), so keeping it costs nothing; buttons only open the Content
Editor, the page in the editor or an external site.

## Where AI gets its answers: 0 paid calls

`classifySources` (`sourceTypes.ts`) sorts every site the saved answers cite
(the customer's own site left out) into competitor websites, listings and
profiles, and articles and other pages, and counts for each the answers that
cite it and those that do not name the customer. Browser only; no request.

## Visitors from AI: 0 paid calls

Overview also reads `GET /api/v1/projects/{id}/analytics/summary` for the
last 30 days (Uplumo's own analytics, no provider) and shows
`AiVisitorsCard`: visitors per AI assistant and the pages they landed on.
`ownCitedPaths` (`aiVisibilityMetrics.ts`) counts the saved answers that cite
each page of the customer's site, so a landing page AI also cites says so.
The card is hidden when AI sent no visitors.

## Changes since the previous check: 0 paid calls

Overview finds the previous run with the same `scopeKey`, reads its saved
answers with `GET .../tracking/runs/{previousId}` and compares
(`alertRules.ts`): lost and won mentions per question and engine, a
new negative answer, a business AI now recommends that is not tracked, and
sites AI started citing in answers that do not link the customer. Each
change links to `ai-visibility/prompts?q=…&e=…`, which opens that answer.

## Run a tracker check: 1 click = 1 run

Setup → **Review cost** → `POST .../tracking/estimate` (free) → **Run** →
`POST .../tracking/run` with the approved credits and an Idempotency-Key.
The server holds credits once for the whole run, then a worker sends one
DataForSEO task per question per engine:

| Engine             | DataForSEO endpoint                                | Price used                    |
| ------------------ | -------------------------------------------------- | ----------------------------- |
| ChatGPT, Gemini    | `ai_optimization/{engine}/llm_scraper` (standard)  | $0.0012 per answer            |
| Google AI Overview | `serp/google/organic` task (standard, AI Overview) | $0.0012 per answer            |
| Google AI Mode     | `serp/google/ai_mode` task (standard)              | $0.0012 per answer            |
| Claude, Perplexity | `ai_optimization/{engine}/llm_responses/live`      | hold $0.10, settled at actual |

Example: 20 questions × ChatGPT + Gemini + AI Overview = 60 answers =
$0.072 per check; weekly ≈ $0.31 a month. The hold settles to the real cost.
The AI Overview task turns `resolve_poisoned_results` off (one more billed
page otherwise). A partial result (task code 40106) is read, not dropped.
A second click while a run is queued or running gets `409`.

When the run ends (or times out), answers the provider accepted but never
delivered (`failed` with a task id) are refunded once:
`floor(n × $0.0012 × credits per $)` credits, in the same transaction that
sets `go_ai_tracking_runs.refunded_credits`. Setup's history shows it.

## Test a question: 1 submit = 1 to 4 answers

Form → `POST .../ai-search/prompt-explorer` → one `llm_responses/live` per
chosen model (ceiling `PromptExplorerCeilingUSD`). Answers are cached per
workspace, prompt, models and country for 7 days; a repeat is free.
Each answer also lists **Pages AI read but did not cite**: the provider's
`search_results` minus the cited URLs (compared without utm\_\* tags, the hash,
www. or a trailing slash: ChatGPT adds utm_source to cited links), from the same
response, so 0 extra calls. Answers cached before this show none.

## Look up any brand: 1 submit = up to 7 LLM Mentions tasks

Form → cost dialog (about the action's credits) → `POST .../brand-lookup` →
`llm_mentions/target_metrics`, then per platform a mentions sample and top
pages, plus one comparison per platform with competitors. $0.10 per task +
$0.001 per row. Cached 24 h per workspace and inputs; one flight per key.
**Sites ChatGPT checked** reads `search_results_domain` from the same
`target_metrics` task, minus the brand's own site and the sites already
listed as quoted: 0 extra calls.

## AI buttons: up to 15 credits per click

Answers **Read n answers that name you** (sentiment), Setup **Suggest
questions**: one OpenRouter
call each, never retried by the browser, charged at actual cost up to 15
credits. The sentiment button counts only answers that name the brand; the
server marks the rest `not_mentioned` for free.

Tests: `paid-refetch.test.ts` (no purchase from an opened URL, focus or
reconnect), `tests/ai-tracking.spec.ts` (every tab and old URL, zero paid
requests on load).
