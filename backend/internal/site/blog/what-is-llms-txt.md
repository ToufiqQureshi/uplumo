---
title: "What Is llms.txt? How to Write One and When It Helps"
description: "What llms.txt is, the exact file format, a copy-ready example, how it differs from robots.txt, and what Google and AI assistants actually do with it."
date: 2026-12-18
author: James
image: /site/blog/what-is-llms-txt-cover.webp
related: seo-vs-aeo-vs-geo, ai-crawlers, how-to-get-website-cited-by-ai
---

![What is llms.txt: a markdown file at the site root that points AI agents to a site's most useful pages](/site/blog/what-is-llms-txt-cover.webp)

*llms.txt is a reading list for AI agents, not a ranking switch.*

**llms.txt is a plain markdown file at `/llms.txt` that gives AI agents a short summary of a website and links to its most useful pages, ideally in clean markdown. It was proposed in 2024 to help assistants and coding agents read a site without wading through menus and scripts. It is optional: Google says Google Search does not use it.**

A SaaS company asks its developer to "add llms.txt so we show up in ChatGPT." The developer adds the file in ten minutes. Three months later nothing has changed in AI answers, and the team decides llms.txt is useless. Both expectations were wrong. The file helps agents that choose to read it find the right pages faster. It does not make anyone cite you, and it cannot fix a page that AI crawlers are blocked from reading.

## In this guide

- [What llms.txt is for](#what-llmstxt-is-for)
- [The llms.txt format](#the-llmstxt-format)
- [An llms.txt example you can copy](#an-llmstxt-example-you-can-copy)
- [llms.txt vs robots.txt vs sitemap.xml](#llmstxt-vs-robotstxt-vs-sitemapxml)
- [Does llms.txt help SEO or AI visibility?](#does-llmstxt-help-seo-or-ai-visibility)
- [How to create and check your llms.txt](#how-to-create-and-check-your-llmstxt)
- [Frequently asked questions](#frequently-asked-questions)
- [Do the access fixes first](#do-the-access-fixes-first)

## What llms.txt is for

Web pages are built for people: navigation, cookie banners, scripts and ads surround the text. An AI agent that fetches a page to answer a question has to strip all that away and still fit the result into a limited context window. The [llms.txt proposal](https://llmstxt.org/), written by Jeremy Howard and first published on 3 September 2024, suggests a shortcut: one small markdown file that says what the site is and where the detailed, clean content lives.

The proposal is now at version 2.1. Its author notes that thousands of sites publish the file, documentation platforms generate it automatically, Chrome's Lighthouse checks for it in its agentic browsing audits, and OpenAI, Anthropic and Google publish llms.txt files for their own developer documentation.

It is used most where agents read the most: software documentation that coding assistants follow to get an API call right. The same structure works for a business that wants to state its products, policies and key pages in one place.

## The llms.txt format

The file lives at `/llms.txt` on your site, or at a subpath such as `/docs/llms.txt` to cover only that section. It uses markdown in a fixed order:

1. **An H1 with the site or project name.** This is the only required part.
2. **A blockquote** with a one- or two-sentence summary.
3. **An optional `Base URL:` line** for resolving relative links.
4. **Optional detail paragraphs or lists** (no H1 or H2 here).
5. **H2 sections**, each with a list of links in the form `- [Name](url): optional note`.

The proposal also suggests offering a markdown copy of important pages at the same URL with `.md` added, and pointing to it with `rel="alternate" type="text/markdown"`. That part is optional; most business sites start with the file alone.

![llms.txt format: required H1 name, blockquote summary, optional details and H2 sections with link lists](/site/blog/what-is-llms-txt-format.webp)

*Only the H1 is required. The summary and the link sections are what make the file useful.*

## An llms.txt example you can copy

Here is a short file for an illustrative project management SaaS. Replace the names and URLs with yours.

```markdown
# TaskFlow

> TaskFlow is project management software for small agencies: tasks,
> client approvals and time tracking in one workspace.

TaskFlow is sold worldwide. Plans and prices are on the pricing page.

## Product

- [Features](https://example.com/features): What TaskFlow does, by team role
- [Pricing](https://example.com/pricing): Current plans, limits and trial
- [Integrations](https://example.com/integrations): Supported apps

## Help

- [Getting started](https://example.com/help/start.md): Set up a first project
- [API reference](https://example.com/docs/api.md): Endpoints and examples

## Optional

- [Blog](https://example.com/blog): Guides and product news
```

Keep it short. List the pages that answer the questions customers ask, with one line each that says what the page answers. Uplumo's own file at [uplumo.com/llms.txt](https://uplumo.com/llms.txt) follows the same pattern for its product pages and guides.

## llms.txt vs robots.txt vs sitemap.xml

These three files do different jobs. llms.txt does not replace either of the others.

| File | What it does | Who reads it | Controls access? |
| --- | --- | --- | --- |
| `robots.txt` | Says which crawlers may fetch which paths | Search and AI crawlers that respect it | Yes, as a signal |
| `sitemap.xml` | Lists every page you want indexed | Search engines | No |
| `llms.txt` | Summarizes the site and links the most useful pages | AI agents that choose to read it | No |

If `robots.txt` blocks an AI search crawler, an llms.txt file will not help, because the crawler will not fetch the pages it links to. Check access first; our guide to [AI crawlers](/blog/ai-crawlers) lists the user agents and the rules for each.

## Does llms.txt help SEO or AI visibility?

**For Google Search, no.** Google's own guide to [generative AI features in Search](https://developers.google.com/search/docs/appearance/ai-features) says you don't need to create llms.txt files or other special markup to appear in Google Search or its AI features, because Google Search itself doesn't use them. AI Overviews and AI Mode use Google's normal index and ranking systems.

**For other assistants, it is a small, optional hint.** No major assistant has published a rule that it ranks or cites sites with an llms.txt file higher. Agents that browse on a user's behalf, and coding assistants reading documentation, can use it to find the right page faster. That is useful, but it is not a visibility strategy.

So treat llms.txt as a 30-minute task you do after the work that matters more:

1. AI search crawlers can fetch your pages ([AI crawlers](/blog/ai-crawlers)).
2. Your pages answer the question in the first lines and show evidence ([how to get cited by AI](/blog/how-to-get-website-cited-by-ai)).
3. Other sites mention you, because assistants trust repeated, independent sources.

The [difference between SEO, AEO and GEO](/blog/seo-vs-aeo-vs-geo) explains why the same foundations drive Google and AI answers.

![Priority order for AI search work: crawler access first, then answer-first pages, then third-party mentions, then llms.txt](/site/blog/what-is-llms-txt-priority.webp)

*llms.txt comes last. Access, answers and mentions move AI visibility more.*

## How to create and check your llms.txt

1. **Pick 5 to 20 pages** that answer real customer questions: product, pricing, key services, help and policies.
2. **Write one line per page** that says what it answers, not marketing copy.
3. **Save the file as UTF-8 plain text** and serve it at `https://yourdomain.com/llms.txt` with a 200 status and a `text/plain` or `text/markdown` content type.
4. **Open it in a browser.** If you see your site's HTML or a 404 page, the server is not serving the file. Many sites answer every unknown URL with the home page, which looks like success but is not.
5. **Keep it current.** Update the file when you add or remove a key page; stale links send agents to 404s.

Most website builders let you upload a file to the site root; on Shopify and some hosted platforms you may need an app or a redirect to a hosted file. An "llms.txt generator" can draft the list, but you should still edit the one-line notes by hand.

Uplumo's Site Audit checks whether your site serves a real `/llms.txt` and not an HTML error page, and reports a missing file as low-priority information. The same audit checks which AI search crawlers your `robots.txt` blocks, which matters more.

## Frequently asked questions

### Is llms.txt a standard?

No. It is a public proposal at llmstxt.org, not a standard from a standards body, and no assistant is required to read it.

### Does Google use llms.txt?

No. Google says Google Search, including AI Overviews and AI Mode, does not use llms.txt or other special AI files.

### Where do I put llms.txt?

At the root of your domain, `/llms.txt`. You can also add one under a subpath such as `/docs/llms.txt` to describe only that section.

### Should a small business add llms.txt?

It does no harm and takes little time, so add it once your pages are crawlable and answer customer questions clearly. Do not expect it to change rankings or AI mentions on its own.

## Do the access fixes first

Before you write llms.txt, open your `robots.txt` and confirm that AI search crawlers can read your key pages. Then add the file, list the pages that answer real questions, and check it serves as plain text.

[Start free with Uplumo](https://uplumo.com/sign-up) · [Compare current plans](https://uplumo.com/pricing)
