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
)

// minCompareBase is the smallest previous-period count worth comparing
// with: a jump from 1 visit to 44 is not a "+4300%" story.
const minCompareBase = 20

// widgetView is one widget ready for the template. Kind names the block
// that draws it; only the fields that kind uses are set.
type widgetView struct {
	ID, Kind, Width, Title, Source, Empty string
	KPIs                                  []kpiView
	Charts                                []template.HTML
	Table                                 *tableView
	Bars                                  *barsView
	Stack                                 *stackView
	Donut                                 *donutView
	Split                                 []splitView
	Lines                                 []Highlight
	Paragraphs                            []string
	Note                                  string
	Analytics                             *AnalyticsSnapshot
	Local                                 *LocalVisibility
	Audit                                 *Audit
	Backlinks                             *Backlinks
}

type kpiView struct {
	Label, Value, Was string
	Badge             Delta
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
	// Tone colours a position: "top", "near" or "far".
	Tone string
}

type barsView struct{ Rows []barView }

type barView struct {
	Label, Value string
	Width        float64
}

type stackView struct {
	Days   []stackDay
	Legend []string
	Peak   string
}

type stackDay struct {
	Label, Title string
	Segments     []stackSegment
}

type stackSegment struct {
	Class  string
	Height float64
}

var sectionSources = map[Section]string{
	SectionSearch: "Google Search Console", SectionTraffic: "Google Analytics", SectionAnalytics: "Uplumo Analytics",
	SectionRankings: "Rank tracking", SectionCompetitors: "Rank tracking", SectionAI: "AI visibility",
	SectionLocal: "Google Maps and Business Profile", SectionAudit: "Site audit", SectionBacklinks: "Backlinks",
}

var defaultTitles = map[WidgetType]string{
	WidgetSummary: "What happened",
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

// buildWidget turns one widget and the snapshot into a view. It returns a
// reason when the widget's source has no data.
func buildWidget(w Widget, snap Snapshot, theme Theme) widgetView {
	v := widgetView{ID: w.ID, Width: w.Width, Title: cmp.Or(w.Title, defaultTitles[w.Type])}
	section := widgetSources[w.Type]
	v.Source = sectionSources[section]
	if section != "" && !hasSection(snap, section) {
		v.Kind = "empty"
		v.Empty = cmp.Or(snap.Reasons[section], v.Source+" has no data for this report yet.")
		return v
	}
	o := w.Options
	changes := theme.ShowChanges
	switch w.Type {
	case WidgetHeading:
		v.Kind, v.Title = "heading", o.Text
	case WidgetText:
		v.Kind, v.Paragraphs = "text", paragraphs(o.Text)
	case WidgetSummary:
		v.Kind, v.Lines = "lines", firstN(Highlights(snap), 8)
		if len(v.Lines) == 0 {
			v.Kind, v.Empty = "empty", "Connect a data source to see what happened in this period."
		}
	case WidgetGSCKPIs:
		v.Kind, v.KPIs = "kpis", searchKPIs(snap.Search, o.Metrics, changes)
	case WidgetGSCTrend:
		v.Kind = "charts"
		for _, metric := range o.Metrics {
			impressions := metric == "impressions"
			s := searchSeries(snap.Search.Daily, impressions)
			if chart := lineChart(w.ID+"-"+metric, s.Values, s.Dates, metric); chart != "" {
				v.Charts = append(v.Charts, chart)
			}
		}
	case WidgetGSCQueries:
		v.setRows(searchRows(snap.Search.TopQueries, "Search", o, false), o)
	case WidgetGSCPages:
		v.setRows(searchRows(snap.Search.TopPages, "Page", o, true), o)
	case WidgetGSCCountries:
		v.setRows(searchRows(snap.Search.Countries, "Country", o, false), o)
	case WidgetGSCChosenPages:
		v.setRows(chosenSearchPages(snap.SearchPages, o, changes), o)
	case WidgetGSCOpportunities:
		v.Kind, v.Table = "table", opportunityTable(snap.Search.Opportunities, o.Limit)
		v.Note = "Searches where the site already shows on page one or two: moving up a few places brings the most new clicks."
	case WidgetGSCMovers:
		v.Kind, v.Table = "table", moverTable(snap.Search, o.Limit)
	case WidgetGA4KPIs:
		v.Kind, v.KPIs = "kpis", siteKPIs(snap.Site, o.Metrics, changes)
	case WidgetGA4SourcesTrend:
		v.Kind, v.Stack = "stack", channelStack(snap.Site)
	case WidgetGA4Channels:
		if o.View == "donut" {
			v.Kind, v.Donut = "donut", channelDonut(snap.Site)
		} else {
			v.setRows(channelRows(snap.Site), o)
		}
	case WidgetGA4Landing:
		v.setRows(landingRows(snap.Site, o), o)
	case WidgetGA4ChosenPages:
		v.setRows(chosenSitePages(snap.SitePages, o, changes), o)
	case WidgetGA4Audience:
		v.setRows(audienceRows(snap.Site), WidgetOptions{View: "table"})
		v.Split = audienceSplit(snap.Site)
	case WidgetAISummary:
		v.Kind, v.KPIs = "kpis", aiKPIs(snap.AI, changes)
		v.Note = fmt.Sprintf("Latest saved check on %s.", snap.AI.CheckedAt.Format("2 Jan 2006"))
	case WidgetAIRivals:
		v.setRows(aiRivals(snap.AI, o.Limit), o)
	case WidgetAIPrompts:
		v.Kind, v.Table = "table", aiPrompts(snap.AI, o)
	case WidgetAIEngines:
		v.Kind, v.Table = "table", aiEngines(snap.AI)
	case WidgetRankCompetitors:
		v.Kind, v.Table = "table", rankCompetitors(snap.Competitors, o)
		v.Note = rankNote(snap.Competitors)
	case WidgetRankKeywords:
		v.Kind, v.Table = "table", rankKeywords(snap.Rankings, o)
		v.Note = rankNote(snap.Rankings)
	case WidgetRankGroups:
		v.setRows(rankGroups(snap.Rankings), o)
	case WidgetRankMovers:
		v.Kind, v.Table = "table", rankMovers(snap.Rankings, o.Limit)
	case WidgetSiteAnalytics:
		v.Kind, v.Analytics = "analytics", snap.Analytics
	case WidgetLocal:
		v.Kind, v.Local = "local", snap.Local
	case WidgetAudit:
		v.Kind, v.Audit = "audit", snap.Audit
	case WidgetBacklinks:
		v.Kind, v.Backlinks = "backlinks", snap.Backlinks
	}
	if (v.Kind == "table" && (v.Table == nil || len(v.Table.Rows) == 0)) ||
		(v.Kind == "bars" && (v.Bars == nil || len(v.Bars.Rows) == 0)) ||
		(v.Kind == "kpis" && len(v.KPIs) == 0) || (v.Kind == "charts" && len(v.Charts) == 0) ||
		(v.Kind == "stack" && v.Stack == nil) || (v.Kind == "donut" && v.Donut == nil) {
		v.Kind, v.Empty = "empty", emptyText(w)
	}
	return v
}

func emptyText(w Widget) string {
	if (w.Type == WidgetGSCChosenPages || w.Type == WidgetGA4ChosenPages) && len(w.Options.Items) == 0 {
		return "Choose the pages this widget should show."
	}
	if len(w.Options.Items) > 0 {
		return "None of the chosen items has data in this period."
	}
	if w.Type == WidgetGSCMovers {
		return "No search rose or fell enough to compare, or the previous period had no data."
	}
	return "No rows for this period."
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

// setRows draws a ranked table as a table or as bars of its first number.
func (v *widgetView) setRows(t *tableView, o WidgetOptions) {
	v.Kind, v.Table = "table", t
	if o.View != "bars" || t == nil {
		return
	}
	col := slices.IndexFunc(t.Head, func(c colView) bool { return c.Num })
	if col < 0 {
		return
	}
	bars := &barsView{}
	peak := 0.0
	values := make([]float64, len(t.Rows))
	for i, row := range t.Rows {
		values[i] = parseCount(row.Cells[col].Text)
		peak = math.Max(peak, values[i])
	}
	for i, row := range t.Rows {
		width := 0.0
		if peak > 0 {
			width = values[i] / peak * 100
		}
		bars.Rows = append(bars.Rows, barView{Label: row.Cells[0].Text, Value: row.Cells[col].Text, Width: width})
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
			k.Visual = sparkline(searchSeries(s.Daily, m == "impressions").Values)
		}
		if changes && s.HasPrevious && s.Previous.Impressions >= minCompareBase {
			k.Badge, k.Was = searchChange(now, before, m), "was "+searchValue(before, m)
		}
		out = append(out, k)
	}
	return out
}

func searchRows(rows []Row, head string, o WidgetOptions, link bool) *tableView {
	t := &tableView{Head: []colView{{Label: head}}}
	for _, m := range o.Metrics {
		t.Head = append(t.Head, colView{Label: searchMetricLabels[m], Num: true})
	}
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

func chosenSearchPages(p *PageRows, o WidgetOptions, changes bool) *tableView {
	if p == nil || len(o.Items) == 0 {
		return nil
	}
	t := &tableView{Head: []colView{{Label: "Page"}}}
	for _, m := range o.Metrics {
		t.Head = append(t.Head, colView{Label: searchMetricLabels[m], Num: true})
	}
	for _, item := range uniquePages(o.Items) {
		now, found := findRow(p.Current, item)
		before, had := findRow(p.Previous, item)
		row := rowView{Cells: []cellView{keyCell(cmp.Or(now.Key, item), true)}}
		for _, m := range o.Metrics {
			if !found {
				row.Cells = append(row.Cells, cellView{Text: "—", Num: true})
				continue
			}
			cell := cellView{Text: searchValue(now, m), Num: true}
			if changes && had && before.Impressions >= minCompareBase {
				cell.Badge = searchChange(now, before, m)
			}
			row.Cells = append(row.Cells, cell)
		}
		if !found {
			row.Cells[0].Sub = "No Google impressions in this period"
		}
		t.Rows = append(t.Rows, row)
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
			k.Visual = sparkline(siteDailyVisits(t))
		}
		if changes {
			if k.Badge = siteChange(m, t.Totals[m], t.PrevTotals[m], prevVisits); k.Badge.Text != "" {
				k.Was = "was " + siteValue(m, t.PrevTotals[m])
			}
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

func channelRows(t *SiteTraffic) *tableView {
	total := deref(t.Totals["sessions"])
	out := &tableView{Head: []colView{{Label: "Channel"}, {Label: "Visits", Num: true}, {Label: "Share", Num: true}, {Label: "Bounce rate", Num: true}}}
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
	}
	return out
}

func landingRows(t *SiteTraffic, o WidgetOptions) *tableView {
	out := &tableView{Head: []colView{{Label: "Landing page"}}}
	for _, m := range o.Metrics {
		out.Head = append(out.Head, colView{Label: siteMetricLabels[m], Num: true})
	}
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
		if len(out.Rows) == o.Limit {
			break
		}
	}
	return out
}

func chosenSitePages(report *ga4.ExplorerReport, o WidgetOptions, changes bool) *tableView {
	if report == nil || len(o.Items) == 0 {
		return nil
	}
	out := &tableView{Head: []colView{{Label: "Page"}}}
	for _, m := range o.Metrics {
		out.Head = append(out.Head, colView{Label: siteMetricLabels[m], Num: true})
	}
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
		if idx < 0 {
			r.Cells[0].Sub = "No visits started on this page in this period"
		} else {
			r.Cells[0].Text = report.Rows[idx].Dimensions["landingPage"]
		}
		out.Rows = append(out.Rows, r)
	}
	return out
}

func audienceRows(t *SiteTraffic) *tableView {
	var total float64
	for _, row := range t.Audience {
		if v := rowText(row, "newVsReturning"); v == "new" || v == "returning" {
			total += deref(rowNumber(row, "activeUsers"))
		}
	}
	out := &tableView{Head: []colView{{Label: "Visitors"}, {Label: "People", Num: true}, {Label: "Share", Num: true}, {Label: "Engagement rate", Num: true}, {Label: "Key events", Num: true}}}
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
	}
	return out
}

// channelStack draws visits per day stacked by channel: the four biggest
// channels and Other, so a spike shows where it came from.
func channelStack(t *SiteTraffic) *stackView {
	totals := map[string]float64{}
	for _, row := range t.ChannelTrend {
		totals[rowText(row, "sessionDefaultChannelGroup")] += deref(rowNumber(row, "sessions"))
	}
	names := make([]string, 0, len(totals))
	for name, v := range totals {
		if v > 0 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(totals[b], totals[a]), strings.Compare(a, b)) })
	top := firstN(names, 4)
	legend := slices.Clone(top)
	if len(names) > len(top) {
		legend = append(legend, "Other")
	}
	byDay := map[string][]float64{}
	for _, row := range t.ChannelTrend {
		date := rowText(row, "date")
		if byDay[date] == nil {
			byDay[date] = make([]float64, len(legend))
		}
		i := slices.Index(top, rowText(row, "sessionDefaultChannelGroup"))
		if i < 0 {
			i = len(legend) - 1
		}
		byDay[date][i] += deref(rowNumber(row, "sessions"))
	}
	out := &stackView{Legend: legend}
	peak := 0.0
	var days []string
	start, end := t.Range.Current.StartDate, t.Range.Current.EndDate
	for d, err := parseDay(start); err == nil && d.Format(day) <= end; d = d.AddDate(0, 0, 1) {
		days = append(days, d.Format("20060102"))
	}
	for _, date := range days {
		sum := 0.0
		for _, v := range byDay[date] {
			sum += v
		}
		peak = math.Max(peak, sum)
	}
	if peak == 0 {
		return nil
	}
	peak = 4 * niceStep(peak/4)
	out.Peak = Number(peak)
	for _, date := range days {
		values := byDay[date]
		label := date[6:8] + "/" + date[4:6]
		parts := []string{}
		sd := stackDay{Label: label}
		sum := 0.0
		for i, name := range legend {
			v := 0.0
			if values != nil {
				v = values[i]
			}
			sum += v
			if v > 0 {
				parts = append(parts, fmt.Sprintf("%s %s", name, Number(v)))
				sd.Segments = append(sd.Segments, stackSegment{Class: fmt.Sprintf("c%d", i), Height: v / peak * 100})
			}
		}
		if d, err := parseDay(date[:4] + "-" + date[4:6] + "-" + date[6:]); err == nil {
			sd.Label = d.Format("2 Jan")
		}
		sd.Title = fmt.Sprintf("%s: %s visits", sd.Label, Number(sum))
		if len(parts) > 0 {
			sd.Title += " (" + strings.Join(parts, ", ") + ")"
		}
		out.Days = append(out.Days, sd)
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
	return "Saved Google results · " + strings.Join(parts, " · ") + ". Monthly searches are keyword estimates."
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
				seen[c.Domain]++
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
				if row.Position == nil || rank < *row.Position {
					cell.Sub = "ahead of you"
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

func rankMovers(r *Rankings, limit int) *tableView {
	rows := slices.Clone(r.Rows)
	rows = slices.DeleteFunc(rows, func(row RankRow) bool { return rankMove(row).Text == "" || rankMove(row).Tone == "flat" })
	slices.SortStableFunc(rows, func(a, b RankRow) int { return abs(b.Change()) - abs(a.Change()) })
	out := &tableView{Head: []colView{{Label: "Keyword"}, {Label: "Position", Num: true}, {Label: "Change", Num: true}}}
	for _, row := range firstN(rows, limit) {
		out.Rows = append(out.Rows, rowView{Cells: []cellView{{Text: row.Keyword}, {Text: positionText(row.Position), Num: true}, {Badge: rankMove(row), Num: true}}})
	}
	return out
}
