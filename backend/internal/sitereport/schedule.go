package sitereport

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The schedule's limits. The 4th is the first day Search Console's final data
// covers the whole previous month (see gscDelayDays).
const (
	maxRecipients      = 5
	maxPrefixChars     = 80
	defaultTitlePrefix = "SEO report"
	sendDayOfMonth     = 4
	maxScheduleRuns    = 6
)

// PaidPlans says whether a workspace's plan includes monthly reports.
type PaidPlans interface {
	HasPaidPlan(ctx context.Context, organizationID string) (bool, error)
}

// Mailer sends one transactional email (a Loops template and its variables).
type Mailer interface {
	SendTransactional(ctx context.Context, email, templateID string, dataVariables map[string]string) error
}

// ScheduleInput is what the builder saves: the layout it shows now, the title
// prefix and who gets the email.
type ScheduleInput struct {
	Layout      Layout   `json:"layout"`
	TitlePrefix string   `json:"titlePrefix"`
	Recipients  []string `json:"recipients"`
	Enabled     bool     `json:"enabled"`
}

// ScheduleRun is one reported month, as the customer sees it.
type ScheduleRun struct {
	Month    string  `json:"month"`
	Status   string  `json:"status"`
	SentAt   *string `json:"sentAt"`
	ReportID *string `json:"reportId"`
}

// Schedule is a project's monthly email.
type Schedule struct {
	TitlePrefix string        `json:"titlePrefix"`
	Recipients  []string      `json:"recipients"`
	ReplyTo     string        `json:"replyTo"`
	Enabled     bool          `json:"enabled"`
	NextSendAt  *string       `json:"nextSendAt"`
	UpdatedAt   string        `json:"updatedAt"`
	Runs        []ScheduleRun `json:"runs"`
}

// ScheduleState is what the schedule dialog needs: whether this server can
// send, whether the plan allows it, and the schedule if there is one.
type ScheduleState struct {
	Available bool      `json:"available"`
	Paid      bool      `json:"paid"`
	Schedule  *Schedule `json:"schedule"`
}

// Scheduler keeps each project's monthly report schedule and, once a month,
// builds the previous month's report and emails its share link.
type Scheduler struct {
	DB         *pgxpool.Pool
	Reports    *Service
	Plans      PaidPlans
	Mailer     Mailer
	TemplateID string
	PublicURL  string
	Now        func() time.Time
}

func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// configured is false until the email template is set; nothing is built or
// promised before that.
func (s *Scheduler) configured() bool {
	return s != nil && s.DB != nil && s.Reports != nil && s.Mailer != nil && strings.TrimSpace(s.TemplateID) != ""
}

func (s *Scheduler) paid(ctx context.Context, organizationID string) (bool, error) {
	if s.Plans == nil {
		return true, nil
	}
	return s.Plans.HasPaidPlan(ctx, organizationID)
}

// normalizeRecipients trims, lower-cases and de-duplicates the addresses.
func normalizeRecipients(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		trimmed := strings.TrimSpace(item)
		parsed, err := mail.ParseAddress(trimmed)
		// The domain needs a dot: Loops cannot deliver to "a@b", and the
		// builder rejects it too.
		_, domain, _ := strings.Cut(trimmed, "@")
		if err != nil || parsed.Address != trimmed || utf8.RuneCountInString(trimmed) > 254 || !strings.Contains(strings.Trim(domain, "."), ".") {
			return nil, invalid(fmt.Sprintf("%q is not a valid email address.", trimmed))
		}
		trimmed = strings.ToLower(trimmed)
		if !slices.Contains(out, trimmed) {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil, invalid("Add at least one email address.")
	}
	if len(out) > maxRecipients {
		return nil, invalid(fmt.Sprintf("Add up to %d email addresses.", maxRecipients))
	}
	return out, nil
}

func normalizePrefix(prefix string) (string, error) {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return defaultTitlePrefix, nil
	}
	if utf8.RuneCountInString(prefix) > maxPrefixChars {
		return "", invalid(fmt.Sprintf("Keep the report title to %d characters or fewer.", maxPrefixChars))
	}
	return prefix, nil
}

func monthStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func sendDate(month time.Time) time.Time { return month.AddDate(0, 0, sendDayOfMonth-1) }

// nextSend is the 4th of this month when the schedule was active before it and
// the day has not come yet, else the 4th of next month.
func nextSend(now, activeSince time.Time) time.Time {
	this := sendDate(monthStart(now))
	if now.Before(this) && activeSince.Before(this) {
		return this
	}
	return sendDate(monthStart(now).AddDate(0, 1, 0))
}

// Get returns the project's schedule, or none.
func (s *Scheduler) Get(ctx context.Context, organizationID, projectID string) (ScheduleState, error) {
	if s == nil || s.DB == nil {
		return ScheduleState{}, nil
	}
	paid, err := s.paid(ctx, organizationID)
	if err != nil {
		return ScheduleState{}, fmt.Errorf("check plan for report schedule: %w", err)
	}
	state := ScheduleState{Available: s.configured(), Paid: paid}
	var id string
	var item Schedule
	var activeSince, updated time.Time
	err = s.DB.QueryRow(ctx, `SELECT id, title_prefix, recipients, reply_to, enabled, active_since, updated_at
		FROM go_report_schedules WHERE organization_id=$1 AND project_id=$2`, organizationID, projectID).
		Scan(&id, &item.TitlePrefix, &item.Recipients, &item.ReplyTo, &item.Enabled, &activeSince, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return state, nil
	}
	if err != nil {
		return ScheduleState{}, fmt.Errorf("load report schedule: %w", err)
	}
	item.UpdatedAt = updated.UTC().Format(time.RFC3339)
	item.Runs = []ScheduleRun{}
	rows, err := s.DB.Query(ctx, `SELECT month, status, sent_at, report_id FROM go_report_schedule_runs
		WHERE schedule_id=$1 ORDER BY month DESC LIMIT $2`, id, maxScheduleRuns)
	if err != nil {
		return ScheduleState{}, fmt.Errorf("load report schedule runs: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var run ScheduleRun
		var month time.Time
		var sent *time.Time
		if err := rows.Scan(&month, &run.Status, &sent, &run.ReportID); err != nil {
			return ScheduleState{}, fmt.Errorf("read report schedule run: %w", err)
		}
		run.Month = month.Format("2006-01")
		if sent != nil {
			text := sent.UTC().Format(time.RFC3339)
			run.SentAt = &text
		}
		item.Runs = append(item.Runs, run)
	}
	if err := rows.Err(); err != nil {
		return ScheduleState{}, fmt.Errorf("iterate report schedule runs: %w", err)
	}
	if item.Enabled {
		text := nextSend(s.now(), activeSince).Format("2006-01-02")
		item.NextSendAt = &text
	}
	state.Schedule = &item
	return state, nil
}

// Save creates or replaces the project's schedule. A workspace without a paid
// plan cannot turn one on.
func (s *Scheduler) Save(ctx context.Context, organizationID, projectID, userID, userEmail string, in ScheduleInput) (ScheduleState, error) {
	if !s.configured() {
		return ScheduleState{}, &Error{Code: "reports_unavailable", Message: "Monthly report emails are not set up on this server."}
	}
	recipients, err := normalizeRecipients(in.Recipients)
	if err != nil {
		return ScheduleState{}, err
	}
	prefix, err := normalizePrefix(in.TitlePrefix)
	if err != nil {
		return ScheduleState{}, err
	}
	layout, err := normalizeLayout(in.Layout)
	if err != nil {
		return ScheduleState{}, err
	}
	reply := strings.TrimSpace(userEmail)
	if _, err := mail.ParseAddress(reply); err != nil {
		return ScheduleState{}, invalid("Your account has no valid email address to reply to.")
	}
	if in.Enabled {
		paid, err := s.paid(ctx, organizationID)
		if err != nil {
			return ScheduleState{}, fmt.Errorf("check plan for report schedule: %w", err)
		}
		if !paid {
			return ScheduleState{}, &Error{Code: "plan_required", Message: "Monthly report emails need a paid plan. Upgrade to turn them on."}
		}
	}
	if _, err := s.Reports.Store.Project(ctx, organizationID, projectID); err != nil {
		return ScheduleState{}, err
	}
	raw, err := json.Marshal(layout)
	if err != nil {
		return ScheduleState{}, fmt.Errorf("encode report schedule layout: %w", err)
	}
	// active_since moves forward only when the schedule turns on, so a month
	// whose send date passed while it was off is never sent late.
	_, err = s.DB.Exec(ctx, `INSERT INTO go_report_schedules
		(id, organization_id, project_id, layout, title_prefix, recipients, reply_to, created_by_user_id, enabled, active_since, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10)
		ON CONFLICT (project_id) DO UPDATE SET layout=$4, title_prefix=$5, recipients=$6, reply_to=$7, created_by_user_id=$8,
			active_since=CASE WHEN go_report_schedules.enabled THEN go_report_schedules.active_since ELSE $10 END,
			enabled=$9, updated_at=$10
		WHERE go_report_schedules.organization_id=$2`,
		"sched-"+rand.Text(), organizationID, projectID, raw, prefix, recipients, reply, userID, in.Enabled, s.now())
	if err != nil {
		return ScheduleState{}, fmt.Errorf("save report schedule: %w", err)
	}
	return s.Get(ctx, organizationID, projectID)
}

// Delete removes the schedule and its history. It is not an error when there
// is none.
func (s *Scheduler) Delete(ctx context.Context, organizationID, projectID string) error {
	if s == nil || s.DB == nil {
		return &Error{Code: "reports_unavailable", Message: "Monthly report emails are not set up on this server."}
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM go_report_schedules WHERE organization_id=$1 AND project_id=$2`, organizationID, projectID); err != nil {
		return fmt.Errorf("delete report schedule: %w", err)
	}
	return nil
}
