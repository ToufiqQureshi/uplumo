What the owner (Toufiq) said to any AI agent: who he is, decisions that still
hold, what waits on him. Read it after `CLAUDE.md`. History of older sessions
lives in git (`git log -p -- imp_sessions_talked.md`).

**Rules for every agent:** before your session ends, add one entry at the top
of "Recent sessions" (max ~8 lines, his words in Hinglish for feelings, plain
English for decisions, PR links). Move a lasting decision into "Decisions
that hold"; remove an open ask when he answers it. Keep the file under ~150
lines: drop the oldest session entry when you add one. No secrets, keys or
customer data.

## How he works

- Runs Uplumo alone. Wants short Hinglish, senior-dev mentor tone, answer
  first, then the one or two things he must decide. Asks "isse mujhe kya
  milega?" before any audit: give the payoff in one breath.
- Fears (25 Oct): "Dar lagta hai… value de rahe hain ya nahi", wasted
  DataForSEO calls, wrong credits, bloated code, half-wired features, tests
  that never fail. Hates hard-coding ("sabse ghatiya kaam") and generic UI
  ("UI ek dum bakwas", "bekkar").
- Wants value, not dashboards: "ye giri hai, kyu giri, aise solve karo"; one
  click from any insight to the fix. Likes the loop **dekho → samjho →
  theek karo → result dekho** (11 Dec).
- Often says "ek PR me sab", "jaldi", "kuch baaki mat rakhna". He decides
  scope, price, brand, architecture; agents restate and wait for "haan"
  before money/UI/feature work (CLAUDE.md §3).

## Decisions that hold

**Market and money**

- Global platform, not India-only (3 Nov). No single-country examples
  anywhere ("Abe what the fuck is lonaval?"). Every price shown in USD and
  INR; blogs link to /pricing, never hard-code a price (9 Nov).
- India pays via Razorpay (INR); everyone else via Paddle (USD, tax on top,
  country from IP; VPN users seeing USD is fine) (7 Dec).
- Not GST-registered: customers get a "Payment receipt", never a tax invoice
  (12, 23 Nov). Seller block: Uplumo, uplumo.com, support email; no address.
- First customers: SEO agencies, freelancers, consultants (12 Nov). Goal:
  first 10 paying customers.
- Credits: charge actual cost, never more than shown; hold only the typical
  cost (26 Oct). Show the maximum before a paid action (26 Oct). Saved
  reports never rebuy without a click (26 Oct).
- Websites: Pro 3; every extra website ₹999 / $12 for 30 days on Basic, Pro
  and Business; Free cannot buy (6 Nov). One project = one website (#341).
- Staff workspaces chat with GrowMy free (10 Dec, #414).
- Plan credits reset every paid month, no rollover; bought packs stay while
  the plan is active (14 Dec).

**Product**

- **GrowMy** (code name Rifza) = AI SEO agent, "agent not chatbot", paid
  add-on ₹5,499 / $69 + tax for 30 days with 15,000 GrowMy credits, spent
  before plan credits; asks before using plan credits (9–11 Dec). Weekly
  report may run without a click (one model call per website per week,
  GrowMy credits only). Publishes only after the customer's approval.
- **Fix-it**: no WordPress plugin, easy platforms first (Webflow, Wix,
  Shopify), WordPress last; never ask customers to remove Yoast/Rank Math;
  user writes the fix (0 credits) unless an AI fix gets a price and "haan"
  (8 Dec). Wix/Shopify apps may get blog-write permission (11 Dec).
- **AI visibility**: 4 tabs (Overview, Answers, Research, Setup), nothing
  hard-coded, use everything DataForSEO returns (26 Nov). Next: source types
  (competitor / listing / article…) from data, not word lists; "Samjho"
  section with gaps; AI traffic on Overview (11 Dec, #426).
- **Content editor** stays; any page opens in it in one click (13 Nov).
- **Search Console page** simple: Keywords, Pages, Countries, Devices,
  Brand filter, Indexing, Sitemaps; GA4 is a tab beside it (20–27 Nov).
- **Analytics** (own tracker): runs on public pages only; the user picks
  what a lead is; no guessed lead words (3, 12 Nov).
- **Client reports**: everything editable, honest about data gaps, compare
  periods, monthly email on every paid plan (23 Nov–2 Dec).
- Opportunities: weekly, default off, top N per plan in `catalog.go`, first
  run free once per website (4 Dec).
- robots.txt allows every search and AI bot; `/api/` closed (4 Nov).
- Blog: author "James" (pen name, no invented bio); follow `blog_style.md`.

**Rejected, do not bring back:** TimesFM / "Real drop or normal?" alerts
(3 Nov); Genkit and the DataForSEO MCP inside the app (bypass the spend
guard, 28 Oct); Google Indexing API (jobs/livestream only); Cite Fix and SAM
(removed 10 Nov and 26 Nov; return only from git history).

## Waiting for the owner

- **Cloudflare**: managed robots.txt blocks ChatGPT-User, GPTBot, ClaudeBot,
  Perplexity and others while the app allows them; no HSTS header (11 Dec).
- **AI visibility**: source types by data rules (default) or one DeepSeek
  call per new domain, cached globally (needs "haan").
- **Doc guard test**: a CI test that fails when a feature doc names a file,
  route or table that does not exist (changes CI, needs "haan").
- Railway log "provider outcome unknown; reservation needs reconciliation"
  (9 Dec 06:50 UTC): check `go_billing_credit_reservations` rows still
  `reserved`.
- Google verification for `analytics.readonly` (GA4 connect shows the
  unverified-app warning).
- First segment and market, proof points, channels, launch date in
  `.agents/product-marketing.md` ("Owner to fill").
- Marketing suite (Instagram → Email → WhatsApp → Ads): order not
  confirmed; Meta and Google Ads approvals only he can start (18 Nov).
- Smaller asks still open: failed-payment recovery email copy. Checked
  11 Dec and already fine: GA4 report cache is 30 min, the Google breaker is per user,
  and receipts say Razorpay because only Razorpay payments get Uplumo
  receipts (Paddle sends its own invoice).

## Recent sessions

- 19 Dec 2026: Toufiq asked for a single project-wide bug audit delegated to sub-agents, covering what is broken in the current workspace.

- 17 Dec 2026: Toufiq requested four Free Code planning guides for a multi-user coding agent, including model hosting, subscriptions, sponsor funding and a measurable comparison with Freebuff. Pricing and launch architecture remain proposals.

### 15 Dec 2026: broad Uplumo bug sweep

- Owner wants a lower-cost model to reproduce small cross-product bugs, fix unclear or broken customer flows, and have the main agent review changes.
- Fixed Google Analytics CSP access, corrected the low-click opportunity label, and kept QA scans clear of nested agent worktrees.

### 15 Dec 2026: filter Google Search opportunities

- Owner wants to choose pages and searches to work on, with Google numbers
  and a concrete step for each page. Apply regex before ranking and show the
  free preview on localhost.

### 15 Dec 2026: plain-language Google reports and date picker

- Owner wants customers with no SEO or AEO background to understand what
  changed and what to do. Fix report bugs in the frontend and backend.
- Replace the browser calendar in every report that uses it, verify the
  live comparison error in Chrome, and show changes on localhost first.

### 14 Dec 2026: one-page Site Audit results

- Owner wants simple Website, SEO and Content problems with Lighthouse and
  other provider results on the same page. Problems come first, followed by
  crawl data, inline page speed details, AI readiness and backlinks.

### 14 Dec 2026: Site Audit customer walkthrough

- Owner: "chrome se dekh user jaise kaam kar and use kar usmo".
- Used the completed Shalimar audit in Chrome. Developer filter, Pages error
  filter and Lighthouse drilldown worked. Broken links were absent from the
  priority list, only five of seven sources appeared, and the shared report
  put unmeasured INP under passed checks. No new audit or paid run.

### 14 Dec 2026: first live Chrome QA task

- Owner: "isko ek kaam de de, muje bhi nai samjra kya bugs honge bro".
- Picked the signed-out homepage-to-pricing flow after the plan card changes.
  Chrome opened pricing at 1440 px and 375 px with the same four plan names
  as the homepage and no horizontal overflow. No purchases or paid lookups.

### 14 Dec 2026: plan credits reset every month

- Owner: a Pro customer's second payment showed 16,584 credits (6,584 left
  + 10,000). "reset hona chahiye har mahine ye me chahta tha". The old code
  rolled unused credits over up to 2 months (and the pricing page said so).
- Built: each paid month ends the old plan grants, then grants one month;
  packs kept; credits held across the reset are not refunded on top.
  Pricing note and Usage card copy now say credits reset. No paid calls.
- Owner: "jinko pichle mahine ke credits add hue unse hat jana chahiye". The
  one affected workspace (Pro) had its 6,584 old credits removed in prod
  (ledger `expire`, 14 Dec): balance 10,000. No other workspace had rollover.
- Open: a cancelled Basic (ended 7 Dec) still holds 4,000 plan credits
  until 8 Jan; owner to say whether credits end with the plan.

### 13 Dec 2026: paid plan never ended (billing bug), GSC-led SEO fixes

- Owner: "bug fix kar abhi ke abhi warna me loss me dub jaunga"; then "sab
  ek PR me daal de, jo tuje lagta ha sab kar". PR #453.
- Bug: plan stayed Pro forever when the cancel/expiry webhook was missed
  (2 workspaces, ₹0 paid). Now ends at period end (+3 days if renewing);
  lapsed workspace can re-subscribe (old sub cancelled first); staff stats
  use the same rule.
- GSC (28 days): 21.5k impressions, 18 clicks, avg position ~50; most from
  rank-tracker and white-label queries. Titles, descriptions, links fixed.
- Open asks: merge #453? zero the two lapsed workspaces' plan credits?
  Friend's test account: cancel its Razorpay sub, then delete it.

### 13 Dec 2026: site audit fixes, top-5 SEO and AEO blogs

- Owner: site audit "kyu achhe se nai karra", reports to SEO/content/dev
  incomplete; "hata de?" -> no, fix it; "2 pr me complete work ... bina ruke".
- Audit PRs: #449 (skip files, follow redirects without using the page
  limit, external link checks, INP) and #450 (copy issues to content, OG
  and broken JSON-LD checks, PageSpeed table in the dev report).
- Blogs: new `/blog/best-seo-tools` (3,600/mo US, KD 40) and refreshed
  `best-aeo-tools` with a top-5 table; prices checked 13 Dec.
- Railway: staging, Compare-it, Toonframe deleted; Turnstile keys set
  (owner rotates the secret, then clicks Deploy); OPENROUTER_MODEL removed.

### 13 Dec 2026: homepage "Works with" strip, Shopify/Wix/Webflow blog

- Owner: "home page pe dikhna chahiye ... works and integrate with daal na,
  partnered nai". Also: Uplumo is on Product Hunt (`producthunt.com/@uplumo`).
- Built: hero strip "Works with and integrates with Webflow · Wix · Shopify",
  driven by `SITE_FIX_LIVE_PLATFORMS` (Wix/Shopify show **Soon** until
  listed); blog `/blog/shopify-wix-webflow-seo`; Product Hunt in footer and
  `sameAs`. Then logos (Simple Icons, CC0) on the strip, pushed straight to
  main at his ask ("PR nai, direct"). Owner: "Wix, Shopify, Webflow sab live
  ha": `SITE_FIX_LIVE_PLATFORMS=wix,shopify` set on Railway; pricing line now
  names all three.
- Owner (14 Dec): pricing cards were "pura list ... bore hojayega", and "new
  user ko site black kyu dikhti ha? First white ho, user khud black karega".
  Cards now show stat tiles and "Everything in X, plus" only; the full list
  is the comparison table. Site and app default to light; dark or "system"
  only when the visitor picks it.
- Owner (14 Dec): "100, 500, 1000 keywords ... itna jyada nai dena". Rank checks buy the AI Overview, so 500 / 1,000 keywords on two devices ran out of credits mid-month. Limits now Basic 50, Pro 200, Business 400. No paying customers yet (owner), so no grandfathering. Pricing cards now say what each tool does (rank tracking: who ranks above you, competitor sites, AI Overview citations).
