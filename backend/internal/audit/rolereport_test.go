package audit

import (
	"slices"
	"strings"
	"testing"
)

func completedAudit(pages int) ResultAudit {
	return ResultAudit{ID: "a1", StartURL: "https://example.com/", Status: "completed", PagesCrawled: pages}
}

func TestPassedNeverClaimsChecksThatDidNotRun(t *testing.T) {
	externalTitle := issueRegistry[IssueBrokenExternalLink].Title
	largeImageTitle := issueRegistry[IssueLargeImage].Title
	schemaTitle := issueRegistry[IssueMissingBusinessSchema].Title
	hreflangTitle := issueRegistry[IssueHreflangNoSelf].Title
	sitemapTitle := issueRegistry[IssueSitemapNoindex].Title
	viewportTitle := issueRegistry[IssueMissingViewport].Title
	altTitle := issueRegistry[IssueImagesMissingAlt].Title
	h1Title := issueRegistry[IssueMissingH1].Title
	brokenLinkTitle := issueRegistry[IssueBrokenInternalLink].Title
	orphanTitle := issueRegistry[IssueOrphanPage].Title
	hostTitle := issueRegistry[IssueHostNotRedirected].Title
	completeCrawl := func(complete bool) ResultAudit {
		audit := completedAudit(5)
		audit.CrawlComplete = &complete
		return audit
	}

	withPages := []PageRecord{{URL: "https://example.com/", ImagesTotal: 3, HreflangTags: []string{"en"}, InSitemap: true}}
	tests := []struct {
		name     string
		results  ResultsPayload
		role     Role
		present  []string
		absent   []string
		wantNone bool
	}{
		{
			name:    "complete audit lists what ran",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages},
			role:    RoleSEO, present: []string{externalTitle, schemaTitle, hreflangTitle, sitemapTitle},
		},
		{
			name:    "whole-site crawl lists the link and host checks",
			results: ResultsPayload{Audit: completeCrawl(true), Pages: withPages},
			role:    RoleSEO, present: []string{brokenLinkTitle, orphanTitle}, absent: []string{hostTitle},
		},
		{
			name:    "crawl stopped by the page limit cannot clear orphan pages",
			results: ResultsPayload{Audit: completeCrawl(false), Pages: withPages},
			role:    RoleSEO, present: []string{brokenLinkTitle}, absent: []string{orphanTitle, hostTitle},
		},
		{
			name:    "audit saved before the link and host checks existed",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages},
			role:    RoleSEO, absent: []string{brokenLinkTitle, orphanTitle, hostTitle},
		},
		{
			name:     "audit still running",
			results:  ResultsPayload{Audit: ResultAudit{Status: "running", PagesCrawled: 5}, Pages: withPages},
			role:     RoleDeveloper,
			wantNone: true,
		},
		{
			name:     "failed audit",
			results:  ResultsPayload{Audit: ResultAudit{Status: "failed", PagesCrawled: 5}},
			role:     RoleContent,
			wantNone: true,
		},
		{
			name:     "no pages crawled",
			results:  ResultsPayload{Audit: completedAudit(0)},
			role:     RoleSEO,
			wantNone: true,
		},
		{
			name: "external checks still queued",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages, Issues: []IssueRecord{
				{IssueType: string(IssueExternalChecksPending), PageURL: "https://example.com/"}}},
			role: RoleSEO, absent: []string{externalTitle},
		},
		{
			name: "external checks incomplete hide image size pass",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages, Issues: []IssueRecord{
				{IssueType: string(IssueExternalChecksIncomplete), PageURL: "https://example.com/"}}},
			role: RoleDeveloper, absent: []string{largeImageTitle},
		},
		{
			name:    "pages scanned before the AI signals existed",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages, ChecksNeedRescan: true},
			role:    RoleSEO, absent: []string{schemaTitle}, present: []string{externalTitle},
		},
		{
			name:    "site has no hreflang and no sitemap pages",
			results: ResultsPayload{Audit: completedAudit(5), Pages: []PageRecord{{URL: "https://example.com/", ImagesTotal: 1}}},
			role:    RoleSEO, absent: []string{hreflangTitle, sitemapTitle},
		},
		{
			name:    "no images on any page",
			results: ResultsPayload{Audit: completedAudit(5), Pages: []PageRecord{{URL: "https://example.com/"}}},
			role:    RoleContent, absent: []string{altTitle}, present: []string{h1Title},
		},
		{
			name: "app shell pages skipped their content checks",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages, Issues: []IssueRecord{
				{IssueType: string(IssueJavaScriptRenderingSuspected), PageURL: "https://example.com/app"}}},
			role: RoleDeveloper, absent: []string{viewportTitle},
		},
		{
			name: "app shell pages also hide content passes",
			results: ResultsPayload{Audit: completedAudit(5), Pages: withPages, Issues: []IssueRecord{
				{IssueType: string(IssueJavaScriptRenderingSuspected), PageURL: "https://example.com/app"}}},
			role: RoleContent, absent: []string{h1Title, altTitle},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			report := BuildRoleReport(test.results, test.role)
			if test.wantNone && len(report.Passed) != 0 {
				t.Fatalf("passed = %v, want none", report.Passed)
			}
			for _, title := range test.present {
				if !slices.Contains(report.Passed, title) {
					t.Errorf("%q missing from passed %v", title, report.Passed)
				}
			}
			for _, title := range test.absent {
				if slices.Contains(report.Passed, title) {
					t.Errorf("%q wrongly claimed as passed", title)
				}
			}
		})
	}
}

func TestPassedExcludesChecksThatFoundIssues(t *testing.T) {
	results := ResultsPayload{Audit: completedAudit(5), Issues: []IssueRecord{
		{IssueType: string(IssueMissingH1), PageURL: "https://example.com/a"},
	}}
	report := BuildRoleReport(results, RoleContent)
	if slices.Contains(report.Passed, issueRegistry[IssueMissingH1].Title) {
		t.Error("missing-h1 found an issue but is listed as passed")
	}
	if !slices.Contains(report.Passed, issueRegistry[IssueMissingTitle].Title) {
		t.Errorf("missing-title found nothing but is not passed: %v", report.Passed)
	}
}

func TestSnippetsAreDeveloperOnlyAndMapToDeveloperIssues(t *testing.T) {
	for it, snippet := range issueSnippets {
		if strings.TrimSpace(snippet) == "" {
			t.Errorf("%s has an empty snippet", it)
		}
		if !hasRole(it, RoleDeveloper) {
			t.Errorf("%s has a snippet but is not a developer issue", it)
		}
	}
	results := ResultsPayload{Audit: completedAudit(5), Issues: []IssueRecord{
		{IssueType: string(IssueMissingHSTS), PageURL: "https://example.com/"},
		{IssueType: string(IssueServerError), PageURL: "https://example.com/err"},
		{IssueType: string(IssueMissingTitle), PageURL: "https://example.com/t"},
	}}
	dev := BuildRoleReport(results, RoleDeveloper)
	snippets := map[string]string{}
	for _, issue := range dev.Issues {
		snippets[issue.Type] = issue.Snippet
	}
	if !strings.Contains(snippets["missing-hsts"], "Strict-Transport-Security: max-age=") {
		t.Errorf("hsts snippet = %q", snippets["missing-hsts"])
	}
	if snippets["server-error"] != "" {
		t.Errorf("server-error has no honest generic snippet, got %q", snippets["server-error"])
	}
	for _, role := range []Role{RoleSEO, RoleContent} {
		for _, issue := range BuildRoleReport(results, role).Issues {
			if issue.Snippet != "" {
				t.Errorf("%s report carries a snippet for %s", role, issue.Type)
			}
		}
	}
}

func TestEveryReportedIssueHasExplanationAndFix(t *testing.T) {
	for it, roles := range roleMap {
		if len(roles) == 0 {
			continue
		}
		if issueExplanations[it] == "" {
			t.Errorf("%s has no explanation", it)
		}
		if issueRemediation[it] == "" {
			t.Errorf("%s has no how-to-fix", it)
		}
	}
}

func TestEvidenceFromDetails(t *testing.T) {
	issues := []IssueRecord{
		{IssueType: string(IssueSlowResponse), PageURL: "https://example.com/slow", Details: map[string]any{"responseTimeMs": 3200}},
		{IssueType: string(IssueSlowResponse), PageURL: "https://example.com/none"},
	}
	for i := range 8 {
		issues = append(issues, IssueRecord{IssueType: string(IssueSlowResponse), PageURL: "https://example.com/p", Details: map[string]any{"n": i}})
	}
	report := BuildRoleReport(ResultsPayload{Audit: completedAudit(5), Issues: issues}, RoleDeveloper)
	if len(report.Issues) != 1 {
		t.Fatalf("issues = %d", len(report.Issues))
	}
	evidence := report.Issues[0].Evidence
	if len(evidence) != maxReportEvidence || evidence[0].PageURL != "https://example.com/slow" || evidence[0].Details["responseTimeMs"] != 3200 {
		t.Errorf("evidence = %v", evidence)
	}
}

func TestEvidenceDropsRepeatedPageURL(t *testing.T) {
	evidence := evidenceFor([]IssueRecord{{
		IssueType: string(IssueLargestContentfulPaint), PageURL: "https://example.com/blog",
		Details: map[string]any{"device": "mobile", "lcpMs": 4111.2, "pageUrl": "https://example.com/blog"},
	}})
	if len(evidence) != 1 || evidence[0].PageURL != "https://example.com/blog" {
		t.Fatalf("evidence = %v", evidence)
	}
	if _, repeated := evidence[0].Details["pageUrl"]; repeated || evidence[0].Details["device"] != "mobile" {
		t.Errorf("details = %v, want device and lcpMs only", evidence[0].Details)
	}
}
