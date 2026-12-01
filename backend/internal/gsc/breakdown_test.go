package gsc

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

func breakdownService(client *performanceClientStub) *Service {
	return &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "sc-domain:example.test", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Now().UTC() },
	}
}

func callBreakdown(t *testing.T, service *Service, body string) (any, error) {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/projects/project/gsc/search-performance/breakdown", strings.NewReader(body))
	return runPerformanceBreakdown(service, httptest.NewRecorder(), request, "org", "project")
}

func TestBreakdownReadsOncePerPeriod(t *testing.T) {
	floor := subtractUTCMonths(time.Now().UTC(), 16)
	tests := []struct {
		name  string
		body  string
		reads int
	}{
		{"current and previous period", `{"dimension":"brandedClassification","dateRange":"last_28_days"}`, 2},
		{"search appearance also reads two periods", `{"dimension":"searchAppearance","dateRange":"last_7_days"}`, 2},
		{"previous period older than 16 months reads one", `{"dimension":"searchAppearance","startDate":"` + floor.AddDate(0, 0, 5).Format("2006-01-02") + `","endDate":"` + floor.AddDate(0, 0, 20).Format("2006-01-02") + `"}`, 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"BRANDED"}, Clicks: 5, Impressions: 50, CTR: .1, Position: 3}}}
			if _, err := callBreakdown(t, breakdownService(client), test.body); err != nil {
				t.Fatal(err)
			}
			requests := client.requestSnapshot()
			if len(requests) != test.reads {
				t.Fatalf("reads = %d, want %d", len(requests), test.reads)
			}
			for _, request := range requests {
				if len(request.Dimensions) != 1 || request.Dimensions[0] != strings.Split(strings.Split(test.body, `"dimension":"`)[1], `"`)[0] {
					t.Fatalf("request dimensions = %v", request.Dimensions)
				}
				if err := ValidateSearchRequest(request); err != nil {
					t.Fatalf("request would be refused by the client: %v", err)
				}
			}
		})
	}
}

func TestBreakdownRejectsBadInputWithoutAnyRead(t *testing.T) {
	tests := []struct{ name, body string }{
		{"other dimension", `{"dimension":"query"}`},
		{"missing dimension", `{}`},
		{"brand split with keyword filter", `{"dimension":"brandedClassification","queryFilter":{"operator":"contains","expression":"shoes"}}`},
		{"brand split on discover", `{"dimension":"brandedClassification","searchType":"discover"}`},
		{"unknown search type", `{"dimension":"searchAppearance","searchType":"podcasts"}`},
		{"keyword filter on google news", `{"dimension":"searchAppearance","searchType":"googleNews","queryFilter":{"operator":"contains","expression":"x"}}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &performanceClientStub{}
			_, err := callBreakdown(t, breakdownService(client), test.body)
			if !IsValidationError(err) {
				t.Fatalf("err = %v, want a validation error (HTTP 400)", err)
			}
			if n := len(client.requestSnapshot()); n != 0 {
				t.Fatalf("%d reads reached Search Console", n)
			}
		})
	}
}

func TestBreakdownBrandSplitKeepsKeywordFilterOutOfRequests(t *testing.T) {
	// A keyword filter plus brandedClassification is rejected by Google, so
	// the client validator must refuse it too.
	request := SearchRequest{StartDate: "2026-05-01", EndDate: "2026-05-02", Dimensions: []string{BrandedClassification}, RowLimit: 10, Type: "web", DataState: "all",
		DimensionFilterGroups: []FilterGroup{{GroupType: "and", Filters: []DimensionFilter{{Dimension: "query", Operator: "contains", Expression: "x"}}}}}
	if err := ValidateSearchRequest(request); err == nil {
		t.Fatal("brand split with a query filter passed validation")
	}
}

func TestBreakdownEmptyRowsIsNotAnError(t *testing.T) {
	// Google returns zero rows for the brand split on non-domain properties.
	client := &performanceClientStub{}
	got, err := callBreakdown(t, breakdownService(client), `{"dimension":"brandedClassification"}`)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"connected":true`) || !strings.Contains(string(encoded), `"rows":[]`) {
		t.Fatalf("response = %s", encoded)
	}
}

func TestBreakdownMatchesPreviousPeriodAndHidesDiscoverPosition(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"NON_BRANDED"}, Clicks: 8, Impressions: 80, CTR: .1, Position: 4}}}
	got, err := callBreakdown(t, breakdownService(client), `{"dimension":"brandedClassification"}`)
	if err != nil {
		t.Fatal(err)
	}
	result, ok := got.(map[string]any)
	if !ok {
		t.Fatalf("result = %T", got)
	}
	rows, ok := result["rows"].([]BreakdownRow)
	if !ok || len(rows) != 1 || rows[0].Previous == nil || rows[0].Position == nil || *rows[0].Position != 4 {
		t.Fatalf("rows = %+v", result["rows"])
	}

	client = &performanceClientStub{rows: []SearchRow{{Keys: []string{"https://x.test/"}, Clicks: 8, Impressions: 80, CTR: .1}}}
	got, err = callBreakdown(t, breakdownService(client), `{"dimension":"searchAppearance","searchType":"discover"}`)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"position":0`) || !strings.Contains(string(encoded), `"position":null`) {
		t.Fatalf("discover rows must carry a null position, got %s", encoded)
	}
}

func TestSearchTypesAreOneSourceOfTruth(t *testing.T) {
	for _, searchType := range SearchTypes {
		input := PerformanceInput{SearchType: searchType}
		if err := validatePerformanceInput(&input); err != nil {
			t.Fatalf("handler rejected %q: %v", searchType, err)
		}
		request := SearchRequest{StartDate: "2026-05-01", EndDate: "2026-05-02", Dimensions: []string{"page"}, RowLimit: 10, Type: searchType, DataState: "all"}
		if err := ValidateSearchRequest(request); err != nil {
			t.Fatalf("client rejected %q: %v", searchType, err)
		}
	}
	for _, want := range []string{"discover", "googleNews", "webMultimodal"} {
		if !slices.Contains(SearchTypes, want) {
			t.Fatalf("%s missing from SearchTypes", want)
		}
	}
	input := PerformanceInput{SearchType: "podcasts"}
	if err := validatePerformanceInput(&input); err == nil {
		t.Fatal("unknown search type accepted")
	}
}

func TestReportWithoutKeywordsNeverReadsQueries(t *testing.T) {
	// date x2, page x2, country, device; the 3 query reads are skipped.
	// Discover has no device data either, so its device read is skipped too.
	for searchType, wantReads := range map[string]int{"discover": 5, "googleNews": 6, "webMultimodal": 6} {
		t.Run(searchType, func(t *testing.T) {
			client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"https://example.test/"}, Clicks: 2, Impressions: 10}}}
			request := httptest.NewRequestWithContext(t.Context(), "POST", "/report", strings.NewReader(`{"dateRange":"last_7_days","searchType":"`+searchType+`"}`))
			got, err := runPerformanceReport(breakdownService(client), httptest.NewRecorder(), request, "org", "project")
			if err != nil {
				t.Fatal(err)
			}
			requests := client.requestSnapshot()
			if len(requests) != wantReads {
				t.Fatalf("reads = %d, want %d", len(requests), wantReads)
			}
			for _, read := range requests {
				if slices.Contains(read.Dimensions, "query") {
					t.Fatalf("a query read was sent for %s: %+v", searchType, read)
				}
				if err := ValidateSearchRequest(read); err != nil {
					t.Fatalf("client would refuse %+v: %v", read, err)
				}
			}
			report, ok := got.(map[string]any)
			if !ok || report["connected"] != true {
				t.Fatalf("report = %#v", got)
			}
			if devices, ok := report["devices"].([]DimensionRow); !ok || (searchType == "discover" && len(devices) != 0) {
				t.Fatalf("devices = %#v", report["devices"])
			}
		})
	}
}

func TestDiscoverRefusesDeviceFilterAndDeviceReads(t *testing.T) {
	input := PerformanceInput{SearchType: "discover", Device: "MOBILE"}
	if err := validatePerformanceInput(&input); !IsValidationError(err) {
		t.Fatalf("device filter on discover: err = %v", err)
	}
	read := SearchRequest{StartDate: "2026-05-01", EndDate: "2026-05-02", Dimensions: []string{"device"}, RowLimit: 10, Type: "discover", DataState: "all"}
	if err := ValidateSearchRequest(read); err == nil {
		t.Fatal("client accepted a device read for discover")
	}
	read.Type = "googleNews"
	if err := ValidateSearchRequest(read); err != nil {
		t.Fatalf("google news device read refused: %v", err)
	}
}

func TestOpenGoogleBreakerIsABusyAnswerNotAnInternalError(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/report", nil)
	writePerformanceError(slog.New(slog.DiscardHandler), recorder, request, mapProviderError(fmt.Errorf("read: %w", google.ErrTemporarilyUnavailable)))
	if recorder.Code != 503 || !strings.Contains(recorder.Body.String(), "gsc_busy") {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestTableAndExportRefuseKeywordsForDiscover(t *testing.T) {
	client := &performanceClientStub{}
	service := breakdownService(client)
	_, err := service.GetTable(t.Context(), "org", "project", TableInput{PerformanceInput: PerformanceInput{SearchType: "discover"}, Dimension: "query"})
	if !IsValidationError(err) {
		t.Fatalf("table err = %v", err)
	}
	_, err = service.ExportTable(t.Context(), "org", "project", ExportInput{PerformanceInput: PerformanceInput{SearchType: "googleNews"}, Dimension: "query"})
	if !IsValidationError(err) {
		t.Fatalf("export err = %v", err)
	}
	if _, err = service.GetTable(t.Context(), "org", "project", TableInput{PerformanceInput: PerformanceInput{SearchType: "discover"}, Dimension: "page"}); err != nil {
		t.Fatalf("pages must still work for discover: %v", err)
	}
	if n := len(client.requestSnapshot()); n != 1 {
		t.Fatalf("reads = %d, want only the page read", n)
	}
}

func TestBreakdownReadsTheComparisonWindowTheCallerChose(t *testing.T) {
	today := time.Now().UTC()
	day := func(offset int) string { return today.AddDate(0, 0, offset).Format("2006-01-02") }
	// The period is 10 days; the chosen earlier window is a year back, not
	// the 10 days just before it.
	body := fmt.Sprintf(`{"dimension":"searchAppearance","startDate":"%s","endDate":"%s","compareStartDate":"%s","compareEndDate":"%s"}`, day(-20), day(-11), day(-20-300), day(-11-300))
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"AMP"}, Clicks: 5, Impressions: 50, CTR: .1, Position: 3}}}
	answer, err := callBreakdown(t, breakdownService(client), body)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, request := range client.requestSnapshot() {
		seen[request.StartDate+".."+request.EndDate] = true
	}
	if len(seen) != 2 || !seen[day(-20)+".."+day(-11)] || !seen[day(-320)+".."+day(-311)] {
		t.Fatalf("windows read = %v", seen)
	}
	rangeInfo := answer.(map[string]any)["range"].(map[string]any)
	if rangeInfo["prevStartDate"] != day(-320) || rangeInfo["prevEndDate"] != day(-311) {
		t.Fatalf("range = %+v", rangeInfo)
	}
	// A window much longer than the period is refused before any read.
	client = &performanceClientStub{}
	bad := fmt.Sprintf(`{"dimension":"searchAppearance","startDate":"%s","endDate":"%s","compareStartDate":"%s","compareEndDate":"%s"}`, day(-20), day(-11), day(-120), day(-31))
	if _, err := callBreakdown(t, breakdownService(client), bad); !IsValidationError(err) || len(client.requestSnapshot()) != 0 {
		t.Fatalf("err = %v, reads = %d", err, len(client.requestSnapshot()))
	}
}

func TestPerformanceReportHandlerPassesTheComparisonDatesThrough(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"2026-09-10"}, Clicks: 4, Impressions: 40, Position: 5}}}
	service := &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/", ConnectedByUserID: "user"}},
		NewClient:   func(string, string) SearchClient { return client },
		Now:         func() time.Time { return time.Date(2026, time.November, 28, 12, 0, 0, 0, time.UTC) },
	}
	body := `{"startDate":"2026-10-01","endDate":"2026-10-28","compareStartDate":"2025-10-01","compareEndDate":"2025-10-28"}`
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/projects/project/gsc/search-performance/report", strings.NewReader(body))
	answer, err := runPerformanceReport(service, httptest.NewRecorder(), request, "org", "project")
	if err != nil {
		t.Fatal(err)
	}
	rangeInfo := answer.(map[string]any)["range"].(map[string]any)
	if rangeInfo["prevStartDate"] != "2025-10-01" || rangeInfo["prevEndDate"] != "2025-10-28" || rangeInfo["comparisonAvailable"] != true {
		t.Fatalf("range = %+v", rangeInfo)
	}
}
