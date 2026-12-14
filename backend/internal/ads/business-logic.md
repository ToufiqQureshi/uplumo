# Uplumo Ads business rules

Why each rule exists. The code wins if this ever disagrees: fix this file in
the same change.

## Where the money goes

- The customer's ad money goes from their Google account to Google. Uplumo
  never touches it and never charges workspace credits for Ads. Uplumo earns
  only from the add-on, so nothing in Ads can bill credits (there is no
  credit charge in the package).
- Tiers (owner, 14 Dec 2026), all in `plans/catalog.go` only: Starter
  ₹1,499 / $29 for 30 days, ₹25,000 / $500 ad budget, 1 ad account; Growth
  ₹4,999 / $99, ₹1,00,000 / $2,000, 3 accounts; Scale ₹14,999 / $299,
  ₹5,00,000 / $10,000, 10 accounts.
- Buyable only on paid plans (feature `ads_add_on`); Free cannot buy. The pack
  checkout, Razorpay (INR) and Paddle (USD, tax on top), receipts and the
  pricing page all read the catalog, so a price cannot differ between them.

- Nothing is sold or advertised while Uplumo Ads does not run: with
  `GOOGLE_ADS_ENABLED` off, `/pricing` hides the Ads tiers, the Billing card
  hides, and checkout of an Ads pack is refused (`billing.Service.EnableAds`).
  Nobody pays for a dashboard they cannot open.

## The add-on period

- `go_ads_access` holds the tier, `period_start`, `active_until` and `periods`.
- Same tier while it runs: `active_until` + 30 days, `periods` + 1, so the spend
  allowance is the tier's limit times `periods`.
- A different tier, or an ended one: a new period starts now at the new tier,
  `periods` = 1, full price. Nothing is prorated. The buy screen says so.
- Why: a 60-day purchase of a 30-day-limit tier must allow two periods of
  budget, and a tier change must not inherit another tier's allowance.

## Spend limit (checked at launch)

- At launch, the sum of the total budgets of the workspace's campaigns launched
  since `period_start`, plus this one, must be within the tier's limit.
- Currency: an INR account uses the INR limit, a USD account the USD limit. Any
  other currency converts the USD limit with the ECB daily reference rate
  (`eurofxref-daily.xml`, 10 second timeout, cached 24 hours in Redis). With
  accounts in several currencies each campaign counts as a share of its own
  currency's limit and the shares add up to at most 1.
- No rate = no launch (fail closed, `ads_rates`). A wrong guess could let a
  workspace spend more than it paid for.
- The check and the count are written while the workspace's `go_ads_access`
  row is locked, so two launches at once cannot both pass.
- A launch that fails before Google changes anything gives its count back; one
  that may have reached Google keeps it. A campaign already counted in this
  period is not counted again when it is paused and launched again.
- The budget counted is the campaign's fixed total (a CUSTOM_PERIOD budget in
  Google), so the limit is a real cap on what Google can spend.

## Ad account limit

Distinct `(provider, customer_id)` across the workspace may not exceed the
tier's ad accounts. It is enforced when connecting, under the same row lock.
The same account on a second project is still one account.

## Google API quota

- Google counts every operation, including failed ones, and the access level
  (Explorer: 2,880 a day on production accounts) belongs to Uplumo's Cloud
  project, shared by every customer.
- So each request first reserves its operations in `go_ads_api_usage`
  (workspace row and total row, one transaction, UTC day): 300 per workspace
  and 2,700 in total (margin below 2,880). Search = 1, suggest = 1, list = 1,
  a mutate = its number of operations. Reserved operations are never given
  back. Over the limit the request is refused before it is sent (`429`).
- Why per workspace: one customer must not use up everyone's day.

## What always works, what needs the add-on

- Dashboard, reports, sync, reconcile and **pause** work without the add-on:
  a customer must always be able to stop spending and see what happened.
- Connect, listing accounts, goals, targeting, send and launch need it. They
  spend Google operations and make new spend possible.
- Nothing pauses by itself when the add-on ends: Uplumo never changes a
  campaign without a customer click.
- When the daily quota refuses a pause, nothing was sent, so the campaign stays
  `enabled` and the customer can pause it after 00:00 UTC; it is not marked
  `uncertain`.

## No automatic retries, single claim

- A mutation is never retried (server or browser; mutations set
  `retry: false`). A repeated create could make a second campaign that spends.
- Send and launch first move the campaign to `submitting` or `updating` with
  one conditional update, so a double click or two tabs send one request.
- Create is one atomic mutate with `partialFailure: false` and status
  `PAUSED`; either everything exists, paused, or nothing does.
- If the outcome is unknown the campaign is `uncertain`; Verify with Google
  only reads. It looks the campaign up by the name Uplumo gave it and accepts
  only a unique match.
- Before enabling, Uplumo re-reads Google: status `PAUSED`, the approved total
  budget and the approved dates must still match, or it refuses.
- The approval snapshot (account, currency, budget) must equal what Uplumo
  holds, so the customer approves the number that will be used.

## Who can do what

Owners and admins manage (connect, draft, send, launch, pause, record sales);
members only read. The person who connected the account is the one whose
Google access is used, so others cannot act through it. Projects with a running
or unverified campaign cannot be archived. Every path reads `organization_id`
and `project_id`, so one workspace never sees another's campaigns.

## Provider-neutral

Connections and campaigns carry a `provider` (`google` only). The service uses
the `Provider` interface (accounts, goals, targeting, create paused, read,
enable, metrics, find by name). A second platform is another implementation;
nothing for it exists in the product until it is built.

## Honesty about data

- Keyword flags and suggestions use only the project's own stored rank checks,
  saved keywords and Search Console. A saving figure needs real clicks and a real
  stored CPC; otherwise only the flag is shown. No generic keyword ideas.
- The landing page check shows the latest stored audit of the exact URL and
  starts nothing. No audit, nothing shown.
- Audience suggestions need real data (at least 10 key events for age and gender,
  20 visitors for countries); otherwise nothing is suggested. Demographic choices
  are exclusions of every value not chosen (including "undetermined"), because
  Google shows ads to everyone unless a value is excluded.
- Leads on the landing page are labelled as such. Uplumo stores no ad click ID
  and the ads carry no campaign tag, so they are never presented as caused by a
  campaign.
- Profit appears only when every won sale has a direct cost; ROAS only with
  sales and spend. Empty cards are not shown.

## Access with Google

No developer token exists any more (ended 9 Sep 2026). If Google answers
`CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION` the customer is told Uplumo's access
is pending for live accounts and may use a test account; it is logged and never
retried.
