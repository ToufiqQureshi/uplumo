# Business rules

- **No paid provider, ever.** Lighthouse, DataForSEO, OpenRouter and PageSpeed stay out of the free audit. The only outside data is Chrome field data from the free CrUX API, and only when `CRUX_API_KEY` is set; without it the Core Web Vitals check says "not measured".
- **One fetch serves both engines.** A fresh check reads the site once, then `ScoreSEO` and `ScoreAEO` score that snapshot. Both reports are cached together, so a visitor who switches engines never causes a second read of the site.
- **Switching is never a check.** The tab switch asks for the cached report only (`cached=1`). It does not count toward fresh checks. The only time a switch runs a check is when the 24 h cache has expired, and then it is an explicit visit to that engine's report.
- **No automatic retries of anything that costs money.** The free audit has no paid calls, so its retries only cover its own requests.
- **Cache per page for 24 hours**, shared by all visitors. Unreachable pages and partial reports are cached for 10 minutes.
- **Limits** protect our server and the checked site: 30 requests/hour and 10 fresh checks/day per IP, 600 fresh checks/hour overall, 4 at once. The Word download and the tab switch count toward the 30/hour lookup limit but never toward fresh checks. If the rate limiter is unavailable, public requests return 503 before contacting the target. Redirect probes share the fresh-check concurrency slots.
- **The Word download only serves cached reports.** A visitor cannot use it to start a check, so it cannot be used to load the checked site.
- **SSRF guard**: private and internal addresses are refused, every redirect is revalidated.
- **Fetch identity.** Every request uses the audit's own user agent (`Uplumo-Audit/1.0`). We do not send bot user agents that pretend to be Googlebot or ChatGPT; robots.txt rules for those bots are read and reported, not impersonated.

## Scoring (both engines)

- A warning earns 35% of a check's weight; a pass 100%; a fail 0%; info is not scored. Check weights come from severity: critical 8, high 5, medium 3, low 1.
- Each engine averages its categories by their weights. The category weights are the engine's own (below).
- Caps keep serious problems visible. A cap only lowers the score; the report says when one applied. "Excellent" (90+) is impossible with a critical failure.
- Why the caps: the owner's WordPress + Yoast site scored 96 ("Excellent") on the first version, because the checks only tested page setup, which Yoast passes by default. The engines are now stricter and separate, so a page that does well on one cannot hide what is wrong with the other.

## SEO evidence

- Crawl rules apply to the submitted URL after redirects. The page's robots meta tags and individual HTTP headers are read for Googlebot directives.
- The canonical check compares the HTML declaration with the HTTP Link header. When the checked sitemap lists the exact audited URL, the report can identify a mismatch with the declared canonical. The sitemap lookup inspects a bounded prefix of one candidate, so it cannot establish that a URL is missing.
- The crawl, on-page, performance and content categories use weights of 30, 30, 20 and 20. The critical cap is 49.
- Page quality is scored, not only setup (owner, 22 Nov 2026: "scoring engine strong karna ha ... unhe insight mile"). Warnings: title under 30 or over 65 characters or only the brand name; meta description missing, under 70 or over 160 characters; no H1 or more than one; no canonical; fewer than 3 followed internal links; missing og:title, og:description or og:image; no schema.org type; more than 3 images without width and height; 1-2 broken internal links in the sample; 100-299 words. Failures: under 100 words (high, caps at 79) and 3 or more broken internal links.
- Sitemap discovery stays an observation: the lookup reads one bounded candidate, so a missing sitemap is not proof. JSON-LD syntax is checked when blocks are present. Empty image alt attributes can be valid for decorative images.
- Page-level mobile Core Web Vitals can affect the page score. Origin-level data and unavailable field measurements stay informational.

## AEO evidence

- AEO weights: answer-ready content 40, crawler access 20, text in initial HTML 15, author and identity 15, Google snippet eligibility 10. Open robots.txt rules are the default on most sites, so access alone must not make a page look ready; a blocked search crawler or Google restriction is a high-severity failure (caps at 79) and a page with no text still caps at 39. Each successfully fetched sampled URL gets its own score.
- Answer-ready content: at least 2 question headings, a 25-80 word answer under a question heading, a first paragraph of 20-90 words, a list or table, and figures (prices, percentages, counts). Author and identity: a declared author and date; Organization or business JSON-LD with a name and sameAs links.
- The report reads crawler rules for OAI-SearchBot, Claude-SearchBot and PerplexityBot on the audited URL. A restriction affects the named provider's check. Training crawler settings carry no penalty.
- Google AI Overviews and AI Mode are checked for Googlebot crawl rules and page-wide index or snippet restrictions. Actual indexing requires Search Console.
- The initial HTML check reports detected text. When no body text is detected, the AEO critical cap is 39. Unavailable robots.txt rules produce partial reports without a grade.
- Section-level snippet controls and an observed llms.txt file are informational. The audit scores observable signals on the page; it does not estimate citation probability or measure live AI answers.

## Fix plan

- "Fix these first" is a step-by-step plan, up to 5 steps. Each step picks the issue whose fix raises the score most given the steps before it, and shows that step's rise ("+12 points"). Stacking matters: under a cap a single fix often moves nothing, so ranking fixes one by one would show "+0" for real gains.
- The gains come from re-scoring the same checks, never from a guess. A partial report has no score, so its steps show no points. Ties go to failures, then heavier checks.

## Sources

- [Google AI features and search requirements](https://developers.google.com/search/docs/appearance/ai-features)
- [Google robots.txt handling](https://developers.google.com/crawling/docs/robots-txt/robots-txt-spec)
- [Google canonical declarations](https://developers.google.com/search/docs/crawling-indexing/consolidate-duplicate-urls)
- [OpenAI crawler roles](https://developers.openai.com/api/docs/bots)
- [Anthropic crawler roles](https://support.claude.com/en/articles/8896518-does-anthropic-crawl-data-from-the-web-and-how-can-site-owners-block-the-crawler)
- [Perplexity crawler roles](https://docs.perplexity.ai/docs/resources/perplexity-crawlers)

## Other rules

- **Prices on upgrade cards come from `plans/catalog.go`** in the visitor's currency (INR in India, USD elsewhere). Each report offers different tools: the SEO report leads with the full site audit and rank tracking; the AEO report links to the live AI visibility tracker.
- **Honest scope.** Each report says what its engine measures and what it does not (rankings, links, AI mentions). Do not add promises to the page copy that the score does not back.
- **The full report is free**, no email gate.
- The report is `noindex` and `no-store`; `/free-seo-audit` and `/free-aeo-audit` are indexed.
