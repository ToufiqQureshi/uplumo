# Business logic

- **Free by design.** The report only reads data the project already has.
  It never starts a rank check, audit, AI check or backlink refresh, because
  those cost money and the user clicked "report", not "buy data".
- **The agency decides what the client sees.** Pages, widgets, metrics,
  chosen pages, keywords, competitors and prompts, order, width, colour, font
  and cover are the user's choice. Nothing is fixed except the limits below.
- **Content edits belong to one report.** Source data, reusable layouts and
  scheduled reports keep their own values. A saved report with content edits
  retains its exact date window. The renderer validates links and prints
  text as text. If an edited field no longer matches, the author resolves
  it before saving.
- **Editing costs no extra reads.** Each source is read once per workspace,
  project and period and reused for 30 minutes, so dragging widgets around
  does not hammer Google. A failed read is not cached: the next edit retries.
  "Not connected" or "nothing saved yet" is reused for 2 minutes only, so a
  source the author connects, or a first check they run, shows up quickly.
  The cache key starts with the workspace, so one workspace never sees
  another's data.
- **Limits keep reports fast and inside the 500 KB report size.** Up to 12
  pages, 60 widgets, 50 rows and 20 chosen items per widget, notes of 4,000
  characters, 50 saved templates per workspace. The server checks every
  value; the builder only offers valid ones.
- **The client sees only what the data supports.** The builder preview shows
  every widget, and an empty one says why (not connected, nothing saved yet,
  failed to load) so the author can fix it. The saved report leaves out
  widgets with no data, and a page left with none, so one full layout fits
  every client; the author still gets the list of what was left out. A
  source that failed to load stays visible with its reason, so a missing
  read is never hidden.
- **Full detail by default.** A new report starts with every widget each
  source offers (except chosen pages and headings, which need the author's
  input) and tables list 25 rows, the most the server keeps per table.
- **Each improvement is listed once.** When the layout has a wins block with
  lines, "What happened" leaves out its Improved group.
- **Data that changed.** Rank tracking counts any saved check, not only a
  newest run that finished, so a failed or running newer run never hides
  earlier results. A site audit that failed after crawling pages still shows
  the issues it found; a project domain saved with a scheme or www still
  matches the crawled host.
- **Comparisons need a real base.** A change badge needs at least 20 in the
  previous period (visits for rates and averages, the count itself for
  counts). "+4300%" from 1 visit is not shown. Rates move in points. The
  earlier value is always shown (under the value on a card, an earlier-value column) when the
  comparison window had data; under 20 the change is the plain difference.
- **Custom comparison dates are checked by the server.** Both dates are
  required with `custom` and forbidden with any other mode, valid
  `YYYY-MM-DD`, in order, at most 90 days and ending before the report period
  starts (an overlap would compare the site with itself). The windows may
  differ in length, but a comparison may be at most 3 days longer than the
  period (`gsc.MaxComparisonExtraDays`, the same rule the Search Console
  reader enforces, so a whole month cannot be compared with a 7 day report);
  percentages compare totals, not daily averages, so the
  report says which dates it compared. The builder repeats these checks only
  to save a round trip.
- **Earlier value on the card, never an invented zero.** A card shows the
  earlier value and its dates under the current value; a metric with no
  earlier value shows a dash and "No earlier data". A percent still needs a
  base of 20.
- **"Why" lines come from both windows' numbers.** Clicks are explained by
  impressions, click-through rate and position, and by the searches, pages and
  countries that lost the most. Nothing is said when the earlier window has
  fewer than 20 impressions or visits (no "was 0" growth), and a factor that
  moved less than 5% (half a place for position) is reported as unchanged. "Mostly because" picks the
  factor (impressions or click-through rate) whose log change has the same
  direction as the clicks and the larger size, so a rise in impressions is never
  blamed for a fall in clicks; with no such factor the line is left out.
  Countries only cover the current top 10, so a country that vanished is not
  listed.
- **One comparison window, decided once.** previous, month, year or custom is turned
  into exact dates in `period.go` and sent to every source, so a table, a
  chart and a headline number always compare with the same days. Month on
  month needs a range up to one month (or whole months); a longer range is
  refused because it would overlap itself. Search Console keeps 16 months: when
  the window is older, Search says so and shows no comparison.
- **Saved checks follow the report's dates.** Rank positions, the audit,
  the backlink snapshot, the AI visibility check and the local checks are
  the newest check taken by the period's end (a
  past month never shows a check run after it; a period that runs to the
  latest day with search data uses the newest check). Their "before" is the
  newest check by the end of the comparison window. A keyword not checked by
  then has no earlier position instead of borrowing a later first check, so
  "before" is never newer than the window it claims. AI visibility compares
  with the check before the one it shows, and says so.
- **Biggest moves first.** Keyword movers count a keyword that entered or
  left the top 100 from position 101, so it is never cut for a 1-place move.
  Competitor columns count www.rival.com and rival.com as one site. A
  rival's position is red where it beats the site and green where the site
  wins; the site's own position takes the usual top/near/far colour.
- **The client reads the story first.** A new report opens with the
  summary, then AI visibility, then rankings vs competitors, then the
  Search, traffic and site detail.
- **Search Console comparison dates are bounded.** A caller-supplied base may
  be at most three days longer than the period (calendar months differ by
  that much), so the public Search Console route cannot be used to read a
  far bigger window.
- **Next steps and wins come from numbers.** Every line names a page, search,
  channel or issue and its before and after; with nothing to point at there is
  no line. The wins block and a page takeaway are left out when empty.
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
- **A month is built and emailed once.** `go_report_schedule_runs` is UNIQUE
  on (schedule, month), so two server replicas, a restart or a slow tick
  cannot queue it twice. A replica claims a run with `FOR UPDATE SKIP LOCKED`
  and a 10 minute lease, so another replica leaves it alone while it works.
- **A client never gets the same email twice.** Every successful address is
  stored in `sent_recipients` right after Loops accepts it; a retry only
  sends to the rest and never rebuilds the report (the run keeps its report
  id and share token). A crash between Loops accepting and that write can
  resend one email.
- **Nothing is sent for a month the schedule was not active for.**
  `active_since` moves forward when a schedule is created or switched on, and
  a month is queued only if the schedule was active before that month's 4th.
  Saving after the 4th never emails last month at once.
- **The 4th, not the 1st.** Search Console's final data lags three days
  (`gscDelayDays`); on the 4th the whole previous month is final.
- **Paid plans only.** Turning a schedule on needs a paid plan, and the job
  checks again when the month is due, so a workspace that dropped to Free is
  not emailed.
- **Off until configured.** Without `LOOPS_TRANSACTIONAL_MONTHLY_REPORT_ID`
  nothing is queued, built or sent, and saving says it is not set up, so the
  product never promises an email that cannot go out.
- **Emails carry no failure text.** A run's `last_error` is a short sentence of
  ours, never a provider response. Loops rejects empty template values, so
  every variable has a value ("See the full report for every number." fills
  missing headline lines).
- **Same title twice.** If the project already has a report with the month's
  title, the new one is saved as "... (2)", up to (5), then the run retries
  and fails after 10 attempts instead of looping.

- **The author has the last word.** Every widget takes a comment shown to the
  client under it. "What happened" and "Wins" can be switched to the author's
  own lines (start from the report's lines, rewrite, remove, add; no lines
  leave the block out). The sentence under each page title can be replaced or
  hidden. The numbers themselves are never editable: they come from the data.
- **A saved report can be edited.** The builder input is saved with the
  report; "Edit" opens it in the builder and Update saves over it with the
  same client link. Reports made before this, or rewritten by an agent, say
  they cannot be opened and offer a new report instead.
- **A partly covered earlier window is not compared.** When Search Console,
  Google Analytics or Uplumo Analytics data starts after the comparison window starts (for
  example Analytics added on 27 Oct, compared with 1–31 Oct), that source's
  earlier numbers are dropped: no earlier value, no percent, no "grew" line.
  Cards say "Data only from 27 Oct" and the widget explains it. A few days of
  data against a whole month looked like 31,000% growth to clients.
- **Quiet days are not late tracking.** The earlier window counts as partly
  covered only when it starts with at least 3 empty days and that run is
  longer than any empty run in the report period. Uplumo Analytics reads the
  first event of the earlier window in the same batch as its totals.
- **Chart notes explain the lines.** The author's dated notes are numbered by
  date across the report, pinned on that day in every daily chart (Search
  Console clicks and impressions, Analytics visits by source, Uplumo
  Analytics) and listed under the chart. Notes outside the report period are
  not shown. Templates never carry notes: they belong to one report.
- **Goals use the report's own numbers.** A goal is a target for one headline
  number (clicks, impressions, visitors, visits, key events, lead actions,
  keywords in the top 10) in the report period. The bar shows the share of
  the target, capped at full; a missing source says so instead of showing 0.
  A goals widget reads only its goals' sources.
