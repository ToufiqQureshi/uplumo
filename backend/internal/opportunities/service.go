package opportunities

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

const (
	// cacheTTL is how long bought detail for one search is reused.
	cacheTTL = 7 * 24 * time.Hour
	// settledFor is how long a done or ignored card is not suggested again.
	settledFor = 8 * 7 * 24 * time.Hour
	// proofAfter is how long after "done" the before/after is shown.
	proofAfter = 28 * 24 * time.Hour
	// proofLimit bounds the free Search Console reads of one proof.
	proofLimit = 10
	// runHour is the UTC hour a scheduled run becomes due on its day.
	runHour = 6
	// staleAfter closes runs a restart left running.
	staleAfter = 2 * time.Hour
	// maxConcurrentRuns bounds runs that wait on the provider at once.
	maxConcurrentRuns = 4
	// runTimeout bounds one run, polling included.
	runTimeout = 40 * time.Minute
)

// GSCSource is the free Search Console side.
type GSCSource interface {
	GetOpportunityInputs(ctx context.Context, org, project string, brandTerms []string) (*gsc.OpportunityInputs, error)
	GetFilteredOpportunityInputs(ctx context.Context, org, project string, filters gsc.OpportunityFilters) (*gsc.OpportunityInputs, error)
	GetQueryMetrics(ctx context.Context, org, project, query, page string) (gsc.PageMetrics, bool, error)
}

// ConnectionReader says whether a website has Search Console connected.
type ConnectionReader interface {
	GetByProjectID(ctx context.Context, org, project string) (gsc.Connection, error)
}

// PlanLimits gives the weekly opportunities of a workspace's plan.
type PlanLimits interface {
	WeeklyOpportunityLimit(ctx context.Context, org string) (int, error)
}

// Balance reads a workspace's credits.
type Balance interface {
	GetBalance(ctx context.Context, org string) (int64, error)
}

// PageReader reads the headings of a page of the customer's own site, free.
type PageReader interface {
	Headings(ctx context.Context, pageURL, domain string) ([]string, error)
}

// Service runs the weekly opportunities.
type Service struct {
	Store       Store
	Source      GSCSource
	Connections ConnectionReader
	// Plans is nil on a self-hosted server without plans: every website gets
	// the largest plan's number.
	Plans PlanLimits
	// Credits is nil without payments; Unlimited marks staff workspaces.
	Credits   Balance
	Unlimited func(ctx context.Context, org string) (bool, error)
	// Enricher is nil without a DataForSEO key: runs then keep Search Console
	// data only and cost nothing.
	Enricher *Enricher
	Pages    PageReader
	// Drafts is where "Write new article" makes its draft; nil answers 503.
	Drafts Drafts
	Logger *slog.Logger
	Now    func() time.Time
	// Context outlives requests: background runs use it. Nil means Background.
	Context context.Context

	draftFlights singleflight.Group
	sem          chan struct{}
	once         sync.Once
	wg           sync.WaitGroup
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) baseContext() context.Context {
	if s.Context != nil {
		return s.Context
	}
	return context.Background()
}

// Wait blocks until background runs finish (tests, shutdown).
func (s *Service) Wait() { s.wg.Wait() }

func (s *Service) limit(ctx context.Context, org string) (int, error) {
	if s.Plans == nil {
		return plans.Unlimited.WeeklyOpportunities, nil
	}
	return s.Plans.WeeklyOpportunityLimit(ctx, org)
}

// Week is the ISO week of t, like "2026-W49".
func Week(t time.Time) string {
	year, week := t.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", year, week)
}

// dueAt is when the scheduled day's run becomes due in the ISO week of now.
func dueAt(now time.Time, weekday int) time.Time {
	now = now.UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, (weekday+6)%7).Add(runHour * time.Hour)
}

// nextRun is the first moment after which the schedule runs next: this week's
// due time when it is still ahead and the week is free, else next week's.
func nextRun(now time.Time, weekday int, skipWeek, ranWeek string) time.Time {
	this := dueAt(now, weekday)
	week := Week(now)
	if this.After(now) && skipWeek != week && ranWeek != week {
		return this
	}
	if !this.After(now) && skipWeek != week && ranWeek != week {
		return this // due right now: the next tick runs it
	}
	return dueAt(now.AddDate(0, 0, 7), weekday)
}

// MaxCredits is the exact most one run for this website can charge, from the
// same function that sets the spend holds. It is 0 when the plan has no
// opportunities or the market cannot be enriched.
func (s *Service) MaxCredits(limit int, p Project) int {
	if limit <= 0 || !SupportsSerp(p.LocationCode, p.LanguageCode) {
		return 0
	}
	return int(billing.OpportunityRunMaxCredits(limit, SupportsLabs(p.LocationCode, p.LanguageCode)))
}

// ScheduleView is the schedule as the tab shows it.
type ScheduleView struct {
	Enabled    bool   `json:"enabled"`
	Weekday    int    `json:"weekday"`
	MaxCredits int    `json:"maxCredits"`
	NextRun    string `json:"nextRun,omitempty"`
	// NextRunTomorrow is true the day before the run, when the tab warns.
	NextRunTomorrow bool `json:"nextRunTomorrow"`
	// Enrichment is false in a market the provider does not serve: the
	// opportunities then come from Search Console alone, at no cost.
	Enrichment bool `json:"enrichment"`
}

// Overview is everything the tab reads. Reading it never calls a paid provider.
type Overview struct {
	Allowed          bool          `json:"allowed"`
	WeeklyLimit      int           `json:"weeklyLimit"`
	GSCConnected     bool          `json:"gscConnected"`
	Schedule         ScheduleView  `json:"schedule"`
	Credits          *int64        `json:"credits"`
	FreeRunAvailable bool          `json:"freeRunAvailable"`
	LatestRun        *Run          `json:"latestRun"`
	Opportunities    []Opportunity `json:"opportunities"`
	HasProofs        bool          `json:"hasProofs"`
}

// Overview reads the tab: free database reads and one free connection check.
func (s *Service) Overview(ctx context.Context, org, projectID string) (Overview, error) {
	p, err := s.Store.ProjectInfo(ctx, org, projectID)
	if err != nil {
		return Overview{}, err
	}
	limit, err := s.limit(ctx, org)
	if err != nil {
		return Overview{}, fmt.Errorf("read plan limit: %w", err)
	}
	out := Overview{Allowed: limit > 0, WeeklyLimit: limit, Opportunities: []Opportunity{}}
	if s.Connections != nil {
		if _, err := s.Connections.GetByProjectID(ctx, org, projectID); err == nil {
			out.GSCConnected = true
		} else if !errors.Is(err, gsc.ErrConnectionNotFound) {
			return Overview{}, fmt.Errorf("read Search Console connection: %w", err)
		}
	}
	sch, err := s.Store.Schedule(ctx, org, projectID)
	if err != nil {
		return Overview{}, err
	}
	run, err := s.Store.LatestRun(ctx, org, projectID)
	if err != nil {
		return Overview{}, err
	}
	out.LatestRun = run
	now := s.now()
	out.Schedule = ScheduleView{Enabled: sch.Enabled && out.Allowed, Weekday: sch.Weekday, MaxCredits: s.MaxCredits(limit, p),
		Enrichment: SupportsSerp(p.LocationCode, p.LanguageCode)}
	if out.Schedule.Enabled {
		ran := ""
		if run != nil {
			ran = run.Week
		}
		next := nextRun(now, sch.Weekday, sch.SkipWeek, ran)
		out.Schedule.NextRun = next.Format("2006-01-02")
		out.Schedule.NextRunTomorrow = next.Sub(now) > 0 && next.Sub(now) <= 24*time.Hour+runHour*time.Hour &&
			next.Format("2006-01-02") == now.AddDate(0, 0, 1).Format("2006-01-02")
	}
	if s.Credits != nil {
		if unlimited := s.unlimited(ctx, org); !unlimited {
			balance, err := s.Credits.GetBalance(ctx, org)
			if err != nil {
				return Overview{}, fmt.Errorf("read credits: %w", err)
			}
			out.Credits = &balance
		}
	}
	if out.Allowed {
		used, err := s.Store.FreeRunUsed(ctx, org, SiteKey(p))
		if err != nil {
			return Overview{}, err
		}
		out.FreeRunAvailable = !used
	}
	if out.Opportunities, err = s.Store.LatestOpportunities(ctx, org, projectID); err != nil {
		return Overview{}, err
	}
	n, err := s.Store.CountDoneBefore(ctx, org, projectID, now.Add(-proofAfter))
	if err != nil {
		return Overview{}, err
	}
	out.HasProofs = n > 0
	return out, nil
}

func (s *Service) unlimited(ctx context.Context, org string) bool {
	if s.Unlimited == nil {
		return false
	}
	ok, err := s.Unlimited(ctx, org)
	return err == nil && ok
}

// SetSchedule turns the weekly run on or off and picks its day. Turning it on
// (or moving the day) never runs this week if the day has already come: the
// first run is then next week's day, so saving never charges at once.
func (s *Service) SetSchedule(ctx context.Context, org, projectID string, enabled bool, weekday int) (ScheduleView, error) {
	if weekday < 0 || weekday > 6 {
		return ScheduleView{}, ValidationError("Choose a day of the week.")
	}
	if _, err := s.Store.ProjectInfo(ctx, org, projectID); err != nil {
		return ScheduleView{}, err
	}
	limit, err := s.limit(ctx, org)
	if err != nil {
		return ScheduleView{}, fmt.Errorf("read plan limit: %w", err)
	}
	if enabled && limit <= 0 {
		return ScheduleView{}, ErrPlanRequired
	}
	skip := ""
	now := s.now()
	if enabled && !dueAt(now, weekday).After(now) {
		skip = Week(now)
	}
	if err := s.Store.SaveSchedule(ctx, org, projectID, enabled, weekday, skip); err != nil {
		return ScheduleView{}, err
	}
	o, err := s.Overview(ctx, org, projectID)
	if err != nil {
		return ScheduleView{}, err
	}
	return o.Schedule, nil
}

// StartFreeRun starts the website's one free run. It claims the week and the
// free ledger row at once and answers; the run goes on in the background.
func (s *Service) StartFreeRun(ctx context.Context, org, projectID, userID string) (Run, error) {
	p, err := s.Store.ProjectInfo(ctx, org, projectID)
	if err != nil {
		return Run{}, err
	}
	limit, err := s.limit(ctx, org)
	if err != nil {
		return Run{}, fmt.Errorf("read plan limit: %w", err)
	}
	if limit <= 0 {
		return Run{}, ErrPlanRequired
	}
	if s.Connections != nil {
		if _, err := s.Connections.GetByProjectID(ctx, org, projectID); errors.Is(err, gsc.ErrConnectionNotFound) {
			return Run{}, ErrNotConnected
		}
	}
	run, err := s.Store.ClaimRun(ctx, ClaimInput{Org: org, ProjectID: projectID, Week: Week(s.now()), Trigger: TriggerFreeButton,
		SiteKey: SiteKey(p), MaxCredits: s.MaxCredits(limit, p)})
	if err != nil {
		return Run{}, err
	}
	s.launch(ctx, org, p, run, limit, userID)
	return run, nil
}

// StartScheduled claims and starts one due schedule. It reports false when
// another server got the week first.
func (s *Service) StartScheduled(ctx context.Context, d DueSchedule) (bool, error) {
	limit, err := s.limit(ctx, d.OrgID)
	if err != nil {
		return false, fmt.Errorf("read plan limit: %w", err)
	}
	run, err := s.Store.ClaimRun(ctx, ClaimInput{Org: d.OrgID, ProjectID: d.ProjectID, Week: Week(s.now()), Trigger: TriggerSchedule,
		SiteKey: SiteKey(d.Project), MaxCredits: s.MaxCredits(limit, d.Project)})
	if errors.Is(err, ErrWeekTaken) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	s.launch(ctx, d.OrgID, d.Project, run, limit, "")
	return true, nil
}

// launch runs a claimed run in the background. The run outlives the request
// that started it (its values are kept, its cancellation is not) and stops with
// the server's own context or after runTimeout.
func (s *Service) launch(ctx context.Context, org string, p Project, run Run, limit int, userID string) {
	s.once.Do(func() { s.sem = make(chan struct{}, maxConcurrentRuns) })
	runCtx, cancel := context.WithTimeout(spend.WithCreditMeter(context.WithoutCancel(ctx)), runTimeout)
	stop := context.AfterFunc(s.baseContext(), cancel) //nolint:contextcheck // a background run outlives its request and stops with the server's own context
	if userID != "" {
		runCtx = spend.WithUserID(runCtx, userID)
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer cancel()
		defer stop()
		select {
		case s.sem <- struct{}{}:
			defer func() { <-s.sem }()
		case <-runCtx.Done():
			s.failRun(runCtx, org, p, run, errors.New("the server stopped before the run started"), false)
			return
		}
		s.execute(runCtx, org, p, run, limit)
	}()
}

// closeContext is a short-lived context for closing a run: it ignores the
// run's own cancellation so a cancelled run still closes.
func closeContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
}

// skipRun ends a run that bought nothing; the free run is given back.
func (s *Service) skipRun(ctx context.Context, org string, run Run, reason string) {
	c, cancel := closeContext(ctx)
	defer cancel()
	if run.Free {
		if err := s.Store.ReleaseFree(c, org, run.ID); err != nil {
			s.Logger.ErrorContext(c, "release free opportunity run", "run", run.ID, "err", err)
		}
	}
	if err := s.Store.FinishRun(c, org, run.ID, RunSkipped, reason, "", 0, 0); err != nil {
		s.Logger.ErrorContext(c, "skip opportunity run", "run", run.ID, "err", err)
	}
}

// failRun ends a run that could not finish. release gives the free run back,
// which is only right while nothing was bought.
func (s *Service) failRun(ctx context.Context, org string, p Project, run Run, err error, release bool) {
	c, cancel := closeContext(ctx)
	defer cancel()
	s.Logger.ErrorContext(c, "opportunity run failed", "run", run.ID, "project", p.ID, "err", err)
	if release && run.Free {
		if releaseErr := s.Store.ReleaseFree(c, org, run.ID); releaseErr != nil {
			s.Logger.ErrorContext(c, "release free opportunity run", "run", run.ID, "err", releaseErr)
		}
	}
	if finishErr := s.Store.FinishRun(c, org, run.ID, RunFailed, "", "The run could not finish. Nothing more was bought.", int(spend.CreditsCharged(ctx)), 0); finishErr != nil {
		s.Logger.ErrorContext(c, "finish opportunity run", "run", run.ID, "err", finishErr)
	}
}

// execute does one claimed run: read Search Console (free), pick the top N,
// buy detail for those only, write the cards.
func (s *Service) execute(ctx context.Context, org string, p Project, run Run, limit int) {
	skip := func(reason string) { s.skipRun(ctx, org, run, reason) }
	fail := func(err error, release bool) { s.failRun(ctx, org, p, run, err, release) }

	if limit <= 0 {
		skip(SkipPlanRequired)
		return
	}
	inputs, err := s.Source.GetOpportunityInputs(ctx, org, p.ID, BrandTerms(p.Name, p.Domain))
	switch {
	case err != nil && gsc.IsNotConnected(err):
		skip(SkipNotConnected)
		return
	case err != nil:
		fail(fmt.Errorf("read Search Console: %w", err), true)
		return
	case !inputs.Connected:
		skip(SkipNotConnected)
		return
	}
	settled, err := s.Store.SettledKeys(ctx, org, p.ID, s.now().Add(-settledFor))
	if err != nil {
		fail(err, true)
		return
	}
	candidates := SelectCandidates(inputs, SelectOptions{Limit: limit, Languages: LanguagesFor(p.LanguageCode, p.LocationCode), Settled: settled, Domain: p.Domain})
	if len(candidates) == 0 {
		skip(SkipNotEnoughData)
		return
	}
	// Only the cards that will be shown and are worth buying for are enriched;
	// the free cards (a warning, a page that dropped out) never reach a provider.
	var paid []Candidate
	for _, c := range candidates {
		if !c.Kind.Free() {
			paid = append(paid, c)
		}
	}

	enrichments, reason, err := s.enrich(ctx, org, p, run, paid)
	if err != nil {
		fail(err, false)
		return
	}
	if reason != "" {
		skip(reason)
		return
	}
	if len(paid) == 0 && run.Free {
		// Nothing was bought, so the website keeps its free run.
		c, cancel := closeContext(ctx)
		if err := s.Store.ReleaseFree(c, org, run.ID); err != nil {
			s.Logger.ErrorContext(c, "release free opportunity run", "run", run.ID, "err", err)
		}
		cancel()
	}
	items := make([]NewOpportunity, len(candidates))
	for i, c := range candidates {
		var e *Enrichment
		if !c.Kind.Free() {
			e = enrichments[strings.ToLower(CleanKeyword(c.Query))]
		}
		if e != nil && c.Page != "" && s.Pages != nil {
			if headings, err := s.Pages.Headings(ctx, c.Page, p.Domain); err == nil {
				copied := *e
				copied.OwnHeadings = headings
				e = &copied
			}
		}
		items[i] = NewOpportunity{Candidate: c, Enrichment: e, Steps: BuildSteps(c, e)}
	}
	c, cancel := closeContext(ctx)
	defer cancel()
	if err := s.Store.SaveOpportunities(c, org, p.ID, run.ID, items); err != nil {
		fail(err, false)
		return
	}
	if err := s.Store.FinishRun(c, org, run.ID, RunCompleted, "", "", int(spend.CreditsCharged(ctx)), len(items)); err != nil {
		s.Logger.ErrorContext(c, "finish opportunity run", "run", run.ID, "err", err)
	}
}

// enrich reuses cached detail and buys the rest. It returns a skip reason when
// nothing could be bought for lack of credits (so nothing was charged).
func (s *Service) enrich(ctx context.Context, org string, p Project, run Run, candidates []Candidate) (map[string]*Enrichment, string, error) {
	out := map[string]*Enrichment{}
	if len(candidates) == 0 || s.Enricher == nil || !SupportsSerp(p.LocationCode, p.LanguageCode) {
		return out, "", nil
	}
	seen := map[string]bool{}
	var keywords []string
	for _, c := range candidates {
		k := CleanKeyword(c.Query)
		if k != "" && !seen[strings.ToLower(k)] {
			seen[strings.ToLower(k)] = true
			keywords = append(keywords, k)
		}
	}
	lower := make([]string, len(keywords))
	for i, k := range keywords {
		lower[i] = strings.ToLower(k)
	}
	cached, err := s.Store.CachedEnrichment(ctx, org, p.ID, lower, p.LocationCode, p.LanguageCode, cacheTTL)
	if err != nil {
		return nil, "", err
	}
	var toBuy []string
	for _, k := range keywords {
		if e, ok := cached[strings.ToLower(k)]; ok {
			out[strings.ToLower(k)] = e
			continue
		}
		toBuy = append(toBuy, k)
	}
	if len(toBuy) == 0 {
		return out, "", nil
	}
	labs := SupportsLabs(p.LocationCode, p.LanguageCode)
	// Not enough credits for the whole run: skipped whole, nothing charged.
	if s.Credits != nil && !run.Free && !s.unlimited(ctx, org) {
		balance, err := s.Credits.GetBalance(ctx, org)
		if err != nil {
			return nil, "", fmt.Errorf("read credits: %w", err)
		}
		if balance < billing.OpportunityRunMaxCredits(len(toBuy), labs) {
			return nil, SkipNotEnoughCredits, nil
		}
	}
	bought, err := s.Enricher.Enrich(ctx, EnrichRequest{Org: org, RunID: run.ID, Keywords: toBuy, LocationCode: p.LocationCode,
		LanguageCode: p.LanguageCode, OwnDomain: p.Domain, Labs: labs, Free: run.Free})
	if err != nil {
		if spend.Refused(err) && spend.CreditsCharged(ctx) == 0 && allUnbought(bought) {
			return nil, SkipNotEnoughCredits, nil
		}
		s.Logger.WarnContext(ctx, "opportunity enrichment was partial", "run", run.ID, "err", err)
	}
	for k, e := range bought {
		out[k] = e
		// Only a SERP that came back is worth keeping for a week.
		if e.SerpStatus == PartOK {
			if err := s.Store.CacheEnrichment(ctx, org, p.ID, k, p.LocationCode, p.LanguageCode, e); err != nil {
				s.Logger.WarnContext(ctx, "cache opportunity enrichment", "run", run.ID, "err", err)
			}
		}
	}
	return out, "", nil
}

func allUnbought(m map[string]*Enrichment) bool {
	for _, e := range m {
		if e.SerpStatus == PartOK || e.LabsStatus == PartOK {
			return false
		}
	}
	return true
}

// ScheduledCredits is the most the workspace's switched-on schedules can charge
// before until: each website's maximum per run times the runs that fall in the
// period. A website's free run is not counted. It feeds the Billing forecast.
func (s *Service) ScheduledCredits(ctx context.Context, org string, until time.Time) (int64, error) {
	schedules, err := s.Store.OrgSchedules(ctx, org)
	if err != nil {
		return 0, err
	}
	limit, err := s.limit(ctx, org)
	if err != nil {
		return 0, fmt.Errorf("read plan limit: %w", err)
	}
	now := s.now()
	var total int64
	for _, sc := range schedules {
		perRun := int64(s.MaxCredits(limit, sc.Project))
		free := !sc.FreeUsed
		for n, next := 0, nextRun(now, sc.Weekday, sc.SkipWeek, sc.RanWeek); next.Before(until) && n < 60; n, next = n+1, next.AddDate(0, 0, 7) {
			if free {
				free = false // the first run of a website is free
				continue
			}
			total += perRun
		}
	}
	return total, nil
}

// SetStatus marks a card done, ignored or new again. Done reads the search's
// numbers now (one free Search Console read) as the baseline for the proof.
func (s *Service) SetStatus(ctx context.Context, org, projectID, id, status string) (Opportunity, error) {
	if status != StatusNew && status != StatusDone && status != StatusIgnored {
		return Opportunity{}, ValidationError("Status must be new, done or ignored.")
	}
	o, err := s.Store.Opportunity(ctx, org, projectID, id)
	if err != nil {
		return Opportunity{}, err
	}
	var baseline *Baseline
	if status == StatusDone {
		baseline = s.baseline(ctx, org, projectID, o)
	}
	if err := s.Store.SetStatus(ctx, org, projectID, id, status, baseline); err != nil {
		return Opportunity{}, err
	}
	return s.Store.Opportunity(ctx, org, projectID, id)
}

func (s *Service) baseline(ctx context.Context, org, projectID string, o Opportunity) *Baseline {
	if o.Query != "" && s.Source != nil {
		if m, found, err := s.Source.GetQueryMetrics(ctx, org, projectID, o.Query, proofPage(o)); err == nil && found {
			return &Baseline{Position: m.Position, Clicks: m.Clicks, Impressions: m.Impressions, Source: "search_console"}
		}
	}
	// The run's own numbers, scaled to the 28 days a proof compares.
	scale := 28.0 / float64(max(o.Metrics.WindowDays, 1))
	return &Baseline{Position: o.Metrics.Position, Clicks: o.Metrics.Clicks * scale, Impressions: o.Metrics.Impressions * scale, Source: "run"}
}

// proofPage is the page a before/after is measured on: the page the card is
// about, except for a new article, whose page does not exist yet.
func proofPage(o Opportunity) string {
	if o.Kind == KindContentGap {
		return ""
	}
	return o.Page
}

// Proof is one done card's numbers before and after.
type Proof struct {
	ID       string           `json:"id"`
	Kind     Kind             `json:"kind"`
	Query    string           `json:"query"`
	Page     string           `json:"page"`
	DoneAt   time.Time        `json:"doneAt"`
	Before   Baseline         `json:"before"`
	After    *gsc.PageMetrics `json:"after"`
	Improved bool             `json:"improved"`
}

// Proofs compares each card marked done at least four weeks ago with Search
// Console now: at most ten free reads, only when the customer asks.
func (s *Service) Proofs(ctx context.Context, org, projectID string) ([]Proof, error) {
	if _, err := s.Store.ProjectInfo(ctx, org, projectID); err != nil {
		return nil, err
	}
	items, err := s.Store.DoneBefore(ctx, org, projectID, s.now().Add(-proofAfter), proofLimit)
	if err != nil {
		return nil, err
	}
	out := make([]Proof, 0, len(items))
	for _, it := range items {
		if it.Query == "" || it.Baseline == nil || it.StatusAt == nil {
			continue
		}
		proof := Proof{ID: it.ID, Kind: it.Kind, Query: it.Query, Page: it.Page, DoneAt: *it.StatusAt, Before: *it.Baseline}
		m, found, err := s.Source.GetQueryMetrics(ctx, org, projectID, it.Query, proofPage(it.Opportunity))
		if err != nil {
			if gsc.IsNotConnected(err) {
				return nil, ErrNotConnected
			}
			return nil, fmt.Errorf("read Search Console: %w", err)
		}
		if found {
			proof.After = &m
			proof.Improved = m.Clicks > proof.Before.Clicks || (m.Position > 0 && m.Position < proof.Before.Position-0.5)
		}
		out = append(out, proof)
	}
	return out, nil
}
