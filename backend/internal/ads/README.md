# Uplumo Ads (Google Ads)

Uplumo Ads lets a project use **its own Google Ads account** to create,
launch, pause and measure Google Search campaigns with a fixed total budget.
It lives at `ads.uplumo.com` (one Go server, one React build, a separate
host). It is a **paid add-on** on any paid plan, not part of a plan, and it
**never spends workspace credits**: the customer's ad money goes from their
Google account to Google. Uplumo earns only from the add-on.

Google Ads is the only platform today. The code is built so a second one is
one more `Provider` (see `provider.go`); no other platform exists in the
product, UI or copy.

## What it can do

- Connect the customer's own Google Ads account with Google OAuth (an agency
  manager account is supported: manager ID + client ID).
- Build a campaign in six steps: goal and page, location and audience,
  keywords, ad text (live preview, 30 / 90 character counters), budget and
  schedule, review.
- Keyword step: compare typed keywords with the project's own stored rank
  checks, saved keywords and Search Console (flags `already_free` for ranks
  1 to 3, `ads_can_fill` for 11 or lower), and suggest keywords from that data.
- Landing page check from the project's latest stored site audit.
- Audience: age, gender, household income, parental status (default everyone)
  with suggestions from the project's Google Analytics visitors and Uplumo
  Analytics countries.
- Save a draft (no Google call), send it to Google **paused** in one atomic
  mutate, then launch only after the customer approves the exact budget.
- Pause (never blocked), verify an uncertain outcome (read only), sync
  performance (5 minute cache), record leads and sales for profit and ROAS.
- Limits per tier: ad budget launched per 30 days, number of ad accounts, and a
  daily Google API operation quota per workspace and in total.

## Code map

Backend, `backend/internal/ads/` (package `ads`):

| File | Job |
| --- | --- |
| `provider.go` | `Provider` interface (the only methods the service calls), `Metrics`, `Reserve`; Google's `Metrics` query |
| `client.go` | Google Ads REST client (`v26`), one bounded request at a time, no retries, reserves operations before sending, `ProviderError` |
| `campaign.go` | `Draft` and its validation, the campaign mutate operations, create paused, read campaign, set enabled |
| `demographics.go` | `Demographics` choices become negative ad group criteria |
| `conversions.go` | Enabled conversion actions (goals) and the goal check |
| `targeting.go` | Location suggestions (`geoTargetConstants:suggest`), languages, locale from `Accept-Language` |
| `reconcile.go` | Find a campaign by its Uplumo name and settle an uncertain state (read only) |
| `report.go` | Performance sync with cache, sales, `Summary` (profit, ROAS, page leads) |
| `service.go` | Connect, draft, submit, launch/pause with every limit check |
| `setup.go` | Account list (with details), goals, targeting wrappers that check the add-on |
| `access.go` | The add-on (`Access`), spend limit with ECB conversion, `reserveSpend` under a row lock |
| `quota.go` | Daily Google operation quota in Postgres |
| `fx.go` | ECB daily reference rates cached 24 hours in Redis |
| `insights.go` | Keyword insights, landing check, audience suggestions, page leads |
| `repository.go` | SQL for connections, campaigns, drafts, claims |
| `handler.go` | HTTP routes, errors to status codes, the dashboard view |
| `host.go` | `ads.uplumo.com` host routing, redirect from `uplumo.com/ads/{projectId}` |
| `*_test.go`, `testdata/` | Tests with real Postgres and Redis and a fake Google; `testdata` holds the documented Google response shapes |

Outside the package: `backend/internal/plans/catalog.go` (tiers, prices,
limits, daily operations), `backend/internal/billing/ads.go` (grant, status,
`GET /api/v1/billing/ads`), `billing/topups.go` (checkout and payment grant
for the tiers), `backend/internal/google/oauth*.go` (the `ads` consent),
`backend/internal/site/site.go` and `templates/pricing.html` (the pricing
section), `backend/cmd/server/ads_sources.go` (Search Console and Google
Analytics adapters), `backend/internal/ga4/definitions.go` (`age` and
`gender` audience breakdowns), migration `00083_google_ads.sql`.

Frontend, `frontend/src/client/features/ads/`:

| File | Job |
| --- | --- |
| `adsApi.ts` | Zod schemas of every response, `adsRequest`, `AdsError` (status and code), money helpers |
| `AdsDashboard.tsx` | The page: top bar, add-on card, connect, campaign list and panel; the only load request is `GET .../ads` |
| `AddonPanel.tsx` | Tier, days left, spend / ad accounts / daily Google request meters; the three tiers with a Billing link when there is no add-on |
| `AdsTiers.tsx` | Tier cards (prices from the API), `daysLeft`, tier rules text |
| `AdsAddOnCard.tsx` | The buy card on the Billing page (uses the existing pack checkout) |
| `AdsFailure.tsx` | One error box: add-on missing (tier link), quota, expired grant (sign in again) |
| `ConnectFlow.tsx` | Sign in with Google, then choose the account (name, ID, currency, time zone, test badge) |
| `CampaignWizard.tsx` | The six steps (TanStack Form) |
| `wizardRules.ts` | Step validation and limits shared by the wizard and its tests |
| `KeywordInsightsPanel.tsx` | Flags, savings, one-click ideas |
| `LandingCheckPanel.tsx` | Saved audit result for the exact page, link to Fix-it |
| `AudiencePicker.tsx` | Demographic choices and the visitor-based suggestions |
| `AdPreview.tsx` | Google-style ad preview |
| `ReviewSummary.tsx` | Budget, currency, schedule, max CPC, share of the tier limit, "Google bills your account directly" |
| `CampaignPanel.tsx` | One campaign: status chip, review, actions (send, launch with approval, pause, verify) |
| `CampaignPerformance.tsx` | Metrics (empty cards hidden), page leads, sale form |
| `*.test.ts(x)` | Vitest tests |

Route: `frontend/src/routes/ads.$projectId.tsx`. The Billing page renders
`AdsAddOnCard` (`frontend/src/routes/_app/billing.tsx`).

## Tables (migration `00083_google_ads.sql`)

| Table | Columns that matter |
| --- | --- |
| `go_ads_connections` | PK `(project_id, provider)`. `provider` (`google`), `organization_id`, `user_id` (who connected), `grant_id` (the `account` row of the Google consent), `customer_id` (10 digits), `manager_id` (agency manager, or empty), `currency`, `time_zone`, `test_account` |
| `go_ads_campaigns` | `id`, `provider`, `project_id`, `organization_id`, `customer_id`, `draft` (JSON `Draft`), `provider_id` (Google campaign ID once created), `state`, `launched_at` / `launched_budget_micros` / `launched_currency` (the budget counted against the tier limit), unique `(provider, customer_id, provider_id)` |
| `go_ads_changes` | Audit log: `campaign_id`, `actor`, `action`, `created_at` |
| `go_ads_sales` | Customer-entered `qualified` / `won` / `lost` outcomes: `reference`, `booked_on`, `revenue_micros`, `refunds_micros`, `direct_cost_micros` |
| `go_ads_performance` | Last sync per campaign: spend, impressions, clicks, conversions, `primary_status`, `synced_at` (5 minute cache) |
| `go_ads_access` | PK `organization_id`: `pack_id` (tier), `period_start`, `active_until`, `periods` (30-day purchases of this tier in a row; each adds one period of spend allowance) |
| `go_ads_api_usage` | PK `(organization_id, provider, day)`: Google operations reserved that UTC day. `organization_id = ''` is the total for the whole Cloud project |

`go_billing_topups` carries the purchase (check constraint `go_billing_topups_one_kind`
allows the tiers: no credits, no sites, days > 0). Amounts are micros (1,000,000
= one currency unit) in the ad account's currency.

## Configuration

| Variable | Meaning |
| --- | --- |
| `GOOGLE_ADS_ENABLED` | `true` turns Uplumo Ads on (needs the Google OAuth client). `GET /api/v1/organization/context` returns it as `adsEnabled`; the sidebar shows the Ads link only when it is true |
| `GOOGLE_ADS_LIVE_ENABLED` | `true` allows real (non-test) accounts |
| `PADDLE_PRICE_ID_ADS_STARTER_30`, `_ADS_GROWTH_30`, `_ADS_SCALE_30` | One-time dollar prices |

There is no developer token: Google ended developer tokens on 9 Sep 2026 and
the API access level now belongs to the Google Cloud project of the OAuth
client (Explorer: 2,880 operations a day on production accounts; Basic access is
applied for on the Google Ads API Overview page in Cloud Console and needs
brand verification). Until the project is approved for live accounts Google
answers `CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION`; Uplumo returns
`ads_pending_access` and never retries. Setup steps are in `docs/DEPLOY.md`.

Tiers, prices and limits live only in `backend/internal/plans/catalog.go`
(`ads_starter_30`, `ads_growth_30`, `ads_scale_30`,
`AdsGoogleDailyOpsPerWorkspace = 300`, `AdsGoogleDailyOpsTotal = 2700`).

## API reference

Base: `/api/v1/projects/{projectId}/ads`. Every route needs a signed-in user
whose workspace owns the project. Browser calls from `ads.uplumo.com` use CORS
with credentials; POSTs must carry an `Origin` of `https://ads.uplumo.com` or
the main origin (else `403 invalid_origin`). **Reads** are open to every
member; **writes** need role `owner` or `admin` (else `403 ads_permission`).
Money is micros. Errors are `{"error":{"code","message"}}`.

Error codes any route may return: `workspace_required` 403, `invalid_origin`
403, `ads_permission` 403, `ads_unavailable` 503 (Ads not configured),
`ads_error` 500. Codes below are the ones specific to the route.

Add-on is "needed" where the route refuses with `ads_addon_required` (402)
when the workspace has no running tier (staff workspaces never need one).

| Route | Who | Add-on | Frontend caller |
| --- | --- | --- | --- |
| `GET ""` | any member | no | `AdsDashboard` (`useInfiniteQuery`) |
| `POST /oauth` | owner/admin | yes | `AdsDashboard` `oauth` |
| `POST /accounts` | owner/admin | yes | `ConnectFlow` `list` |
| `POST /connect` | owner/admin | yes | `ConnectFlow` `connect` |
| `POST /goals` | owner/admin | yes | `CampaignWizard` `goals` |
| `POST /targeting` | owner/admin | yes | `CampaignWizard` `lookup` |
| `POST /keywords/insights` | owner/admin | no | `KeywordInsightsPanel` |
| `POST /audience/suggestions` | owner/admin | no | `AudiencePicker` |
| `GET /landing-check` | any member | no | `LandingCheckPanel` |
| `POST /campaigns` | owner/admin | no | `CampaignWizard` `save` |
| `POST /campaigns/{id}/draft` | owner/admin | no | `CampaignWizard` `save` (edit) |
| `POST /campaigns/{id}/submit` | owner/admin | yes | `CampaignPanel` `action` |
| `POST /campaigns/{id}/launch` | owner/admin | yes | `CampaignPanel` `action` |
| `POST /campaigns/{id}/pause` | owner/admin | **never** | `CampaignPanel` `action` |
| `POST /campaigns/{id}/reconcile` | owner/admin | no | `CampaignPanel` `action` |
| `POST /campaigns/{id}/sales` | owner/admin | no | `CampaignPerformance` `sale` |
| `POST /campaigns/{id}/sync` | owner/admin | no | `CampaignPerformance` `performance` |
| `GET /campaigns/{id}/summary` | any member | no | `CampaignPerformance` `cached` |
| `GET /api/v1/billing/ads` | any member | n/a | `AdsAddOnCard` |
| `GET /api/ads/oauth/callback` | the signed-in user returning from Google | n/a | Google redirects the browser |

Shared shapes. `Account`: `{id, descriptiveName, currencyCode, timeZone,
manager: bool, testAccount: bool, status}`. `Campaign`: `{id, provider,
customerId, providerId?, state, draft, createdAt}`. `Draft`:
`{conversionAction, politicalDeclaration, name, landingPage, locationId,
languageId, keywords[], headlines[], descriptions[], budgetMicros,
maxCpcMicros, start, end, demographics}` with start and end as
`YYYY-MM-DD HH:MM:SS` in the account's time zone and `demographics` =
`{ageRanges?, genders?, incomes?, parental?}` (Google v26 enum names; empty =
everyone). Quota errors: `429 ads_quota`.

### `GET ""` (dashboard)

Query `after` (campaign cursor, optional). Response:

```json
{
  "configured": true, "canConnect": true, "canManage": true,
  "projectName": "Example Co",
  "account": {"id": "1234567890", "descriptiveName": "Pilot", "currencyCode": "USD",
              "timeZone": "UTC", "testAccount": true, "provider": "google", "managerId": ""},
  "campaigns": [{"id": "ABC", "provider": "google", "state": "paused", "providerId": "123", "draft": {}}],
  "next": "ABC", "grants": ["google-user"],
  "addon": {"active": true, "unlimited": false, "packId": "ads_starter_30",
            "name": "Uplumo Ads Starter (30 days)", "periodStart": "...", "activeUntil": "...",
            "tiers": [{"id": "ads_starter_30", "priceInr": 1499, "priceUsd": 29, "adsDays": 30,
                       "adSpendInr": 25000, "adSpendUsd": 500, "adAccounts": 1}],
            "canBuy": true, "currency": "USD",
            "spend": {"usedMicros": 300000000, "limitMicros": 500000000},
            "accountsUsed": 1, "accountsLimit": 1, "opsLeftToday": 250, "opsLimitPerDay": 300}
}
```

`account` is null until connected; `spend` is null without an account or when
the currency cannot be converted. Reads Uplumo's records only, asks no ad
platform. Errors: `invalid_ads_input` 400 (bad cursor).

### `POST /oauth`

Body `{}`. Response `{"url": "https://accounts.google.com/..."}`. The browser
goes there; Google returns to `GET /api/ads/oauth/callback` on `uplumo.com`,
which stores the grant (table `account`, provider `google-ads`) and redirects
to `/ads/{projectId}`, which redirects to `ads.uplumo.com` (with `?error=` if
it failed). Errors: `ads_addon_required` 402.

### `POST /accounts`

Body `{"provider"?: "google", "grant": string}`. Response
`{"accounts": [Account]}` (up to 10, name/currency/time zone each).
Errors: `ads_addon_required`, `ads_grant_unavailable` 409,
`ads_quota` 429, `ads_provider` 502, `ads_pending_access` 403,
`invalid_ads_input` 400 (unknown provider).

### `POST /connect`

Body `{"provider"?, "grant", "customer": "10 digits", "manager"?: "10 digits"}`.
Response: the `Account`. Errors: `ads_addon_required`, `ads_limit` 409 (tier's
ad account count), `invalid_ads_input` (not 10 digits, not enabled, not a
manager, test accounts only while `GOOGLE_ADS_LIVE_ENABLED` is off),
`ads_operation_pending` 409 (project already uses another account),
`ads_grant_unavailable`, `ads_quota`, `ads_provider`, `ads_pending_access`.

### `POST /goals`

Body `{}`. Response `{"goals": [{"id","resourceName","name","type","category"}]}`.
Errors: `ads_addon_required`, `ads_record_missing` 404 (not connected),
`ads_permission` (connected by someone else), `ads_grant_unavailable`,
`ads_quota`, `ads_provider`.

### `POST /targeting`

Body `{"location": "2 to 100 characters"}`; header `Accept-Language` picks the
locale (primary tag if two letters, else `en`). Response
`{"locations": [{"id","name"}], "languages": [{"id","name"}]}`. Errors as
`/goals` plus `invalid_ads_input`.

### `POST /keywords/insights`

Body `{"keywords": ["..."]}` (typed keywords, up to 100). Reads stored rank
checks, saved keywords and (if connected) Search Console; no Google Ads call.
Response:

```json
{"searchConsole": true,
 "checked": [{"keyword": "accountant near me", "sources": ["tracked"], "position": 2,
              "positionSource": "tracked", "clicks": 20, "impressions": 200,
              "flag": "already_free", "estimatedSavingsUsd": 90}],
 "suggestions": [{"keyword": "tax filing help", "sources": ["search_console"],
                  "position": 14.2, "impressions": 400, "flag": "ads_can_fill"}]}
```

`flag` is `already_free`, `ads_can_fill` or `""`. `estimatedSavingsUsd` only
when Search Console clicks and a stored CPC are both real.

### `POST /audience/suggestions`

Body `{}`. Response `{"analytics": bool, "countries": [{"code","share"}],
"ages": [{"value","label","users","keyEvents","suggested"}], "genders": [...]}`.
Lists are empty when data is missing or has under 10 key events (countries
need 20 visitors in 30 days).

### `GET /landing-check?url=https://...`

Response `{"found": bool, "auditedAt"?, "statusCode"?, "broken", "mobileScore"?,
"missingTitle", "missingDescription", "issues": [{"type","severity"}]}`.
`found` is false when no completed audit of this project covers the exact URL.
Errors: `invalid_ads_input` (not https).

### `POST /campaigns` and `POST /campaigns/{id}/draft`

Body: a `Draft`. Response: the `Campaign` (state `draft`). The edit route
replaces a `draft` or `rejected` campaign that Google has not created.
Errors: `invalid_ads_input` (validation message), `ads_record_missing`,
`ads_permission`, `ads_operation_pending` 409 (edit of a sent campaign).

### `POST /campaigns/{id}/submit`

Body `{}`. Response `{"ok": true}`. Creates the campaign **paused** in one
mutate. Errors: `ads_addon_required`, `ads_operation_pending` (another click
already claimed it), `invalid_ads_input` (draft no longer valid, or the conversion
goal is gone in Google: the draft goes to `rejected`), `ads_quota`,
`ads_provider`, `ads_pending_access`.

### `POST /campaigns/{id}/launch`

Body `{"customer","currency","budgetMicros"}` = the approved snapshot; must equal
the connection and the draft. Response `{"ok": true}`. Errors:
`ads_addon_required`, `invalid_ads_input` (approval mismatch, or Google's
campaign/budget changed), `ads_limit` 409 (over the tier's spend limit),
`ads_rates` 503 (cannot convert the currency), `ads_operation_pending`,
`ads_quota`, `ads_provider`.

### `POST /campaigns/{id}/pause`

Body `{}`. Response `{"ok": true}`. No add-on check. Errors:
`ads_operation_pending`, `ads_quota`, `ads_provider`.

### `POST /campaigns/{id}/reconcile`

Body `{}`. Read only: finds the campaign by name when its ID is unknown and
copies Google's status. Errors: `ads_operation_pending` (not uncertain),
`invalid_ads_input` (cannot confirm a unique campaign), `ads_quota`.

### `POST /campaigns/{id}/sales`

Body `{"stage": "qualified"|"won"|"lost", "reference", "bookedOn": "YYYY-MM-DD",
"revenueMicros", "refundsMicros", "directCostMicros": number|null}`. Response
`{"ok": true}`. Errors: `invalid_ads_input`.

### `POST /campaigns/{id}/sync` and `GET /campaigns/{id}/summary`

`sync` asks Google (2 operations) unless a sync is under 5 minutes old; both
return the stored `Summary`:

```json
{"primaryStatus": "ELIGIBLE", "spendMicros": 50000000, "impressions": 100, "clicks": 10,
 "conversions": 2, "qualified": 0, "lost": 0, "sales": 1, "netRevenueMicros": 90000000,
 "profitMicros": -20000000, "roas": 1.8, "asOf": "...",
 "pageLeads": {"path": "/contact", "leads": 4, "visitors": 3, "days": 30}}
```

`profitMicros` is null until every won sale has a direct cost; `roas` null
without sales and spend; `pageLeads` null without lead actions chosen in Uplumo
Analytics. `summary` returns `ads_record_missing` 404 before the first sync.

### `GET /api/v1/billing/ads`

`{active, packId, periodStart, activeUntil, periods, unlimited, tiers[], canBuy}`.
Buying uses `POST /api/v1/billing/topups/checkout {packId}` (the existing pack
checkout; Razorpay in INR, Paddle in USD).

## Roadmap (not built yet)

- **PR 2: AI agent.** Ad text and images written by an AI agent, Google Demand
  Gen and Performance Max campaigns, and an AI allowance per tier: Starter 20
  images and 2 videos, Growth 60 and 5, Scale 200 and 20 per 30 days.
- **PR 3: video and Meta Ads**, after Meta's app review.

None of this exists in the code, UI or public pages.
