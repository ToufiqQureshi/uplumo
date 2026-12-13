# Analytics (GA4): rules and why

- **Read only, customer's own data.** The grant is `analytics.readonly`; the
  property is the one the project connected. A project can never read another
  project's property: the connection is looked up by the project in the path,
  after project access is checked.
- **No hard-coded field list.** The dimension and metric pickers come from
  Google's metadata for that property, custom definitions included. Presets
  are only starting points.
- **Inputs are checked before Google is called** (names, 1-4 dimensions, 1-10
  metrics, no duplicates, sort and filter on chosen fields, 250 rows max), so
  a bad request never spends the property's quota.
- **Few reads.** The overview is one batch call; a report is one batch call for
  both periods. The dashboard and the tab share one cached overview. The
  channel cards and the by-source chart come from one daily channel report;
  channel bounce rate is rebuilt as 1 − engaged sessions ÷ sessions, which is
  Google's own definition, so no extra report is needed.
- **No data is not an error.** A period without traffic (a new property, a
  site without ecommerce, a previous period before tracking began) returns
  empty rows and no totals, never a failure. Google's 502-class problems are
  logged with their code, because the edge proxy hides the response body.
- **Only what the data shows.** Insights come from `RULES` in
  `ga4Insights.ts`: changes under 10% or with a previous base under 20 are not
  reported (tiles and table rows too); a row is judged only with at least 10
  sessions and 1% of the site; a rate is "worse" at 15 points below the site,
  a duration at half the site's. A spike is a day with 20+ visits and 3× the
  median day; its channel "looks like bots" when 80%+ of its visits that day
  left without engaging. Visits up 50%+ while the average visit halves is
  called low-quality growth. GA4 placeholders such as "(not set)" are never
  flagged. Row-to-row notes (gains, drops, weakest) need every row of the
  report, so a multi-page report does not name a winner from one page.
  Empty cards are hidden.
- **Honest numbers.** When Google samples, thresholds or restricts data
  (`limitedData`), the screen says so; restricted metrics show "—", not 0.
- **Search pages are judged per page, not per keyword.** Analytics never
  says which search a visitor typed, so the card never claims a keyword
  brought a lead. A page is judged only with 10+ search clicks and 10+
  organic visits; "no key events" is said only when the site records key
  events at all; "converts well" needs twice the site's organic rate. Both
  sources read the same days, so clicks and visits are comparable.
