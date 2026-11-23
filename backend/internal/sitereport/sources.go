package sitereport

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/ranktracking"
)

const day = "2006-01-02"

var errSearchRangeUnavailable = errors.New("Search Console cannot cover the full report period")

// GSC reads Search Console through the project's own connection. Google does
// not bill these reads, and one report makes at most 10 of them.
type GSC struct{ Service *gsc.Service }

// Search returns the period's totals, trend, top rows and movers.
func (g GSC) Search(ctx context.Context, organizationID, projectID string, p Period) (*Search, error) {
	if g.Service == nil {
		return nil, ErrNotConnected
	}
	start, end := p.Start.Format(day), p.End.Format(day)
	raw, err := g.Service.GetPerformance(ctx, organizationID, projectID, gsc.PerformanceInput{StartDate: start, EndDate: end})
	if err != nil {
		return nil, err
	}
	var perf struct {
		Connected bool `json:"connected"`
		Range     struct {
			ComparisonAvailable bool   `json:"comparisonAvailable"`
			StartDate           string `json:"startDate"`
		} `json:"range"`
		Totals           Totals            `json:"totals"`
		PrevTotals       Totals            `json:"prevTotals"`
		Daily            []SearchDay       `json:"daily"`
		StrikingDistance []Opportunity     `json:"strikingDistance"`
		Countries        []Row             `json:"countries"`
		QueryGains       []gsc.QueryChange `json:"queryGains"`
		QueryLosses      []gsc.QueryChange `json:"queryLosses"`
	}
	if err := roundTrip(raw, &perf); err != nil {
		return nil, fmt.Errorf("decode search performance: %w", err)
	}
	if !perf.Connected {
		return nil, ErrNotConnected
	}
	if perf.Range.StartDate != start {
		return nil, errSearchRangeUnavailable
	}
	_, pages, err := g.Service.GetPageRows(ctx, organizationID, projectID, start, end)
	if err != nil {
		return nil, fmt.Errorf("load top pages: %w", err)
	}
	queries, err := g.Service.GetQueryRows(ctx, organizationID, projectID, start, end)
	if err != nil {
		return nil, fmt.Errorf("load top queries: %w", err)
	}
	out := &Search{
		// A previous period with no impressions is a site that was not in
		// Search yet: "was 0" there would read as growth from nothing.
		Current: perf.Totals, Previous: perf.PrevTotals, HasPrevious: perf.Range.ComparisonAvailable && perf.PrevTotals.Impressions > 0,
		Daily: perf.Daily, TopQueries: topRows(queries), TopPages: topRows(pages),
		Gains: changes(perf.QueryGains), Losses: changes(perf.QueryLosses),
		Opportunities: firstN(perf.StrikingDistance, 15), Countries: firstN(perf.Countries, 10),
	}
	if !out.HasPrevious {
		// Every search is "rising" against an empty period: say nothing.
		out.Gains, out.Losses = nil, nil
	}
	out.Daily = fillDays(p, out.Daily, func(d SearchDay) string { return d.Date }, func(date string) SearchDay { return SearchDay{Date: date} })
	return out, nil
}

func topRows(rows []gsc.SearchRow) []Row {
	out := make([]Row, 0, len(rows))
	for _, r := range rows {
		if len(r.Keys) == 0 || r.Keys[0] == "" {
			continue
		}
		out = append(out, Row{Key: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions, CTR: r.CTR, Position: r.Position})
	}
	slices.SortStableFunc(out, func(a, b Row) int {
		if c := cmp.Compare(b.Clicks, a.Clicks); c != 0 {
			return c
		}
		return cmp.Compare(b.Impressions, a.Impressions)
	})
	return firstN(out, maxTableRows)
}

func changes(rows []gsc.QueryChange) []Change {
	out := make([]Change, 0, len(rows))
	for _, r := range rows {
		if r.Query == "" {
			continue
		}
		out = append(out, Change{Key: r.Query, Clicks: r.Clicks, PrevClicks: r.PrevClicks, Position: r.Position, PrevPosition: r.PrevPosition})
	}
	return firstN(out, 10)
}

// PageRows reads every page's clicks for the period and the one before, for
// "pages you choose" widgets: two free Search Console reads.
func (g GSC) PageRows(ctx context.Context, organizationID, projectID string, p Period) (*PageRows, error) {
	if g.Service == nil {
		return nil, ErrNotConnected
	}
	read := func(start, end time.Time) ([]Row, error) {
		_, rows, err := g.Service.GetPageRows(ctx, organizationID, projectID, start.Format(day), end.Format(day))
		if err != nil {
			return nil, err
		}
		out := make([]Row, 0, len(rows))
		for _, r := range rows {
			if len(r.Keys) > 0 && r.Keys[0] != "" {
				out = append(out, Row{Key: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions, CTR: r.CTR, Position: r.Position})
			}
		}
		return out, nil
	}
	current, err := read(p.Start, p.End)
	if err != nil {
		return nil, fmt.Errorf("load page rows: %w", err)
	}
	previous, err := read(p.PrevStart, p.PrevEnd)
	if err != nil {
		return nil, fmt.Errorf("load previous page rows: %w", err)
	}
	return &PageRows{Current: current, Previous: previous}, nil
}

// GA4 reads Google Analytics for the whole site through the project's own
// connection. The overview is one free batch read; chosen pages one more.
type GA4 struct{ Service *ga4.Service }

func (g GA4) connected(ctx context.Context, projectID string) error {
	if g.Service == nil || g.Service.Connections == nil {
		return ErrNotConnected
	}
	if _, err := g.Service.Connections.GetByProjectID(ctx, projectID); err != nil {
		if errors.Is(err, ga4.ErrConnectionNotFound) {
			return ErrNotConnected
		}
		return fmt.Errorf("load analytics connection: %w", err)
	}
	return nil
}

func explorerDates(p Period) ga4.ExplorerDates {
	return ga4.ExplorerDates{StartDate: p.Start.Format(day), EndDate: p.End.Format(day)}
}

// Site returns totals, daily visits by channel, audience and landing pages.
func (g GA4) Site(ctx context.Context, projectID string, p Period) (*SiteTraffic, error) {
	if err := g.connected(ctx, projectID); err != nil {
		return nil, err
	}
	overview, err := g.Service.GetExplorerOverview(ctx, projectID, explorerDates(p))
	if err != nil {
		return nil, err
	}
	return &SiteTraffic{ExplorerOverview: overview}, nil
}

// Pages returns landing pages with the chosen metrics for both periods.
func (g GA4) Pages(ctx context.Context, projectID string, p Period, metrics []string) (*ga4.ExplorerReport, error) {
	if err := g.connected(ctx, projectID); err != nil {
		return nil, err
	}
	report, err := g.Service.RunExplorerReport(ctx, projectID, ga4.ExplorerReportInput{
		ExplorerDates: explorerDates(p), Dimensions: []string{"landingPage"}, Metrics: metrics, Limit: 250,
	})
	if err != nil {
		return nil, err
	}
	return &report, nil
}

// RankTracking reads stored rank snapshots; it never starts a paid check.
type RankTracking struct{ Service *ranktracking.Service }

// Rankings returns the tracked keywords of the config for the project
// domain, or nil when nothing is tracked yet.
func (r RankTracking) Rankings(ctx context.Context, projectID, domain string, p Period) (*Rankings, error) {
	if r.Service == nil {
		return nil, nil
	}
	configs, err := r.Service.ListConfigSummaries(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list rank tracking configs: %w", err)
	}
	var chosen *ranktracking.ConfigSummary
	for i := range configs {
		c := &configs[i]
		// A newer run that is still going or failed must not hide the
		// results earlier runs saved: any saved check counts.
		if c.KeywordCount == 0 || (c.LastRunCompletedAt == nil && c.LastCheckedAt == nil) {
			continue
		}
		if chosen == nil || strings.EqualFold(c.Domain, domain) && !strings.EqualFold(chosen.Domain, domain) {
			chosen = c
		}
	}
	if chosen == nil {
		return nil, nil
	}
	compare := "30d"
	switch {
	case p.Days <= 7:
		compare = "7d"
	case p.Days > 30:
		compare = "90d"
	}
	latest, err := r.Service.LatestResults(ctx, projectID, chosen.ID, compare)
	if err != nil {
		return nil, fmt.Errorf("load rank results: %w", err)
	}
	device := "desktop"
	if chosen.Devices == "mobile" {
		device = "mobile"
	}
	out := &Rankings{Domain: chosen.Domain, Device: device, Comparison: compare}
	if chosen.LocationName != nil {
		out.Location = *chosen.LocationName
	}
	if latest.Run != nil {
		out.CheckedAt = latest.Run.LastCheckedAt
	}
	for _, row := range latest.Rows {
		result := row.Desktop
		if device == "mobile" {
			result = row.Mobile
		}
		if result.CheckedAt == nil {
			continue
		}
		item := RankRow{Keyword: row.Keyword, Position: result.Position, Previous: result.PreviousPosition, Volume: row.SearchVolume, CheckedAt: result.CheckedAt}
		if result.RankingURL != nil {
			item.URL = *result.RankingURL
		}
		for _, competitor := range result.Competitors {
			if competitor.Rank <= 0 || competitor.Domain == "" || matchesDomain(evidenceDomain(competitor.Domain), chosen.Domain) {
				continue
			}
			item.Competitors = append(item.Competitors, CompetitorRank{Rank: competitor.Rank, Domain: competitor.Domain, URL: competitor.URL})
		}
		out.Rows = append(out.Rows, item)
	}
	summarizeRanks(out)
	return out, nil
}

func summarizeRanks(r *Rankings) {
	r.Total = len(r.Rows)
	for _, row := range r.Rows {
		switch {
		case row.Position == nil:
			r.NotRanking++
		case *row.Position <= 3:
			r.Top3++
			r.Top10++
			r.Top20++
		case *row.Position <= 10:
			r.Top10++
			r.Top20++
		case *row.Position <= 20:
			r.Top20++
		}
		switch change := row.Change(); {
		case change > 0:
			r.Improved++
		case change < 0, row.Position == nil && row.Previous != nil:
			r.Declined++
		}
	}
	slices.SortStableFunc(r.Rows, func(a, b RankRow) int {
		switch {
		case a.Position == nil && b.Position == nil:
			return strings.Compare(a.Keyword, b.Keyword)
		case a.Position == nil:
			return 1
		case b.Position == nil:
			return -1
		}
		return cmp.Compare(*a.Position, *b.Position)
	})
}

func firstN[T any](rows []T, n int) []T {
	if len(rows) > n {
		return rows[:n]
	}
	return rows
}

func roundTrip(in any, out any) error {
	raw, err := json.Marshal(in)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// fillDays returns one row per day of the period, in date order. Google
// leaves out days with no data; without them a chart would draw 21 Oct and
// 30 Oct one step apart.
func fillDays[T any](p Period, rows []T, date func(T) string, empty func(string) T) []T {
	byDate := make(map[string]T, len(rows))
	for _, row := range rows {
		byDate[date(row)] = row
	}
	out := make([]T, 0, p.Days)
	for d := p.Start; !d.After(p.End); d = d.AddDate(0, 0, 1) {
		key := d.Format(day)
		if row, ok := byDate[key]; ok {
			out = append(out, row)
		} else {
			out = append(out, empty(key))
		}
	}
	return out
}
