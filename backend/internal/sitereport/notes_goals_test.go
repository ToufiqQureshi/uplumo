package sitereport

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/analytics"
)

func TestChartNotesAreCheckedAndSortedByDate(t *testing.T) {
	page := []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("w", WidgetGSCTrend, WidgetOptions{})}}}
	got := mustLayout(t, Layout{Pages: page, Notes: []ChartNote{
		{Date: "2026-10-20", Text: "  New menu pages  "}, {Date: "2026-10-09", Text: "Site moved"}, {Date: "2026-10-12", Text: "  "},
	}}).Notes
	want := []ChartNote{{Date: "2026-10-09", Text: "Site moved"}, {Date: "2026-10-20", Text: "New menu pages"}}
	if !slices.Equal(got, want) {
		t.Errorf("notes = %+v, want %+v", got, want)
	}
	many := make([]ChartNote, maxChartNotes+1)
	for i := range many {
		many[i] = ChartNote{Date: "2026-10-09", Text: "x"}
	}
	for name, notes := range map[string][]ChartNote{
		"no date":    {{Text: "x"}},
		"bad date":   {{Date: "2026-13-40", Text: "x"}},
		"loose date": {{Date: "2026-1-9", Text: "x"}},
		"long text":  {{Date: "2026-10-09", Text: strings.Repeat("é", maxChartNoteChars+1)}},
		"too many":   many,
	} {
		if _, err := normalizeLayout(Layout{Pages: page, Notes: notes}); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func notedLayout(t *testing.T, widgets ...Widget) Layout {
	t.Helper()
	return mustLayout(t, Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: widgets}},
		Notes: []ChartNote{{Date: "2026-09-01", Text: "Before the report"}, {Date: "2026-10-20", Text: "Diwali offer <b>live</b>"}}})
}

func TestChartNotesArePinnedOnEveryDailyChart(t *testing.T) {
	snap := fullSnapshot()
	snap.Analytics = &AnalyticsSnapshot{Visitors: 40, Pageviews: 90, Series: []analytics.DayCount{
		{Date: "2026-10-19", Visitors: 4, Pageviews: 8}, {Date: "2026-10-20", Visitors: 9, Pageviews: 20}, {Date: "2026-10-21", Visitors: 5, Pageviews: 9},
	}}
	html, _, err := Render("T", notedLayout(t, widget("trend", WidgetGSCTrend, WidgetOptions{}), widget("stack", WidgetGA4SourcesTrend, WidgetOptions{}),
		widget("own", WidgetSiteAnalytics, WidgetOptions{})), snap)
	if err != nil {
		t.Fatal(err)
	}
	// Notes are numbered by date across the report: the September note is 1
	// even though no chart shows it.
	if got := strings.Count(html, `<g class="note-mark">`); got != 3 {
		t.Errorf("note marks on line charts = %d, want 3 (clicks, impressions, Uplumo Analytics)", got)
	}
	if !strings.Contains(html, `<i class="pin" aria-hidden="true">2</i>`) {
		t.Error("the stacked visits chart pins note 2 on its day")
	}
	if got := strings.Count(html, `<ol class="cnotes"`); got != 3 {
		t.Errorf("each chart lists its notes once: %d lists", got)
	}
	if strings.Contains(html, "Before the report") {
		t.Error("a note outside the report period is not shown")
	}
	if !strings.Contains(html, "Diwali offer &lt;b&gt;live&lt;/b&gt;") || strings.Contains(html, "<b>live</b>") {
		t.Error("note text is escaped")
	}
	plain, _, err := Render("T", mustLayout(t, Layout{Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("trend", WidgetGSCTrend, WidgetOptions{})}}}}), snap)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, `<g class="note-mark">`) || strings.Contains(plain, `<ol class="cnotes"`) {
		t.Error("no notes, no marks")
	}
}

func TestGoalsShowProgressFromTheReportsNumbers(t *testing.T) {
	snap := fullSnapshot() // 1,840 clicks, 350 visitors, 2 keywords in the top 10, no Uplumo Analytics
	html := renderOne(t, snap, WidgetGoals, WidgetOptions{Goals: []Goal{
		{Metric: "clicks", Target: 2000}, {Metric: "top10", Target: 2}, {Metric: "leads", Target: 30},
	}}, true)
	for _, want := range []string{
		"<strong>1,840</strong> of 2,000", "92% of the goal", `style="width:92.00%"`,
		"Keywords in the top 10", "Goal reached · 100% of the goal",
		"Visitors who took a lead action", "Uplumo Analytics has no data for this period.",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("goals are missing %q", want)
		}
	}
	over := goalRows([]Goal{{Metric: "visitors", Target: 100}}, snap, chartContent{})[0]
	if over.Width != 100 || !over.Reached || over.Percent != "350% of the goal" {
		t.Errorf("a goal passed 3.5 times = %+v", over)
	}
	if fresh := renderOne(t, snap, WidgetGoals, WidgetOptions{}, true); !strings.Contains(fresh, "Add a goal: pick a number and its target.") {
		t.Error("a new goals widget asks for a goal instead of failing the preview")
	}
	none := renderOne(t, snap, WidgetGoals, WidgetOptions{Goals: []Goal{{Metric: "leads", Target: 30}}}, true)
	if !strings.Contains(none, "None of these goals has data for this period yet.") {
		t.Error("goals with no data at all say so")
	}
}

func TestGoalsAreCheckedAndReadTheirSources(t *testing.T) {
	base := func(goals ...Goal) Layout {
		return Layout{Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("g", WidgetGoals, WidgetOptions{Goals: goals})}}}}
	}
	for name, l := range map[string]Layout{
		"unknown":    base(Goal{Metric: "revenue", Target: 1}),
		"twice":      base(Goal{Metric: "clicks", Target: 1}, Goal{Metric: "clicks", Target: 2}),
		"zero":       base(Goal{Metric: "clicks", Target: 0}),
		"negative":   base(Goal{Metric: "clicks", Target: -5}),
		"huge":       base(Goal{Metric: "clicks", Target: maxGoalTarget * 2}),
		"too many":   base(Goal{"clicks", 1}, Goal{"impressions", 1}, Goal{"visitors", 1}, Goal{"sessions", 1}, Goal{"keyEvents", 1}, Goal{"leads", 1}, Goal{"top10", 1}, Goal{"top10", 2}, Goal{"clicks", 3}),
		"other type": {Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("k", WidgetGSCKPIs, WidgetOptions{Goals: []Goal{{Metric: "nope", Target: -1}}})}}}},
	} {
		got, err := normalizeLayout(l)
		if name == "other type" {
			if err != nil || got.Pages[0].Widgets[0].Options.Goals != nil {
				t.Errorf("other widgets drop goals: %v %+v", err, got.Pages[0].Widgets[0].Options.Goals)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	sections := layoutSections(mustLayout(t, base(Goal{Metric: "leads", Target: 10}, Goal{Metric: "top10", Target: 5})))
	if !slices.Contains(sections, SectionAnalytics) || !slices.Contains(sections, SectionRankings) || slices.Contains(sections, SectionSearch) {
		t.Errorf("a goals widget reads exactly its goals' sources: %v", sections)
	}
}

func TestUplumoAnalyticsAddedLateIsNotCompared(t *testing.T) {
	snap := lateTracking(t) // compared with 1–31 Oct
	series := func() []analytics.DayCount {
		var out []analytics.DayCount
		for d := 1; d <= 29; d++ {
			out = append(out, analytics.DayCount{Date: time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC).Format(day), Visitors: 15})
		}
		return out
	}()
	snap.Analytics = &AnalyticsSnapshot{Visitors: 495, PreviousVisitors: 84, LeadVisitors: 24, PreviousLeadVisitors: 3, LeadsConfigured: true,
		PreviousFirstDay: time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC), Series: series}
	loaded := snap.Analytics
	markGaps(&snap)
	if !snap.Gaps[SectionAnalytics].Equal(time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)) || snap.Analytics.PreviousVisitors != 0 || loaded.PreviousVisitors != 84 {
		t.Fatalf("gap = %v, previous = %d (loaded %d)", snap.Gaps[SectionAnalytics], snap.Analytics.PreviousVisitors, loaded.PreviousVisitors)
	}
	cards := scorecard(snap, true)
	i := slices.IndexFunc(cards, func(k kpiView) bool { return k.Label == "Visitors who took a lead action" })
	if i < 0 || cards[i].Gap != "Data only from 20 Oct" || cards[i].Before != "" {
		t.Errorf("lead card = %+v", cards)
	}
	if lines := renderOne(t, snap, WidgetSummary, WidgetOptions{}, true); strings.Contains(lines, "84 → 495") || strings.Contains(lines, "3 → 24") {
		t.Error("the summary must not compare Uplumo Analytics with a partly covered window")
	}

	steady := lateTracking(t)
	steady.Analytics = &AnalyticsSnapshot{Visitors: 495, PreviousVisitors: 84, PreviousFirstDay: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC), Series: series}
	markGaps(&steady)
	if _, ok := steady.Gaps[SectionAnalytics]; ok || steady.Analytics.PreviousVisitors != 84 {
		t.Error("a first event on the second day is a quiet day, not late tracking")
	}
}

func TestGoalsKeepASourceFailureAndShowThePeriod(t *testing.T) {
	snap := fullSnapshot()
	snap.Search = nil
	snap.Reasons = map[Section]string{SectionSearch: "Could not load Google Search Console data right now." + retryLater}
	snap.ForClient = true
	l := mustLayout(t, Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "Goals", Widgets: []Widget{
		widget("g", WidgetGoals, WidgetOptions{Goals: []Goal{{Metric: "clicks", Target: 2000}}}),
	}}}})
	html, _, err := Render("T", l, snap)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "Could not load Google Search Console data right now.") {
		t.Error("a client report keeps a goals widget whose source failed, with the reason")
	}

	ok := fullSnapshot()
	ok.ForClient = true
	html, _, err = Render("T", l, ok)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `class="period"><b>`) || strings.Contains(html, "Prepared <b>") {
		t.Error("a report of period goals names its dates on the cover")
	}
	rankOnly := mustLayout(t, Layout{Pages: []LayoutPage{{ID: "p", Title: "Goals", Widgets: []Widget{
		widget("g", WidgetGoals, WidgetOptions{Goals: []Goal{{Metric: "top10", Target: 2}}}),
	}}}})
	if html, _, err = Render("T", rankOnly, ok); err != nil || !strings.Contains(html, "Prepared <b>") {
		t.Errorf("a saved-check goal keeps the prepared date: %v", err)
	}
}
