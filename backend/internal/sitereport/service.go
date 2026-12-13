package sitereport

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/toufiqqureshi/uplumo/backend/internal/branding"
	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
	"golang.org/x/sync/singleflight"
)

// generateTimeout bounds the Google reads and the save of one report.
const generateTimeout = 60 * time.Second

// Store reads the stored project, audit and backlink rows.
type Store interface {
	Project(ctx context.Context, organizationID, projectID string) (Project, error)
	LatestAudit(ctx context.Context, projectID, domain string, asOf, baseEnd time.Time) (*Audit, error)
	LatestBacklinks(ctx context.Context, projectID, domain string, asOf, baseEnd time.Time) (*Backlinks, error)
}

// SearchSource reads Search Console; ErrNotConnected when the project has none.
type SearchSource interface {
	Search(ctx context.Context, organizationID, projectID string, p Period) (*Search, error)
	PageRows(ctx context.Context, organizationID, projectID string, p Period) (*PageRows, error)
}

// SiteSource reads Google Analytics; ErrNotConnected when the project has none.
type SiteSource interface {
	Site(ctx context.Context, projectID string, p Period) (*SiteTraffic, error)
	Pages(ctx context.Context, projectID string, p Period, metrics []string) (*ga4.ExplorerReport, error)
}

// RankSource reads stored rank snapshots; nil when nothing is tracked.
type RankSource interface {
	Rankings(ctx context.Context, projectID, domain string, p Period, asOf time.Time) (*Rankings, error)
}

// ReportSaver stores the rendered document as a project report.
type ReportSaver interface {
	Save(ctx context.Context, in reports.SaveInput) (reports.SaveResult, error)
	Share(ctx context.Context, projectID, reportID string) (reports.Metadata, error)
	BuilderInput(ctx context.Context, projectID, reportID string) ([]byte, error)
}

// Service builds and saves site reports.
type Service struct {
	Store     Store
	Search    SearchSource
	Site      SiteSource
	Rankings  RankSource
	Analytics func(context.Context, string, Period) (*AnalyticsSnapshot, error)
	// AI reads the newest AI visibility check finished before asOf (zero: the newest).
	AI       func(ctx context.Context, organizationID, projectID string, asOf time.Time) (*AIVisibility, error)
	Local    func(context.Context, string, string, time.Time) (*LocalVisibility, error)
	Reports  ReportSaver
	Branding func(ctx context.Context, organizationID string) (branding.Branding, bool, error)
	Logger   *slog.Logger
	Now      func() time.Time
	flight   singleflight.Group
	cache    dataCache
}

// Author is the signed-in member who clicked "Create report".
type Author struct{ UserID, Name string }

// ErrReportTitleTaken is returned when the project already has a report with the title.
var ErrReportTitleTaken = invalid("A report with this title already exists. Change the title at the top and save again.")

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Generate collects what the layout needs, renders one document and saves it.
// A double click with identical inputs shares one run instead of saving twice.
func (s *Service) Generate(ctx context.Context, organizationID, projectID string, author Author, in Input) (Result, error) {
	if s == nil || s.Store == nil || s.Reports == nil {
		return Result{}, &Error{Code: "reports_unavailable", Message: "Site reports are not available on this server."}
	}
	in, err := normalize(in, true)
	if err != nil {
		return Result{}, err
	}
	key, err := json.Marshal(struct {
		OrganizationID, ProjectID string
		Author                    Author
		Input                     Input
	}{organizationID, projectID, author, in})
	if err != nil {
		return Result{}, fmt.Errorf("encode report generation key: %w", err)
	}
	out, err, _ := s.flight.Do(string(key), func() (any, error) {
		run, cancel := context.WithTimeout(context.WithoutCancel(ctx), generateTimeout)
		defer cancel()
		return s.generate(run, organizationID, projectID, author, in)
	})
	if err != nil {
		return Result{}, err
	}
	return out.(Result), nil
}

func (s *Service) generate(ctx context.Context, organizationID, projectID string, author Author, in Input) (Result, error) {
	draft, snap, err := s.prepare(ctx, organizationID, projectID, in, true)
	if err != nil {
		return Result{}, err
	}
	// What the report was built from, so it can be opened and edited again.
	stored := in
	stored.Share, stored.ReportID = false, ""
	stored.EditContent = false
	if len(stored.ContentEdits) > 0 && stored.PeriodDays != 0 {
		stored.StartDate, stored.EndDate = snap.Period.Start.Format(day), snap.Period.End.Format(day)
		stored.PeriodDays = 0
	}
	builder, err := json.Marshal(stored)
	if err != nil {
		return Result{}, fmt.Errorf("encode report builder input: %w", err)
	}
	saved, err := s.Reports.Save(ctx, reports.SaveInput{
		ProjectID: projectID, OrganizationID: organizationID, ReportID: in.ReportID, Title: in.Title, Summary: summary(snap, in.Layout),
		HTML: draft.HTML, Skill: new("Site report"), CreatedBy: author.Name, CreatedByUserID: author.UserID, BuilderInput: builder,
	})
	if errors.Is(err, reports.ErrTitleTaken) {
		return Result{}, ErrReportTitleTaken
	}
	if err != nil {
		return Result{}, err
	}
	result := Result{ReportID: saved.ReportID, Title: saved.Title, Skipped: draft.Skipped, Headlines: headlines(snap)}
	if in.Share {
		meta, err := s.Reports.Share(ctx, projectID, saved.ReportID)
		if err != nil {
			s.log(ctx, "share generated site report", err)
		} else {
			result.ShareToken = meta.ShareToken
		}
	}
	return result, nil
}

// Preview renders a report without saving it or creating a share token.
func (s *Service) Preview(ctx context.Context, organizationID, projectID string, in Input) (Preview, error) {
	if s == nil || s.Store == nil {
		return Preview{}, &Error{Code: "reports_unavailable", Message: "Site reports are not available on this server."}
	}
	in, err := normalize(in, false)
	if err != nil {
		return Preview{}, err
	}
	run, cancel := context.WithTimeout(ctx, generateTimeout)
	defer cancel()
	draft, _, err := s.prepare(run, organizationID, projectID, in, false)
	return draft, err
}

// retryLater ends the reason of a source that failed to load. A client report
// keeps those widgets so a missing read is never hidden from the author.
const retryLater = " Try again in a few minutes."

// prepare collects and renders the report. forClient leaves out widgets with
// no data (not connected, nothing saved yet): the client sees only what the
// data supports, and the author gets the list in Skipped.
func (s *Service) prepare(ctx context.Context, organizationID, projectID string, in Input, forClient bool) (Preview, Snapshot, error) {
	now := s.now()
	period, err := resolvePeriod(in, now)
	if err != nil {
		return Preview{}, Snapshot{}, err
	}
	project, err := s.Store.Project(ctx, organizationID, projectID)
	if err != nil {
		return Preview{}, Snapshot{}, err
	}
	snap := Snapshot{Project: project, Period: period, GeneratedAt: now.UTC(), Accent: s.accent(ctx, organizationID), ForClient: forClient}
	s.collect(ctx, organizationID, projectID, in.Layout, &snap)
	markGaps(&snap)
	var edits *contentEditor
	if len(in.ContentEdits) > 0 || (in.EditContent && !forClient) {
		edits = &contentEditor{edits: in.ContentEdits, used: map[string]bool{}, preview: in.EditContent && !forClient}
		snap.content = edits
	}
	html, skipped, err := Render(in.Title, in.Layout, snap)
	if err != nil {
		return Preview{}, Snapshot{}, err
	}
	label := snap.Period.Start.Format("2 Jan 2006") + " – " + snap.Period.End.Format("2 Jan 2006")
	out := Preview{HTML: html, Skipped: skipped, Period: PeriodText{Label: label, Compare: snap.Period.CompareText()}, Text: autoText(in.Layout, snap)}
	if edits != nil {
		content := edits.result()
		if forClient && len(content.Missing) > 0 {
			return Preview{}, Snapshot{}, invalid("Some edited fields are unavailable in this report. Review them in Edit content before saving.")
		}
		out.Content = &content
	}
	return out, snap, nil
}

// collect loads every source the layout reads, in parallel. A source that
// fails or has no data leaves its widgets empty with a reason the user can
// act on; it never fails the whole report.
func (s *Service) collect(ctx context.Context, organizationID, projectID string, layout Layout, snap *Snapshot) {
	var mu sync.Mutex
	snap.Reasons = map[Section]string{}
	var wg sync.WaitGroup
	for _, section := range layoutSections(layout) {
		wg.Go(func() {
			value, reason := s.cachedSection(ctx, organizationID, projectID, section, snap.Project, snap.Period)
			mu.Lock()
			defer mu.Unlock()
			if reason != "" {
				snap.Reasons[section] = reason
				return
			}
			setSection(snap, section, value)
		})
	}
	if layoutHas(layout, WidgetGSCChosenPages) {
		wg.Go(func() {
			value, reason := s.cached(cacheKey(organizationID, projectID, "search-pages", snap.Period), func() (any, string) {
				if s.Search == nil {
					return nil, notConnected("Google Search Console")
				}
				rows, err := s.Search.PageRows(ctx, organizationID, projectID, snap.Period)
				return s.outcome(ctx, rows, err, "Google Search Console", "")
			})
			mu.Lock()
			defer mu.Unlock()
			if rows, ok := value.(*PageRows); ok && reason == "" {
				snap.SearchPages = rows
			}
		})
	}
	if metrics := chosenSiteMetrics(layout); len(metrics) > 0 {
		wg.Go(func() {
			value, reason := s.cached(cacheKey(organizationID, projectID, "site-pages:"+strings.Join(metrics, ","), snap.Period), func() (any, string) {
				if s.Site == nil {
					return nil, notConnected("Google Analytics")
				}
				report, err := s.Site.Pages(ctx, projectID, snap.Period, metrics)
				return s.outcome(ctx, report, err, "Google Analytics", "")
			})
			mu.Lock()
			defer mu.Unlock()
			if report, ok := value.(*ga4.ExplorerReport); ok && reason == "" {
				snap.SitePages = report
			}
		})
	}
	wg.Wait()
}

// chosenSiteMetrics is every metric the layout's GA4 chosen-page widgets
// show, so one Google read serves all of them.
func chosenSiteMetrics(l Layout) []string {
	var out []string
	for _, page := range l.Pages {
		for _, w := range page.Widgets {
			if w.Type != WidgetGA4ChosenPages {
				continue
			}
			for _, m := range w.Options.Metrics {
				if !slices.Contains(out, m) {
					out = append(out, m)
				}
			}
		}
	}
	slices.Sort(out)
	return out
}

func (s *Service) cachedSection(ctx context.Context, organizationID, projectID string, section Section, project Project, p Period) (any, string) {
	return s.cached(cacheKey(organizationID, projectID, string(section), p), func() (any, string) {
		return s.loadSection(ctx, organizationID, projectID, section, project, p)
	})
}

// loadSection reads one source. It returns the data, or a reason when the
// source has none.
func (s *Service) loadSection(ctx context.Context, organizationID, projectID string, section Section, project Project, p Period) (any, string) {
	switch section {
	case SectionSearch:
		if s.Search == nil {
			return nil, notConnected("Google Search Console")
		}
		data, err := s.Search.Search(ctx, organizationID, projectID, p)
		switch {
		case errors.Is(err, errSearchRangeUnavailable):
			return nil, "Search Console does not cover the full selected period."
		case err == nil && data != nil && data.Current.Impressions == 0 && data.Previous.Impressions == 0:
			return nil, "Google Search Console has no search data for this period yet."
		}
		return s.outcome(ctx, data, err, "Google Search Console", "")
	case SectionTraffic:
		if s.Site == nil {
			return nil, notConnected("Google Analytics")
		}
		data, err := s.Site.Site(ctx, projectID, p)
		if err == nil && (data == nil || data.Totals["sessions"] == nil || *data.Totals["sessions"] == 0) {
			return nil, "Google Analytics recorded no visits in this period."
		}
		return s.outcome(ctx, data, err, "Google Analytics", "")
	case SectionAnalytics:
		const empty = "Uplumo Analytics has no traffic or tracked activity in this period."
		if s.Analytics == nil {
			return nil, empty
		}
		data, err := s.Analytics(ctx, projectID, p)
		return s.outcome(ctx, data, err, "Uplumo Analytics", empty)
	case SectionAI:
		const empty = "No AI Visibility answers have been saved yet."
		if s.AI == nil {
			return nil, empty
		}
		data, err := s.AI(ctx, organizationID, projectID, s.checksAsOf(p))
		return s.outcome(ctx, data, err, "AI Visibility", empty)
	case SectionLocal:
		const empty = "No Google Maps, profile or reviews checks have been saved yet."
		if s.Local == nil {
			return nil, empty
		}
		before := s.checksAsOf(p)
		if before.IsZero() {
			before = s.now().UTC()
		}
		data, err := s.Local(ctx, organizationID, projectID, before)
		return s.outcome(ctx, data, err, "Local Visibility", empty)
	case SectionRankings, SectionCompetitors:
		const empty = "No keyword has a saved rank check yet. Add keywords in Rank Tracking first."
		if s.Rankings == nil {
			return nil, empty
		}
		data, err := s.Rankings.Rankings(ctx, projectID, project.Domain, p, s.checksAsOf(p))
		if err == nil && (data == nil || data.Total == 0) {
			return nil, empty
		}
		if err == nil && section == SectionCompetitors && !slices.ContainsFunc(data.Rows, func(row RankRow) bool { return len(row.Competitors) > 0 }) {
			return nil, "No competitor positions are saved for the tracked keywords yet."
		}
		return s.outcome(ctx, data, err, "rank tracking", empty)
	case SectionAudit:
		data, err := s.Store.LatestAudit(ctx, projectID, project.Domain, s.checksAsOf(p), p.PrevEnd)
		return s.outcome(ctx, data, err, "site audit", "No site audit with crawled pages for this domain yet. Run one from Site Audit first.")
	case SectionBacklinks:
		if project.Domain == "" {
			return nil, "Add the project's domain to report backlinks."
		}
		data, err := s.Store.LatestBacklinks(ctx, projectID, project.Domain, s.checksAsOf(p), p.PrevEnd)
		return s.outcome(ctx, data, err, "backlink", "No backlink snapshot is saved yet. Refresh backlinks on the dashboard first.")
	}
	return nil, "Unknown data source."
}

// outcome turns a source read into data or a reason. A typed nil pointer
// is "no data", explained by empty.
func (s *Service) outcome(ctx context.Context, data any, err error, source, empty string) (any, string) {
	if err != nil {
		if errors.Is(err, ErrNotConnected) {
			return nil, notConnected(source)
		}
		s.log(ctx, "load site report data", err, "source", source)
		return nil, "Could not load " + source + " data right now." + retryLater
	}
	if isNil(data) {
		if empty == "" {
			empty = source + " has no data for this period."
		}
		return nil, empty
	}
	return data, ""
}

func isNil(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case *Search:
		return x == nil
	case *SiteTraffic:
		return x == nil
	case *AnalyticsSnapshot:
		return x == nil
	case *AIVisibility:
		return x == nil
	case *LocalVisibility:
		return x == nil
	case *Rankings:
		return x == nil
	case *Audit:
		return x == nil
	case *Backlinks:
		return x == nil
	case *PageRows:
		return x == nil
	case *ga4.ExplorerReport:
		return x == nil
	}
	return false
}

func setSection(snap *Snapshot, section Section, value any) {
	switch v := value.(type) {
	case *Search:
		snap.Search = v
	case *SiteTraffic:
		snap.Site = v
	case *AnalyticsSnapshot:
		snap.Analytics = v
	case *AIVisibility:
		snap.AI = v
	case *LocalVisibility:
		snap.Local = v
	case *Rankings:
		if section == SectionCompetitors {
			snap.Competitors = v
		} else {
			snap.Rankings = v
		}
	case *Audit:
		snap.Audit = v
	case *Backlinks:
		snap.Backlinks = v
	}
}

func notConnected(source string) string { return source + " is not connected for this project." }

func normalize(in Input, needTitle bool) (Input, error) {
	if needTitle {
		in.EditContent = false
	}
	if err := validateContentEdits(in.ContentEdits); err != nil {
		return in, err
	}
	in.Title = strings.TrimSpace(in.Title)
	switch {
	case needTitle && in.Title == "":
		return in, invalid("Add a report title.")
	case utf8.RuneCountInString(in.Title) > maxTitleChars:
		return in, invalid(fmt.Sprintf("Keep the title to %d characters or fewer.", maxTitleChars))
	case in.StartDate == "" && in.EndDate == "" && !slices.Contains(PeriodDays, in.PeriodDays):
		return in, invalid("Choose a preset or enter a custom date range.")
	}
	layout, err := normalizeLayout(in.Layout)
	if err != nil {
		return in, err
	}
	in.Layout = layout
	return in, nil
}

// periodWindow ends the window on Search Console's last final day, so search
// and analytics numbers cover the same days.
func periodWindow(now time.Time, days int) (start, end time.Time) {
	today := time.Date(now.UTC().Year(), now.UTC().Month(), now.UTC().Day(), 0, 0, 0, 0, time.UTC)
	end = today.AddDate(0, 0, -gscDelayDays)
	return end.AddDate(0, 0, -(days - 1)), end
}

// periodFor is the preset window compared with the period just before it.
func periodFor(now time.Time, days int) Period {
	start, end := periodWindow(now, days)
	p, _ := makePeriod(start, end, false, ComparePrevious, time.Time{}, time.Time{}) // the previous period never fails
	return p
}

func resolvePeriod(in Input, now time.Time) (Period, error) {
	mode := cmp.Or(in.Compare, ComparePrevious)
	if !slices.Contains([]string{ComparePrevious, CompareMonth, CompareYear, CompareCustom}, mode) {
		return Period{}, invalid(compareChoices)
	}
	if mode != CompareCustom && (in.CompareStartDate != "" || in.CompareEndDate != "") {
		return Period{}, invalid("Comparison dates can only be used when you compare with custom dates.")
	}
	if in.StartDate == "" && in.EndDate == "" {
		start, end := periodWindow(now, in.PeriodDays)
		return resolveCompare(in, start, end, false)
	}
	if in.PeriodDays != 0 {
		return Period{}, invalid("Choose either a preset or a custom date range.")
	}
	start, startErr := time.Parse(day, in.StartDate)
	end, endErr := time.Parse(day, in.EndDate)
	if startErr != nil || endErr != nil || start.Format(day) != in.StartDate || end.Format(day) != in.EndDate || start.After(end) {
		return Period{}, invalid("Enter valid From and To dates in order.")
	}
	maxDays := PeriodDays[len(PeriodDays)-1]
	if start.AddDate(0, 0, maxDays-1).Before(end) {
		return Period{}, invalid(fmt.Sprintf("Choose a date range of up to %d days.", maxDays))
	}
	_, latest := periodWindow(now, 1)
	if end.After(latest) {
		return Period{}, invalid("Choose a To date on or before " + latest.Format("2 Jan 2006") + ", when the search data is available.")
	}
	return resolveCompare(in, start, end, true)
}

// resolveCompare reads the comparison dates when the user chose them and
// checks them against the report period; the other modes need no dates.
func resolveCompare(in Input, start, end time.Time, custom bool) (Period, error) {
	mode := cmp.Or(in.Compare, ComparePrevious)
	if mode != CompareCustom {
		return makePeriod(start, end, custom, mode, time.Time{}, time.Time{})
	}
	prevStart, startErr := time.Parse(day, in.CompareStartDate)
	prevEnd, endErr := time.Parse(day, in.CompareEndDate)
	if startErr != nil || endErr != nil || prevStart.Format(day) != in.CompareStartDate || prevEnd.Format(day) != in.CompareEndDate || prevStart.After(prevEnd) {
		return Period{}, invalid("Enter valid comparison From and To dates in order.")
	}
	maxDays := PeriodDays[len(PeriodDays)-1]
	if prevStart.AddDate(0, 0, maxDays-1).Before(prevEnd) {
		return Period{}, invalid(fmt.Sprintf("Choose comparison dates of up to %d days.", maxDays))
	}
	// The Search Console reader refuses a longer base: it would read far more rows.
	if prevEnd.Sub(prevStart) > end.Sub(start)+gsc.MaxComparisonExtraDays*24*time.Hour {
		return Period{}, invalid(fmt.Sprintf("The comparison dates can be at most %d days longer than the report period.", gsc.MaxComparisonExtraDays))
	}
	if !prevEnd.Before(start) {
		return Period{}, invalid("The comparison dates must end before the report period starts.")
	}
	// The period already ends on or before Search Console's latest day, so a
	// comparison that ends before the period cannot be later than that day.
	return makePeriod(start, end, custom, mode, prevStart, prevEnd)
}

func order(section Section) int { return slices.Index(AllSections, section) }

func (s *Service) accent(ctx context.Context, organizationID string) string {
	if s.Branding == nil {
		return ""
	}
	b, ok, err := s.Branding(ctx, organizationID)
	if err != nil {
		s.log(ctx, "load report branding", err)
		return ""
	}
	if ok && hexColor.MatchString(b.AccentColor) {
		return b.AccentColor
	}
	return ""
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log(ctx context.Context, msg string, err error, args ...any) {
	if s.Logger != nil && ctx.Err() == nil {
		s.Logger.ErrorContext(ctx, msg, append([]any{"err", err}, args...)...)
	}
}

// Options lists what the builder can offer for this project: whether each
// source has data (and why not), and the pages, keywords, competitors and
// prompts the project's own data holds, for "choose" widgets.
type Options struct {
	Sources     map[Section]string `json:"sources"`
	Pages       []string           `json:"pages"`
	Keywords    []string           `json:"keywords"`
	Competitors []string           `json:"competitors"`
	Prompts     []string           `json:"prompts"`
}

const maxOptionItems = 200

// Options reads every source once (or from the cache) for the period.
func (s *Service) Options(ctx context.Context, organizationID, projectID string, in Input) (Options, error) {
	if s == nil || s.Store == nil {
		return Options{}, &Error{Code: "reports_unavailable", Message: "Site reports are not available on this server."}
	}
	in.Layout = Layout{Pages: []LayoutPage{{ID: "all", Title: "All", Widgets: []Widget{{ID: "summary", Type: WidgetSummary}}}}}
	in, err := normalize(in, false)
	if err != nil {
		return Options{}, err
	}
	run, cancel := context.WithTimeout(ctx, generateTimeout)
	defer cancel()
	period, err := resolvePeriod(in, s.now())
	if err != nil {
		return Options{}, err
	}
	project, err := s.Store.Project(run, organizationID, projectID)
	if err != nil {
		return Options{}, err
	}
	snap := Snapshot{Project: project, Period: period}
	var all []Widget
	for _, section := range AllSections {
		for t, src := range widgetSources {
			if src == section {
				all = append(all, Widget{ID: string(t), Type: t})
				break
			}
		}
	}
	s.collect(run, organizationID, projectID, Layout{Pages: []LayoutPage{{ID: "all", Title: "All", Widgets: all}}}, &snap)
	out := Options{Sources: map[Section]string{}, Pages: []string{}, Keywords: []string{}, Competitors: []string{}, Prompts: []string{}}
	for _, section := range AllSections {
		out.Sources[section] = snap.Reasons[section]
	}
	add := func(list *[]string, value string) {
		if value != "" && len(*list) < maxOptionItems && !slices.Contains(*list, value) {
			*list = append(*list, value)
		}
	}
	// Search Console lists full URLs and Analytics lists paths: suggest each
	// page once, as the path people type.
	addPage := func(page string) {
		if _, path := pageKey(page); strings.HasPrefix(path, "/") {
			add(&out.Pages, path)
		}
	}
	if snap.Search != nil {
		for _, r := range snap.Search.TopPages {
			addPage(r.Key)
		}
	}
	if snap.Site != nil {
		for _, row := range snap.Site.LandingPages {
			if page := rowText(row, "landingPage"); !unknownValue(page) {
				addPage(page)
			}
		}
	}
	for _, r := range []*Rankings{snap.Rankings, snap.Competitors} {
		if r == nil {
			continue
		}
		for _, row := range r.Rows {
			add(&out.Keywords, row.Keyword)
			for _, c := range row.Competitors {
				add(&out.Competitors, c.Domain)
			}
		}
	}
	if snap.AI != nil {
		for _, answer := range snap.AI.Evidence {
			add(&out.Prompts, answer.Prompt)
			for _, source := range answer.Sources {
				if !source.Owned {
					add(&out.Competitors, source.Domain)
				}
			}
		}
	}
	return out, nil
}

// checksAsOf limits saved audits, backlink snapshots, rank, AI and local checks to those taken by the
// end of a past period, so an October report never shows a November audit. A
// period that runs to the latest day with search data uses the newest check
// (zero time), because a check run in the last few days is still current.
func (s *Service) checksAsOf(p Period) time.Time {
	if !p.End.Before(periodFor(s.now(), 1).End) {
		return time.Time{}
	}
	return p.End.AddDate(0, 0, 1)
}

// Load returns the builder input a saved site report was made from, so the
// builder can open it again. Reports written by hand, by an agent or before
// editing existed cannot be opened in the builder.
func (s *Service) Load(ctx context.Context, projectID, reportID string) (Input, error) {
	if s == nil || s.Reports == nil {
		return Input{}, &Error{Code: "reports_unavailable", Message: "Site reports are not available on this server."}
	}
	builder, err := s.Reports.BuilderInput(ctx, projectID, reportID)
	if err != nil {
		return Input{}, err
	}
	if len(builder) == 0 {
		return Input{}, &Error{Code: "not_editable", Message: "This report was not made with the report builder, or was made before reports could be edited. Create a new report to edit it."}
	}
	var in Input
	if err := json.Unmarshal(builder, &in); err != nil {
		return Input{}, fmt.Errorf("decode report builder input: %w", err)
	}
	in.ReportID = reportID
	return in, nil
}
