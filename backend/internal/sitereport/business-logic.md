# Business logic

- **Free by design.** The report only reads data the project already has.
  It never starts a rank check, audit, AI check or backlink refresh, because
  those cost money and the user clicked "report", not "buy data".
- **The agency decides what the client sees.** Pages, widgets, metrics,
  chosen pages, keywords, competitors and prompts, order, width, colour, font
  and cover are the user's choice. Nothing is fixed except the limits below.
- **Editing costs no extra reads.** Each source is read once per workspace,
  project and period and reused for 30 minutes, so dragging widgets around
  does not hammer Google. A failed read is not cached: the next edit retries.
  The cache key starts with the workspace, so one workspace never sees
  another's data.
- **Limits keep reports fast and inside the 500 KB report size.** Up to 12
  pages, 60 widgets, 50 rows and 20 chosen items per widget, notes of 4,000
  characters, 50 saved templates per workspace. The server checks every
  value; the builder only offers valid ones.
- **Empty widgets say why.** A widget whose source is not connected, has no
  saved check or failed to load shows that reason in the report and in the
  builder's list, instead of disappearing or showing zero.
- **Data that changed.** Rank tracking counts any saved check, not only a
  newest run that finished, so a failed or running newer run never hides
  earlier results. A site audit that failed after crawling pages still shows
  the issues it found; a project domain saved with a scheme or www still
  matches the crawled host.
- **Comparisons need a real base.** A change badge needs at least 20 in the
  previous period (visits for rates and averages, the count itself for
  counts). "+4300%" from 1 visit is not shown. Rates move in points.
- **Highlights come from numbers.** "What happened" lines are computed from
  the data: changes, visits that grew while each visit got much shorter (bots
  or the wrong audience), a day with 3× the usual visits and the channel
  behind it (called bot-like when 80% of those visits left at once), AI
  citation share and who AI cites instead, rank movement, audit and links.
  Problems that are not a drop (bot-like spikes, shorter visits, critical
  audit issues) get a "!" warning, never a down arrow.
- **Narrow screens stack cards.** Below 900 px (the builder preview, phones)
  half-width cards take the full width so tables stay readable; text in a
  table wraps between words, never mid-word.
- **GA4 placeholders are not pages.** "(not set)" and similar rows are never
  listed as landing pages or suggestions.
- **Double clicks save once.** Concurrent saves from the same author with
  identical inputs share one run. A second click later with the same title
  gets the existing "title already exists" error from the reports service.
- **Safe to share.** The document has no scripts and loads nothing, fonts are
  system stacks, colours are validated hex. Links are limited to http(s)
  URLs. It is served under the existing report sandbox and CSP, and the
  builder preview runs under the same CSP without same-origin access.
- **Evidence uses its own date.** Search and analytics use the report dates.
  Rank, AI, Maps, audit and backlink evidence is a saved check with its own
  date shown under the widget.
- **Global copy.** Plain English, `1,234` number style, dates as `7 Oct 2026`;
  nothing assumes a country.
- **White label.** The report's brand colour wins, then the workspace's
  branding accent; the existing brand bar and "Prepared by" header come from
  the report viewer.
