package audit

import (
	"context"
	"testing"
	"time"
)

func TestLatestIssueSummaryCountsPagesAndLeavesOutIgnored(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool := auditTestPool(ctx, t)
	repo := NewRepository(pool)
	projectID := seedProject(ctx, t, pool, "org-"+suffix(t))
	if _, ok, err := repo.LatestIssueSummary(ctx, projectID); ok || err != nil {
		t.Fatalf("no audit: ok=%v err=%v", ok, err)
	}
	older, latest := "audit-"+suffix(t), "audit-"+suffix(t)
	seedRepositoryAudit(ctx, t, repo, older, projectID)
	seedRepositoryAudit(ctx, t, repo, latest, projectID)
	running := "audit-" + suffix(t)
	seedRepositoryAudit(ctx, t, repo, running, projectID)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE go_audits SET status='completed', completed_at=$2, pages_crawled=10 WHERE id=$1`, []any{older, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)}},
		{`UPDATE go_audits SET status='completed', completed_at=$2, pages_crawled=42 WHERE id=$1`, []any{latest, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}},
		{`INSERT INTO go_audit_issues (id, audit_id, page_url, issue_type, severity) VALUES
			($1||'-1', $1, 'https://example.com/a', 'missing_title', 'critical'),
			($1||'-2', $1, 'https://example.com/a', 'missing_title', 'critical'),
			($1||'-3', $1, 'https://example.com/b', 'missing_title', 'critical'),
			($1||'-4', $1, 'https://example.com/c', 'missing_title', 'critical'),
			($1||'-5', $1, 'https://example.com/a', 'thin_content', 'warning'),
			($1||'-6', $1, 'https://example.com/b', 'thin_content', 'warning'),
			($1||'-7', $1, 'https://example.com/c', 'thin_content', 'warning'),
			($1||'-8', $1, 'https://example.com/', 'external-checks-pending', 'info')`, []any{latest}},
		{`INSERT INTO go_audit_issues (id, audit_id, page_url, issue_type, severity) VALUES ($1||'-1', $1, 'https://example.com/z', 'broken_link', 'critical')`, []any{older}},
		{`INSERT INTO go_audit_issues_ignored (id, project_id, issue_type, page_url) VALUES ($1, $2, 'missing_title', 'https://example.com/c')`, []any{"ign-" + suffix(t), projectID}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	got, ok, err := repo.LatestIssueSummary(ctx, projectID)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got.AuditID != latest || got.Pages != 42 || len(got.Issues) != 2 {
		t.Fatalf("summary = %+v", got)
	}
	// Critical comes first even with fewer pages; the ignored page, the
	// duplicate row on page a and the "checks still queued" status row are
	// not counted.
	if got.Issues[0].IssueType != "missing_title" || got.Issues[0].Pages != 2 || got.Issues[1].IssueType != "thin_content" || got.Issues[1].Pages != 3 {
		t.Fatalf("issues = %+v", got.Issues)
	}
	if got.Issues[0].Title == "" {
		t.Fatal("issue title missing")
	}
}
