---
title: "AI Crawlers: GPTBot, OAI-SearchBot, ClaudeBot and Which to Allow"
description: "A plain list of AI crawlers from OpenAI, Anthropic, Perplexity, Google and Apple, what each does, robots.txt examples, and how to check what you block."
date: 2026-12-18
author: James
image: /site/blog/ai-crawlers-cover.webp
related: what-is-llms-txt, chatgpt-traffic-google-analytics, how-to-get-website-cited-by-ai
---

![AI crawlers: search bots that can cite you, training bots, and user-triggered fetchers](/site/blog/ai-crawlers-cover.webp)

*Blocking a training crawler is a policy choice. Blocking a search crawler removes you from that assistant's answers.*

**AI crawlers are bots that AI companies use to read web pages. They fall into three groups: search crawlers such as OAI-SearchBot and PerplexityBot, which let assistants cite and link your pages; training crawlers such as GPTBot and ClaudeBot, which collect content for model training; and user-triggered fetchers such as ChatGPT-User, which load a page when a person asks.**

An online furniture shop blocked "all AI bots" in robots.txt after reading about AI training. Months later, the owner asked ChatGPT for "solid oak dining tables under $1,000" and saw competitors listed with links, but never their own shop. The block had included OAI-SearchBot, the crawler ChatGPT search uses. Removing that one line, while keeping GPTBot blocked, made the shop eligible for ChatGPT search again and still kept its content out of OpenAI training.

## In this guide

- [The three types of AI crawlers](#the-three-types-of-ai-crawlers)
- [AI crawler list](#ai-crawler-list)
- [Which AI crawlers to allow](#which-ai-crawlers-to-allow)
- [robots.txt examples](#robotstxt-examples)
- [Check what your site blocks](#check-what-your-site-blocks)
- [Why AI crawler visits do not show in GA4](#why-ai-crawler-visits-do-not-show-in-ga4)
- [Frequently asked questions](#frequently-asked-questions)
- [Decide your policy in ten minutes](#decide-your-policy-in-ten-minutes)

## The three types of AI crawlers

![Three types of AI crawlers: search crawlers, training crawlers and user-triggered fetchers, with examples](/site/blog/ai-crawlers-types.webp)

*Each company publishes separate user agents, so you can allow one purpose and block another.*

- **Search crawlers** build the index an assistant searches when it answers. Block them and the assistant cannot cite or link your pages.
- **Training crawlers** collect content that may be used to train future models. Blocking them does not remove you from AI search. (For how AI search differs from SEO, see [SEO vs AEO vs GEO](/blog/seo-vs-aeo-vs-geo).)
- **User-triggered fetchers** visit a page because a person asked the assistant to look at it. Some companies say robots.txt may not apply to these, because a user made the request.

## AI crawler list

The user agents below come from each company's own documentation, checked on 18 December 2026. Names change, so check the source before you edit robots.txt.

| Company | User agent | Purpose | Block it and… |
| --- | --- | --- | --- |
| OpenAI | `OAI-SearchBot` | ChatGPT search results | You are not shown in ChatGPT search answers |
| OpenAI | `GPTBot` | Model training | Your content should not be used for training |
| OpenAI | `ChatGPT-User` | Visits when a user asks | robots.txt may not apply |
| Anthropic | `Claude-SearchBot` | Claude search quality | Fewer of your pages in Claude's search answers |
| Anthropic | `ClaudeBot` | Model training | Future content excluded from training |
| Anthropic | `Claude-User` | Visits when a user asks | Claude cannot fetch your pages for users |
| Perplexity | `PerplexityBot` | Perplexity search results; not training | You are not shown in Perplexity search |
| Perplexity | `Perplexity-User` | Visits when a user asks | Generally ignores robots.txt |
| Google | `Google-Extended` | Token only: Gemini training and grounding | No effect on Google Search or AI Overviews |
| Apple | `Applebot` | Siri and Spotlight search; may be used for training | Out of Apple search features |
| Apple | `Applebot-Extended` | Token only: Apple model training | Still in Apple search results |
| Common Crawl | `CCBot` | Public web archive used by many AI datasets | Out of future archives |

Sources: [OpenAI](https://developers.openai.com/api/docs/bots), [Anthropic](https://support.claude.com/en/articles/8896518-does-anthropic-crawl-data-from-the-web-and-how-can-site-owners-block-the-crawler), [Perplexity](https://docs.perplexity.ai/docs/resources/perplexity-crawlers), [Google](https://developers.google.com/crawling/docs/crawlers-fetchers/google-common-crawlers#google-extended), [Apple](https://support.apple.com/en-us/119829).

Three details are easy to miss:

- **Google-Extended and Applebot-Extended do not crawl.** They are robots.txt tokens that tell Google and Apple how to use pages their normal crawlers already fetched.
- **OpenAI says each setting is independent**, and a robots.txt change can take about 24 hours to affect ChatGPT search.
- **Applebot follows Googlebot rules** when your robots.txt does not mention Applebot.

## Which AI crawlers to allow

For most businesses that want customers to find them, the sensible default is:

- **Allow** the search crawlers: OAI-SearchBot, Claude-SearchBot, PerplexityBot, Applebot, and Bingbot (Copilot and some other assistants use Bing's index).
- **Allow** the user-triggered fetchers, so assistants can open a page a customer asks about.
- **Decide** on the training crawlers: GPTBot, ClaudeBot, CCBot and the Google-Extended and Applebot-Extended tokens. Blocking them protects your content from training use; allowing them may help future models know your brand. Neither choice affects AI search directly.

Publishers who sell their content often block training crawlers. A local service business or a SaaS usually gains more from being known than it loses.

## robots.txt examples

**Allow AI search, block AI training:**

```text
User-agent: GPTBot
Disallow: /

User-agent: ClaudeBot
Disallow: /

User-agent: CCBot
Disallow: /

User-agent: Google-Extended
Disallow: /

User-agent: Applebot-Extended
Disallow: /

User-agent: *
Allow: /
```

**Keep a private area out of every crawler:**

```text
User-agent: *
Disallow: /account/
Disallow: /checkout/
```

A rule for a named user agent replaces the `*` rules for that bot. If you add a `GPTBot` group, repeat any `Disallow` lines from `*` that should still apply to it.

Anthropic also supports the non-standard `Crawl-delay` directive for ClaudeBot if crawling puts load on your server.

![Pick a robots.txt policy: allow search and fetchers, then choose for training](/site/blog/ai-crawlers-policy.webp)

*Most sites that want AI search traffic block training at most, never search.*

## Check what your site blocks

robots.txt is only one place a bot can be blocked. Check three:

1. **robots.txt.** Open `yoursite.com/robots.txt` and look for the user agents above, and for a `User-agent: *` group with `Disallow: /`.
2. **Firewall and CDN.** Bot protection from your CDN or host can block AI crawlers even when robots.txt allows them. Perplexity's docs give example firewall rules that allow its bots by user agent and published IP ranges.
3. **Server logs.** Search your access logs for `OAI-SearchBot`, `PerplexityBot` and `Claude-SearchBot`. Status 403 or 429 means something is blocking them.

Uplumo's Site Audit reads your robots.txt and flags two cases separately: AI search agents that are blocked, raised as a warning, and training crawlers that are blocked, shown only as information because that is a valid choice. It also notes a missing [llms.txt file](/blog/what-is-llms-txt), which is optional.

## Why AI crawler visits do not show in GA4

GA4 counts visits by running a JavaScript tag in the visitor's browser. Crawlers such as GPTBot and OAI-SearchBot fetch the HTML and usually do not run that tag, so their visits never reach GA4. That is expected, not a broken setup.

To see crawler activity, use server logs or your CDN's bot analytics. To see people who click through from ChatGPT or Perplexity, use referral data in GA4; our guide to [ChatGPT traffic in Google Analytics](/blog/chatgpt-traffic-google-analytics) shows where to find it.

## Frequently asked questions

### What is the difference between GPTBot and OAI-SearchBot?

OAI-SearchBot finds pages to show and link in ChatGPT search. GPTBot collects content that may be used to train OpenAI models. You can allow OAI-SearchBot and block GPTBot.

### Should I block AI crawlers?

Block training crawlers if you do not want your content used for training. Do not block search crawlers if you want to be cited and linked in ChatGPT, Claude, Perplexity or Apple search.

### Does blocking Google-Extended remove my site from AI Overviews?

No. Google says Google-Extended does not affect inclusion in Google Search. AI Overviews are controlled with Search controls such as `nosnippet`; see [how to rank in AI Overviews](/blog/how-to-rank-in-ai-overviews).

### Do AI crawlers follow robots.txt?

The search and training crawlers from OpenAI, Anthropic, Perplexity, Google and Apple say they do. User-triggered fetchers may not, because a person requested the page.

## Decide your policy in ten minutes

Open your robots.txt today. Make sure no search crawler is blocked, decide yes or no on training crawlers, and check your CDN's bot settings. Then ask ChatGPT and Perplexity a question your best page answers, and see whether they can cite it.

[Start free with Uplumo](https://uplumo.com/sign-up) · [Compare current plans](https://uplumo.com/pricing)
