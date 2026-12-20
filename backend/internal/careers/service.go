package careers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/ids"
)

const (
	// MaxCVBytes is the largest CV accepted: a PDF CV is far smaller.
	MaxCVBytes = 5 << 20
	// maxStaffApplications is how many recent applications staff see.
	maxStaffApplications = 500
	maxNameRunes         = 100
	maxCityRunes         = 100
	maxEmailRunes        = 254
	maxLinksRunes        = 500
	minNoteRunes         = 20
	maxNoteRunes         = 3000
	maxExperienceYears   = 50
)

var (
	// ErrInvalid wraps a FieldError: the candidate can correct it.
	ErrInvalid = errors.New("invalid application")
	// ErrDuplicate is a second application from one email for one role.
	ErrDuplicate = errors.New("already applied")
	// ErrNotFound is an application that does not exist.
	ErrNotFound = errors.New("application not found")
)

// FieldError says which field is wrong and how, in words for the candidate.
type FieldError struct {
	Field   string
	Message string
}

func (e FieldError) Error() string { return e.Field + ": " + e.Message }

// Unwrap lets errors.Is match ErrInvalid.
func (e FieldError) Unwrap() error { return ErrInvalid }

// Application is what a candidate sends from the careers page.
type Application struct {
	Role       string
	Name       string
	Email      string
	Phone      string
	City       string
	Experience int
	Links      string
	Note       string
}

// Statuses staff can set, in the order an application moves through them.
var Statuses = []string{"new", "shortlisted", "rejected", "hired"}

// Service stores applications in Postgres, CV included.
type Service struct{ DB *pgxpool.Pool }

// Submit validates and saves one application with its PDF CV.
func (s *Service) Submit(ctx context.Context, a Application, cv []byte) (string, error) {
	a, title, err := validate(a)
	if err != nil {
		return "", err
	}
	if err := validateCV(cv); err != nil {
		return "", err
	}
	id, err := ids.New()
	if err != nil {
		return "", fmt.Errorf("new application id: %w", err)
	}
	_, err = s.DB.Exec(ctx, `INSERT INTO go_job_applications
		(id,role,role_title,name,email,phone,city,experience_years,links,note,cv)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		id, a.Role, title, a.Name, a.Email, a.Phone, a.City, a.Experience, a.Links, a.Note, cv)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		return "", ErrDuplicate
	}
	if err != nil {
		return "", fmt.Errorf("save job application: %w", err)
	}
	return id, nil
}

func validate(a Application) (Application, string, error) {
	a.Role = strings.TrimSpace(a.Role)
	a.Name = strings.TrimSpace(a.Name)
	a.Email = strings.TrimSpace(a.Email)
	a.Phone = strings.TrimSpace(a.Phone)
	a.City = strings.TrimSpace(a.City)
	a.Links = strings.TrimSpace(a.Links)
	a.Note = strings.TrimSpace(a.Note)
	title, ok := roleTitle(a.Role)
	if !ok {
		return a, "", FieldError{"role", "Choose a role from the list."}
	}
	if err := checkText("name", a.Name, 1, maxNameRunes, "Enter your full name."); err != nil {
		return a, "", err
	}
	addr, err := mail.ParseAddress(a.Email)
	if err != nil || addr.Address != a.Email || utf8.RuneCountInString(a.Email) > maxEmailRunes {
		return a, "", FieldError{"email", "Enter a valid email address."}
	}
	if !validPhone(a.Phone) {
		return a, "", FieldError{"phone", "Enter a phone number with 10 to 15 digits."}
	}
	if err := checkText("city", a.City, 1, maxCityRunes, "Enter the city you live in."); err != nil {
		return a, "", err
	}
	if a.Experience < 0 || a.Experience > maxExperienceYears {
		return a, "", FieldError{"experience", "Enter your years of experience, from 0 to 50."}
	}
	if !validLinks(a.Links) {
		return a, "", FieldError{"links", "Enter links that start with https://, one per line."}
	}
	if err := checkText("note", a.Note, minNoteRunes, maxNoteRunes, "Write at least 20 characters on why this role fits you."); err != nil {
		return a, "", err
	}
	return a, title, nil
}

// checkText bounds a field's length and refuses control characters, so what
// staff read is what the candidate typed.
// Only the note may span lines.
func checkText(field, value string, minRunes, maxRunes int, message string) error {
	n := utf8.RuneCountInString(value)
	if !utf8.ValidString(value) || n < minRunes || n > maxRunes {
		return FieldError{field, message}
	}
	multiline := field == "note"
	for _, r := range value {
		if unicode.IsControl(r) && (!multiline || (r != '\n' && r != '\r' && r != '\t')) {
			return FieldError{field, message}
		}
	}
	return nil
}

func validPhone(phone string) bool {
	if len(phone) > 30 {
		return false
	}
	digits := 0
	for i, r := range phone {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '+' && i == 0, r == ' ', r == '-':
		default:
			return false
		}
	}
	return digits >= 10 && digits <= 15
}

// validLinks accepts up to a few http(s) links, one per line, or none.
func validLinks(links string) bool {
	if utf8.RuneCountInString(links) > maxLinksRunes {
		return false
	}
	for line := range strings.Lines(links) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		u, err := url.Parse(line)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || strings.ContainsAny(line, " \t") {
			return false
		}
	}
	return true
}

// validateCV accepts a PDF only: the smallest common CV format, and one a
// browser shows without running anything.
func validateCV(cv []byte) error {
	if len(cv) == 0 {
		return FieldError{"cv", "Attach your CV as a PDF."}
	}
	if len(cv) > MaxCVBytes {
		return FieldError{"cv", "Your CV must be 5 MB or smaller."}
	}
	if !bytes.HasPrefix(cv, []byte("%PDF-")) {
		return FieldError{"cv", "Your CV must be a PDF file."}
	}
	return nil
}

// StaffApplication is one application as staff see it, without the CV bytes.
type StaffApplication struct {
	ID              string     `json:"id"`
	CreatedAt       time.Time  `json:"createdAt"`
	Role            string     `json:"role"`
	RoleTitle       string     `json:"roleTitle"`
	Name            string     `json:"name"`
	Email           string     `json:"email"`
	Phone           string     `json:"phone"`
	City            string     `json:"city"`
	Experience      int        `json:"experience"`
	Links           string     `json:"links"`
	Note            string     `json:"note"`
	CVBytes         int        `json:"cvBytes"`
	Status          string     `json:"status"`
	StatusChangedAt *time.Time `json:"statusChangedAt"`
	StatusChangedBy string     `json:"statusChangedBy"`
}

// Recent lists the newest applications for staff.
func (s *Service) Recent(ctx context.Context) ([]StaffApplication, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,created_at,role,role_title,name,email,phone,city,experience_years,links,note,
		octet_length(cv),status,status_changed_at,status_changed_by
		FROM go_job_applications ORDER BY created_at DESC, id LIMIT $1`, maxStaffApplications)
	if err != nil {
		return nil, fmt.Errorf("list job applications: %w", err)
	}
	defer rows.Close()
	out := []StaffApplication{}
	for rows.Next() {
		var a StaffApplication
		if err := rows.Scan(&a.ID, &a.CreatedAt, &a.Role, &a.RoleTitle, &a.Name, &a.Email, &a.Phone, &a.City, &a.Experience,
			&a.Links, &a.Note, &a.CVBytes, &a.Status, &a.StatusChangedAt, &a.StatusChangedBy); err != nil {
			return nil, fmt.Errorf("read job application: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// CV returns an application's PDF and the candidate's name for its filename.
func (s *Service) CV(ctx context.Context, id string) ([]byte, string, error) {
	var cv []byte
	var name string
	err := s.DB.QueryRow(ctx, `SELECT cv,name FROM go_job_applications WHERE id=$1`, id).Scan(&cv, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("read job application cv: %w", err)
	}
	return cv, name, nil
}

// SetStatus moves an application to status and records which staff member
// did it.
func (s *Service) SetStatus(ctx context.Context, id, status, staffEmail string) error {
	if !slices.Contains(Statuses, status) {
		return FieldError{"status", "Unknown status."}
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_job_applications SET status=$2,status_changed_at=now(),status_changed_by=$3 WHERE id=$1`, id, status, staffEmail)
	if err != nil {
		return fmt.Errorf("update job application status: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Delete removes an application and its CV for good, e.g. when a candidate
// asks for their data to be removed.
func (s *Service) Delete(ctx context.Context, id string) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM go_job_applications WHERE id=$1`, id)
	if err != nil {
		return fmt.Errorf("delete job application: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
