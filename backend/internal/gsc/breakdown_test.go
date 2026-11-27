package gsc

import (
	"encoding/json"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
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
	for _, searchType := range []string{"discover", "googleNews", "webMultimodal"} {
		t.Run(searchType, func(t *testing.T) {
			client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"https://example.test/"}, Clicks: 2, Impressions: 10}}}
			request := httptest.NewRequestWithContext(t.Context(), "POST", "/report", strings.NewReader(`{"dateRange":"last_7_days","searchType":"`+searchType+`"}`))
			got, err := runPerformanceReport(breakdownService(client), httptest.NewRecorder(), request, "org", "project")
			if err != nil {
				t.Fatal(err)
			}
			requests := client.requestSnapshot()
			// date x2, page x2, country, device. The 3 query reads are skipped.
			if len(requests) != 6 {
				t.Fatalf("reads = %d, want 6", len(requests))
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
		})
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
