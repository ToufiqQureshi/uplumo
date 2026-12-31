package gsc

import (
	"context"
	"errors"
)

const breakdownRowLimit = 50

// BreakdownInput asks for the Brand or Search appearance split.
type BreakdownInput struct {
	PerformanceInput
	Dimension string `json:"dimension"`
}

// BreakdownMetrics are one row's numbers. Position is nil for Discover and
// Google News, which have no ranking position.
type BreakdownMetrics struct {
	Clicks      float64  `json:"clicks"`
	Impressions float64  `json:"impressions"`
	CTR         float64  `json:"ctr"`
	Position    *float64 `json:"position"`
}

// BreakdownRow is one key (BRANDED, a rich result, ...) with the previous
// period's numbers for the same key, or nil when there is none.
type BreakdownRow struct {
	Key string `json:"key"`
	BreakdownMetrics
	Previous *BreakdownMetrics `json:"previous"`
}

func breakdownMetrics(clicks, impressions, ctr, position float64, searchType string) BreakdownMetrics {
	metrics := BreakdownMetrics{Clicks: clicks, Impressions: impressions, CTR: ctr}
	if SearchTypeHasPosition(searchType) && impressions > 0 && position > 0 {
		metrics.Position = &position
	}
	return metrics
}

// GetBreakdown splits clicks by Google's brandedClassification or
// searchAppearance: 2 free Search Console reads (current and previous
// period, in parallel), or 1 when the previous period is older than Google's
// 16 months. Google gives the brand split only for domain properties with
// enough searches (zero rows otherwise, not an error).
func (s *Service) GetBreakdown(ctx context.Context, organizationID, projectID string, input BreakdownInput) (map[string]any, error) {
	if input.Dimension != BrandedClassification && input.Dimension != "searchAppearance" {
		return nil, validationError("dimension must be brandedClassification or searchAppearance.")
	}
	if input.Dimension == BrandedClassification && (input.QueryFilter != nil || !SearchTypeHasQueries(input.SearchType)) {
		return nil, validationError("The brand split cannot be combined with a keyword filter or used for this search type.")
	}
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		if errors.Is(err, ErrConnectionNotFound) {
			return map[string]any{"connected": false}, nil
		}
		return nil, err
	}
	now := s.now()
	window, err := resolveDateRange(input.PerformanceInput, now)
	if err != nil {
		return nil, err
	}
	previous, err := comparisonWindow(input.PerformanceInput, window, now)
	if err != nil {
		return nil, err
	}
	comparisonAvailable := previous.StartDate >= subtractUTCMonths(now, 16).Format("2006-01-02")
	currentInput := input.PerformanceInput
	currentInput.StartDate, currentInput.EndDate, currentInput.DateRange = window.StartDate, window.EndDate, ""
	requests := make([]SearchRequest, 0, 2)
	current, err := BuildSearchAnalyticsRequest(currentInput, []string{input.Dimension}, breakdownRowLimit, 0, now)
	if err != nil {
		return nil, err
	}
	requests = append(requests, current)
	if comparisonAvailable {
		previousInput := currentInput
		previousInput.StartDate, previousInput.EndDate = previous.StartDate, previous.EndDate
		previousRequest, buildErr := BuildSearchAnalyticsRequest(previousInput, []string{input.Dimension}, breakdownRowLimit, 0, now)
		if buildErr != nil {
			return nil, buildErr
		}
		requests = append(requests, previousRequest)
	} else {
		previous = dateWindow{}
	}
	answers, err := s.fetchSearchAnalyticsRows(ctx, client, connection.SiteURL, requests...)
	if err != nil {
		mapped := mapProviderError(err)
		if expectedGrantFailure(mapped) {
			return map[string]any{"connected": false}, nil
		}
		return nil, mapped
	}
	searchType := input.SearchType
	previousByKey := map[string]DimensionRow{}
	var earlierRows []DimensionRow
	if comparisonAvailable {
		earlierRows = toDimensionRows(answers[1])
		for _, row := range earlierRows {
			previousByKey[row.Key] = row
		}
	}
	rows := []BreakdownRow{}
	for _, row := range toDimensionRows(answers[0]) {
		item := BreakdownRow{Key: row.Key, BreakdownMetrics: breakdownMetrics(row.Clicks, row.Impressions, row.CTR, row.Position, searchType)}
		if before, ok := previousByKey[row.Key]; ok {
			metrics := breakdownMetrics(before.Clicks, before.Impressions, before.CTR, before.Position, searchType)
			item.Previous = &metrics
			delete(previousByKey, row.Key)
		}
		rows = append(rows, item)
	}
	if input.Dimension == "searchAppearance" {
		for _, before := range earlierRows {
			if _, matched := previousByKey[before.Key]; matched {
				metrics := breakdownMetrics(before.Clicks, before.Impressions, before.CTR, before.Position, searchType)
				rows = append(rows, BreakdownRow{Key: before.Key, Previous: &metrics})
			}
		}
	}
	// Totals are the sum of the rows: exact for the brand split (every click
	// is branded or not), but a search appearance row can overlap another.
	sum := sumSearchTotals(answers[0])
	return map[string]any{
		"connected": true,
		"dimension": input.Dimension,
		"range":     map[string]any{"startDate": window.StartDate, "endDate": window.EndDate, "prevStartDate": previous.StartDate, "prevEndDate": previous.EndDate, "comparisonAvailable": comparisonAvailable},
		"rows":      rows,
		"totals":    breakdownMetrics(sum.Clicks, sum.Impressions, sum.CTR, sum.Position, searchType),
	}, nil
}
