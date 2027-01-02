# Deploying Uplumo

Uplumo runs on Railway as one service built from the root `Dockerfile`, plus a
Redis database on Railway. Postgres is a Supabase project, not a Railway
database. The server applies database migrations itself
every time it starts.

Secrets go into Railway variables only. Never put them in the repo or in chat.

## Shipping a change

The `uplumo` service's source is branch `main`, so every merge to `main`
starts a production deploy (seen on 12 Nov 2026: merging #308 built its merge
commit within a minute). To redeploy without a merge, open the service in
Railway and deploy the latest commit. Changing a variable also redeploys.

If Railway shows "Could not load branches", its GitHub link is broken and
neither of those works. Deploy from a checkout of `main` with the Railway CLI
instead (`railway login` once):

```sh
git fetch origin && git checkout --detach origin/main
railway up --project 12af3d2f-29fa-41da-8a61-5a485a96fafa --service uplumo -e production
```

Always pass `--project` when the checkout is not linked (a fresh worktree is
not): without it `railway up` creates a new, empty Railway project named after
the folder and deploys there (it happened on 3 Nov 2026).

After a deploy, require `https://uplumo.com/readyz` to return 200, then open the
page you changed. `/api/health` is only process liveness; `/readyz` checks
Postgres and Redis with bounded timeouts. Railway uses `/readyz` before routing
traffic to a replacement deployment.

## 1. Create the project

1. Create the Postgres database in Supabase. In Railway, create a project and add **Redis**.
2. Add a service from the GitHub repo `ToufiqQureshi/uplumo`, branch `main`.
   The service's build and deploy settings (Dockerfile build, `/readyz`
   healthcheck, 5 restarts) live in `.railway/railway.ts`. Railway does not
   read it on deploy: after changing it, from the repo root run
   `npm install --prefix .railway`, then `railway config plan` and
   `railway config apply`. On Windows the SDK cannot find the CLI from its
   npm shim; run it as `env "_=$R" "$R" config plan` with `R` set to the
   path of `@railway/cli/bin/railway.exe`.

## 2. Set the variables

Required, or the server does not start:

| Variable             | Value                                                                                              |
| -------------------- | -------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`       | The Supabase Postgres connection string                                                            |
| `REDIS_URL`          | `${{Redis.REDIS_URL}}`                                                                             |
| `BETTER_AUTH_SECRET` | 32 or more random characters. Never change it later: it signs sessions and encrypts Google tokens. |
| `PUBLIC_URL`         | `https://uplumo.com`                                                                               |
| `BETTER_AUTH_URL`    | `https://uplumo.com`                                                                               |

Needed before real users sign up:

| Variables                                                             | Without them                                                                                                                                                                                                                                                           |
| --------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `LOOPS_API_KEY` and the three `LOOPS_TRANSACTIONAL_*_ID`              | No verification or reset email: nobody can finish sign-up. The key, the verify ID and the reset ID must all be set, or none of the three works.                                                                                                                        |
| `TURNSTILE_SECRET_KEY`, `TURNSTILE_SITE_KEY`                          | No bot check on sign-up.                                                                                                                                                                                                                                               |
| `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`                            | No Google sign-in, Search Console or Analytics.                                                                                                                                                                                                                        |
| The `RAZORPAY_*` variables (three credentials and a plan id per plan) | No paid plan: the Billing page shows the plan but offers no checkout, and checkout, cancel and the webhook answer `503`.                                                                                                                                               |
| `STAFF_EMAILS`                                                        | The owner and the team are held to the Free plan like any customer.                                                                                                                                                                                                    |
| `DATAFORSEO_API_KEY`                                                  | No keywords, rank tracking, backlinks or AI visibility (`503`).                                                                                                                                                                                                        |
| `OPENROUTER_API_KEY`                                                  | No AI writing.                                                                                                                                                                                                                                                         |
| `PAGESPEED_API_KEY`                                                   | Site audits skip the page speed (Lighthouse) test. A free Google Cloud API key with the PageSpeed Insights API enabled; restrict the key to that API.                                                                                                                  |
| `CRUX_API_KEY`                                                        | Real-visitor (Core Web Vitals) data on audits comes only from what PageSpeed Insights still embeds. A free key with the Chrome UX Report API enabled; it may be the same key as `PAGESPEED_API_KEY` if both APIs are enabled and allowed on it.                        |
| `LOOPS_API_KEY` and `LOOPS_TRANSACTIONAL_MONTHLY_REPORT_ID`           | Monthly client report emails stay off: the builder says they are not set up and nothing is built or sent. The Loops template needs the data variables `agencyName`, `projectName`, `monthLabel`, `compareLabel`, `line1`, `line2`, `line3`, `reportUrl` and `replyTo`. |

`SENTRY_DSN` turns on error reporting: every error the server logs is sent
to Sentry. Without it
errors stay in the Railway logs only.

Optional: `GOOGLE_TOKEN_ENCRYPTION_KEY` (base64, 32 bytes) encrypts Google
tokens with its own key instead of one derived from `BETTER_AUTH_SECRET`.
`OPENAI_APPS_CHALLENGE` is the token served at
`/.well-known/openai-apps-challenge`. On Railway set `TRUSTED_PROXY_CIDRS=100.64.0.0/10`
(Railway's edge proxy range): without it every visitor looks like the proxy,
so analytics visitors and countries are wrong and per-IP rate limits are
shared by everyone. `/collect` logs a warning when it is missing.

`TURNSTILE_SITE_KEY`, `POSTHOG_PUBLIC_KEY` and `POSTHOG_HOST` are baked into
the frontend at build time, so redeploy after changing them.

The server refuses to start on a live `https` site when:

- `BYPASS_EMAIL_VERIFICATION` is `true`, or
- `DATAFORSEO_API_KEY` or `OPENROUTER_API_KEY` is set without the `RAZORPAY_*`
  variables. Without billing nothing limits usage, and every lookup is charged
  to our provider accounts.

## 3. Point the outside services at the site

| Service    | Setting                                                                                                                                                                                                                                                                                                            |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Domain     | In Railway add `uplumo.com` as a custom domain, then add the DNS record it shows in Cloudflare.                                                                                                                                                                                                                    |
| Cloudflare | SSL mode Full. One redirect rule sends `www.uplumo.com` to `uplumo.com`. Email Routing forwards `support@uplumo.com` to the owner's mailbox: every public page links to that address.                                                                                                                              |
| Google     | Authorised redirect URIs: `https://uplumo.com/api/auth/callback/google` (sign-in), `https://uplumo.com/api/gsc/oauth/callback` (Search Console) and `https://uplumo.com/api/ga4/oauth/callback` (Analytics). Enable the Search Console API and the Analytics Data and Admin APIs in the same Google Cloud project. |
| Loops      | Verify the sending domain `mail.uplumo.com` and publish the three transactional templates.                                                                                                                                                                                                                         |

### Razorpay

Billing uses Razorpay **Subscriptions**. Do this once in Test Mode, then again
in Live Mode:

1. Create one monthly plan for each plan Uplumo sells, with the amount in
   `backend/internal/plans/catalog.go`: Basic ₹999, Pro ₹2,499 and Business
   ₹4,999 (ids `basic`, `pro`, `business`). Their ids (`plan_...`) are
   `RAZORPAY_PLAN_ID_BASIC`, `RAZORPAY_PLAN_ID_PRO` and
   `RAZORPAY_PLAN_ID_BUSINESS`. Agency is no longer sold and
   `RAZORPAY_PLAN_ID_AGENCY` is ignored; remove it. A plan left without
   an id simply cannot be bought.
   Razorpay sells only in rupees, to customers in India; Paddle sells in
   US dollars everywhere else (below). `RAZORPAY_PLAN_ID_*_USD` are no longer
   read; remove them.
2. Add a webhook to `https://uplumo.com/webhooks/razorpay` with a secret of
   your own; the same value is `RAZORPAY_WEBHOOK_SECRET`. Subscribe it to
   `subscription.activated`, `.charged`, `.cancelled`, `.halted` and
   `.completed`, and to `payment.dispute.lost`: without it a lost
   dispute stays counted as revenue and its referral commission is paid.
3. Generate an API key: `RAZORPAY_KEY_ID` and `RAZORPAY_KEY_SECRET`.
4. Set the three credentials and the plan ids together. A test key works
   only with test plans and a test webhook; never mix modes.

### Paddle

Customers outside India pay through Paddle Billing, in US dollars, with the
sales tax or VAT of their country added on top; Paddle is the merchant of
record. Paddle needs the Razorpay setup above: it sells the same plans.

1. In **Checkout > Website approval**, `uplumo.com` must be approved. In
   **Checkout > Checkout settings**, set the default payment link to
   `https://uplumo.com/billing/plan`: Paddle's emails (a failed renewal, a
   card to update) link there and the page opens Paddle's checkout.
2. In **Catalog > Products**, create one price per plan and pack, in USD, at
   the catalog's `PriceUSD`, with tax mode **exclusive** (tax added on top):
   monthly plans Basic $15, Pro $39, Business $69; one-time packs 5,000
   credits $19, 15,000 credits $49, 1 more website $12. Their ids (`pri_...`)
   are `PADDLE_PRICE_ID_BASIC`, `_PRO`, `_BUSINESS`, `_CREDITS_5000`,
   `_CREDITS_15000` and `_SITES_1` (`PADDLE_PRICE_ID_` + the plan or pack id
   in capitals). The server checks every price at startup and logs "Paddle
   dollar billing on" or, on any mismatch or missing price, keeps everyone
   on rupees.

   To change a dollar price, edit the amount on the existing Paddle price
   (the id stays), then merge the matching `catalog.go` change right away.
   In between, that item cannot be bought in dollars. Merging first is
   worse: the new server finds the mismatch at startup and turns off all
   dollar billing until the next restart with matching prices.
3. In **Developer tools > Authentication**, create an API key with write on
   Customers, Products, Prices, Transactions, Subscriptions and Adjustments,
   write on Customer portal sessions and read on Notifications:
   `PADDLE_API_KEY`. Create a client-side token: `PADDLE_CLIENT_TOKEN`. Note
   the key's expiry date; checkout stops when it expires.
4. In **Developer tools > Notifications**, add a destination
   `https://uplumo.com/webhooks/paddle` for `transaction.completed`,
   `subscription.created`, `.updated`, `.activated`, `.canceled`,
   `.past_due`, `.paused`, `.resumed`, `adjustment.created` and
   `adjustment.updated`. Its secret key is `PADDLE_WEBHOOK_SECRET`.
5. Set the key, token and webhook secret together; prices without them stop
   the server. Sandbox keys work only with sandbox prices
   (`https://sandbox-api.paddle.com`); this server talks to live Paddle.

## 4. Check the live site

1. `https://uplumo.com/api/health` returns `{"status":"ok"}`.
2. The landing, pricing, about, contact, terms, privacy, refunds and shipping pages open, and each shows `support@uplumo.com` as text.
3. Sign up with a real address, receive the verification email, reach the
   dashboard.
4. In a staging environment with Razorpay **test** keys/plans/webhooks, buy Pro with a test card, see the workspace switch, then cancel from Billing. Production uses live keys: do not use test cards there or initiate a real charge without an owner-controlled acceptance purchase.
5. Ask for a password reset and finish it.
6. Invite a teammate and open the invitation email.

## Uplumo Ads (ads.uplumo.com)

Uplumo Ads lets a customer run Google Search campaigns from their own Google
Ads account. It is off until you set the variables below.

| Variable                                                         | Meaning                                                                                                                              |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------ |
| `GOOGLE_ADS_ENABLED`                                             | `true` turns Ads on (routes, dashboard host, OAuth callback). Needs the Google OAuth client (`GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`). |
| `GOOGLE_ADS_LIVE_ENABLED`                                        | `true` also lets customers connect real (non-test) Google Ads accounts. Leave off until a test account has run end to end.            |
| `PADDLE_PRICE_ID_ADS_STARTER_30`, `_ADS_GROWTH_30`, `_ADS_SCALE_30` | One-time Paddle prices of $29, $99 and $299, tax added on top. Rupee tiers need nothing: Razorpay orders are made from the catalog. Until a price exists, that tier fails at dollar checkout and the other dollar prices still work. |

- There is no developer token: Google ended developer tokens on 9 Sep 2026.
  The API access level (Explorer, 2,880 operations a day on production
  accounts) belongs to the Google Cloud project that owns the OAuth client.
  Basic access is applied for on the Google Ads API Overview page in Cloud
  Console and needs brand verification. Until Google approves the project for
  live accounts it answers `CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION`;
  Uplumo shows "pending for live accounts" and the customer can use a test
  account.
- Google Cloud: enable the Google Ads API, and add the authorised redirect URI
  `https://uplumo.com/api/ads/oauth/callback` to the OAuth client.
- Railway: add `ads.uplumo.com` as a custom domain of the `uplumo` service and
  add the CNAME and the verification TXT record it shows in Cloudflare
  (SSL mode Full). Check HTTPS and that `ads.uplumo.com/` redirects to
  `uplumo.com`. Cookies stay on `uplumo.com`; the Ads page calls the API on
  `uplumo.com` with CORS and credentials.
- Buying a tier happens on `uplumo.com/billing` (the payment windows open
  there); the Ads page links to it.
- The daily Google operation limits (300 per workspace, 2,700 in total, UTC
  day) are in `backend/internal/plans/catalog.go`.

## Rolling back

In Railway, open the last good deployment and choose **Redeploy**. Migrations
only move forward, so a rollback keeps the newer database schema.

## Erasing an account

The image also carries `/erase-user`. It erases one account and the data only
that account owns, in one transaction, and refuses when a workspace has another
member. Dry run first, then execute:

```sh
DATABASE_URL=... go run ./cmd/erase-user -email person@example.com
DATABASE_URL=... go run ./cmd/erase-user -email person@example.com -execute \
  -confirm person@example.com -confirm-database-host <host printed by the dry run>
```

## Optional credit-pack checkout

Credit packs and the site add-on are priced in `backend/internal/plans/catalog.go` (`Packs`); no environment variable configures them and `BILLING_TOPUP_PACKS` is no longer read (remove it). They are one-time Razorpay orders, so no Razorpay plan is needed. Subscribe the signed webhook to `payment.captured` (grants a pack) and `payment.authorized` (captures a payment authorized after Razorpay's 12-minute auto-capture window, so a slow UPI approval is not refunded days later while the customer pays again). Subscription webhook events remain required, and subscribe `refund.processed` so refunds reach the revenue ledger (Razorpay has no `payment.refunded` event). The server refunds the payment of a second live subscription automatically; other refunds and disputes need operator reconciliation.

Migration 41 adds provider settlement recovery. Existing open feature holds are marked uncertain and require provider reconciliation if their outcome was never recorded; known outcomes recover automatically. A rollback to an older binary that blindly refunds stale holds restores that old risk, so assess open holds before such a rollback.

## Release checks added by the launch audit

- At startup, `billing plan verified` must appear for each configured paid plan; `billing plan verification failed` means amount/currency/frequency or API access needs attention. Checks use GET only and create no charge. Checkout independently repeats validation.
- Migration 42 retains RLS/client-grant revocation across rollback. The Go database role must own application tables or have BYPASSRLS. The same idempotent SQL was applied on 23 October to close live Data API exposure; Goose history was not advanced, so normal startup still applies pending versions in order.
- The owner confirmed DataForSEO works and deliberately set its account-side $2/day ceiling as a temporary bug brake. Preserve it and `PROVIDER_DAILY_LIMIT_USD`; raising either is a separate owner decision. A low shared provider ceiling can pause customer research even while workspace credits remain.
- Check audit/rank/AI queue progress after a database interruption; shared supervision now resumes polling. Do not replay uncertain paid provider submissions to test recovery.

Migration 43 permits zero-amount reservations only for known postpaid outcomes. These rows hold no customer funds but retain the recoverable charge and provider cost before balance operations. They settle through the same reconciler; do not delete them as empty holds.

The production frontend no longer imports browser fixtures; the Docker build copies frontend source without `frontend/tests`. Playwright builds and tests the same production SPA separately.

## What is set in production (names only)

Railway project `jubilant-kindness`, service `uplumo`: healthcheck `/readyz`,
region Singapore, 1 replica. Never write values here.

- Set: `DATABASE_URL` (with `pool_max_conns=5`), `REDIS_URL`,
  `TRUSTED_PROXY_CIDRS`, `BETTER_AUTH_SECRET`, `BETTER_AUTH_URL`, `PUBLIC_URL`,
  `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`, `RAZORPAY_KEY_ID`,
  `RAZORPAY_KEY_SECRET`, `RAZORPAY_WEBHOOK_SECRET` (live),
  `RAZORPAY_PLAN_ID_BASIC`, `_PRO`, `_BUSINESS`, `PADDLE_API_KEY`,
  `PADDLE_CLIENT_TOKEN`, `PADDLE_WEBHOOK_SECRET`, 6 `PADDLE_PRICE_ID_*`,
  `LOOPS_API_KEY` + 3 `LOOPS_TRANSACTIONAL_*_ID`,
  `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_CONTENT_IMAGE_BUCKET`,
  `DATAFORSEO_API_KEY`, `OPENROUTER_API_KEY`,
  `PAGESPEED_API_KEY`, `CRUX_API_KEY`, `SENTRY_DSN`, `STAFF_EMAILS`, `PORT`,
  `PROVIDER_DAILY_LIMIT_USD` (keep until the owner removes it).
- Not set: `TURNSTILE_SECRET_KEY`, `GOOGLE_TOKEN_ENCRYPTION_KEY`.
- Remove when seen: `RAZORPAY_PLAN_ID_AGENCY`, `BILLING_TOPUP_PACKS` (ignored).
- Google Cloud project `agentproject-473109`: OAuth app in production,
  branding verified; `analytics.readonly` still needs data-access verification.
