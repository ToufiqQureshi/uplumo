// Package sitereport builds a client-ready site report from the data a
// project already has: Search Console, Google Analytics, tracked rankings, the
// latest site audit, backlinks, website analytics, AI answers and local checks.
// Google reports use free reads and every other section reads stored rows.
package sitereport

import (
	"errors"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
)

// Section names a part of the report the user can include.
type Section string

// The sections a report can carry, in the order they render.
const (
	SectionSearch      Section = "search"
	SectionTraffic     Section = "traffic"
	SectionAnalytics   Section = "analytics"
	SectionRankings    Section = "rankings"
	SectionCompetitors Section = "competitors"
	SectionAI          Section = "ai_visibility"
	SectionLocal       Section = "local_visibility"
	SectionAudit       Section = "audit"
	SectionBacklinks   Section = "backlinks"
)

// AllSections is every section in render order.
var AllSections = []Section{SectionSearch, SectionTraffic, SectionAnalytics, SectionRankings, SectionCompetitors, SectionAI, SectionLocal, SectionAudit, SectionBacklinks}

// PeriodDays are the reporting windows the builder offers.
var PeriodDays = []int{7, 28, 90}

const (
	maxTitleChars = 120
	maxNoteChars  = 4_000
	maxTableRows  = 25
	// gscDelayDays is how far behind today Search Console's final data is.
	gscDelayDays = 3
)

// ErrProjectNotFound is returned for a project outside the caller's organization.
var ErrProjectNotFound = errors.New("site report project not found")

// ErrNotConnected marks a data source the project has not connected.
var ErrNotConnected = errors.New("data source not connected")

// Error is a validation error safe to show to the user.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

func invalid(message string) error { return &Error{Code: "validation_error", Message: message} }

// Input is one report the user built: its period and layout.
type Input struct {
	Title      string `json:"title"`
	PeriodDays int    `json:"periodDays"`
	StartDate  string `json:"startDate,omitempty"`
	EndDate    string `json:"endDate,omitempty"`
	// Compare picks the earlier window: "previous" (default), "month", "year"
	// or "custom". Custom needs CompareStartDate and CompareEndDate.
	Compare          string            `json:"compare,omitempty"`
	CompareStartDate string            `json:"compareStartDate,omitempty"`
	CompareEndDate   string            `json:"compareEndDate,omitempty"`
	Layout           Layout            `json:"layout"`
	ContentEdits     map[string]string `json:"contentEdits,omitempty"`
	EditContent      bool              `json:"editContent,omitempty"`
	Share            bool              `json:"share"`
	// ReportID, on save, updates that report (its client link stays the
	// same) instead of creating a new one.
	ReportID string `json:"reportId,omitempty"`
}

// Result says what was saved and which widgets had no data to show.
type Result struct {
	ReportID   string        `json:"reportId"`
	Title      string        `json:"title"`
	ShareToken *string       `json:"shareToken"`
	Skipped    []SkippedPart `json:"skipped"`
	// Headlines are the cover's first numbers as sentences, for emails.
	Headlines []string `json:"-"`
}

// Preview is the private document and the widgets without data.
type Preview struct {
	HTML    string        `json:"html"`
	Skipped []SkippedPart `json:"skipped"`
	// Period is the report's window in words, so the builder never repeats
	// the server's date math.
	Period PeriodText `json:"period"`
	// Text is what the report writes from the numbers, so the builder can
	// start the author's edit from it.
	Text    AutoText        `json:"text"`
	Content *contentPreview `json:"content,omitempty"`
}

// AutoText is the wording the report writes from the numbers: the lines of
// each summary and wins widget, and the sentence under each page title.
type AutoText struct {
	Widgets map[string][]EditedGroup `json:"widgets"`
	Pages   map[string]string        `json:"pages"`
}

// PeriodText is the period and what it is compared with, as the cover says.
type PeriodText struct {
	Label   string `json:"label"`
	Compare string `json:"compare"`
}

// SkippedPart explains why a widget shows no data.
type SkippedPart struct {
	WidgetID string  `json:"widgetId"`
	Section  Section `json:"section"`
	Reason   string  `json:"reason"`
}

// Project is the site the report is about.
type Project struct {
	Name   string
	Domain string
}

// Period is the reporting window and the earlier window it is compared with
// (Prev), both inclusive. Compare says how Prev was chosen.
type Period struct {
	Days                           int
	Custom                         bool
	Start, End, PrevStart, PrevEnd time.Time
	Compare                        string
}

// Snapshot is everything one report renders. A nil source had no data; the
// reason is in Reasons.
type Snapshot struct {
	Project     Project
	Period      Period
	GeneratedAt time.Time
	Accent      string
	Search      *Search
	Site        *SiteTraffic
	Analytics   *AnalyticsSnapshot
	Rankings    *Rankings
	Competitors *Rankings
	AI          *AIVisibility
	Local       *LocalVisibility
	Audit       *Audit
	Backlinks   *Backlinks
	// SearchPages and SitePages answer "pages you choose" widgets.
	SearchPages *PageRows
	SitePages   *ga4.ExplorerReport
	Reasons     map[Section]string
	// ForClient leaves widgets without data out of the document.
	ForClient bool
	// WinsShown is set while rendering a layout whose wins block has lines,
	// so "What happened" does not repeat them under Improved.
	WinsShown bool
	// Gaps holds, per source, the first day with data in the comparison
	// window when its data starts after the window does (see markGaps).
	Gaps map[Section]time.Time
	// Notes are the layout's chart notes, numbered (set while rendering).
	Notes       []markedNote
	content     *contentEditor
	contentPage string
}

// PageRows are Search Console rows for every page in both periods.
type PageRows struct {
	Current, Previous []Row
}

// SiteTraffic is Google Analytics for the whole site, every channel.
type SiteTraffic struct {
	ga4.ExplorerOverview
}

// Search is Search Console performance for the period.
type Search struct {
	Current, Previous Totals
	HasPrevious       bool
	// CompareUnavailable is true when Search Console no longer keeps the
	// earlier window (it keeps 16 months).
	CompareUnavailable bool
	Daily, PrevDaily   []SearchDay
	TopQueries         []Row
	TopPages           []Row
	Gains, Losses      []Change
	// PageGains and PageLosses are the pages whose clicks moved most.
	PageGains, PageLosses []Change
	Opportunities         []Opportunity
	Countries             []Row
}

// Totals are summed clicks and impressions with weighted CTR and position.
type Totals struct {
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	CTR         float64 `json:"ctr"`
	Position    float64 `json:"position"`
}

// SearchDay is one day of clicks and impressions.
type SearchDay struct {
	Date        string  `json:"date"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
}

// Row is one query, page or country.
type Row struct {
	Key         string  `json:"key"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	CTR         float64 `json:"ctr"`
	Position    float64 `json:"position"`
	// Prev is the same row in the earlier window; nil when it was not there.
	Prev *Row `json:"-"`
}

// Change is a query or page whose clicks moved against the previous period.
type Change struct {
	Key          string
	Clicks       float64
	PrevClicks   float64
	Position     float64
	PrevPosition float64
}

// Opportunity is a query ranking at the Search Console striking distance (gsc.StrikingMinPosition to gsc.StrikingMaxPosition), where a small
// move up brings the most new clicks.
type Opportunity struct {
	Query       string  `json:"query"`
	Page        string  `json:"page"`
	Clicks      float64 `json:"clicks"`
	Impressions float64 `json:"impressions"`
	Position    float64 `json:"position"`
}

// TrafficDay is one day of visits.
type TrafficDay struct {
	Date     string
	Sessions float64
}

// Rankings are the tracked keywords' latest positions.
type Rankings struct {
	Domain   string
	Location string
	Device   string
	// ComparedWith is the last day of the comparison window: previous
	// positions are the newest check on or before it.
	ComparedWith time.Time
	CheckedAt    *time.Time
	Total        int
	Top3         int
	Top10        int
	Top20        int
	NotRanking   int
	Improved     int
	Declined     int
	Rows         []RankRow
}

// RankRow is one tracked keyword.
type RankRow struct {
	Keyword  string
	Position *int
	Previous *int
	// PreviousChecked is false when the keyword had no check by the end of
	// the comparison window: then nothing can be said about its movement.
	PreviousChecked bool
	URL             string
	Volume          *int
	Competitors     []CompetitorRank
	CheckedAt       *time.Time
}

// CompetitorRank is one competing organic result from a saved keyword check.
type CompetitorRank struct {
	Rank        int
	Domain, URL string
}

// Change is positive when the keyword moved up.
func (r RankRow) Change() int {
	if r.Position != nil && r.Previous != nil {
		return *r.Previous - *r.Position
	}
	return 0
}

// Audit is the latest completed site audit.
type Audit struct {
	CompletedAt  time.Time
	PagesCrawled int
	Critical     int
	Warning      int
	Info         int
	Issues       []Issue
	Lighthouse   *Lighthouse
	// Previous is the last audit that finished on or before the end of the
	// comparison window; nil when there is none.
	Previous *Audit
}

// Issue is one audit issue type with the pages it was found on.
type Issue struct {
	Type     string
	Severity string
	Pages    int
	Examples []string
}

// Lighthouse averages the audit's mobile Lighthouse runs.
type Lighthouse struct {
	Pages         int
	Performance   *int
	Accessibility *int
	BestPractices *int
	SEO           *int
	LCPMillis     *float64
	CLS           *float64
	INPMillis     *float64
}

// Backlinks is the latest stored backlink snapshot for the project domain.
type Backlinks struct {
	CapturedAt           time.Time
	Rank                 *int64
	Backlinks            *int64
	ReferringDomains     *int64
	NewBacklinks         *int64
	LostBacklinks        *int64
	NewReferringDomains  *int64
	LostReferringDomains *int64
	// Previous is the last snapshot captured on or before the end of the
	// comparison window; nil when there is none.
	Previous *Backlinks
}
