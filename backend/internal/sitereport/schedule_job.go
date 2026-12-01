package sitereport

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	// scheduleTick is how often the job looks for due months and retries.
	scheduleTick = 10 * time.Minute
	// claimLease keeps other replicas away from a run while one works on it.
	claimLease          = 10 * time.Minute
	maxRunAttempts      = 10
	maxTitleSuffixTries = 5
	maxRunsPerTick      = 20
	// errorChars keeps a stored error short; it never holds a provider body.
	errorChars   = 200
	fillerLine   = "See the full report for every number."
	statusSent   = "sent"
	statusFailed = "failed"
)

// Run checks for due reports every ten minutes until shutdown.
func (s *Scheduler) Run(ctx context.Context, logger *slog.Logger) {
	timer := time.NewTicker(scheduleTick)
	defer timer.Stop()
	for {
		if _, err := s.RunDue(ctx, logger); err != nil && ctx.Err() == nil {
			logger.ErrorContext(ctx, "monthly client reports failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// claimed is one run a replica has taken for itself.
type claimed struct {
	id, scheduleID string
	month          time.Time
	attempts       int
	reportID       *string
	shareToken     *string
	headlines      []string
	sentTo         []string
}

// RunDue queues last month's report for every schedule that is due (from the
// 4th of the month) and works through the queued runs. It returns how many
// runs it finished. Nothing happens until the email template is configured.
func (s *Scheduler) RunDue(ctx context.Context, logger *slog.Logger) (int, error) {
	if !s.configured() {
		return 0, nil
	}
	now := s.now()
	if now.Day() >= sendDayOfMonth {
		if err := s.queue(ctx, now); err != nil {
			return 0, err
		}
	}
	done := 0
	for range maxRunsPerTick {
		run, err := s.claim(ctx, now)
		if err != nil {
			return done, err
		}
		if run == nil {
			return done, nil
		}
		if err := s.work(ctx, logger, *run); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// queue adds the previous month for every enabled schedule that was active
// before this month's send date. The UNIQUE (schedule, month) key makes the
// insert a no-op when a run exists, whichever replica queued it.
func (s *Scheduler) queue(ctx context.Context, now time.Time) error {
	this := monthStart(now)
	_, err := s.DB.Exec(ctx, `INSERT INTO go_report_schedule_runs (id, schedule_id, month, next_attempt_at)
		SELECT 'run-' || gen_random_uuid()::text, s.id, $1, $2 FROM go_report_schedules s
		WHERE s.enabled AND s.active_since < $3
		ON CONFLICT (schedule_id, month) DO NOTHING`, this.AddDate(0, -1, 0), now, sendDate(this))
	if err != nil {
		return fmt.Errorf("queue monthly reports: %w", err)
	}
	return nil
}

// claim takes one due run for this replica. SKIP LOCKED lets two replicas pick
// different runs; the lease keeps the others away while it is worked on.
func (s *Scheduler) claim(ctx context.Context, now time.Time) (*claimed, error) {
	var c claimed
	err := s.DB.QueryRow(ctx, `UPDATE go_report_schedule_runs r SET attempts=r.attempts+1, next_attempt_at=$2
		WHERE r.id=(SELECT r2.id FROM go_report_schedule_runs r2 JOIN go_report_schedules s ON s.id=r2.schedule_id
			WHERE r2.status='pending' AND r2.next_attempt_at<=$1 AND s.enabled
			ORDER BY r2.next_attempt_at, r2.id FOR UPDATE OF r2 SKIP LOCKED LIMIT 1)
		RETURNING r.id, r.schedule_id, r.month, r.attempts, r.report_id, r.share_token, r.headlines, r.sent_recipients`,
		now, now.Add(claimLease)).Scan(&c.id, &c.scheduleID, &c.month, &c.attempts, &c.reportID, &c.shareToken, &c.headlines, &c.sentTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim monthly report: %w", err)
	}
	return &c, nil
}

type scheduleRow struct {
	organizationID, projectID, titlePrefix, replyTo, userID, authorName string
	layout                                                              Layout
	recipients                                                          []string
}

func (s *Scheduler) loadSchedule(ctx context.Context, id string) (*scheduleRow, error) {
	var row scheduleRow
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT s.organization_id, s.project_id, s.title_prefix, s.reply_to, s.created_by_user_id, COALESCE(u.name, ''), s.layout, s.recipients
		FROM go_report_schedules s LEFT JOIN "user" u ON u.id=s.created_by_user_id WHERE s.id=$1`, id).
		Scan(&row.organizationID, &row.projectID, &row.titlePrefix, &row.replyTo, &row.userID, &row.authorName, &raw, &row.recipients)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load report schedule: %w", err)
	}
	if err := json.Unmarshal(raw, &row.layout); err != nil {
		return nil, fmt.Errorf("decode report schedule layout: %w", err)
	}
	return &row, nil
}

// work builds the report once, then emails each recipient that has not got it.
// A failure is recorded with a retry time; the report is never rebuilt.
func (s *Scheduler) work(ctx context.Context, logger *slog.Logger, run claimed) error {
	sched, err := s.loadSchedule(ctx, run.scheduleID)
	if err != nil || sched == nil {
		return err // a deleted schedule took its runs with it
	}
	paid, err := s.paid(ctx, sched.organizationID)
	if err != nil {
		return s.retry(ctx, run, "Could not check the plan.", fmt.Errorf("check plan: %w", err), logger)
	}
	if !paid {
		return s.finish(ctx, run, statusFailed, "The workspace plan no longer includes monthly report emails.")
	}
	if run.reportID == nil || run.shareToken == nil {
		if err := s.build(ctx, &run, sched); err != nil {
			return s.retry(ctx, run, userMessage(err, "Could not build the report."), err, logger)
		}
	}
	vars, err := s.variables(ctx, run, sched)
	if err != nil {
		return s.retry(ctx, run, "Could not prepare the email.", err, logger)
	}
	failed := 0
	for _, to := range sched.recipients {
		if slices.Contains(run.sentTo, to) {
			continue
		}
		if err := s.Mailer.SendTransactional(ctx, to, s.TemplateID, vars); err != nil {
			failed++
			logger.WarnContext(ctx, "monthly client report email failed", "run", run.id, "err", err)
			continue
		}
		run.sentTo = append(run.sentTo, to)
		if _, err := s.DB.Exec(ctx, `UPDATE go_report_schedule_runs SET sent_recipients=array_append(sent_recipients, $2) WHERE id=$1`, run.id, to); err != nil {
			return fmt.Errorf("record monthly report recipient: %w", err)
		}
	}
	if failed > 0 {
		return s.retry(ctx, run, fmt.Sprintf("Could not email %d of %d recipients.", failed, len(sched.recipients)), nil, logger)
	}
	return s.finish(ctx, run, statusSent, "")
}

// build makes the previous month's report and saves its share link. A report
// that exists without a link only gets the link on a later attempt.
func (s *Scheduler) build(ctx context.Context, run *claimed, sched *scheduleRow) error {
	if run.reportID == nil {
		first := run.month
		last := first.AddDate(0, 1, -1)
		in := Input{
			StartDate: first.Format(day), EndDate: last.Format(day), Compare: CompareMonth,
			Layout: sched.layout, Share: true,
		}
		name := sched.authorName
		if name == "" {
			name = "Workspace member"
		}
		var result Result
		var err error
		base := sched.titlePrefix + " · " + first.Format("January 2006")
		for n := 1; n <= maxTitleSuffixTries; n++ {
			in.Title = base
			if n > 1 {
				in.Title = fmt.Sprintf("%s (%d)", base, n)
			}
			result, err = s.Reports.Generate(ctx, sched.organizationID, sched.projectID, Author{UserID: sched.userID, Name: name}, in)
			if !errors.Is(err, ErrReportTitleTaken) {
				break
			}
		}
		if err != nil {
			return err
		}
		run.reportID, run.headlines = &result.ReportID, result.Headlines
		run.shareToken = result.ShareToken
		if _, err := s.DB.Exec(ctx, `UPDATE go_report_schedule_runs SET report_id=$2, share_token=$3, headlines=$4 WHERE id=$1`,
			run.id, result.ReportID, result.ShareToken, result.Headlines); err != nil {
			return fmt.Errorf("record monthly report: %w", err)
		}
	}
	if run.shareToken != nil {
		return nil
	}
	meta, err := s.Reports.Reports.Share(ctx, sched.projectID, *run.reportID)
	if err != nil || meta.ShareToken == nil {
		return fmt.Errorf("share monthly report: %w", errors.Join(&Error{Code: "share_failed", Message: "Could not create the share link."}, err))
	}
	run.shareToken = meta.ShareToken
	if _, err := s.DB.Exec(ctx, `UPDATE go_report_schedule_runs SET share_token=$2 WHERE id=$1`, run.id, *meta.ShareToken); err != nil {
		return fmt.Errorf("record monthly report link: %w", err)
	}
	return nil
}

// variables are the email's template values. Loops rejects an empty one, so
// each has a fallback.
func (s *Scheduler) variables(ctx context.Context, run claimed, sched *scheduleRow) (map[string]string, error) {
	project, err := s.Reports.Store.Project(ctx, sched.organizationID, sched.projectID)
	if err != nil {
		return nil, err
	}
	agency := ""
	if s.Reports.Branding != nil {
		if b, ok, err := s.Reports.Branding(ctx, sched.organizationID); err == nil && ok {
			agency = strings.TrimSpace(b.BrandName)
		}
	}
	if agency == "" {
		if err := s.DB.QueryRow(ctx, `SELECT name FROM organization WHERE id=$1`, sched.organizationID).Scan(&agency); err != nil {
			return nil, fmt.Errorf("load workspace name: %w", err)
		}
	}
	vars := map[string]string{
		"agencyName":   agency,
		"projectName":  cmp.Or(strings.TrimSpace(project.Domain), strings.TrimSpace(project.Name)),
		"monthLabel":   run.month.Format("January 2006"),
		"compareLabel": run.month.AddDate(0, -1, 0).Format("January 2006"),
		"reportUrl":    strings.TrimRight(s.PublicURL, "/") + "/s/" + *run.shareToken,
		"replyTo":      sched.replyTo,
	}
	for i := range 3 {
		line := fillerLine
		if i < len(run.headlines) {
			line = run.headlines[i]
		}
		vars[fmt.Sprintf("line%d", i+1)] = line
	}
	for key, value := range vars {
		if strings.TrimSpace(value) == "" {
			vars[key] = "Your website"
		}
	}
	return vars, nil
}

// userMessage is the part of an error that is safe to keep: our own typed
// messages, never a provider's text.
func userMessage(err error, fallback string) string {
	if typed, ok := errors.AsType[*Error](err); ok {
		return shortError(typed.Message)
	}
	return fallback
}

func shortError(text string) string {
	if utf8.RuneCountInString(text) <= errorChars {
		return text
	}
	return string([]rune(text)[:errorChars])
}

// retry records a failed attempt: a retry after 1 minute doubling to 1 hour,
// or a final failure after the tenth attempt.
func (s *Scheduler) retry(ctx context.Context, run claimed, message string, cause error, logger *slog.Logger) error {
	if cause != nil {
		logger.WarnContext(ctx, "monthly client report attempt failed", "run", run.id, "err", cause)
	}
	if run.attempts >= maxRunAttempts {
		return s.finish(ctx, run, statusFailed, message)
	}
	delay := min(time.Minute<<(run.attempts-1), time.Hour)
	if _, err := s.DB.Exec(ctx, `UPDATE go_report_schedule_runs SET last_error=$2, next_attempt_at=$3 WHERE id=$1`,
		run.id, shortError(message), s.now().Add(delay)); err != nil {
		return fmt.Errorf("record monthly report retry: %w", err)
	}
	return nil
}

func (s *Scheduler) finish(ctx context.Context, run claimed, status, message string) error {
	var sentAt *time.Time
	if status == statusSent {
		now := s.now()
		sentAt = &now
	}
	if _, err := s.DB.Exec(ctx, `UPDATE go_report_schedule_runs SET status=$2, last_error=$3, sent_at=$4 WHERE id=$1`,
		run.id, status, shortError(message), sentAt); err != nil {
		return fmt.Errorf("finish monthly report: %w", err)
	}
	return nil
}
