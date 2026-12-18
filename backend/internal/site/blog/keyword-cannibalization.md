---
title: "Keyword Cannibalization: How to Find and Fix It in Search Console"
description: "What keyword cannibalization is, how to find it in Google Search Console in five minutes, when it is not a problem, and five fixes with a worked example."
date: 2026-12-18
author: James
image: /site/blog/keyword-cannibalization-cover.webp
related: why-website-not-ranking-google, how-to-check-google-keyword-rankings, full-website-seo-audit-checklist
---

![Keyword cannibalization: two pages on one site competing for the same Google search](/site/blog/keyword-cannibalization-cover.webp)

*When two of your pages take turns ranking for one search, neither ranks as well as one strong page would.*

**Keyword cannibalization happens when two or more pages on the same site target the same search intent, so Google switches between them and neither ranks as well as one clear page could. Find it in Search Console by filtering a query and opening the Pages tab. Fix it by merging the pages, separating their intent, or making one the clear main page.**

A cleaning company has a service page, "Office Cleaning Services," and a blog post, "Office Cleaning Services: What to Expect." For the search "office cleaning services," Google shows the service page one week at position 9 and the blog post the next week at position 14. The rank tracker graph looks like a heartbeat. Leads come only from the service page, so every week the blog post wins, the business loses enquiries.

## In this guide

- [What keyword cannibalization is](#what-keyword-cannibalization-is)
- [When it is not a problem](#when-it-is-not-a-problem)
- [How to find keyword cannibalization](#how-to-find-keyword-cannibalization)
- [A worked example](#a-worked-example)
- [Five ways to fix keyword cannibalization](#five-ways-to-fix-keyword-cannibalization)
- [How to prevent it](#how-to-prevent-it)
- [Frequently asked questions](#frequently-asked-questions)
- [Check your top ten queries](#check-your-top-ten-queries)

## What keyword cannibalization is

Google usually shows one or two results per site for a query. When several of your pages answer the same need, Google has to guess which one is best, and the guess can change from week to week. The signals that would help one page (internal links, backlinks, clicks) are split between them.

The symptoms:

- The ranking URL for a keyword keeps switching between two of your pages.
- Positions swing more than for your other keywords.
- Both pages sit on page two, while neither has ever reached the top five.
- The "wrong" page ranks: a blog post where you need the product page.

Keyword cannibalization is about **intent**, not words. "Running shoes" and "best running shoes for beginners" share words but not intent; one page each is right. "Office cleaning services" and "office cleaning company" share intent; one page should own both.

## When it is not a problem

Not every overlap needs a fix. Leave it alone when:

- **Two of your pages rank together on page one.** That is more space in the results, not cannibalization.
- **The pages serve different intents.** A pricing page and a "how much does X cost" guide can both rank for a cost query if each gets clicks.
- **The overlap is tiny.** A page that gets 3 impressions a month for a query at position 60 is noise.
- **Google picks the right page consistently.** If the page you want ranks every week, a second page appearing rarely costs nothing.

Fix cannibalization only where it costs clicks or leads.

## How to find keyword cannibalization

**In Google Search Console (free):**

1. Open **Performance → Search results**, set the date range to the last 3 months.
2. Click **+ New → Query**, choose "Queries containing" and enter the keyword.
3. Open the **Pages** tab. If two or more of your URLs have meaningful impressions for the same query, write them down.
4. Click each page, then open the **Queries** tab to see where else they overlap.

Start with the 20 queries that bring the most impressions. Cannibalization on a query nobody searches is not worth your time.

**In a rank tracker:** look for keywords whose ranking URL changed in the last 90 days. A tracker that stores the URL with every check makes this a filter, not a hunt. Our guide to the [best rank tracking tools](/blog/best-rank-tracking-tools) lists which ones store it.

**With a site search:** search `site:yourdomain.com "keyword"` in Google to see which of your pages Google associates with the term. It is rough but quick.

**In Uplumo:** the Opportunities tab of the Google Search page reviews your own Search Console data every week on paid plans and flags searches where several of your pages compete, naming the page that leads and the pages competing with it.

![Find keyword cannibalization in Google Search Console: filter one query, open the Pages tab, compare impressions and position for each URL](/site/blog/keyword-cannibalization-search-console.webp)

*One query, two URLs with impressions: write both down and compare intent.*

## A worked example

Here is the Search Console data, over three months, for the query "office cleaning services" on the illustrative cleaning company's site:

| Page | Impressions | Clicks | CTR | Avg. position |
| --- | --- | --- | --- | --- |
| /office-cleaning (service page) | 3,100 | 62 | 2.0% | 11.2 |
| /blog/office-cleaning-what-to-expect | 2,400 | 19 | 0.8% | 14.6 |

The pages split 5,500 impressions. The blog post gets 39% of them (2,400 ÷ 5,500) but only 23% of the clicks (19 ÷ 81), and it produces no leads. The intent of the query is commercial: people want a provider. The service page is the right owner.

The fix: merge the blog post's useful sections (what is included, how often, a checklist) into the service page, redirect the blog URL to it with a 301, and point internal links at the service page. Then watch the query for six to eight weeks.

## Five ways to fix keyword cannibalization

| Situation | Fix |
| --- | --- |
| Two pages say the same thing | **Merge** into the stronger URL and 301-redirect the other |
| Pages serve different intents but overlap in titles | **Differentiate**: rewrite titles, headings and focus so each owns one intent |
| A near-duplicate must stay live (for example, a print version) | **Canonical**: point it to the main page with `rel="canonical"` |
| Internal links point to the wrong page | **Re-link**: use the keyword as anchor text only for links to the main page |
| Thin tag or archive pages compete with real pages | **Noindex** the thin pages, or remove them |

![Five keyword cannibalization fixes: merge and redirect, differentiate intent, canonical, re-link, noindex thin pages](/site/blog/keyword-cannibalization-fixes.webp)

*Pick the fix by the situation; merging is the most common and the most effective.*

**Merge and redirect** is right most of the time. Keep the URL with more links and conversions, move every useful section into it, then 301-redirect the other URL. Update the sitemap and internal links.

**Differentiate** when both pages deserve to exist. Change the weaker page's title and H1 to its own intent ("Office Cleaning Checklist: 30 Tasks by Frequency") and remove the main keyword from it.

Do not use `noindex` on a page that has backlinks and traffic; you throw that value away. And do not delete a page without a redirect; that creates a 404 for every link pointing to it.

After any fix, request indexing for the main page in Search Console's URL Inspection tool and give Google a few weeks before judging. If rankings still do not move after the fix, our checklist for [a website not ranking on Google](/blog/why-website-not-ranking-google) covers the other causes.

## How to prevent it

1. **Keep a keyword map**: one primary keyword and intent per URL, in a shared sheet.
2. **Search your own site before writing.** If a page already targets the intent, improve it instead of writing a new one.
3. **Give blog posts informational intents** and leave commercial terms to service and product pages.
4. **Review ranking URLs monthly** in your rank tracker or Search Console; see [how to check Google keyword rankings](/blog/how-to-check-google-keyword-rankings).

A regular [SEO audit](/blog/full-website-seo-audit-checklist) catches duplicate titles and near-duplicate pages, which are early signs of cannibalization.

## Frequently asked questions

### What is keyword cannibalization in SEO?

It is when two or more pages on one site target the same search intent, so Google alternates between them and both rank lower than one clear page would.

### Is keyword cannibalization bad?

Only when it costs clicks or leads, for example when the wrong page ranks or both pages stay on page two. Two of your pages on page one is not a problem.

### How do I check for keyword cannibalization for free?

In Google Search Console, filter the Performance report by a query and open the Pages tab. Two or more URLs with real impressions for the same query need a closer look.

### Should I delete cannibalizing pages?

Merge them and use a 301 redirect instead of deleting, so you keep their links and visitors. Delete only thin pages with no traffic or links.

## Check your top ten queries

Open Search Console, take your ten highest-impression queries and check the Pages tab for each. If one shows two URLs splitting impressions, decide which page should own the search and merge or differentiate the other this week.

[Start free with Uplumo](https://uplumo.com/sign-up) · [Compare current plans](https://uplumo.com/pricing)
