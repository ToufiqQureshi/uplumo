package analyst

import (
	"sync"

	"google.golang.org/adk/v2/session"

	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/opportunities"
)

const (
	// maxRecipients is how many people one website's brief goes to.
	maxRecipients = 5
	// sendHour is the UTC hour a brief becomes due on its day: two hours
	// after the weekly opportunities run of the same day starts, so the
	// brief can include its cards.
	sendHour = 8
	// previewReuse: a preview this recent is shown again instead of read
	// again, so repeated clicks do not spend Google's free quota.
	previewReuse = time.Hour
	// sourceTimeout bounds each source read.
	sourceTimeout = 45 * time.Second
	// historySize is how many past briefs the screen lists.
	historySize    = 8
	defaultWeekday = 1 // Monday
)

// PaidPlans says whether a workspace's plan includes GrowMy.
type PaidPlans interface {
	HasPaidPlan(ctx context.Context, organizationID string) (bool, error)
}

// Mailer sends one transactional email (a Loops template and its variables).
type Mailer interface {
	SendTransactional(ctx context.Context, email, templateID string, dataVariables map[string]string) error
}

// Service keeps each website's schedule, writes briefs and emails them.
type Service struct {
	DB     *pgxpool.Pool
	Reader Reader
	// Plans is nil when billing is not configured: GrowMy is then open.
	Plans PaidPlans
	// AddOnStatus reads the workspace's GrowMy add-on for the screen; nil
	// when billing is not configured.
	AddOnStatus func(ctx context.Context, org string) (AddOn, error)
	// Mailer and TemplateID are empty until the email is set up; the screen
	// still previews briefs, and nothing is promised by email.
	Mailer     Mailer
	TemplateID string
	// RenewTemplateID is the Loops email reminding owners to renew the
	// add-on; empty means no reminders are sent.
	RenewTemplateID string
	// Chat is GrowMy's chat; without a model it answers ErrChatUnavailable.
	Chat Chat
	// Audits starts the site audits the owner approves; nil turns them off.
	Audits AuditRunner
	// Sessions stores GrowMy's ADK sessions, one per chat. Nil keeps each
	// answer's session in memory, rebuilt from the chat's turns.
	Sessions session.Service
	// Site holds the extra free reads and the one change GrowMy may propose.
	Site SiteTools
	// memSessions and memStore hold the in-memory session store used when
	// Sessions is nil (tests), one for the service's life.
	memSessions sync.Once
	memStore    session.Service
	PublicURL   string
	Logger      *slog.Logger
	Now         func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) logger() *slog.Logger {
	if s.Logger != nil {
		return s.Logger
	}
	return slog.Default()
}

// canEmail is false until the email template is configured.
func (s *Service) canEmail() bool {
	return s != nil && s.Mailer != nil && strings.TrimSpace(s.TemplateID) != ""
}

func (s *Service) allowed(ctx context.Context, org string) (bool, error) {
	if s.Plans == nil {
		return true, nil
	}
	ok, err := s.Plans.HasPaidPlan(ctx, org)
	if err != nil {
		return false, fmt.Errorf("check plan for seo analyst: %w", err)
	}
	return ok, nil
}

// Week is the ISO week of t, as "2026-W50".
func Week(t time.Time) string { return opportunities.Week(t) }

// dueAt is when a brief on weekday (0 = Sunday) becomes due in the ISO week
// of now.
func dueAt(now time.Time, weekday int) time.Time {
	now = now.UTC()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monday := day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	return monday.AddDate(0, 0, (weekday+6)%7).Add(sendHour * time.Hour)
}

// nextSend is the next due time after now: this week's when it is still
// ahead, else next week's.
func nextSend(now time.Time, weekday int) time.Time {
	this := dueAt(now, weekday)
	if this.After(now) {
		return this
	}
	return this.AddDate(0, 0, 7)
}

// project is what a brief needs to know about a website.
type project struct {
	ID, Name, Domain string
}

func (s *Service) project(ctx context.Context, org, projectID string) (project, error) {
	var p project
	err := s.DB.QueryRow(ctx, `SELECT id, name, COALESCE(domain, '') FROM projects
		WHERE id = $1 AND organization_id = $2 AND archived_at IS NULL`, projectID, org).Scan(&p.ID, &p.Name, &p.Domain)
	if errors.Is(err, pgx.ErrNoRows) {
		return project{}, ErrNotFound
	}
	if err != nil {
		return project{}, fmt.Errorf("read project: %w", err)
	}
	return p, nil
}

// Overview is the schedule, the latest brief and the recent ones.
func (s *Service) Overview(ctx context.Context, org, projectID string) (Overview, error) {
	if _, err := s.project(ctx, org, projectID); err != nil {
		return Overview{}, err
	}
	allowed, err := s.allowed(ctx, org)
	if err != nil {
		return Overview{}, err
	}
	out := Overview{Available: s.canEmail(), Allowed: allowed, History: []BriefRecord{}}
	if s.AddOnStatus != nil {
		addOn, err := s.AddOnStatus(ctx, org)
		if err != nil {
			return Overview{}, fmt.Errorf("read rifza add-on: %w", err)
		}
		out.AddOn = &addOn
	}
	sch, err := s.schedule(ctx, org, projectID)
	if err != nil {
		return Overview{}, err
	}
	sch.Enabled = sch.Enabled && allowed && out.Available
	if sch.Enabled {
		next := nextSend(s.now(), sch.Weekday)
		sch.NextSendAt = &next
	}
	out.Schedule = sch
	if out.History, err = s.history(ctx, org, projectID); err != nil {
		return Overview{}, err
	}
	for i := range out.History {
		if out.History[i].Brief != nil {
			out.Latest = &out.History[i]
			break
		}
	}
	return out, nil
}

func (s *Service) schedule(ctx context.Context, org, projectID string) (Schedule, error) {
	sch := Schedule{Weekday: defaultWeekday, Recipients: []string{}}
	err := s.DB.QueryRow(ctx, `SELECT enabled, weekday, recipients, reply_to FROM go_analyst_schedules
		WHERE project_id = $1 AND organization_id = $2`, projectID, org).Scan(&sch.Enabled, &sch.Weekday, &sch.Recipients, &sch.ReplyTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return sch, nil
	}
	if err != nil {
		return Schedule{}, fmt.Errorf("read analyst schedule: %w", err)
	}
	return sch, nil
}

func (s *Service) history(ctx context.Context, org, projectID string) ([]BriefRecord, error) {
	rows, err := s.DB.Query(ctx, `SELECT id, week, trigger, status, brief, last_error, created_at, sent_at
		FROM go_analyst_briefs WHERE project_id = $1 AND organization_id = $2
		ORDER BY created_at DESC LIMIT $3`, projectID, org, historySize)
	if err != nil {
		return nil, fmt.Errorf("list analyst briefs: %w", err)
	}
	defer rows.Close()
	out := []BriefRecord{}
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate analyst briefs: %w", err)
	}
	return out, nil
}

func scanRecord(row pgx.Row) (BriefRecord, error) {
	var rec BriefRecord
	var raw []byte
	if err := row.Scan(&rec.ID, &rec.Week, &rec.Trigger, &rec.Status, &raw, &rec.Error, &rec.CreatedAt, &rec.SentAt); err != nil {
		return BriefRecord{}, fmt.Errorf("read analyst brief: %w", err)
	}
	if len(raw) > 0 {
		var b Brief
		if err := json.Unmarshal(raw, &b); err != nil {
			return BriefRecord{}, fmt.Errorf("decode analyst brief: %w", err)
		}
		rec.Brief = &b
	}
	return rec, nil
}

// ScheduleInput is what the screen saves.
type ScheduleInput struct {
	Enabled    bool     `json:"enabled"`
	Weekday    int      `json:"weekday"`
	Recipients []string `json:"recipients"`
}

// normalizeRecipients trims, lower-cases and de-duplicates the addresses.
func normalizeRecipients(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		parsed, err := mail.ParseAddress(trimmed)
		_, domain, _ := strings.Cut(trimmed, "@")
		if err != nil || parsed.Address != trimmed || utf8.RuneCountInString(trimmed) > 254 || !strings.Contains(strings.Trim(domain, "."), ".") {
			return nil, ValidationError(fmt.Sprintf("%q is not a valid email address.", trimmed))
		}
		trimmed = strings.ToLower(trimmed)
		if !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	if len(out) > maxRecipients {
		return nil, ValidationError(fmt.Sprintf("Add up to %d email addresses.", maxRecipients))
	}
	return out, nil
}

// Save stores the schedule. Turning it on needs a plan with GrowMy, an email
// set up on this server and at least one address. Turning it on never sends
// at once: active_since moves to now, so a day already passed this week waits
// for next week.
func (s *Service) Save(ctx context.Context, org, projectID, userID, userEmail string, in ScheduleInput) (Overview, error) {
	if in.Weekday < 0 || in.Weekday > 6 {
		return Overview{}, ValidationError("Choose a day of the week.")
	}
	recipients, err := normalizeRecipients(in.Recipients)
	if err != nil {
		return Overview{}, err
	}
	if _, err := s.project(ctx, org, projectID); err != nil {
		return Overview{}, err
	}
	if in.Enabled {
		if !s.canEmail() {
			return Overview{}, ErrUnavailable
		}
		allowed, err := s.allowed(ctx, org)
		if err != nil {
			return Overview{}, err
		}
		if !allowed {
			return Overview{}, ErrPlanRequired
		}
		if len(recipients) == 0 {
			return Overview{}, ValidationError("Add at least one email address.")
		}
	}
	reply := strings.TrimSpace(userEmail)
	if _, err := mail.ParseAddress(reply); err != nil {
		reply = ""
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO go_analyst_schedules
		(project_id, organization_id, enabled, weekday, recipients, reply_to, created_by_user_id, active_since, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$8)
		ON CONFLICT (project_id) DO UPDATE SET enabled=$3, weekday=$4, recipients=$5, reply_to=$6, created_by_user_id=$7,
			active_since=CASE WHEN go_analyst_schedules.enabled AND go_analyst_schedules.weekday=$4 THEN go_analyst_schedules.active_since ELSE $8 END,
			updated_at=$8
		WHERE go_analyst_schedules.organization_id=$2`,
		projectID, org, in.Enabled, in.Weekday, recipients, reply, userID, s.now())
	if err != nil {
		return Overview{}, fmt.Errorf("save analyst schedule: %w", err)
	}
	return s.Overview(ctx, org, projectID)
}

// Preview writes this week's brief now and shows it without emailing it. A
// preview made in the last hour is shown again instead.
func (s *Service) Preview(ctx context.Context, org, projectID string) (BriefRecord, error) {
	allowed, err := s.allowed(ctx, org)
	if err != nil {
		return BriefRecord{}, err
	}
	if !allowed {
		return BriefRecord{}, ErrPlanRequired
	}
	now := s.now()
	rec, err := scanRecord(s.DB.QueryRow(ctx, `SELECT id, week, trigger, status, brief, last_error, created_at, sent_at
		FROM go_analyst_briefs WHERE project_id = $1 AND organization_id = $2 AND trigger = 'preview' AND created_at > $3
		ORDER BY created_at DESC LIMIT 1`, projectID, org, now.Add(-previewReuse)))
	if err == nil {
		return rec, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return BriefRecord{}, err
	}
	brief, err := s.Build(ctx, org, projectID, now)
	if err != nil {
		return BriefRecord{}, err
	}
	raw, err := json.Marshal(brief)
	if err != nil {
		return BriefRecord{}, fmt.Errorf("encode analyst brief: %w", err)
	}
	return scanRecord(s.DB.QueryRow(ctx, `INSERT INTO go_analyst_briefs (id, organization_id, project_id, week, trigger, status, brief, created_at)
		VALUES ($1,$2,$3,$4,'preview','ready',$5,$6)
		RETURNING id, week, trigger, status, brief, last_error, created_at, sent_at`,
		"brief-"+rand.Text(), org, projectID, Week(now), raw, now))
}

// Build reads every source and writes the brief. A source that fails is left
// out and logged: one broken connection must not stop the whole brief.
func (s *Service) Build(ctx context.Context, org, projectID string, now time.Time) (Brief, error) {
	in, err := s.readInputs(ctx, org, projectID, now)
	if err != nil {
		return Brief{}, err
	}
	return Compose(in), nil
}

// readInputs reads every source once, with free reads only.
func (s *Service) readInputs(ctx context.Context, org, projectID string, now time.Time) (Inputs, error) {
	if s.Reader == nil {
		return Inputs{}, ErrUnavailable
	}
	p, err := s.project(ctx, org, projectID)
	if err != nil {
		return Inputs{}, err
	}
	in := Inputs{ProjectID: p.ID, ProjectName: projectLabel(p), Week: Week(now), Window: windowFor(now), Now: now}
	read := func(name string, fn func(context.Context) error) {
		rctx, cancel := context.WithTimeout(ctx, sourceTimeout)
		defer cancel()
		if err := fn(rctx); err != nil && ctx.Err() == nil {
			s.logger().WarnContext(ctx, "seo analyst source failed", "source", name, "project", projectID, "err", err)
		}
	}
	// keep stores a source's data only when it was read without error: half
	// a read must not look like a real change.
	read("search_console", func(c context.Context) error {
		v, err := s.Reader.Search(c, org, projectID, opportunities.BrandTerms(p.Name, p.Domain), in.Window)
		return keep(&in.Search, v, err)
	})
	read("analytics", func(c context.Context) error {
		v, err := s.Reader.Site(c, projectID, in.Window)
		return keep(&in.Site, v, err)
	})
	read("rankings", func(c context.Context) error {
		v, err := s.Reader.Rankings(c, projectID)
		return keep(&in.Rankings, v, err)
	})
	read("opportunities", func(c context.Context) error {
		v, ran, err := s.Reader.Opportunities(c, org, projectID, now)
		if err == nil {
			in.Opportunities, in.HasOppRun = v, ran
		}
		return err
	})
	read("audit", func(c context.Context) error {
		v, err := s.Reader.Audit(c, projectID)
		return keep(&in.Audit, v, err)
	})
	read("ai_visibility", func(c context.Context) error {
		v, err := s.Reader.AIVisibility(c, org, projectID)
		return keep(&in.AI, v, err)
	})
	if err := ctx.Err(); err != nil {
		return Inputs{}, err
	}
	return in, nil
}

func keep[T any](dst **T, v *T, err error) error {
	if err == nil {
		*dst = v
	}
	return err
}

func projectLabel(p project) string {
	if d := strings.TrimSpace(p.Domain); d != "" {
		return d
	}
	return strings.TrimSpace(p.Name)
}
