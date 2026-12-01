package sitereport

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

type fakeConnections struct{ err error }

func (f fakeConnections) GetByProjectID(context.Context, string, string) (gsc.Connection, error) {
	return gsc.Connection{SiteURL: "sc-domain:example.com", ConnectedByUserID: "u"}, f.err
}

// fakeGoogle answers Search Console by dimension and counts every read.
type fakeGoogle struct {
	mu       sync.Mutex
	requests []gsc.SearchRequest
	// emptyBefore answers nothing for ranges that end before this day, like
	// a site that was not in Search yet.
	emptyBefore string
	// baseEnd is the last day of the comparison window: its rows differ, so a
	// test can tell the two windows apart.
	baseEnd string
}

func (f *fakeGoogle) QuerySearchAnalytics(_ context.Context, _ string, r gsc.SearchRequest) ([]gsc.SearchRow, error) {
	f.mu.Lock()
	f.requests = append(f.requests, r)
	f.mu.Unlock()
	if r.EndDate < f.emptyBefore {
		return nil, nil
	}
	switch {
	case slices.Equal(r.Dimensions, []string{"date"}):
		return []gsc.SearchRow{{Keys: []string{r.EndDate}, Clicks: 10, Impressions: 100, Position: 8}, {Keys: []string{r.StartDate}, Clicks: 5, Impressions: 50, Position: 9}}, nil
	case slices.Equal(r.Dimensions, []string{"query"}) && r.EndDate == f.baseEnd:
		return []gsc.SearchRow{{Keys: []string{"big"}, Clicks: 3, Impressions: 40}, {Keys: []string{"gone"}, Clicks: 6, Impressions: 80}}, nil
	case slices.Equal(r.Dimensions, []string{"page"}) && r.EndDate == f.baseEnd:
		return []gsc.SearchRow{{Keys: []string{"https://example.com/"}, Clicks: 4, Impressions: 60}, {Keys: []string{"https://example.com/old"}, Clicks: 8, Impressions: 90}}, nil
	case slices.Equal(r.Dimensions, []string{"country"}) && r.EndDate == f.baseEnd:
		return []gsc.SearchRow{{Keys: []string{"usa"}, Clicks: 2, Impressions: 20}}, nil
	case slices.Equal(r.Dimensions, []string{"country"}):
		return []gsc.SearchRow{{Keys: []string{"usa"}, Clicks: 7, Impressions: 70}}, nil
	case slices.Equal(r.Dimensions, []string{"query"}):
		return []gsc.SearchRow{{Keys: []string{"small"}, Clicks: 1, Impressions: 200}, {Keys: []string{"big"}, Clicks: 9, Impressions: 90}, {Keys: []string{""}, Clicks: 99}}, nil
	case slices.Equal(r.Dimensions, []string{"page"}):
		return []gsc.SearchRow{{Keys: []string{"https://example.com/"}, Clicks: 15, Impressions: 150}}, nil
	case slices.Equal(r.Dimensions, []string{"query", "page"}):
		return []gsc.SearchRow{{Keys: []string{"near", "https://example.com/n"}, Impressions: 400, Position: 7}, {Keys: []string{"top", "https://example.com/"}, Impressions: 900, Position: 1.2}, {Keys: []string{"far", "https://example.com/f"}, Impressions: 50, Position: 45}}, nil
	}
	return nil, nil
}

// One report makes exactly 13 free Search Console reads: 8 for the
// performance numbers (both windows), this period's pages and searches, and
// the comparison window's pages, searches and countries.
func TestGSCSourceReadsThirteenFreeRequestsAndSendsTheComparisonWindow(t *testing.T) {
	now := time.Date(2026, 11, 6, 9, 30, 0, 0, time.UTC)
	p, err := resolvePeriod(Input{StartDate: "2026-10-01", EndDate: "2026-10-31", Compare: CompareMonth}, now)
	if err != nil {
		t.Fatal(err)
	}
	google := &fakeGoogle{baseEnd: "2026-09-30"}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return now }}
	got, err := GSC{Service: svc}.Search(t.Context(), "o", "p", p)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(google.requests); n != 13 {
		t.Fatalf("one report made %d Search Console reads, want 13", n)
	}
	baseReads := map[string]int{}
	for _, r := range google.requests {
		if r.EndDate > p.End.Format(day) {
			t.Errorf("read past the final-data day: %+v", r)
		}
		if r.StartDate == "2026-08-31" {
			t.Errorf("the equal-length window (31 Aug) was read, not September: %+v", r)
		}
		if r.StartDate == "2026-09-01" && r.EndDate == "2026-09-30" {
			baseReads[r.Dimensions[0]]++
		}
	}
	for _, dimension := range []string{"date", "page", "query", "country"} {
		if baseReads[dimension] == 0 {
			t.Errorf("September %s was not read: %v", dimension, baseReads)
		}
	}
	if got.Current.Clicks != 15 || !got.HasPrevious || got.Daily[0].Date != p.Start.Format(day) || len(got.PrevDaily) != 30 {
		t.Errorf("totals/daily = %+v daily=%d prev=%d", got.Current, len(got.Daily), len(got.PrevDaily))
	}
	if len(got.TopQueries) != 2 || got.TopQueries[0].Key != "big" || len(got.TopPages) != 1 {
		t.Errorf("top rows = %+v %+v", got.TopQueries, got.TopPages)
	}
	// Every row carries its value in September; a row September did not have has none.
	if big := got.TopQueries[0]; big.Prev == nil || big.Prev.Clicks != 3 {
		t.Errorf("big query in the base window = %+v", big.Prev)
	}
	if small := got.TopQueries[1]; small.Prev != nil {
		t.Errorf("a query September did not have must be new: %+v", small.Prev)
	}
	if page := got.TopPages[0]; page.Prev == nil || page.Prev.Clicks != 4 {
		t.Errorf("page in the base window = %+v", page.Prev)
	}
	if len(got.Countries) != 1 || got.Countries[0].Prev == nil || got.Countries[0].Prev.Clicks != 2 {
		t.Errorf("countries = %+v", got.Countries)
	}
	if len(got.PageGains) != 1 || got.PageGains[0].Clicks-got.PageGains[0].PrevClicks != 11 || len(got.PageLosses) != 1 || got.PageLosses[0].Key != "https://example.com/old" {
		t.Errorf("page movers = %+v / %+v", got.PageGains, got.PageLosses)
	}
	for _, g := range got.Gains {
		if g.Key == "" {
			t.Errorf("a rising search with no text: %+v", got.Gains)
		}
	}
	if len(got.Opportunities) != 1 || got.Opportunities[0].Query != "near" {
		t.Errorf("opportunities are the striking-distance rows: %+v", got.Opportunities)
	}
}

// With no comparison window the extra reads are not made.
func TestGSCSourceSkipsComparisonReadsWhenThereIsNothingToCompare(t *testing.T) {
	google := &fakeGoogle{emptyBefore: "2026-10-07"}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return fixedNow }}
	got, err := GSC{Service: svc}.Search(t.Context(), "o", "p", periodFor(fixedNow, 28))
	if err != nil {
		t.Fatal(err)
	}
	if got.HasPrevious || got.PrevDaily != nil || len(google.requests) != 8+2 {
		t.Fatalf("HasPrevious=%v prev=%v reads=%d", got.HasPrevious, got.PrevDaily, len(google.requests))
	}
}

func TestGSCSourceReportsNotConnected(t *testing.T) {
	svc := &gsc.Service{Connections: fakeConnections{err: gsc.ErrConnectionNotFound}, NewClient: func(string, string) gsc.SearchClient { return &fakeGoogle{} }, Now: func() time.Time { return fixedNow }}
	if _, err := (GSC{Service: svc}).Search(t.Context(), "o", "p", periodFor(fixedNow, 7)); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("err = %v", err)
	}
	if _, err := (GSC{}).Search(t.Context(), "o", "p", periodFor(fixedNow, 7)); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("nil service err = %v", err)
	}
	if _, err := (GA4{}).Site(t.Context(), "p", periodFor(fixedNow, 7)); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("nil analytics err = %v", err)
	}
	if _, err := (GA4{Service: &ga4.Service{Connections: ga4MissingConnection{}}}).Pages(t.Context(), "p", periodFor(fixedNow, 7), []string{"sessions"}); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("unconnected analytics err = %v", err)
	}
	if got, err := (RankTracking{}).Rankings(t.Context(), "p", "example.com", periodFor(fixedNow, 7), time.Time{}); got != nil || err != nil {
		t.Fatalf("nil rank tracking = %v, %v", got, err)
	}
}

type ga4MissingConnection struct{}

func (ga4MissingConnection) GetByProjectID(context.Context, string) (ga4.Connection, error) {
	return ga4.Connection{}, ga4.ErrConnectionNotFound
}

func TestGSCPageRowsReadBothPeriodsOnce(t *testing.T) {
	google := &fakeGoogle{}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return fixedNow }}
	p := periodFor(fixedNow, 28)
	got, err := GSC{Service: svc}.PageRows(t.Context(), "o", "p", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(google.requests) != 2 || google.requests[1].EndDate != p.PrevEnd.Format(day) {
		t.Fatalf("page reads = %+v", google.requests)
	}
	if len(got.Current) != 1 || got.Current[0].Key != "https://example.com/" || len(got.Previous) != 1 {
		t.Fatalf("rows = %+v", got)
	}
}

func TestFillDaysDrawsEveryDayOfThePeriod(t *testing.T) {
	p := periodFor(fixedNow, 7)
	third := p.Start.AddDate(0, 0, 2).Format(day)
	got := fillDays(p, []TrafficDay{{Date: p.End.Format(day), Sessions: 3}, {Date: third, Sessions: 1}},
		func(d TrafficDay) string { return d.Date }, func(date string) TrafficDay { return TrafficDay{Date: date} })
	if len(got) != 7 || got[0].Date != p.Start.Format(day) || got[6].Date != p.End.Format(day) {
		t.Fatalf("days = %+v", got)
	}
	if got[2].Sessions != 1 || got[6].Sessions != 3 || got[1].Sessions != 0 {
		t.Errorf("values moved or missing days were not zero: %+v", got)
	}
	if empty := fillDays(p, nil, func(d TrafficDay) string { return d.Date }, func(date string) TrafficDay { return TrafficDay{Date: date} }); len(empty) != 7 {
		t.Errorf("no rows gives %d days", len(empty))
	}
}

func TestGSCSourceFillsMissingDays(t *testing.T) {
	google := &fakeGoogle{}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return fixedNow }}
	got, err := GSC{Service: svc}.Search(t.Context(), "o", "p", periodFor(fixedNow, 28))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Daily) != 28 || got.Daily[1].Clicks != 0 || got.Daily[27].Clicks != 10 {
		t.Errorf("daily = %d rows %+v", len(got.Daily), got.Daily)
	}
}

func TestGSCSourceHasNoComparisonWhenThePreviousPeriodIsEmpty(t *testing.T) {
	p := periodFor(fixedNow, 28)
	google := &fakeGoogle{emptyBefore: p.Start.Format(day)}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return fixedNow }}
	got, err := GSC{Service: svc}.Search(t.Context(), "o", "p", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.HasPrevious || got.Current.Clicks != 15 || len(got.Gains) != 0 {
		t.Errorf("a previous period with no data must not show \"was 0\": %+v", got)
	}
}

// ga4Fake answers Google Analytics batch calls: the overview first, then the
// earlier landing pages.
type ga4Fake struct {
	mu    sync.Mutex
	calls []map[string]any
}

type ga4Conn struct{}

func (ga4Conn) GetByProjectID(context.Context, string) (ga4.Connection, error) {
	return ga4.Connection{PropertyID: "properties/123", PropertyTimeZone: "UTC", ConnectedByUserID: "u"}, nil
}

func ga4Report(dims, metrics []string, rows ...[]string) ga4.ProviderResponse {
	r := ga4.ProviderResponse{}
	for _, d := range dims {
		r.DimensionHeaders = append(r.DimensionHeaders, ga4.Name{Name: d})
	}
	for _, m := range metrics {
		r.MetricHeaders = append(r.MetricHeaders, ga4.Name{Name: m})
	}
	for _, row := range rows {
		var pr ga4.ProviderRow
		for i, v := range row {
			if i < len(dims) {
				pr.DimensionValues = append(pr.DimensionValues, ga4.Value{Value: v})
			} else {
				pr.MetricValues = append(pr.MetricValues, ga4.Value{Value: v})
			}
		}
		r.Rows = append(r.Rows, pr)
	}
	return r
}

func (g *ga4Fake) DoJSON(_ context.Context, r google.APIRequest) error {
	raw, err := json.Marshal(r.Body)
	if err != nil {
		return err
	}
	var body map[string]any
	if err := json.Unmarshal(raw, &body); err != nil {
		return err
	}
	g.mu.Lock()
	g.calls = append(g.calls, body)
	n := len(g.calls)
	g.mu.Unlock()
	landing := []string{"sessions", "bounceRate", "averageSessionDuration", "keyEvents"}
	var reports []ga4.ProviderResponse
	if n == 1 {
		totals := []string{"totalUsers", "newUsers", "activeUsers", "sessions", "engagedSessions", "bounceRate", "averageSessionDuration", "screenPageViews", "keyEvents", "totalRevenue"}
		reports = []ga4.ProviderResponse{
			ga4Report([]string{"dateRange"}, totals, []string{"current", "1", "1", "1", "60", "1", "0.5", "1", "1", "0", "0"}, []string{"previous", "1", "1", "1", "40", "1", "0.5", "1", "1", "0", "0"}),
			ga4Report([]string{"date"}, []string{"activeUsers", "newUsers", "sessions"}),
			ga4Report([]string{"newVsReturning", "dateRange"}, []string{"activeUsers", "sessions", "engagementRate", "keyEvents"}),
			ga4Report([]string{"date", "sessionDefaultChannelGroup", "dateRange"}, []string{"sessions", "engagedSessions", "keyEvents"}),
			ga4Report([]string{"landingPage"}, landing, []string{"/pricing", "50", "0.4", "30", "1"}, []string{"/new", "10", "0.4", "30", "0"}),
		}
	} else {
		reports = []ga4.ProviderResponse{ga4Report([]string{"landingPage"}, landing, []string{"/pricing", "20", "0.5", "20", "0"})}
	}
	out, err := json.Marshal(map[string]any{"reports": reports})
	if err != nil {
		return err
	}
	return json.Unmarshal(out, r.Response)
}

func TestGA4SiteReadsEarlierLandingPagesForExactlyTheListedPages(t *testing.T) {
	g := &ga4Fake{}
	src := GA4{Service: &ga4.Service{Connections: ga4Conn{}, Google: g, Now: func() time.Time { return fixedNow }}}
	p, err := resolvePeriod(Input{StartDate: "2026-10-01", EndDate: "2026-10-31", Compare: CompareMonth}, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	site, err := src.Site(t.Context(), "p", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.calls) != 2 {
		t.Fatalf("Google Analytics calls = %d, want 2 free reads", len(g.calls))
	}
	second, _ := json.Marshal(g.calls[1])
	for _, want := range []string{`"startDate":"2026-09-01"`, `"endDate":"2026-09-30"`, `"values":["/new","/pricing"]`} {
		if !strings.Contains(string(second), want) {
			t.Errorf("earlier landing read is missing %s: %s", want, second)
		}
	}
	if len(site.PrevLandingPages) != 1 || site.PrevLandingPages[0]["sessions"] != 20.0 {
		t.Fatalf("earlier landing pages = %#v", site.PrevLandingPages)
	}
	// /new had no visits in September: no row, so it reads as a new page.
	gain, _ := biggestMoves(site.LandingPages, site.PrevLandingPages, "landingPage", "sessions", true)
	if gain.key != "/pricing" || gain.before != 20 || gain.after != 50 {
		t.Errorf("biggest gain = %+v", gain)
	}
}

// A custom comparison costs the same 13 free reads: the earlier window only
// has other dates.
func TestGSCSourceReadsExactlyTheCustomComparisonDates(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 30, 0, 0, time.UTC)
	p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareCustom, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, now)
	if err != nil {
		t.Fatal(err)
	}
	google := &fakeGoogle{baseEnd: "2026-10-31"}
	svc := &gsc.Service{Connections: fakeConnections{}, NewClient: func(string, string) gsc.SearchClient { return google }, Now: func() time.Time { return now }}
	got, err := GSC{Service: svc}.Search(t.Context(), "o", "p", p)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(google.requests); n != 13 {
		t.Fatalf("one report made %d Search Console reads, want 13", n)
	}
	windows := map[string]int{}
	for _, r := range google.requests {
		windows[r.StartDate+" "+r.EndDate]++
	}
	for window := range windows {
		if window != "2026-11-01 2026-11-30" && window != "2026-10-01 2026-10-31" {
			t.Errorf("read an unexpected window %s: %v", window, windows)
		}
	}
	if windows["2026-10-01 2026-10-31"] < 4 || len(got.PrevDaily) != 31 {
		t.Errorf("October reads = %v, previous days = %d", windows, len(got.PrevDaily))
	}
}
