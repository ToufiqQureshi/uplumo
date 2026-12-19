package analyst

import (
	"context"
	"time"
)

// Window is the period a brief covers and the one it is compared with, as
// YYYY-MM-DD dates.
type Window struct {
	Start, End, PrevStart, PrevEnd string
}

// periodDays is the length of each window. Four weeks evens out weekdays and
// is long enough for a small site to show a change.
const periodDays = 28

// searchDelayDays keeps the window inside Search Console's final data,
// which arrives about two days late.
const searchDelayDays = 3

// windowFor is the 28 days ending searchDelayDays before now and the 28 days
// before those.
func windowFor(now time.Time) Window { return windowForDays(now, periodDays) }

// windowForDays is windowFor for a period of days days, for GrowMy's chat.
func windowForDays(now time.Time, days int) Window {
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -searchDelayDays)
	start := end.AddDate(0, 0, -(days - 1))
	prevEnd := start.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -(days - 1))
	const day = "2006-01-02"
	return Window{Start: start.Format(day), End: end.Format(day), PrevStart: prevStart.Format(day), PrevEnd: prevEnd.Format(day)}
}

// Totals are one window's Search Console totals.
type Totals struct {
	Clicks      float64
	Impressions float64
}

// SearchAction is one of the few things Search Console data says to do
// first (gsc.Action).
type SearchAction struct {
	Kind    string
	Subject string
	Page    string
	Impact  float64
	// Clicks are the page's clicks per window, oldest first, for a decaying
	// page; empty otherwise.
	Clicks []float64
	// Position and PrevPosition are a losing page's average Google position
	// now and in the window before; 0 when unknown.
	Position, PrevPosition float64
}

// QueryGain is a search that brought more clicks than in the window before.
type QueryGain struct {
	Query      string
	Clicks     float64
	PrevClicks float64
}

// SearchData is what Search Console says about the two windows.
type SearchData struct {
	Now, Before Totals
	Actions     []SearchAction
	Gains       []QueryGain
	TopPages    []PageClicks
	// Trend is the window's clicks and impressions per day, oldest first.
	Trend []DayPoint
}

// DayPoint is one day of Search Console traffic.
type DayPoint struct {
	Date        string  `json:"date"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
}

// PageClicks is one page's Google search traffic in the window.
type PageClicks struct {
	Page                string
	Clicks, Impressions float64
	Position            float64
}

// SiteData is what Google Analytics says; nil fields were not reported.
type SiteData struct {
	Sessions, PrevSessions   *float64
	KeyEvents, PrevKeyEvents *float64
}

// RankMove is a tracked keyword whose best position changed.
type RankMove struct {
	Keyword string
	From    *int // nil: not in the checked depth before
	To      *int // nil: not in the checked depth now
}

// AIOverviewMiss is a tracked keyword whose Google AI Overview cites other
// sites but not this one.
type AIOverviewMiss struct {
	Keyword string
	Domains []string
}

// RankData is what the stored rank checks say. Nothing here starts a check.
type RankData struct {
	Tracked  int
	Up, Down []RankMove
	AIMissed []AIOverviewMiss
	AICited  []string
}

// AIData is the latest AI visibility check, against the one before.
type AIData struct {
	Answered, Named int
	// Before is the check before; nil after the first check.
	Before *AICount
	// Gaps are the sites AI cited in answers that left the brand out, most
	// answers first.
	Gaps []AIGap
}

// AICount is one check's answers and how many of them named the brand.
type AICount struct{ Answered, Named int }

// AIGap is a site AI cited in answers that did not name the brand.
type AIGap struct {
	Site    string
	Answers int
}

// OpportunityItem is one open card from the website's latest weekly
// opportunities run.
type OpportunityItem struct {
	Kind   string
	Query  string
	Page   string
	Impact float64
	Steps  []string
}

// AuditIssue is one kind of issue in the latest site audit.
type AuditIssue struct {
	Type     string
	Title    string
	Severity string
	Pages    int
}

// AuditData is the latest finished site audit.
type AuditData struct {
	CompletedAt time.Time
	Pages       int
	Critical    int
	Issues      []AuditIssue // critical first, then by pages
}

// Inputs is everything one brief is written from. A nil field is a source
// that is not connected, has no data yet, or failed to read.
type Inputs struct {
	ProjectID     string
	ProjectName   string
	Week          string
	Window        Window
	Now           time.Time
	Search        *SearchData
	Site          *SiteData
	Rankings      *RankData
	Opportunities []OpportunityItem
	HasOppRun     bool
	Audit         *AuditData
	AI            *AIData
}

// Reader reads one source each. Each returns nil data and a nil error when
// the source is not connected or holds nothing yet; an error means it could
// not be read this time. None of them may start paid provider work.
type Reader interface {
	Search(ctx context.Context, org, projectID string, brand []string, w Window) (*SearchData, error)
	Site(ctx context.Context, projectID string, w Window) (*SiteData, error)
	Rankings(ctx context.Context, projectID string) (*RankData, error)
	Opportunities(ctx context.Context, org, projectID string, now time.Time) ([]OpportunityItem, bool, error)
	Audit(ctx context.Context, projectID string) (*AuditData, error)
	AIVisibility(ctx context.Context, org, projectID string) (*AIData, error)
}
