package gsc

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestFilteredOpportunityInputsApplyEveryRegexBeforeReadingCandidates(t *testing.T) {
	stub := &insightsStub{rows: func(SearchRequest) []SearchRow { return nil }}
	svc := insightsService(stub)
	filters := OpportunityFilters{IncludePages: `/guides/`, ExcludePages: `\.pdf$`, IncludeQueries: `(?i)(?:fit|size)`, ExcludeQueries: `^brand`}
	if _, err := svc.GetFilteredOpportunityInputs(t.Context(), "org", "proj", OpportunityFilters{IncludePages: `(?=abc)`}); !IsValidationError(err) || len(stub.requests) != 0 {
		t.Fatalf("unsupported regex reached Google: %v, %d reads", err, len(stub.requests))
	}
	if _, err := svc.GetFilteredOpportunityInputs(t.Context(), "org", "proj", filters); err != nil {
		t.Fatal(err)
	}
	want := []DimensionFilter{
		{Dimension: "page", Operator: "includingRegex", Expression: filters.IncludePages},
		{Dimension: "page", Operator: "excludingRegex", Expression: filters.ExcludePages},
		{Dimension: "query", Operator: "includingRegex", Expression: filters.IncludeQueries},
		{Dimension: "query", Operator: "excludingRegex", Expression: filters.ExcludeQueries},
	}
	if len(stub.requests) != 6 {
		t.Fatalf("free reads = %d, want 6", len(stub.requests))
	}
	for _, req := range stub.requests {
		if len(req.DimensionFilterGroups) != 1 || req.DimensionFilterGroups[0].GroupType != "and" || !slices.Equal(req.DimensionFilterGroups[0].Filters, want) {
			t.Fatalf("unexpected filters: %+v", req.DimensionFilterGroups)
		}
	}
}

func TestGetOpportunityInputsLeavesOutBrandAndBuildsTheSiteCurve(t *testing.T) {
	stub := &insightsStub{rows: func(r SearchRequest) []SearchRow {
		if strings.Join(r.Dimensions, ",") != "query,page" {
			return nil
		}
		rows := []SearchRow{qp("acme login", "/", 90, 100, 1)}
		// Ten non-brand searches at position 3 with a 10% click rate give the
		// site its own curve there (the rule needs 8 searches to trust it).
		for i := range 10 {
			rows = append(rows, qp(fmt.Sprintf("topic %d", i), "/t", 10, 100, 3))
		}
		return rows
	}}
	got, err := insightsService(stub).GetOpportunityInputs(context.Background(), "org", "proj", []string{"Acme"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Connected || got.WindowDays < 80 || got.WindowDays > 95 {
		t.Fatalf("inputs = %+v (a three-month window)", got)
	}
	for _, q := range got.Queries {
		if strings.Contains(q.Query, "acme") {
			t.Fatalf("a branded search reached the opportunities: %q", q.Query)
		}
	}
	if len(got.Queries) != 10 {
		t.Fatalf("queries = %d, want the 10 non-brand searches", len(got.Queries))
	}
	if ctr := got.CTRCurve[3]; ctr < 0.0999 || ctr > 0.1001 {
		t.Fatalf("site curve at position 3 = %v, want 0.10 (from the site's own searches)", ctr)
	}
	if _, ok := got.CTRCurve[1]; ok {
		t.Fatal("a position with too few searches must not get a curve value")
	}
	if len(stub.requests) != 6 {
		t.Fatalf("free reads = %d, want the 6 of one analysis", len(stub.requests))
	}
}

func TestGetOpportunityInputsNotConnected(t *testing.T) {
	s := &Service{Connections: missingConnection{}, NewClient: func(string, string) SearchClient { return &insightsStub{} }}
	got, err := s.GetOpportunityInputs(context.Background(), "o", "p", nil)
	if err != nil || got.Connected || len(got.Queries) != 0 {
		t.Fatalf("got %+v, %v; want an empty, not connected answer", got, err)
	}
}

func TestGetQueryMetricsFiltersOneSearchAndPage(t *testing.T) {
	stub := &insightsStub{rows: func(SearchRequest) []SearchRow {
		return []SearchRow{{Keys: []string{"red shoes"}, Clicks: 12, Impressions: 300, Position: 6.5}}
	}}
	got, found, err := insightsService(stub).GetQueryMetrics(context.Background(), "o", "p", "red shoes", "https://example.test/a")
	if err != nil || !found || got.Clicks != 12 || got.Position != 6.5 {
		t.Fatalf("got %+v found=%v err=%v", got, found, err)
	}
	if len(stub.requests) != 1 {
		t.Fatalf("reads = %d, want 1", len(stub.requests))
	}
	filters := stub.requests[0].DimensionFilterGroups[0].Filters
	if len(filters) != 2 || filters[0].Operator != "equals" && filters[1].Operator != "equals" {
		t.Fatalf("filters = %+v", filters)
	}
	empty := &insightsStub{rows: func(SearchRequest) []SearchRow { return nil }}
	if _, found, err := insightsService(empty).GetQueryMetrics(context.Background(), "o", "p", "gone", ""); err != nil || found {
		t.Fatalf("a search Google does not show: found=%v err=%v", found, err)
	}
}
