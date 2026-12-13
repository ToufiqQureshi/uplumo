# Content Editor flow

## Open and edit

1. `ContentEditorPage` loads the project's draft list, project domain, and selected draft from `/api/v1/projects/{projectId}/content/drafts/...`.
2. Typing updates the local draft. After three seconds without an edit, one save request writes the current version; **Save draft** sends it immediately. These database requests do not use provider credits.
3. Preview, score tabs, outline, metadata controls, and formatting run locally. Opening the page or changing tabs does not call a paid provider.
4. Scoring (SEO and AI-answer checks, language detection, phrase lists) runs entirely in the browser from the draft text: 0 network calls and 0 paid calls per keystroke. Score buttons only switch tabs, scroll or focus a field.

## Open a live page: 0 paid calls

"Edit in Content Editor" (Site Audit issues, AI visibility answer proof, Pages tab of Google Search) → `POST .../content/drafts/import {url}` → `PageImporter`: the URL must be on the project's domain or its subdomains; a page already imported returns its draft unchanged and unfetched; otherwise the server fetches it through the audit SSRF guard (10 s, 2 MB, at most three redirects that stay on the site), keeps the title, meta description, headings, paragraphs, lists, quotes, links and images as Markdown (navigation, header and footer left out; at the top, a breadcrumb whose links all lead to sections above the page, a line equal to the meta description, and a short date + "min read" byline are dropped, looking only at the first four blocks and stopping at the first heading, image or list). A page that cannot be fetched answers 422 `page_unreadable` with the reason in words ("the page was not found (HTTP 404)", "its address does not exist", "the site refused our request (HTTP 403)", "it did not answer within 10 seconds", "it redirects to another website (x)", "it is not a web page", "it has no readable text"). From the Pages tab, one free Search Console read (`topQueryForPage`) finds the page's top search at the same time as the import and becomes the editor's `keyword`; a failed read opens the editor without one. An image keeps its original address (made absolute against the page, the lazy-load address or widest `srcset`/`<picture>` candidate when `src` is a placeholder) and its place in the text; a `<figure>` caption becomes an italic line under it. Tracking pixels (1 pixel wide or high), `data:` addresses, SVG sprite references and anything past 100 images are skipped. The image files are not copied at import: the preview and the exports point at the original address, and WordPress publish copies only images that are not already on the connected site (the 10-image limit counts only those), saves a draft with `source_url`, and the browser opens `content-editor?draft=…`. Concurrent clicks share one fetch and one draft.

## Paid actions

- Each explicit AI action click sends one `POST /content/assistant/generate` with an idempotency key. The backend spend guard settles the provider cost, capped at 15 credits per action; the response reports credits used for the toast. The suggestion changes the draft only after the writer chooses Insert or Replace.
- Search briefs require an eligible paid plan; a matching cached brief uses no extra credits. A cache miss or confirmed Refresh sends one `POST /content/brief`, which makes one depth-30 DataForSEO SERP call and parses up to 16 candidate pages to find 8 readable pages. The displayed maximum and provider hold use the same billing catalog entry; all 16 parse attempts are included in the ceiling. For supported Labs markets, one keyword-suggestions call (20 suggestions plus seed) supplies volume, difficulty and intent together; there is no separate intent call. The shared brief cache lasts 30 days. Concurrent refreshes and refreshes within one minute reuse the same result. Maximum external calls per fresh brief: 1 SERP + 16 page parses + 1 keyword lookup = 18; parsing stops at 8 usable pages. Unsupported markets skip the keyword lookup.
- The SERP call sets `load_async_ai_overview` (+$0.002, refunded by DataForSEO when Google shows no AI Overview), so the brief quote is about 32 credits instead of 30 (`billing.ContentBriefMaxUSD` uses `dataforseo.SerpAIOverviewCostUSD`). From that one SERP response the brief also keeps, at no extra call: Google's AI Overview (text with link targets removed, up to 20 cited pages with the passage Google took, up to 12 phrases it uses beyond the topic's own words), the featured snippet (source and format: paragraph, list or table), up to 12 related searches, and which result types Google shows (videos, forums, images…). Competitor pages the overview cites are flagged. Whether the overview cites the project's own site is worked out per request, after the shared cache, so one workspace's domain never changes another's brief.
- People also ask: only a question's own title becomes a brief question. Before 13 Dec 2026 the title of the page Google shows under an expanded answer was added too, so the AEO score asked writers to answer page titles.
- Briefs cached before this change have `serpRead: false`; the editor asks for a Refresh (a paid, confirmed click) instead of buying the new data on its own.
- Neither action is triggered by page load, tab change, focus, or rerender. Failed paid requests are not retried automatically.

## Export and blog theme

All of this is free: no provider call, no credits.

- **Copy HTML**, **Download .html** and **Download .md** in the Publish tab run in the browser from the current editor text (`article-export.tsx`). The .html file adds the title, meta description and, when the draft has no unsaved edits, the JSON-LD from the existing schema preview. Each draft save refreshes that preview.
- **My blog theme** reads the project's CSS once with `POST /content/theme/get` (cached for the session) and saves it with `POST /content/theme/save`; an empty CSS removes it. One click is one save; failed saves are not retried.
- The preview dialog shows the article in that CSS inside a sandboxed frame without scripts. The frame gets the same plain HTML the export writes.

## WordPress

The Publish tab reads connection and publication status. After a WordPress connection exists and the draft is saved, the writer explicitly chooses **Send as draft** or **Publish now**. `sitepublish.Service.Publish` copies each unique article image when needed, renders the article, saves the post, then adds supported schema. A matching leading body H1 is omitted from preview and publish output; the saved Markdown remains unchanged.

## Full-draft review

Analyze full draft sends the full document and up to 6,000 characters of brief evidence. Oversized inputs are refused before the provider call. Reports are read-only and must be checked by the writer. Identical workspace, document, research and instructions reuse a private seven-day PostgreSQL report; concurrent identical requests on one server share a single model call and credit hold, and wait without holding a database connection. A report that was built and billed is returned even if caching it fails. Different workspaces never share reports. Switching tools or completing the first autosave preserves the displayed result. Opening another draft clears it.
