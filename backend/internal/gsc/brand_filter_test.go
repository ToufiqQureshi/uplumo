package gsc

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func callReport(t *testing.T, service *Service, route, body string) error {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), "POST", "/api/v1/projects/project/gsc/search-performance/"+route, strings.NewReader(body))
	run := runPerformanceReport
	if route == "table" {
		run = runPerformanceTable
	}
	_, err := run(service, httptest.NewRecorder(), request, "org", "project")
	return err
}

func brandFilterOf(request SearchRequest) string {
	for _, group := range request.DimensionFilterGroups {
		for _, filter := range group.Filters {
			if filter.Dimension == BrandedClassification && filter.Operator == "equals" {
				return filter.Expression
			}
		}
	}
	return ""
}

func TestBrandFilterReachesEveryRead(t *testing.T) {
	tests := []struct{ name, route, body, want string }{
		{"report, non-brand", "report", `{"brand":"NON_BRANDED","dateRange":"last_28_days"}`, "NON_BRANDED"},
		{"report, brand with country and device", "report", `{"brand":"BRANDED","country":"IND","device":"MOBILE"}`, "BRANDED"},
		{"keyword table", "table", `{"brand":"NON_BRANDED","dimension":"query"}`, "NON_BRANDED"},
		{"page table with a page filter", "table", `{"brand":"BRANDED","dimension":"page","pageFilter":{"operator":"contains","expression":"/blog"}}`, "BRANDED"},
		{"no brand sends no brand filter", "report", `{}`, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &performanceClientStub{rows: []SearchRow{{Keys: []string{"x"}, Clicks: 1, Impressions: 10, CTR: .1, Position: 3}}}
			if err := callReport(t, breakdownService(client), test.route, test.body); err != nil {
				t.Fatal(err)
			}
			requests := client.requestSnapshot()
			if len(requests) == 0 {
				t.Fatal("no read reached Search Console")
			}
			for _, request := range requests {
				if got := brandFilterOf(request); got != test.want {
					t.Fatalf("brand filter = %q, want %q in %+v", got, test.want, request)
				}
				if err := ValidateSearchRequest(request); err != nil {
					t.Fatalf("Google would refuse this read: %v", err)
				}
			}
		})
	}
}

func TestBrandFilterRejectsWhatGoogleRefusesWithoutAnyRead(t *testing.T) {
	tests := []struct{ name, body string }{
		{"unknown value", `{"brand":"MAYBE"}`},
		{"lower case", `{"brand":"branded"}`},
		{"with a keyword filter", `{"brand":"BRANDED","queryFilter":{"operator":"contains","expression":"shoes"}}`},
		{"on discover", `{"brand":"NON_BRANDED","searchType":"discover"}`},
		{"on google news", `{"brand":"NON_BRANDED","searchType":"googleNews"}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := &performanceClientStub{}
			err := callReport(t, breakdownService(client), "report", test.body)
			if !IsValidationError(err) {
				t.Fatalf("err = %v, want a validation error", err)
			}
			if n := len(client.requestSnapshot()); n != 0 {
				t.Fatalf("%d reads reached Search Console", n)
			}
		})
	}
}

func TestClientRefusesBrandFilterWithKeywordFilter(t *testing.T) {
	request := SearchRequest{StartDate: "2026-05-01", EndDate: "2026-05-02", Dimensions: []string{"query"}, RowLimit: 10, Type: "web", DataState: "all",
		DimensionFilterGroups: []FilterGroup{{GroupType: "and", Filters: []DimensionFilter{
			{Dimension: BrandedClassification, Operator: "equals", Expression: "BRANDED"},
			{Dimension: "query", Operator: "contains", Expression: "x"},
		}}}}
	if err := ValidateSearchRequest(request); err == nil {
		t.Fatal("brand filter with a query filter passed validation")
	}
	request.DimensionFilterGroups[0].Filters = request.DimensionFilterGroups[0].Filters[:1]
	if err := ValidateSearchRequest(request); err != nil {
		t.Fatalf("brand filter alone refused: %v", err)
	}
	request.Type = "discover"
	request.Dimensions = []string{"page"}
	if err := ValidateSearchRequest(request); err == nil {
		t.Fatal("brand filter on Discover passed validation")
	}
}
