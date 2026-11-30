package sitereport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// examplesPerIssue caps the page URLs listed under one audit issue.
const examplesPerIssue = 5

// Repository reads the stored project, audit and backlink rows.
type Repository struct{ DB *pgxpool.Pool }

// Project returns an active project inside the organization.
func (r Repository) Project(ctx context.Context, organizationID, projectID string) (Project, error) {
	var name string
	var domain *string
	err := r.DB.QueryRow(ctx, `SELECT name, domain FROM projects WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL`, projectID, organizationID).Scan(&name, &domain)
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrProjectNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("load report project: %w", err)
	}
	out := Project{Name: name}
	if domain != nil {
		out.Domain = *domain
	}
	return out, nil
}

// LatestAudit returns the newest finished audit for the report's domain that
// finished before asOf (any time when asOf is zero) and, as Previous, the
// newest earlier one that finished on or before baseEnd.
func (r Repository) LatestAudit(ctx context.Context, projectID, domain string, asOf, baseEnd time.Time) (*Audit, error) {
	if domain == "" {
		return nil, nil
	}
	// A failed audit that crawled pages still has real issues (the dashboard
	// shows them); only audits still running or with no pages are skipped.
	audits, err := r.DB.Query(ctx, `SELECT id, start_url, pages_crawled, started_at, completed_at FROM go_audits
        WHERE project_id=$1 AND (status='completed' OR (status='failed' AND pages_crawled > 0))
        ORDER BY started_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, fmt.Errorf("load latest audit: %w", err)
	}
	defer audits.Close()
	type found struct {
		id    string
		audit Audit
	}
	var latest, previous *found
	cutoff := baseEnd.AddDate(0, 0, 1)
	for audits.Next() && (latest == nil || previous == nil) {
		var id, startURL string
		var completedAt *time.Time
		var startedAt time.Time
		var pages int
		if err := audits.Scan(&id, &startURL, &pages, &startedAt, &completedAt); err != nil {
			return nil, fmt.Errorf("read audit: %w", err)
		}
		// The project domain may be saved with a scheme or www; compare hosts.
		if !matchesDomain(evidenceDomain(startURL), domain) {
			continue
		}
		f := &found{id: id, audit: Audit{PagesCrawled: pages, CompletedAt: startedAt}}
		if completedAt != nil {
			f.audit.CompletedAt = *completedAt
		}
		switch {
		case latest == nil && (asOf.IsZero() || f.audit.CompletedAt.Before(asOf)):
			latest = f
		case previous == nil && f.audit.CompletedAt.Before(cutoff):
			previous = f
		}
	}
	audits.Close()
	if err := audits.Err(); err != nil {
		return nil, fmt.Errorf("iterate audits: %w", err)
	}
	if latest == nil {
		return nil, nil
	}
	out := latest.audit
	if err := r.auditIssues(ctx, latest.id, &out); err != nil {
		return nil, err
	}
	lighthouse, err := r.lighthouse(ctx, latest.id)
	if err != nil {
		return nil, err
	}
	out.Lighthouse = lighthouse
	if previous != nil {
		before := previous.audit
		if err := r.auditIssues(ctx, previous.id, &before); err != nil {
			return nil, err
		}
		out.Previous = &before
	}
	return &out, nil
}

// auditIssues fills an audit's issue types and severity counts.
func (r Repository) auditIssues(ctx context.Context, auditID string, out *Audit) error {
	rows, err := r.DB.Query(ctx, `SELECT issue_type, severity, count(DISTINCT page_url)::int,
		(array_agg(DISTINCT page_url ORDER BY page_url))[1:$2]
		FROM go_audit_issues WHERE audit_id=$1 GROUP BY issue_type, severity`, auditID, examplesPerIssue)
	if err != nil {
		return fmt.Errorf("query audit issues: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var item Issue
		if err := rows.Scan(&item.Type, &item.Severity, &item.Pages, &item.Examples); err != nil {
			return fmt.Errorf("read audit issue: %w", err)
		}
		switch item.Severity {
		case "critical":
			out.Critical += item.Pages
		case "warning":
			out.Warning += item.Pages
		default:
			out.Info += item.Pages
		}
		out.Issues = append(out.Issues, item)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate audit issues: %w", err)
	}
	sortIssues(out.Issues)
	return nil
}

func (r Repository) lighthouse(ctx context.Context, auditID string) (*Lighthouse, error) {
	var out Lighthouse
	var perf, a11y, best, seo *float64
	err := r.DB.QueryRow(ctx, `SELECT count(*)::int, avg(performance_score)::float8, avg(accessibility_score)::float8, avg(best_practices_score)::float8, avg(seo_score)::float8,
		avg(lcp_ms)::float8, avg(cls)::float8, avg(inp_ms)::float8
		FROM go_audit_lighthouse_results WHERE audit_id=$1 AND strategy='mobile' AND error_message IS NULL`, auditID).Scan(
		&out.Pages, &perf, &a11y, &best, &seo, &out.LCPMillis, &out.CLS, &out.INPMillis)
	if err != nil {
		return nil, fmt.Errorf("load lighthouse averages: %w", err)
	}
	if out.Pages == 0 {
		return nil, nil
	}
	out.Performance, out.Accessibility, out.BestPractices, out.SEO = roundScore(perf), roundScore(a11y), roundScore(best), roundScore(seo)
	return &out, nil
}

// LatestBacklinks returns the newest stored snapshot for the domain captured
// before asOf (any time when asOf is zero), or nil, and as Previous the
// newest earlier one captured on or before baseEnd.
func (r Repository) LatestBacklinks(ctx context.Context, projectID, domain string, asOf, baseEnd time.Time) (*Backlinks, error) {
	const columns = `id, rank, backlinks, referring_domains, new_backlinks, lost_backlinks, new_referring_domains, lost_referring_domains, captured_at`
	read := func(row pgx.Row) (*Backlinks, int64, error) {
		var out Backlinks
		var id int64
		var captured string
		err := row.Scan(&id, &out.Rank, &out.Backlinks, &out.ReferringDomains, &out.NewBacklinks, &out.LostBacklinks, &out.NewReferringDomains, &out.LostReferringDomains, &captured)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, 0, nil
		}
		if err != nil {
			return nil, 0, fmt.Errorf("load backlink snapshot: %w", err)
		}
		if t, err := time.Parse(time.RFC3339Nano, captured); err == nil {
			out.CapturedAt = t
		}
		return &out, id, nil
	}
	// captured_at is an ISO text timestamp, so text order is time order.
	stamp := func(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
	until := ""
	if !asOf.IsZero() {
		until = stamp(asOf)
	}
	out, id, err := read(r.DB.QueryRow(ctx, `SELECT `+columns+` FROM backlink_snapshots
		WHERE project_id=$1 AND domain=$2 AND ($3 = '' OR captured_at < $3) ORDER BY captured_at DESC, id DESC LIMIT 1`, projectID, domain, until))
	if err != nil || out == nil {
		return nil, err
	}
	cutoff := stamp(baseEnd.AddDate(0, 0, 1))
	out.Previous, _, err = read(r.DB.QueryRow(ctx, `SELECT `+columns+` FROM backlink_snapshots
		WHERE project_id=$1 AND domain=$2 AND id<>$3 AND captured_at < $4 ORDER BY captured_at DESC, id DESC LIMIT 1`, projectID, domain, id, cutoff))
	if err != nil {
		return nil, err
	}
	return out, nil
}

func roundScore(v *float64) *int {
	if v == nil {
		return nil
	}
	n := int(*v + 0.5)
	return &n
}

func sortIssues(rows []Issue) {
	rank := map[string]int{"critical": 0, "warning": 1}
	weight := func(s string) int {
		if n, ok := rank[s]; ok {
			return n
		}
		return 2
	}
	slices.SortFunc(rows, func(a, b Issue) int {
		if d := weight(a.Severity) - weight(b.Severity); d != 0 {
			return d
		}
		if d := b.Pages - a.Pages; d != 0 {
			return d
		}
		switch {
		case a.Type < b.Type:
			return -1
		case a.Type > b.Type:
			return 1
		}
		return 0
	})
}
