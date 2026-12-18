---
title: "How to Rank in Google AI Overviews: What Google Says Works"
description: "How Google picks the pages it cites in AI Overviews, what Google says you do not need to do, a seven-step checklist, and how to track AI Overview citations."
date: 2026-12-18
author: James
image: /site/blog/how-to-rank-in-ai-overviews-cover.webp
related: seo-vs-aeo-vs-geo, how-to-get-website-cited-by-ai, best-rank-tracking-tools
---

![How to rank in Google AI Overviews: be indexed, answer the fan-out questions, track citations](/site/blog/how-to-rank-in-ai-overviews-cover.webp)

*An AI Overview cites pages that Google's normal ranking systems already trust for the question and its follow-ups.*

**To rank in Google AI Overviews, your page must be indexed, allowed to show a snippet, and good enough to rank for the question and its related follow-up questions. Google builds AI Overviews from its normal Search index and ranking systems, so the work is strong SEO plus clear, specific answers, not a special file or markup.**

A physiotherapy clinic writes a page on "how long does a sprained ankle take to heal." It ranks at position 6, but the AI Overview above it cites three other sites. Those pages answer the healing time in the first lines, then cover the follow-ups people ask next: grades of sprain, when to see a doctor, when to start walking. The clinic's page opens with 300 words about the clinic. After the clinic moves the answer up and adds the follow-up sections, the page has a real chance to be cited.

## In this guide

- [How Google chooses pages for AI Overviews](#how-google-chooses-pages-for-ai-overviews)
- [What you do not need to do](#what-you-do-not-need-to-do)
- [Seven steps to get cited in AI Overviews](#seven-steps-to-get-cited-in-ai-overviews)
- [Which searches show AI Overviews](#which-searches-show-ai-overviews)
- [How to track AI Overview citations](#how-to-track-ai-overview-citations)
- [How to stop AI Overviews using a page](#how-to-stop-ai-overviews-using-a-page)
- [Frequently asked questions](#frequently-asked-questions)
- [Start with ten questions](#start-with-ten-questions)

## How Google chooses pages for AI Overviews

Google's own [guide to generative AI features in Search](https://developers.google.com/search/docs/fundamentals/ai-optimization-guide) says AI Overviews are "rooted in our core Search ranking and quality systems." Two techniques decide which pages get cited:

- **Retrieval (grounding).** Google retrieves relevant pages from its Search index, reads them, writes the answer and links to the pages that support it.
- **Query fan-out.** The model runs related searches at the same time to collect more results. Google's example: for "how to fix a lawn that's full of weeds," fan-out searches include "best herbicides for lawns" and "how to prevent weeds in lawn."

![Query fan-out: one search becomes several related searches, and AI Overviews cite pages that rank for them](/site/blog/how-to-rank-in-ai-overviews-fan-out.webp)

*A page that answers the main question and its follow-ups can be retrieved by more than one of the fan-out searches.*

AI Overviews sit inside the wider shift described in [SEO vs AEO vs GEO](/blog/seo-vs-aeo-vs-geo). So a page can be cited even if it is not in the top three for the main search, because it ranks for one of the follow-up searches. And a page that ranks well but buries the answer is easy to skip.

Google also sets two hard rules. A page must be **indexed and eligible to show with a snippet**, and the site must not be excluded from Search generative AI features in Search Console.

## What you do not need to do

Google's guide has a "mythbusting" section that lists things you can ignore for Google Search:

- **An llms.txt file or other AI text files.** Google Search does not use them. (Other AI tools may read them; see [what llms.txt is](/blog/what-is-llms-txt).)
- **Special schema markup.** Structured data is not required for AI features, though it still helps with rich results.
- **Chunking content into tiny pieces** or rewriting it "for AI."
- **Pages for every variation of a question.** Google says making separate pages for fan-out queries mainly to manipulate results breaks its scaled content abuse policy.
- **Fake mentions** across forums and blogs.

That saves a lot of wasted work. What is left is ordinary SEO done well.

## Seven steps to get cited in AI Overviews

1. **Check the basics.** Use URL Inspection in [Search Console](https://search.google.com/search-console) to confirm the page is indexed. Make sure it has no `nosnippet` tag and that robots.txt does not block Googlebot.
2. **Answer in the first two sentences.** Put the direct answer at the top, with the number, time or name the searcher wants.
3. **Cover the follow-up questions.** List the five questions a person asks next and answer each under its own heading. People Also Ask and Google's related searches show you what they are.
4. **Add something only you know.** Google asks for "non-commodity" content: first-hand results, your own data, prices you have checked, photos you took. A summary of other pages gives the model nothing new.
5. **Keep facts current.** Google says to fix factual errors and update pages when information changes, so it represents your page correctly.
6. **Build the page's authority.** AI Overviews draw on pages that rank. Internal links from related pages and links from other sites still matter.
7. **Fill in your business details.** For local and product searches, Google can show details from your Google Business Profile and Merchant Center, so keep both complete.

![Seven-step AI Overview checklist: indexed with snippet, answer first, follow-ups, original facts, fresh, links, business details](/site/blog/how-to-rank-in-ai-overviews-checklist.webp)

*Steps 1 and 2 take an afternoon. Steps 3 to 6 are where the real gains are.*

## Which searches show AI Overviews

AI Overviews appear mostly for questions, comparisons and "how to" searches. Short navigational searches ("facebook login") and many purely commercial searches often show none. The same search can show an overview in one country and not in another, and on mobile but not desktop.

Do not guess. Check your ten most important searches in each market you sell to, on both devices, and note which show an overview and who it cites. The pages cited tell you what Google thinks a good answer looks like.

## How to track AI Overview citations

**Search Console.** Google's guide points to Search Console for traffic from AI Overviews and AI Mode. Its Insights report groups the searches that led to your site appearing in AI features, and impression share shows how often AI answers for a group linked to you.

**A rank tracker that saves the overview.** Many rank trackers record whether an AI Overview appeared; some save the pages it cited. Uplumo's [Google AI Overview tracker](/ai-overview-tracker) stores the overview and its cited pages with each check, for the country and device you choose, next to your organic position. Our list of [rank tracking tools](/blog/best-rank-tracking-tools) compares how other tools handle it.

Track three numbers per keyword: whether an overview showed, whether it cited you, and which competitor it cited instead. The last one is the most useful: open that page and compare it with yours.

## How to stop AI Overviews using a page

Some publishers want the opposite. Google's controls work at page level:

- `nosnippet` stops a page's text being used in snippets and in AI Overviews.
- `max-snippet` limits how much text can be shown.
- `data-nosnippet` hides a section of a page.

Blocking the `Google-Extended` token in robots.txt does **not** remove you from AI Overviews; it controls use of your content for Gemini training and grounding outside Search. Our guide to [AI crawlers](/blog/ai-crawlers) explains each bot and token.

## Frequently asked questions

### How do I get my website in Google AI Overviews?

Make sure the page is indexed and can show a snippet, answer the question in the first lines, cover the follow-up questions, add facts only you have, and keep building the page's rankings. Google uses its normal ranking systems to pick the pages it cites.

### Do I need schema markup to appear in AI Overviews?

No. Google says structured data is not required and there is no special schema for AI Overviews. Keep using schema for rich results.

### Do AI Overviews reduce clicks?

They can for simple questions, because the answer is on the results page. Being cited keeps your brand in the answer and gives you a link, so it is better than ranking under an overview that cites competitors.

### How long does it take to appear in AI Overviews?

There is no fixed time. Once Google recrawls an improved page, it can be cited for some searches within weeks, but pages with weak rankings rarely get cited until those rankings improve.

## Start with ten questions

Pick ten questions your buyers ask before they choose a provider. Check which show an AI Overview and which pages it cites, then improve your page for the three where a competitor is cited and you rank on page one. Track the same ten every week, so you see when the overview changes.

[Start free with Uplumo](https://uplumo.com/sign-up) · [Compare current plans](https://uplumo.com/pricing)
