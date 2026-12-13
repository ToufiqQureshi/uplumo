package gsc

import (
	"context"
	"fmt"
)

// totalsDayLimit is the most days one totals read covers.
const totalsDayLimit = 500

// GetTotals returns the site's web-search clicks and impressions for one date
// range, summed from its daily rows: a single free Search Console read (final
// data). A site with no data in the range returns zero totals.
func (s *Service) GetTotals(ctx context.Context, organizationID, projectID, startDate, endDate string) (SearchRow, error) {
	rows, err := s.GetDailyRows(ctx, organizationID, projectID, startDate, endDate)
	if err != nil {
		return SearchRow{}, err
	}
	return SumRows(rows), nil
}

// GetDailyRows returns the site's web-search rows per day (final data), one
// free Search Console read. Keys[0] is the date.
func (s *Service) GetDailyRows(ctx context.Context, organizationID, projectID, startDate, endDate string) ([]SearchRow, error) {
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		return nil, err
	}
	if !validDate(startDate) || !validDate(endDate) || startDate > endDate {
		return nil, validationError("Dates must be valid YYYY-MM-DD values with startDate on or before endDate.")
	}
	request := SearchRequest{StartDate: startDate, EndDate: endDate, Dimensions: []string{"date"}, RowLimit: totalsDayLimit, Type: "web", DataState: "final", AggregationType: "auto"}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return nil, fmt.Errorf("query Search Console totals: %w", mapProviderError(err))
	}
	return rows, nil
}

// SumRows adds daily rows into one total, with CTR and the
// impression-weighted position.
func SumRows(rows []SearchRow) SearchRow {
	var total SearchRow
	var weighted float64
	for _, row := range rows {
		total.Clicks += row.Clicks
		total.Impressions += row.Impressions
		weighted += row.Position * row.Impressions
	}
	if total.Impressions > 0 {
		total.CTR = total.Clicks / total.Impressions
		total.Position = weighted / total.Impressions
	}
	return total
}
