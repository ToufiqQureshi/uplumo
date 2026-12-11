# AI visibility

One page, `/p/$projectId/ai-visibility`, that shows what ChatGPT, Gemini,
Google AI Overview, Google AI Mode, Perplexity and Claude answer when customers ask the
questions a workspace tracks, and who they recommend. Every number links to
the saved answer behind it.

## Tabs (each is its own route)

| Tab      | Route                    | Component                                                           | Reads                                        |
| -------- | ------------------------ | ------------------------------------------------------------------- | -------------------------------------------- |
| Overview | `ai-visibility/`         | `AiOverviewPage.tsx`, `components/QuestionCard`, `QuestionEvidence` | latest tracker run, analytics summary (free) |
| Answers  | `ai-visibility/prompts`  | `AiPromptsPage.tsx`, `insights/AiSentimentSection.tsx`              | latest run (free); sentiment is paid         |
| Research | `ai-visibility/test`     | `PromptExplorerPage.tsx` under `ResearchSwitch`                     | paid, on submit only                         |
| Research | `ai-visibility/research` | `BrandLookupPage.tsx` under `ResearchSwitch`                        | paid, on submit only                         |
| Setup    | `ai-visibility/setup`    | `PromptTrackingPage.tsx`, `TrackingForm`                            | tracker config, runs, answers                |

The layout route `routes/_app/p/$projectId/ai-visibility.tsx` renders the
header and `AiVisibilityTabs.tsx`. The old addresses (`prompt-tracking`,
`prompt-explorer`, `brand-lookup`, `ai-opportunities`, `ai-sentiment`,
`prompt-ideas`, and the former tabs `opportunities`, `sentiment`, `ideas`)
redirect to the tab that now holds them.

## Code map

- `aiVisibilityMetrics.ts`: verdict sentence, share of voice, per-engine
  rates, the question × engine matrix, own pages AI cites (`ownCitedPaths`),
  and `checkFreshness` (is the latest check older
  than its schedule). Pure functions over saved answers.
- `questionInsights.ts`: per question, what each engine answered, who it
  chose, the pages it cited or only found, and the reasons and next steps
  shown on the Overview cards. Built from `details` (below); pure, free.
- `sourceTypes.ts`, `components/SourceTypes.tsx`: every site AI cited,
  sorted into competitor websites, listings and profiles, and articles and
  other pages, from the saved answers (rules in `business-logic.md`).
- `alertRules.ts`, `VisibilityAlerts.tsx`: what changed since the
  previous comparable check, on the Overview.
- `userRequestedRun.ts`: marks a search the customer submitted in this page
  load, so an opened URL never buys anything.
- `trackingApi.ts`, `aiSearchApi.ts`: API clients and Zod schemas.
- `platformLabels.ts`: the one place engine names live (`engineLabel`).

## API (Go, `backend/internal/aisearch`)

- `GET  /api/v1/projects/{id}/ai-search/tracking`: config, runs, metrics
- `GET  /api/v1/projects/{id}/ai-search/tracking/runs/{runId}`: answers
- `POST .../tracking/save`, `.../tracking/estimate`: free
- `POST .../tracking/run`: paid, one credit hold per run
- `POST .../tracking/runs/{runId}/sentiment`: paid (OpenRouter)
- `POST .../ai-search/prompt-explorer`, `.../ai-search/brand-lookup`: paid

Tables: `go_ai_trackers`, `go_ai_tracking_runs`, `go_ai_tracking_answers`.
`go_ai_tracking_answers.details` (migration 00064) keeps the rest of each
paid answer instead of dropping it: the AI's web searches
(`fan_out_queries`), pages it found (`search_results`), ads, business cards
with ratings, products with prices (ChatGPT), and Google's organic results
next to an AI Overview. Parsed in `backend/internal/aisearch/tracking_details.go`.
Gemini's scraper returns none of these. Claude returns searches and found
pages; Perplexity's saved answers have found pages but no searches.
