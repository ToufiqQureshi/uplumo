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

- **Fix-it live test**: no connection in production yet (11 Dec). Test a
  Webflow token and a Wix install on a real site; Shopify needs app review,
  Wix needs an App Market listing to be public. When one goes live, add it
  to `SITE_FIX_LIVE_PLATFORMS` on Railway and update the homepage copy.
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

### 13 Dec 2026: content editor reads Google's AI Overview

- Owner: "content editor me seo and aeo score bhohat strong and advance bana
  ... data for seo se jo jo kaam ka hoga lele ... ek PR me sab". Said yes
  to `load_async_ai_overview` on the brief SERP (+$0.002, brief ~30 -> ~32
  credits, refunded by DataForSEO when Google shows no overview).
- Built: brief keeps AI Overview (phrases, cited pages + passages, "cites
  your site"), featured answer format, related searches, SERP result types;
  new score checks for each. Fixed: PAA source page titles were scored as
  questions. Not built: per-draft LLM checks (paid each time).
- Owner asked for a blog on it "taaki hum bhi google pe rank kar sakey", in
  the same PR: `/blog/ai-content-optimization` (210/mo US, KD 20). PR #447.
- Open: merge #447 needs his yes. Before 21 Dec, 6 other SERP callers must
  pin `resolve_poisoned_results: false` or their cost passes the ceilings.

### 13 Dec 2026: open PRs reviewed, fixed, merged

- Owner: "jo PR ha sab review, bugs fix and merge and deploy".
- #445 (AI search: search results vs citations): fixed Prettier, a lint
  error and 4 tests still expecting the old copy. #419: main already had
  the tour video, so only the "Dental services in Pune" sample title
  changed. #418: QA skill + CLAUDE.md line; its spend.go fix was already
  on main.
- Open (owner): `billing/spendguard.go` `checkWorkspaceDaily` still has a
  per-workspace daily cap while CLAUDE.md says there is none: keep or remove?

### 12 Dec 2026: homepage tour video, Fix-it "coming soon"

- Owner wanted a sales and marketing video "home page pe aya to dekh sakey
  fir buy karey". A 40-second Remotion video (16:9 and 9:16, sample data)
  replaces the sample dashboard under the homepage hero. Its source is in
  `D:/upl/uplumo-video`, outside the repo; it has no music yet.
- Owner confirmed only Webflow is live for Fix-it; Wix and Shopify wait
  on review. Homepage and video say so; the app shows them as "soon" until
  `SITE_FIX_LIVE_PLATFORMS` lists them (staff can still install to test).

### 12 Dec 2026: merged the stack, live QA in Chrome

- Owner: "tu merge kar de, and sab quality ui button data business logic
  sab kuch test kar"; then "time nai rehta ha ci pe … kaam jaldi karna ha"
  and "ek baar me ek cheez bugs dundh fix kar … fir aagey jaa". He wants
  speed: targeted checks, merge, test live; no polling CI to the end.
- Merged #426–#432, then live-QA fixes: #433 one page counted once (ChatGPT
  adds utm_source to cited links), #434 dashboard AI card while a check
  runs, tracker starts from the project's market (was India), no hidden
  names, #435/#436 analytics "check again" says what it found, #437 one
  business memory (GrowMy reads the Context page, Context shows GrowMy
  facts), #438 rank tracking starts with the project's domain, #439 test
  schema for #437.
- Not bugs: answer images show as titles on purpose (privacy); the cost
  hint is hidden only on staff workspaces (not charged).
- Staff project "Default" now has uplumo.com, one AI tracker (automatic
  checks off) and two 10-page audits from the QA.

### 11 Dec 2026 (evening): AI visibility PRs, open-seo comparison

- Owner: use the DataForSEO MCP freely, take ideas from open-seo, and be
  better at showing data and giving value, not at feature count. "PR bana
  sab kar … aaj raat tak pura complete": separate branch per PR allowed.
- open-seo leaves the insight work to an agent (MCP and skills). Uplumo
  explains the data on its own screens.
- Stack, merge in this order: #426 (AI traffic) → #427 (source groups plus
  "page AI read" links) → #428 (Prompt Explorer "pages AI read but did not
  cite", Brand Lookup "Sites ChatGPT checked"). #429 (GrowMy brief reads the
  AI check: named share ±5 points, top site citing others) is separate,
  on main. All of them add 0 paid calls.
- Inner-page competitors fixed in #427: a site whose page title carries its
  name, and which most answers name, is a competitor. Words AI quoted
  (`#:~:text=`) mark directories (IndiaMART, Grotal) as listings. Checked on
  the latest production run.
- Not built: Search Console's AI performance (a `generativeAi` scope,
  reported 9 Dec). Google's docs were unreachable from the cloud session, so
  test it locally first.
- Owner answered "haan … jo sahi lagey kar achhe se": Search Console AI is
  tested on his machine on 12 Dec, then built; GrowMy AI thresholds stay
  5 points / 5 answers; fact delete gets Undo (#432). Sentiment kept as is:
  a click, at most 15 credits, each answer classified once. Not removed,
  because he asked for AI Sentiment. Not run with every check, because
  nothing paid fires without a click.
