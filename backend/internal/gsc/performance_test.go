package gsc

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

type performanceConnectionStub struct{ connection Connection }

func (s performanceConnectionStub) GetByProjectID(context.Context, string, string) (Connection, error) {
	return s.connection, nil
}

type performanceClientStub struct {
	mu       sync.Mutex
	requests []SearchRequest
	rows     []SearchRow
	err      error
}

func (s *performanceClientStub) QuerySearchAnalytics(_ context.Context, _ string, request SearchRequest) ([]SearchRow, error) {
	s.mu.Lock()
	s.requests = append(s.requests, request)
	s.mu.Unlock()
	return s.rows, s.err
}

func (s *performanceClientStub) requestSnapshot() []SearchRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SearchRequest(nil), s.requests...)
}

func TestResolveDateRangePresetsAndFloor(t *testing.T) {
	today := time.Date(2026, time.May, 28, 22, 0, 0, 0, time.FixedZone("offset", 7*60*60))
	tests := []struct {
		name  string
		input PerformanceInput
		start string
		end   string
	}{
		{name: "default 28 days stops before data lag", input: PerformanceInput{}, start: "2026-04-28", end: "2026-05-25"},
		{name: "three months clamps month end", input: PerformanceInput{DateRange: last3Months}, start: "2026-02-26", end: "2026-05-25"},
		{name: "seven days is exactly seven days", input: PerformanceInput{DateRange: last7Days}, start: "2026-05-19", end: "2026-05-25"},
		{name: "twelve months starts the day after the shifted date", input: PerformanceInput{DateRange: last12Months}, start: "2025-05-26", end: "2026-05-25"},
		{name: "sixteen months is held at the history floor", input: PerformanceInput{DateRange: last16Months}, start: "2025-01-28", end: "2026-05-25"},
		{name: "explicit start respects history floor", input: PerformanceInput{StartDate: "2020-01-01", EndDate: "2026-05-25"}, start: "2025-01-28", end: "2026-05-25"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := resolveDateRange(test.input, today)
			if err != nil {
				t.Fatal(err)
			}
			if got.StartDate != test.start || got.EndDate != test.end {
				t.Fatalf("range = %+v, want %s..%s", got, test.start, test.end)
			}
		})
	}
}

func TestGetPageRowsBuildsBoundedFinalWebPageRequest(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"https://example.test/"}, Clicks: 2}}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }}
	connection, rows, err := service.GetPageRows(context.Background(), "org-1", "project-1", "2026-01-01", "2026-01-28")
	if err != nil {
		t.Fatal(err)
	}
	requests := client.requestSnapshot()
	if connection.SiteURL != "https://example.test/" || len(rows) != 1 || len(requests) != 1 {
		t.Fatalf("connection=%+v rows=%+v requests=%+v", connection, rows, requests)
	}
	request := requests[0]
	if request.StartDate != "2026-01-01" || request.EndDate != "2026-01-28" || request.RowLimit != 1000 || request.DataState != "final" || request.Type != "web" || len(request.Dimensions) != 1 || request.Dimensions[0] != "page" {
		t.Fatalf("query request = %+v", request)
	}
	if _, _, err := service.GetPageRows(context.Background(), "org-1", "project-1", "2026-02-01", "2026-01-01"); err == nil {
		t.Fatal("reversed date range was accepted")
	}
	if len(client.requestSnapshot()) != 1 {
		t.Fatal("invalid dates reached Search Console")
	}
}

func TestGetMCPPerformanceFiltersPaginatesAndPreservesRequest(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{
		{Keys: []string{"ignored"}, Clicks: 1, Impressions: 10, CTR: 0.1, Position: 2.25},
		{Keys: []string{"kept-1"}, Clicks: 2, Impressions: 100, CTR: 0.12555, Position: 5.25},
		{Keys: []string{"kept-2"}, Clicks: 3, Impressions: 200, CTR: 0.15, Position: 9.95},
	}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }, Now: func() time.Time { return time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC) }}
	limit, offset, minimum := 1, 2, 50
	position := 5.0
	result, err := service.GetMCPPerformance(context.Background(), "org-1", "project-1", MCPPerformanceInput{
		Dimensions: []string{"query"}, DateRange: "last_7_days", Filters: []DimensionFilter{{Dimension: "page", Expression: "https://example.test/blog"}},
		RowLimit: &limit, StartRow: &offset, MinImpressions: &minimum, MinPosition: &position,
	})
	if err != nil {
		t.Fatal(err)
	}
	request := client.requestSnapshot()[0]
	if request.RowLimit != 1000 || request.StartRow != 2 || request.Type != "web" || request.DataState != "all" || request.DimensionFilterGroups[0].Filters[0].Operator != "equals" {
		t.Fatalf("provider request = %+v", request)
	}
	rows := result["rows"].([]map[string]any)
	if len(rows) != 1 || rows[0]["keys"].([]string)[0] != "kept-1" || rows[0]["ctr"] != 0.1256 || rows[0]["position"] != 5.3 {
		t.Fatalf("rows = %#v", rows)
	}
	if result["hasMore"] != true || result["nextStartRow"] != 4 {
		t.Fatalf("pagination = hasMore:%v nextStartRow:%v", result["hasMore"], result["nextStartRow"])
	}
}

func TestGetMCPPerformanceRejectsInvalidDimensionsBeforeProviderCall(t *testing.T) {
	client := &performanceClientStub{}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }}
	_, err := service.GetMCPPerformance(context.Background(), "org-1", "project-1", MCPPerformanceInput{Dimensions: []string{"searchAppearance", "query"}})
	if err == nil || len(client.requestSnapshot()) != 0 {
		t.Fatalf("err = %v, provider requests = %d; want validation error before I/O", err, len(client.requestSnapshot()))
	}
}

func TestValidatePerformanceInputAcceptsOnlyThreeAsciiLettersForCountry(t *testing.T) {
	valid := PerformanceInput{Country: "USA"}
	if err := validatePerformanceInput(&valid); err != nil || valid.Country != "usa" {
		t.Fatalf("valid country = %q, %v; want lowercase country code", valid.Country, err)
	}
	for _, country := range []string{"us1", "u$a"} {
		t.Run(country, func(t *testing.T) {
			input := PerformanceInput{Country: country}
			if err := validatePerformanceInput(&input); err == nil {
				t.Fatalf("country %q passed validation", country)
			}
		})
	}
}

func TestBuildSearchAnalyticsRequestUsesConjunctiveDimensionFilters(t *testing.T) {
	filter := PerformanceInput{
		StartDate: "2026-04-01", EndDate: "2026-04-30", Device: "MOBILE", Country: "usa",
		PageFilter:  &TextFilter{Operator: "contains", Expression: "https://example.test/blog"},
		QueryFilter: &TextFilter{Operator: "equals", Expression: "search term"},
	}
	request, err := BuildSearchAnalyticsRequest(filter, []string{"query", "page"}, 51, 50, time.Date(2026, time.May, 28, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if request.StartDate != "2026-04-01" || request.EndDate != "2026-04-30" || request.StartRow != 50 || request.RowLimit != 51 || request.Type != "web" || request.DataState != "all" {
		t.Fatalf("unexpected request: %+v", request)
	}
	if len(request.DimensionFilterGroups) != 1 || request.DimensionFilterGroups[0].GroupType != "and" || len(request.DimensionFilterGroups[0].Filters) != 4 {
		t.Fatalf("filters were not sent as one AND group: %+v", request.DimensionFilterGroups)
	}
}

func TestSearchPerformanceShaping(t *testing.T) {
	totals := sumSearchTotals([]SearchRow{{Clicks: 3, Impressions: 10, Position: 2}, {Clicks: 1, Impressions: 30, Position: 6}})
	if totals.Clicks != 4 || totals.Impressions != 40 || totals.CTR != .1 || totals.Position != 5 {
		t.Fatalf("totals = %+v", totals)
	}
	rows := buildStrikingDistanceRows([]SearchRow{
		{Keys: []string{"term", "worse"}, Position: 12, Impressions: 50},
		{Keys: []string{"term", "best"}, Position: 9, Impressions: 20},
		{Keys: []string{"nearly", "page"}, Position: 7.9, Impressions: 80},
		{Keys: []string{"edge", "low"}, Position: 8, Impressions: 5},
		{Keys: []string{"edge2", "high"}, Position: 20, Impressions: 4},
		{Keys: []string{"far", "page"}, Position: 20.1, Impressions: 500},
		{Keys: []string{"tie", "first"}, Position: 10, Impressions: 10},
		{Keys: []string{"tie", "more"}, Position: 10, Impressions: 11},
		{Keys: []string{"top", "page"}, Position: 4, Impressions: 100},
	}, 100)
	// Positions 8 to 20 only (StrikingMinPosition..StrikingMaxPosition).
	if len(rows) != 4 || rows[3].Query != "edge2" || rows[0].Query != "term" || rows[0].Page != "best" || rows[1].Page != "more" {
		t.Fatalf("striking distance rows = %+v", rows)
	}
}

func TestGetTableUsesOneExtraRowAndKeepsUnknownTotalWhenPastEnd(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"a"}}, {Keys: []string{"b"}}, {Keys: []string{"c"}}}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "sc-domain:example.test", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.May, 28, 0, 0, 0, 0, time.UTC) },
	}
	input := TableInput{PerformanceInput: PerformanceInput{}, Dimension: "query", Page: OptionalPageInt{Value: 2, Present: true}, PageSize: OptionalPageInt{Value: 25, Present: true}}
	result, err := service.GetTable(context.Background(), "org", "project", input)
	if err != nil {
		t.Fatal(err)
	}
	requests := client.requestSnapshot()
	if requests[0].RowLimit != 26 || requests[0].StartRow != 25 {
		t.Fatalf("request = %+v", requests[0])
	}
	if result["totalCount"] != 28 || result["hasNextPage"] != false {
		t.Fatalf("result = %+v", result)
	}

	client.rows = nil
	result, err = service.GetTable(context.Background(), "org", "project", input)
	if err != nil {
		t.Fatal(err)
	}
	if result["totalCount"] != nil {
		t.Fatalf("past-end totalCount = %#v, want null", result["totalCount"])
	}
}

func TestGetPerformanceIncludesDevicesBuildRequestWithoutDeviceFilter(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{
		{Keys: []string{"DESKTOP"}, Clicks: 50, Impressions: 200, CTR: 0.25, Position: 5},
		{Keys: []string{"MOBILE"}, Clicks: 30, Impressions: 100, CTR: 0.3, Position: 6},
	}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.May, 28, 12, 0, 0, 0, time.UTC) },
	}
	result, err := service.GetPerformanceWithDevices(context.Background(), "org", "project", PerformanceInput{DateRange: last7Days, Device: "MOBILE"})
	if err != nil {
		t.Fatal(err)
	}
	requests := client.requestSnapshot()
	// date, page and query (now, before each), query+page, country, device. All are
	// free Search Console reads.
	if len(requests) != 9 {
		t.Fatalf("got %d provider requests, want 9", len(requests))
	}
	// Find and verify the device request
	deviceFound := false
	for _, request := range requests {
		if len(request.Dimensions) == 1 && request.Dimensions[0] == "device" {
			deviceFound = true
			// Verify device request has no device filter even though user filtered by device
			if len(request.DimensionFilterGroups) != 0 {
				t.Fatalf("device request must have no device filter but got: %+v", request.DimensionFilterGroups)
			}
		}
	}
	if !deviceFound {
		t.Fatalf("device request was not sent; requests = %+v", requests)
	}
	// Verify devices are in the report
	devices := result["devices"]
	if devices == nil {
		t.Fatal("report must include devices")
	}
	deviceRows, ok := devices.([]DimensionRow)
	if !ok {
		t.Fatalf("devices is not []DimensionRow: %T", devices)
	}
	if len(deviceRows) != 2 {
		t.Fatalf("devices = %d rows, want 2", len(deviceRows))
	}
}

func TestReportRouteIsTheOnlyReportThatReadsDevices(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"MOBILE"}, Clicks: 3, Impressions: 30, CTR: 0.1, Position: 4}}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.May, 28, 12, 0, 0, 0, time.UTC) },
	}
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/projects/project/gsc/search-performance/report", strings.NewReader(`{"dateRange":"last_7_days"}`))
	request.Header.Set("Content-Type", "application/json")
	got, err := runPerformanceReport(service, httptest.NewRecorder(), request, "org", "project")
	if err != nil {
		t.Fatal(err)
	}
	report, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("report = %T", got)
	}
	if _, ok := report["devices"]; !ok {
		t.Fatal("the Google Search page report must include devices")
	}
}

func TestGetPerformanceBuildsLegacyReportAndOmitsCountryFilterForCountryRows(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"term", "https://example.test/"}, Clicks: 2, Impressions: 10, CTR: .2, Position: 6}}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.May, 28, 12, 0, 0, 0, time.UTC) },
	}
	result, err := service.GetPerformance(context.Background(), "org", "project", PerformanceInput{DateRange: last7Days, Country: "usa"})
	if err != nil {
		t.Fatal(err)
	}
	requests := client.requestSnapshot()
	// date, page and query (now, before each), query+page, country. All are
	// free Search Console reads; white-label reports never pay for devices.
	if len(requests) != 8 {
		t.Fatalf("got %d provider requests, want 8", len(requests))
	}
	if _, ok := result["devices"]; ok {
		t.Fatal("GetPerformance must not read devices")
	}
	for _, dimension := range []string{"page", "query"} {
		periods := map[string]bool{}
		for _, request := range requests {
			if len(request.Dimensions) == 1 && request.Dimensions[0] == dimension {
				periods[request.StartDate+".."+request.EndDate] = request.RowLimit == pageRowLimit && len(request.DimensionFilterGroups) == 1
			}
		}
		if !periods["2026-05-19..2026-05-25"] || !periods["2026-05-12..2026-05-18"] {
			t.Fatalf("%s comparison must query both periods with the report's filters: %+v", dimension, requests)
		}
	}
	if result["queryLosses"] == nil || result["queryGains"] == nil {
		t.Fatalf("report must include query losses and gains: %+v", result)
	}
	currentFound, previousFound, countryFound := false, false, false
	for _, request := range requests {
		rangeValue := request.StartDate + ".." + request.EndDate
		switch {
		case rangeValue == "2026-05-19..2026-05-25" && len(request.DimensionFilterGroups) == 1:
			currentFound = true
		case rangeValue == "2026-05-12..2026-05-18":
			previousFound = true
		case len(request.Dimensions) == 1 && request.Dimensions[0] == "country":
			countryFound = true
		}
	}
	if !currentFound || !previousFound || !countryFound {
		t.Fatalf("report requests did not include expected ranges/breakdown: %+v", requests)
	}
	for _, request := range requests {
		if len(request.Dimensions) == 1 && request.Dimensions[0] == "country" && len(request.DimensionFilterGroups) != 0 {
			t.Fatalf("country breakdown must omit country filter: %+v", request.DimensionFilterGroups)
		}
	}
	if result["connected"] != true {
		t.Fatalf("result = %+v", result)
	}
}

func TestDecodePerformanceRejectsNonObjectUnknownFieldsAndTrailingJSON(t *testing.T) {
	tests := []string{`null`, `[]`, `{"unknown":true}`, `{} {}`, `{"device":null}`, `{"pageFilter":{"operator":null,"expression":"x"}}`}
	for _, body := range tests {
		t.Run(body, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), "POST", "/", strings.NewReader(body))
			var input PerformanceInput
			if err := decodePerformance(httptest.NewRecorder(), req, &input); err == nil {
				t.Fatal("expected invalid request")
			}
		})
	}
}

func TestTableInputRejectsNullAndNonPositivePageValues(t *testing.T) {
	for _, body := range []string{`{"dimension":"query","page":null}`, `{"dimension":"query","page":0}`, `{"dimension":"query","pageSize":0}`} {
		t.Run(body, func(t *testing.T) {
			req := httptest.NewRequestWithContext(context.Background(), "POST", "/", strings.NewReader(body))
			var input TableInput
			if err := decodePerformance(httptest.NewRecorder(), req, &input); err != nil {
				if strings.Contains(body, "null") {
					return
				}
				t.Fatal(err)
			}
			if input.Page.Present && input.Page.Value < 1 || input.PageSize.Present && input.PageSize.Value < 1 {
				return
			}
			t.Fatal("expected invalid paging value")
		})
	}
}

func TestMapProviderErrors(t *testing.T) {
	if got := mapProviderError(errors.New("opaque transport detail")); got == nil {
		t.Fatal("expected error")
	}
}

func TestGetMCPPerformanceAddsPropertyTotalsForQueryRows(t *testing.T) {
	// Every query row shows 0 clicks because Google anonymized the queries
	// that got the 3 clicks; the property total must still say 3.
	client := &performanceClientStub{rows: []SearchRow{
		{Keys: []string{"2026-05-01"}, Clicks: 2, Impressions: 8, Position: 70},
		{Keys: []string{"2026-05-02"}, Clicks: 1, Impressions: 40, Position: 72.8},
	}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }, Now: func() time.Time { return time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC) }}
	result, err := service.GetMCPPerformance(context.Background(), "org-1", "project-1", MCPPerformanceInput{
		Dimensions: []string{"query"}, DateRange: "last_28_days", Filters: []DimensionFilter{{Dimension: "country", Expression: "ind"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	requests := client.requestSnapshot()
	if len(requests) != 2 {
		t.Fatalf("provider requests = %d, want rows + totals", len(requests))
	}
	// The stub skips the real client, so check what the real client would
	// refuse: Search Analytics rejects a request without a dimension.
	for _, request := range requests {
		if err := ValidateSearchRequest(request); err != nil {
			t.Fatalf("request %+v would be refused by the client: %v", request, err)
		}
	}
	total := requests[1]
	if !slices.Equal(total.Dimensions, []string{"date"}) || total.RowLimit != dailyRowLimit || total.StartRow != 0 || total.StartDate != requests[0].StartDate ||
		total.EndDate != requests[0].EndDate || len(total.DimensionFilterGroups) != 1 || total.Type != "web" {
		t.Fatalf("totals request = %+v; want daily rows for the same range and filters", total)
	}
	totals := result["totals"].(map[string]any)
	// 3 clicks over 48 impressions; position weighted by impressions.
	if totals["clicks"] != 3.0 || totals["impressions"] != 48.0 || totals["ctr"] != 0.0625 || totals["position"] != 72.3 {
		t.Fatalf("totals = %#v", totals)
	}
	if result["totalsNote"] == nil {
		t.Fatal("totals must explain that rows leave out anonymized queries")
	}
}

func TestGetMCPPerformanceSkipsTotalsWithoutQueriesOrOnLaterPages(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input MCPPerformanceInput
	}{
		{"page rows include every click", MCPPerformanceInput{Dimensions: []string{"page"}}},
		{"later query page", MCPPerformanceInput{Dimensions: []string{"query"}, StartRow: new(1000)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := &performanceClientStub{}
			service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
				NewClient: func(string, string) SearchClient { return client }}
			result, err := service.GetMCPPerformance(context.Background(), "org-1", "project-1", tc.input)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(client.requestSnapshot()); n != 1 || result["totals"] != nil {
				t.Fatalf("requests = %d, totals = %v; want one request and no totals", n, result["totals"])
			}
		})
	}
}

// totalsFailClient answers row requests and fails the daily totals read.
type totalsFailClient struct{ performanceClientStub }

func (c *totalsFailClient) QuerySearchAnalytics(ctx context.Context, site string, request SearchRequest) ([]SearchRow, error) {
	if slices.Equal(request.Dimensions, []string{"date"}) {
		return nil, errors.New("quota")
	}
	return c.performanceClientStub.QuerySearchAnalytics(ctx, site, request)
}

func TestGetMCPPerformanceKeepsRowsWhenTotalsFail(t *testing.T) {
	client := &totalsFailClient{performanceClientStub{rows: []SearchRow{{Keys: []string{"q"}, Impressions: 5}}}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }}
	result, err := service.GetMCPPerformance(context.Background(), "org-1", "project-1", MCPPerformanceInput{Dimensions: []string{"query"}})
	if err != nil {
		t.Fatalf("a failed totals read must not fail the rows: %v", err)
	}
	if result["totals"] != nil || result["totalsNote"] == nil || result["rowCount"] != 1 {
		t.Fatalf("result = %#v; want rows, no totals and a warning", result)
	}
}

func TestConnectionErrorsSeparateExpiredGrantFromNoPropertyAccess(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{google.APIError{Status: 403, Reason: google.ReasonScopeInsufficient}, 401, "gsc_reconnect_required"},
		{google.APIError{Status: 403, Reason: google.ReasonRateLimited}, 429, "gsc_rate_limited"},
		{google.APIError{Status: 403}, 403, "gsc_property_access"},
		{google.APIError{Status: 403, Reason: google.ReasonServiceDisabled}, 502, "gsc_upstream_unavailable"},
		{google.APIError{Status: 500}, 502, "gsc_upstream_unavailable"},
	}
	for _, test := range tests {
		var got ConnectionProviderError
		if !errors.As(mapConnectionProviderError(test.err), &got) || got.Status != test.wantStatus || got.Code != test.wantCode {
			t.Errorf("%#v -> %#v, want %d %s", test.err, got, test.wantStatus, test.wantCode)
		}
	}
}

func TestProviderErrorsSeparateExpiredGrantFromNoPropertyAccess(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		reconnect  bool
	}{
		{name: "401 is an expired grant", err: google.APIError{Status: 401}, wantStatus: 401, wantCode: "gsc_reconnect_required", reconnect: true},
		{name: "revoked grant", err: google.ErrGrantUnavailable, wantStatus: 401, wantCode: "gsc_reconnect_required", reconnect: true},
		{name: "403 for a missing scope needs a reconnect", err: google.APIError{Status: 403, Reason: google.ReasonScopeInsufficient}, wantStatus: 401, wantCode: "gsc_reconnect_required", reconnect: true},
		{name: "403 on the property is not a reconnect", err: google.APIError{Status: 403}, wantStatus: 403, wantCode: "gsc_property_access"},
		{name: "403 for another reason is not a reconnect", err: google.APIError{Status: 403, Reason: "forbidden"}, wantStatus: 403, wantCode: "gsc_property_access"},
		{name: "403 for a rate limit is a rate limit", err: google.APIError{Status: 403, Reason: google.ReasonRateLimited}, wantStatus: 429, wantCode: "gsc_rate_limited"},
		{name: "API turned off is Google's fault, not the user's", err: google.APIError{Status: 403, Reason: google.ReasonServiceDisabled}, wantStatus: 502, wantCode: "gsc_upstream_unavailable"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mapped := mapProviderError(test.err)
			var got reportError
			if !errors.As(mapped, &got) || got.status != test.wantStatus || got.code != test.wantCode {
				t.Fatalf("mapped = %#v, want status %d code %s", mapped, test.wantStatus, test.wantCode)
			}
			if expectedGrantFailure(mapped) != test.reconnect {
				t.Fatalf("expectedGrantFailure = %v, want %v", !test.reconnect, test.reconnect)
			}
		})
	}
	if message := mapProviderError(google.APIError{Status: 403}).Error(); message != "Your Google account no longer has access to this Search Console property. Pick another property or ask the owner to add you." {
		t.Fatalf("message = %q", message)
	}
}

func TestGetPerformanceUsesTheCallersComparisonWindowAndReturnsItsDailyRows(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"2026-09-10"}, Clicks: 4, Impressions: 40, Position: 5}}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC) },
	}
	input := PerformanceInput{StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-01", CompareEndDate: "2026-09-30"}
	result, err := service.GetPerformance(context.Background(), "org", "project", input)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, request := range client.requestSnapshot() {
		seen[request.StartDate+".."+request.EndDate] = true
	}
	// The equal-length window (31 Aug to 30 Sep) must not be read at all.
	if !seen["2026-09-01..2026-09-30"] || seen["2026-08-31..2026-09-30"] {
		t.Fatalf("windows read = %v", seen)
	}
	rangeInfo := result["range"].(map[string]any)
	if rangeInfo["prevStartDate"] != "2026-09-01" || rangeInfo["prevEndDate"] != "2026-09-30" || rangeInfo["comparisonAvailable"] != true {
		t.Fatalf("range = %+v", rangeInfo)
	}
	if prev, _ := result["prevDaily"].([]map[string]any); len(prev) != 1 || prev[0]["clicks"] != 4.0 {
		t.Fatalf("prevDaily = %#v", result["prevDaily"])
	}
}

func TestGetPerformanceRejectsBadComparisonWindowsBeforeCallingGoogle(t *testing.T) {
	for name, input := range map[string]PerformanceInput{
		"only a start":  {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-01"},
		"reversed":      {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-30", CompareEndDate: "2026-09-01"},
		"not a date":    {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-02-30", CompareEndDate: "2026-09-01"},
		"in the future": {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-12-01", CompareEndDate: "2026-12-31"},
		"much longer":   {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2025-08-01", CompareEndDate: "2026-09-30"},
	} {
		t.Run(name, func(t *testing.T) {
			client := &performanceClientStub{}
			service := &Service{
				Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
				NewClient:   func(string, string) SearchClient { return client },
				Now:         func() time.Time { return time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC) },
			}
			if _, err := service.GetPerformance(context.Background(), "org", "project", input); err == nil {
				t.Fatal("bad comparison window was accepted")
			}
			if n := len(client.requestSnapshot()); n != 0 {
				t.Fatalf("%d reads reached Search Console", n)
			}
		})
	}
}

func TestGetCountryRowsReadsOneBoundedWindow(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"usa"}, Clicks: 3}, {Keys: []string{""}, Clicks: 1}}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}},
		NewClient: func(string, string) SearchClient { return client }}
	rows, err := service.GetCountryRows(context.Background(), "org", "project", "2026-09-01", "2026-09-30")
	if err != nil || len(rows) != 1 || rows[0].Key != "usa" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	requests := client.requestSnapshot()
	if len(requests) != 1 || requests[0].StartDate != "2026-09-01" || requests[0].RowLimit != countryRowLimit {
		t.Fatalf("requests = %+v", requests)
	}
	if _, err := service.GetCountryRows(context.Background(), "org", "project", "2026-10-01", "2026-09-01"); err == nil || len(client.requestSnapshot()) != 1 {
		t.Fatal("reversed dates reached Search Console")
	}
}
