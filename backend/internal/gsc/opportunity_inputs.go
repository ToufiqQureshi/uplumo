package gsc

import (
	"context"
	"errors"
	"strings"
)

// OpportunityPage is one page a search showed on.
type OpportunityPage struct {
	Page        string
	Clicks      float64
	Impressions float64
	Position    float64
}

// OpportunityQuery is one named search, every page it showed on summed.
type OpportunityQuery struct {
	Query       string
	Clicks      float64
	Impressions float64
	Position    float64
	Pages       []OpportunityPage
}

// OpportunityInputs is what the weekly opportunities feature needs from the
// free analysis: the site's non-brand searches and the findings of the
// existing rules. Nothing here costs more than the free Search Console reads
// GetInsights already makes.
type OpportunityInputs struct {
	Connected  bool
	StartDate  string
	EndDate    string
	WindowDays int
	// Truncated is true when Google's row cap hid some searches.
	Truncated      bool
	DecayAvailable bool
	// CTRCurve is the site's own median click-through rate at each position
	// 1-10, present only where the site has enough searches to trust it.
	CTRCurve map[int]float64
	// Queries are every non-brand search with its pages. The opportunity rules
	// choose their own impressions floor from these (see opportunities.Rules),
	// because a small site never reaches the free analysis floor.
	Queries         []OpportunityQuery
	CTRGaps         []CTRGap
	Cannibalization []Cannibalized
	Decaying        []Decay
	LosingPages     []PageChange
}

// GetOpportunityInputs reads the project's last three months of Search
// Console data (and the three before, twice) and returns the searches and
// findings the opportunities feature ranks. Branded searches, by the owner's
// brand names, are left out. It makes only free Search Console reads.
func (s *Service) GetOpportunityInputs(ctx context.Context, organizationID, projectID string, brandTerms []string) (*OpportunityInputs, error) {
	return s.opportunityInputs(ctx, organizationID, projectID, InsightsInput{
		PerformanceInput: PerformanceInput{DateRange: last3Months},
		BrandTerms:       brandTerms,
	})
}

// OpportunityFilters are RE2 patterns combined with AND before Google returns rows.
type OpportunityFilters struct {
	IncludePages   string `json:"includePages,omitempty"`
	ExcludePages   string `json:"excludePages,omitempty"`
	IncludeQueries string `json:"includeQueries,omitempty"`
	ExcludeQueries string `json:"excludeQueries,omitempty"`
}

// GetFilteredOpportunityInputs analyzes the pages and searches the customer chose.
func (s *Service) GetFilteredOpportunityInputs(ctx context.Context, org, project string, filters OpportunityFilters) (*OpportunityInputs, error) {
	input := InsightsInput{PerformanceInput: PerformanceInput{DateRange: last3Months}}
	for _, value := range []struct {
		dimension, operator, expression, label string
	}{
		{"page", "includingRegex", filters.IncludePages, "Pages to include"},
		{"page", "excludingRegex", filters.ExcludePages, "Pages to exclude"},
		{"query", "includingRegex", filters.IncludeQueries, "Searches to include"},
		{"query", "excludingRegex", filters.ExcludeQueries, "Searches to exclude"},
	} {
		expression := strings.TrimSpace(value.expression)
		if expression == "" {
			continue
		}
		filter := DimensionFilter{Dimension: value.dimension, Operator: value.operator, Expression: expression}
		if !validFilter(filter) {
			return nil, validationError(value.label + ": enter a valid Google RE2 pattern of up to 1,024 bytes.")
		}
		input.opportunityFilters = append(input.opportunityFilters, filter)
	}
	return s.opportunityInputs(ctx, org, project, input)
}

func (s *Service) opportunityInputs(ctx context.Context, organizationID, projectID string, input InsightsInput) (*OpportunityInputs, error) {
	insights, err := s.GetInsights(ctx, organizationID, projectID, input)
	if err != nil {
		return nil, err
	}
	if !insights.Connected || insights.opportunity == nil {
		return &OpportunityInputs{}, nil
	}
	return insights.opportunity, nil
}

func buildOpportunityInputs(stats []queryStat, terms []string, rules InsightRules, window dateWindow, coverage InsightsCoverage, gaps []CTRGap, cannibal []Cannibalized, decaying []Decay) *OpportunityInputs {
	_, curve := ctrCurve(stats, terms, rules)
	days := 0
	if start, ok := parseDate(window.StartDate); ok {
		if end, ok := parseDate(window.EndDate); ok {
			days = int(end.Sub(start).Hours()/24) + 1
		}
	}
	out := &OpportunityInputs{
		Connected: true, StartDate: window.StartDate, EndDate: window.EndDate, WindowDays: days,
		Truncated: coverage.Truncated, DecayAvailable: coverage.DecayAvailable,
		CTRCurve: curve,
		CTRGaps:  gaps, Cannibalization: cannibal, Decaying: decaying,
	}
	for _, q := range stats {
		if isBranded(q.query, terms) {
			continue
		}
		query := OpportunityQuery{Query: q.query, Clicks: q.clicks, Impressions: q.impressions, Position: q.position()}
		for _, p := range q.pages {
			query.Pages = append(query.Pages, OpportunityPage{Page: p.page, Clicks: p.clicks, Impressions: p.impressions, Position: p.position()})
		}
		out.Queries = append(out.Queries, query)
	}
	return out
}

// PageMetrics are one search's (and page's) numbers over a window.
type PageMetrics struct {
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	Position    float64 `json:"position"`
}

// GetQueryMetrics reads how one search (optionally on one page) did over the
// last 28 days Search Console has: one free read. Found is false when Google
// shows the search nowhere in that window.
func (s *Service) GetQueryMetrics(ctx context.Context, organizationID, projectID, query, page string) (PageMetrics, bool, error) {
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		return PageMetrics{}, false, err
	}
	input := PerformanceInput{DateRange: last28Days, QueryFilter: &TextFilter{Operator: "equals", Expression: query}}
	if page != "" {
		input.PageFilter = &TextFilter{Operator: "equals", Expression: page}
	}
	request, err := BuildSearchAnalyticsRequest(input, []string{"query"}, 1, 0, s.now())
	if err != nil {
		return PageMetrics{}, false, err
	}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return PageMetrics{}, false, mapProviderError(err)
	}
	if len(rows) == 0 {
		return PageMetrics{}, false, nil
	}
	return PageMetrics{Clicks: rows[0].Clicks, Impressions: rows[0].Impressions, Position: rows[0].Position}, true, nil
}

// IsNotConnected reports whether err means the project has no Search Console
// connection or its grant no longer works.
func IsNotConnected(err error) bool {
	return errors.Is(err, ErrConnectionNotFound) || expectedGrantFailure(err)
}
