package gsc

import (
	"context"
	"fmt"
)

// GetCountryRows returns the top countries for a bounded date range, for
// server-side joins with other project reports: one free read.
func (s *Service) GetCountryRows(ctx context.Context, organizationID, projectID, startDate, endDate string) ([]DimensionRow, error) {
	connection, client, err := s.client(ctx, organizationID, projectID)
	if err != nil {
		return nil, err
	}
	if !validDate(startDate) || !validDate(endDate) || startDate > endDate {
		return nil, validationError("Dates must be valid YYYY-MM-DD values with startDate on or before endDate.")
	}
	request := SearchRequest{StartDate: startDate, EndDate: endDate, Dimensions: []string{"country"}, RowLimit: countryRowLimit, Type: "web", DataState: "all"}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return nil, fmt.Errorf("query Search Console country rows: %w", mapProviderError(err))
	}
	return toDimensionRows(rows), nil
}
