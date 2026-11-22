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
  both periods. The dashboard and the tab share one cached overview.
- **Only what the data shows.** Insights come from `RULES` in
  `ga4Insights.ts`: changes under 10% or with a previous base under 20 are not
  reported; a row is judged only with at least 10 sessions and 1% of the
  site; a rate is "worse" at 15 points below the site, a duration at half the
  site's. Empty cards are hidden.
- **Honest numbers.** When Google samples, thresholds or restricts data
  (`limitedData`), the screen says so; restricted metrics show "—", not 0.
