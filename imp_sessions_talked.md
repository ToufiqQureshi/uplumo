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
- Owner (14 Dec): "100, 500, 1000 keywords ... itna jyada nai dena". Rank checks buy the AI Overview, so 500 / 1,000 keywords on two devices ran out of credits mid-month. Limits now Basic 50, Pro 200, Business 400 (PauseAboveKeywords keeps existing customers' keywords checked up to the old 100 / 500 / 1,000; new keywords stop at the new limit). Pricing cards now say what each tool does (rank tracking: who ranks above you, competitor sites, AI Overview citations).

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
