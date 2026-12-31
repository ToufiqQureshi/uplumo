package ga4

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// pagesGSC answers page reads and keyword+page reads separately.
type pagesGSC struct {
	mu        sync.Mutex
	requests  []gsc.SearchRequest
	pages     []gsc.SearchRow
	queryRows []gsc.SearchRow
	err       error
}

func (c *pagesGSC) QuerySearchAnalytics(_ context.Context, _ string, request gsc.SearchRequest) ([]gsc.SearchRow, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.requests = append(c.requests, request)
	if c.err != nil {
		return nil, c.err
	}
	if len(request.Dimensions) == 2 {
		return c.queryRows, nil
	}
	return c.pages, nil
}

func pagesConsole(client *pagesGSC) *gsc.Service {
	return &gsc.Service{Connections: opportunityGSCStorage{connection: gsc.Connection{SiteURL: "sc-domain:example.test"}},
		NewClient: func(string, string) gsc.SearchClient { return client }}
}

func landingAnswer(rows ...ProviderRow) *explorerGoogle {
	return &explorerGoogle{answer: func(r google.APIRequest) (any, error) {
		if !strings.HasSuffix(r.URL, "properties/123:runReport") {
			return nil, errors.New("unexpected call " + r.URL)
		}
		return ProviderResponse{DimensionHeaders: headers("hostName", "landingPage"),
			MetricHeaders: headers("sessions", "activeUsers", "engagedSessions", "engagementRate", "keyEvents", "sessionKeyEventRate", "transactions", "purchaseRevenue"),
			Rows:          rows, RowCount: len(rows)}, nil
	}}
}

func landingRow(host, page, sessions, engagement, keyEvents, keyRate string) ProviderRow {
	return ProviderRow{DimensionValues: vals(host, page), MetricValues: vals(sessions, "0", "0", engagement, keyEvents, keyRate, "0", "0")}
}

func TestSearchPagesJoinsKeywordsPagesAndVisitsInThreeReads(t *testing.T) {
	console := &pagesGSC{
		pages: []gsc.SearchRow{
			{Keys: []string{"https://example.test/pricing"}, Clicks: 120, Impressions: 3000, Position: 6.2},
			{Keys: []string{"https://example.test/blog/ünïcode/"}, Clicks: 300, Impressions: 9000, Position: 3.1},
			{Keys: []string{"https://example.test/not-tagged"}, Clicks: 40, Impressions: 900, Position: 9},
			{Keys: []string{"https://example.test/no-clicks"}, Clicks: 0, Impressions: 500, Position: 30},
		},
		queryRows: []gsc.SearchRow{
			{Keys: []string{"uplumo price", "https://example.test/pricing"}, Clicks: 50},
			{Keys: []string{"seo tool cost", "https://example.test/pricing"}, Clicks: 70},
			{Keys: []string{"cheap seo", "https://example.test/pricing"}, Clicks: 10},
			{Keys: []string{"seo pricing", "https://example.test/pricing"}, Clicks: 20},
			{Keys: []string{"zero click", "https://example.test/pricing"}, Clicks: 0},
		},
	}
	// The pricing page comes back under two host spellings: its visits add up
	// and its rates are weighted by sessions.
	g := landingAnswer(
		landingRow("example.test", "/pricing", "100", "0.5", "0", "0"),
		landingRow("EXAMPLE.test", "/pricing/", "300", "0.9", "0", "0"),
		landingRow("example.test", "/blog/%C3%BCn%C3%AFcode/", "250", "0.7", "25", "0.1"),
	)
	got, err := explorerService(g).GetSearchPages(context.Background(), pagesConsole(console), "org-1", "project-1", ExplorerDates{})
	if err != nil {
		t.Fatal(err)
	}
	if len(console.requests) != 2 || len(g.requests) != 1 {
		t.Fatalf("reads: Search Console %d, Analytics %d; want 2 and 1", len(console.requests), len(g.requests))
	}
	// 22 Nov noon UTC is 22 Nov in Los Angeles; Search Console's latest full
	// day is 3 days back. Both sources read the same 28 days.
	want := DateRange{StartDate: "2026-10-23", EndDate: "2026-11-19"}
	if got.Range != want {
		t.Fatalf("range = %#v, want %#v", got.Range, want)
	}
	for _, r := range console.requests {
		if r.StartDate != want.StartDate || r.EndDate != want.EndDate {
			t.Fatalf("Search Console read %#v", r)
		}
	}
	report := g.requests[0].Body.(APIRequest)
	if report.DateRanges[0].StartDate != want.StartDate || report.DateRanges[0].EndDate != want.EndDate || report.DimensionFilter == nil {
		t.Fatalf("Analytics read %#v", report)
	}
	filter, err := json.Marshal(report.DimensionFilter)
	if err != nil || !strings.Contains(string(filter), `"fieldName":"sessionSource","stringFilter":{"matchType":"EXACT","value":"google"}`) {
		t.Fatalf("Analytics filter = %s, want Google as the source (%v)", filter, err)
	}
	if len(got.Pages) != 3 || got.Matched != 2 {
		t.Fatalf("pages = %#v, matched %d", got.Pages, got.Matched)
	}
	blog, pricing, untagged := got.Pages[0], got.Pages[1], got.Pages[2]
	if blog.Clicks != 300 || blog.Visits == nil || blog.Visits.KeyEvents != 25 || len(blog.TopQueries) != 0 {
		t.Fatalf("blog = %#v", blog)
	}
	if pricing.Visits == nil || pricing.Visits.Sessions != 400 || pricing.Visits.EngagementRate != 0.8 {
		t.Fatalf("pricing visits = %#v", pricing.Visits)
	}
	queries := []string{}
	for _, q := range pricing.TopQueries {
		queries = append(queries, q.Query)
	}
	if strings.Join(queries, ",") != "seo tool cost,uplumo price,seo pricing" {
		t.Fatalf("top queries = %v", queries)
	}
	if untagged.Visits != nil {
		t.Fatalf("a page Analytics never saw has visits: %#v", untagged.Visits)
	}
}

func TestSearchPagesKeepsTheTopFiftyByClicks(t *testing.T) {
	console := &pagesGSC{}
	for i := range 70 {
		console.pages = append(console.pages, gsc.SearchRow{Keys: []string{"https://example.test/p" + string(rune('a'+i%26)) + strings.Repeat("x", i/26)}, Clicks: float64(i + 1)})
	}
	got, err := explorerService(landingAnswer()).GetSearchPages(context.Background(), pagesConsole(console), "org-1", "project-1", ExplorerDates{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Pages) != 50 || got.Pages[0].Clicks != 70 || got.Pages[49].Clicks != 21 || got.Matched != 0 {
		t.Fatalf("pages = %d, first %v, last %v", len(got.Pages), got.Pages[0].Clicks, got.Pages[len(got.Pages)-1].Clicks)
	}
}

func TestSearchPagesEndsAtSearchConsolesLatestDay(t *testing.T) {
	cases := []struct {
		name  string
		dates ExplorerDates
		want  DateRange
	}{
		{"period ending yesterday is cut back", ExplorerDates{StartDate: "2026-11-01", EndDate: "2026-11-21"}, DateRange{StartDate: "2026-11-01", EndDate: "2026-11-19"}},
		{"older period is kept", ExplorerDates{StartDate: "2026-09-01", EndDate: "2026-09-30"}, DateRange{StartDate: "2026-09-01", EndDate: "2026-09-30"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := explorerService(landingAnswer()).GetSearchPages(context.Background(), pagesConsole(&pagesGSC{}), "org-1", "project-1", tc.dates)
			if err != nil {
				t.Fatal(err)
			}
			if got.Range != tc.want || got.Pages == nil {
				t.Fatalf("got %#v", got)
			}
		})
	}
}

func TestSearchPagesErrorsReadNothingMore(t *testing.T) {
	cases := []struct {
		name                  string
		service               *Service
		console               *pagesGSC
		dates                 ExplorerDates
		code                  string
		consoleReads, gaReads int
	}{
		{"only Search Console's missing days", explorerService(landingAnswer()), &pagesGSC{}, ExplorerDates{StartDate: "2026-11-20", EndDate: "2026-11-21"}, "validation_error", 0, 0},
		{"Analytics not connected", &Service{Connections: testConnections{err: ErrConnectionNotFound}}, &pagesGSC{}, ExplorerDates{}, "ga4_not_connected", 0, 0},
		{"Search Console revoked", explorerService(landingAnswer()), &pagesGSC{err: google.ErrGrantUnavailable}, ExplorerDates{}, "gsc_reconnect_required", 1, 0},
		{"Search Console rate limited", explorerService(landingAnswer()), &pagesGSC{err: google.APIError{Status: 429}}, ExplorerDates{}, "gsc_rate_limited", 1, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tc.service.GetSearchPages(context.Background(), pagesConsole(tc.console), "org-1", "project-1", tc.dates)
			if code := reportCode(t, err); code != tc.code {
				t.Fatalf("code = %s, want %s", code, tc.code)
			}
			gaReads := 0
			if g, ok := tc.service.Google.(*explorerGoogle); ok {
				gaReads = len(g.requests)
			}
			if len(tc.console.requests) != tc.consoleReads || gaReads != tc.gaReads {
				t.Fatalf("reads: Search Console %d, Analytics %d", len(tc.console.requests), gaReads)
			}
		})
	}
	if _, err := explorerService(landingAnswer()).GetSearchPages(context.Background(), nil, "org-1", "project-1", ExplorerDates{}); reportCode(t, err) != "gsc_unavailable" {
		t.Fatalf("err = %v", err)
	}
}

func TestSearchPagesRoute(t *testing.T) {
	withUser := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), auth.User{ID: "owner-1"})))
		})
	}
	withOrg := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(r.Context(), "org-1")))
		})
	}
	pass := func(next http.Handler) http.Handler { return next }
	cases := []struct {
		name, body string
		access     func(http.Handler) http.Handler
		status     int
	}{
		{"ok", `{}`, withOrg, http.StatusOK},
		{"unknown field", `{"limit":5}`, withOrg, http.StatusBadRequest},
		{"bad date", `{"startDate":"2026-02-30","endDate":"2026-03-01"}`, withOrg, http.StatusBadRequest},
		{"no project organization", `{}`, pass, http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mux := http.NewServeMux()
			Mount(mux, Deps{Logger: slog.New(slog.DiscardHandler), Service: explorerService(landingAnswer()), SearchConsole: pagesConsole(&pagesGSC{}), WithSession: withUser, WithProjectAccess: tc.access})
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/project-1/ga4/explorer/search-pages", strings.NewReader(tc.body)))
			if recorder.Code != tc.status {
				body, _ := io.ReadAll(recorder.Body)
				t.Fatalf("status = %d %s", recorder.Code, body)
			}
		})
	}
}
