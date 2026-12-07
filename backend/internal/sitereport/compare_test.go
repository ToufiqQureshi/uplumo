package sitereport

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
)

func compareSnapshot(mode string) Snapshot {
	snap := fullSnapshot()
	p, err := resolvePeriod(Input{StartDate: "2026-10-01", EndDate: "2026-10-31", Compare: mode}, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	if err != nil {
		panic(err)
	}
	snap.Period = p
	s := snap.Search
	s.TopQueries = []Row{
		{Key: "big query", Clicks: 90, Impressions: 900, Prev: &Row{Key: "big query", Clicks: 60, Impressions: 700}},
		{Key: "tiny query", Clicks: 7, Impressions: 70, Prev: &Row{Key: "tiny query", Clicks: 3, Impressions: 30}},
		{Key: "fresh query", Clicks: 5, Impressions: 50},
	}
	s.PrevDaily = s.Daily
	s.PageGains = []Change{{Key: "https://example.com/pricing", Clicks: 40, PrevClicks: 10}}
	s.PageLosses = []Change{{Key: "https://example.com/old", Clicks: 2, PrevClicks: 30}}
	t := snap.Site
	t.PrevChannels = []map[string]any{{"sessionDefaultChannelGroup": "Direct", "sessions": 300.0}, {"sessionDefaultChannelGroup": "Referral", "sessions": 10.0}}
	t.PrevLandingPages = []map[string]any{{"landingPage": "/", "sessions": 100.0}}
	t.PrevTotals["sessions"] = ptr(32.0)
	return snap
}

func renderOne(t *testing.T, snap Snapshot, typ WidgetType, o WidgetOptions, changes bool) string {
	t.Helper()
	l, err := normalizeLayout(Layout{Theme: Theme{ShowChanges: changes}, Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("w", typ, o)}}}})
	if err != nil {
		t.Fatal(err)
	}
	html, _, err := Render("T", l, snap)
	if err != nil {
		t.Fatal(err)
	}
	return html
}

func TestTablesShowTheEarlierValueAndChange(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	html := renderOne(t, snap, WidgetGSCQueries, WidgetOptions{Metrics: []string{"clicks"}}, true)
	for _, want := range []string{"Clicks last month", ">60<", "▲ 50%", ">3<", "▲ 4<", ">New<"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	// 3 -> 7 is too small a base for a percent.
	if strings.Contains(html, "133%") {
		t.Error("a percent from a base of 3")
	}
	off := renderOne(t, snap, WidgetGSCQueries, WidgetOptions{Metrics: []string{"clicks"}}, false)
	if strings.Contains(off, "last month") || strings.Contains(off, ">New<") {
		t.Error("change columns shown with changes off")
	}
	if got := renderOne(t, compareSnapshot(CompareYear), WidgetGSCQueries, WidgetOptions{Metrics: []string{"clicks"}}, true); !strings.Contains(got, "Clicks last year") {
		t.Error("year header missing")
	}
	if got := renderOne(t, compareSnapshot(ComparePrevious), WidgetGSCQueries, WidgetOptions{Metrics: []string{"clicks"}}, true); !strings.Contains(got, "Clicks before") {
		t.Error("previous header missing")
	}
}

// widgetSection is the document from the widget on: the cover scorecard
// above it carries the same headings.
func widgetSection(html string) string { return html[strings.Index(html, "id=\"w-w\""):] }

// cardOf is the card of one metric label inside a rendered section.
func cardOf(t *testing.T, html, label string) string {
	t.Helper()
	_, rest, ok := strings.Cut(html, "<span class=\"k\">"+label+"</span>")
	if !ok {
		t.Fatalf("no %q card", label)
	}
	card, _, _ := strings.Cut(rest, "<span class=\"k\">")
	return card
}

func TestEachKPICardShowsThisPeriodAndTheEarlierValueWithTheirDates(t *testing.T) {
	html := widgetSection(renderOne(t, compareSnapshot(CompareMonth), WidgetGA4KPIs, WidgetOptions{Metrics: []string{"totalUsers", "sessions"}}, true))
	card := cardOf(t, html, "Visitors")
	// This period first: value, then its dates under a solid mark.
	now := strings.Index(card, ">350<")
	nowDates := strings.Index(card, "<i class=\"mk\" aria-hidden=\"true\"></i>1 Oct – 31 Oct 2026")
	// The earlier value follows, with its dates under a dashed mark.
	before := strings.Index(card, ">12<")
	beforeDates := strings.Index(card, "<i class=\"mk dash\" aria-hidden=\"true\"></i>1 Sep – 30 Sep 2026")
	if now < 0 || nowDates < now || before < nowDates || beforeDates < before {
		t.Errorf("card must read: value, its dates, earlier value, its dates: %s", card)
	}
	// The old two-row layout is gone.
	if strings.Contains(html, "Compared with:") || strings.Contains(html, "kpirows") {
		t.Error("the two-row layout is still drawn")
	}
	// 12 visitors before is too small a base for a percent: no badge, no 2,817%.
	if strings.Contains(html, "2,817") || strings.Contains(card, "badge") {
		t.Errorf("percent from a base of 12: %s", card)
	}
	// A big enough base keeps its badge on the current value.
	if !strings.Contains(cardOf(t, html, "Visits"), "badge") {
		t.Error("the change badge is gone from a card with a real base")
	}
}

func TestKPIWithoutAnEarlierValueShowsADashNotAZero(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	delete(snap.Site.PrevTotals, "screenPageViews")
	html := widgetSection(renderOne(t, snap, WidgetGA4KPIs, WidgetOptions{Metrics: []string{"sessions", "screenPageViews"}}, true))
	card := cardOf(t, html, "Page views")
	if !strings.Contains(card, ">—<") || !strings.Contains(card, "No earlier data") || strings.Contains(card, "mk dash\" aria-hidden=\"true\"></i>1 Sep") {
		t.Errorf("a metric with no earlier value must show a dash: %s", card)
	}
	if strings.Contains(card, ">0<") {
		t.Error("an invented zero")
	}
	// Its neighbour with an earlier value still shows it.
	if !strings.Contains(cardOf(t, html, "Visits"), ">32<") {
		t.Error("the other card lost its earlier value")
	}
}

func TestKPIsShowOnlyTheCurrentValueWithChangesOffOrNothingEarlier(t *testing.T) {
	off := widgetSection(renderOne(t, compareSnapshot(CompareMonth), WidgetGA4KPIs, WidgetOptions{Metrics: []string{"sessions"}}, false))
	if strings.Contains(off, "class=\"earlier\"") || strings.Contains(off, "No earlier data") || strings.Contains(off, "mk dash") {
		t.Error("an earlier value with changes off")
	}
	snap := compareSnapshot(CompareMonth)
	snap.Search.HasPrevious = false
	none := renderOne(t, snap, WidgetGSCKPIs, WidgetOptions{Metrics: []string{"clicks"}}, true)
	section := none[strings.Index(none, "id=\"w-w\""):]
	if strings.Contains(section, "No earlier data") || strings.Contains(section, "class=\"earlier\"") {
		t.Error("an earlier row with nothing to compare")
	}
}

func TestCoverScorecardUsesTheSameCards(t *testing.T) {
	html := renderOne(t, compareSnapshot(CompareMonth), WidgetGA4KPIs, WidgetOptions{Metrics: []string{"sessions"}}, true)
	cover := html[:strings.Index(html, "<main")]
	if !strings.Contains(cover, "class=\"tile\"") || !strings.Contains(cover, "class=\"earlier\"") || !strings.Contains(cover, "mk dash") {
		t.Errorf("the cover tiles lost the earlier value: %s", cover[min(len(cover), strings.Index(cover, "Headline")):])
	}
}

func TestSearchKPIsShowTheCustomComparisonDates(t *testing.T) {
	snap := fullSnapshot()
	p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareCustom, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	snap.Period = p
	html := widgetSection(renderOne(t, snap, WidgetGSCKPIs, WidgetOptions{Metrics: []string{"clicks", "position"}}, true))
	for _, want := range []string{"</i>1 Nov – 30 Nov 2026</span>", "</i>1 Oct – 31 Oct 2026</span>", ">1,840<", ">1,502<", ">16.1<", "▲ 23%"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestChannelsAndLandingPagesCompare(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	html := renderOne(t, snap, WidgetGA4Channels, WidgetOptions{View: "table"}, true)
	if !strings.Contains(html, "Visits last month") || !strings.Contains(html, ">300<") {
		t.Errorf("channels table lacks the earlier value")
	}
	bars := renderOne(t, snap, WidgetGA4Channels, WidgetOptions{View: "bars"}, true)
	if !strings.Contains(bars, "Bars show: Visits") || !strings.Contains(bars, "was 300") {
		t.Errorf("bars lack the measure or earlier value")
	}
	donut := renderOne(t, snap, WidgetGA4Channels, WidgetOptions{View: "donut"}, true)
	if !strings.Contains(donut, "was 300") || !strings.Contains(donut, "Total visits") {
		t.Errorf("donut lacks the earlier value")
	}
}

func TestTrendChartsAreLabelledAndDrawTheEarlierLine(t *testing.T) {
	html := renderOne(t, compareSnapshot(CompareMonth), WidgetGSCTrend, WidgetOptions{}, true)
	for _, want := range []string{"Clicks in total", "Impressions in total", "Sep 2026: 1,502", `class="line prev"`, "This period", `class="chart alt"`} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	snap := compareSnapshot(CompareMonth)
	for i := range snap.Search.Daily {
		snap.Search.Daily[i].Clicks, snap.Search.Daily[i].Impressions = 0, 0
	}
	html = renderOne(t, snap, WidgetGSCTrend, WidgetOptions{}, true)
	if !strings.Contains(html, "sent no clicks or impressions") || strings.Contains(html, `<svg class="chart`) {
		t.Error("an all-zero chart must say why instead of drawing a flat line")
	}
	stack := renderOne(t, compareSnapshot(CompareMonth), WidgetGA4SourcesTrend, WidgetOptions{}, true)
	if !strings.Contains(stack, `class="yaxis"`) || !strings.Contains(stack, "Direct") {
		t.Error("stack lacks axis or legend")
	}
}

func TestSearchComparisonUnavailableIsExplained(t *testing.T) {
	snap := compareSnapshot(CompareYear)
	snap.Search.HasPrevious, snap.Search.CompareUnavailable = false, true
	html := renderOne(t, snap, WidgetGSCKPIs, WidgetOptions{}, true)
	section := html[strings.Index(html, `id="w-w"`):]
	if !strings.Contains(section, "keeps 16 months") || strings.Contains(section, `class="p">was`) {
		t.Errorf("unavailable comparison not explained")
	}
}

func joinLines(hs []Highlight) string {
	var parts []string
	for _, h := range hs {
		parts = append(parts, h.Title+" | "+h.Detail)
	}
	return strings.Join(parts, "\n")
}

func TestInsightsGroupImprovedDeclinedAndNext(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	snap.Search.Gains = []Change{{Key: "denial management", Clicks: 40, PrevClicks: 12}}
	snap.Audit.Previous = &Audit{CompletedAt: fixedNow.AddDate(0, -1, 0), Issues: []Issue{{Type: "broken-page", Severity: "critical", Pages: 2}, {Type: "missing-meta-description", Severity: "warning", Pages: 3}}}
	snap.Backlinks.Previous = &Backlinks{CapturedAt: fixedNow.AddDate(0, -1, 0), ReferringDomains: ptr[int64](250)}
	snap.Rankings.Rows[1].Previous = ptr(12)
	set := Insights(snap)
	improved, declined, next := joinLines(set.Improved), joinLines(set.Declined), joinLines(set.Next)
	for _, want := range []string{"“denial management” 12 → 40", "/pricing 10 → 40", "Linking websites: 250 → 286", "fixed since the audit", "rcm services #12 → #9"} {
		if !strings.Contains(improved, want) {
			t.Errorf("improved lacks %q:\n%s", want, improved)
		}
	}
	for _, want := range []string{"/old 30 → 2", "Direct", "new site issue"} {
		if !strings.Contains(declined, want) {
			t.Errorf("declined lacks %q:\n%s", want, declined)
		}
	}
	for _, want := range []string{"rank 8 to 20", "improve /rcm", "Check /old", "Fix broken internal link"} {
		if !strings.Contains(next, want) {
			t.Errorf("next steps lack %q:\n%s", want, next)
		}
	}
	html := renderOne(t, snap, WidgetSummary, WidgetOptions{}, true)
	for _, want := range []string{">Improved<", ">Declined<", ">Next steps<"} {
		if !strings.Contains(html, want) {
			t.Errorf("summary lacks heading %q", want)
		}
	}
	if strings.Contains(improved+declined, "233%") {
		t.Error("percent from a small base")
	}
}

func TestWinsAreHiddenWhenThereAreNone(t *testing.T) {
	snap := Snapshot{Project: Project{Name: "x"}, Period: periodFor(fixedNow, 28), GeneratedAt: fixedNow, Reasons: map[Section]string{}}
	l, _ := normalizeLayout(Layout{Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: []Widget{widget("w", WidgetWins, WidgetOptions{})}}}})
	html, skipped, err := Render("T", l, snap)
	if err != nil || strings.Contains(html, "Wins this period") || len(skipped) != 0 {
		t.Fatalf("empty wins must leave nothing: %v %v", err, skipped)
	}
	if got := renderOne(t, compareSnapshot(CompareMonth), WidgetWins, WidgetOptions{}, true); !strings.Contains(got, "Wins this period") || !strings.Contains(got, "Pages that gained the most clicks") {
		t.Error("wins missing")
	}
}

func TestCoverScorecardAndPageTakeaway(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	tiles := scorecard(snap, true)
	if len(tiles) == 0 || len(tiles) > 4 || tiles[0].Label != "Clicks from Google" || tiles[0].Before != "1,502" || tiles[0].Was != "" {
		t.Fatalf("tiles = %+v", tiles)
	}
	if len(scorecard(Snapshot{}, true)) != 0 {
		t.Error("tiles without data")
	}
	html := renderOne(t, snap, WidgetGSCKPIs, WidgetOptions{}, true)
	if !strings.Contains(html, `class="score"`) || !strings.Contains(html, `class="takeaway">Clicks from Google rose 23%, most from /pricing.`) {
		t.Errorf("cover or takeaway missing")
	}
	if !strings.Contains(html, "compared with Sep 2026 (month on month)") {
		t.Error("cover does not name the comparison")
	}
	if takeaway(LayoutPage{Widgets: []Widget{widget("n", WidgetText, WidgetOptions{Text: "x"})}}, snap, true) != "" {
		t.Error("a page with no data must have no takeaway")
	}
}

func TestAuditAndBacklinksShowEarlierValues(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	snap.Audit.Previous = &Audit{CompletedAt: fixedNow.AddDate(0, -1, 0), PagesCrawled: 150, Critical: 9, Issues: []Issue{{Type: "broken-page", Severity: "critical", Pages: 9}}}
	snap.Backlinks.Previous = &Backlinks{CapturedAt: fixedNow.AddDate(0, -1, 0), ReferringDomains: ptr[int64](250), Backlinks: ptr[int64](4000)}
	audit := renderOne(t, snap, WidgetAudit, WidgetOptions{}, true)
	if !strings.Contains(audit, "9 → 4") || !strings.Contains(audit, "Fixed: Broken page") {
		t.Errorf("audit lacks the earlier audit")
	}
	links := renderOne(t, snap, WidgetBacklinks, WidgetOptions{}, true)
	if !strings.Contains(links, "was 250 on") {
		t.Errorf("backlinks lack the earlier snapshot")
	}
	if off := renderOne(t, snap, WidgetAudit, WidgetOptions{}, false); strings.Contains(off, "Fixed:") {
		t.Error("comparison shown with changes off")
	}
}

func TestChosenSitePagesShowTheEarlierValue(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	snap.SitePages = &ga4.ExplorerReport{ExplorerTable: ga4.ExplorerTable{Rows: []ga4.ExplorerRow{
		{Dimensions: map[string]string{"landingPage": "/pricing"}, Current: map[string]*float64{"sessions": ptr(14.0)}, Previous: map[string]*float64{"sessions": ptr(3.0)}}}}}
	html := renderOne(t, snap, WidgetGA4ChosenPages, WidgetOptions{Items: []string{"/pricing"}, Metrics: []string{"sessions"}}, true)
	if !strings.Contains(html, "Visits last month") || !strings.Contains(html, ">3<") {
		t.Errorf("chosen pages lack the earlier value")
	}
}

func TestComparisonModesNeverShareCachedReads(t *testing.T) {
	search := &fakeSearch{data: fullSearch()}
	svc := newService(search, &fakeSaver{})
	svc.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, mode := range []string{"", CompareMonth, CompareYear, CompareMonth, ""} {
		in := validInput()
		in.Compare = mode
		if _, err := svc.Preview(t.Context(), "org", "proj", in); err != nil {
			t.Fatalf("%q: %v", mode, err)
		}
	}
	// Three modes, each read once; the repeats come from the cache.
	if n := search.calls.Load(); n != 3 {
		t.Fatalf("Search Console read %d times, want 3", n)
	}
	in := validInput()
	in.Compare = "week"
	if _, err := svc.Preview(t.Context(), "org", "proj", in); err == nil {
		t.Fatal("an unknown comparison was accepted")
	}
}

func TestSummaryDoesNotRepeatTheWinsBlock(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	render := func(types ...WidgetType) string {
		t.Helper()
		var widgets []Widget
		for _, typ := range types {
			widgets = append(widgets, widget(string(typ), typ, WidgetOptions{}))
		}
		l, err := normalizeLayout(Layout{Theme: Theme{ShowChanges: true}, Pages: []LayoutPage{{ID: "p", Title: "P", Widgets: widgets}}})
		if err != nil {
			t.Fatal(err)
		}
		html, _, err := Render("T", l, snap)
		if err != nil {
			t.Fatal(err)
		}
		return html
	}
	alone := render(WidgetSummary)
	if !strings.Contains(alone, "Improved") || strings.Count(alone, ">Why clicks grew<") != 1 || strings.Contains(alone, "Search clicks up") {
		t.Fatal("a summary on its own lists what improved")
	}
	both := render(WidgetSummary, WidgetWins)
	if strings.Count(both, ">Why clicks grew<") != 1 || !strings.Contains(both, "Declined") {
		t.Errorf("with a wins block each improvement is listed once and the rest stays")
	}
}

func TestRankNoteWithoutAComparisonDate(t *testing.T) {
	if got := rankCompareText(&Rankings{}); strings.Contains(got, "0001") {
		t.Errorf("note = %q", got)
	}
}

func TestAKeywordWithoutAnEarlierCheckClaimsNoMovement(t *testing.T) {
	r := &Rankings{ComparedWith: fixedNow, Rows: []RankRow{
		{Keyword: "first tracked", Position: ptr(3)},
		{Keyword: "climbed", Position: ptr(4), Previous: ptr(15), PreviousChecked: true},
	}}
	entered, _ := rankEntries(r)
	if len(entered) != 1 || !strings.HasPrefix(entered[0], "climbed") {
		t.Errorf("entered = %v", entered)
	}
	if got := rankMove(r.Rows[0]); got.Text == "New" {
		t.Error("a keyword first checked after the comparison window is not new")
	}
	if got := rankMove(RankRow{Position: ptr(7), PreviousChecked: true}); got.Text != "New" {
		t.Errorf("checked before and unranked then = %+v", got)
	}
}

func TestCountriesAreNamedNotShownAsGoogleCodes(t *testing.T) {
	snap := fullSnapshot()
	snap.Search.Countries = []Row{{Key: "ind", Clicks: 50}, {Key: "bgd", Clicks: 30}, {Key: "xx1", Clicks: 2}}
	html := widgetSection(renderOne(t, snap, WidgetGSCCountries, WidgetOptions{Metrics: []string{"clicks"}}, false))
	for _, want := range []string{">India<", ">Bangladesh<", ">xx1<"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(html, ">ind<") || strings.Contains(html, ">bgd<") {
		t.Error("a raw country code is shown")
	}
}

func TestPositionBadgePointsTheWayTheSiteMoved(t *testing.T) {
	tests := []struct {
		name        string
		now, before float64
		text, tone  string
	}{
		{"ranked higher", 51.9, 61.5, "▲ 9.6 higher", "up"},
		{"ranked lower", 18.9, 14.2, "▼ 4.7 lower", "down"},
		{"no change", 10, 10.01, "No change", "flat"},
		{"no earlier position", 10, 0, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := positionDelta(tt.now, tt.before)
			if got.Text != tt.text || got.Tone != tt.tone {
				t.Errorf("positionDelta(%v, %v) = %q %q, want %q %q", tt.now, tt.before, got.Text, got.Tone, tt.text, tt.tone)
			}
		})
	}
}
