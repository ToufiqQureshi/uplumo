package sitereport

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// A layout is the report the user builds: pages, each holding widgets, and
// a theme. The same layout can be saved and reused for every client.
const (
	maxLayoutPages      = 12
	maxLayoutWidgets    = 60
	maxPageTitleChars   = 60
	maxWidgetTitleChars = 80
	maxWidgetTextChars  = 4_000
	maxWidgetItems      = 20
	maxWidgetItemChars  = 300
	maxWidgetLimit      = 50
	defaultWidgetLimit  = 10
	maxWidgetNoteChars  = 2_000
	maxPageIntroChars   = 400
	maxEditedGroups     = 12
	maxEditedLines      = 30
	maxEditedTitleChars = 300
	maxEditedTextChars  = 600
	maxChartNotes       = 20
	maxChartNoteChars   = 120
	maxGoals            = 8
	maxGoalTarget       = 1e12
)

// WidgetType names one kind of block a page can hold.
type WidgetType string

// Every widget a report can hold. The prefix names its data source.
const (
	WidgetHeading WidgetType = "heading"
	WidgetText    WidgetType = "text"
	WidgetSummary WidgetType = "summary"
	// WidgetWins lists what improved, from the numbers; empty, it is left out.
	WidgetWins WidgetType = "wins"
	// WidgetGoals shows progress towards targets the author sets.
	WidgetGoals WidgetType = "goals"

	WidgetGSCKPIs          WidgetType = "gsc_kpis"
	WidgetGSCTrend         WidgetType = "gsc_trend"
	WidgetGSCQueries       WidgetType = "gsc_queries"
	WidgetGSCPages         WidgetType = "gsc_pages"
	WidgetGSCChosenPages   WidgetType = "gsc_chosen_pages"
	WidgetGSCOpportunities WidgetType = "gsc_opportunities"
	WidgetGSCMovers        WidgetType = "gsc_movers"
	WidgetGSCCountries     WidgetType = "gsc_countries"

	WidgetGA4KPIs         WidgetType = "ga4_kpis"
	WidgetGA4SourcesTrend WidgetType = "ga4_sources_trend"
	WidgetGA4Channels     WidgetType = "ga4_channels"
	WidgetGA4Landing      WidgetType = "ga4_landing_pages"
	WidgetGA4ChosenPages  WidgetType = "ga4_chosen_pages"
	WidgetGA4Audience     WidgetType = "ga4_audience"

	WidgetAISummary WidgetType = "ai_summary"
	WidgetAIRivals  WidgetType = "ai_rivals"
	WidgetAIPrompts WidgetType = "ai_prompts"
	WidgetAIEngines WidgetType = "ai_engines"

	WidgetRankCompetitors WidgetType = "rank_competitors"
	WidgetRankKeywords    WidgetType = "rank_keywords"
	WidgetRankGroups      WidgetType = "rank_groups"
	WidgetRankMovers      WidgetType = "rank_movers"

	WidgetSiteAnalytics WidgetType = "site_analytics"
	WidgetLocal         WidgetType = "local"
	WidgetAudit         WidgetType = "audit"
	WidgetBacklinks     WidgetType = "backlinks"
)

// widgetSources maps each widget to the stored or Google data it reads.
// Content widgets read nothing.
var widgetSources = map[WidgetType]Section{
	WidgetHeading: "", WidgetText: "", WidgetSummary: "", WidgetWins: "", WidgetGoals: "",

	WidgetGSCKPIs: SectionSearch, WidgetGSCTrend: SectionSearch, WidgetGSCQueries: SectionSearch,
	WidgetGSCPages: SectionSearch, WidgetGSCChosenPages: SectionSearch, WidgetGSCOpportunities: SectionSearch,
	WidgetGSCMovers: SectionSearch, WidgetGSCCountries: SectionSearch,

	WidgetGA4KPIs: SectionTraffic, WidgetGA4SourcesTrend: SectionTraffic, WidgetGA4Channels: SectionTraffic,
	WidgetGA4Landing: SectionTraffic, WidgetGA4ChosenPages: SectionTraffic, WidgetGA4Audience: SectionTraffic,

	WidgetAISummary: SectionAI, WidgetAIRivals: SectionAI, WidgetAIPrompts: SectionAI, WidgetAIEngines: SectionAI,

	WidgetRankCompetitors: SectionCompetitors, WidgetRankKeywords: SectionRankings,
	WidgetRankGroups: SectionRankings, WidgetRankMovers: SectionRankings,

	WidgetSiteAnalytics: SectionAnalytics, WidgetLocal: SectionLocal, WidgetAudit: SectionAudit, WidgetBacklinks: SectionBacklinks,
}

// Metrics each widget lets the user switch on or off. Empty means the
// widget has no metric choice.
var widgetMetrics = map[WidgetType][]string{
	WidgetGSCKPIs:        {"clicks", "impressions", "ctr", "position"},
	WidgetGSCTrend:       {"clicks", "impressions"},
	WidgetGSCQueries:     {"clicks", "impressions", "ctr", "position"},
	WidgetGSCPages:       {"clicks", "impressions", "ctr", "position"},
	WidgetGSCChosenPages: {"clicks", "impressions", "ctr", "position"},
	WidgetGA4KPIs:        {"totalUsers", "newUsers", "sessions", "bounceRate", "averageSessionDuration", "keyEvents", "screenPageViews"},
	WidgetGA4Landing:     {"sessions", "bounceRate", "averageSessionDuration", "keyEvents"},
	WidgetGA4ChosenPages: {"sessions", "totalUsers", "bounceRate", "averageSessionDuration", "keyEvents"},
}

// Views a widget can be drawn as. The first is the default.
var widgetViews = map[WidgetType][]string{
	WidgetGSCQueries:     {"table", "bars"},
	WidgetGSCPages:       {"table", "bars"},
	WidgetGSCChosenPages: {"table", "bars"},
	WidgetGSCCountries:   {"table", "bars"},
	WidgetGA4Channels:    {"donut", "bars", "table"},
	WidgetGA4Landing:     {"table", "bars"},
	WidgetGA4ChosenPages: {"table", "bars"},
	WidgetAIRivals:       {"bars", "table"},
	WidgetRankGroups:     {"bars", "table"},
}

// Theme is how the client report looks.
type Theme struct {
	Accent      string `json:"accent"`
	Font        string `json:"font"`
	Cover       string `json:"cover"`
	ShowChanges bool   `json:"showChanges"`
}

// Fonts a report can use. They are system stacks so the document still
// loads nothing.
var themeFonts = map[string]string{
	"sans":   `Inter, "Segoe UI", system-ui, -apple-system, Arial, sans-serif`,
	"serif":  `Georgia, "Times New Roman", serif`,
	"mono":   `"SF Mono", Menlo, Consolas, monospace`,
	"system": `system-ui, -apple-system, "Segoe UI", Roboto, Arial, sans-serif`,
}

var themeCovers = []string{"simple", "color"}

// Layout is the whole report design.
type Layout struct {
	Theme Theme        `json:"theme"`
	Pages []LayoutPage `json:"pages"`
	// Notes are dated notes drawn on every daily chart, such as "site
	// moved to the new design".
	Notes []ChartNote `json:"notes,omitempty"`
}

// ChartNote is one dated note on the report's daily charts.
type ChartNote struct {
	Date string `json:"date"`
	Text string `json:"text"`
}

// LayoutPage is one tab of the report.
type LayoutPage struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Widgets []Widget `json:"widgets"`
	// Intro replaces the sentence the report writes under the page title:
	// nil keeps that sentence, empty hides it.
	Intro *string `json:"intro,omitempty"`
}

// Widget is one block on a page.
type Widget struct {
	ID      string        `json:"id"`
	Type    WidgetType    `json:"type"`
	Title   string        `json:"title,omitempty"`
	Width   string        `json:"width,omitempty"`
	Options WidgetOptions `json:"options"`
}

// WidgetOptions are the choices a widget offers. Each widget reads only the
// fields that apply to it.
type WidgetOptions struct {
	Metrics []string `json:"metrics,omitempty"`
	// Items are the pages, keywords, competitor domains or prompts the user
	// picked, depending on the widget.
	Items []string `json:"items,omitempty"`
	Limit int      `json:"limit,omitempty"`
	View  string   `json:"view,omitempty"`
	Text  string   `json:"text,omitempty"`
	// Note is the author's comment, shown to the client under the widget.
	Note string `json:"note,omitempty"`
	// Edited replaces the lines a summary or wins widget writes from the
	// numbers with Lines, the author's own wording; no lines hide it.
	Edited bool          `json:"edited,omitempty"`
	Lines  []EditedGroup `json:"lines,omitempty"`
	// Goals are the targets a goals widget tracks.
	Goals []Goal `json:"goals,omitempty"`
}

// Goal is a target for one headline number in the report period, such as
// 1,200 clicks from Google.
type Goal struct {
	Metric string  `json:"metric"`
	Target float64 `json:"target"`
}

// goalMetrics are the numbers a goal can track, with the source each reads.
var goalMetrics = map[string]struct {
	Label   string
	Section Section
}{
	"clicks":      {"Clicks from Google", SectionSearch},
	"impressions": {"Impressions in Google", SectionSearch},
	"visitors":    {"Website visitors", SectionTraffic},
	"sessions":    {"Visits", SectionTraffic},
	"keyEvents":   {"Key events", SectionTraffic},
	"leads":       {"Visitors who took a lead action", SectionAnalytics},
	"top10":       {"Keywords in the top 10", SectionRankings},
}

// EditedGroup is a heading of a summary or wins widget and its lines.
type EditedGroup struct {
	Title string       `json:"title"`
	Lines []EditedLine `json:"lines"`
}

// EditedLine is one line the author wrote or kept. Tone is "up", "down",
// "flat" or "warn".
type EditedLine struct {
	Tone   string `json:"tone"`
	Title  string `json:"title"`
	Detail string `json:"detail,omitempty"`
}

var lineTones = []string{"up", "down", "flat", "warn"}

var layoutID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

// normalizeLayout checks a layout and fills defaults. Every limit protects
// the report size and the number of free Google reads one preview makes.
func normalizeLayout(l Layout) (Layout, error) {
	theme, err := normalizeTheme(l.Theme)
	if err != nil {
		return Layout{}, err
	}
	l.Theme = theme
	if len(l.Pages) == 0 {
		return Layout{}, invalid("Add at least one page.")
	}
	if len(l.Pages) > maxLayoutPages {
		return Layout{}, invalid(fmt.Sprintf("A report can have up to %d pages.", maxLayoutPages))
	}
	notes, err := normalizeNotes(l.Notes)
	if err != nil {
		return Layout{}, err
	}
	l.Notes = notes
	ids := map[string]bool{}
	widgets := 0
	for i := range l.Pages {
		page := &l.Pages[i]
		if !layoutID.MatchString(page.ID) || ids[page.ID] {
			return Layout{}, invalid("Each page needs its own id.")
		}
		ids[page.ID] = true
		page.Title = strings.TrimSpace(page.Title)
		if page.Intro != nil {
			intro := strings.TrimSpace(*page.Intro)
			if utf8.RuneCountInString(intro) > maxPageIntroChars {
				return Layout{}, invalid(fmt.Sprintf("A page introduction can have up to %d characters.", maxPageIntroChars))
			}
			page.Intro = &intro
		}
		if page.Title == "" || utf8.RuneCountInString(page.Title) > maxPageTitleChars {
			return Layout{}, invalid(fmt.Sprintf("Page names need 1 to %d characters.", maxPageTitleChars))
		}
		widgets += len(page.Widgets)
		if widgets > maxLayoutWidgets {
			return Layout{}, invalid(fmt.Sprintf("A report can hold up to %d widgets.", maxLayoutWidgets))
		}
		for j := range page.Widgets {
			w := &page.Widgets[j]
			if !layoutID.MatchString(w.ID) || ids[w.ID] {
				return Layout{}, invalid("Each widget needs its own id.")
			}
			ids[w.ID] = true
			if err := normalizeWidget(w); err != nil {
				return Layout{}, err
			}
		}
	}
	return l, nil
}

func normalizeTheme(t Theme) (Theme, error) {
	t.Accent = strings.TrimSpace(t.Accent)
	if t.Accent != "" && !hexColor.MatchString(t.Accent) {
		return Theme{}, invalid("The brand colour must be a hex colour such as #5b3df5.")
	}
	if t.Font == "" {
		t.Font = "sans"
	}
	if _, ok := themeFonts[t.Font]; !ok {
		return Theme{}, invalid("Choose a font from the list.")
	}
	if t.Cover == "" {
		t.Cover = "simple"
	}
	if !slices.Contains(themeCovers, t.Cover) {
		return Theme{}, invalid("Choose a cover style from the list.")
	}
	return t, nil
}

func normalizeWidget(w *Widget) error {
	if _, ok := widgetSources[w.Type]; !ok {
		return invalid("Unknown widget type.")
	}
	w.Title = strings.TrimSpace(w.Title)
	if utf8.RuneCountInString(w.Title) > maxWidgetTitleChars {
		return invalid(fmt.Sprintf("Widget titles can have up to %d characters.", maxWidgetTitleChars))
	}
	switch w.Width {
	case "":
		w.Width = "full"
	case "full", "half":
	default:
		return invalid("Widget width must be full or half.")
	}
	o := &w.Options
	if allowed := widgetMetrics[w.Type]; len(allowed) > 0 {
		if len(o.Metrics) == 0 {
			o.Metrics = slices.Clone(allowed)
		}
		seen := map[string]bool{}
		for _, m := range o.Metrics {
			if !slices.Contains(allowed, m) || seen[m] {
				return invalid("Choose metrics from the widget's list.")
			}
			seen[m] = true
		}
	} else {
		o.Metrics = nil
	}
	if views := widgetViews[w.Type]; len(views) > 0 {
		if o.View == "" {
			o.View = views[0]
		}
		if !slices.Contains(views, o.View) {
			return invalid("Choose a view from the widget's list.")
		}
	} else {
		o.View = ""
	}
	if o.Limit == 0 {
		o.Limit = defaultWidgetLimit
	}
	if o.Limit < 1 || o.Limit > maxWidgetLimit {
		return invalid(fmt.Sprintf("Show 1 to %d rows.", maxWidgetLimit))
	}
	if len(o.Items) > maxWidgetItems {
		return invalid(fmt.Sprintf("Pick up to %d items.", maxWidgetItems))
	}
	items := make([]string, 0, len(o.Items))
	for _, item := range o.Items {
		item = strings.TrimSpace(item)
		if item == "" || slices.Contains(items, item) {
			continue
		}
		if utf8.RuneCountInString(item) > maxWidgetItemChars {
			return invalid(fmt.Sprintf("Each item can have up to %d characters.", maxWidgetItemChars))
		}
		items = append(items, item)
	}
	o.Items = items
	o.Text = strings.TrimSpace(o.Text)
	if utf8.RuneCountInString(o.Text) > maxWidgetTextChars {
		return invalid(fmt.Sprintf("Text can have up to %d characters.", maxWidgetTextChars))
	}
	if (w.Type == WidgetHeading || w.Type == WidgetText) && o.Text == "" {
		return invalid("Text and heading widgets need some text.")
	}
	o.Note = strings.TrimSpace(o.Note)
	if utf8.RuneCountInString(o.Note) > maxWidgetNoteChars {
		return invalid(fmt.Sprintf("A comment can have up to %d characters.", maxWidgetNoteChars))
	}
	if w.Type != WidgetSummary && w.Type != WidgetWins {
		o.Edited = false
	}
	if !o.Edited {
		o.Lines = nil
	}
	lines, err := normalizeEditedGroups(o.Lines)
	if err != nil {
		return err
	}
	o.Lines = lines
	if w.Type != WidgetGoals {
		o.Goals = nil
		return nil
	}
	return normalizeGoals(o)
}

// layoutSections lists the data sources a layout reads, in render order.
func layoutSections(l Layout) []Section {
	var out []Section
	for _, page := range l.Pages {
		for _, w := range page.Widgets {
			if s := widgetSources[w.Type]; s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
			for _, g := range w.Options.Goals {
				if s := goalMetrics[g.Metric].Section; !slices.Contains(out, s) {
					out = append(out, s)
				}
			}
			if w.Type == WidgetSummary || w.Type == WidgetWins {
				for _, s := range insightSections {
					if !slices.Contains(out, s) {
						out = append(out, s)
					}
				}
			}
		}
	}
	slices.SortFunc(out, func(a, b Section) int { return order(a) - order(b) })
	return out
}

func layoutHas(l Layout, types ...WidgetType) bool {
	for _, page := range l.Pages {
		for _, w := range page.Widgets {
			if slices.Contains(types, w.Type) {
				return true
			}
		}
	}
	return false
}

// insightSections are the sources the summary and the wins read: every
// stored or free one that can say something improved or declined.
var insightSections = []Section{SectionSearch, SectionTraffic, SectionAnalytics, SectionRankings, SectionAI, SectionAudit, SectionBacklinks}

// normalizeEditedGroups trims the author's lines, drops empty lines and
// headings left without lines, and checks the limits.
func normalizeEditedGroups(groups []EditedGroup) ([]EditedGroup, error) {
	if len(groups) > maxEditedGroups {
		return nil, invalid(fmt.Sprintf("Use up to %d headings.", maxEditedGroups))
	}
	var out []EditedGroup
	for _, g := range groups {
		g.Title = strings.TrimSpace(g.Title)
		if utf8.RuneCountInString(g.Title) > maxWidgetTitleChars {
			return nil, invalid(fmt.Sprintf("Headings can have up to %d characters.", maxWidgetTitleChars))
		}
		if len(g.Lines) > maxEditedLines {
			return nil, invalid(fmt.Sprintf("Use up to %d lines under one heading.", maxEditedLines))
		}
		var lines []EditedLine
		for _, l := range g.Lines {
			l.Title, l.Detail = strings.TrimSpace(l.Title), strings.TrimSpace(l.Detail)
			if l.Title == "" && l.Detail == "" {
				continue
			}
			if utf8.RuneCountInString(l.Title) > maxEditedTitleChars || utf8.RuneCountInString(l.Detail) > maxEditedTextChars {
				return nil, invalid(fmt.Sprintf("A line can have up to %d characters and its detail up to %d.", maxEditedTitleChars, maxEditedTextChars))
			}
			if l.Tone == "" {
				l.Tone = "flat"
			}
			if !slices.Contains(lineTones, l.Tone) {
				return nil, invalid("Choose up, down, neutral or warning for each line.")
			}
			lines = append(lines, l)
		}
		if len(lines) > 0 {
			g.Lines = lines
			out = append(out, g)
		}
	}
	return out, nil
}

// normalizeNotes trims the chart notes, checks their dates and limits, and
// sorts them by date so every chart numbers them the same way.
func normalizeNotes(notes []ChartNote) ([]ChartNote, error) {
	if len(notes) > maxChartNotes {
		return nil, invalid(fmt.Sprintf("Add up to %d chart notes.", maxChartNotes))
	}
	out := make([]ChartNote, 0, len(notes))
	for _, n := range notes {
		n.Text = strings.TrimSpace(n.Text)
		if n.Text == "" {
			continue
		}
		if d, err := time.Parse(day, n.Date); err != nil || d.Format(day) != n.Date {
			return nil, invalid("Give every chart note a date.")
		}
		if utf8.RuneCountInString(n.Text) > maxChartNoteChars {
			return nil, invalid(fmt.Sprintf("A chart note can have up to %d characters.", maxChartNoteChars))
		}
		out = append(out, n)
	}
	slices.SortStableFunc(out, func(a, b ChartNote) int { return strings.Compare(a.Date, b.Date) })
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// normalizeGoals checks a goals widget: up to maxGoals targets, each a known
// metric once, with a positive target. A new widget starts with none.
func normalizeGoals(o *WidgetOptions) error {
	if len(o.Goals) > maxGoals {
		return invalid(fmt.Sprintf("A goals widget can track up to %d goals.", maxGoals))
	}
	seen := map[string]bool{}
	for _, g := range o.Goals {
		if _, ok := goalMetrics[g.Metric]; !ok || seen[g.Metric] {
			return invalid("Choose each goal's number from the list, once.")
		}
		seen[g.Metric] = true
		if math.IsNaN(g.Target) || g.Target <= 0 || g.Target > maxGoalTarget {
			return invalid("Each goal needs a target above 0.")
		}
	}
	return nil
}
