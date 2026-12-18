---
title: "SEO Audit Checklist: Full Website and Technical SEO Audit (2027)"
description: "Run a full website SEO audit in a practical order, with a technical and on-page SEO checklist: indexing, links, content, AI crawlers, fixes and verification."
date: 2026-12-05
updated: 2026-12-18
author: James
image: /site/blog/full-website-seo-audit-checklist-cover.webp
related: why-website-not-ranking-google, keyword-cannibalization, aeo-audit-checklist
---

![Full website SEO audit checklist from crawl and indexing to content and measurement](/site/blog/full-website-seo-audit-checklist-cover.webp)

*Start with pages that matter to the business, then follow the evidence.*

**A full website SEO audit checks whether important pages can be found, crawled, indexed, understood and used by visitors. Begin with Search Console and a short list of business-critical URLs. Fix access or indexing problems first, then review page intent, titles, internal links and outcomes. Recheck the exact affected URLs after each fix.**

A SaaS company's product comparison page has no Google impressions. A crawler reports 70 title warnings elsewhere. The right first action is to inspect the comparison page's index status and internal links, not to rewrite 70 titles. A good audit orders work by impact and evidence.

## In this guide

- [Define the pages and goals](#define-the-pages-and-goals)
- [Check crawling and indexing](#check-crawling-and-indexing)
- [Inspect site structure and links](#inspect-site-structure-and-links)
- [Review content and search intent](#review-content-and-search-intent)
- [Check experience and conversions](#check-experience-and-conversions)
- [Technical and on-page SEO checklist](#technical-and-on-page-seo-checklist)
- [Prioritize the findings](#prioritize-the-findings)
- [Verify fixes after publishing](#verify-fixes-after-publishing)
- [Frequently asked questions](#frequently-asked-questions)
- [Audit the page closest to the goal](#audit-the-page-closest-to-the-goal)

## Define the pages and goals

Do not start a full-site audit with a generic score. Start with the website's business goal and a page inventory: homepage, main service or product pages, important category pages, key articles, contact or signup pages, and any pages that recently lost search visibility. Record each URL's intended audience and action.

Compare the inventory with the sitemap and Search Console. This does not mean every URL belongs in the index. Login pages, duplicates and internal search results may be intentionally excluded. The question is whether the URLs the business relies on are accessible and represented correctly.

A working audit sheet can be simple:

| URL | Intended search | Intended action | Index state | Main issue | Owner |
| --- | --- | --- | --- | --- | --- |
| /services/example | Service query | Inquiry | Check | Unknown | SEO |
| /compare/example | Comparison query | Signup | Check | Unknown | Content |
| /pricing | Brand or pricing query | Purchase | Check | Unknown | Product |

This table is illustrative; replace placeholders with real pages. Keep the date and source of every finding so the next reviewer knows whether a fix was verified or merely suggested.

## Check crawling and indexing

Open **Search Console → Indexing → Pages** to look for site-wide patterns, then use **URL Inspection** on each priority page. The live test and indexed version answer different questions: a page may be reachable now but still have an older indexed state. Check response status, redirect destination, canonical selection, robots rules, noindex directives and whether Google can fetch the main content.

Google's [technical requirements](https://developers.google.com/search/docs/essentials/technical) describe what a page must meet to be eligible for Search. A page excluded intentionally is not an SEO emergency. A priority page blocked accidentally is. A sitemap helps discovery, but submitting one does not force indexing or ranking.

![SEO audit decision path for a priority page: accessible, indexable, relevant and measurable](/site/blog/full-website-seo-audit-checklist-priority-path.webp)

*Find the first broken stage before working on downstream details.*

If an audit tool cannot fetch a URL, inspect the exact error before changing the website. It might be a temporary outage, authentication requirement, firewall response or tool limitation. Confirm with URL Inspection, a browser and server logs where available. Avoid calling an issue “fixed” solely because a crawler's badge turned green.

## Inspect site structure and links

Important pages need clear internal paths. Check whether a user can reach them from relevant navigation, category pages or contextual links. A sitemap URL with no useful internal links may be discoverable but difficult for users to find. Look for broken links, redirect chains and links pointing to an obsolete or wrong version of a page.

Review the URL hierarchy and canonical URLs. If two pages answer the same question, decide whether each serves a distinct intent; our guide to [keyword cannibalization](/blog/keyword-cannibalization) shows how to find and fix the overlap. If variants exist because of tracking parameters or filters, make sure the preferred page is clear. Do not remove valuable pages just because a crawler calls their titles similar.

For each internal-link issue, record the source page, destination URL, current behavior and proposed change. “Add internal links” is too vague. “Link the pricing FAQ to the comparison page using a descriptive anchor” is testable.

## Review content and search intent

For a page with impressions but few clicks, inspect the actual queries in **Search Console → Performance → Search results**. Compare the searcher's likely question with the page title, introduction and content. A commercial query may need pricing, scope, limitations or examples; a troubleshooting query may need a sequence of checks. The result page also tells you whether users seem to expect a tool, a guide, a category page or local options.

A page with no impressions may still be new, indexed for other queries or not matched to demand. Do not claim “Google penalized it” without evidence. Check indexing first, then the query and competitor formats. The [website not ranking guide](/blog/why-website-not-ranking-google) helps separate indexing, clicks and leads.

Useful content answers the question with accurate details and a clear next step. Inspect outdated facts, unsupported claims, thin explanations and duplicated paragraphs. Review titles and descriptions for clarity, but treat a title change as a hypothesis to measure, not a guaranteed CTR lift. Google may generate a different result title or snippet. On Shopify, Wix or Webflow you can [fix titles and meta descriptions from one screen](/blog/shopify-wix-webflow-seo) instead of editing each page in the builder.

For pages aimed at AI answers, use the [AEO audit checklist](/blog/aeo-audit-checklist) after the technical basics. A page must be understandable to people first. No special markup guarantees inclusion in an AI answer.

## Check experience and conversions

An SEO audit should follow the visitor past the search result. On mobile and desktop, check whether the page loads, the main content is readable, forms work and the next action is obvious. If a sign-up form fails, increasing impressions will not solve the business problem. Use real analytics and form or CRM data where configured; do not equate clicks with leads.

Check important pages for layout shifts, slow interaction or blocked resources. Core Web Vitals can identify experience problems, but one field-data threshold is not a substitute for testing a broken booking form or inaccessible product content. Prioritize issues by user impact and affected page rather than by a tool's severity label alone.

If Analytics and Search Console differ, remember they measure different stages. Search Console records Google Search clicks and impressions; Analytics relies on website measurement and its settings. Google's [data comparison guidance](https://developers.google.com/search/docs/monitor-debug/google-analytics-search-console) explains why the totals can diverge.

## Technical and on-page SEO checklist

Use this list on each priority page and on one page of every template (product, category, blog post). Check each item on the live URL, not in the editor.

**Technical SEO**

- The page returns status 200, not a redirect chain or soft 404.
- It is indexed (URL Inspection) and has no unintended `noindex`.
- The canonical URL points to itself or to the page you chose.
- robots.txt does not block it, its CSS or its JavaScript.
- It is in the XML sitemap, and the sitemap lists only indexable URLs.
- The main content is in the HTML or renders without errors.
- It works on mobile and passes Core Web Vitals, or you know why not.
- HTTPS everywhere, with HTTP redirecting once to HTTPS.
- Search crawlers for AI assistants are not blocked by mistake; see our guide to [AI crawlers](/blog/ai-crawlers).

**On-page SEO**

- One unique title that states what the page offers.
- A meta description that matches the search intent.
- One H1, and headings that follow the questions people ask.
- The answer or offer is visible near the top.
- No other page on the site targets the same intent.
- Descriptive internal links point to it from related pages.
- Images have useful alt text and sensible file sizes.
- Structured data, where used, matches the visible content.
- Facts, prices and dates are current.

An [llms.txt file](/blog/what-is-llms-txt) is optional and does not affect Google rankings, so leave it off the critical list.

## Prioritize the findings

Rank each finding by importance of the affected page, evidence that users or search engines encounter the issue, cost to fix, and confidence that the proposed change addresses it. A low-effort broken link on an important page may come before a speculative content rewrite across 100 pages.

| Priority | Example finding | First action |
| --- | --- | --- |
| Critical | Main service page accidentally noindexed | Remove the unintended directive and verify the live URL |
| High | Important page returns a server error | Fix the response and check logs and URL Inspection |
| Medium | Page gets relevant impressions but weak clicks | Inspect queries and result title before testing a revision |
| Lower | Duplicate title on an intentionally excluded page | Record or ignore with a reason |

These are illustrative priorities, not universal rules. A small site with only five key pages can review each deeply. A larger site should group repeated patterns by template and verify a sample before bulk changes.

Uplumo's [website SEO audit tool](/seo-audit-tool) groups findings by affected URL. Its free check helps inspect a page, while the fuller Site Audit on eligible plans supports a broader investigation. Check the plan and credit details before running paid work. Bring the audit finding together with Search Console and Analytics so the recommendation has context.

## Verify fixes after publishing

Record the original issue, affected URL, change and release date. Retest the live page and, where appropriate, use URL Inspection. Then allow time for Google to recrawl and reprocess it. Google's [recrawl guidance](https://developers.google.com/search/docs/crawling-indexing/ask-google-to-recrawl) explains that requests do not guarantee immediate indexing.

Measure the same query and page set after an appropriate period. If a page becomes indexable but still gets no meaningful impressions, revisit search intent, page quality and internal links. If clicks improve but leads do not, inspect the landing experience and conversion events. Avoid attributing a change to one fix when promotions, seasonality or a broader site update happened at the same time.

![SEO audit change log with issue, affected URL, fix date, verification and next measurement](/site/blog/full-website-seo-audit-checklist-change-log.webp)

*An audit is complete when the fix and its result can be checked again.*

For tool selection, the [SEO tools for small businesses comparison](/blog/best-seo-tools-for-small-businesses) helps match crawlers, rankings and analytics to the job you are trying to do.

## Frequently asked questions

### What does a full website SEO audit include?

It checks the important pages' access, indexing, internal links, content intent, user experience and measurement. The exact depth depends on site size and business goals.

### Can a free SEO audit check my entire website?

A free page check can reveal useful issues on one URL, but a full-site audit needs an inventory and a crawl or manual review across important pages. Confirm the scope of any tool before treating its score as a site-wide diagnosis.

### Which SEO issue should I fix first?

Fix confirmed access or indexing problems on commercially important pages first. Then prioritize issues that affect real user journeys, relevant search exposure or conversions.

### Will fixing audit issues guarantee rankings?

No. Technical fixes can remove obstacles, while relevance, competition and search systems still determine whether a page appears for a query.

## Audit the page closest to the goal

Pick one important URL, inspect how Google sees it and compare that with what a visitor experiences. Record one verified issue, one change and a date for checking the outcome.

[Start free with Uplumo](https://uplumo.com/sign-up) · [Compare current plans](https://uplumo.com/pricing)
