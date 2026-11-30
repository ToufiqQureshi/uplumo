package ga4

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

// explorerGoogle answers Data API calls by URL suffix and records each one.
type explorerGoogle struct {
	mu       sync.Mutex
	requests []google.APIRequest
	answer   func(google.APIRequest) (any, error)
}

func (g *explorerGoogle) DoJSON(_ context.Context, r google.APIRequest) error {
	g.mu.Lock()
	g.requests = append(g.requests, r)
	g.mu.Unlock()
	body, err := g.answer(r)
	if err != nil {
		return err
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return json.Unmarshal(encoded, r.Response)
}

func explorerService(g *explorerGoogle) *Service {
	return &Service{Connections: testConnections{}, Google: g, Now: func() time.Time { return time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC) }}
}

func headers(values ...string) []Name { return fieldNames(values) }

func vals(values ...string) []Value { return valuesOf(values) }

func TestExplorerOverviewReadsEverythingInOneBatchCall(t *testing.T) {
	g := &explorerGoogle{answer: func(r google.APIRequest) (any, error) {
		if !strings.HasSuffix(r.URL, "properties/123:batchRunReports") || r.Method != http.MethodPost {
			return nil, errors.New("unexpected call " + r.URL)
		}
		totals := ProviderResponse{DimensionHeaders: headers("dateRange"), MetricHeaders: headers(overviewTotalsMetrics()...), Rows: []ProviderRow{
			{DimensionValues: vals("current"), MetricValues: vals("1000", "700", "950", "1400", "800", "0.43", "95.5", "3000", "40", "0")},
			{DimensionValues: vals("previous"), MetricValues: vals("800", "600", "760", "1100", "600", "0.45", "90", "2500", "50", "0")},
		}}
		trend := ProviderResponse{DimensionHeaders: headers("date"), MetricHeaders: headers("activeUsers", "newUsers", "sessions"), Rows: []ProviderRow{{DimensionValues: vals("20261121"), MetricValues: vals("40", "30", "55")}}}
		audience := ProviderResponse{DimensionHeaders: headers("newVsReturning", "dateRange"), MetricHeaders: headers("activeUsers", "sessions", "engagementRate", "keyEvents"), Rows: []ProviderRow{
			{DimensionValues: vals("new", "current"), MetricValues: vals("700", "800", "0.5", "10")}, {DimensionValues: vals("returning", "current"), MetricValues: vals("250", "600", "0.7", "30")},
			{DimensionValues: vals("new", "previous"), MetricValues: vals("500", "600", "0.4", "5")}}}
		channels := ProviderResponse{DimensionHeaders: headers("date", "sessionDefaultChannelGroup", "dateRange"), MetricHeaders: headers("sessions", "engagedSessions", "keyEvents"), Rows: []ProviderRow{
			{DimensionValues: vals("20261120", "Organic Search", "current"), MetricValues: vals("400", "300", "10")},
			{DimensionValues: vals("20261120", "Direct", "current"), MetricValues: vals("100", "20", "0")},
			{DimensionValues: vals("20261121", "Organic Search", "current"), MetricValues: vals("500", "240", "20")},
			{DimensionValues: vals("20261121", "Direct", "current"), MetricValues: vals("900", "100", "1")},
			{DimensionValues: vals("20261020", "Organic Search", "previous"), MetricValues: vals("250", "200", "4")},
			{DimensionValues: vals("20261021", "Organic Search", "previous"), MetricValues: vals("150", "100", "2")},
		}}
		landing := ProviderResponse{DimensionHeaders: headers("landingPage"), MetricHeaders: headers("sessions", "bounceRate", "averageSessionDuration", "keyEvents"), Rows: []ProviderRow{
			{DimensionValues: vals("/pricing"), MetricValues: vals("300", "0.8", "20", "0")}}}
		return batchRunResponse{Reports: []ProviderResponse{totals, trend, audience, channels, landing}}, nil
	}}
	got, err := explorerService(g).GetExplorerOverview(context.Background(), "project-1", ExplorerDates{})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 1 {
		t.Fatalf("Google calls = %d, want 1", len(g.requests))
	}
	batch := g.requests[0].Body.(batchRunRequest)
	if len(batch.Requests) != 5 || len(batch.Requests[0].DateRanges) != 2 || batch.Requests[0].DateRanges[1].Name != "previous" {
		t.Fatalf("batch = %#v", batch)
	}
	// Last 28 complete days in the property's zone (Los Angeles, 22 Nov noon UTC).
	if got.Range.Current != (DateRange{StartDate: "2026-10-25", EndDate: "2026-11-21"}) || got.Range.Previous != (DateRange{StartDate: "2026-09-27", EndDate: "2026-10-24"}) {
		t.Fatalf("range = %#v", got.Range)
	}
	if *got.Totals["totalUsers"] != 1000 || *got.PrevTotals["keyEvents"] != 50 || *got.Totals["bounceRate"] != 0.43 {
		t.Fatalf("totals = %#v / %#v", got.Totals, got.PrevTotals)
	}
	if len(got.Trend) != 1 || len(got.Audience) != 2 || len(got.ChannelTrend) != 4 || got.LandingPages[0]["bounceRate"] != 0.8 {
		t.Fatalf("overview = %#v", got)
	}
	// Channels are summed from the daily rows, most visits first; bounce is
	// rebuilt from engaged sessions (Organic Search: 1 - 540/900 = 0.4).
	direct, organic := got.Channels[0], got.Channels[1]
	if len(got.Channels) != 2 || direct["sessionDefaultChannelGroup"] != "Direct" || direct["sessions"] != 1000.0 || direct["keyEvents"] != 1.0 ||
		organic["sessions"] != 900.0 || math.Abs(organic["bounceRate"].(float64)-0.4) > 1e-9 {
		t.Fatalf("channels = %#v", got.Channels)
	}
	if byDay := batch.Requests[3]; len(byDay.Dimensions) != 2 || byDay.Dimensions[0].Name != "date" || byDay.Limit != "20000" {
		t.Fatalf("channel request = %#v", byDay)
	}
	// The comparison period of audience, channels and landing pages comes back
	// in the same call, split from the dateRange column.
	if len(got.PrevAudience) != 1 || got.PrevAudience[0]["activeUsers"] != 500.0 || got.PrevAudience[0]["dateRange"] != nil || len(got.Audience) != 2 {
		t.Fatalf("audience = %#v / %#v", got.Audience, got.PrevAudience)
	}
	if len(got.PrevChannelTrend) != 2 || len(got.PrevChannels) != 1 || got.PrevChannels[0]["sessions"] != 400.0 || got.PrevChannels[0]["sessionDefaultChannelGroup"] != "Organic Search" {
		t.Fatalf("previous channels = %#v / %#v", got.PrevChannels, got.PrevChannelTrend)
	}
	// Landing pages are this period only: sharing one row limit with the
	// earlier period could push every current row out.
	if len(got.LandingPages) != 1 || got.LandingPages[0]["sessions"] != 300.0 || got.PrevLandingPages != nil || len(batch.Requests[4].DateRanges) != 1 {
		t.Fatalf("landing pages = %#v, request = %#v", got.LandingPages, batch.Requests[4])
	}
	for _, i := range []int{0, 2, 3} {
		if ranges := batch.Requests[i].DateRanges; len(ranges) != 2 || ranges[0].Name != "current" || ranges[1].Name != "previous" {
			t.Fatalf("request %d date ranges = %#v", i, ranges)
		}
	}
	for _, r := range batch.Requests {
		if r.DimensionFilter != nil {
			t.Fatalf("overview must cover every channel, got filter %#v", r.DimensionFilter)
		}
	}
}

func TestExplorerOverviewEmptyPropertyHasNilTotals(t *testing.T) {
	g := &explorerGoogle{answer: func(google.APIRequest) (any, error) {
		return batchRunResponse{Reports: make([]ProviderResponse, 5)}, nil
	}}
	got, err := explorerService(g).GetExplorerOverview(context.Background(), "project-1", ExplorerDates{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Totals["sessions"] != nil || got.PrevTotals["sessions"] != nil || got.Trend == nil {
		t.Fatalf("empty overview = %#v", got)
	}
}

func TestExplorerOverviewErrors(t *testing.T) {
	cases := []struct {
		name   string
		answer func(google.APIRequest) (any, error)
		want   string
	}{
		{"short batch", func(google.APIRequest) (any, error) {
			return batchRunResponse{Reports: make([]ProviderResponse, 2)}, nil
		}, "ga4_malformed_response"},
		{"unknown range", func(google.APIRequest) (any, error) {
			reports := make([]ProviderResponse, 5)
			reports[0] = ProviderResponse{DimensionHeaders: headers("dateRange"), MetricHeaders: headers(overviewTotalsMetrics()...), Rows: []ProviderRow{{DimensionValues: vals("date_range_7"), MetricValues: vals("1", "1", "1", "1", "1", "1", "1", "1", "1", "1")}}}
			return batchRunResponse{Reports: reports}, nil
		}, "ga4_malformed_response"},
		{"not a number", func(google.APIRequest) (any, error) {
			reports := make([]ProviderResponse, 5)
			reports[0] = ProviderResponse{DimensionHeaders: headers("dateRange"), MetricHeaders: headers(overviewTotalsMetrics()...), Rows: []ProviderRow{{DimensionValues: vals("current"), MetricValues: vals("NaN", "1", "1", "1", "1", "1", "1", "1", "1", "1")}}}
			return batchRunResponse{Reports: reports}, nil
		}, "ga4_malformed_response"},
		{"quota", func(google.APIRequest) (any, error) { return nil, google.APIError{Status: 429} }, "ga4_quota_exhausted"},
		{"revoked", func(google.APIRequest) (any, error) { return nil, google.ErrGrantUnavailable }, "ga4_reconnect_required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := explorerService(&explorerGoogle{answer: tc.answer}).GetExplorerOverview(context.Background(), "project-1", ExplorerDates{})
			if got := reportCode(t, err); got != tc.want {
				t.Fatalf("code = %s, want %s", got, tc.want)
			}
		})
	}
	_, err := (&Service{Connections: testConnections{err: ErrConnectionNotFound}}).GetExplorerOverview(context.Background(), "p", ExplorerDates{})
	if reportCode(t, err) != "ga4_not_connected" {
		t.Fatalf("not connected err = %v", err)
	}
}

func reportAnswer(current, previous ProviderResponse) func(google.APIRequest) (any, error) {
	return func(google.APIRequest) (any, error) {
		return batchRunResponse{Reports: []ProviderResponse{current, previous}}, nil
	}
}

func TestRunExplorerReportJoinsPeriodsAndTotals(t *testing.T) {
	dims, mets := headers("country", "deviceCategory"), headers("sessions", "bounceRate")
	current := ProviderResponse{DimensionHeaders: dims, MetricHeaders: mets, RowCount: 3, Rows: []ProviderRow{
		{DimensionValues: vals("India", "mobile"), MetricValues: vals("500", "0.4")},
		{DimensionValues: vals("Brazil", "desktop"), MetricValues: vals("20", "0.9")},
	}, Totals: []ProviderRow{{DimensionValues: vals("RESERVED_TOTAL", "RESERVED_TOTAL"), MetricValues: vals("600", "0.45")}}}
	previous := ProviderResponse{DimensionHeaders: dims, MetricHeaders: mets, Rows: []ProviderRow{
		{DimensionValues: vals("India", "mobile"), MetricValues: vals("400", "0.5")},
	}, Totals: []ProviderRow{{MetricValues: vals("450", "0.5")}}}
	g := &explorerGoogle{answer: reportAnswer(current, previous)}
	input := ExplorerReportInput{ExplorerDates: ExplorerDates{StartDate: "2026-11-01", EndDate: "2026-11-30"}, Dimensions: []string{"country", "deviceCategory"}, Metrics: []string{"sessions", "bounceRate"},
		OrderBy: "bounceRate", Filter: &ExplorerFilter{Dimension: "country", Match: "contains", Value: "ä"}, Limit: 2}
	got, err := explorerService(g).RunExplorerReport(context.Background(), "project-1", input)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 1 {
		t.Fatalf("Google calls = %d, want 1", len(g.requests))
	}
	batch := g.requests[0].Body.(batchRunRequest)
	first, second := batch.Requests[0], batch.Requests[1]
	if first.Limit != "2" || second.Limit != "1000" || first.OrderBys[0].Metric.MetricName != "bounceRate" || !first.OrderBys[0].Desc || first.DimensionFilter == nil || first.MetricAggregations[0] != "TOTAL" {
		t.Fatalf("requests = %#v", batch.Requests)
	}
	// Future end dates are clamped to the last complete day; previous period is the same length.
	if got.Range.Current.EndDate != "2026-11-21" || got.Range.Previous != (DateRange{StartDate: "2026-10-11", EndDate: "2026-10-31"}) {
		t.Fatalf("range = %#v", got.Range)
	}
	if got.TotalRowCount != 3 || *got.Totals["sessions"] != 600 || *got.PrevTotals["sessions"] != 450 {
		t.Fatalf("totals = %#v", got)
	}
	if *got.Rows[0].Previous["sessions"] != 400 || got.Rows[1].Previous != nil || got.Rows[1].Dimensions["country"] != "Brazil" {
		t.Fatalf("rows = %#v", got.Rows)
	}
}

func TestRunExplorerReportKeepsRestrictedMetricsEmpty(t *testing.T) {
	meta := &Metadata{SchemaRestrictionResponse: &RestrictionResponse{ActiveMetricRestrictions: []MetricRestriction{{MetricName: "totalRevenue"}}}}
	current := ProviderResponse{DimensionHeaders: headers("date"), MetricHeaders: headers("totalRevenue"), Rows: []ProviderRow{{DimensionValues: vals("20261101"), MetricValues: vals("0")}},
		Totals: []ProviderRow{{MetricValues: vals("0")}}, Metadata: meta}
	got, err := explorerService(&explorerGoogle{answer: reportAnswer(current, ProviderResponse{})}).RunExplorerReport(context.Background(), "project-1",
		ExplorerReportInput{Dimensions: []string{"date"}, Metrics: []string{"totalRevenue"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Rows[0].Current["totalRevenue"] != nil || got.Totals["totalRevenue"] != nil || !got.LimitedData {
		t.Fatalf("restricted = %#v", got)
	}
}

func TestRunExplorerReportRejectsBadInputBeforeCallingGoogle(t *testing.T) {
	base := func(edit func(*ExplorerReportInput)) ExplorerReportInput {
		in := ExplorerReportInput{Dimensions: []string{"country"}, Metrics: []string{"sessions"}}
		edit(&in)
		return in
	}
	cases := map[string]ExplorerReportInput{
		"no dimensions":       base(func(in *ExplorerReportInput) { in.Dimensions = nil }),
		"too many dimensions": base(func(in *ExplorerReportInput) { in.Dimensions = []string{"a", "b", "c", "d", "e"} }),
		"too many metrics": base(func(in *ExplorerReportInput) {
			in.Metrics = []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k"}
		}),
		"duplicate":       base(func(in *ExplorerReportInput) { in.Metrics = []string{"sessions", "sessions"} }),
		"bad name":        base(func(in *ExplorerReportInput) { in.Metrics = []string{"sessions; drop"} }),
		"unicode name":    base(func(in *ExplorerReportInput) { in.Dimensions = []string{"país"} }),
		"both kinds":      base(func(in *ExplorerReportInput) { in.Metrics = []string{"country"} }),
		"sort unknown":    base(func(in *ExplorerReportInput) { in.OrderBy = "pagePath" }),
		"limit high":      base(func(in *ExplorerReportInput) { in.Limit = 251 }),
		"offset negative": base(func(in *ExplorerReportInput) { in.Offset = -1 }),
		"filter other dim": base(func(in *ExplorerReportInput) {
			in.Filter = &ExplorerFilter{Dimension: "city", Match: "contains", Value: "x"}
		}),
		"filter match": base(func(in *ExplorerReportInput) {
			in.Filter = &ExplorerFilter{Dimension: "country", Match: "regex", Value: "x"}
		}),
		"filter too long": base(func(in *ExplorerReportInput) {
			in.Filter = &ExplorerFilter{Dimension: "country", Match: "contains", Value: strings.Repeat("x", 501)}
		}),
		"bad dates": base(func(in *ExplorerReportInput) { in.StartDate, in.EndDate = "2026-11-10", "2026-11-01" }),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			g := &explorerGoogle{answer: reportAnswer(ProviderResponse{}, ProviderResponse{})}
			_, err := explorerService(g).RunExplorerReport(context.Background(), "project-1", input)
			if reportCode(t, err) != "validation_error" || len(g.requests) != 0 {
				t.Fatalf("err = %v, calls = %d", err, len(g.requests))
			}
		})
	}
}

func TestRunExplorerReportAcceptsCustomDefinitionsAndMaxSize(t *testing.T) {
	g := &explorerGoogle{answer: reportAnswer(ProviderResponse{}, ProviderResponse{})}
	in := ExplorerReportInput{Dimensions: []string{"customEvent:author", "country", "city", "date"}, Metrics: []string{"sessions", "activeUsers", "newUsers", "bounceRate", "keyEvents", "eventCount", "screenPageViews", "engagementRate", "totalRevenue", "customEvent:score"}, Limit: 250}
	if _, err := explorerService(g).RunExplorerReport(context.Background(), "project-1", in); err != nil {
		t.Fatal(err)
	}
}

// A period with no traffic (a new property, a site without ecommerce, a
// previous period before tracking began) is empty data, not a bad report.
func TestRunExplorerReportTreatsEmptyPeriodsAsNoData(t *testing.T) {
	dims, mets := headers("country"), headers("sessions", "bounceRate")
	withRows := ProviderResponse{DimensionHeaders: dims, MetricHeaders: mets, RowCount: 1, Rows: []ProviderRow{{DimensionValues: vals("India"), MetricValues: vals("38", "0.58")}},
		Totals: []ProviderRow{{DimensionValues: vals("RESERVED_TOTAL"), MetricValues: vals("38", "0.58")}}}
	empties := map[string]ProviderResponse{
		"nothing":           {},
		"headers only":      {DimensionHeaders: dims, MetricHeaders: mets},
		"metric headers":    {MetricHeaders: mets},
		"empty totals":      {DimensionHeaders: dims, MetricHeaders: mets, Totals: []ProviderRow{{DimensionValues: vals("RESERVED_TOTAL")}}},
		"blank total value": {DimensionHeaders: dims, MetricHeaders: mets, Totals: []ProviderRow{{MetricValues: vals("", "")}}},
	}
	input := ExplorerReportInput{Dimensions: []string{"country"}, Metrics: []string{"sessions", "bounceRate"}}
	for name, empty := range empties {
		t.Run(name+" previous", func(t *testing.T) {
			got, err := explorerService(&explorerGoogle{answer: reportAnswer(withRows, empty)}).RunExplorerReport(context.Background(), "project-1", input)
			if err != nil {
				t.Fatal(err)
			}
			if *got.Totals["sessions"] != 38 || got.PrevTotals["sessions"] != nil || got.Rows[0].Previous != nil {
				t.Fatalf("report = %#v", got)
			}
		})
		t.Run(name+" both", func(t *testing.T) {
			got, err := explorerService(&explorerGoogle{answer: reportAnswer(empty, empty)}).RunExplorerReport(context.Background(), "project-1", input)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Rows) != 0 || got.Totals["sessions"] != nil || got.TotalRowCount != 0 {
				t.Fatalf("report = %#v", got)
			}
		})
	}
}

func TestRunExplorerReportRejectsMismatchedHeaders(t *testing.T) {
	current := ProviderResponse{DimensionHeaders: headers("city"), MetricHeaders: headers("sessions"), Rows: []ProviderRow{{DimensionValues: vals("x"), MetricValues: vals("1")}}}
	_, err := explorerService(&explorerGoogle{answer: reportAnswer(current, ProviderResponse{})}).RunExplorerReport(context.Background(), "project-1", ExplorerReportInput{Dimensions: []string{"country"}, Metrics: []string{"sessions"}})
	if reportCode(t, err) != "ga4_malformed_response" {
		t.Fatalf("err = %v", err)
	}
}

func TestExplorerMetadataListsPropertyFields(t *testing.T) {
	g := &explorerGoogle{answer: func(r google.APIRequest) (any, error) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL, "properties/123/metadata") {
			return nil, errors.New("unexpected call")
		}
		return map[string]any{
			"dimensions": []any{map[string]any{"apiName": "country", "uiName": "Country", "category": "Geography"}, map[string]any{"apiName": "customEvent:author", "uiName": "Author", "customDefinition": true}, map[string]any{"apiName": "bad name"}},
			"metrics":    []any{map[string]any{"apiName": "bounceRate", "uiName": "Bounce rate", "type": "TYPE_FLOAT"}},
		}, nil
	}}
	got, err := explorerService(g).GetExplorerMetadata(context.Background(), "project-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dimensions) != 2 || !got.Dimensions[1].Custom || got.Metrics[0].Type != "TYPE_FLOAT" {
		t.Fatalf("metadata = %#v", got)
	}
	empty := &explorerGoogle{answer: func(google.APIRequest) (any, error) { return map[string]any{}, nil }}
	if _, err := explorerService(empty).GetExplorerMetadata(context.Background(), "project-1"); reportCode(t, err) != "ga4_malformed_response" {
		t.Fatalf("empty metadata err = %v", err)
	}
}

func TestExplorerCompatibilityNamesIncompatibleFields(t *testing.T) {
	g := &explorerGoogle{answer: func(r google.APIRequest) (any, error) {
		body := r.Body.(map[string]any)
		if !strings.HasSuffix(r.URL, ":checkCompatibility") || body["compatibilityFilter"] != "INCOMPATIBLE" {
			return nil, errors.New("unexpected call")
		}
		return map[string]any{"dimensionCompatibilities": []any{map[string]any{"dimensionMetadata": map[string]any{"apiName": "itemName"}}},
			"metricCompatibilities": []any{map[string]any{"metricMetadata": map[string]any{"apiName": "itemRevenue"}}}}, nil
	}}
	got, err := explorerService(g).CheckExplorerCompatibility(context.Background(), "project-1", ExplorerCompatibilityInput{Dimensions: []string{"landingPage"}})
	if err != nil {
		t.Fatal(err)
	}
	if got.IncompatibleDimensions[0] != "itemName" || got.IncompatibleMetrics[0] != "itemRevenue" {
		t.Fatalf("compatibility = %#v", got)
	}
	none := &explorerGoogle{answer: func(google.APIRequest) (any, error) { return nil, errors.New("must not call") }}
	if got, err := explorerService(none).CheckExplorerCompatibility(context.Background(), "project-1", ExplorerCompatibilityInput{}); err != nil || len(got.IncompatibleMetrics) != 0 || len(none.requests) != 0 {
		t.Fatalf("empty selection = %#v %v", got, err)
	}
}

func TestExplorerRoutes(t *testing.T) {
	g := &explorerGoogle{answer: reportAnswer(ProviderResponse{}, ProviderResponse{})}
	mux := http.NewServeMux()
	withUser := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), auth.User{ID: "owner-1"})))
		})
	}
	pass := func(next http.Handler) http.Handler { return next }
	Mount(mux, Deps{Logger: slog.New(slog.DiscardHandler), Service: explorerService(g), WithSession: withUser, WithProjectAccess: pass})
	cases := []struct {
		path, body string
		status     int
	}{
		{"report", `{"dimensions":["country"],"metrics":["sessions"]}`, http.StatusOK},
		{"report", `{"dimensions":["country"],"metrics":["sessions"],"extra":1}`, http.StatusBadRequest},
		{"report", `{"dimensions":[],"metrics":["sessions"]}`, http.StatusBadRequest},
		{"compatibility", `{"dimensions":[],"metrics":[]}`, http.StatusOK},
		{"metadata", `{"x":1}`, http.StatusBadRequest},
	}
	for _, tc := range cases {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/project-1/ga4/explorer/"+tc.path, strings.NewReader(tc.body)))
		if recorder.Code != tc.status {
			body, _ := io.ReadAll(recorder.Body)
			t.Fatalf("%s %s = %d %s", tc.path, tc.body, recorder.Code, body)
		}
	}
}

func TestExplorerUsesTheCallersComparisonDates(t *testing.T) {
	g := &explorerGoogle{answer: func(r google.APIRequest) (any, error) {
		return batchRunResponse{Reports: make([]ProviderResponse, len(r.Body.(batchRunRequest).Requests))}, nil
	}}
	dates := ExplorerDates{StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-01", CompareEndDate: "2026-09-30"}
	got, err := explorerService(g).GetExplorerOverview(context.Background(), "project-1", dates)
	if err != nil {
		t.Fatal(err)
	}
	if got.Range.Previous != (DateRange{StartDate: "2026-09-01", EndDate: "2026-09-30"}) {
		t.Fatalf("previous = %#v, want the whole of September, not the 31 days before October", got.Range.Previous)
	}
	batch := g.requests[0].Body.(batchRunRequest)
	if r := batch.Requests[0].DateRanges[1]; r.StartDate != "2026-09-01" || r.EndDate != "2026-09-30" {
		t.Fatalf("Google was asked for %#v", r)
	}
	// Chosen pages use the same base.
	g.requests = nil
	if _, err := explorerService(g).RunExplorerReport(context.Background(), "project-1", ExplorerReportInput{ExplorerDates: dates, Dimensions: []string{"landingPage"}, Metrics: []string{"sessions"}}); err != nil {
		t.Fatal(err)
	}
	if r := g.requests[0].Body.(batchRunRequest).Requests[1].DateRanges[0]; r.StartDate != "2026-09-01" || r.EndDate != "2026-09-30" {
		t.Fatalf("chosen pages compare with %#v", r)
	}
	for name, bad := range map[string]ExplorerDates{
		"one date":   {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-01"},
		"reversed":   {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-09-30", CompareEndDate: "2026-09-01"},
		"after this": {StartDate: "2026-10-01", EndDate: "2026-10-31", CompareStartDate: "2026-11-01", CompareEndDate: "2026-11-05"},
	} {
		g.requests = nil
		if _, err := explorerService(g).GetExplorerOverview(context.Background(), "project-1", bad); err == nil || len(g.requests) != 0 {
			t.Errorf("%s: err = %v, Google calls = %d", name, err, len(g.requests))
		}
	}
}

func TestLandingPagesInReadsExactlyTheListedPagesForOneRange(t *testing.T) {
	g := &explorerGoogle{answer: func(google.APIRequest) (any, error) {
		return batchRunResponse{Reports: []ProviderResponse{{DimensionHeaders: headers("landingPage"), MetricHeaders: headers(landingMetrics...), Rows: []ProviderRow{
			{DimensionValues: vals("/pricing"), MetricValues: vals("120", "0.6", "30", "1")}}}}}, nil
	}}
	svc := explorerService(g)
	rows, err := svc.LandingPagesIn(context.Background(), "project-1", ExplorerDates{StartDate: "2026-09-01", EndDate: "2026-09-30"}, []string{"/pricing", "/", "/pricing"})
	if err != nil {
		t.Fatal(err)
	}
	if len(g.requests) != 1 || len(rows) != 1 || rows[0]["sessions"] != 120.0 {
		t.Fatalf("calls = %d, rows = %#v", len(g.requests), rows)
	}
	r := g.requests[0].Body.(batchRunRequest).Requests[0]
	filter, _ := json.Marshal(r.DimensionFilter)
	if len(r.DateRanges) != 1 || r.DateRanges[0].StartDate != "2026-09-01" || r.Limit != "2" || !strings.Contains(string(filter), `"values":["/","/pricing"]`) {
		t.Fatalf("request = %#v, filter = %s", r, filter)
	}
	// Nothing to compare, a bad window or a future one never reaches Google.
	for _, bad := range []ExplorerDates{{StartDate: "2026-09-30", EndDate: "2026-09-01"}, {StartDate: "2026-12-01", EndDate: "2026-12-31"}, {StartDate: "x", EndDate: "2026-09-30"}} {
		if _, err := svc.LandingPagesIn(context.Background(), "project-1", bad, []string{"/"}); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if rows, err := svc.LandingPagesIn(context.Background(), "project-1", ExplorerDates{StartDate: "2026-09-01", EndDate: "2026-09-30"}, nil); err != nil || rows != nil || len(g.requests) != 1 {
		t.Errorf("no pages: %v %v, calls %d", rows, err, len(g.requests))
	}
}
