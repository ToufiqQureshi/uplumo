package support

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
)

// The support desk: staff answer reports from the staff console. A reply is
// saved first and emailed to the customer from support@uplumo.com by the
// background sender, signed with the staff member's name and "Team Uplumo".
const (
	maxReplyRunes = 10000
	// subjectRunes is how much of the customer's message the email subject
	// repeats ("Re: …").
	subjectRunes = 70
	// fallbackStaffName signs a reply from a staff account with no name.
	fallbackStaffName = "Uplumo Support"
)

// ErrClosed is a reply to a report staff have closed.
var ErrClosed = errors.New("support report is closed")

// Reply is one staff answer to a report.
type Reply struct {
	ID         string     `json:"id"`
	StaffName  string     `json:"staffName"`
	StaffEmail string     `json:"staffEmail"`
	Body       string     `json:"body"`
	CreatedAt  time.Time  `json:"createdAt"`
	SentAt     *time.Time `json:"sentAt"`
	Attempts   int        `json:"attempts"`
}

// ReplyInput is what staff send from the console.
type ReplyInput struct {
	Body           string `json:"body"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// AddReply saves a staff reply to send. The same idempotency key returns the
// saved reply, so a double click or a retry never emails the customer twice.
func (s *Service) AddReply(ctx context.Context, staff auth.User, reportID string, in ReplyInput) (Reply, error) {
	body := strings.TrimSpace(in.Body)
	n := utf8.RuneCountInString(body)
	if n < 1 || n > maxReplyRunes || !utf8.ValidString(body) || !uuidPattern.MatchString(in.IdempotencyKey) || staff.ID == "" {
		return Reply{}, ErrInvalid
	}
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return Reply{}, fmt.Errorf("begin support reply: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM go_support_reports WHERE id=$1 FOR UPDATE`, reportID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Reply{}, ErrNotFound
		}
		return Reply{}, fmt.Errorf("read support report: %w", err)
	}
	var r Reply
	err = tx.QueryRow(ctx, `SELECT id,staff_name,staff_email,body,created_at,sent_at,send_attempts FROM go_support_replies WHERE report_id=$1 AND idempotency_key=$2`, reportID, in.IdempotencyKey).
		Scan(&r.ID, &r.StaffName, &r.StaffEmail, &r.Body, &r.CreatedAt, &r.SentAt, &r.Attempts)
	if err == nil {
		if r.Body != body {
			return Reply{}, ErrConflict
		}
		return r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Reply{}, fmt.Errorf("read support reply: %w", err)
	}
	if status == "closed" {
		return Reply{}, ErrClosed
	}
	var name, email string
	if err := tx.QueryRow(ctx, `SELECT coalesce(name,''),email FROM "user" WHERE id=$1`, staff.ID).Scan(&name, &email); err != nil {
		return Reply{}, fmt.Errorf("read staff name: %w", err)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = fallbackStaffName
	}
	if r.ID, err = ids.New(); err != nil {
		return Reply{}, err
	}
	r.StaffName, r.StaffEmail, r.Body = name, email, body
	if err := tx.QueryRow(ctx, `INSERT INTO go_support_replies(id,report_id,staff_user_id,staff_email,staff_name,idempotency_key,body)
		VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING created_at`, r.ID, reportID, staff.ID, email, name, in.IdempotencyKey, body).Scan(&r.CreatedAt); err != nil {
		return Reply{}, fmt.Errorf("save support reply: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Reply{}, fmt.Errorf("commit support reply: %w", err)
	}
	return r, nil
}

// SetStatus opens or closes a report.
func (s *Service) SetStatus(ctx context.Context, staff auth.User, reportID, status string) error {
	if status != "open" && status != "closed" {
		return ErrInvalid
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_support_reports SET status=$2,
		closed_at=CASE WHEN $2='closed' THEN now() END,
		closed_by=CASE WHEN $2='closed' THEN $3::text END
		WHERE id=$1`, reportID, status, staff.ID)
	if err != nil {
		return fmt.Errorf("set support status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SendPendingReplies emails up to ten saved replies. A failed send retries
// with backoff (1 minute doubling, at most 1 hour), up to 10 attempts.
func (s *Service) SendPendingReplies(ctx context.Context) (int, error) {
	if s.Mailer == nil || s.ReplyTemplateID == "" {
		return 0, nil
	}
	sent := 0
	for range 10 {
		tx, err := s.DB.Begin(ctx)
		if err != nil {
			return sent, err
		}
		var id, reportID, staffName, body, description, customer string
		var attempts int
		err = tx.QueryRow(ctx, `SELECT p.id,p.report_id,p.staff_name,p.body,r.description,coalesce(u.email,''),p.send_attempts
			FROM go_support_replies p JOIN go_support_reports r ON r.id=p.report_id LEFT JOIN "user" u ON u.id=r.user_id
			WHERE p.sent_at IS NULL AND p.send_attempts<10 AND p.next_send_at<=now()
			ORDER BY p.next_send_at,p.id FOR UPDATE OF p SKIP LOCKED LIMIT 1`).
			Scan(&id, &reportID, &staffName, &body, &description, &customer, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			_ = tx.Rollback(ctx)
			return sent, nil
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return sent, err
		}
		var sendErr error
		if customer == "" {
			// The customer deleted their account: nobody to email.
			sendErr = errors.New("the customer's account no longer exists")
			attempts = 9
		} else {
			sendErr = s.Mailer.SendTransactional(ctx, customer, s.ReplyTemplateID, map[string]string{
				"body": body, "staffName": staffName, "subject": subject(description),
				"originalMessage": description, "ticketId": reportID,
			})
		}
		if sendErr == nil {
			_, err = tx.Exec(ctx, `UPDATE go_support_replies SET sent_at=now(),send_attempts=send_attempts+1 WHERE id=$1`, id)
		} else {
			delay := min(time.Minute*time.Duration(1<<attempts), time.Hour)
			_, err = tx.Exec(ctx, `UPDATE go_support_replies SET send_attempts=$3,next_send_at=now()+$2::interval WHERE id=$1`, id, fmt.Sprintf("%d seconds", int(delay.Seconds())), attempts+1)
		}
		if err != nil {
			_ = tx.Rollback(ctx)
			return sent, err
		}
		if err = tx.Commit(ctx); err != nil {
			return sent, err
		}
		if sendErr != nil {
			return sent, fmt.Errorf("send support reply %s: %w", id, sendErr)
		}
		sent++
	}
	return sent, nil
}

// subject is the start of the customer's message on one line, for "Re: …".
func subject(description string) string {
	line := strings.Join(strings.Fields(description), " ")
	if utf8.RuneCountInString(line) <= subjectRunes {
		return line
	}
	return strings.TrimSpace(string([]rune(line)[:subjectRunes])) + "…"
}

// replies loads every report's replies in one query, keyed by report.
func (s *Service) replies(ctx context.Context, reportIDs []string) (map[string][]Reply, error) {
	out := map[string][]Reply{}
	if len(reportIDs) == 0 {
		return out, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT report_id,id,staff_name,staff_email,body,created_at,sent_at,send_attempts
		FROM go_support_replies WHERE report_id=ANY($1) ORDER BY created_at,id`, reportIDs)
	if err != nil {
		return nil, fmt.Errorf("list support replies: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var report string
		var r Reply
		if err := rows.Scan(&report, &r.ID, &r.StaffName, &r.StaffEmail, &r.Body, &r.CreatedAt, &r.SentAt, &r.Attempts); err != nil {
			return nil, fmt.Errorf("read support reply: %w", err)
		}
		out[report] = append(out[report], r)
	}
	return out, rows.Err()
}
