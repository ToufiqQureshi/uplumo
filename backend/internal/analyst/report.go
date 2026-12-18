package analyst

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// GrowMy's weekly report: the brief (free reads, rules), explained by one
// model call: what it means, why each finding matters and what to do next.
// One report per website per ISO week, claimed by its (project, week) row.
const (
	// reportMaxTokens bounds the one model call, and so its cost.
	reportMaxTokens = 1400
	// reportsPerTick bounds how many reports one job tick writes.
	reportsPerTick = 5
	// reportStale is when a running report is taken as lost (a restart).
	reportStale = 20 * time.Minute
	// maxSummaryRunes and maxNoteRunes bound what the model may write.
	maxSummaryRunes = 900
	maxNoteRunes    = 320
)

// Report triggers.
const (
	ReportByJob   = "job"
	ReportByOwner = "owner"
)

// ErrReportRunning means this week's report is being written.
var ErrReportRunning = errors.New("this week's report is being written")

// Finding is one item of the brief with GrowMy's explanation.
type Finding struct {
	// Group is "action", "win" or "watch".
	Group  string  `json:"group"`
	Kind   string  `json:"kind"`
	Title  string  `json:"title"`
	Detail string  `json:"detail"`
	Path   string  `json:"path"`
	Impact float64 `json:"impactClicks,omitempty"`
	// Why and Next are GrowMy's words: why it matters for this business,
	// and the next step. Empty when the model gave none.
	Why  string `json:"why"`
	Next string `json:"next"`
}

// Report is what the GrowMy screen shows first.
type Report struct {
	Week        string       `json:"week"`
	GeneratedAt time.Time    `json:"generatedAt"`
	PeriodStart string       `json:"periodStart"`
	PeriodEnd   string       `json:"periodEnd"`
	Headline    string       `json:"headline"`
	Summary     string       `json:"summary"`
	Numbers     []Number     `json:"numbers"`
	Findings    []Finding    `json:"findings"`
	Trend       []DayPoint   `json:"trend"`
	Audit       *ReportAudit `json:"audit"`
	Sources     Sources      `json:"sources"`
}

// ReportRecord is one stored report.
type ReportRecord struct {
	ID        string    `json:"id"`
	Week      string    `json:"week"`
	Trigger   string    `json:"trigger"`
	Status    string    `json:"status"`
	Report    *Report   `json:"report"`
	Credits   int64     `json:"credits"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"createdAt"`
}

// ReportState is the report part of the screen.
type ReportState struct {
	// Latest is the newest ready report; Current is this week's row when it
	// is not ready (running or failed).
	Latest  *ReportRecord `json:"latest"`
	Current *ReportRecord `json:"current"`
	// CanWrite is true when the owner may ask for this week's report now.
	CanWrite bool `json:"canWrite"`
	// Available is false until the server has a model.
	Available bool `json:"available"`
	// LatestAuditAt is when the newest site audit finished, so the screen
	// can say a report was written before it. Nil when there is none.
	LatestAuditAt *time.Time `json:"latestAuditAt"`
}

// Reports returns the report state for the screen. Free.
func (s *Service) Reports(ctx context.Context, org, projectID string) (ReportState, error) {
	if err := s.memoryAccess(ctx, org, projectID); err != nil {
		return ReportState{}, err
	}
	week := Week(s.now())
	out := ReportState{Available: s.chatReady()}
	latest, err := s.reportWhere(ctx, `organization_id = $1 AND project_id = $2 AND status = 'ready' ORDER BY created_at DESC LIMIT 1`, org, projectID)
	if err != nil {
		return ReportState{}, err
	}
	out.Latest = latest
	current, err := s.reportWhere(ctx, `organization_id = $1 AND project_id = $2 AND week = $3 AND status <> 'ready' LIMIT 1`, org, projectID, week)
	if err != nil {
		return ReportState{}, err
	}
	if current != nil && current.Status == "running" && s.now().Sub(current.CreatedAt) > reportStale {
		current.Status, current.Error = StatusFailed, "Writing the report stopped. Try again."
	}
	out.Current = current
	hasThisWeek := latest != nil && latest.Week == week
	out.CanWrite = out.Available && !hasThisWeek && (current == nil || current.Status == StatusFailed)
	if _, at, ok, err := s.latestAudit(ctx, projectID); err != nil {
		return ReportState{}, err
	} else if ok {
		out.LatestAuditAt = &at
	}
	return out, nil
}

func (s *Service) reportWhere(ctx context.Context, where string, args ...any) (*ReportRecord, error) {
	var r ReportRecord
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT id, week, trigger, status, report, credits, error, created_at FROM go_growmy_reports WHERE `+where, args...).
		Scan(&r.ID, &r.Week, &r.Trigger, &r.Status, &raw, &r.Credits, &r.Error, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read growmy report: %w", err)
	}
	if len(raw) > 0 {
		r.Report = &Report{}
		if err := json.Unmarshal(raw, r.Report); err != nil {
			return nil, fmt.Errorf("decode growmy report: %w", err)
		}
	}
	return &r, nil
}

// WriteReport writes this week's report when the owner asks. It pays for
// at most one model call; a week that already has a report, or one being
// written, is never paid twice.
func (s *Service) WriteReport(ctx context.Context, org, projectID string) (ReportState, error) {
	if !s.chatReady() {
		return ReportState{}, ErrChatUnavailable
	}
	if err := s.memoryAccess(ctx, org, projectID); err != nil {
		return ReportState{}, err
	}
	p, err := s.project(ctx, org, projectID)
	if err != nil {
		return ReportState{}, err
	}
	staff := s.unlimited(ctx, org)
	if err := s.writeReport(ctx, org, p, ReportByOwner, staff); err != nil && !errors.Is(err, ErrReportRunning) {
		if spend.Refused(err) {
			return ReportState{}, err
		}
		s.logger().WarnContext(ctx, "growmy report failed", "project", projectID, "err", err)
	}
	return s.Reports(ctx, org, projectID)
}

// RunReports writes this week's report for websites whose workspace has a
// running add-on with credits left and no report for the week yet. Each
// report is paid once: a failed one is not tried again by the job.
func (s *Service) RunReports(ctx context.Context) (int, error) {
	if s.DB == nil || !s.chatReady() {
		return 0, nil
	}
	now := s.now()
	if _, err := s.DB.Exec(ctx, `UPDATE go_growmy_reports SET status = 'failed', error = 'Writing the report stopped.', finished_at = $1
		WHERE status = 'running' AND created_at < $2`, now, now.Add(-reportStale)); err != nil {
		return 0, fmt.Errorf("release stale growmy reports: %w", err)
	}
	rows, err := s.DB.Query(ctx, `SELECT p.organization_id, p.id, p.name, COALESCE(p.domain, '')
		FROM projects p JOIN go_rifza_access a ON a.organization_id = p.organization_id
		WHERE a.active_until > $1 AND a.credits_left > 0 AND p.archived_at IS NULL
		  AND NOT EXISTS (SELECT 1 FROM go_growmy_reports r WHERE r.project_id = p.id AND r.week = $2)
		ORDER BY p.created_at LIMIT $3`, now, Week(now), reportsPerTick)
	if err != nil {
		return 0, fmt.Errorf("list websites due a growmy report: %w", err)
	}
	type due struct {
		org string
		p   project
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (due, error) {
		var d due
		err := row.Scan(&d.org, &d.p.ID, &d.p.Name, &d.p.Domain)
		return d, err
	})
	if err != nil {
		return 0, fmt.Errorf("list websites due a growmy report: %w", err)
	}
	done := 0
	for _, d := range list {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		// One website's failure is logged and must not stop the others.
		switch err := s.writeReport(ctx, d.org, d.p, ReportByJob, false); {
		case err == nil:
			done++
		case errors.Is(err, ErrReportRunning):
		default:
			s.logger().WarnContext(ctx, "growmy weekly report failed", "project", d.p.ID, "err", err)
		}
	}
	return done, nil
}

// writeReport claims the week, reads the free sources, writes the brief and
// pays for one model call to explain it. sponsored is for staff workspaces.
func (s *Service) writeReport(ctx context.Context, org string, p project, trigger string, sponsored bool) error {
	now := s.now()
	id := "rpt_" + rand.Text()
	// The owner may retry a failed week; the job never does.
	conflict := `DO NOTHING`
	if trigger == ReportByOwner {
		conflict = `DO UPDATE SET id = EXCLUDED.id, trigger = EXCLUDED.trigger, status = 'running', error = '', credits = 0, report = NULL, created_at = EXCLUDED.created_at, finished_at = NULL
			WHERE go_growmy_reports.status = 'failed' OR (go_growmy_reports.status = 'running' AND go_growmy_reports.created_at < $7)`
	}
	tag, err := s.DB.Exec(ctx, `INSERT INTO go_growmy_reports (id, organization_id, project_id, week, trigger, status, created_at)
		VALUES ($1, $2, $3, $4, $5, 'running', $6) ON CONFLICT (project_id, week) `+conflict,
		claimArgs(trigger, id, org, p.ID, Week(now), trigger, now, now.Add(-reportStale))...)
	if err != nil {
		return fmt.Errorf("claim growmy report: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrReportRunning
	}
	report, credits, err := s.composeReport(ctx, org, p, id, now, sponsored)
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), chatChargeWait)
	defer cancel()
	if err != nil {
		message := "GrowMy could not write the report. Try again later."
		if m := spend.Message(err); m != "" {
			message = m
		}
		if _, dbErr := s.DB.Exec(save, `UPDATE go_growmy_reports SET status = 'failed', error = $2, credits = $3, finished_at = now() WHERE id = $1`, id, message, credits); dbErr != nil {
			return errors.Join(err, fmt.Errorf("record failed growmy report: %w", dbErr))
		}
		return err
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return fmt.Errorf("encode growmy report: %w", err)
	}
	if _, err := s.DB.Exec(save, `UPDATE go_growmy_reports SET status = 'ready', report = $2, credits = $3, finished_at = now() WHERE id = $1`, id, raw, credits); err != nil {
		return fmt.Errorf("save growmy report: %w", err)
	}
	return nil
}

// claimArgs drops the stale cutoff the job's statement does not use.
func claimArgs(trigger string, args ...any) []any {
	if trigger == ReportByOwner {
		return args
	}
	return args[:len(args)-1]
}

// composeReport reads, writes the brief and explains it. A brief with
// nothing to say is not sent to the model: 0 credits.
func (s *Service) composeReport(ctx context.Context, org string, p project, id string, now time.Time, sponsored bool) (Report, int64, error) {
	in, err := s.readInputs(ctx, org, p.ID, now)
	if err != nil {
		return Report{}, 0, err
	}
	s.proposeFromInputs(ctx, org, p, in)
	brief := Compose(in)
	report := Report{
		Week: brief.Week, GeneratedAt: now, PeriodStart: brief.PeriodStart, PeriodEnd: brief.PeriodEnd,
		Headline: brief.Headline, Summary: brief.Headline, Numbers: brief.Numbers, Findings: findings(brief),
		Audit: reportAudit(in.Audit), Sources: brief.Sources,
	}
	if in.Search != nil {
		report.Trend = in.Search.Trend
	}
	if brief.Empty {
		return report, 0, nil
	}
	facts, err := s.knownFacts(ctx, org, p.ID)
	if err != nil {
		return Report{}, 0, err
	}
	runCtx := spend.WithRifzaMeter(spend.WithCreditMeter(spend.WithIdempotencyKey(ctx, "growmy-report:"+id)))
	if sponsored {
		runCtx = spend.WithSponsored(runCtx)
	} else {
		runCtx = spend.WithRifzaCredits(runCtx)
	}
	model := s.Chat.Model
	if model == "" {
		model = DefaultChatModel
	}
	req := openrouter.Request{
		Model: model, MaxTokens: reportMaxTokens, JSONObject: true,
		Messages: []openrouter.Message{
			{Role: "system", Content: reportPrompt(p, now) + memoryPrompt(facts)},
			{Role: "user", Content: reportInput(report)},
		},
		Provider: &openrouter.ProviderPreferences{
			MaxPrice:       &openrouter.MaxPrice{Prompt: rifzaMaxPriceIn, Completion: rifzaMaxPriceOut},
			DataCollection: "deny",
			// Only providers that honour the JSON format: a paid answer
			// the screen cannot read is money for nothing.
			RequireParameters: true,
		},
	}
	result, err := s.step(runCtx, org, req)
	credits := spend.RifzaCreditsCharged(runCtx) + spend.CreditsCharged(runCtx)
	if err != nil {
		return Report{}, credits, err
	}
	if !applyExplanation(&report, result.Text) {
		s.logger().WarnContext(ctx, "growmy report explanation unreadable", "project", p.ID, "chars", len(result.Text), "start", clip(result.Text, 200))
	}
	return report, credits, nil
}

// findings turns the brief's items into findings, in the order the screen
// shows them. Their ref is "<group><n>", for the model.
func findings(b Brief) []Finding {
	var out []Finding
	add := func(group string, items []Item) {
		for _, it := range items {
			out = append(out, Finding{Group: group, Kind: it.Kind, Title: it.Title, Detail: it.Detail, Path: it.Path, Impact: it.Impact})
		}
	}
	add("action", b.Actions)
	add("win", b.Wins)
	add("watch", b.Watch)
	return out
}

func reportPrompt(p project, now time.Time) string {
	return fmt.Sprintf(`You are GrowMy, the SEO and AI-search analyst inside Uplumo, writing this week's report for the owner of %s (%s). Today is %s.

You get this week's findings, already computed from the website's own data. Explain them; never add findings, numbers or pages that are not in the input.
Reply with JSON only, no other text:
{"summary": "3 to 5 plain sentences: what happened, what it means for this business, and the one thing to do first",
 "findings": [{"ref": "the finding's ref", "why": "one sentence: why it matters for this business", "next": "one sentence: the concrete next step"}]}
Write plain English unless the owner's facts are in another language; then use theirs.`,
		p.Name, p.Domain, now.Format("2 January 2006"))
}

// reportInput is the data the model explains, with a ref per finding.
func reportInput(r Report) string {
	type ref struct {
		Ref    string  `json:"ref"`
		Group  string  `json:"group"`
		Title  string  `json:"title"`
		Detail string  `json:"detail"`
		Impact float64 `json:"impactClicksPerMonth,omitempty"`
	}
	refs := make([]ref, 0, len(r.Findings))
	for i, f := range r.Findings {
		refs = append(refs, ref{Ref: fmt.Sprintf("f%d", i+1), Group: f.Group, Title: f.Title, Detail: f.Detail, Impact: f.Impact})
	}
	raw, _ := json.Marshal(map[string]any{
		"period": r.PeriodStart + " to " + r.PeriodEnd + ", against the 28 days before", "headline": r.Headline,
		"numbers": r.Numbers, "findings": refs, "sourcesConnected": r.Sources,
	})
	return clip(string(raw), maxToolResult)
}

// applyExplanation adds the model's words to the report and reports
// whether it could read them. Anything it says about a ref that is not in
// the report is dropped; text with no JSON object is dropped too, and the
// rule-written headline stays. The object is taken from the first "{" to
// the last "}", so a fence or a sentence around it does not lose it.
func applyExplanation(r *Report, text string) bool {
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return false
	}
	text = text[start : end+1]
	var out struct {
		Summary  string `json:"summary"`
		Findings []struct {
			Ref  string `json:"ref"`
			Why  string `json:"why"`
			Next string `json:"next"`
		} `json:"findings"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return false
	}
	if s := cleanNote(out.Summary, maxSummaryRunes); s != "" {
		r.Summary = s
	}
	for _, f := range out.Findings {
		var n int
		if _, err := fmt.Sscanf(f.Ref, "f%d", &n); err != nil || n < 1 || n > len(r.Findings) || fmt.Sprintf("f%d", n) != f.Ref {
			continue
		}
		r.Findings[n-1].Why = cleanNote(f.Why, maxNoteRunes)
		r.Findings[n-1].Next = cleanNote(f.Next, maxNoteRunes)
	}
	return true
}

func cleanNote(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	if !utf8.ValidString(s) {
		return ""
	}
	return clip(s, limit)
}

// ReportAudit is the last site audit as the screen shows it.
type ReportAudit struct {
	CompletedAt time.Time     `json:"completedAt"`
	Pages       int           `json:"pages"`
	Critical    int           `json:"critical"`
	Issues      []ReportIssue `json:"issues"`
}

// ReportIssue is one issue type of the audit and the pages it affects.
type ReportIssue struct {
	Title    string `json:"title"`
	Severity string `json:"severity"`
	Pages    int    `json:"pages"`
}

// maxReportIssues is how many issue types the screen lists.
const maxReportIssues = 5

func reportAudit(a *AuditData) *ReportAudit {
	if a == nil {
		return nil
	}
	out := &ReportAudit{CompletedAt: a.CompletedAt, Pages: a.Pages, Critical: a.Critical, Issues: []ReportIssue{}}
	for _, i := range a.Issues[:min(maxReportIssues, len(a.Issues))] {
		out.Issues = append(out.Issues, ReportIssue{Title: i.Title, Severity: i.Severity, Pages: i.Pages})
	}
	return out
}
