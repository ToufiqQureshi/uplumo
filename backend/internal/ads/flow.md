# Uplumo Ads request flows

Notation: screen -> hook in `adsApi.ts` (`adsRequest`) -> route -> service
method -> repository/table and provider call. "ops" are Google Ads API
operations; every Google request first reserves its ops from
`go_ads_api_usage` (workspace row and total row, one transaction, never given
back, even when Google fails). Over the limit: `429 ads_quota`, nothing sent.
Nothing paid or quota-using runs on page load, tab switch or focus: the only
request on load is `GET ""` (Uplumo records only).

## Ops per click (asserted in `ads_test.go` against a fake Google)

| Click | Google ops | How |
| --- | --- | --- |
| Open the dashboard | 0 | `GET ""` reads Postgres |
| Find my ad accounts | 1 + one per account shown (max 10) | `listAccessibleCustomers` + a customer search each |
| Connect this account | 1 (2 through a manager) | customer search |
| Load my conversion goals | 1 | conversion action search |
| Find locations | 2 | `geoTargetConstants:suggest` (1) + languages search (1) |
| Check my keywords, Suggest from my visitors, landing check | 0 | stored data, Search Console and Google Analytics reads (free, not Ads ops) |
| Save draft | 0 | Postgres only |
| Send to Google | 1 + (6 + K + D) | goal check (1) + one mutate of 5 setup operations, K keywords, 1 ad and D demographic exclusions |
| Launch | 3 | goal check (1), campaign read (1), enable mutate (1) |
| Pause | 1 | one mutate |
| Verify with Google | 1 to 2 | find by name (1, only when the Google ID is unknown) + campaign read (1) |
| Sync from Google Ads | 2, or 0 within 5 minutes | totals search + goal conversions search |

D = demographic exclusions: for each of age, gender, income, parental status
the customer restricted, one negative criterion for every value not chosen,
plus the "undetermined" one (age 6 values + 1, gender 2 + 1, income 6 + 1,
parental 2 + 1). Choosing every value, or none, adds none.

## Campaign state machine

States (`go_ads_campaigns.state`): `draft`, `submitting`, `rejected`, `paused`,
`updating`, `enabled`, `uncertain`.

| From | To | Triggered by |
| --- | --- | --- |
| (new) | `draft` | Save draft (customer) |
| `draft`, `rejected` | `draft` | Edit draft (customer) |
| `draft`, `rejected` | `submitting` | Send to Google (customer), one atomic claim; a second click gets `ads_operation_pending` |
| `submitting` | `paused` | Google created the campaign paused |
| `submitting` | `rejected` | Google refused (400/401/403), the goal vanished, or the quota refused before sending |
| `submitting` | `uncertain` | Any other failure (timeout, 5xx): the request may have reached Google |
| `paused` | `updating` | Launch (customer, with the approved budget) |
| `enabled` | `updating` | Pause (customer) |
| `updating` | `enabled` | Google confirmed the enable |
| `updating` | `paused` | Google confirmed the pause, or the launch failed definitively |
| `updating` | `enabled` | A pause failed definitively (still running) |
| `updating`, `submitting` | `uncertain` | Failure that may have reached Google |
| `uncertain`, or stuck over 1 minute | `paused` / `enabled` | Verify with Google (customer): read only, copies Google's status |

Nothing moves a campaign without a customer click. A failed mutation is never
retried (server or browser).

## 1. Connect an account

1. `AdsDashboard` -> `oauth` mutation -> `POST /oauth` -> `requireAddon` ->
   `OAuthService.Start` -> returns the Google URL; browser leaves.
2. Google -> `GET /api/ads/oauth/callback` (uplumo.com) -> `OAuthService.Complete`
   saves the grant in `account` (provider `google-ads`) -> redirect
   `/ads/{projectId}` -> 303 to `ads.uplumo.com/ads/{projectId}`.
3. `ConnectFlow` "Find my ad accounts" -> `POST /accounts` -> `Service.Accounts`:
   add-on check, token from the grant, `Provider.Accounts` (1 op) +
   `Provider.Account` per account (1 op each). Quota and add-on checked first.
4. "Connect this account" -> `POST /connect` -> `Service.Connect`: add-on,
   token, (manager: `Account(manager)` must be a manager), `Account(customer)`
   must be enabled, not a manager, a test account unless live is on, valid time
   zone -> `Repository.Connect`: locks `go_ads_access`, counts distinct
   `(provider, customer_id)` of the workspace (limit = tier's ad accounts),
   upserts `go_ads_connections` (same project may only reconnect the same account).

## 2. Create a draft

1. `CampaignWizard` steps. "Load my conversion goals" -> `POST /goals` ->
   `Service.Goals` -> `ConversionGoals` (1 op). "Find locations" ->
   `POST /targeting` -> `Service.Targets` -> `Locations` + `Languages` (2 ops).
2. Keywords step: "Check my keywords" -> `POST /keywords/insights` ->
   `Service.KeywordInsights` -> `go_rank_tracking_*` + `go_rank_snapshots`
   (newest rank per keyword), `go_saved_keywords`, and Search Console (28 days
   ending 3 days ago) through `Service.Search`. 0 ops.
3. Goal and Review steps: `LandingCheckPanel` -> `GET /landing-check?url=` ->
   `Repository.LandingCheck` reading the newest completed `go_audits` row that
   has the exact URL (`go_audit_pages`, `go_audit_issues`,
   `go_audit_lighthouse_results`). No audit is started.
4. Location step: "Suggest from my visitors" -> `POST /audience/suggestions` ->
   `Service.AudienceSuggestions`: countries from `go_analytics_events`, ages and
   genders from Google Analytics (`Service.Audience`). 0 ops.
5. Save -> `POST /campaigns` (or `/draft` to edit) -> `Service.draft` validates
   (`Draft.validate`: HTTPS page on the project's domain, 3 to 90 day schedule,
   text limits, budget and CPC, demographics) -> `Repository.SaveDraft` or
   `EditDraft` (state `draft`). 0 ops.

## 3. Send to Google (submit)

`CampaignPanel` "Send to Google" -> `POST /campaigns/{id}/submit` ->
`Service.Submit`: add-on, credentials (connection owner only), validate ->
`Repository.Claim` (`draft|rejected` -> `submitting`, one winner) -> goal check
(1 op) -> `Provider.CreatePaused` (one mutate, `partialFailure:false`,
campaign `PAUSED`) -> `Repository.Finish` writes the state and a
`go_ads_changes` row.

## 4. Approve and launch

1. `CampaignPanel`: the "I approve up to ..." checkbox enables Launch.
2. `POST /campaigns/{id}/launch` with `{customer, currency, budgetMicros}` ->
   `Service.SetEnabled(true)`: add-on, credentials, approval must equal the
   connection and the draft -> `Claim` (`paused|enabled` -> `updating`).
3. `reserveSpend`: locks the workspace's `go_ads_access` row, counts campaigns
   launched since `period_start` (`launched_budget_micros` per currency), adds
   this budget, and refuses over the limit (`ads_limit`); an INR or USD account
   uses its own limit, any other currency converts the USD limit with the
   cached ECB rate and fails closed (`ads_rates`). It writes `launched_at`,
   `launched_budget_micros`, `launched_currency`. A campaign already counted
   in this period is not counted twice.
4. Goal check (1 op) and campaign read (1 op): Google must still show
   `PAUSED` with the approved total budget and dates, or the launch is refused
   and the spend count is released.
5. Enable mutate (1 op). Success -> `enabled`. Definitive refusal -> back to
   `paused` and the count released. Unsure -> `uncertain`, count kept.

## 5. Pause

`POST /campaigns/{id}/pause` -> `SetEnabled(false)`: no add-on check, no
approval, `Claim` -> one mutate (1 op) -> `paused`. If the daily quota refuses,
nothing was sent: the campaign stays `enabled` (not `uncertain`) and can be
paused after 00:00 UTC. The add-on ending never pauses anything by itself.

## 6. Verify with Google (reconcile)

`POST /campaigns/{id}/reconcile` -> `Service.Reconcile`: only for `uncertain`
or `submitting`/`updating` older than 1 minute. `FindCampaign` by the name
`Uplumo-{id} | ...` when the Google ID is unknown (1 op, must be unique),
`Campaign` read (1 op), then `Finish` to `paused` or `enabled`. Never creates
or enables anything.

## 7. Sync performance and record a sale

- Sync: `POST /campaigns/{id}/sync` -> `SyncSummary`: advisory lock per
  campaign, 5 minute cache in `go_ads_performance`, else `Provider.Metrics`
  (2 ops) -> store -> `Repository.Summary` (adds sales, profit, ROAS and
  `pageLeads`).
- Sale: `POST /campaigns/{id}/sales` -> `Repository.SaveSale` upserts into
  `go_ads_sales` (a reference cannot move between campaigns). 0 ops.
- Leads: `Repository.pageLeads` counts the lead actions the owner chose in
  Uplumo Analytics (`go_analytics_lead_events`) on the landing page path in
  the last 30 days (`go_analytics_custom_events`). It is labelled as leads on
  the page, never as caused by the ad: Uplumo stores no ad click ID and the
  ads carry no campaign tag.

## 8. Buy or change the add-on

1. `AddonPanel` (ads host) links to `uplumo.com/billing#ads-addon`.
2. `AdsAddOnCard` (Billing) -> `GET /api/v1/billing/ads` ->
   `Service.AdsOffer` -> `usePackCheckout` -> `POST /api/v1/billing/topups/checkout
   {packId}` -> `CheckoutTopUp` (plan must allow `ads_add_on`; Free cannot buy;
   Razorpay order in INR or Paddle transaction in USD).
3. The signed webhook -> `grantTopUp` -> `grantAdsTx`: same tier while running
   -> `active_until` + 30 days and `periods` + 1; any other tier, or an ended
   one -> `period_start` now, 30 days, `periods` 1 (full price, nothing
   prorated). The receipt names the tier.
