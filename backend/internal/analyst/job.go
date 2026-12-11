package analyst

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	// tick is how often the job looks for due briefs and retries.
	tick = 10 * time.Minute
	// claimLease keeps other replicas away from a brief while one works on it.
	claimLease     = 15 * time.Minute
	maxAttempts    = 6
	maxQueuePerRun = 500
	maxWorkPerTick = 20
	// errorChars keeps a stored error short; it never holds a provider body.
	errorChars = 200
	// emptySlot fills an email line the brief has nothing for: Loops rejects
	// an empty variable.
	emptySlot = "-"
)

// Run checks for due briefs every ten minutes until ctx ends.
func (s *Service) Run(ctx context.Context) {
	timer := time.NewTicker(tick)
	defer timer.Stop()
	for {
		if _, err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
			s.logger().ErrorContext(ctx, "seo analyst briefs failed", "err", err)
		}
		if _, err := s.RunReports(ctx); err != nil && ctx.Err() == nil {
			s.logger().ErrorContext(ctx, "growmy weekly reports failed", "err", err)
		}
		if _, err := s.RemindRenewals(ctx); err != nil && ctx.Err() == nil {
			s.logger().ErrorContext(ctx, "rifza renewal reminders failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}

// RunDue queues this week's brief for every schedule whose day and hour have
// come, then works through the queued briefs. It returns how many it
// finished. Nothing happens until the email is configured.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	if !s.canEmail() || s.DB == nil {
		return 0, nil
	}
	now := s.now()
	if err := s.queue(ctx, now); err != nil {
		return 0, err
	}
	done := 0
	for range maxWorkPerTick {
		job, err := s.claim(ctx, now)
		if err != nil || job == nil {
			return done, err
		}
		if err := s.work(ctx, *job); err != nil {
			return done, err
		}
		done++
	}
	return done, nil
}

// queue inserts this week's brief for every enabled schedule that is due and
// was on before its due time, reading schedules a page at a time so none is
// starved however many there are. Schedules already queued this week are
// skipped. The partial unique index on (project, week) makes a second insert,
// from any replica, a no-op.
func (s *Service) queue(ctx context.Context, now time.Time) error {
	return s.queuePages(ctx, now, maxQueuePerRun)
}

func (s *Service) queuePages(ctx context.Context, now time.Time, page int) error {
	after := ""
	for {
		read, last, err := s.queuePage(ctx, now, after, page)
		if err != nil || read < page {
			return err
		}
		after = last
	}
}

// queuePage queues the due schedules among the next page after the project
// ID after, and returns how many it read and the last project ID.
func (s *Service) queuePage(ctx context.Context, now time.Time, after string, page int) (int, string, error) {
	week := Week(now)
	rows, err := s.DB.Query(ctx, `SELECT s.project_id, s.organization_id, s.weekday, s.recipients, s.active_since
		FROM go_analyst_schedules s
		WHERE s.enabled AND s.project_id > $2
			AND NOT EXISTS (SELECT 1 FROM go_analyst_briefs b WHERE b.project_id = s.project_id AND b.week = $3 AND b.trigger = 'schedule')
		ORDER BY s.project_id LIMIT $1`, page, after, week)
	if err != nil {
		return 0, "", fmt.Errorf("list analyst schedules: %w", err)
	}
	type due struct {
		project, org string
		recipients   []string
	}
	var list []due
	read, last := 0, after
	for rows.Next() {
		var d due
		var weekday int
		var since time.Time
		if err := rows.Scan(&d.project, &d.org, &weekday, &d.recipients, &since); err != nil {
			rows.Close()
			return 0, "", fmt.Errorf("read analyst schedule: %w", err)
		}
		read, last = read+1, d.project
		at := dueAt(now, weekday)
		if now.Before(at) || !since.Before(at) || len(d.recipients) == 0 {
			continue
		}
		list = append(list, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, "", fmt.Errorf("iterate analyst schedules: %w", err)
	}
	for _, d := range list {
		if _, err := s.DB.Exec(ctx, `INSERT INTO go_analyst_briefs (id, organization_id, project_id, week, trigger, status, recipients, next_attempt_at, created_at)
			VALUES ($1,$2,$3,$4,'schedule','pending',$5,$6,$6) ON CONFLICT (project_id, week) WHERE trigger = 'schedule' DO NOTHING`,
			"brief-"+rand.Text(), d.org, d.project, week, d.recipients, now); err != nil {
			return 0, "", fmt.Errorf("queue analyst brief: %w", err)
		}
	}
	return read, last, nil
}

type job struct {
	id, org, project, week string
	attempts               int
	brief                  *Brief
	recipients, sentTo     []string
}

// claim takes one due brief for this replica. SKIP LOCKED lets two replicas
// pick different briefs; the lease keeps others away while it is worked on.
func (s *Service) claim(ctx context.Context, now time.Time) (*job, error) {
	var j job
	var raw []byte
	err := s.DB.QueryRow(ctx, `UPDATE go_analyst_briefs b SET attempts = b.attempts + 1, next_attempt_at = $2
		WHERE b.id = (SELECT id FROM go_analyst_briefs WHERE status = 'pending' AND trigger = 'schedule' AND next_attempt_at <= $1
			ORDER BY next_attempt_at, id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING b.id, b.organization_id, b.project_id, b.week, b.attempts, b.brief, b.recipients, b.sent_recipients`,
		now, now.Add(claimLease)).Scan(&j.id, &j.org, &j.project, &j.week, &j.attempts, &raw, &j.recipients, &j.sentTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim analyst brief: %w", err)
	}
	if len(raw) > 0 {
		var b Brief
		if err := json.Unmarshal(raw, &b); err != nil {
			return nil, fmt.Errorf("decode analyst brief: %w", err)
		}
		j.brief = &b
	}
	return &j, nil
}

// work writes the brief once, then emails each recipient that has not had
// it. A failure is retried later; a written brief is never rewritten, so a
// retry sends the same brief.
func (s *Service) work(ctx context.Context, j job) error {
	allowed, err := s.allowed(ctx, j.org)
	if err != nil {
		return s.retry(ctx, j, "Could not check the plan.", err)
	}
	if !allowed {
		return s.finish(ctx, j, StatusSkipped, "The workspace plan does not include GrowMy.")
	}
	replyTo, enabled, err := s.replyTo(ctx, j)
	if err != nil {
		return s.retry(ctx, j, "Could not prepare the email.", err)
	}
	if !enabled {
		return s.finish(ctx, j, StatusSkipped, "GrowMy was turned off before the email went out.")
	}
	if j.brief == nil {
		brief, err := s.Build(ctx, j.org, j.project, s.now())
		if errors.Is(err, ErrNotFound) {
			return s.finish(ctx, j, StatusSkipped, "The website no longer exists.")
		}
		if err != nil {
			return s.retry(ctx, j, "Could not write the brief.", err)
		}
		raw, err := json.Marshal(brief)
		if err != nil {
			return fmt.Errorf("encode analyst brief: %w", err)
		}
		if _, err := s.DB.Exec(ctx, `UPDATE go_analyst_briefs SET brief = $2 WHERE id = $1`, j.id, raw); err != nil {
			return fmt.Errorf("save analyst brief: %w", err)
		}
		j.brief = &brief
	}
	if j.brief.Empty {
		return s.finish(ctx, j, StatusSkipped, "Nothing to report this week, so no email was sent.")
	}
	vars := s.variables(j, *j.brief, replyTo)
	failed := 0
	for _, to := range j.recipients {
		if slices.Contains(j.sentTo, to) {
			continue
		}
		if err := s.Mailer.SendTransactional(ctx, to, s.TemplateID, vars); err != nil {
			failed++
			s.logger().WarnContext(ctx, "seo analyst email failed", "brief", j.id, "err", err)
			continue
		}
		j.sentTo = append(j.sentTo, to)
		if _, err := s.DB.Exec(ctx, `UPDATE go_analyst_briefs SET sent_recipients = array_append(sent_recipients, $2) WHERE id = $1`, j.id, to); err != nil {
			return fmt.Errorf("record analyst recipient: %w", err)
		}
	}
	if failed > 0 {
		return s.retry(ctx, j, fmt.Sprintf("Could not email %d of %d recipients.", failed, len(j.recipients)), nil)
	}
	return s.finish(ctx, j, StatusSent, "")
}

// replyTo is the schedule's reply address, and whether it is still on.
func (s *Service) replyTo(ctx context.Context, j job) (string, bool, error) {
	var reply string
	var enabled bool
	err := s.DB.QueryRow(ctx, `SELECT reply_to, enabled FROM go_analyst_schedules WHERE project_id = $1 AND organization_id = $2`, j.project, j.org).Scan(&reply, &enabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("read analyst reply address: %w", err)
	}
	return reply, enabled, nil
}

// variables are the email's template values: fixed slots, each filled or
// marked empty, because a Loops template has no loops.
func (s *Service) variables(j job, b Brief, replyTo string) map[string]string {
	week, _ := time.Parse("2006-01-02", b.PeriodEnd)
	vars := map[string]string{
		"analystName": Name,
		"projectName": b.ProjectName,
		"weekLabel":   "Week " + j.week,
		"periodLabel": periodLabel(b),
		"headline":    b.Headline,
		"briefUrl":    strings.TrimRight(s.PublicURL, "/") + "/p/" + j.project + "/growmy",
		"replyTo":     replyTo,
		"actionCount": fmt.Sprintf("%d", len(b.Actions)),
	}
	if !week.IsZero() {
		vars["weekLabel"] = "Week to " + week.Format("2 January 2006")
	}
	slots := func(prefix string, items []Item, n int) {
		for i := range n {
			title, detail := emptySlot, emptySlot
			if i < len(items) {
				title, detail = items[i].Title, items[i].Detail
			}
			vars[fmt.Sprintf("%s%dTitle", prefix, i+1)] = title
			vars[fmt.Sprintf("%s%dDetail", prefix, i+1)] = detail
		}
	}
	slots("action", b.Actions, maxActions)
	slots("win", b.Wins, maxWins)
	slots("watch", b.Watch, maxWatch)
	for i := range 4 {
		label, value := emptySlot, emptySlot
		if i < len(b.Numbers) {
			label, value = b.Numbers[i].Label, numberText(b.Numbers[i])
		}
		vars[fmt.Sprintf("number%dLabel", i+1)] = label
		vars[fmt.Sprintf("number%dValue", i+1)] = value
	}
	for key, value := range vars {
		if strings.TrimSpace(value) == "" {
			vars[key] = emptySlot
		}
	}
	return vars
}

func periodLabel(b Brief) string {
	start, err1 := time.Parse("2006-01-02", b.PeriodStart)
	end, err2 := time.Parse("2006-01-02", b.PeriodEnd)
	if err1 != nil || err2 != nil {
		return "Last 28 days"
	}
	return start.Format("2 Jan") + " to " + end.Format("2 Jan 2006") + ", against the 28 days before"
}

// numberText is "1,240 (was 1,100)" or "1,240".
func numberText(n Number) string {
	if n.Previous == nil {
		return whole(n.Value)
	}
	return fmt.Sprintf("%s (was %s)", whole(n.Value), whole(*n.Previous))
}

// retry records a failed attempt: again after 5 minutes doubling to 2 hours,
// or a final failure after maxAttempts.
func (s *Service) retry(ctx context.Context, j job, message string, cause error) error {
	if cause != nil {
		s.logger().WarnContext(ctx, "seo analyst attempt failed", "brief", j.id, "err", cause)
	}
	if j.attempts >= maxAttempts {
		return s.finish(ctx, j, StatusFailed, message)
	}
	delay := min(5*time.Minute<<(j.attempts-1), 2*time.Hour)
	if _, err := s.DB.Exec(ctx, `UPDATE go_analyst_briefs SET last_error = $2, next_attempt_at = $3 WHERE id = $1`,
		j.id, short(message), s.now().Add(delay)); err != nil {
		return fmt.Errorf("record analyst retry: %w", err)
	}
	return nil
}

func (s *Service) finish(ctx context.Context, j job, status, message string) error {
	var sentAt *time.Time
	if status == StatusSent {
		now := s.now()
		sentAt = &now
	}
	if _, err := s.DB.Exec(ctx, `UPDATE go_analyst_briefs SET status = $2, last_error = $3, sent_at = $4 WHERE id = $1`,
		j.id, status, short(message), sentAt); err != nil {
		return fmt.Errorf("finish analyst brief: %w", err)
	}
	return nil
}

func short(text string) string {
	if utf8.RuneCountInString(text) <= errorChars {
		return text
	}
	return string([]rune(text)[:errorChars])
}
