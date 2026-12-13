// Package analyst is GrowMy, Uplumo's weekly SEO analyst. Once a week, on a day
// the customer picks, GrowMy reads what Uplumo already knows about one website
// (Search Console, Google Analytics, tracked rankings and AI Overviews, the
// week's opportunities and the latest site audit), writes a short brief by
// rules (no model call) and emails it. A brief never buys provider work: every
// read is free or reads data a paid feature already stored.
package analyst

import (
	"errors"
	"time"
)

// Name is the analyst's name in the product and in the email.
const Name = "GrowMy"

// Errors the handler turns into answers a customer can act on.
var (
	ErrUnavailable  = errors.New("seo analyst not configured")
	ErrPlanRequired = errors.New("plan does not include the seo analyst")
	ErrNotFound     = errors.New("not found")
)

// ValidationError is input the customer must correct.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

// Item kinds: where an item came from, which also decides the Uplumo screen
// its link opens.
const (
	KindLosingPage      = "losing_page"
	KindDecayingPage    = "decaying_page"
	KindCTRGap          = "ctr_gap"
	KindCannibalization = "cannibalization"
	KindOpportunity     = "opportunity"
	KindSearchGain      = "search_gain"
	KindRankUp          = "rank_up"
	KindRankDown        = "rank_down"
	KindAIOverviewMiss  = "ai_overview_miss"
	KindAIOverviewCited = "ai_overview_cited"
	KindAuditIssue      = "audit_issue"
	KindAINamedUp       = "ai_named_up"
	KindAINamedDown     = "ai_named_down"
	KindAISourceGap     = "ai_source_gap"
	KindTrafficUp       = "traffic_up"
	KindTrafficDown     = "traffic_down"
)

// Item is one line of a brief: what happened or what to do, and why.
type Item struct {
	Kind string `json:"kind"`
	// Title is the one line the email shows.
	Title string `json:"title"`
	// Detail is the reason, from the data, in one or two sentences.
	Detail string `json:"detail"`
	// Path is the Uplumo screen that acts on it, relative to the app.
	Path string `json:"path"`
	// Impact is the clicks a month this is worth, when the data gives one;
	// it orders the actions.
	Impact float64 `json:"impactClicks,omitempty"`
	// key is what makes two actions the same piece of work (the page, or the
	// search when there is no page); never sent.
	key string
}

// Number is one headline figure with the one it is compared with.
type Number struct {
	Label    string   `json:"label"`
	Value    float64  `json:"value"`
	Previous *float64 `json:"previous"`
	// Source names where the number comes from ("Search Console").
	Source string `json:"source"`
}

// Sources says which data the brief could read. A source that is missing is
// not connected, or has nothing stored yet.
type Sources struct {
	SearchConsole bool `json:"searchConsole"`
	Analytics     bool `json:"analytics"`
	Rankings      bool `json:"rankings"`
	Opportunities bool `json:"opportunities"`
	Audit         bool `json:"audit"`
	AIVisibility  bool `json:"aiVisibility"`
}

// Brief is what GrowMy wrote for one website.
type Brief struct {
	Week        string    `json:"week"`
	ProjectName string    `json:"projectName"`
	GeneratedAt time.Time `json:"generatedAt"`
	// PeriodStart and PeriodEnd are the 28 days the numbers cover;
	// PrevStart and PrevEnd the 28 days before.
	PeriodStart string   `json:"periodStart"`
	PeriodEnd   string   `json:"periodEnd"`
	PrevStart   string   `json:"prevStart"`
	PrevEnd     string   `json:"prevEnd"`
	Headline    string   `json:"headline"`
	Numbers     []Number `json:"numbers"`
	// Actions are the few things worth doing this week, most valuable first.
	Actions []Item `json:"actions"`
	// Wins are what went well; Watch is what to keep an eye on.
	Wins    []Item  `json:"wins"`
	Watch   []Item  `json:"watch"`
	Sources Sources `json:"sources"`
	// Empty is true when no source had anything to say; such a brief is
	// never emailed.
	Empty bool `json:"empty"`
}

// Brief statuses.
const (
	StatusPending = "pending"
	StatusSent    = "sent"
	StatusSkipped = "skipped"
	StatusFailed  = "failed"
	StatusReady   = "ready" // a preview, built and shown, never emailed
)

// Triggers.
const (
	TriggerSchedule = "schedule"
	TriggerPreview  = "preview"
)

// BriefRecord is one stored brief as the screen lists it.
type BriefRecord struct {
	ID        string     `json:"id"`
	Week      string     `json:"week"`
	Trigger   string     `json:"trigger"`
	Status    string     `json:"status"`
	Brief     *Brief     `json:"brief"`
	Error     string     `json:"error"`
	CreatedAt time.Time  `json:"createdAt"`
	SentAt    *time.Time `json:"sentAt"`
}

// Schedule is a website's weekly email.
type Schedule struct {
	Enabled    bool     `json:"enabled"`
	Weekday    int      `json:"weekday"`
	Recipients []string `json:"recipients"`
	ReplyTo    string   `json:"replyTo"`
	// NextSendAt is when the next brief goes out (UTC), when enabled.
	NextSendAt *time.Time `json:"nextSendAt"`
}

// Overview is everything the GrowMy screen shows.
type Overview struct {
	// Available is false until this server can send the email.
	Available bool          `json:"available"`
	Allowed   bool          `json:"allowed"`
	Schedule  Schedule      `json:"schedule"`
	Latest    *BriefRecord  `json:"latest"`
	History   []BriefRecord `json:"history"`
	// AddOn is the workspace's GrowMy add-on; nil when billing is not set up.
	AddOn *AddOn `json:"addOn"`
}

// AddOn is the GrowMy add-on as the screen shows it: days left, credits left
// and whether a renewal can be bought now.
type AddOn struct {
	Active      bool       `json:"active"`
	ActiveUntil *time.Time `json:"activeUntil"`
	CreditsLeft int64      `json:"creditsLeft"`
	Unlimited   bool       `json:"unlimited"`
	// PriceINR, PriceUSD, Days and Credits describe one purchase, from the
	// plan catalog, so the screen states what the button sells.
	Pack AddOnPack `json:"pack"`
}

// AddOnPack is one GrowMy purchase as the catalog sells it.
type AddOnPack struct {
	ID       string `json:"id"`
	PriceINR int    `json:"priceInr"`
	PriceUSD int    `json:"priceUsd"`
	Days     int    `json:"days"`
	Credits  int64  `json:"credits"`
}
