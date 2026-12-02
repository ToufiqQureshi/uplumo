package sitereport

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

func TestEditedSummaryLinesReplaceTheWordsFromTheNumbers(t *testing.T) {
	snap := fullSnapshot()
	auto := renderOne(t, snap, WidgetSummary, WidgetOptions{}, true)
	if !strings.Contains(auto, "Search clicks") && !strings.Contains(auto, "Why clicks") {
		t.Fatalf("the summary should write lines from the numbers:\n%s", auto)
	}
	edited := renderOne(t, snap, WidgetSummary, WidgetOptions{Edited: true, Lines: []EditedGroup{
		{Title: "Our view", Lines: []EditedLine{{Tone: "up", Title: "Bookings grew after the Diwali offer", Detail: "Direct visits peaked on 20 Oct."}}},
	}}, true)
	for _, want := range []string{"Our view", "Bookings grew after the Diwali offer", "Direct visits peaked on 20 Oct."} {
		if !strings.Contains(edited, want) {
			t.Errorf("edited summary is missing %q", want)
		}
	}
	if strings.Contains(edited, "Why clicks") || strings.Contains(edited, "At a glance") {
		t.Error("an edited summary must show only the author's lines")
	}
	hidden := renderOne(t, snap, WidgetSummary, WidgetOptions{Edited: true}, true)
	if strings.Contains(hidden, "What happened") {
		t.Error("a summary whose lines were all removed is left out")
	}
}

func TestEditedWinsDecideWhetherTheSummaryRepeatsImprovements(t *testing.T) {
	snap := fullSnapshot()
	layout := Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{
		widget("s", WidgetSummary, WidgetOptions{}), widget("w", WidgetWins, WidgetOptions{Edited: true}),
	}}}}
	if winsShown(mustLayout(t, layout), snap) {
		t.Error("wins edited down to nothing are not shown, so the summary keeps its Improved lines")
	}
	layout.Pages[0].Widgets[1].Options.Lines = []EditedGroup{{Lines: []EditedLine{{Title: "A win"}}}}
	if !winsShown(mustLayout(t, layout), snap) {
		t.Error("edited wins with a line are shown")
	}
}

func TestWidgetCommentIsShownUnderTheWidget(t *testing.T) {
	html := renderOne(t, fullSnapshot(), WidgetGSCKPIs, WidgetOptions{Note: "Clicks dipped on 3 Nov during the site move.\n\nThey recovered by 6 Nov."}, true)
	for _, want := range []string{`class="comment"`, "Clicks dipped on 3 Nov during the site move.", "They recovered by 6 Nov."} {
		if !strings.Contains(html, want) {
			t.Errorf("comment is missing %q", want)
		}
	}
	plain := renderOne(t, fullSnapshot(), WidgetGSCKPIs, WidgetOptions{}, true)
	if strings.Contains(plain, `class="comment"`) {
		t.Error("no comment, no comment block")
	}
}

func TestPageIntroReplacesOrHidesTheSentenceUnderTheTitle(t *testing.T) {
	snap := fullSnapshot()
	page := func(intro *string) Layout {
		return Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "Google Search", Intro: intro, Widgets: []Widget{widget("k", WidgetGSCKPIs, WidgetOptions{})}}}}
	}
	auto, _, err := Render("T", mustLayout(t, page(nil)), snap)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auto, `class="takeaway"`) {
		t.Fatal("without an intro the page keeps the sentence from the numbers")
	}
	own, _, err := Render("T", mustLayout(t, page(new("  Search held steady while we rebuilt the menu pages.  "))), snap)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(own, `<p class="takeaway">Search held steady while we rebuilt the menu pages.</p>`) {
		t.Error("the author's intro replaces the sentence, trimmed")
	}
	hidden, _, err := Render("T", mustLayout(t, page(new(""))), snap)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(hidden, `class="takeaway"`) {
		t.Error("an empty intro hides the sentence")
	}
}

func TestEditedLinesAreCheckedAndCleaned(t *testing.T) {
	base := func(o WidgetOptions, typ WidgetType) Layout {
		return Layout{Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("w", typ, o)}}}}
	}
	got := mustLayout(t, base(WidgetOptions{Edited: true, Lines: []EditedGroup{
		{Title: " Kept ", Lines: []EditedLine{{Title: "  line  "}, {Title: " ", Detail: " "}}},
		{Title: "Empty", Lines: []EditedLine{{Title: ""}}},
	}}, WidgetSummary)).Pages[0].Widgets[0].Options
	if len(got.Lines) != 1 || got.Lines[0].Title != "Kept" || len(got.Lines[0].Lines) != 1 || got.Lines[0].Lines[0] != (EditedLine{Tone: "flat", Title: "line"}) {
		t.Errorf("lines = %+v", got.Lines)
	}
	other := mustLayout(t, base(WidgetOptions{Edited: true, Lines: []EditedGroup{{Lines: []EditedLine{{Title: "x"}}}}}, WidgetGSCKPIs)).Pages[0].Widgets[0].Options
	if other.Edited || other.Lines != nil {
		t.Error("only summary and wins widgets take edited lines")
	}
	unedited := mustLayout(t, base(WidgetOptions{Lines: []EditedGroup{{Lines: []EditedLine{{Title: "x"}}}}}, WidgetSummary)).Pages[0].Widgets[0].Options
	if unedited.Lines != nil {
		t.Error("lines are dropped unless the widget is marked edited")
	}
	tooMany := make([]EditedLine, maxEditedLines+1)
	for i := range tooMany {
		tooMany[i] = EditedLine{Title: "x"}
	}
	for name, l := range map[string]Layout{
		"bad tone":      base(WidgetOptions{Edited: true, Lines: []EditedGroup{{Lines: []EditedLine{{Tone: "loud", Title: "x"}}}}}, WidgetSummary),
		"long line":     base(WidgetOptions{Edited: true, Lines: []EditedGroup{{Lines: []EditedLine{{Title: strings.Repeat("é", maxEditedTitleChars+1)}}}}}, WidgetSummary),
		"long detail":   base(WidgetOptions{Edited: true, Lines: []EditedGroup{{Lines: []EditedLine{{Title: "x", Detail: strings.Repeat("x", maxEditedTextChars+1)}}}}}, WidgetSummary),
		"many lines":    base(WidgetOptions{Edited: true, Lines: []EditedGroup{{Lines: tooMany}}}, WidgetSummary),
		"many headings": base(WidgetOptions{Edited: true, Lines: make([]EditedGroup, maxEditedGroups+1)}, WidgetSummary),
		"long comment":  base(WidgetOptions{Note: strings.Repeat("x", maxWidgetNoteChars+1)}, WidgetGSCKPIs),
		"long intro": {Pages: []LayoutPage{{ID: "p", Title: "P", Intro: new(strings.Repeat("x", maxPageIntroChars+1)),
			Widgets: []Widget{widget("w", WidgetGSCKPIs, WidgetOptions{})}}}},
	} {
		if _, err := normalizeLayout(l); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// lateTracking is a snapshot compared with 1–31 Oct whose Google Analytics
// data starts on 27 Oct.
func lateTracking(t *testing.T) Snapshot {
	t.Helper()
	snap := fullSnapshot()
	p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-29", Compare: CompareCustom, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	snap.Period = p
	site := *snap.Site
	site.PrevTotals = map[string]*float64{"totalUsers": new(23.0), "sessions": new(25.0)}
	site.PrevChannelTrend, site.ChannelTrend = nil, nil
	for d := 1; d <= 29; d++ {
		site.ChannelTrend = append(site.ChannelTrend, map[string]any{"date": time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC).Format("20060102"), "sessionDefaultChannelGroup": "Direct", "sessions": 12.0})
	}
	site.PrevChannels = []map[string]any{{"sessionDefaultChannelGroup": "Direct", "sessions": 25.0}}
	for d := 27; d <= 31; d++ {
		site.PrevChannelTrend = append(site.PrevChannelTrend, map[string]any{"date": time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC).Format("20060102"), "sessions": 5.0})
	}
	snap.Site = &site
	search := *snap.Search
	search.Daily = nil
	for d := 1; d <= 29; d++ {
		search.Daily = append(search.Daily, SearchDay{Date: time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC).Format(day), Impressions: 100, Clicks: 3})
	}
	snap.Search = &search
	return snap
}

func TestLateTrackingIsNotComparedAsGrowth(t *testing.T) {
	snap := lateTracking(t)
	loaded := snap.Site
	markGaps(&snap)
	if got := snap.Gaps[SectionTraffic]; !got.Equal(time.Date(2026, 10, 27, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("gap = %v, want 27 Oct", got)
	}
	if loaded.PrevTotals["totalUsers"] == nil {
		t.Fatal("the loaded value is shared through the cache and must not change")
	}
	layout := mustLayout(t, Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "Traffic", Widgets: []Widget{
		widget("k", WidgetGA4KPIs, WidgetOptions{}), widget("c", WidgetGA4Channels, WidgetOptions{View: "table"}), widget("w", WidgetWins, WidgetOptions{}),
	}}}})
	html, _, err := Render("T", layout, snap)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Data only from 27 Oct", "Google Analytics has data only from 27 Oct 2026 in 1 Oct – 31 Oct 2026"} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	summary := renderOne(t, snap, WidgetSummary, WidgetOptions{}, true)
	if !strings.Contains(summary, "Google Analytics data in the comparison dates starts on 27 Oct 2026") || strings.Contains(summary, "No visits were recorded") {
		t.Errorf("the summary must say the data started late, not that there were no visits")
	}
	if n := strings.Count(html, "Google Analytics has data only from"); n != 1 {
		t.Errorf("the page explains the gap once, not under every widget: %d times", n)
	}
	for _, bad := range []string{"1,422%", "Website visitors up", ">23<", "brought the most extra visits", "Landing page that grew most"} {
		if strings.Contains(html, bad) {
			t.Errorf("a partly covered window must not be compared: found %q", bad)
		}
	}
}

func TestFullWindowsAndSearchGapsAreHandledApart(t *testing.T) {
	snap := lateTracking(t)
	site := *snap.Site
	site.PrevChannelTrend = append(site.PrevChannelTrend, map[string]any{"date": "20261001", "sessions": 1.0})
	snap.Site = &site
	search := *snap.Search
	search.HasPrevious = true
	search.PrevDaily = []SearchDay{{Date: "2026-10-06", Impressions: 40}}
	snap.Search = &search
	markGaps(&snap)
	if _, ok := snap.Gaps[SectionTraffic]; ok {
		t.Error("Analytics data from the first day of the window is a full comparison")
	}
	if got := snap.Gaps[SectionSearch]; !got.Equal(time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC)) || snap.Search.HasPrevious || !search.HasPrevious {
		t.Errorf("search gap = %v, hasPrevious = %v (loaded copy %v)", got, snap.Search.HasPrevious, search.HasPrevious)
	}
	cards := scorecard(snap, true)
	if cards[0].Label != "Clicks from Google" || cards[0].Gap != "Data only from 6 Oct" || cards[0].Before != "" || cards[0].Badge.Text != "" {
		t.Errorf("clicks card = %+v", cards[0])
	}
	if off := scorecard(snap, false); off[0].Gap != "" {
		t.Error("with changes off the card does not talk about the earlier window")
	}
}

func TestPreviewReturnsTheWordsTheAuthorCanEdit(t *testing.T) {
	svc := newService(&fakeSearch{data: fullSearch()}, &fakeSaver{})
	in := validInput()
	in.Layout.Pages[0].Widgets = append(in.Layout.Pages[0].Widgets, widget("sum", WidgetSummary, WidgetOptions{}))
	got, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	groups := got.Text.Widgets["sum"]
	if len(groups) == 0 || len(groups[0].Lines) == 0 || groups[0].Lines[0].Title == "" {
		t.Fatalf("summary text = %+v", groups)
	}
	if _, ok := got.Text.Pages[in.Layout.Pages[0].ID]; !ok {
		t.Errorf("page sentences = %+v", got.Text.Pages)
	}
	raw, err := json.Marshal(got.Text)
	if err != nil || !strings.Contains(string(raw), `"widgets"`) {
		t.Errorf("text json = %s %v", raw, err)
	}
}

func TestSavedReportOpensAgainAndSavesInPlace(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{data: fullSearch()}, saver)
	in := validInput()
	in.Layout.Pages[0].Widgets = append(in.Layout.Pages[0].Widgets, widget("sum", WidgetSummary, WidgetOptions{Note: "Our note"}))
	first, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1", Name: "A"}, in)
	if err != nil {
		t.Fatal(err)
	}
	loaded, err := svc.Load(t.Context(), "proj", first.ReportID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ReportID != first.ReportID || loaded.Title != in.Title || loaded.Share || loaded.PeriodDays != in.PeriodDays {
		t.Fatalf("loaded = %+v", loaded)
	}
	if note := loaded.Layout.Pages[0].Widgets[len(loaded.Layout.Pages[0].Widgets)-1].Options.Note; note != "Our note" {
		t.Errorf("the author's comment must come back, got %q", note)
	}
	loaded.Title = "Acme · October (edited)"
	if _, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1", Name: "A"}, loaded); err != nil {
		t.Fatal(err)
	}
	if len(saver.saved) != 2 || saver.saved[1].ReportID != first.ReportID {
		t.Fatalf("the edit must update the same report: %+v", saver.saved[1].ReportID)
	}
	var stored Input
	if err := json.Unmarshal(saver.saved[1].BuilderInput, &stored); err != nil || stored.ReportID != "" || stored.Share || stored.Title != loaded.Title {
		t.Errorf("stored builder input = %+v %v", stored, err)
	}
}

func TestReportsMadeAnotherWayCannotBeOpenedInTheBuilder(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{data: fullSearch()}, saver)
	saver.saved = append(saver.saved, reports.SaveInput{Title: "by hand"})
	_, err := svc.Load(t.Context(), "proj", "r1")
	if e, ok := errors.AsType[*Error](err); !ok || e.Code != "not_editable" {
		t.Errorf("err = %v", err)
	}
	if _, err := svc.Load(t.Context(), "proj", "missing"); err == nil {
		t.Error("a missing report is an error")
	}
}

func mustLayout(t *testing.T, l Layout) Layout {
	t.Helper()
	got, err := normalizeLayout(l)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestQuietDaysAreNotMistakenForLateTracking(t *testing.T) {
	days := func(values ...float64) []float64 { return values }
	steady := days(5, 5, 5, 5, 5, 5, 5)
	for _, tc := range []struct {
		name        string
		before, now []float64
		late        bool
	}{
		{"data from the first day", days(4, 4, 4, 4, 4, 4, 4), steady, false},
		{"one quiet day at the start", days(0, 4, 4, 4, 4, 4, 4), steady, false},
		{"two quiet days at the start", days(0, 0, 4, 4, 4, 4, 4), steady, false},
		{"tracking added part way", days(0, 0, 0, 0, 0, 4, 4), steady, true},
		{"a small site with long quiet spells", days(0, 0, 0, 0, 1, 0, 1), days(0, 0, 0, 0, 0, 1, 0), false},
		{"no data at all in the window", days(0, 0, 0, 0, 0, 0, 0), steady, false},
	} {
		if got := startedLate(leadingEmpty(tc.before), tc.before, tc.now); got != tc.late {
			t.Errorf("%s: startedLate = %v, want %v", tc.name, got, tc.late)
		}
	}
}

func TestChosenPagesAreNotComparedWhenTheWindowIsPartlyCovered(t *testing.T) {
	snap := lateTracking(t)
	search := *snap.Search
	search.PrevDaily = []SearchDay{{Date: "2026-10-20", Impressions: 30}}
	snap.Search = &search
	snap.SearchPages = &PageRows{
		Current:  []Row{{Key: "https://example.com/pricing", Clicks: 40, Impressions: 900}},
		Previous: []Row{{Key: "https://example.com/pricing", Clicks: 2, Impressions: 50}},
	}
	markGaps(&snap)
	html := renderOne(t, snap, WidgetGSCChosenPages, WidgetOptions{Items: []string{"https://example.com/pricing"}}, true)
	if strings.Contains(html, "▲") || strings.Contains(html, "1,900%") {
		t.Errorf("chosen pages compared with a partly covered window: %s", html)
	}
	if !strings.Contains(html, "Google Search Console has data only from 20 Oct 2026") {
		t.Error("the widget must say why it is not compared")
	}
}
