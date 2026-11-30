package sitereport

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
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
