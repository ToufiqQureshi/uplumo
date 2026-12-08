package ranktracking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/market"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// The Day-1 report buys three Labs answers about a tracked domain, once: what
// it already ranks for, how its Google traffic moved over the last year, and
// who it competes with. It fills an empty rank tracker on the first day.
const (
	reportRankedPath      = "/v3/dataforseo_labs/google/ranked_keywords/live"
	reportHistoryPath     = "/v3/dataforseo_labs/google/historical_rank_overview/live"
	reportCompetitorsPath = "/v3/dataforseo_labs/google/competitors_domain/live"

	reportKeywordRows = 100
	// The first competitor row is usually the domain itself.
	reportCompetitorRows = 11
	reportMonths         = 12
	// ReportMaxAge is how long a report is served without buying again. Labs
	// data changes about monthly.
	ReportMaxAge = 30 * 24 * time.Hour
	// reportClaimTTL frees a claim whose request died mid-way.
	reportClaimTTL = 5 * time.Minute
)

var (
	// ErrReportRunning is a second click while the first is still buying.
	ErrReportRunning = errors.New("a domain report is already being prepared")
	// ErrReportUnavailable is a market Labs has no data for; nothing is bought.
	ErrReportUnavailable = errors.New("domain reports are not available for this market")
)

// DomainReport is what the Day-1 report shows. Sections that failed are nil
// and named in Errors; the sections that came back were paid for and are kept.
type DomainReport struct {
	Domain        string             `json:"domain"`
	LocationCode  int                `json:"locationCode"`
	LanguageCode  string             `json:"languageCode"`
	TotalKeywords *int               `json:"totalKeywords"`
	Keywords      []ReportKeyword    `json:"keywords"`
	Trend         []ReportMonth      `json:"trend"`
	Competitors   []ReportCompetitor `json:"competitors"`
	// NoData is a domain with no Google rankings in this market: the history
	// and competitors were not bought.
	NoData bool     `json:"noData"`
	Errors []string `json:"errors"`
}

// ReportKeyword is one keyword the domain ranks for.
type ReportKeyword struct {
	Keyword      string   `json:"keyword"`
	SearchVolume *int     `json:"searchVolume"`
	Position     *int     `json:"position"` // organic, like a rank check
	URL          string   `json:"url"`
	Change       string   `json:"change"` // new, up, down or empty
	Traffic      *float64 `json:"traffic"`
	MapPack      *int     `json:"mapPack"`    // position in the Google Maps pack
	AIOverview   bool     `json:"aiOverview"` // cited in Google's AI Overview
}

// ReportMonth is one month of the domain's Google footprint.
type ReportMonth struct {
	Month    string  `json:"month"` // YYYY-MM
	Keywords int     `json:"keywords"`
	Top3     int     `json:"top3"`
	Top10    int     `json:"top10"`
	Traffic  float64 `json:"traffic"`
	Lost     int     `json:"lost"`
}

// ReportCompetitor is a domain ranking for the same keywords.
type ReportCompetitor struct {
	Domain         string  `json:"domain"`
	SharedKeywords int     `json:"sharedKeywords"`
	AvgPosition    float64 `json:"avgPosition"`
	Top10          int     `json:"top10"` // of the shared keywords
}

// ReportState is the stored report of a config and what buying one costs.
type ReportState struct {
	Status      string        `json:"status"` // none, pending, ready, failed
	Report      *DomainReport `json:"report"`
	FetchedAt   *time.Time    `json:"fetchedAt"`
	Error       *string       `json:"error"`
	Available   bool          `json:"available"`
	Fresh       bool          `json:"fresh"`
	CostCredits int           `json:"costCredits"`
}

// StoredReport is a report row.
type StoredReport struct {
	Domain       string
	LocationCode int
	LanguageCode string
	Status       string
	Payload      *DomainReport
	Error        *string
	StartedAt    time.Time
	FetchedAt    *time.Time
}

// ReportStore keeps one report per config.
type ReportStore interface {
	Report(ctx context.Context, configID string) (*StoredReport, error)
	// ClaimReport marks a purchase as started. It reports false when another
	// purchase is running or a fresh report for the same market exists.
	ClaimReport(ctx context.Context, cfg Config, now time.Time) (time.Time, bool, error)
	FinishReport(ctx context.Context, configID string, claimedAt, finishedAt time.Time, status string, report *DomainReport, message *string) error
}

// ReportInput asks for a report on one config.
type ReportInput struct {
	OrganizationID string
	ProjectID      string
	ConfigID       string
	MaxCostCredits int
}

// ReportCost is the most one report can charge, in credits: the provider
// ceiling of each of its three requests with the credit markup.
func ReportCost(cfg Config, now time.Time) int {
	credits := 0
	for _, r := range reportRequests(cfg, now) {
		credits += int(math.Ceil(markupUSD(dataforseo.EstimateUSD(r.path, r.body)) * creditsPerUSD))
	}
	return credits
}

func reportAvailable(cfg Config) bool {
	return market.IsLabsLocationCode(cfg.LocationCode) && market.IsLanguageServedForLocation(cfg.LocationCode, cfg.LanguageCode)
}

// ReportState returns the stored report without buying anything.
func (c *Checks) ReportState(ctx context.Context, projectID, configID string) (ReportState, error) {
	cfg, err := c.Repo.GetConfig(ctx, projectID, configID)
	if err != nil {
		return ReportState{}, err
	}
	now := c.now()
	state := ReportState{Status: "none", Available: reportAvailable(cfg), CostCredits: ReportCost(cfg, now)}
	if c.Reports == nil {
		return state, nil
	}
	stored, err := c.Reports.Report(ctx, cfg.ID)
	if err != nil || stored == nil {
		return state, err
	}
	state.Status, state.Report, state.FetchedAt, state.Error = stored.Status, stored.Payload, stored.FetchedAt, stored.Error
	if stored.Status == "pending" && now.Sub(stored.StartedAt) > reportClaimTTL {
		state.Status = "failed"
	}
	state.Fresh = isFresh(stored, cfg, now)
	return state, nil
}

func isFresh(r *StoredReport, cfg Config, now time.Time) bool {
	return r != nil && r.Status == "ready" && r.FetchedAt != nil && now.Sub(*r.FetchedAt) < ReportMaxAge &&
		r.Domain == reportTarget(cfg.Domain) && r.LocationCode == cfg.LocationCode && r.LanguageCode == cfg.LanguageCode
}

// GenerateReport buys the report unless a fresh one for the config's market is
// stored, in which case that one is returned at no cost.
func (c *Checks) GenerateReport(ctx context.Context, in ReportInput) (ReportState, error) {
	if c.Labs == nil || c.Reports == nil {
		return ReportState{}, ErrChecksUnavailable
	}
	cfg, err := c.Repo.GetConfig(ctx, in.ProjectID, in.ConfigID)
	if err != nil {
		return ReportState{}, err
	}
	if !reportAvailable(cfg) {
		return ReportState{}, ErrReportUnavailable
	}
	now := c.now()
	if stored, err := c.Reports.Report(ctx, cfg.ID); err != nil {
		return ReportState{}, err
	} else if isFresh(stored, cfg, now) {
		return c.ReportState(ctx, in.ProjectID, in.ConfigID)
	}
	if c.Plans != nil {
		paid, err := c.Plans.HasPaidPlan(ctx, in.OrganizationID)
		if err != nil {
			return ReportState{}, fmt.Errorf("check plan: %w", err)
		}
		if !paid {
			return ReportState{}, ErrPaymentRequired
		}
	}
	if cost := ReportCost(cfg, now); cost > in.MaxCostCredits {
		return ReportState{}, ValidationError(fmt.Sprintf("The domain report costs up to %d credits, above the approved %d. Refresh the page to see the current cost.", cost, in.MaxCostCredits))
	}
	claimedAt, ok, err := c.Reports.ClaimReport(ctx, cfg, now)
	if err != nil {
		return ReportState{}, err
	}
	if !ok {
		// Another click is buying, or just finished: never buy twice.
		if stored, err := c.Reports.Report(ctx, cfg.ID); err == nil && isFresh(stored, cfg, now) {
			return c.ReportState(ctx, in.ProjectID, in.ConfigID)
		}
		return ReportState{}, ErrReportRunning
	}

	report := c.fetchReport(ctx, in.OrganizationID, cfg, now, claimedAt)
	status, message := "ready", (*string)(nil)
	if report.Keywords == nil && report.Trend == nil && report.Competitors == nil {
		status = "failed"
		text := "The domain report could not be loaded: " + strings.Join(report.Errors, "; ")
		message = &text
		report = nil
	}
	// The purchase is done; store it even if the browser went away.
	if err := c.Reports.FinishReport(context.WithoutCancel(ctx), cfg.ID, claimedAt, c.now(), status, report, message); err != nil {
		return ReportState{}, err
	}
	return c.ReportState(ctx, in.ProjectID, in.ConfigID)
}

type reportRequest struct {
	name string
	path string
	body []byte
}

func reportTarget(domain string) string {
	return strings.TrimPrefix(strings.ToLower(domain), "www.")
}

func reportRequests(cfg Config, now time.Time) []reportRequest {
	base := func(extra map[string]any) []byte {
		task := map[string]any{"target": reportTarget(cfg.Domain), "location_code": cfg.LocationCode, "language_code": cfg.LanguageCode}
		for k, v := range extra {
			task[k] = v
		}
		body, _ := json.Marshal([]map[string]any{task}) // plain maps always encode
		return body
	}
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -reportMonths, 0)
	return []reportRequest{
		{"keywords", reportRankedPath, base(map[string]any{
			"limit":      reportKeywordRows,
			"item_types": []string{"organic", "local_pack", "ai_overview_reference"},
			"order_by":   []string{"keyword_data.keyword_info.search_volume,desc"},
		})},
		{"history", reportHistoryPath, base(map[string]any{"date_from": from.Format("2006-01-02")})},
		{"competitors", reportCompetitorsPath, base(map[string]any{"limit": reportCompetitorRows, "exclude_top_domains": true})},
	}
}

// fetchReport buys the keywords first. A domain with no rankings has no
// history or competitors worth $0.15 more, so those two are bought only when
// it ranks for something (or the keywords failed to load); they go at once.
// Each request carries a key stable for this claim, so a retry cannot bill twice.
func (c *Checks) fetchReport(ctx context.Context, organizationID string, cfg Config, now, claimedAt time.Time) *DomainReport {
	report := &DomainReport{Domain: reportTarget(cfg.Domain), LocationCode: cfg.LocationCode, LanguageCode: cfg.LanguageCode, Errors: []string{}}
	requests := reportRequests(cfg, now)
	c.fetchParts(ctx, organizationID, cfg, claimedAt, report, requests[:1])
	if report.Keywords != nil && len(report.Keywords) == 0 {
		report.NoData = true
		return report
	}
	c.fetchParts(ctx, organizationID, cfg, claimedAt, report, requests[1:])
	return report
}

func (c *Checks) fetchParts(ctx context.Context, organizationID string, cfg Config, claimedAt time.Time, report *DomainReport, requests []reportRequest) {
	results := make([][]json.RawMessage, len(requests))
	errs := make([]error, len(requests))
	var wg sync.WaitGroup
	for i, r := range requests {
		wg.Go(func() {
			key := fmt.Sprintf("rank-report:%s:%d:%s", cfg.ID, claimedAt.UnixNano(), r.name)
			raw, err := c.Labs.Do(spend.WithStableIdempotencyKey(ctx, key), organizationID, spend.RankTracking, http.MethodPost, r.path, r.body, false)
			if err == nil {
				results[i], err = dataforseo.Results(raw)
			}
			errs[i] = err
		})
	}
	wg.Wait()
	for i, r := range requests {
		if errs[i] != nil {
			c.logger().ErrorContext(ctx, "domain report request failed", "config", cfg.ID, "part", r.name, "err", errs[i])
			report.Errors = append(report.Errors, r.name+" did not load")
			continue
		}
		var err error
		switch r.name {
		case "keywords":
			report.TotalKeywords, report.Keywords, err = parseReportKeywords(results[i])
		case "history":
			report.Trend, err = parseReportHistory(results[i])
		case "competitors":
			report.Competitors, err = parseReportCompetitors(results[i], report.Domain)
		}
		if err != nil {
			c.logger().ErrorContext(ctx, "domain report response unreadable", "config", cfg.ID, "part", r.name, "err", err)
			report.Errors = append(report.Errors, r.name+" did not load")
		}
	}
}

func parseReportKeywords(results []json.RawMessage) (*int, []ReportKeyword, error) {
	out := []ReportKeyword{}
	if len(results) == 0 {
		return nil, out, nil
	}
	var result struct {
		TotalCount *int `json:"total_count"`
		Items      []struct {
			KeywordData struct {
				Keyword     string `json:"keyword"`
				KeywordInfo struct {
					SearchVolume *int `json:"search_volume"`
				} `json:"keyword_info"`
			} `json:"keyword_data"`
			Ranked struct {
				Item struct {
					Type        string   `json:"type"`
					RankGroup   *int     `json:"rank_group"`
					URL         string   `json:"url"`
					ETV         *float64 `json:"etv"`
					RankChanges *struct {
						IsNew  bool `json:"is_new"`
						IsUp   bool `json:"is_up"`
						IsDown bool `json:"is_down"`
					} `json:"rank_changes"`
				} `json:"serp_item"`
			} `json:"ranked_serp_element"`
		} `json:"items"`
	}
	if err := json.Unmarshal(results[0], &result); err != nil {
		return nil, nil, fmt.Errorf("decode ranked keywords: %w", err)
	}
	index := map[string]int{}
	for _, item := range result.Items {
		text := strings.TrimSpace(item.KeywordData.Keyword)
		if text == "" {
			continue
		}
		key := strings.ToLower(text)
		i, seen := index[key]
		if !seen {
			i = len(out)
			index[key] = i
			out = append(out, ReportKeyword{Keyword: text, SearchVolume: item.KeywordData.KeywordInfo.SearchVolume})
		}
		row, serp := &out[i], item.Ranked.Item
		switch serp.Type {
		case "organic":
			if row.Position == nil || (serp.RankGroup != nil && *serp.RankGroup < *row.Position) {
				row.Position, row.URL, row.Traffic = serp.RankGroup, serp.URL, serp.ETV
				row.Change = ""
				if ch := serp.RankChanges; ch != nil {
					switch {
					case ch.IsNew:
						row.Change = "new"
					case ch.IsUp:
						row.Change = "up"
					case ch.IsDown:
						row.Change = "down"
					}
				}
			}
		case "local_pack":
			if row.MapPack == nil {
				row.MapPack = serp.RankGroup
			}
		case "ai_overview_reference":
			row.AIOverview = true
		}
	}
	return result.TotalCount, out, nil
}

func parseReportHistory(results []json.RawMessage) ([]ReportMonth, error) {
	out := []ReportMonth{}
	if len(results) == 0 {
		return out, nil
	}
	var result struct {
		Items []struct {
			Year    int `json:"year"`
			Month   int `json:"month"`
			Metrics struct {
				Organic *struct {
					Count   float64 `json:"count"`
					ETV     float64 `json:"etv"`
					Pos1    float64 `json:"pos_1"`
					Pos2_3  float64 `json:"pos_2_3"`
					Pos4_10 float64 `json:"pos_4_10"`
					IsLost  float64 `json:"is_lost"`
				} `json:"organic"`
			} `json:"metrics"`
		} `json:"items"`
	}
	if err := json.Unmarshal(results[0], &result); err != nil {
		return nil, fmt.Errorf("decode rank history: %w", err)
	}
	for _, item := range result.Items {
		if item.Year == 0 || item.Month < 1 || item.Month > 12 {
			continue
		}
		month := ReportMonth{Month: fmt.Sprintf("%04d-%02d", item.Year, item.Month)}
		if o := item.Metrics.Organic; o != nil {
			month.Keywords, month.Traffic, month.Lost = int(o.Count), math.Round(o.ETV), int(o.IsLost)
			month.Top3 = int(o.Pos1 + o.Pos2_3)
			month.Top10 = month.Top3 + int(o.Pos4_10)
		}
		out = append(out, month)
	}
	// Oldest first, as a chart reads it.
	slices.SortFunc(out, func(a, b ReportMonth) int { return strings.Compare(a.Month, b.Month) })
	return out, nil
}

func parseReportCompetitors(results []json.RawMessage, target string) ([]ReportCompetitor, error) {
	out := []ReportCompetitor{}
	if len(results) == 0 {
		return out, nil
	}
	var result struct {
		Items []struct {
			Domain        string  `json:"domain"`
			AvgPosition   float64 `json:"avg_position"`
			Intersections int     `json:"intersections"`
			Competitor    struct {
				Organic *struct {
					Pos1    float64 `json:"pos_1"`
					Pos2_3  float64 `json:"pos_2_3"`
					Pos4_10 float64 `json:"pos_4_10"`
				} `json:"organic"`
			} `json:"competitor_metrics"`
		} `json:"items"`
	}
	if err := json.Unmarshal(results[0], &result); err != nil {
		return nil, fmt.Errorf("decode competitors: %w", err)
	}
	for _, item := range result.Items {
		domain := strings.ToLower(item.Domain)
		if domain == "" || isTarget(domain, target) || strings.HasSuffix(target, "."+domain) {
			continue
		}
		c := ReportCompetitor{Domain: domain, SharedKeywords: item.Intersections, AvgPosition: math.Round(item.AvgPosition*10) / 10}
		if o := item.Competitor.Organic; o != nil {
			c.Top10 = int(o.Pos1 + o.Pos2_3 + o.Pos4_10)
		}
		out = append(out, c)
	}
	return out, nil
}

func (c *Checks) now() time.Time {
	if c.Now == nil {
		return time.Now()
	}
	return c.Now()
}

func (c *Checks) logger() *slog.Logger {
	if c.Logger == nil {
		return slog.Default()
	}
	return c.Logger
}
