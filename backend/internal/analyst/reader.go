package analyst

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/audit"
	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/opportunities"
	"github.com/toufiqqureshi/uplumo/backend/internal/ranktracking"
	"github.com/toufiqqureshi/uplumo/backend/internal/sitereport"
	"golang.org/x/net/publicsuffix"
)

// Limits on what one brief reads.
const (
	// maxRankConfigs bounds the tracked domains read per website.
	maxRankConfigs = 3
	// maxAIDomains is how many cited competitors one line names.
	maxAIDomains = 3
	// oppFreshDays: an opportunities run older than this is last month's news.
	oppFreshDays = 14
)

// Services reads every source through Uplumo's own services. Each field may
// be nil: that source then reads as not connected.
type Services struct {
	GSC    *gsc.Service
	GA4    *ga4.Service
	Ranks  *ranktracking.Service
	Opps   *opportunities.Store
	Audits *audit.Repository
	// AI reads the latest saved AI visibility check (sitereport.AITracking).
	AI func(ctx context.Context, org, projectID string) (*sitereport.AIVisibility, error)
}

var _ Reader = Services{}

// Search reads Search Console: the free insights pass (it compares the
// window with the 28 days before by itself), two free totals reads and one
// free page read for the pages with the most clicks.
func (s Services) Search(ctx context.Context, org, projectID string, brand []string, w Window) (*SearchData, error) {
	if s.GSC == nil {
		return nil, nil
	}
	insights, err := s.GSC.GetInsights(ctx, org, projectID, gsc.InsightsInput{
		PerformanceInput: gsc.PerformanceInput{StartDate: w.Start, EndDate: w.End, SearchType: "web"},
		BrandTerms:       brand,
	})
	if gsc.IsNotConnected(err) || err == nil && !insights.Connected {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read search insights: %w", err)
	}
	days, err := s.GSC.GetDailyRows(ctx, org, projectID, w.Start, w.End)
	if err != nil {
		return nil, fmt.Errorf("read search totals: %w", err)
	}
	now := gsc.SumRows(days)
	before, err := s.GSC.GetTotals(ctx, org, projectID, w.PrevStart, w.PrevEnd)
	if err != nil {
		return nil, fmt.Errorf("read earlier search totals: %w", err)
	}
	out := &SearchData{
		Now:    Totals{Clicks: now.Clicks, Impressions: now.Impressions},
		Before: Totals{Clicks: before.Clicks, Impressions: before.Impressions},
	}
	decay := map[string][3]float64{}
	for _, d := range insights.Decaying {
		decay[d.Page] = d.Clicks
	}
	losing := map[string]gsc.PageChange{}
	for _, c := range insights.LosingPages {
		losing[c.Page] = c
	}
	for _, a := range insights.Actions {
		action := SearchAction{Kind: a.Kind, Subject: a.Subject, Page: a.Page, Impact: a.Impact}
		if clicks, ok := decay[a.Page]; ok && a.Kind == gsc.ActionDecayingPage {
			action.Clicks = clicks[:]
		}
		if c, ok := losing[a.Page]; ok && a.Kind == gsc.ActionLosingPage {
			action.Position, action.PrevPosition = c.Position, c.PrevPosition
		}
		out.Actions = append(out.Actions, action)
	}
	for _, g := range insights.QueryGains {
		out.Gains = append(out.Gains, QueryGain{Query: g.Query, Clicks: g.Clicks, PrevClicks: g.PrevClicks})
	}
	_, pages, err := s.GSC.GetPageRows(ctx, org, projectID, w.Start, w.End)
	if err != nil {
		return nil, fmt.Errorf("read search pages: %w", err)
	}
	out.TopPages = topPages(pages, maxTopPages)
	out.Trend = dailyTrend(days)
	return out, nil
}

// Site reads Google Analytics totals for both windows in one free batch.
func (s Services) Site(ctx context.Context, projectID string, w Window) (*SiteData, error) {
	if s.GA4 == nil || s.GA4.Connections == nil {
		return nil, nil
	}
	if _, err := s.GA4.Connections.GetByProjectID(ctx, projectID); err != nil {
		if errors.Is(err, ga4.ErrConnectionNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("load analytics connection: %w", err)
	}
	overview, err := s.GA4.GetExplorerOverview(ctx, projectID, ga4.ExplorerDates{
		StartDate: w.Start, EndDate: w.End, CompareStartDate: w.PrevStart, CompareEndDate: w.PrevEnd,
	})
	if err != nil {
		return nil, fmt.Errorf("read analytics overview: %w", err)
	}
	return &SiteData{
		Sessions: overview.Totals["sessions"], PrevSessions: overview.PrevTotals["sessions"],
		KeyEvents: overview.Totals["keyEvents"], PrevKeyEvents: overview.PrevTotals["keyEvents"],
	}, nil
}

// Rankings reads the stored rank checks of up to maxRankConfigs tracked
// domains, compared with a week before. It never starts a check.
func (s Services) Rankings(ctx context.Context, projectID string) (*RankData, error) {
	if s.Ranks == nil {
		return nil, nil
	}
	configs, err := s.Ranks.ListConfigs(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("list rank configs: %w", err)
	}
	if len(configs) == 0 {
		return nil, nil
	}
	out := &RankData{}
	read := false
	for _, config := range configs[:min(len(configs), maxRankConfigs)] {
		results, err := s.Ranks.LatestResults(ctx, projectID, config.ID, "7d")
		if err != nil {
			return nil, fmt.Errorf("read rank results: %w", err)
		}
		if results.Run == nil || len(results.Rows) == 0 {
			continue
		}
		read = true
		own := hostOf(config.Domain)
		for _, row := range results.Rows {
			out.Tracked++
			addRankRow(out, row, own)
		}
	}
	if !read {
		return nil, nil
	}
	slices.SortStableFunc(out.Up, func(a, b RankMove) int { return cmp.Compare(*a.To, *b.To) })
	slices.SortStableFunc(out.Down, func(a, b RankMove) int { return cmp.Compare(fall(b), fall(a)) })
	return out, nil
}

// device picks the device a keyword is read on: desktop when it was checked
// there, else mobile.
func device(row ranktracking.ResultRow) ranktracking.DeviceResult {
	if row.Desktop.CheckedAt != nil || row.Desktop.Position != nil || row.Desktop.PreviousChecked {
		return row.Desktop
	}
	return row.Mobile
}

func addRankRow(out *RankData, row ranktracking.ResultRow, own string) {
	d := device(row)
	switch {
	case moved(d.PreviousPosition, d.Position, d.PreviousChecked) > 0:
		out.Up = append(out.Up, RankMove{Keyword: row.Keyword, From: d.PreviousPosition, To: d.Position})
	case moved(d.PreviousPosition, d.Position, d.PreviousChecked) < 0:
		out.Down = append(out.Down, RankMove{Keyword: row.Keyword, From: d.PreviousPosition, To: d.Position})
	}
	if o := d.AIOverview; o != nil {
		if o.Cited || o.CitedListing {
			out.AICited = append(out.AICited, row.Keyword)
			return
		}
		var domains []string
		for _, src := range o.Sources {
			host := hostOf(cmp.Or(src.Domain, src.URL))
			if host == "" || host == own || slices.Contains(domains, host) {
				continue
			}
			domains = append(domains, host)
			if len(domains) == maxAIDomains {
				break
			}
		}
		if len(domains) > 0 {
			out.AIMissed = append(out.AIMissed, AIOverviewMiss{Keyword: row.Keyword, Domains: domains})
		}
	}
}

// moved is +1 when a keyword climbed rankMoveMin places or more (or entered
// the checked results), -1 when it fell that far (or dropped out), else 0.
func moved(from, to *int, checkedBefore bool) int {
	switch {
	case from == nil && to != nil && checkedBefore:
		return 1
	case from != nil && to == nil:
		return -1
	case from == nil || to == nil:
		return 0
	case *from-*to >= rankMoveMin:
		return 1
	case *to-*from >= rankMoveMin:
		return -1
	}
	return 0
}

// fall is how far a keyword dropped; a drop out of the results counts as the
// biggest.
func fall(m RankMove) int {
	if m.From == nil {
		return 0
	}
	if m.To == nil {
		return 1 << 20
	}
	return *m.To - *m.From
}

func hostOf(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}

// Opportunities reads the open cards of the website's latest weekly run when
// it finished in the last two weeks. It buys nothing.
func (s Services) Opportunities(ctx context.Context, org, projectID string, now time.Time) ([]OpportunityItem, bool, error) {
	if s.Opps == nil {
		return nil, false, nil
	}
	run, err := s.Opps.LatestRun(ctx, org, projectID)
	if err != nil {
		return nil, false, fmt.Errorf("read opportunities run: %w", err)
	}
	if run == nil || run.Status != opportunities.RunCompleted || run.StartedAt.Before(now.AddDate(0, 0, -oppFreshDays)) {
		return nil, false, nil
	}
	cards, err := s.Opps.OpportunitiesOfRun(ctx, org, projectID, run.ID)
	if err != nil {
		return nil, false, fmt.Errorf("read opportunities: %w", err)
	}
	var out []OpportunityItem
	for _, c := range cards {
		if c.Status != opportunities.StatusNew {
			continue
		}
		out = append(out, OpportunityItem{Kind: string(c.Kind), Query: c.Query, Page: c.Page, Impact: c.Impact, Steps: c.Steps})
	}
	return out, true, nil
}

// Audit reads the counted issues of the latest finished site audit.
func (s Services) Audit(ctx context.Context, projectID string) (*AuditData, error) {
	if s.Audits == nil {
		return nil, nil
	}
	summary, ok, err := s.Audits.LatestIssueSummary(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("read audit summary: %w", err)
	}
	if !ok {
		return nil, nil
	}
	out := &AuditData{CompletedAt: summary.CompletedAt, Pages: summary.Pages}
	for _, issue := range summary.Issues {
		if issue.Severity == audit.SeverityCritical {
			out.Critical += issue.Pages
		}
		out.Issues = append(out.Issues, AuditIssue{Type: string(issue.IssueType), Title: issue.Title, Severity: string(issue.Severity), Pages: issue.Pages})
	}
	return out, nil
}

// maxTopPages bounds the pages GrowMy is shown, to keep the model input small.
const maxTopPages = 10

// topPages keeps the n pages with the most clicks, most first.
func topPages(rows []gsc.SearchRow, n int) []PageClicks {
	out := make([]PageClicks, 0, len(rows))
	for _, r := range rows {
		if len(r.Keys) == 0 || r.Clicks <= 0 {
			continue
		}
		out = append(out, PageClicks{Page: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions, Position: r.Position})
	}
	slices.SortStableFunc(out, func(a, b PageClicks) int { return cmp.Compare(b.Clicks, a.Clicks) })
	return out[:min(n, len(out))]
}

// dailyTrend keeps the dated rows, oldest first.
func dailyTrend(rows []gsc.SearchRow) []DayPoint {
	out := make([]DayPoint, 0, len(rows))
	for _, r := range rows {
		if len(r.Keys) == 0 {
			continue
		}
		out = append(out, DayPoint{Date: r.Keys[0], Clicks: r.Clicks, Impressions: r.Impressions})
	}
	slices.SortFunc(out, func(a, b DayPoint) int { return strings.Compare(a.Date, b.Date) })
	return out
}

// AIVisibility reads the latest saved AI visibility check: how many answers
// named the brand, the check before, and the sites AI cited in the answers
// that left the brand out. It reads stored answers only; no check is run.
func (s Services) AIVisibility(ctx context.Context, org, projectID string) (*AIData, error) {
	if s.AI == nil {
		return nil, nil
	}
	v, err := s.AI(ctx, org, projectID)
	if err != nil || v == nil {
		return nil, err
	}
	out := &AIData{Answered: v.Answered, Named: v.Mentioned}
	if v.Previous != nil {
		out.Before = &AICount{Answered: v.Previous.Answered, Named: v.Previous.Mentioned}
	}
	counts := map[string]int{}
	for _, answer := range v.Evidence {
		if answer.Mentioned {
			continue
		}
		seen := map[string]bool{}
		for _, source := range answer.Sources {
			site := siteOf(source.Domain)
			if source.Owned || site == "" || seen[site] {
				continue
			}
			seen[site] = true
			counts[site]++
		}
	}
	for site, n := range counts {
		out.Gaps = append(out.Gaps, AIGap{Site: site, Answers: n})
	}
	slices.SortFunc(out.Gaps, func(a, b AIGap) int {
		return cmp.Or(b.Answers-a.Answers, strings.Compare(a.Site, b.Site))
	})
	out.Gaps = out.Gaps[:min(len(out.Gaps), maxAIDomains)]
	return out, nil
}

// siteOf is a host's registrable site, so blog.x.com and x.com count once.
func siteOf(host string) string {
	if site, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
		return site
	}
	return host
}
