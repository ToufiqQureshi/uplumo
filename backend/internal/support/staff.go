package support

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Screenshot links are signed so they open without a login: an email client
// fetches images with no Uplumo session, and staff open them from any device.
const (
	// emailLinkTTL keeps the email's image and link working for a month.
	emailLinkTTL = 30 * 24 * time.Hour
	// staffLinkTTL is enough for one look at the staff console.
	staffLinkTTL = time.Hour
	// maxStaffReports is how many recent reports the staff console lists.
	maxStaffReports = 200
)

// StaffReport is one support report as staff see it.
type StaffReport struct {
	ID               string     `json:"id"`
	CreatedAt        time.Time  `json:"createdAt"`
	Kind             string     `json:"kind"`
	Description      string     `json:"description"`
	PagePath         string     `json:"pagePath"`
	AppVersion       string     `json:"appVersion"`
	RequestID        string     `json:"requestId"`
	ReporterEmail    string     `json:"reporterEmail"`
	OrganizationID   string     `json:"organizationId"`
	OrganizationName string     `json:"organizationName"`
	ScreenshotURL    string     `json:"screenshotUrl"`
	NotifiedAt       *time.Time `json:"notifiedAt"`
	EmailAttempts    int        `json:"emailAttempts"`
	Status           string     `json:"status"`
	ClosedAt         *time.Time `json:"closedAt"`
	Replies          []Reply    `json:"replies"`
}

// ScreenshotURL is a link to a report's screenshot that works until expires.
func (s *Service) ScreenshotURL(id string, expires time.Time) string {
	exp := strconv.FormatInt(expires.Unix(), 10)
	q := url.Values{"exp": {exp}, "sig": {s.sign(id, exp)}}
	return strings.TrimRight(s.PublicURL, "/") + "/api/v1/support/screenshots/" + url.PathEscape(id) + "?" + q.Encode()
}

func (s *Service) sign(id, exp string) string {
	mac := hmac.New(sha256.New, s.Secret)
	mac.Write([]byte("support-screenshot\x00" + id + "\x00" + exp))
	return hex.EncodeToString(mac.Sum(nil))
}

// SignedScreenshot returns a screenshot for a link ScreenshotURL made, until
// the link expires. Any other link is not found.
func (s *Service) SignedScreenshot(ctx context.Context, id, exp, sig string, now time.Time) ([]byte, string, error) {
	unix, err := strconv.ParseInt(exp, 10, 64)
	if len(s.Secret) == 0 || err != nil || now.Unix() > unix || !hmac.Equal([]byte(sig), []byte(s.sign(id, exp))) {
		return nil, "", ErrNotFound
	}
	var data []byte
	var mime string
	err = s.DB.QueryRow(ctx, `SELECT screenshot,screenshot_mime FROM go_support_reports WHERE id=$1 AND screenshot IS NOT NULL`, id).Scan(&data, &mime)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", fmt.Errorf("read support screenshot: %w", err)
	}
	return data, mime, nil
}

// Recent lists the newest support reports for staff, with who sent them and
// whether the team email went out.
func (s *Service) Recent(ctx context.Context, now time.Time) ([]StaffReport, error) {
	rows, err := s.DB.Query(ctx, `SELECT r.id,r.created_at,r.kind,r.description,r.page_path,r.app_version,r.request_id,
		COALESCE(u.email,''),r.organization_id,COALESCE(o.name,''),r.screenshot IS NOT NULL,r.notified_at,r.notification_attempts,r.status,r.closed_at
		FROM go_support_reports r
		LEFT JOIN "user" u ON u.id=r.user_id
		LEFT JOIN organization o ON o.id=r.organization_id
		ORDER BY r.created_at DESC, r.id LIMIT $1`, maxStaffReports)
	if err != nil {
		return nil, fmt.Errorf("list support reports: %w", err)
	}
	defer rows.Close()
	out := []StaffReport{}
	for rows.Next() {
		var r StaffReport
		var shot bool
		if err := rows.Scan(&r.ID, &r.CreatedAt, &r.Kind, &r.Description, &r.PagePath, &r.AppVersion, &r.RequestID,
			&r.ReporterEmail, &r.OrganizationID, &r.OrganizationName, &shot, &r.NotifiedAt, &r.EmailAttempts, &r.Status, &r.ClosedAt); err != nil {
			return nil, fmt.Errorf("read support report: %w", err)
		}
		if shot {
			r.ScreenshotURL = s.ScreenshotURL(r.ID, now.Add(staffLinkTTL))
		}
		r.Replies = []Reply{}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, len(out))
	for i := range out {
		ids[i] = out[i].ID
	}
	replies, err := s.replies(ctx, ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if r, ok := replies[out[i].ID]; ok {
			out[i].Replies = r
		}
	}
	return out, nil
}
