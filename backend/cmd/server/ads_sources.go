package main

import (
	"context"
	"fmt"

	"github.com/toufiqqureshi/uplumo/backend/internal/ads"
	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// adsSearch lets Uplumo Ads read the project's Search Console queries.
type adsSearch struct{ service *gsc.Service }

func (a adsSearch) Queries(ctx context.Context, org, project, startDate, endDate string) ([]ads.SearchQuery, error) {
	rows, err := a.service.GetQueryRows(ctx, org, project, startDate, endDate)
	if err != nil {
		return nil, err
	}
	out := make([]ads.SearchQuery, 0, len(rows))
	for _, row := range rows {
		if len(row.Keys) == 1 {
			out = append(out, ads.SearchQuery{Query: row.Keys[0], Clicks: row.Clicks, Impressions: row.Impressions, CTR: row.CTR, Position: row.Position})
		}
	}
	return out, nil
}

// adsAudience lets Uplumo Ads read the project's Google Analytics visitors by
// age or gender.
type adsAudience struct{ service *ga4.Service }

func (a adsAudience) Rows(ctx context.Context, project, breakdown string) ([]ads.AudienceRow, error) {
	dimension := map[string]string{"age": "userAgeBracket", "gender": "userGender"}[breakdown]
	if dimension == "" {
		return nil, fmt.Errorf("unsupported audience breakdown %q", breakdown)
	}
	report, err := a.service.RunReport(ctx, project, ga4.ReportInput{Kind: ga4.AudienceBreakdown, AudienceBreakdown: breakdown, Channel: "all"})
	if err != nil {
		return nil, err
	}
	rows, _ := report["rows"].([]map[string]any)
	out := make([]ads.AudienceRow, 0, len(rows))
	for _, row := range rows {
		value, _ := row[dimension].(string)
		users, _ := row["activeUsers"].(float64)
		events, _ := row["keyEvents"].(float64)
		out = append(out, ads.AudienceRow{Value: value, Users: users, KeyEvents: events})
	}
	return out, nil
}
