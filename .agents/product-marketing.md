# Uplumo product marketing context

Read by marketing skills (`launch` and others) before they ask questions.
Written from the code on 9 Dec 2026: `backend/internal/plans/catalog.go`,
`backend/internal/site/templates/landing.html` and the public blog. If this
file disagrees with the code, the code wins: fix this file. Lines marked
**Owner to fill** are not in the code; do not guess them.

## Product

Uplumo (`https://uplumo.com`) is a global SEO and AI-search (AEO) platform. One
workspace covers Google rankings, site audits, keyword research, and whether
AI assistants (ChatGPT, Perplexity, Gemini, Google AI Overviews, Claude) name
or cite the customer's website.

Homepage promise: "SEO tools and AI visibility tracking for your website."

What exists today (only promise these):

- **AI traffic detection**: cookie-free analytics that recognise visits from
  supported AI assistants. Free plan too.
- **AI Visibility** (Pro, Business): brand mentions and cited pages in sampled
  AI answers, compared with competitors, tracked over time.
- **Site audit**: technical, content and AI-readiness issues in plain language
  with a suggested fix. Free plan gets a starter audit; a free SEO + AEO audit
  runs without sign-up on the homepage.
- **Rank tracking** (weekly) and **keyword research** with volume and
  difficulty.
- **Google Search Console + GA4** connection.
- **Opportunities**: each week, the top N things to do from the site's own
  Search Console data (Basic 2, Pro 5, Business 10).
- **GrowMy** (code name Rifza): an AI SEO analyst, sold as a separate add-on (not in any plan)
  on paid plans: INR 5,499 / USD 69 for 30 days, with its own 15,000
  credits.
- **Fix-it**: edit page titles and descriptions on Webflow, Wix (and Shopify,
  once live) from Uplumo. No plugin; every change keeps the old text for undo.
- **Content editor** with SEO and AI-answer scores, AI writing assistant,
  publish to WordPress, IndexNow.
- **Client reports** emailed monthly; white-label (own name, logo, colours)
  on Business.
- **Local Visibility** (Pro, Business): Google Business Profile against the
  top 3 on Maps.
- Backlink and competitor/domain research (Pro, Business).

## Pricing (from `catalog.go`; that file is the source of truth)

Prices are per month. INR in India (Razorpay), USD elsewhere (Paddle, tax
added on top).

| Plan     | INR   | USD | Websites | Members | Credits/month | Tracked keywords |
| -------- | ----- | --- | -------- | ------- | ------------- | ---------------- |
| Free     | 0     | 0   | 1        | 1       | 0             | 0                |
| Basic    | 999   | 15  | 1        | 1       | 4,000         | 100              |
| Pro      | 2,499 | 39  | 3        | 3       | 10,000        | 500              |
| Business | 4,999 | 69  | 10       | 5       | 15,000        | 1,000            |

Add-ons: extra website INR 999 / USD 12 a month; credit packs 5,000 for
INR 1,499 / USD 19 and 15,000 for INR 3,999 / USD 59 (Pro and Business).
GrowMy add-on: INR 5,499 / USD 69 per 30 days, with 15,000 GrowMy credits.
Paid lookups use credits, and the cost is shown before the click.

## Who it is for

From the plan summaries and homepage:

- **Basic**: one business website that wants to rank on Google.
- **Pro**: a growing business that wants to beat competitors on Google and in
  AI answers.
- **Business**: several brands, freelancers and agencies, with reports under
  their own brand.
- Homepage segments: online stores, local and service businesses, startups and
  SaaS, publishers and content teams, agencies.

**Owner to fill:** the one segment to launch to first (agency or small
business), and the market (India first, or global from day one).

## Competitors

The public blog compares Uplumo with:

- **SEO suites**: Semrush, Ahrefs, SE Ranking, Moz, Ubersuggest.
- **AI visibility tools**: Profound, Peec AI, Otterly, Athena.

Defensible differences (true in the code today):

- SEO and AI visibility in one workspace, where most rivals do only one.
- Price: Basic at USD 15 and Business at USD 69 a month.
- AI traffic detection on the free plan.
- Fixes saved straight to Webflow/Wix, with no plugin, and an optional AI
  SEO analyst (GrowMy add-on).
- Credits charged equal the cost shown before the click.

Do not claim: guaranteed rankings or AI citations, causation from an edit,
engines or markets the tool does not show, Shopify fix-it before it is live.

## Proof points

**Owner to fill:** customers, testimonials, case studies, numbers. There are
none in the repo. Never invent them; the homepage dashboard is labelled sample
data.

## Voice

Plain English by default; Hinglish only for Indian users. Evidence over hype:
the homepage says what the tool found, never what it will guarantee. Brand
name is Uplumo only. Blog writing follows
`backend/internal/site/blog/blog_style.md`.

## Channels today

**Owner to fill:** email list size, social accounts, communities, launch date.
Known owned channels from the code: the blog at `uplumo.com/blog`, the free
audits at `uplumo.com/free-seo-audit` and `uplumo.com/free-aeo-audit`, and transactional email through Loops.
