// Package opportunities picks the few things worth doing on a website each
// week from its own Search Console data, buys DataForSEO detail for only
// those, and writes the steps from the data by rules (no model call).
package opportunities

import (
	"errors"
	"time"
)

// Kind is what sort of opportunity a card is.
type Kind string

// The five kinds, all found automatically from the site's own numbers.
const (
	KindStriking        Kind = "striking_distance"
	KindCTRGap          Kind = "ctr_gap"
	KindCannibalization Kind = "cannibalization"
	KindDecay           Kind = "decay"
	KindContentGap      Kind = "content_gap"
)

// Action is what the card's main button does.
type Action string

// The two actions: open the live page in the editor, or start a new article.
const (
	ActionEditPage   Action = "edit_page"
	ActionNewArticle Action = "new_article"
)

// Status of one opportunity.
const (
	StatusNew     = "new"
	StatusDone    = "done"
	StatusIgnored = "ignored"
)

// Run statuses and why a run was skipped.
const (
	RunRunning   = "running"
	RunCompleted = "completed"
	RunSkipped   = "skipped"
	RunFailed    = "failed"

	SkipPlanRequired     = "plan_required"
	SkipNotConnected     = "gsc_not_connected"
	SkipNotEnoughData    = "not_enough_data"
	SkipNotEnoughCredits = "not_enough_credits"
	SkipUnavailable      = "provider_unavailable"
)

// Run triggers.
const (
	TriggerSchedule   = "schedule"
	TriggerFreeButton = "free_button"
)

// Errors the handler maps to answers.
var (
	ErrPlanRequired = errors.New("the plan has no weekly opportunities")
	ErrFreeRunUsed  = errors.New("this website already used its free run")
	ErrWeekTaken    = errors.New("this website already ran this week")
	ErrNotFound     = errors.New("not found")
	ErrUnavailable  = errors.New("weekly opportunities are not available on this server")
	ErrNotConnected = errors.New("search console is not connected")
)

// ValidationError is a request the customer can fix.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

// Metrics are the Search Console numbers behind one opportunity, over the
// analysis window (WindowDays long).
type Metrics struct {
	Position       float64 `json:"position"`
	TargetPosition float64 `json:"targetPosition,omitempty"`
	Clicks         float64 `json:"clicks"`
	Impressions    float64 `json:"impressions"`
	CTR            float64 `json:"ctr"`
	ExpectedCTR    float64 `json:"expectedCtr,omitempty"`
	WindowDays     int     `json:"windowDays"`
	// FallbackCurve is true when the impact used typical click rates because
	// the site had too few searches at that position to measure its own.
	FallbackCurve bool `json:"fallbackCurve,omitempty"`
	// ClicksByWindow is a decaying page's clicks, oldest window first.
	ClicksByWindow []float64 `json:"clicksByWindow,omitempty"`
	// CompetingPages are the site's other pages for a cannibalized search.
	CompetingPages []string `json:"competingPages,omitempty"`
	Question       bool     `json:"question,omitempty"`
	LongQuery      bool     `json:"longQuery,omitempty"`
	Commercial     bool     `json:"commercial,omitempty"`
}

// Candidate is an opportunity found in the Search Console data, before any
// paid detail is added.
type Candidate struct {
	Kind  Kind
	Query string
	Page  string
	// Impact is the extra clicks a month, from the site's own click rates.
	Impact    float64
	Score     float64
	Metrics   Metrics
	DedupeKey string
}

// Action is what the card offers: edit the page, or write a new article.
func (c Candidate) Action() Action {
	if c.Kind == KindContentGap || c.Page == "" {
		return ActionNewArticle
	}
	return ActionEditPage
}

// Result is one organic result of the SERP.
type Result struct {
	Position int    `json:"position"`
	Domain   string `json:"domain"`
	URL      string `json:"url"`
	Title    string `json:"title"`
}

// Features are the SERP features Google shows for the keyword.
type Features struct {
	PeopleAlsoAsk   bool `json:"peopleAlsoAsk"`
	FeaturedSnippet bool `json:"featuredSnippet"`
	AIOverview      bool `json:"aiOverview"`
}

// CompetitorPage is a top result's headings.
type CompetitorPage struct {
	URL      string   `json:"url"`
	Title    string   `json:"title"`
	Headings []string `json:"headings"`
}

// Enrichment is what was bought for one keyword. A missing part is null or
// empty, never a made-up zero.
type Enrichment struct {
	FetchedAt   time.Time        `json:"fetchedAt"`
	Volume      *int             `json:"volume"`
	Difficulty  *int             `json:"difficulty"`
	Intent      string           `json:"intent,omitempty"`
	CPC         *float64         `json:"cpc"`
	LabsStatus  string           `json:"labsStatus"`
	SerpStatus  string           `json:"serpStatus"`
	TopResults  []Result         `json:"topResults"`
	Features    Features         `json:"features"`
	Questions   []string         `json:"questions"`
	Competitors []CompetitorPage `json:"competitors"`
	// OwnHeadings are the customer's page's headings, read free from the live
	// page. They are never cached: the page may have changed.
	OwnHeadings []string `json:"ownHeadings,omitempty"`
}

// Enrichment part statuses.
const (
	PartOK          = "ok"
	PartUnsupported = "unsupported_market"
	PartUnavailable = "unavailable"
	PartNotBought   = "not_requested"
)

// Opportunity is one stored card.
type Opportunity struct {
	ID         string      `json:"id"`
	Kind       Kind        `json:"kind"`
	Action     Action      `json:"action"`
	Query      string      `json:"query"`
	Page       string      `json:"page"`
	Impact     float64     `json:"impactClicks"`
	Metrics    Metrics     `json:"metrics"`
	Enrichment *Enrichment `json:"enrichment"`
	Steps      []string    `json:"steps"`
	Status     string      `json:"status"`
	StatusAt   *time.Time  `json:"statusAt"`
	CreatedAt  time.Time   `json:"createdAt"`
	RunID      string      `json:"runId"`
	// DraftID is the Content Editor draft started for this card, or "".
	DraftID string `json:"draftId"`
}

// Baseline is a search's numbers when it was marked done.
type Baseline struct {
	Position    float64 `json:"position"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	// Source says where the numbers came from: a fresh Search Console read,
	// or the run that suggested it when that read failed.
	Source string `json:"source"`
}

// Run is one weekly run of one website.
type Run struct {
	ID             string     `json:"id"`
	Week           string     `json:"week"`
	Trigger        string     `json:"trigger"`
	Status         string     `json:"status"`
	Free           bool       `json:"free"`
	MaxCredits     int        `json:"maxCredits"`
	CreditsCharged int        `json:"creditsCharged"`
	Opportunities  int        `json:"opportunities"`
	SkipReason     string     `json:"skipReason"`
	Error          string     `json:"error"`
	StartedAt      time.Time  `json:"startedAt"`
	FinishedAt     *time.Time `json:"finishedAt"`
}

// Project is what a run needs to know about a website.
type Project struct {
	ID           string
	Name         string
	Domain       string
	LocationCode int
	LanguageCode string
}
