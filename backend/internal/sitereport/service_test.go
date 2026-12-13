package sitereport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/branding"
	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

var fixedNow = time.Date(2026, 11, 6, 9, 30, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func fullSearch() *Search {
	s := &Search{Current: Totals{Clicks: 1840, Impressions: 96_400, CTR: 0.0191, Position: 14.2}, Previous: Totals{Clicks: 1502, Impressions: 88_100, CTR: 0.017, Position: 16.1}, HasPrevious: true}
	for i := range 28 {
		d := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)
		s.Daily = append(s.Daily, SearchDay{Date: d.Format(day), Clicks: float64(50 + i*2 + (i%7)*5), Impressions: float64(3000 + i*40)})
	}
	s.TopQueries = []Row{{Key: "medical billing services", Clicks: 320, Impressions: 9800, CTR: 0.0327, Position: 4.1}, {Key: "revenue cycle management <script>", Clicks: 210, Impressions: 12000, CTR: 0.0175, Position: 7.9}}
	s.TopPages = []Row{{Key: "https://example.com/services/billing", Clicks: 540, Impressions: 21000, CTR: 0.0257, Position: 6.2}, {Key: "javascript:alert(1)", Clicks: 1, Impressions: 2}}
	s.Gains = []Change{{Key: "denial management", Clicks: 40, PrevClicks: 12, Position: 5.2, PrevPosition: 9.4}, {Key: "new query", Clicks: 9}}
	s.Losses = []Change{{Key: "ar follow up", Clicks: 8, PrevClicks: 30, Position: 12, PrevPosition: 6}}
	s.Opportunities = []Opportunity{{Query: "rcm company", Page: "https://example.com/rcm", Impressions: 5400, Clicks: 22, Position: 11.3}}
	s.Countries = []Row{{Key: "usa", Clicks: 1500, Impressions: 80000, CTR: 0.019, Position: 13}}
	return s
}

func fullSite() *SiteTraffic {
	n := func(v float64) *float64 { return &v }
	o := ga4.ExplorerOverview{
		Range:      ga4.ExplorerRange{Current: ga4.DateRange{StartDate: "2026-10-07", EndDate: "2026-11-03"}, Currency: "USD"},
		Totals:     map[string]*float64{"totalUsers": n(350), "newUsers": n(345), "sessions": n(387), "bounceRate": n(0.654), "averageSessionDuration": n(53), "keyEvents": n(0), "screenPageViews": n(785)},
		PrevTotals: map[string]*float64{"totalUsers": n(12), "newUsers": n(12), "sessions": n(32), "bounceRate": n(0.5), "averageSessionDuration": n(454), "keyEvents": n(0), "screenPageViews": n(187)},
		Channels: []map[string]any{
			{"sessionDefaultChannelGroup": "Direct", "sessions": 269.0, "bounceRate": 0.736, "keyEvents": 0.0},
			{"sessionDefaultChannelGroup": "Referral", "sessions": 47.0, "bounceRate": 0.298, "keyEvents": 0.0},
		},
		LandingPages: []map[string]any{
			{"landingPage": "/", "sessions": 297.0, "bounceRate": 0.62, "averageSessionDuration": 41.0, "keyEvents": 0.0},
			{"landingPage": "(not set)", "sessions": 11.0, "bounceRate": 0.91, "averageSessionDuration": 4.0, "keyEvents": 0.0},
			{"landingPage": "/pricing", "sessions": 14.0, "bounceRate": 0.57, "averageSessionDuration": 149.0, "keyEvents": 0.0},
		},
		Audience: []map[string]any{
			{"newVsReturning": "new", "activeUsers": 348.0, "engagementRate": 0.336, "keyEvents": 0.0},
			{"newVsReturning": "returning", "activeUsers": 14.0, "engagementRate": 0.531, "keyEvents": 0.0},
		},
	}
	for i := range 28 {
		date := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format("20060102")
		o.ChannelTrend = append(o.ChannelTrend, map[string]any{"date": date, "sessionDefaultChannelGroup": "Organic Search", "sessions": 8.0, "engagedSessions": 6.0})
	}
	o.ChannelTrend = append(o.ChannelTrend, map[string]any{"date": "20261020", "sessionDefaultChannelGroup": "Direct", "sessions": 70.0, "engagedSessions": 3.0})
	return &SiteTraffic{ExplorerOverview: o}
}

func fullAI() *AIVisibility {
	return &AIVisibility{CheckedAt: fixedNow.AddDate(0, 0, -2), Brand: "Acme", Domain: "example.com", Answered: 4, Mentioned: 2, Cited: 1,
		Previous: &AIRun{Answered: 4, Mentioned: 1, Cited: 0},
		Evidence: []AIAnswer{
			{Prompt: "best billing company", Engine: "ChatGPT", Mentioned: true, Cited: true, Sources: []AISource{{Domain: "example.com", Owned: true}, {Domain: "rival.com"}}},
			{Prompt: "best billing company", Engine: "Gemini", Mentioned: true, Sources: []AISource{{Domain: "rival.com"}}},
			{Prompt: "billing cost", Engine: "ChatGPT", Sources: []AISource{{Domain: "rival.com"}, {Domain: "other.org"}}},
			{Prompt: "billing cost", Engine: "Gemini"},
		}}
}

func fullRankings() *Rankings {
	r := &Rankings{Domain: "example.com", Location: "United States", Device: "desktop", CheckedAt: ptr(fixedNow.AddDate(0, 0, -1)), Rows: []RankRow{
		{Keyword: "medical billing", Position: ptr(2), Previous: ptr(5), PreviousChecked: true, URL: "https://example.com/", Volume: ptr(12100), Competitors: []CompetitorRank{{Rank: 1, Domain: "rival.com"}, {Rank: 4, Domain: "www.other.org"}}},
		{Keyword: "rcm services", Position: ptr(9), Previous: ptr(8), PreviousChecked: true, URL: "https://example.com/rcm", Volume: ptr(880), Competitors: []CompetitorRank{{Rank: 12, Domain: "rival.com"}}},
		{Keyword: "billing audit", Position: ptr(15), Previous: nil, PreviousChecked: true},
		{Keyword: "coding company", Position: nil, Previous: ptr(18), PreviousChecked: true},
	}}
	summarizeRanks(r)
	return r
}

func fullSnapshot() Snapshot {
	a := &Audit{CompletedAt: fixedNow.AddDate(0, 0, -2), PagesCrawled: 182, Critical: 4, Warning: 37, Info: 60, Issues: []Issue{
		{Type: "broken-internal-link", Severity: "critical", Pages: 4, Examples: []string{"https://example.com/a", "https://example.com/b"}},
		{Type: "missing-meta-description", Severity: "warning", Pages: 37, Examples: []string{"https://example.com/c"}},
	}, Lighthouse: &Lighthouse{Pages: 5, Performance: ptr(72), Accessibility: ptr(94), BestPractices: ptr(100), SEO: ptr(45), LCPMillis: ptr(2900.0), CLS: ptr(0.04), INPMillis: ptr(180.0)}}
	b := &Backlinks{CapturedAt: fixedNow.AddDate(0, 0, -3), Rank: ptr[int64](312), Backlinks: ptr[int64](4210), ReferringDomains: ptr[int64](286), NewReferringDomains: ptr[int64](14), LostReferringDomains: ptr[int64](3)}
	ranks := fullRankings()
	return Snapshot{
		Project: Project{Name: "Acme", Domain: "example.com"}, Period: periodFor(fixedNow, 28), GeneratedAt: fixedNow,
		Search: fullSearch(), Site: fullSite(), Rankings: ranks, Competitors: ranks, AI: fullAI(), Audit: a, Backlinks: b,
		SearchPages: &PageRows{
			Current:  []Row{{Key: "https://www.example.com/pricing/", Clicks: 30, Impressions: 900, CTR: 0.033, Position: 8}},
			Previous: []Row{{Key: "https://example.com/pricing", Clicks: 20, Impressions: 600, CTR: 0.033, Position: 10}},
		},
		SitePages: &ga4.ExplorerReport{ExplorerTable: ga4.ExplorerTable{Rows: []ga4.ExplorerRow{
			{Dimensions: map[string]string{"landingPage": "/pricing"}, Current: map[string]*float64{"sessions": ptr(14.0)}, Previous: map[string]*float64{"sessions": ptr(3.0)}},
		}}},
		Reasons: map[Section]string{},
	}
}

func widget(id string, t WidgetType, o WidgetOptions) Widget {
	return Widget{ID: id, Type: t, Options: o}
}

// everyWidget is a layout that uses each widget once.
func everyWidget() Layout {
	var widgets []Widget
	for t := range widgetSources {
		o := WidgetOptions{}
		switch t {
		case WidgetHeading, WidgetText:
			o.Text = "Hi team,\n\nGreat month: billing pages are climbing."
		case WidgetGSCChosenPages:
			// The second item is the first page again, typed as a full URL.
			o.Items = []string{"/pricing", "https://www.example.com/pricing/", "https://example.com/missing"}
		case WidgetGA4ChosenPages:
			o.Items = []string{"https://www.example.com/pricing/"}
		case WidgetRankCompetitors:
			o.Items = []string{"other.org", "rival.com"}
		case WidgetGoals:
			o.Goals = []Goal{{Metric: "clicks", Target: 2000}, {Metric: "top10", Target: 2}}
		}
		widgets = append(widgets, widget(string(t), t, o))
	}
	l, err := normalizeLayout(Layout{Theme: Theme{Accent: "#5b3df5", Font: "serif", Cover: "color", ShowChanges: true}, Pages: []LayoutPage{
		{ID: "one", Title: "Overview", Widgets: widgets[:len(widgets)/2]},
		{ID: "two", Title: "Details", Widgets: widgets[len(widgets)/2:]},
	}})
	if err != nil {
		panic(err)
	}
	return l
}

func TestRenderEveryWidgetIsSafeAndSelfContained(t *testing.T) {
	html, skipped, err := Render("Acme · October", everyWidget(), fullSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	if len(html) > reports.MaxHTMLBytes || !strings.HasSuffix(strings.TrimSpace(html), "</html>") {
		t.Fatalf("report is %d bytes or incomplete", len(html))
	}
	for _, banned := range []string{"<script", `href="javascript`, "http://", "src=\"http"} {
		if strings.Contains(html, banned) {
			t.Errorf("report contains %q", banned)
		}
	}
	for _, want := range []string{
		`id="page-one"`, `id="page-two"`, `href="#page-two"`, "#5b3df5", "Georgia", `class="cover color"`,
		"revenue cycle management &lt;script&gt;", "/services/billing", "Broken internal link", "+14", "Great month",
		// Chosen Search Console page found despite www, slash and path-only input; a missing one says so.
		"/pricing", "No Google impressions in this period",
		// Analytics for the whole site, without the (not set) landing page.
		"Visits per day, by source", "Direct", "Referral", "Returning",
		// AI: rivals, prompt grid, change since the last check.
		"rival.com", "Not mentioned", "cites rival.com", "▲ 25 pts",
		// Rankings next to the chosen competitor, matched without www.
		"other.org", "#4", "ahead of you", "12,100",
		// The busiest day is named with its channel and flagged as bots: a
		// warning, not a drop arrow.
		"look like bots", `<li class="warn"><span class="dot">!</span><span><b>`,
		// Charts the client reads at a glance: trends under the headline
		// numbers, coloured positions, the channel donut, the AI share ring,
		// the new vs returning bar and numbered pages.
		`<svg class="spark"`, `<span class="pos `, `<div class="donut">`, `<svg class="share"`, `<div class="split"`, `<h2><span>01</span>`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("report is missing %q", want)
		}
	}
	if strings.Contains(html, "(not set)") {
		t.Error("GA4's (not set) landing page must not be listed")
	}
	if n := strings.Count(html, "https://www.example.com/pricing/"); n > 1 {
		t.Errorf("a page typed twice is listed %d times", n)
	}
	if strings.Contains(html, "2,817%") || strings.Contains(html, "2817%") {
		t.Error("visitors grew from 12: too small a base to show a percent")
	}
	// The Uplumo Analytics, Local and audit widgets have no data in this snapshot.
	if len(skipped) != 2 {
		t.Errorf("skipped = %+v", skipped)
	}
}

func TestRenderExplainsWidgetsWithoutData(t *testing.T) {
	snap := Snapshot{Project: Project{Name: "Only audit"}, Period: periodFor(fixedNow, 7), GeneratedAt: fixedNow,
		Audit: &Audit{CompletedAt: fixedNow, PagesCrawled: 1}, Reasons: map[Section]string{SectionSearch: "Google Search Console is not connected for this project."}}
	layout, err := normalizeLayout(Layout{Pages: []LayoutPage{{ID: "p", Title: "Health", Widgets: []Widget{
		widget("a", WidgetAudit, WidgetOptions{}), widget("s", WidgetGSCKPIs, WidgetOptions{}),
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	html, skipped, err := Render("", layout, snap)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "The audit found no issues.") || !strings.Contains(html, "<h1>Report for Only audit</h1>") ||
		!strings.Contains(html, "not connected for this project") {
		t.Error("audit-only report is missing its content or the reason search is empty")
	}
	if strings.Contains(html, "compared with") || strings.Contains(html, `class="toc"`) {
		t.Error("a report without period widgets must not claim a comparison window, and one page needs no page menu")
	}
	if len(skipped) != 1 || skipped[0].WidgetID != "s" || skipped[0].Section != SectionSearch {
		t.Errorf("skipped = %+v", skipped)
	}
}

func TestVisualsSkipNothingToDraw(t *testing.T) {
	if got := sparkline([]float64{0, 0, 0}, nil); got != "" {
		t.Errorf("a flat zero line should not be drawn: %s", got)
	}
	if got := sparkline([]float64{5}, nil); got != "" {
		t.Errorf("one day is not a trend: %s", got)
	}
	if got := shareRing(1, 0); got != "" {
		t.Errorf("no answers is not 0%%: %s", got)
	}
	ring := string(shareRing(1, 6))
	if !strings.Contains(ring, `aria-label="1 of 6"`) {
		t.Errorf("shareRing(1, 6) must contain aria-label=\"1 of 6\": %s", ring)
	}
	if strings.Contains(ring, "<text") {
		t.Errorf("shareRing(1, 6) must not contain <text: %s", ring)
	}
	for position, want := range map[float64]string{0: "", 3: "top", 10: "top", 10.4: "near", 20: "near", 41: "far"} {
		if got := positionTone(position); got != want {
			t.Errorf("positionTone(%v) = %q, want %q", position, got, want)
		}
	}
	if channelDonut(&SiteTraffic{}, true, chartContent{}) != nil || audienceSplit(&SiteTraffic{}, true, chartContent{}) != nil {
		t.Error("no visits should draw nothing")
	}
}

func TestPageKeyMatchesHowPeopleTypePages(t *testing.T) {
	for _, tt := range []struct {
		item, row string
		same      bool
	}{
		{"/pricing", "https://www.example.com/pricing/", true},
		{"example.com/pricing", "https://example.com/pricing", true},
		{"https://example.com/pricing?utm=x", "https://example.com/pricing", true},
		{"/pricing", "/pricing-old", false},
		{"https://other.com/pricing", "https://example.com/pricing", false},
		{"/", "https://example.com", true},
	} {
		if got := samePage(tt.item, tt.row); got != tt.same {
			t.Errorf("samePage(%q, %q) = %v", tt.item, tt.row, got)
		}
	}
}

func TestCustomPeriodUsesInclusiveCalendarDates(t *testing.T) {
	input := Input{StartDate: "2026-10-01", EndDate: "2026-10-30"}
	period, err := resolvePeriod(input, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	if !period.Custom || period.Days != 30 || period.Start.Format(day) != input.StartDate || period.End.Format(day) != input.EndDate ||
		period.PrevStart.Format(day) != "2026-09-01" || period.PrevEnd.Format(day) != "2026-09-30" {
		t.Fatalf("unexpected period: %+v", period)
	}
	for _, invalidInput := range []Input{
		{StartDate: input.StartDate},
		{StartDate: "2026-02-30", EndDate: input.EndDate},
		{StartDate: input.EndDate, EndDate: input.StartDate},
		{StartDate: input.StartDate, EndDate: "2026-11-05"},
		{StartDate: "2026-01-01", EndDate: input.EndDate},
		{StartDate: input.StartDate, EndDate: input.EndDate, PeriodDays: 28},
	} {
		if _, err := resolvePeriod(invalidInput, fixedNow); err == nil {
			t.Errorf("accepted invalid period: %+v", invalidInput)
		}
	}
}

func TestPeriodEndsOnSearchConsoleFinalDay(t *testing.T) {
	tests := []struct {
		days                           int
		start, end, prevStart, prevEnd string
	}{
		{7, "2026-10-28", "2026-11-03", "2026-10-21", "2026-10-27"},
		{28, "2026-10-07", "2026-11-03", "2026-09-09", "2026-10-06"},
		{90, "2026-08-06", "2026-11-03", "2026-05-08", "2026-08-05"},
	}
	for _, tt := range tests {
		p := periodFor(fixedNow, tt.days)
		got := []string{p.Start.Format(day), p.End.Format(day), p.PrevStart.Format(day), p.PrevEnd.Format(day)}
		want := []string{tt.start, tt.end, tt.prevStart, tt.prevEnd}
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%d days = %v, want %v", tt.days, got, want)
		}
	}
}

func TestFormatting(t *testing.T) {
	tests := map[string]string{
		Number(0): "0", Number(1234567): "1,234,567", Number(-1500): "-1,500", Compact(9999): "9,999",
		Compact(12_345): "12.3K", Compact(2_000_000): "2M", Percent(4.26): "4.3%", Percent(23.4): "23%",
		Position(12): "12", issueLabel("missing-h1"): "Missing H1", issueLabel("http-links"): "HTTP links",
		shortURL("https://example.com/a?b=1"): "/a?b=1", shortURL("https://example.com"): "/", shortURL("not a url"): "not a url",
		string(safeHref("javascript:alert(1)")): "", string(safeHref("https://u:p@example.com")): "",
		duration(53): "53s", duration(454): "7m 34s", duration(3700): "1h 1m",
	}
	for got, want := range tests {
		if got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestLayoutValidation(t *testing.T) {
	page := func(widgets ...Widget) []LayoutPage { return []LayoutPage{{ID: "p", Title: "Page", Widgets: widgets}} }
	many := make([]Widget, maxLayoutWidgets+1)
	for i := range many {
		many[i] = widget(fmt.Sprintf("w%d", i), WidgetSummary, WidgetOptions{})
	}
	tests := map[string]Layout{
		"no pages":        {},
		"bad accent":      {Theme: Theme{Accent: "red"}, Pages: page()},
		"bad font":        {Theme: Theme{Font: "comic"}, Pages: page()},
		"unknown widget":  {Pages: page(widget("w", "ads_spend", WidgetOptions{}))},
		"duplicate id":    {Pages: page(widget("w", WidgetSummary, WidgetOptions{}), widget("w", WidgetSummary, WidgetOptions{}))},
		"bad metric":      {Pages: page(widget("w", WidgetGSCKPIs, WidgetOptions{Metrics: []string{"revenue"}}))},
		"bad view":        {Pages: page(widget("w", WidgetGSCQueries, WidgetOptions{View: "pie"}))},
		"empty text":      {Pages: page(widget("w", WidgetText, WidgetOptions{Text: " "}))},
		"long text":       {Pages: page(widget("w", WidgetText, WidgetOptions{Text: strings.Repeat("é", maxWidgetTextChars+1)}))},
		"too many items":  {Pages: page(widget("w", WidgetGSCChosenPages, WidgetOptions{Items: strings.Split(strings.Repeat("a,", maxWidgetItems+1), ",")}))},
		"too many rows":   {Pages: page(widget("w", WidgetGSCQueries, WidgetOptions{Limit: maxWidgetLimit + 1}))},
		"too many widget": {Pages: page(many...)},
		"untitled page":   {Pages: []LayoutPage{{ID: "p", Title: " "}}},
	}
	for name, l := range tests {
		if _, err := normalizeLayout(l); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	l, err := normalizeLayout(Layout{Pages: page(widget("w", WidgetGSCQueries, WidgetOptions{}))})
	if err != nil || l.Theme.Font != "sans" || l.Pages[0].Widgets[0].Width != "full" || l.Pages[0].Widgets[0].Options.Limit != defaultWidgetLimit ||
		len(l.Pages[0].Widgets[0].Options.Metrics) != 4 || l.Pages[0].Widgets[0].Options.View != "table" {
		t.Fatalf("defaults = %+v, %v", l, err)
	}
}

// --- Generate ---

type fakeStore struct {
	project  Project
	err      error
	audit    *Audit
	links    *Backlinks
	auditErr error
}

func (f fakeStore) Project(context.Context, string, string) (Project, error) { return f.project, f.err }
func (f fakeStore) LatestAudit(context.Context, string, string, time.Time, time.Time) (*Audit, error) {
	return f.audit, f.auditErr
}
func (f fakeStore) LatestBacklinks(context.Context, string, string, time.Time, time.Time) (*Backlinks, error) {
	return f.links, nil
}

type fakeSearch struct {
	data       *Search
	pages      *PageRows
	err        error
	calls      atomic.Int32
	pageCalls  atomic.Int32
	gate       chan struct{}
	failsFirst atomic.Bool
}

func (f *fakeSearch) Search(context.Context, string, string, Period) (*Search, error) {
	f.calls.Add(1)
	if f.gate != nil {
		<-f.gate
	}
	if f.failsFirst.CompareAndSwap(true, false) {
		return nil, errors.New("google 503")
	}
	return f.data, f.err
}

func (f *fakeSearch) PageRows(context.Context, string, string, Period) (*PageRows, error) {
	f.pageCalls.Add(1)
	return f.pages, f.err
}

type fakeSite struct {
	data       *SiteTraffic
	err        error
	pageCalls  atomic.Int32
	gotMetrics []string
}

func (f *fakeSite) Site(context.Context, string, Period) (*SiteTraffic, error) { return f.data, f.err }

func (f *fakeSite) Pages(_ context.Context, _ string, _ Period, metrics []string) (*ga4.ExplorerReport, error) {
	f.pageCalls.Add(1)
	f.gotMetrics = metrics
	return fullSnapshot().SitePages, nil
}

type fakeRanks struct{ data *Rankings }

func (f fakeRanks) Rankings(context.Context, string, string, Period, time.Time) (*Rankings, error) {
	return f.data, nil
}

type fakeSaver struct {
	mu      sync.Mutex
	saved   []reports.SaveInput
	shared  []string
	saveErr error
}

func (f *fakeSaver) Save(_ context.Context, in reports.SaveInput) (reports.SaveResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.saveErr != nil {
		return reports.SaveResult{}, f.saveErr
	}
	f.saved = append(f.saved, in)
	return reports.SaveResult{ReportID: fmt.Sprintf("r%d", len(f.saved)), Title: in.Title, Created: true}, nil
}

func (f *fakeSaver) BuilderInput(_ context.Context, _, id string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, in := range f.saved {
		if fmt.Sprintf("r%d", i+1) == id || in.ReportID == id {
			last := in.BuilderInput
			for _, later := range f.saved[i+1:] {
				if later.ReportID == id {
					last = later.BuilderInput
				}
			}
			return last, nil
		}
	}
	return nil, &reports.Error{Code: "NOT_FOUND", Message: "Report does not exist in this project."}
}

func (f *fakeSaver) Share(_ context.Context, _, id string) (reports.Metadata, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.shared = append(f.shared, id)
	return reports.Metadata{ID: id, ShareToken: ptr("token-" + id)}, nil
}

func newService(search *fakeSearch, saver *fakeSaver) *Service {
	snap := fullSnapshot()
	return &Service{
		Store:  fakeStore{project: snap.Project, audit: snap.Audit, links: snap.Backlinks},
		Search: search, Site: &fakeSite{err: ErrNotConnected}, Rankings: fakeRanks{data: snap.Rankings},
		Reports: saver, Now: func() time.Time { return fixedNow },
		Branding: func(context.Context, string) (branding.Branding, bool, error) {
			return branding.Branding{BrandName: "Agency", AccentColor: "#7c3aed"}, true, nil
		},
	}
}

func searchLayout() Layout {
	return Layout{Pages: []LayoutPage{{ID: "p", Title: "Search", Widgets: []Widget{
		widget("summary", WidgetSummary, WidgetOptions{}), widget("kpis", WidgetGSCKPIs, WidgetOptions{}),
		widget("visits", WidgetGA4KPIs, WidgetOptions{}), widget("ranks", WidgetRankKeywords, WidgetOptions{}),
	}}}}
}

func validInput() Input {
	return Input{Title: "Acme · October", PeriodDays: 28, Layout: searchLayout(), Share: true}
}

func TestGenerateSavesSharesAndExplainsEmptyWidgets(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{data: fullSearch()}, saver)
	got, err := svc.Generate(t.Context(), "org", "proj", Author{UserID: "u1", Name: "Toufiq"}, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(saver.saved) != 1 || len(saver.shared) != 1 || got.ShareToken == nil || *got.ShareToken != "token-r1" {
		t.Fatalf("saved=%d shared=%v result=%+v", len(saver.saved), saver.shared, got)
	}
	in := saver.saved[0]
	if in.ProjectID != "proj" || in.OrganizationID != "org" || in.CreatedByUserID != "u1" || in.CreatedBy != "Toufiq" || in.Skill == nil || *in.Skill != "Site report" {
		t.Fatalf("save input = %+v", in)
	}
	if !strings.Contains(in.HTML, "#7c3aed") || !strings.Contains(in.Summary, "Search clicks up") {
		t.Error("report must use the workspace accent and summarize highlights")
	}
	if len(got.Skipped) != 1 || got.Skipped[0].WidgetID != "visits" || !strings.Contains(got.Skipped[0].Reason, "not connected") {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

func TestGenerateShowsFailedSourceAsEmptyWidget(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{err: errors.New("google 503")}, saver)
	svc.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	got, err := svc.Generate(t.Context(), "org", "proj", Author{}, validInput())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(fmt.Sprint(got.Skipped), "Try again") || !strings.Contains(saver.saved[0].HTML, "Try again in a few minutes") {
		t.Errorf("skipped = %+v", got.Skipped)
	}
}

func TestPreviewReusesReadsButRetriesFailures(t *testing.T) {
	search := &fakeSearch{data: fullSearch()}
	search.failsFirst.Store(true)
	svc := newService(search, &fakeSaver{})
	svc.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	in := validInput()
	for range 3 {
		if _, err := svc.Preview(t.Context(), "org", "proj", in); err != nil {
			t.Fatal(err)
		}
	}
	// The failed first read is retried; the good second read is reused.
	if search.calls.Load() != 2 {
		t.Fatalf("Search Console read %d times for 3 previews", search.calls.Load())
	}
	svc.Now = func() time.Time { return fixedNow.Add(dataCacheTTL + time.Second) }
	if _, err := svc.Preview(t.Context(), "org", "proj", in); err != nil || search.calls.Load() != 3 {
		t.Fatalf("stale data must be read again: calls=%d err=%v", search.calls.Load(), err)
	}
	if _, err := svc.Preview(t.Context(), "other-org", "proj", in); err != nil || search.calls.Load() != 4 {
		t.Fatal("another workspace must never get this workspace's cached data")
	}
}

func TestChosenPagesReadOnceForAllWidgets(t *testing.T) {
	search := &fakeSearch{data: fullSearch(), pages: fullSnapshot().SearchPages}
	site := &fakeSite{data: fullSite()}
	svc := newService(search, &fakeSaver{})
	svc.Site = site
	in := validInput()
	in.Layout.Pages[0].Widgets = append(in.Layout.Pages[0].Widgets,
		widget("g1", WidgetGSCChosenPages, WidgetOptions{Items: []string{"/pricing"}}),
		widget("g2", WidgetGSCChosenPages, WidgetOptions{Items: []string{"/"}}),
		widget("a1", WidgetGA4ChosenPages, WidgetOptions{Items: []string{"/pricing"}, Metrics: []string{"sessions"}}),
		widget("a2", WidgetGA4ChosenPages, WidgetOptions{Items: []string{"/"}, Metrics: []string{"keyEvents", "sessions"}}),
	)
	got, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if search.pageCalls.Load() != 1 || site.pageCalls.Load() != 1 || fmt.Sprint(site.gotMetrics) != "[keyEvents sessions]" {
		t.Fatalf("page reads: search=%d analytics=%d metrics=%v", search.pageCalls.Load(), site.pageCalls.Load(), site.gotMetrics)
	}
	if !strings.Contains(got.HTML, "No visits started on this page in this period") {
		t.Error("a chosen page without visits must say so")
	}
}

func TestGenerateValidatesInput(t *testing.T) {
	tests := map[string]Input{
		"empty title": {Title: "  ", PeriodDays: 28, Layout: searchLayout()},
		"long title":  {Title: strings.Repeat("é", 121), PeriodDays: 28, Layout: searchLayout()},
		"bad period":  {Title: "x", PeriodDays: 30, Layout: searchLayout()},
		"no pages":    {Title: "x", PeriodDays: 28},
	}
	for name, in := range tests {
		t.Run(name, func(t *testing.T) {
			saver := &fakeSaver{}
			search := &fakeSearch{data: fullSearch()}
			_, err := newService(search, saver).Generate(t.Context(), "org", "proj", Author{}, in)
			if typed, ok := errors.AsType[*Error](err); !ok || typed.Code != "validation_error" {
				t.Fatalf("err = %v", err)
			}
			if search.calls.Load() != 0 || len(saver.saved) != 0 {
				t.Fatal("invalid input must not read sources or save")
			}
		})
	}
}

func TestGenerateDedupesDoubleClicks(t *testing.T) {
	saver := &fakeSaver{}
	search := &fakeSearch{data: fullSearch(), gate: make(chan struct{})}
	svc := newService(search, saver)
	var wg sync.WaitGroup
	results := make(chan Result, 8)
	for range 8 {
		wg.Go(func() {
			got, err := svc.Generate(t.Context(), "org", "proj", Author{}, validInput())
			if err != nil {
				t.Error(err)
			}
			results <- got
		})
	}
	time.Sleep(100 * time.Millisecond)
	close(search.gate)
	wg.Wait()
	close(results)
	if len(saver.saved) != 1 || search.calls.Load() != 1 {
		t.Fatalf("8 concurrent clicks saved %d reports and read search %d times", len(saver.saved), search.calls.Load())
	}
	for got := range results {
		if got.ReportID != "r1" {
			t.Fatalf("result = %+v", got)
		}
	}
}

func TestGenerateKeepsReportWhenShareFails(t *testing.T) {
	saver := &failingShare{}
	svc := newService(&fakeSearch{data: fullSearch()}, nil)
	svc.Reports = saver
	got, err := svc.Generate(t.Context(), "org", "proj", Author{}, validInput())
	if err != nil || got.ReportID != "r1" || got.ShareToken != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

type failingShare struct{ fakeSaver }

func (f *failingShare) Share(context.Context, string, string) (reports.Metadata, error) {
	return reports.Metadata{}, errors.New("db down")
}

func TestOptionsListTheProjectsOwnChoices(t *testing.T) {
	svc := newService(&fakeSearch{data: fullSearch()}, &fakeSaver{})
	svc.Site = &fakeSite{data: fullSite()}
	svc.AI = func(context.Context, string, string, time.Time) (*AIVisibility, error) { return fullAI(), nil }
	got, err := svc.Options(t.Context(), "org", "proj", Input{PeriodDays: 28})
	if err != nil {
		t.Fatal(err)
	}
	// Search Console's full URL and Analytics' path are one suggestion.
	if !slices.Contains(got.Pages, "/services/billing") || slices.ContainsFunc(got.Pages, func(p string) bool { return !strings.HasPrefix(p, "/") }) {
		t.Errorf("pages = %q", got.Pages)
	}
	if !strings.Contains(fmt.Sprint(got.Pages), "/pricing") || strings.Contains(fmt.Sprint(got.Pages), "(not set)") ||
		fmt.Sprint(got.Keywords) != "[medical billing rcm services billing audit coding company]" ||
		!strings.Contains(fmt.Sprint(got.Competitors), "rival.com") || len(got.Prompts) != 2 {
		t.Fatalf("options = %+v", got)
	}
	if got.Sources[SectionSearch] != "" || !strings.Contains(got.Sources[SectionAnalytics], "no traffic") {
		t.Errorf("sources = %+v", got.Sources)
	}
}

// --- handler ---

type fakeLayouts struct {
	mu    sync.Mutex
	items []SavedLayout
}

func (f *fakeLayouts) List(context.Context, string) ([]SavedLayout, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.items, nil
}

func (f *fakeLayouts) Save(_ context.Context, org, _ string, in SavedLayout) (SavedLayout, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	in.ID = org + "-layout"
	f.items = append(f.items, in)
	return in, nil
}

func (f *fakeLayouts) Delete(_ context.Context, _, id string) error {
	if id != "org-layout" {
		return &Error{Code: "layout_not_found", Message: "That report template no longer exists."}
	}
	return nil
}

func TestHandler(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{data: fullSearch()}, saver)
	mux := http.NewServeMux()
	identity := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(r.Context(), auth.User{ID: "u1", Name: " "})
			next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(ctx, "org")))
		})
	}
	Mount(mux, Deps{Service: svc, Layouts: &fakeLayouts{}, WithSession: identity, WithProjectAccess: func(h http.Handler) http.Handler { return h }})
	layout := `{"pages":[{"id":"p","title":"Search","widgets":[{"id":"k","type":"gsc_kpis","options":{}}]}]}`
	call := func(action, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/p1/reports/"+action, strings.NewReader(body)))
		return rec
	}
	tests := []struct {
		action, body string
		status       int
		want         string
	}{
		{"generate", `{"title":"A","periodDays":28,"layout":` + layout + `,"share":false}`, 200, `"reportId":"r1"`},
		{"generate", `{"title":"A","periodDays":28,"layout":` + layout + `,"extra":1}`, 400, "invalid_request"},
		{"generate", `{"title":"A"} {}`, 400, "invalid_request"},
		{"generate", `{"title":"","periodDays":28,"layout":` + layout + `}`, 400, "validation_error"},
		{"preview", `{"startDate":"2026-10-01","endDate":"2026-10-30","layout":` + layout + `}`, 200, "1 Oct 2026 – 30 Oct 2026"},
		{"options", `{"periodDays":28}`, 200, `"keywords":["medical billing"`},
		{"layouts/save", `{"name":"Monthly","layout":` + layout + `}`, 200, `"id":"org-layout"`},
		{"layouts/list", `{}`, 200, `"name":"Monthly"`},
		{"layouts/delete", `{"id":"someone-elses"}`, 404, "layout_not_found"},
	}
	for _, tt := range tests {
		rec := call(tt.action, tt.body)
		if rec.Code != tt.status || !strings.Contains(rec.Body.String(), tt.want) {
			t.Errorf("%s %s = %d %s", tt.action, tt.body, rec.Code, rec.Body)
		}
	}
	if len(saver.saved) != 1 || saver.saved[0].CreatedBy != "Workspace member" || saver.saved[0].ProjectID != "p1" || len(saver.shared) != 0 {
		t.Fatalf("saved = %+v shared = %v", saver.saved, saver.shared)
	}
	// The builder tells people to change the title, not to pass a reportId.
	saver.saveErr = reports.ErrTitleTaken
	if rec := call("generate", `{"title":"B","periodDays":7,"layout":`+layout+`}`); rec.Code != 400 ||
		!strings.Contains(rec.Body.String(), "Change the title") || strings.Contains(rec.Body.String(), "reportId") {
		t.Fatalf("duplicate title = %d %s", rec.Code, rec.Body)
	}
}

func TestGenerateDoesNotMergeSameTitleWithDifferentInputs(t *testing.T) {
	search := &fakeSearch{data: fullSearch(), gate: make(chan struct{})}
	svc := newService(search, &fakeSaver{})
	type outcome struct {
		report Result
		err    error
	}
	results := make(chan outcome, 2)
	var wg sync.WaitGroup
	for _, days := range []int{7, 90} {
		wg.Go(func() {
			input := validInput()
			input.PeriodDays = days
			report, err := svc.Generate(t.Context(), "org", "proj", Author{}, input)
			results <- outcome{report, err}
		})
	}
	deadline := time.Now().Add(2 * time.Second)
	for search.calls.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	close(search.gate)
	wg.Wait()
	first, second := <-results, <-results
	if first.err != nil || second.err != nil || first.report.ReportID == second.report.ReportID {
		t.Fatalf("different date windows returned %+v and %+v", first, second)
	}
}

func TestPreviewDescribesThePeriodInWords(t *testing.T) {
	svc := newService(&fakeSearch{data: fullSearch()}, &fakeSaver{})
	in := validInput()
	in.PeriodDays, in.StartDate, in.EndDate, in.Compare = 0, "2026-10-01", "2026-10-31", CompareMonth
	got, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Period.Label != "1 Oct 2026 – 31 Oct 2026" || got.Period.Compare != "compared with Sep 2026 (month on month)" {
		t.Fatalf("period = %+v", got.Period)
	}
}

func TestClientReportLeavesOutWidgetsWithoutDataButPreviewExplainsThem(t *testing.T) {
	saver := &fakeSaver{}
	svc := newService(&fakeSearch{data: fullSearch()}, saver)
	in := validInput()
	in.Layout.Pages = append(in.Layout.Pages, LayoutPage{ID: "ga", Title: "Website traffic", Widgets: []Widget{widget("ga-only", WidgetGA4Channels, WidgetOptions{})}})
	preview, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(preview.HTML, "Google Analytics is not connected") || !strings.Contains(preview.HTML, "Website traffic") {
		t.Error("the builder preview must say why a widget is empty")
	}
	got, err := svc.Generate(t.Context(), "org", "proj", Author{}, in)
	if err != nil {
		t.Fatal(err)
	}
	html := saver.saved[0].HTML
	if strings.Contains(html, "not connected") || strings.Contains(html, "Website traffic") {
		t.Error("the client report must leave out widgets and pages with no data")
	}
	if len(got.Skipped) != 2 {
		t.Errorf("the author still learns what was left out: %+v", got.Skipped)
	}
}

func TestPreviewWithCustomComparisonNamesBothWindows(t *testing.T) {
	svc := newService(&fakeSearch{data: fullSearch()}, &fakeSaver{})
	in := validInput()
	in.PeriodDays, in.StartDate, in.EndDate = 0, "2026-10-01", "2026-10-31"
	in.Compare, in.CompareStartDate, in.CompareEndDate = CompareCustom, "2026-09-01", "2026-09-30"
	got, err := svc.Preview(t.Context(), "org", "proj", in)
	if err != nil {
		t.Fatal(err)
	}
	if got.Period.Compare != "compared with Sep 2026 (custom dates)" {
		t.Fatalf("period = %+v", got.Period)
	}
	in.CompareStartDate, in.CompareEndDate = "2026-09-20", "2026-10-05" // overlaps the report period
	if _, err := svc.Preview(t.Context(), "org", "proj", in); err == nil || !strings.Contains(err.Error(), "must end before the report period starts") {
		t.Fatalf("overlap err = %v", err)
	}
}
