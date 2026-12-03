package audit

import (
	"slices"
	"strconv"
	"testing"
)

// TestRoleMappingComplete verifies every IssueType has at least one role.
func TestRoleMappingComplete(t *testing.T) {
	for it := range issueRegistry {
		roles := rolesForIssue(it)
		// Allow empty roles for meta issue types (external checks pending/incomplete),
		// but all others must have at least one role
		if it != IssueExternalChecksPending && it != IssueExternalChecksIncomplete {
			if len(roles) == 0 {
				t.Errorf("IssueType %q has no role mapping", it)
			}
		}
	}
}

// TestRoleMappingCoverage verifies all roles in the map exist as constants.
func TestRoleMappingCoverage(t *testing.T) {
	for it, roles := range roleMap {
		for _, role := range roles {
			if role != RoleDeveloper && role != RoleSEO && role != RoleContent {
				t.Errorf("IssueType %q has invalid role %q", it, role)
			}
		}
		// Verify the issue type exists in the registry
		if _, ok := issueRegistry[it]; !ok {
			t.Errorf("roleMap has unknown IssueType %q", it)
		}
	}
}

// TestHasRole verifies role membership checks work correctly.
func TestHasRole(t *testing.T) {
	tests := []struct {
		issueType IssueType
		role      Role
		want      bool
	}{
		{IssueMissingTitle, RoleContent, true},
		{IssueMissingTitle, RoleSEO, true},
		{IssueMissingTitle, RoleDeveloper, false},
		{IssueMissingViewport, RoleDeveloper, true},
		{IssueMissingViewport, RoleSEO, false},
		{IssueExternalChecksPending, RoleDeveloper, false},
	}
	for _, tt := range tests {
		got := hasRole(tt.issueType, tt.role)
		if got != tt.want {
			t.Errorf("hasRole(%q, %q) = %v, want %v", tt.issueType, tt.role, got, tt.want)
		}
	}
}

// TestBuildRoleReportDeveloper verifies developer-specific reports filter correctly.
func TestBuildRoleReportDeveloper(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 10,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
		Issues: []IssueRecord{
			{IssueType: "missing-title", Severity: SeverityCritical, PageURL: "https://example.com/page1"},
			{IssueType: "missing-viewport", Severity: SeverityWarning, PageURL: "https://example.com/page2"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/page3"},
		},
	}

	report := BuildRoleReport(results, RoleDeveloper)

	// Developer should see missing-viewport (developer issue)
	// Developer should NOT see missing-title (content/seo issue)
	// Developer should NOT see broken-external-link (seo issue)
	if report.Summary.Total != 1 {
		t.Errorf("developer report total = %d, want 1", report.Summary.Total)
	}
	if len(report.Issues) != 1 || report.Issues[0].Type != "missing-viewport" {
		t.Errorf("developer report issues = %v, want [missing-viewport]", report.Issues)
	}
}

// TestBuildRoleReportSEO verifies seo-specific reports filter correctly.
func TestBuildRoleReportSEO(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 10,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
		Issues: []IssueRecord{
			{IssueType: "missing-title", Severity: SeverityCritical, PageURL: "https://example.com/page1"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/page2"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/page3"},
			{IssueType: "missing-viewport", Severity: SeverityWarning, PageURL: "https://example.com/page4"},
		},
	}

	report := BuildRoleReport(results, RoleSEO)

	// SEO should see missing-title and broken-external-link
	// SEO should NOT see missing-viewport (developer only)
	if report.Summary.Total != 3 {
		t.Errorf("seo report total = %d, want 3", report.Summary.Total)
	}
	if report.Summary.Critical != 1 || report.Summary.Warning != 2 {
		t.Errorf("seo report critical=%d warning=%d, want critical=1 warning=2", report.Summary.Critical, report.Summary.Warning)
	}

	// Verify broken-external-link aggregates URLs correctly
	var brokenLink *RoleReportIssue
	for _, issue := range report.Issues {
		if issue.Type == "broken-external-link" {
			brokenLink = &issue
			break
		}
	}
	if brokenLink == nil {
		t.Fatal("broken-external-link not in seo report")
	}
	if brokenLink.AffectedURLCount != 2 || len(brokenLink.AffectedURLs) != 2 {
		t.Errorf("broken-external-link affected URLs = %d (shown %d), want 2", brokenLink.AffectedURLCount, len(brokenLink.AffectedURLs))
	}
}

// TestBuildRoleReportContent verifies content-specific reports filter correctly.
func TestBuildRoleReportContent(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 10,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
		Issues: []IssueRecord{
			{IssueType: "missing-title", Severity: SeverityCritical, PageURL: "https://example.com/page1"},
			{IssueType: "missing-h1", Severity: SeverityWarning, PageURL: "https://example.com/page2"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/page3"},
		},
	}

	report := BuildRoleReport(results, RoleContent)

	// Content should see missing-title and missing-h1
	// Content should NOT see broken-external-link (seo only)
	if report.Summary.Total != 2 {
		t.Errorf("content report total = %d, want 2", report.Summary.Total)
	}
	types := make([]string, len(report.Issues))
	for i, issue := range report.Issues {
		types[i] = issue.Type
	}
	if !slices.Contains(types, "missing-title") || !slices.Contains(types, "missing-h1") {
		t.Errorf("content report issues = %v, want [missing-title, missing-h1]", types)
	}
}

// TestBuildRoleReportPassed verifies passed checks are listed correctly.
func TestBuildRoleReportPassed(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 10,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
		Issues: []IssueRecord{
			{IssueType: "missing-title", Severity: SeverityCritical, PageURL: "https://example.com/page1"},
		},
	}

	report := BuildRoleReport(results, RoleContent)

	// Content has missing-title issue, so many checks passed but not "Missing title tag"
	if len(report.Passed) == 0 {
		t.Error("content report should have passed checks")
	}
	if slices.Contains(report.Passed, "Missing title tag") {
		t.Error("'Missing title tag' should not be in passed checks when missing-title issue exists")
	}
}

// TestBuildRoleReportSortsBySeverity verifies issues are sorted by severity then count.
func TestBuildRoleReportSortsBySeverity(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 10,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
		Issues: []IssueRecord{
			{IssueType: "broken-internal-link", Severity: SeverityCritical, PageURL: "https://example.com/p1"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/p2"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/p3"},
			{IssueType: "broken-external-link", Severity: SeverityWarning, PageURL: "https://example.com/p4"},
			{IssueType: "broken-internal-link", Severity: SeverityCritical, PageURL: "https://example.com/p5"},
		},
	}

	report := BuildRoleReport(results, RoleSEO)

	// Should sort: critical first, then warning
	// Within warning, should sort by count desc
	if len(report.Issues) < 2 {
		t.Fatal("not enough issues in report")
	}
	if report.Issues[0].Severity != "critical" {
		t.Errorf("first issue severity = %s, want critical", report.Issues[0].Severity)
	}
	if report.Issues[1].Severity != "warning" {
		t.Errorf("second issue severity = %s, want warning", report.Issues[1].Severity)
	}
}

// TestBuildRoleReportURLLimit verifies max 50 URLs are returned.
func TestBuildRoleReportURLLimit(t *testing.T) {
	results := ResultsPayload{
		Audit: ResultAudit{
			ID:           "audit1",
			StartURL:     "https://example.com",
			Status:       "completed",
			PagesCrawled: 100,
			StartedAt:    "2024-01-01T00:00:00Z",
		},
	}
	// Create 60 issues of the same type with different URLs
	for i := range 60 {
		results.Issues = append(results.Issues, IssueRecord{
			IssueType: "broken-external-link",
			Severity:  SeverityWarning,
			PageURL:   "https://example.com/page-" + strconv.Itoa(i),
		})
	}

	report := BuildRoleReport(results, RoleSEO)

	if len(report.Issues) != 1 {
		t.Fatalf("expected 1 issue, got %d", len(report.Issues))
	}
	issue := report.Issues[0]
	if issue.AffectedURLCount != 60 {
		t.Errorf("affected URL count = %d, want 60", issue.AffectedURLCount)
	}
	if len(issue.AffectedURLs) != 50 {
		t.Errorf("affected URLs list length = %d, want 50", len(issue.AffectedURLs))
	}
}
