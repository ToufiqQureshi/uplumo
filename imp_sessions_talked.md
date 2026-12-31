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
- Referral program: 30% Pro/Business, 15% GrowMy, 6 months from the first
  payment, 7 business days hold, withdraw from $50 / ₹4,000, paid by hand
  payout within 14 days of the request (21 Dec). Values in `plans/catalog.go`.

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

- 31 Dec 2026 (PR review): Owner: "kitne pr open ha… review it", then "haan, charon bugs fix karke merge aur deploy kar do". Added to #501: referral links no longer redirect to another site (`//host?ref=`), Paddle chargebacks take commission back, staff see a payout a refund left short, an MCP lookup with an unknown outcome ends its hold heartbeat. Then "fix it all the things": Razorpay lost disputes and out-of-order Paddle reversals now come off the payment, HSTS on, Railway source reconnected to GitHub `main` (it was empty), uncommitted local work saved on branch `backup/local-work-2026-12-31` (sort it, never merge it whole). Open for the owner: Razorpay webhook event `payment.dispute.lost`; Cloudflare blocks GPTBot and ClaudeBot (403); Supabase is on the Free plan, so no database backups; 3 holds of 32 credits from 19 Dec.

- 28 Dec 2026 (DataForSEO audit): Owner: "Uplumo me bugs dundh… data for seo docs… compare kar", then "Solve everything… mere gmail dekh". Found and fixed: `resolve_poisoned_results` on by default since 21 Dec (+1 billed page per Google check), charges could exceed the shown estimate, unresolved google.com/goto links in keyword SERPs and GrowMy, "c++" searched as "c", GrowMy reading a failed lookup as "no data". He approved poisoned check **off** and 179 credits returned to one workspace (done). Open: keep the poisoned check off for rank tracking, or on at a higher shown price (DataForSEO: 2-3% of pages poisoned)? ChatGPT mentions now cover 13 countries, ours buys US only (dearer lookups, needs "haan"). 3 holds of 32 credits from 19 Dec (keyword_research) need DataForSEO's bill before a refund.

- 21 Dec 2026 (referral program): Owner: "refferal page bana na dashboard me… plan based monthly earning". Decided: 30% on Pro and Business, 15% on GrowMy only (no other add-ons, nothing on Basic); for 6 months from the referred customer's **first payment**; sign-ups earn nothing ("referal users paid karenge to hi fayeda hai"); customer leaves, earning stops there; commission visible as pending at once ("warna user panic hojayega"), withdrawable after 7 business days; minimum withdrawal $50 and ₹4,000 (own number, not a conversion); payout by hand. Asked for a Google blog and legal pages too. Shipped Refer & earn page, staff Payouts tab, blog `seo-affiliate-program` (140/mo US, KD 22) and a Referral program section in Terms + Privacy (link cookie `uplumo_ref`, 60 days, last click). Owner then said "haan terms theek hai, 14 din likh do and also merge it": Terms rules approved, payouts promised within 14 days (`plans.ReferralPayoutDays`), merged (#500). Railway did not auto-deploy the merge (GitHub link looks broken; the earlier deploy that day was also from the CLI), so I deployed `main` with `railway up`; live checks passed. Open: owner to reconnect Railway's GitHub source. Codex found 2 bugs after the merge; owner said "Ok" to a fix PR: payments recovered by the Razorpay sync now earn commission, and a per-workspace lock keeps the 6-plan-payment cap under concurrent charges.

- 19 Dec 2026 (careers apply form): Owner: "apply karne se gmail kyu khulta hai… hamare hi page se name cv sab details bhar na chahiye… kon apply kia sab staff console me dikhna chahiye". Hiring stays **India only** for now. Asked for proper JDs (web-researched) and CV in the smallest format: PDF only, 5 MB. Built an on-page apply form, `go_job_applications` (CV in Postgres) and a staff console Careers tab (status, CV download, delete); full JDs for all 20 roles in `backend/internal/careers/roles.go`. No email alert for new applications (staff console only). Open: email alert on a new application, Google JobPosting markup, interview steps to show on the page.

- 19 Dec 2026 (careers): Owner: "career page bana… remote jobs only", 10 roles (3 sales, 4 marketing, 1 full-stack, 1 senior engineer, 1 intern). Shipped /careers (#494): apply by email to support, no salary shown, intern picked as SEO and Marketing. Then (same day): pay in INR a year: sales ₹3–4 lakh, marketing ₹2–3 lakh, engineers ₹4–7 lakh, "FDA" read as Forward Deployed Engineer ₹6–7 lakh; 10 more roles (Go, Rust, data 2 yrs, AI agent 5 yrs, security, FDE, DevOps, frontend, QA, customer success). Open: intern pay, whether "FDA" meant Forward Deployed Engineer, a separate careers email. Free plan: suggested free GSC read-only (28 days), GSC-only quick wins and IndexNow (0 paid calls); "baad me dekhte hain".

- 19 Dec 2026 (later): Owner has no money for Copyscape, so the Copyscape check (#483) stays off until COPYSCAPE_USERNAME/COPYSCAPE_API_KEY are set. Shipped a free copied-text check against the search brief's top pages (#484; owner said 5 credits, made free because no new paid call; confirm). Brutal QA fixes: search brief timed out at 60 s (#487, now ~125 s and works), GrowMy chat room (#485, #488), Customize hint (#486).

- 19 Dec 2026: Plagiarism live QA: Google exact-phrase search (DataForSEO, Bing too) missed known copies. Owner said "haa" to hiding it: off behind PLAGIARISM_ENABLED (#481). Open: research a reliable plagiarism source (dedicated API vs DataForSEO content search) with real prices before rebuilding. Dashboard polish shipped (#478).

- 18 Dec 2026: Owner shared a GSC export (3 months: 32.5k impressions, 31 clicks, avg position ~50) and asked "10 blogs likhne for 2027 jisse clicks badhey" + update current blogs; approved the plan ("Haa"). Shipped 10 posts (rank trackers, white-label reporting tools, SEO report template, llms.txt, Ahrefs alternatives, SEO KPIs, keyword cannibalization, AI Overviews, competitor keyword analysis, AI crawlers) with 30 images, refreshed 4 posts (keyword rankings, audit checklist, ChatGPT GA4, white-label report). Told owner: blogs alone will not move position ~50; backlinks needed. Open: backup topic `seo-pricing` (2,400/mo) if he wants an 11th post.
- 18 Dec 2026: GrowMy on Google ADK shipped and live-checked (#456, #459-#473; chats kept, approvals, free site tools). Owner: "haan 40 credits plagiarism bana phele itna kar fir dashbaord me jana". Plagiarism check shipped in the content editor at a flat 40 credits (#474): 6 exact-phrase Google searches, free reuse for a week. Next: dashboard work (owner to give details). Open: plagiarism as a GrowMy tool, AEO tab document title.

### 17-18 Dec 2026: GrowMy on Google ADK, approvals, more tools (#462-#471)

- Owner: QA "a to z" before users find bugs; "UI third class", research
  good UI; "purani chats delete na ho"; make GrowMy a smart agent; use
  Google ADK ("B karo"); MCP/DataForSEO access; "rukna nai ha".
- Shipped: GrowMy bug and UI fixes, ADK Go v2.10 agent (own OpenRouter
  model adapter keeps the spend guard; Postgres ADK sessions), chats kept
  (New chat never deletes), GA4 CSP fix, paid lookups and website changes
  only after the owner's Approve, free tools (AI visibility, local,
  saved backlinks, read a page, Fix it pages), SEO/AEO playbook.
- Decision: DataForSEO stays behind our wrapper (no DFS MCP straight to
  the model: it would bypass the spend guard).
- Open: plagiarism / AI-content check needs a provider and a price from
  the owner.
### 14 Dec 2026: honest audit reports and simpler first-use UX

- Owner: "audit me hamesha 90 ya 99 % ... compare kar", then asked to use
  SEO, AEO and the dashboard like a real user. Approved fixes in one PR.
- Audit reports clarify one URL, unmeasured speed and observed findings.
  Fix-it shows and confirms the actual connected website. No live writes,
  charges, Ads changes, or deployment.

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

### 14 Dec 2026: Uplumo Ads approval

- Owner approved ("haa") the end-to-end Google Search feature with a dedicated ads.uplumo.com dashboard and ROI from matched closed sales.
- Implementation is on feat/google-ads-dashboard. Railway custom-domain entry exists. Google Ads API is enabled at Test access. Explorer access, the OAuth callback, Cloudflare DNS and the live pilot remain rollout work. Tested budget changes, duplicate submission, project archival, and matched-sale loss with local Postgres and a fake Google Ads server.
- Ads tiers approved (14 Dec, "haan, prices theek hai"): Starter ₹1,499 / $29
  (₹25,000 / $500 ad budget per 30 days, 1 ad account), Growth ₹4,999 / $99
  (₹1,00,000 / $2,000, 3), Scale ₹14,999 / $299 (₹5,00,000 / $10,000, 10).
  Ads is an add-on on paid plans, never credits; the customer's own Google
  accounts through OAuth; Google 300 operations per workspace per day
  (2,700 total). Goal is many ad platforms: Meta comes next, after Meta app
  review; nothing for it is built or promised. Addendum: keyword and landing
  checks, demographics and leads read the project's own data only.
