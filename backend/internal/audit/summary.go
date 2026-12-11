package audit

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// IssueCount is how many pages of the latest finished audit have one kind of
// issue, ignored issues left out.
type IssueCount struct {
	IssueType IssueType
	Severity  IssueSeverity
	Title     string
	Pages     int
}

// IssueSummary is the latest finished audit of a project, counted by issue.
type IssueSummary struct {
	AuditID     string
	CompletedAt time.Time
	Pages       int
	Issues      []IssueCount // critical first, then by pages
}

// LatestIssueSummary counts the issues of the project's newest completed
// audit in one query, leaving out what the customer ignored. ok is false when
// the project has no completed audit.
func (r *Repository) LatestIssueSummary(ctx context.Context, projectID string) (IssueSummary, bool, error) {
	var s IssueSummary
	var completed *time.Time
	err := r.pool.QueryRow(ctx, `SELECT id, completed_at, pages_crawled FROM go_audits
		WHERE project_id = $1 AND status = 'completed' AND completed_at IS NOT NULL
		ORDER BY completed_at DESC LIMIT 1`, projectID).Scan(&s.AuditID, &completed, &s.Pages)
	if errors.Is(err, pgx.ErrNoRows) {
		return IssueSummary{}, false, nil
	}
	if err != nil {
		return IssueSummary{}, false, fmt.Errorf("load latest completed audit: %w", err)
	}
	s.CompletedAt = completed.UTC()
	rows, err := r.pool.Query(ctx, `SELECT i.issue_type, i.severity, count(DISTINCT i.page_url)
		FROM go_audit_issues i
		WHERE i.audit_id = $1 AND i.issue_type <> $3 AND NOT EXISTS (
			SELECT 1 FROM go_audit_issues_ignored g
			WHERE g.project_id = $2 AND g.issue_type = i.issue_type AND g.page_url = i.page_url)
		GROUP BY i.issue_type, i.severity
		ORDER BY CASE i.severity WHEN 'critical' THEN 0 WHEN 'warning' THEN 1 ELSE 2 END, count(DISTINCT i.page_url) DESC, i.issue_type`,
		// "External link checks are queued" says the audit is still
		// working, not that the site has a problem.
		s.AuditID, projectID, string(IssueExternalChecksPending))
	if err != nil {
		return IssueSummary{}, false, fmt.Errorf("count audit issues: %w", err)
	}
	defer rows.Close()
	s.Issues = []IssueCount{}
	for rows.Next() {
		var c IssueCount
		var issueType, severity string
		if err := rows.Scan(&issueType, &severity, &c.Pages); err != nil {
			return IssueSummary{}, false, fmt.Errorf("read audit issue count: %w", err)
		}
		c.IssueType, c.Severity = IssueType(issueType), IssueSeverity(severity)
		c.Title = issueType
		if d, ok := DescribeIssueType(issueType); ok && d.Title != "" {
			c.Title = d.Title
		}
		s.Issues = append(s.Issues, c)
	}
	if err := rows.Err(); err != nil {
		return IssueSummary{}, false, fmt.Errorf("iterate audit issue counts: %w", err)
	}
	return s, true, nil
}
