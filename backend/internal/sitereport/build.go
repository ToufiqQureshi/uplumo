package sitereport

import (
	"cmp"
	"fmt"
	"slices"
)

// buildWidget turns one widget and the snapshot into a view. It returns a
// reason when the widget's source has no data.
func buildWidget(w Widget, snap Snapshot, theme Theme) widgetView {
	v := widgetView{ID: w.ID, Width: w.Width, Title: cmp.Or(w.Title, defaultTitles[w.Type]), Comment: paragraphs(w.Options.Note)}
	section := widgetSources[w.Type]
	v.Source = sectionSources[section]
	if section != "" && !hasSection(snap, section) {
		v.Kind = "empty"
		v.Empty = cmp.Or(snap.Reasons[section], v.Source+" has no data for this report yet.")
		return v
	}
	o := w.Options
	edit := chartContent{editor: snap.content, page: snap.contentPage, widget: w.ID}
	v.content = edit
	// Notes dated in the report period, for the daily charts.
	notes := notesBetween(snap.Notes, snap.Period.Start, snap.Period.End)
	// A source whose earlier window is only partly covered is shown
	// without any comparison: tables, charts and cards alike.
	changes := theme.ShowChanges && snap.compared(section)
	switch w.Type {
	case WidgetHeading:
		v.Kind, v.Title = "heading", o.Text
	case WidgetText:
		v.Kind, v.Paragraphs = "text", paragraphs(o.Text)
	case WidgetGoals:
		v.Kind, v.Goals = "goals", goalRows(o.Goals, snap, edit)
		switch {
		case len(o.Goals) == 0:
			v.Kind, v.Empty = "empty", "Add a goal: pick a number and its target."
		case !slices.ContainsFunc(v.Goals, func(g goalRow) bool { return g.Missing == "" }):
			v.Kind, v.Empty = "empty", goalsEmpty(v.Goals)
		}
	case WidgetSummary, WidgetWins:
		if o.Edited {
			// The author's own words; with every line removed, the block
			// is left out.
			v.Kind, v.Groups = "lines", editedLineGroups(o.Lines)
			if len(v.Groups) == 0 {
				v.Kind = "hidden"
			}
			break
		}
		v.Kind, v.Groups = "lines", autoLines(w.Type, snap)
		switch {
		case len(v.Groups) > 0:
		case w.Type == WidgetSummary:
			v.Kind, v.Empty = "empty", "Connect a data source to see what happened in this period."
		default:
			// Wins come from the numbers only; with none, the block is left out.
			v.Kind = "hidden"
		}
	case WidgetGSCKPIs:
		v.Kind, v.KPIs = "kpis", searchKPIs(snap.Search, o.Metrics, changes)
	case WidgetGSCTrend:
		v.Kind = "charts"
		v.Charts, v.Legend = searchTrendCharts(w.ID, snap.Search, snap.Period, o.Metrics, changes, notes, edit)
	case WidgetGSCQueries:
		v.setRows(searchRows(snap.Search.TopQueries, "Search", o, false, snap.Period, changes && snap.Search.HasPrevious), o)
	case WidgetGSCPages:
		v.setRows(searchRows(snap.Search.TopPages, "Page", o, true, snap.Period, changes && snap.Search.HasPrevious), o)
	case WidgetGSCCountries:
		t := searchRows(snap.Search.Countries, "Country", o, false, snap.Period, changes && snap.Search.HasPrevious)
		for i := range t.Rows {
			t.Rows[i].Cells[0].Text = countryName(t.Rows[i].Cells[0].Text)
		}
		v.setRows(t, o)
	case WidgetGSCChosenPages:
		v.setRows(chosenSearchPages(snap.SearchPages, o, snap.Period, changes), o)
	case WidgetGSCOpportunities:
		v.Kind, v.Table = "table", opportunityTable(snap.Search.Opportunities, o.Limit)
		v.Note = "Searches where the site already shows on page one or two."
	case WidgetGSCMovers:
		v.Kind, v.Table = "table", moverTable(snap.Search, o.Limit)
	case WidgetGA4KPIs:
		v.Kind, v.KPIs = "kpis", siteKPIs(snap.Site, o.Metrics, changes)
	case WidgetGA4SourcesTrend:
		v.Kind, v.Stack = "stack", channelStack(snap.Site, snap.Period, changes, notes, edit)
	case WidgetGA4Channels:
		if o.View == "donut" {
			v.Kind, v.Donut = "donut", channelDonut(snap.Site, changes, edit)
		} else {
			v.setRows(channelRows(snap.Site, snap.Period, changes), o)
		}
	case WidgetGA4Landing:
		v.setRows(landingRows(snap.Site, o, snap.Period, changes), o)
	case WidgetGA4ChosenPages:
		v.setRows(chosenSitePages(snap.SitePages, o, snap.Period, changes), o)
	case WidgetGA4Audience:
		v.setRows(audienceRows(snap.Site, snap.Period, changes), WidgetOptions{View: "table"})
		v.Split = audienceSplit(snap.Site, changes, edit)
	case WidgetAISummary:
		v.Kind, v.KPIs = "kpis", aiKPIs(snap.AI, changes)
		v.Note = fmt.Sprintf("Latest saved check on %s.", snap.AI.CheckedAt.Format("2 Jan 2006"))
		if p := snap.AI.Previous; changes && p != nil {
			v.Note += fmt.Sprintf(" Change compares with the previous check%s, not with the report's comparison period.", onDate(p.CheckedAt))
		}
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
		v.Note = rankNote(snap.Rankings)
	case WidgetSiteAnalytics:
		a := *analyticsFor(snap.Analytics, changes)
		v.Kind, v.Analytics = "analytics", &a
		series := trafficSeries(analyticsSeries(&a))
		edit.series("pageviews", "Pageviews", series.Values, series.Dates)
		v.AnalyticsChart = notedLineChart(w.ID+"-pageviews", series.Values, series.Dates, "pageviews", notes)
		v.AnalyticsBars = analyticsBars(a.Channels, edit)
	case WidgetLocal:
		v.Kind, v.Local = "local", snap.Local
	case WidgetAudit:
		v.Kind, v.Audit = "audit", auditFor(snap.Audit, changes, edit)
	case WidgetBacklinks:
		v.Kind, v.Backlinks = "backlinks", backlinksFor(snap.Backlinks, changes)
	}
	if (v.Kind == "table" && (v.Table == nil || len(v.Table.Rows) == 0)) ||
		(v.Kind == "bars" && (v.Bars == nil || len(v.Bars.Rows) == 0)) ||
		(v.Kind == "kpis" && len(v.KPIs) == 0) || (v.Kind == "charts" && len(v.Charts) == 0) ||
		(v.Kind == "stack" && v.Stack == nil) || (v.Kind == "donut" && v.Donut == nil) {
		v.Kind, v.Empty = "empty", emptyText(w)
		return v
	}
	if v.Kind == "kpis" {
		v.Block = newKPIBlock(v.KPIs, snap.Period, false)
	}
	if w.Type == WidgetGSCTrend || w.Type == WidgetGA4SourcesTrend || (w.Type == WidgetSiteAnalytics && len(snap.Analytics.Series) > 1) {
		v.ChartNotes = notes
	}
	if s := snap.Search; s != nil && s.CompareUnavailable && changes && section == SectionSearch {
		v.Note = joinNotes(v.Note, "Search Console keeps 16 months of data, so "+snap.Period.baseText()+" is not available to compare with.")
	}
	return v
}

func joinNotes(a, b string) string {
	if a == "" {
		return b
	}
	return a + " " + b
}

func emptyText(w Widget) string {
	if (w.Type == WidgetGSCChosenPages || w.Type == WidgetGA4ChosenPages) && len(w.Options.Items) == 0 {
		return "Choose the pages this widget should show."
	}
	if len(w.Options.Items) > 0 {
		return "None of the chosen items has data in this period."
	}
	switch w.Type {
	case WidgetGSCMovers:
		return "No search rose or fell enough to compare, or the previous period had no data."
	case WidgetGSCTrend:
		return "Google Search sent no clicks or impressions on any day of this period."
	case WidgetGA4SourcesTrend:
		return "Google Analytics recorded no visits on any day of this period."
	}
	return "No rows for this period."
}

// The evidence blocks show comparison values when they carry them, so with
// change badges off the earlier window is taken away before drawing.
func analyticsFor(a *AnalyticsSnapshot, changes bool) *AnalyticsSnapshot {
	if changes {
		return a
	}
	c := *a
	c.PreviousVisitors, c.PreviousPageviews, c.PreviousLeadVisitors = 0, 0, 0
	return &c
}

func auditFor(a *Audit, changes bool, edit chartContent) *Audit {
	if changes && edit.editor == nil {
		return a
	}
	c := *a
	if !changes {
		c.Previous = nil
	}
	if c.Lighthouse != nil && edit.editor != nil {
		v := *c.Lighthouse
		for _, score := range []struct {
			label string
			value **int
		}{
			{"Performance", &v.Performance}, {"Accessibility", &v.Accessibility},
			{"Best practices", &v.BestPractices}, {"SEO", &v.SEO},
		} {
			if *score.value != nil {
				n := edit.editor.numberUpTo(edit.page, edit.widget, "audit/"+score.label, score.label+" score", float64(**score.value), 100)
				*score.value = new(int(n + 0.5))
			}
		}
		c.Lighthouse = &v
	}
	return &c
}

func backlinksFor(b *Backlinks, changes bool) *Backlinks {
	if changes {
		return b
	}
	c := *b
	c.Previous = nil
	return &c
}

// autoLines are the lines a summary or wins widget writes from the numbers.
func autoLines(t WidgetType, snap Snapshot) []lineGroup {
	if t == WidgetWins {
		return winGroups(snap)
	}
	set := Insights(snap)
	if snap.WinsShown {
		set.Improved = nil // the wins block lists them
	}
	return set.groups()
}

func editedLineGroups(groups []EditedGroup) []lineGroup {
	var out []lineGroup
	for _, g := range groups {
		lg := lineGroup{Title: g.Title}
		for _, l := range g.Lines {
			lg.Lines = append(lg.Lines, Highlight{Tone: l.Tone, Title: l.Title, Detail: l.Detail})
		}
		out = append(out, lg)
	}
	return out
}
