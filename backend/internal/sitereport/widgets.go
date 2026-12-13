package sitereport

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
)

// minCompareBase is the smallest previous-period count worth comparing
// with: a jump from 1 visit to 44 is not a "+4300%" story.
const minCompareBase = 20

// widgetView is one widget ready for the template. Kind names the block
// that draws it; only the fields that kind uses are set.
type widgetView struct {
	ID, Kind, Width, Title, Source, Empty string
	KPIs                                  []kpiView
	// Block draws KPIs: one row, or this period and the comparison in two rows.
	Block      kpiBlock
	Charts     []chartView
	Legend     []legendItem
	Table      *tableView
	Bars       *barsView
	Stack      *stackView
	Donut      *donutView
	Split      []splitView
	Groups     []lineGroup
	Paragraphs []string
	Note       string
	// Comment is the author's note to the client, in paragraphs.
	Comment []string
	// ChartNotes are the report's notes dated inside a daily chart.
	ChartNotes     []markedNote
	Goals          []goalRow
	Analytics      *AnalyticsSnapshot
	AnalyticsChart template.HTML
	AnalyticsBars  []barRow
	Local          *LocalVisibility
	Audit          *Audit
	Backlinks      *Backlinks
	content        chartContent
}

type kpiView struct {
	Label, Value, Was string
	// Before is the metric in the comparison window; empty when it has none.
	Before string
	Badge  Delta
	// Compare is set on every card of a block where some card has a Before:
	// the card then names its period (NowText) and shows the earlier value
	// under it with its own dates (BeforeText).
	Compare             bool
	NowText, BeforeText string
	// Tile styles the card for the cover.
	Tile bool
	// Gap replaces "No earlier data" when the source's data starts part
	// way through the comparison window.
	Gap string
	// Visual is a small trend or ring drawn under the number.
	Visual template.HTML
}

type tableView struct {
	Head []colView
	Rows []rowView
}

type colView struct {
	Label string
	Num   bool
	// Role is "before" or "change" for the comparison columns.
	Role string
}

type rowView struct {
	Cells []cellView
	Flag  string
}

type cellView struct {
	Text, Sub string
	Href      template.URL
	Num       bool
	Badge     Delta
	// Tone colours a position: "top", "near" or "far"; a rival's position is
	// "ahead" (it beats the site) or "behind".
	Tone string
}

// barsView draws the first number of a table as bars. Measure says what the
// bars measure; each bar can carry the earlier value and the change.
type barsView struct {
	Measure string
	Rows    []barView
}

type barView struct {
	Label, Value, Was string
	Badge             Delta
	Width             float64
}

var sectionSources = map[Section]string{
	SectionSearch: "Google Search Console", SectionTraffic: "Google Analytics", SectionAnalytics: "Uplumo Analytics",
	SectionRankings: "Rank tracking", SectionCompetitors: "Rank tracking", SectionAI: "AI visibility",
	SectionLocal: "Google Maps and Business Profile", SectionAudit: "Site audit", SectionBacklinks: "Backlinks",
}

var defaultTitles = map[WidgetType]string{
	WidgetSummary: "What happened", WidgetWins: "Wins this period", WidgetGoals: "Goals",
	WidgetGSCKPIs: "Google Search at a glance", WidgetGSCTrend: "Search clicks and impressions per day",
	WidgetGSCQueries: "Top searches", WidgetGSCPages: "Top pages in Google", WidgetGSCChosenPages: "Pages we track in Google",
	WidgetGSCOpportunities: "Close to page one", WidgetGSCMovers: "Searches that rose and fell", WidgetGSCCountries: "Where searchers are",
	WidgetGA4KPIs: "Website visitors", WidgetGA4SourcesTrend: "Visits per day, by source", WidgetGA4Channels: "Where visitors come from",
	WidgetGA4Landing: "Landing pages", WidgetGA4ChosenPages: "Pages we track", WidgetGA4Audience: "New vs returning visitors",
	WidgetAISummary: "AI visibility", WidgetAIRivals: "Who AI cites instead", WidgetAIPrompts: "Prompts the client cares about",
	WidgetAIEngines:       "AI visibility by engine",
	WidgetRankCompetitors: "Rankings vs competitors", WidgetRankKeywords: "Keyword rankings", WidgetRankGroups: "Where keywords rank",
	WidgetRankMovers:    "Biggest ranking moves",
	WidgetSiteAnalytics: "Website analytics", WidgetLocal: "Local visibility", WidgetAudit: "Site health", WidgetBacklinks: "Backlinks",
}

func hasSection(snap Snapshot, section Section) bool {
	switch section {
	case SectionSearch:
		return snap.Search != nil
	case SectionTraffic:
		return snap.Site != nil
	case SectionAnalytics:
		return snap.Analytics != nil
	case SectionRankings:
		return snap.Rankings != nil
	case SectionCompetitors:
		return snap.Competitors != nil
	case SectionAI:
		return snap.AI != nil
	case SectionLocal:
		return snap.Local != nil
	case SectionAudit:
		return snap.Audit != nil
	case SectionBacklinks:
		return snap.Backlinks != nil
	}
	return false
}

func (v *widgetView) setRows(t *tableView, o WidgetOptions) {
	v.Kind, v.Table = "table", t
	if o.View != "bars" || t == nil {
		return
	}
	col := slices.IndexFunc(t.Head, func(c colView) bool { return c.Num && c.Role == "" })
	if col < 0 {
		return
	}
	before := slices.IndexFunc(t.Head, func(c colView) bool { return c.Role == roleBefore })
	change := slices.IndexFunc(t.Head, func(c colView) bool { return c.Role == roleChange })
	bars := &barsView{Measure: t.Head[col].Label}
	peak := 0.0
	values := make([]float64, len(t.Rows))
	for i, row := range t.Rows {
		text := row.Cells[col].Text
		values[i] = parseCount(text)
		if text != "" && text != "—" {
			values[i] = v.content.number("bar/"+t.Head[col].Label+"/"+row.Cells[0].Text, row.Cells[0].Text+" · "+t.Head[col].Label, values[i])
		}
		peak = math.Max(peak, values[i])
	}
	for i, row := range t.Rows {
		width := 0.0
		if peak > 0 {
			width = values[i] / peak * 100
		}
		bar := barView{Label: row.Cells[0].Text, Value: row.Cells[col].Text, Width: width}
		if values[i] != parseCount(bar.Value) {
			switch {
			case strings.Contains(bar.Value, "%"):
				bar.Value = Percent(values[i])
			case strings.Contains(bar.Value, "."):
				bar.Value = trimZero(fmt.Sprintf("%.2f", values[i]))
			default:
				bar.Value = Number(values[i])
			}
		}
		if before >= 0 && change >= 0 {
			bar.Was, bar.Badge = row.Cells[before].Text, row.Cells[change].Badge
		}
		bars.Rows = append(bars.Rows, bar)
	}
	v.Kind, v.Bars, v.Table = "bars", bars, nil
}

// parseCount reads a formatted number back for bar widths ("1,234" -> 1234).
func parseCount(text string) float64 {
	var n float64
	_, _ = fmt.Sscanf(strings.NewReplacer(",", "", "%", "", "#", "").Replace(text), "%g", &n)
	return n
}

// --- Search Console ---

var searchMetricLabels = map[string]string{"clicks": "Clicks", "impressions": "Impressions", "ctr": "CTR", "position": "Position"}

func searchValue(r Row, metric string) string {
	switch metric {
	case "clicks":
		return Number(r.Clicks)
	case "impressions":
		return Number(r.Impressions)
	case "ctr":
		return Percent(r.CTR * 100)
	default:
		return Position(r.Position)
	}
}

func searchChange(now, before Row, metric string) Delta {
	switch metric {
	case "clicks":
		return countDelta(now.Clicks, before.Clicks)
	case "impressions":
		return countDelta(now.Impressions, before.Impressions)
	case "ctr":
		return pointDelta(now.CTR, before.CTR)
	default:
		return positionDelta(now.Position, before.Position)
	}
}

// countDelta compares only with a previous count large enough to mean
// something.
func countDelta(now, before float64) Delta {
	if before < minCompareBase {
		return Delta{}
	}
	return delta(now, before)
}

func searchKPIs(s *Search, metrics []string, changes bool) []kpiView {
	now, before := Row{Clicks: s.Current.Clicks, Impressions: s.Current.Impressions, CTR: s.Current.CTR, Position: s.Current.Position},
		Row{Clicks: s.Previous.Clicks, Impressions: s.Previous.Impressions, CTR: s.Previous.CTR, Position: s.Previous.Position}
	labels := map[string]string{"clicks": "Clicks from Google", "impressions": "Impressions", "ctr": "Click-through rate", "position": "Average position"}
	var out []kpiView
	for _, m := range metrics {
		k := kpiView{Label: labels[m], Value: searchValue(now, m)}
		if m == "clicks" || m == "impressions" {
			var prev []float64
			if changes && s.HasPrevious {
				prev = searchSeries(s.PrevDaily, m == "impressions").Values
			}
			k.Visual = sparkline(searchSeries(s.Daily, m == "impressions").Values, prev)
		}
		if changes && s.HasPrevious {
			// The earlier value is always shown; a percent only with a base
			// big enough to mean something.
			k.Before = searchValue(before, m)
			if s.Previous.Impressions >= minCompareBase {
				k.Badge = searchChange(now, before, m)
			}
		}
		out = append(out, k)
	}
	return out
}

func searchRows(rows []Row, head string, o WidgetOptions, link bool, p Period, compare bool) *tableView {
	t := &tableView{Head: []colView{{Label: head}}}
	for _, m := range o.Metrics {
		t.Head = append(t.Head, colView{Label: searchMetricLabels[m], Num: true})
	}
	var before []beforeCell
	for _, r := range firstN(rows, o.Limit) {
		row := rowView{Cells: []cellView{keyCell(r.Key, link)}}
		for _, m := range o.Metrics {
			cell := cellView{Text: searchValue(r, m), Num: true}
			if m == "position" {
				cell.Tone = positionTone(r.Position)
			}
			row.Cells = append(row.Cells, cell)
		}
		t.Rows = append(t.Rows, row)
		if compare && len(o.Metrics) > 0 {
			before = append(before, searchBefore(r, o.Metrics[0]))
		}
	}
	if compare && len(o.Metrics) > 0 {
		t.addBefore(p, searchMetricLabels[o.Metrics[0]], before)
	}
	return t
}

func keyCell(key string, link bool) cellView {
	if link {
		if href := safeHref(key); href != "" {
			return cellView{Text: shortURL(key), Href: href}
		}
	}
	return cellView{Text: key}
}

// pageKey compares pages the way people type them: no scheme, no www, no
// query and no trailing slash. "/pricing" matches "https://www.site.com/pricing/".
func pageKey(raw string) (host, path string) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "/") {
		raw = "https://placeholder.invalid" + raw
	} else if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", strings.TrimSuffix(raw, "/")
	}
	host = strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "placeholder.invalid" {
		host = ""
	}
	path = strings.TrimSuffix(u.EscapedPath(), "/")
	if path == "" {
		path = "/"
	}
	return host, path
}

func samePage(item, candidate string) bool {
	ih, ip := pageKey(item)
	ch, cp := pageKey(candidate)
	return ip == cp && (ih == "" || ch == "" || ih == ch)
}

// uniquePages drops items that name a page already listed, so
// "https://site.com/pricing" and "/pricing" make one row.
func uniquePages(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if !slices.ContainsFunc(out, func(seen string) bool { return samePage(seen, item) }) {
			out = append(out, item)
		}
	}
	return out
}

func findRow(rows []Row, item string) (Row, bool) {
	for _, r := range rows {
		if samePage(item, r.Key) {
			return r, true
		}
	}
	return Row{}, false
}

func chosenSearchPages(pr *PageRows, o WidgetOptions, p Period, changes bool) *tableView {
	if pr == nil || len(o.Items) == 0 {
		return nil
	}
	t := &tableView{Head: []colView{{Label: "Page"}}}
	for _, m := range o.Metrics {
		t.Head = append(t.Head, colView{Label: searchMetricLabels[m], Num: true})
	}
	compare := changes && len(pr.Previous) > 0 && len(o.Metrics) > 0
	var before []beforeCell
	for _, item := range uniquePages(o.Items) {
		now, found := findRow(pr.Current, item)
		was, had := findRow(pr.Previous, item)
		row := rowView{Cells: []cellView{keyCell(cmp.Or(now.Key, item), true)}}
		for _, m := range o.Metrics {
			if !found {
				row.Cells = append(row.Cells, cellView{Text: "—", Num: true})
				continue
			}
			cell := cellView{Text: searchValue(now, m), Num: true}
			if changes && had && was.Impressions >= minCompareBase {
				cell.Badge = searchChange(now, was, m)
			}
			row.Cells = append(row.Cells, cell)
		}
		if !found {
			row.Cells[0].Sub = "No Google impressions in this period"
		}
		t.Rows = append(t.Rows, row)
		if compare {
			switch {
			case !found && !had:
				before = append(before, beforeCell{Text: "—"})
			case !had:
				before = append(before, newRow)
			case !found:
				before = append(before, beforeCell{Text: searchValue(was, o.Metrics[0]), Change: searchDelta(o.Metrics[0], Row{}, was)})
			default:
				now.Prev = &was
				before = append(before, searchBefore(now, o.Metrics[0]))
			}
		}
	}
	if compare {
		t.addBefore(p, searchMetricLabels[o.Metrics[0]], before)
	}
	return t
}

func opportunityTable(rows []Opportunity, limit int) *tableView {
	t := &tableView{Head: []colView{{Label: "Search"}, {Label: "Page"}, {Label: "Position", Num: true}, {Label: "Impressions", Num: true}, {Label: "Clicks", Num: true}}}
	for _, r := range firstN(rows, limit) {
		t.Rows = append(t.Rows, rowView{Cells: []cellView{{Text: r.Query}, keyCell(r.Page, true),
			{Text: Position(r.Position), Num: true}, {Text: Number(r.Impressions), Num: true}, {Text: Number(r.Clicks), Num: true}}})
	}
	return t
}

func moverTable(s *Search, limit int) *tableView {
	t := &tableView{Head: []colView{{Label: "Search"}, {Label: "Clicks now", Num: true}, {Label: "Before", Num: true}, {Label: "Change", Num: true}, {Label: "Position", Num: true}}}
	add := func(rows []Change, flag string) {
		for _, r := range firstN(rows, limit) {
			badge := delta(r.Clicks, r.PrevClicks)
			if badge.Text == "" {
				badge = Delta{Text: "New", Tone: "up"}
			}
			t.Rows = append(t.Rows, rowView{Flag: flag, Cells: []cellView{{Text: r.Key}, {Text: Number(r.Clicks), Num: true},
				{Text: Number(r.PrevClicks), Num: true}, {Badge: badge, Num: true}, {Text: Position(r.Position), Num: true}}})
		}
	}
	add(s.Gains, "up")
	add(s.Losses, "down")
	return t
}

// --- Google Analytics ---

var siteMetricLabels = map[string]string{
	"totalUsers": "Visitors", "newUsers": "New visitors", "sessions": "Visits", "bounceRate": "Bounce rate",
	"averageSessionDuration": "Avg. visit time", "keyEvents": "Key events", "screenPageViews": "Page views",
	"engagementRate": "Engagement rate",
}

func siteValue(metric string, v *float64) string {
	if v == nil {
		return "—"
	}
	switch metric {
	case "bounceRate", "engagementRate":
		return Percent(*v * 100)
	case "averageSessionDuration":
		return duration(*v)
	default:
		return Number(*v)
	}
}

// siteChange compares a GA4 metric. Counts need a previous count of 20;
// rates and averages need 20 previous visits.
func siteChange(metric string, now, before *float64, prevVisits float64) Delta {
	if now == nil || before == nil {
		return Delta{}
	}
	switch metric {
	case "bounceRate":
		if prevVisits < minCompareBase {
			return Delta{}
		}
		return toned((*now-*before)*100, trimZero(fmt.Sprintf("%.1f", math.Abs(*now-*before)*100))+" pts", true)
	case "engagementRate":
		if prevVisits < minCompareBase {
			return Delta{}
		}
		return pointDelta(*now, *before)
	case "averageSessionDuration":
		if prevVisits < minCompareBase {
			return Delta{}
		}
		return delta(*now, *before)
	default:
		return countDelta(*now, *before)
	}
}

func duration(seconds float64) string {
	s := int(math.Round(seconds))
	switch {
	case s >= 3600:
		return fmt.Sprintf("%dh %dm", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	default:
		return fmt.Sprintf("%ds", s)
	}
}

func deref(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func siteKPIs(t *SiteTraffic, metrics []string, changes bool) []kpiView {
	prevVisits := deref(t.PrevTotals["sessions"])
	var out []kpiView
	for _, m := range metrics {
		k := kpiView{Label: siteMetricLabels[m], Value: siteValue(m, t.Totals[m])}
		if m == "sessions" {
			var prev []float64
			if changes && prevVisits > 0 {
				prev = siteDailyVisits(t.PrevChannelTrend, t.Range.Previous.StartDate, t.Range.Previous.EndDate)
			}
			k.Visual = sparkline(siteDailyVisits(t.ChannelTrend, t.Range.Current.StartDate, t.Range.Current.EndDate), prev)
		}
		if changes && prevVisits > 0 && t.PrevTotals[m] != nil {
			// The earlier value is always shown; a percent only with a base
			// big enough to mean something.
			k.Before = siteValue(m, t.PrevTotals[m])
			k.Badge = siteChange(m, t.Totals[m], t.PrevTotals[m], prevVisits)
		}
		out = append(out, k)
	}
	return out
}

func rowNumber(row map[string]any, key string) *float64 {
	if v, ok := row[key].(float64); ok {
		return &v
	}
	return nil
}

func rowText(row map[string]any, key string) string {
	v, _ := row[key].(string)
	return v
}

// unknownValue is GA4's placeholder for "no value": nobody can act on it.
func unknownValue(v string) bool {
	return v == "" || v == "(not set)" || v == "(other)" || v == "(not provided)"
}

func channelRows(t *SiteTraffic, p Period, changes bool) *tableView {
	total := deref(t.Totals["sessions"])
	out := &tableView{Head: []colView{{Label: "Channel"}, {Label: "Visits", Num: true}, {Label: "Share", Num: true}, {Label: "Bounce rate", Num: true}}}
	before := byKey(t.PrevChannels, "sessionDefaultChannelGroup")
	var cells []beforeCell
	for _, row := range t.Channels {
		visits := deref(rowNumber(row, "sessions"))
		if visits <= 0 {
			continue
		}
		share := "—"
		if total > 0 {
			share = Percent(visits / total * 100)
		}
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: rowText(row, "sessionDefaultChannelGroup")}, {Text: Number(visits), Num: true},
			{Text: share, Num: true}, {Text: siteValue("bounceRate", rowNumber(row, "bounceRate")), Num: true}}})
		cells = append(cells, siteBefore("sessions", row, before[rowText(row, "sessionDefaultChannelGroup")]))
	}
	if changes && len(t.PrevChannels) > 0 {
		out.addBefore(p, "Visits", cells)
	}
	return out
}

func landingRows(t *SiteTraffic, o WidgetOptions, p Period, changes bool) *tableView {
	out := &tableView{Head: []colView{{Label: "Landing page"}}}
	for _, m := range o.Metrics {
		out.Head = append(out.Head, colView{Label: siteMetricLabels[m], Num: true})
	}
	before := byKey(t.PrevLandingPages, "landingPage")
	var cells []beforeCell
	for _, row := range t.LandingPages {
		page := rowText(row, "landingPage")
		if unknownValue(page) {
			continue
		}
		r := rowView{Cells: []cellView{{Text: page}}}
		for _, m := range o.Metrics {
			r.Cells = append(r.Cells, cellView{Text: siteValue(m, rowNumber(row, m)), Num: true})
		}
		out.Rows = append(out.Rows, r)
		if len(o.Metrics) > 0 {
			cells = append(cells, siteBefore(o.Metrics[0], row, before[page]))
		}
		if len(out.Rows) == o.Limit {
			break
		}
	}
	if changes && len(t.PrevLandingPages) > 0 && len(o.Metrics) > 0 {
		out.addBefore(p, siteMetricLabels[o.Metrics[0]], cells)
	}
	return out
}

func chosenSitePages(report *ga4.ExplorerReport, o WidgetOptions, p Period, changes bool) *tableView {
	if report == nil || len(o.Items) == 0 {
		return nil
	}
	out := &tableView{Head: []colView{{Label: "Page"}}}
	for _, m := range o.Metrics {
		out.Head = append(out.Head, colView{Label: siteMetricLabels[m], Num: true})
	}
	compare := changes && len(o.Metrics) > 0 && slices.ContainsFunc(report.Rows, func(r ga4.ExplorerRow) bool { return r.Previous != nil })
	var cells []beforeCell
	for _, item := range uniquePages(o.Items) {
		idx := slices.IndexFunc(report.Rows, func(r ga4.ExplorerRow) bool { return samePage(item, r.Dimensions["landingPage"]) })
		r := rowView{Cells: []cellView{{Text: item}}}
		for _, m := range o.Metrics {
			if idx < 0 {
				r.Cells = append(r.Cells, cellView{Text: "—", Num: true})
				continue
			}
			row := report.Rows[idx]
			cell := cellView{Text: siteValue(m, row.Current[m]), Num: true}
			if changes && row.Previous != nil {
				cell.Badge = siteChange(m, row.Current[m], row.Previous[m], deref(row.Previous["sessions"]))
			}
			r.Cells = append(r.Cells, cell)
		}
		switch {
		case idx < 0:
			r.Cells[0].Sub = "No visits started on this page in this period"
			cells = append(cells, beforeCell{Text: "—"})
		default:
			row := report.Rows[idx]
			r.Cells[0].Text = row.Dimensions["landingPage"]
			if row.Previous == nil {
				cells = append(cells, newRow)
			} else {
				m := o.Metrics[0]
				cells = append(cells, siteBefore(m, map[string]any{m: derefAny(row.Current[m])}, map[string]any{m: derefAny(row.Previous[m])}))
			}
		}
		out.Rows = append(out.Rows, r)
	}
	if compare {
		out.addBefore(p, siteMetricLabels[o.Metrics[0]], cells)
	}
	return out
}

// derefAny turns a metric pointer into a row value (nil stays nil).
func derefAny(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}

func audienceRows(t *SiteTraffic, p Period, changes bool) *tableView {
	var total float64
	for _, row := range t.Audience {
		if v := rowText(row, "newVsReturning"); v == "new" || v == "returning" {
			total += deref(rowNumber(row, "activeUsers"))
		}
	}
	out := &tableView{Head: []colView{{Label: "Visitors"}, {Label: "People", Num: true}, {Label: "Share", Num: true}, {Label: "Engagement rate", Num: true}, {Label: "Key events", Num: true}}}
	before := byKey(t.PrevAudience, "newVsReturning")
	var cells []beforeCell
	for _, row := range t.Audience {
		kind := rowText(row, "newVsReturning")
		if (kind != "new" && kind != "returning") || total == 0 {
			continue
		}
		users := deref(rowNumber(row, "activeUsers"))
		label := "New"
		if kind == "returning" {
			label = "Returning"
		}
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: label}, {Text: Number(users), Num: true}, {Text: Percent(users / total * 100), Num: true},
			{Text: siteValue("engagementRate", rowNumber(row, "engagementRate")), Num: true}, {Text: siteValue("keyEvents", rowNumber(row, "keyEvents")), Num: true}}})
		cells = append(cells, siteBefore("activeUsers", row, before[kind]))
	}
	if changes && len(t.PrevAudience) > 0 {
		out.addBefore(p, "People", cells)
	}
	return out
}

func parseDay(value string) (time.Time, error) { return time.Parse(day, value) }

// --- AI visibility ---

func aiKPIs(a *AIVisibility, changes bool) []kpiView {
	share := func(n int) string {
		if a.Answered == 0 {
			return "—"
		}
		return Percent(float64(n) / float64(a.Answered) * 100)
	}
	mentioned := kpiView{Label: "Answers that mention the brand", Value: share(a.Mentioned), Was: fmt.Sprintf("%d of %d answers", a.Mentioned, a.Answered),
		Visual: shareRing(a.Mentioned, a.Answered)}
	cited := kpiView{Label: "Answers that cite the website", Value: share(a.Cited), Was: fmt.Sprintf("%d of %d answers", a.Cited, a.Answered)}
	if p := a.Previous; changes && p != nil && p.Answered > 0 && a.Answered > 0 {
		rate := func(n, of int) float64 { return float64(n) / float64(of) }
		mentioned.Badge = pointDelta(rate(a.Mentioned, a.Answered), rate(p.Mentioned, p.Answered))
		cited.Badge = pointDelta(rate(a.Cited, a.Answered), rate(p.Cited, p.Answered))
		when := onDate(p.CheckedAt)
		mentioned.Was += fmt.Sprintf(" · was %d of %d at the check%s", p.Mentioned, p.Answered, when)
		cited.Was += fmt.Sprintf(" · was %d of %d at the check%s", p.Cited, p.Answered, when)
	}
	return []kpiView{mentioned, cited, {Label: "Answers checked", Value: Number(float64(a.Answered))}}
}

// aiRivals counts, per website, the answers that cite it while the brand's
// own site is not the one cited.
func aiRivals(a *AIVisibility, limit int) *tableView {
	counts := map[string]int{}
	for _, answer := range a.Evidence {
		seen := map[string]bool{}
		for _, source := range answer.Sources {
			if source.Owned || source.Domain == "" || seen[source.Domain] {
				continue
			}
			seen[source.Domain] = true
			counts[source.Domain]++
		}
	}
	domains := make([]string, 0, len(counts))
	for d := range counts {
		domains = append(domains, d)
	}
	slices.SortFunc(domains, func(x, y string) int { return cmp.Or(counts[y]-counts[x], strings.Compare(x, y)) })
	out := &tableView{Head: []colView{{Label: "Website AI cites"}, {Label: "Answers", Num: true}, {Label: "Share of answers", Num: true}}}
	for _, d := range firstN(domains, limit) {
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: d}, {Text: Number(float64(counts[d])), Num: true},
			{Text: Percent(float64(counts[d]) / float64(max(len(a.Evidence), 1)) * 100), Num: true}}})
	}
	return out
}

func aiEngines(a *AIVisibility) *tableView {
	type tally struct{ answers, mentioned, cited int }
	byEngine := map[string]*tally{}
	var engines []string
	for _, answer := range a.Evidence {
		t := byEngine[answer.Engine]
		if t == nil {
			t = &tally{}
			byEngine[answer.Engine] = t
			engines = append(engines, answer.Engine)
		}
		t.answers++
		if answer.Mentioned {
			t.mentioned++
		}
		if answer.Cited {
			t.cited++
		}
	}
	out := &tableView{Head: []colView{{Label: "AI engine"}, {Label: "Answers", Num: true}, {Label: "Mention the brand", Num: true}, {Label: "Cite the website", Num: true}}}
	for _, e := range engines {
		t := byEngine[e]
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: e}, {Text: Number(float64(t.answers)), Num: true},
			{Text: fmt.Sprintf("%d of %d", t.mentioned, t.answers), Num: true}, {Text: fmt.Sprintf("%d of %d", t.cited, t.answers), Num: true}}})
	}
	return out
}

// aiPrompts shows each prompt against each engine: cited, mentioned or not,
// and who the answer cited instead.
func aiPrompts(a *AIVisibility, o WidgetOptions) *tableView {
	var prompts, engines []string
	cells := map[string]AIAnswer{}
	for _, answer := range a.Evidence {
		if len(o.Items) > 0 && !slices.Contains(o.Items, answer.Prompt) {
			continue
		}
		if !slices.Contains(prompts, answer.Prompt) {
			prompts = append(prompts, answer.Prompt)
		}
		if !slices.Contains(engines, answer.Engine) {
			engines = append(engines, answer.Engine)
		}
		cells[answer.Prompt+"\x00"+answer.Engine] = answer
	}
	out := &tableView{Head: []colView{{Label: "Prompt"}}}
	for _, e := range engines {
		out.Head = append(out.Head, colView{Label: e})
	}
	for _, p := range firstN(prompts, o.Limit) {
		row := rowView{Cells: []cellView{{Text: p}}}
		for _, e := range engines {
			answer, ok := cells[p+"\x00"+e]
			switch {
			case !ok:
				row.Cells = append(row.Cells, cellView{Text: "—"})
			case answer.Cited:
				row.Cells = append(row.Cells, cellView{Badge: Delta{Text: "Cited", Tone: "up"}})
			case answer.Mentioned:
				row.Cells = append(row.Cells, cellView{Badge: Delta{Text: "Mentioned", Tone: "flat"}, Sub: citedInstead(answer)})
			default:
				row.Cells = append(row.Cells, cellView{Badge: Delta{Text: "Not mentioned", Tone: "down"}, Sub: citedInstead(answer)})
			}
		}
		out.Rows = append(out.Rows, row)
	}
	return out
}

func citedInstead(answer AIAnswer) string {
	for _, source := range answer.Sources {
		if !source.Owned && source.Domain != "" {
			return "cites " + source.Domain
		}
	}
	return ""
}

// --- Rankings ---

func rankNote(r *Rankings) string {
	parts := []string{r.Domain}
	if r.Location != "" {
		parts = append(parts, r.Location)
	}
	parts = append(parts, r.Device)
	if r.CheckedAt != nil {
		parts = append(parts, "checked "+r.CheckedAt.Format("2 Jan 2006"))
	}
	return "Saved Google results · " + strings.Join(parts, " · ") + ". Monthly searches are keyword estimates. " + rankCompareText(r)
}

// rankCompareText says which check the changes compare with.
func rankCompareText(r *Rankings) string {
	if r.ComparedWith.IsZero() {
		return "Changes compare with the previous saved check."
	}
	return "Changes compare with the newest check on or before " + r.ComparedWith.Format("2 Jan 2006") + "; a keyword not checked by then has no earlier position."
}

func positionText(p *int) string {
	if p == nil {
		return "Not in top 100"
	}
	return fmt.Sprintf("#%d", *p)
}

func volumeText(v *int) string {
	if v == nil {
		return "—"
	}
	return Number(float64(*v))
}

// rankCompetitors puts the site's position next to each competitor's, per
// keyword. With no competitors chosen it shows the three seen most often.
func rankCompetitors(r *Rankings, o WidgetOptions) *tableView {
	competitors := slices.Clone(o.Items)
	if len(competitors) == 0 {
		seen := map[string]int{}
		for _, row := range r.Rows {
			for _, c := range row.Competitors {
				if d := evidenceDomain(c.Domain); d != "" {
					seen[d]++
				}
			}
		}
		for d := range seen {
			competitors = append(competitors, d)
		}
		slices.SortFunc(competitors, func(a, b string) int { return cmp.Or(seen[b]-seen[a], strings.Compare(a, b)) })
		competitors = firstN(competitors, 3)
	}
	out := &tableView{Head: []colView{{Label: "Keyword"}, {Label: "Monthly searches", Num: true}, {Label: "You", Num: true}}}
	for _, c := range competitors {
		out.Head = append(out.Head, colView{Label: c, Num: true})
	}
	for _, row := range firstN(r.Rows, o.Limit) {
		you := cellView{Text: positionText(row.Position), Num: true}
		if row.Position != nil {
			you.Tone = positionTone(float64(*row.Position))
		}
		cells := []cellView{{Text: row.Keyword}, {Text: volumeText(row.Volume), Num: true}, you}
		for _, c := range competitors {
			rank := 0
			for _, rc := range row.Competitors {
				if matchesDomain(evidenceDomain(rc.Domain), c) && (rank == 0 || rc.Rank < rank) {
					rank = rc.Rank
				}
			}
			cell := cellView{Text: "—", Num: true}
			if rank > 0 {
				cell.Text = fmt.Sprintf("#%d", rank)
				// Red where the rival beats the site, green where the site wins.
				cell.Tone = "behind"
				if row.Position == nil || rank < *row.Position {
					cell.Sub, cell.Tone = "ahead of you", "ahead"
				}
			}
			cells = append(cells, cell)
		}
		out.Rows = append(out.Rows, rowView{Cells: cells})
	}
	return out
}

func rankKeywords(r *Rankings, o WidgetOptions) *tableView {
	out := &tableView{Head: []colView{{Label: "Keyword"}, {Label: "Position", Num: true}, {Label: "Change", Num: true}, {Label: "Monthly searches", Num: true}, {Label: "Ranking page"}}}
	for _, row := range r.Rows {
		if len(o.Items) > 0 && !slices.ContainsFunc(o.Items, func(k string) bool { return strings.EqualFold(k, row.Keyword) }) {
			continue
		}
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: row.Keyword}, {Text: positionText(row.Position), Num: true},
			{Badge: rankMove(row), Num: true}, {Text: volumeText(row.Volume), Num: true}, keyCell(row.URL, true)}})
		if len(out.Rows) == o.Limit {
			break
		}
	}
	return out
}

func rankGroups(r *Rankings) *tableView {
	out := &tableView{Head: []colView{{Label: "Position"}, {Label: "Keywords", Num: true}}}
	for _, g := range []struct {
		label string
		n     int
	}{{"Top 3", r.Top3}, {"4 to 10", r.Top10 - r.Top3}, {"11 to 20", r.Top20 - r.Top10}, {"Lower or not ranking", r.Total - r.Top20}} {
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: g.label}, {Text: Number(float64(g.n)), Num: true}}})
	}
	return out
}

// moveSize is how far a keyword moved; one that entered or left the top 100
// counts from position 101, so it ranks with the biggest moves.
func moveSize(r RankRow) int {
	const outside = 101
	now, before := outside, outside
	if r.Position != nil {
		now = *r.Position
	}
	if r.Previous != nil {
		before = *r.Previous
	}
	return abs(before - now)
}

func rankMovers(r *Rankings, limit int) *tableView {
	rows := slices.Clone(r.Rows)
	rows = slices.DeleteFunc(rows, func(row RankRow) bool { return rankMove(row).Text == "" || rankMove(row).Tone == "flat" })
	slices.SortStableFunc(rows, func(a, b RankRow) int { return moveSize(b) - moveSize(a) })
	out := &tableView{Head: []colView{{Label: "Keyword"}, {Label: "Position", Num: true}, {Label: "Change", Num: true}}}
	for _, row := range firstN(rows, limit) {
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: row.Keyword}, {Text: positionText(row.Position), Num: true}, {Badge: rankMove(row), Num: true}}})
	}
	return out
}

// kpiBlock is a row of headline cards. When any card has a value from the
// comparison window, every card shows this period's value with its dates and,
// under it, the earlier value with its dates (the solid and dashed marks
// match the chart lines). A card with no earlier value shows a dash, never a
// zero.
type kpiBlock struct {
	Cards []kpiView
	// Grid is the CSS class of the card grid.
	Grid string
}

func newKPIBlock(cards []kpiView, p Period, tile bool) kpiBlock {
	b := kpiBlock{Cards: slices.Clone(cards), Grid: "kpis"}
	if tile {
		b.Grid = "score"
	}
	compare := slices.ContainsFunc(b.Cards, func(k kpiView) bool { return k.Before != "" || k.Gap != "" })
	for i := range b.Cards {
		b.Cards[i].Tile = tile
		if compare {
			b.Cards[i].Compare = true
			b.Cards[i].NowText, b.Cards[i].BeforeText = rangeText(p.Start, p.End), rangeText(p.PrevStart, p.PrevEnd)
		}
	}
	return b
}

// countryName is the English name of a Search Console country key. Google
// names countries by ISO 3166-1 alpha-3 code ("ind"); an unknown key is shown
// as Google sent it.
func countryName(key string) string {
	region, err := language.ParseRegion(key)
	if err != nil {
		return key
	}
	if name := display.English.Regions().Name(region); name != "" {
		return name
	}
	return key
}
