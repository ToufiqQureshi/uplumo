package audit

import (
	"slices"
	"strings"
)

// RoleReportAudit contains audit metadata for the report.
type RoleReportAudit struct {
	ID           string  `json:"id"`
	StartURL     string  `json:"startUrl"`
	StartedAt    string  `json:"startedAt"`
	CompletedAt  *string `json:"completedAt"`
	PagesCrawled int     `json:"pagesCrawled"`
	Status       string  `json:"status"`
}

// RoleReportSummary contains issue counts by severity.
type RoleReportSummary struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
}

// maxReportURLs caps the affected URLs listed per issue type.
const maxReportURLs = 50

// maxReportEvidence caps the evidence lines listed per issue type.
const maxReportEvidence = 5

// RoleReportIssue represents one issue type with affected URLs and evidence.
type RoleReportIssue struct {
	Type             string               `json:"type"`
	Title            string               `json:"title"`
	Severity         string               `json:"severity"`
	Explanation      string               `json:"explanation"`
	HowToFix         string               `json:"howToFix"`
	Snippet          string               `json:"snippet,omitempty"`
	Evidence         []RoleReportEvidence `json:"evidence"`
	AffectedURLs     []string             `json:"affectedUrls"`     // at most maxReportURLs
	AffectedURLCount int                  `json:"affectedUrlCount"` // total count
}

// RoleReport is an audit report filtered and formatted for one role.
type RoleReport struct {
	Role    Role              `json:"role"`
	Audit   RoleReportAudit   `json:"audit"`
	Summary RoleReportSummary `json:"summary"`
	Issues  []RoleReportIssue `json:"issues"`
	Passed  []string          `json:"passed"` // titles of checks that ran and found nothing
}

var severityRank = map[IssueSeverity]int{SeverityCritical: 0, SeverityWarning: 1, SeverityInfo: 2}

// BuildRoleReport creates a role-specific report from full audit results.
func BuildRoleReport(results ResultsPayload, role Role) RoleReport {
	audit := RoleReportAudit{
		ID: results.Audit.ID, StartURL: results.Audit.StartURL, StartedAt: results.Audit.StartedAt,
		CompletedAt: results.Audit.CompletedAt, PagesCrawled: results.Audit.PagesCrawled, Status: results.Audit.Status,
	}

	byType := map[IssueType][]IssueRecord{}
	for _, issue := range results.Issues {
		if it := IssueType(issue.IssueType); hasRole(it, role) {
			byType[it] = append(byType[it], issue)
		}
	}
	types := make([]IssueType, 0, len(byType))
	for it := range byType {
		types = append(types, it)
	}
	slices.SortFunc(types, func(a, b IssueType) int {
		if c := severityRank[severityOf(a)] - severityRank[severityOf(b)]; c != 0 {
			return c
		}
		if c := len(byType[b]) - len(byType[a]); c != 0 {
			return c
		}
		return strings.Compare(string(a), string(b))
	})

	summary := RoleReportSummary{}
	reportIssues := make([]RoleReportIssue, 0, len(types))
	for _, it := range types {
		issues := byType[it]
		severity := severityOf(it)
		summary.Total += len(issues)
		switch severity {
		case SeverityCritical:
			summary.Critical += len(issues)
		case SeverityWarning:
			summary.Warning += len(issues)
		case SeverityInfo:
			summary.Info += len(issues)
		}
		urls, total := affectedURLs(issues)
		item := RoleReportIssue{
			Type: string(it), Title: issueRegistry[it].Title, Severity: string(severity),
			Explanation: issueExplanations[it], HowToFix: issueRemediation[it],
			Evidence: evidenceFor(issues), AffectedURLs: urls, AffectedURLCount: total,
		}
		if role == RoleDeveloper {
			item.Snippet = issueSnippets[it]
		}
		reportIssues = append(reportIssues, item)
	}

	return RoleReport{Role: role, Audit: audit, Summary: summary, Issues: reportIssues, Passed: passedChecks(results, role, byType)}
}

// affectedURLs returns the sorted unique page URLs (capped) and the true count.
func affectedURLs(issues []IssueRecord) ([]string, int) {
	seen := map[string]bool{}
	for _, issue := range issues {
		if issue.PageURL != "" {
			seen[issue.PageURL] = true
		}
	}
	urls := make([]string, 0, len(seen))
	for url := range seen {
		urls = append(urls, url)
	}
	slices.Sort(urls)
	total := len(urls)
	if len(urls) > maxReportURLs {
		urls = urls[:maxReportURLs]
	}
	return urls, total
}

// RoleReportEvidence is one page's stored details; the page formats them the
// same way the issues screen does.
type RoleReportEvidence struct {
	PageURL string         `json:"pageUrl"`
	Details map[string]any `json:"details"`
}

// evidenceFor returns the first few issues that carry details. The page URL
// is the line's own field, so a copy inside the details is dropped.
func evidenceFor(issues []IssueRecord) []RoleReportEvidence {
	evidence := []RoleReportEvidence{}
	for _, issue := range issues {
		if len(evidence) == maxReportEvidence {
			break
		}
		details := map[string]any{}
		for key, value := range issue.Details {
			if value != nil && key != "pageUrl" {
				details[key] = value
			}
		}
		if len(details) == 0 {
			continue
		}
		evidence = append(evidence, RoleReportEvidence{PageURL: issue.PageURL, Details: details})
	}
	return evidence
}

// passedChecks lists the role's checks that ran in this audit and found
// nothing. A check that did not run, or could not apply, is never listed:
// claiming it passed would be false comfort.
func passedChecks(results ResultsPayload, role Role, found map[IssueType][]IssueRecord) []string {
	passed := []string{}
	if results.Audit.Status != "completed" || results.Audit.PagesCrawled == 0 {
		return passed
	}
	cov := newCoverage(results)
	seen := map[string]bool{}
	for it, roles := range roleMap {
		if !slices.Contains(roles, role) || len(found[it]) > 0 || !cov.ran(it) {
			continue
		}
		if title := issueRegistry[it].Title; !seen[title] {
			seen[title] = true
			passed = append(passed, title)
		}
	}
	slices.Sort(passed)
	return passed
}

// coverage says which checks this audit actually evaluated.
type coverage struct {
	externalDone bool // external link and image checks finished completely
	signalsFresh bool // pages carry the current citation signals
	jsShellPages bool // some pages were unrendered app shells whose content checks were skipped
	anyHreflang  bool
	anySitemap   bool
	anyImages    bool
	// graphChecks: the audit ran the whole-site checks (error pages with the
	// pages linking to them, the www and HTTPS redirects, canonical tags).
	// Audits saved before them carry no crawlComplete.
	graphChecks bool
	// crawlComplete: the crawl reached every page it found, so "no page links
	// here" can be true.
	crawlComplete bool
}

func newCoverage(results ResultsPayload) coverage {
	c := coverage{externalDone: true, signalsFresh: !results.ChecksNeedRescan, graphChecks: results.Audit.CrawlComplete != nil}
	c.crawlComplete = c.graphChecks && *results.Audit.CrawlComplete
	for _, issue := range results.Issues {
		switch IssueType(issue.IssueType) {
		case IssueExternalChecksPending, IssueExternalChecksIncomplete:
			c.externalDone = false
		case IssueJavaScriptRenderingSuspected:
			c.jsShellPages = true
		}
	}
	for _, page := range results.Pages {
		c.anyHreflang = c.anyHreflang || len(page.HreflangTags) > 0
		c.anySitemap = c.anySitemap || page.InSitemap
		c.anyImages = c.anyImages || page.ImagesTotal > 0
	}
	return c
}

// Check groups whose "passed" depends on how the audit ran or what the site has.
var (
	externalChecks = []IssueType{IssueBrokenExternalLink, IssueLargeImage}
	signalChecks   = []IssueType{IssueMissingBusinessSchema, IssueNoQuestionAnswers, IssueSeveralPhoneNumbers}
	hreflangChecks = []IssueType{IssueHreflangNoSelf, IssueHreflangNoDefault, IssueHreflangNotReciprocal, IssueHreflangBadTarget}
	sitemapChecks  = []IssueType{IssueSitemapNoindex, IssueSitemapBlocked, IssueSitemapNoncanonical}
	graphChecks    = []IssueType{IssueBrokenInternalLink, IssueMissingCanonical, IssueLinksToOtherHost, IssueInternalLinkRedirect}
	// shellSkipped are the checks the crawler skips on pages that look like an
	// unrendered app shell.
	shellSkipped = []IssueType{
		IssueInvalidHTMLLanguage, IssueMissingViewport, IssueMultipleTitles, IssueMultipleDescriptions,
		IssueMultipleCanonicals, IssueImagesMissingSize, IssueInsecureForm, IssueHTTPLinks, IssueInternalNofollow,
		IssueMissingTitle, IssueMissingMetaDescription, IssueMissingH1, IssueMultipleH1, IssueThinContent,
		IssueHeadingOrderSkip, IssueTitleTooLong, IssueTitleTooShort,
		IssueMetaDescriptionTooLong, IssueMetaDescriptionTooShort, IssueDuplicateTitle,
		IssueDuplicateMetaDescription, IssueDuplicateContent, IssueNoOutgoingLinks, IssueOrphanPage,
	}
)

func (c coverage) ran(it IssueType) bool {
	switch {
	case it == IssueOrphanPage:
		return c.crawlComplete && c.anySitemap && !c.jsShellPages
	case it == IssueHostNotRedirected, it == IssueHTTPNotRedirected:
		// A skipped or failed probe reports nothing, which is not a pass.
		return false
	case slices.Contains(graphChecks, it):
		return c.graphChecks
	case slices.Contains(externalChecks, it):
		return c.externalDone
	case slices.Contains(signalChecks, it):
		return c.signalsFresh
	case slices.Contains(hreflangChecks, it):
		return c.anyHreflang
	case slices.Contains(sitemapChecks, it):
		return c.anySitemap
	case it == IssueImagesMissingAlt:
		return c.anyImages && !c.jsShellPages
	case slices.Contains(shellSkipped, it):
		return !c.jsShellPages
	}
	return true
}

// withoutIgnored drops the (issue type, page) pairs the project ignored.
func withoutIgnored(issues []IssueRecord, ignored []IgnoredIssue) []IssueRecord {
	if len(ignored) == 0 {
		return issues
	}
	skip := make(map[IgnoredIssue]struct{}, len(ignored))
	for _, item := range ignored {
		skip[item] = struct{}{}
	}
	return slices.DeleteFunc(slices.Clone(issues), func(issue IssueRecord) bool {
		_, found := skip[IgnoredIssue{IssueType: IssueType(issue.IssueType), PageURL: issue.PageURL}]
		return found
	})
}
