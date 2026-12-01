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
	"golang.org/x/sync/errgroup"
)

const day = "2006-01-02"

var errSearchRangeUnavailable = errors.New("Search Console cannot cover the full report period")

// GSC reads Search Console through the project's own connection. Google does
// not bill these reads, and one report makes at most 13 of them.
type GSC struct{ Service *gsc.Service }

// Search returns the period's totals, trend, top rows and movers, each with
// its value in the comparison window.
func (g GSC) Search(ctx context.Context, organizationID, projectID string, p Period) (*Search, error) {
	if g.Service == nil {
		return nil, ErrNotConnected
	}
	start, end := p.Start.Format(day), p.End.Format(day)
	raw, err := g.Service.GetPerformance(ctx, organizationID, projectID, gsc.PerformanceInput{
		StartDate: start, EndDate: end, CompareStartDate: p.PrevStart.Format(day), CompareEndDate: p.PrevEnd.Format(day)})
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
		PrevDaily        []SearchDay       `json:"prevDaily"`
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
	// A previous period with no impressions is a site that was not in
	// Search yet: "was 0" there would read as growth from nothing.
	hasPrevious := perf.Range.ComparisonAvailable && perf.PrevTotals.Impressions > 0
	// Free Search Console reads, run together: this period's pages and
	// searches, and (only when there is something to compare with) the same
	// three tables for the comparison window.
	var pages, queries, prevPages, prevQueries []gsc.SearchRow
	var prevCountries []gsc.DimensionRow
	var group errgroup.Group
	group.Go(func() (err error) {
		_, pages, err = g.Service.GetPageRows(ctx, organizationID, projectID, start, end)
		return wrapErr("load top pages", err)
	})
	group.Go(func() (err error) {
		queries, err = g.Service.GetQueryRows(ctx, organizationID, projectID, start, end)
		return wrapErr("load top queries", err)
	})
	if hasPrevious {
		prevStart, prevEnd := p.PrevStart.Format(day), p.PrevEnd.Format(day)
		group.Go(func() (err error) {
			_, prevPages, err = g.Service.GetPageRows(ctx, organizationID, projectID, prevStart, prevEnd)
			return wrapErr("load previous top pages", err)
		})
		group.Go(func() (err error) {
			prevQueries, err = g.Service.GetQueryRows(ctx, organizationID, projectID, prevStart, prevEnd)
			return wrapErr("load previous top queries", err)
		})
		group.Go(func() (err error) {
			prevCountries, err = g.Service.GetCountryRows(ctx, organizationID, projectID, prevStart, prevEnd)
			return wrapErr("load previous countries", err)
		})
	}
	if err := group.Wait(); err != nil {
		return nil, err
	}
	out := &Search{
		Current: perf.Totals, Previous: perf.PrevTotals, HasPrevious: hasPrevious, CompareUnavailable: !perf.Range.ComparisonAvailable,
		Daily: perf.Daily, TopQueries: topRows(queries), TopPages: topRows(pages),
		Gains: changes(perf.QueryGains), Losses: changes(perf.QueryLosses),
		Opportunities: firstN(perf.StrikingDistance, 15), Countries: firstN(perf.Countries, 10),
	}
	out.Daily = fillDays(p, out.Daily, func(d SearchDay) string { return d.Date }, func(date string) SearchDay { return SearchDay{Date: date} })
	if !hasPrevious {
		// Every search is "rising" against an empty period: say nothing.
		out.Gains, out.Losses = nil, nil
		return out, nil
	}
	base := Period{Days: p.BaseDays(), Start: p.PrevStart, End: p.PrevEnd}
	out.PrevDaily = fillDays(base, perf.PrevDaily, func(d SearchDay) string { return d.Date }, func(date string) SearchDay { return SearchDay{Date: date} })
	attachPrevious(out.TopQueries, prevQueries)
	attachPrevious(out.TopPages, prevPages)
	attachPrevious(out.Countries, countryRows(prevCountries))
	out.PageGains, out.PageLosses = clickMovers(pages, prevPages)
	return out, nil
}

func wrapErr(what string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

func countryRows(rows []gsc.DimensionRow) []gsc.SearchRow {
	out := make([]gsc.SearchRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, gsc.SearchRow{Keys: []string{r.Key}, Clicks: r.Clicks, Impressions: r.Impressions, CTR: r.CTR, Position: r.Position})
	}
	return out
}

// attachPrevious sets each row's Prev from the comparison window's rows.
// A row the earlier window did not have keeps a nil Prev: it is new.
func attachPrevious(rows []Row, prev []gsc.SearchRow) {
	byKey := make(map[string]Row, len(prev))
	for _, r := range prev {
		if len(r.Keys) > 0 && r.Keys[0] != "" {
			byKey[r.Keys[0]] = Row{Key: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions, CTR: r.CTR, Position: r.Position}
		}
	}
	for i := range rows {
		if before, ok := byKey[rows[i].Key]; ok {
			rows[i].Prev = &before
		}
	}
}

// moverLimit is how many gaining and losing pages a report keeps.
const moverLimit = 5

// clickMovers lists the keys whose clicks rose and fell most between the
// earlier window and this period. A key missing from one side counts as 0
// clicks there.
func clickMovers(current, previous []gsc.SearchRow) (gains, losses []Change) {
	type pair struct{ now, before gsc.SearchRow }
	byKey := map[string]*pair{}
	for _, r := range current {
		if len(r.Keys) > 0 && r.Keys[0] != "" {
			byKey[r.Keys[0]] = &pair{now: r}
		}
	}
	for _, r := range previous {
		if len(r.Keys) == 0 || r.Keys[0] == "" {
			continue
		}
		if x, ok := byKey[r.Keys[0]]; ok {
			x.before = r
		} else {
			byKey[r.Keys[0]] = &pair{before: r}
		}
	}
	for key, x := range byKey {
		c := Change{Key: key, Clicks: x.now.Clicks, PrevClicks: x.before.Clicks, Position: x.now.Position, PrevPosition: x.before.Position}
		switch d := c.Clicks - c.PrevClicks; {
		case d >= 1:
			gains = append(gains, c)
		case d <= -1:
			losses = append(losses, c)
		}
	}
	slices.SortFunc(gains, func(a, b Change) int {
		return cmp.Or(cmp.Compare(b.Clicks-b.PrevClicks, a.Clicks-a.PrevClicks), strings.Compare(a.Key, b.Key))
	})
	slices.SortFunc(losses, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Clicks-a.PrevClicks, b.Clicks-b.PrevClicks), strings.Compare(a.Key, b.Key))
	})
	return firstN(gains, moverLimit), firstN(losses, moverLimit)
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
	return ga4.ExplorerDates{StartDate: p.Start.Format(day), EndDate: p.End.Format(day), CompareStartDate: p.PrevStart.Format(day), CompareEndDate: p.PrevEnd.Format(day)}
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
	// One more free read: the earlier numbers of exactly the pages this
	// period lists, so no page is compared with a guessed zero.
	pages := make([]string, 0, len(overview.LandingPages))
	for _, row := range overview.LandingPages {
		if page := rowText(row, "landingPage"); page != "" {
			pages = append(pages, page)
		}
	}
	before, err := g.Service.LandingPagesIn(ctx, projectID, ga4.ExplorerDates{StartDate: p.PrevStart.Format(day), EndDate: p.PrevEnd.Format(day)}, pages)
	if err != nil {
		return nil, fmt.Errorf("load earlier landing pages: %w", err)
	}
	overview.PrevLandingPages = before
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
func (r RankTracking) Rankings(ctx context.Context, projectID, domain string, p Period, asOf time.Time) (*Rankings, error) {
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
	// Positions as they stood at the period's end, compared with the newest
	// check by the end of the comparison window.
	var until *time.Time
	if !asOf.IsZero() {
		t := asOf.Add(-time.Nanosecond)
		until = &t
	}
	compareAt := p.PrevEnd.AddDate(0, 0, 1).Add(-time.Nanosecond)
	latest, err := r.Service.ResultsAt(ctx, projectID, chosen.ID, until, compareAt)
	if err != nil {
		return nil, fmt.Errorf("load rank results: %w", err)
	}
	device := "desktop"
	if chosen.Devices == "mobile" {
		device = "mobile"
	}
	out := &Rankings{Domain: chosen.Domain, Device: device, ComparedWith: p.PrevEnd}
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
		item := RankRow{Keyword: row.Keyword, Position: result.Position, Previous: result.PreviousPosition, PreviousChecked: result.PreviousChecked, Volume: row.SearchVolume, CheckedAt: result.CheckedAt}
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
