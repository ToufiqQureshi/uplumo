package audit

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// okPage returns a healthy HTML page that produces no issues.
func okPage() CrawledPageResult {
	return CrawledPageResult{
		ID: "p1", URL: "https://example.com/page", StatusCode: 200, FetchClass: FetchOK,
		Title: "A perfectly reasonable title", MetaDescription: strings.Repeat("d", 100),
		WordCount: 500, IsIndexable: true, IsHTML: true, ResponseTimeMs: 100,
		Links:   []PageLink{{TargetURL: "https://example.com/a", IsInternal: true}},
		H1Count: 1, HeadingOrder: []int{1, 2},
		OgTitle: "A perfectly reasonable title", OgDescription: "A share description", OgImage: "https://example.com/share.png",
	}
}

func TestRunPageReportersShareTagsAndStructuredData(t *testing.T) {
	for _, tc := range []struct {
		name    string
		edit    func(*CrawledPageResult)
		want    IssueType
		details map[string]any
	}{
		{"no share tags", func(p *CrawledPageResult) { p.OgTitle, p.OgDescription, p.OgImage = "", " ", "" }, IssueMissingOpenGraph, map[string]any{"missing": []string{"og:title", "og:description", "og:image"}}},
		{"no share image", func(p *CrawledPageResult) { p.OgImage = "" }, IssueMissingOpenGraph, map[string]any{"missing": []string{"og:image"}}},
		{"broken JSON-LD", func(p *CrawledPageResult) { p.AI.LDJSONBlocks, p.AI.LDJSONBroken = 2, 1 }, IssueInvalidStructuredData, map[string]any{"brokenBlocks": 1, "blocks": 2}},
		{"noindex page is not checked", func(p *CrawledPageResult) { p.OgImage = ""; p.IsIndexable = false; p.RobotsMeta = "noindex" }, "", nil},
		{"app shell is not checked", func(p *CrawledPageResult) { p.OgImage = ""; p.JavaScriptShell = true }, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := okPage()
			tc.edit(&page)
			issues := runPageReporters(page)
			var got *DetectedIssue
			for i := range issues {
				if issues[i].IssueType == IssueMissingOpenGraph || issues[i].IssueType == IssueInvalidStructuredData {
					got = &issues[i]
				}
			}
			if tc.want == "" {
				if got != nil {
					t.Fatalf("unexpected %+v", *got)
				}
				return
			}
			if got == nil || got.IssueType != tc.want || fmt.Sprint(got.Details) != fmt.Sprint(tc.details) {
				t.Fatalf("issues = %+v, want %s %v", issues, tc.want, tc.details)
			}
		})
	}
}

// issueTypes returns the set of issue types in a result.
func issueTypes(issues []DetectedIssue) map[IssueType]bool {
	set := map[IssueType]bool{}
	for _, issue := range issues {
		set[issue.IssueType] = true
	}
	return set
}

func TestRunPageReportersHealthyPage(t *testing.T) {
	if issues := runPageReporters(okPage()); len(issues) != 0 {
		t.Fatalf("healthy page produced %v", issues)
	}
}

func TestRunPageReportersFetchClassesShortCircuit(t *testing.T) {
	blocked := okPage()
	blocked.FetchClass = FetchBlocked
	blocked.StatusCode = 403
	issues := runPageReporters(blocked)
	if len(issues) != 1 || issues[0].IssueType != IssueBlockedPage {
		t.Fatalf("blocked issues = %v", issues)
	}

	limited := okPage()
	limited.FetchClass = FetchRateLimited
	limited.StatusCode = 429
	issues = runPageReporters(limited)
	if len(issues) != 1 || issues[0].IssueType != IssueRateLimitedPage {
		t.Fatalf("rate limited issues = %v", issues)
	}

	failed := okPage()
	failed.FetchClass = FetchError
	if issues := runPageReporters(failed); len(issues) != 0 {
		t.Fatalf("transport error produced %v", issues)
	}
}

func TestRunPageReportersStatusCodes(t *testing.T) {
	// Error pages are reported after the crawl, with the pages that link to
	// them (TestSiteGraphErrorPages), never twice.
	for _, status := range []int{404, 503} {
		page := okPage()
		page.StatusCode = status
		if issues := runPageReporters(page); len(issues) != 0 {
			t.Fatalf("status %d issues = %v", status, issues)
		}
	}

	redirect := okPage()
	redirect.StatusCode = 301
	if issues := runPageReporters(redirect); len(issues) != 0 {
		t.Fatalf("redirect produced %v", issues)
	}
}

func TestRunPageReportersContentChecks(t *testing.T) {
	page := okPage()
	page.Title = ""
	page.MetaDescription = ""
	page.H1Count = 2
	page.HeadingOrder = []int{1, 1, 4}
	page.WordCount = 10
	page.ImagesMissingAlt = 2
	page.ImagesTotal = 3
	page.ResponseTimeMs = 4000
	page.Links = nil
	page.CanonicalURL = "https://example.com/other"
	page.HeaderCanonicalURL = "https://example.com/header"
	depth := 7
	page.CrawlDepth = &depth

	set := issueTypes(runPageReporters(page))
	for _, want := range []IssueType{
		IssueMissingTitle, IssueMissingMetaDescription, IssueMultipleH1, IssueHeadingOrderSkip,
		IssueThinContent, IssueImagesMissingAlt, IssueSlowResponse,
		IssueNoOutgoingLinks, IssueCanonicalConflict, IssueCanonicalizedPage, IssueDeepPage,
	} {
		if !set[want] {
			t.Errorf("missing issue %s", want)
		}
	}
}

func TestRunPageReportersNoindex(t *testing.T) {
	page := okPage()
	page.IsIndexable = false
	page.RobotsMeta = "noindex"
	set := issueTypes(runPageReporters(page))
	if !set[IssueNoindexPage] {
		t.Fatalf("expected noindex-page, got %v", set)
	}
	// A noindex page is not flagged for thin content or dead ends.
	page.WordCount = 10
	page.Links = nil
	set = issueTypes(runPageReporters(page))
	if set[IssueThinContent] || set[IssueNoOutgoingLinks] {
		t.Fatalf("noindex page should skip indexable-only checks: %v", set)
	}
}

func TestRunPageReportersJavaScriptShellSkipsContentChecks(t *testing.T) {
	page := okPage()
	page.JavaScriptShell = true
	page.WordCount = 3
	set := issueTypes(runPageReporters(page))
	if !set[IssueJavaScriptRenderingSuspected] {
		t.Fatalf("expected javascript-rendering-suspected, got %v", set)
	}
	if set[IssueThinContent] || set[IssueMissingH1] {
		t.Fatalf("content checks must be skipped for a shell: %v", set)
	}
}

func TestRunPageReportersJavaScriptShellNoindexSkipsJSIssue(t *testing.T) {
	page := okPage()
	page.JavaScriptShell = true
	page.IsIndexable = false // noindex page
	page.RobotsMeta = "noindex"
	page.WordCount = 3
	set := issueTypes(runPageReporters(page))
	// Should report IssueNoindexPage but NOT IssueJavaScriptRenderingSuspected
	if !set[IssueNoindexPage] {
		t.Fatalf("expected noindex-page issue, got %v", set)
	}
	if set[IssueJavaScriptRenderingSuspected] {
		t.Fatalf("noindex JS shell should not report javascript-rendering-suspected: %v", set)
	}
}

func TestRunPageReportersNoindexSkipsSearchSnippetChecks(t *testing.T) {
	page := okPage()
	page.IsIndexable = false
	page.RobotsMeta = "noindex"
	page.Title = "Sign in"
	page.MetaDescription = "x"
	page.H1Count = 0
	set := issueTypes(runPageReporters(page))
	if !set[IssueNoindexPage] {
		t.Fatalf("expected noindex-page issue, got %v", set)
	}
	for _, it := range []IssueType{IssueTitleTooShort, IssueMetaDescriptionTooShort, IssueMissingH1} {
		if set[it] {
			t.Errorf("noindex page reported %s: %v", it, set)
		}
	}
}

func TestRunPageReportersNonHTMLSkipsContentChecks(t *testing.T) {
	page := okPage()
	page.IsHTML = false
	page.Title = ""
	set := issueTypes(runPageReporters(page))
	if set[IssueMissingTitle] {
		t.Fatalf("a non-HTML page must not report content issues: %v", set)
	}
}

func TestRunPageReportersTitleLengths(t *testing.T) {
	long := okPage()
	long.Title = strings.Repeat("t", 70)
	if set := issueTypes(runPageReporters(long)); !set[IssueTitleTooLong] {
		t.Fatal("expected title-too-long")
	}
	short := okPage()
	short.Title = "tiny"
	if set := issueTypes(runPageReporters(short)); !set[IssueTitleTooShort] {
		t.Fatal("expected title-too-short")
	}
}

func TestRunPageReportersCountsCharactersNotBytes(t *testing.T) {
	// 40 Hindi characters are 120 bytes: a fine title, not a long one.
	hindi := okPage()
	hindi.Title = strings.Repeat("चा", 20)
	hindi.MetaDescription = strings.Repeat("मसाला ", 25)
	set := issueTypes(runPageReporters(hindi))
	if set[IssueTitleTooLong] || set[IssueMetaDescriptionTooLong] {
		t.Fatalf("non-Latin text measured in bytes: %v", set)
	}
	// Three emoji are 12 bytes: still too short.
	short := okPage()
	short.Title = "🙂🙂🙂"
	if set := issueTypes(runPageReporters(short)); !set[IssueTitleTooShort] {
		t.Fatal("expected title-too-short for 3 characters")
	}
}

func TestHasHeadingLevelSkip(t *testing.T) {
	if from, to, ok := headingLevelSkip([]int{1, 3}); !ok || from != 1 || to != 3 {
		t.Fatal("expected a skip")
	}
	if _, _, ok := headingLevelSkip([]int{1, 2, 3}); ok {
		t.Fatal("no skip expected")
	}
	if _, _, ok := headingLevelSkip(nil); ok {
		t.Fatal("empty order has no skip")
	}
}

func TestFindDuplicates(t *testing.T) {
	status := 200
	title := "Shared Title"
	pages := []SlimPage{
		{ID: "a", URL: "https://example.com/a", StatusCode: &status, FetchClass: FetchOK, Title: title, IsIndexable: true, WordCount: 10, ContentHash: "hash"},
		{ID: "b", URL: "https://example.com/b", StatusCode: &status, FetchClass: FetchOK, Title: title, IsIndexable: true, WordCount: 10, ContentHash: "hash"},
		{ID: "c", URL: "https://example.com/c", StatusCode: &status, FetchClass: FetchOK, Title: "Unique", IsIndexable: true, WordCount: 10, ContentHash: "other"},
	}
	issues := FindDuplicates(pages)
	counts := map[IssueType]int{}
	for _, issue := range issues {
		counts[issue.IssueType]++
	}
	// One group is one thing to fix: one issue on its first URL naming the rest.
	if counts[IssueDuplicateTitle] != 1 || counts[IssueDuplicateContent] != 1 {
		t.Fatalf("duplicate counts = %v, want one title group and one content group", counts)
	}
	for _, issue := range issues {
		others, _ := issue.Details["otherUrls"].([]string)
		if issue.PageURL != "https://example.com/a" || issue.Details["groupSize"] != 2 || !slices.Equal(others, []string{"https://example.com/b"}) {
			t.Fatalf("issue = %+v", issue)
		}
		if issue.IssueType == IssueDuplicateTitle && issue.Details["shared"] != title {
			t.Fatalf("title group shows %v, want the shared title", issue.Details["shared"])
		}
	}
}

func TestFindDuplicatesExcludesNoindexAndCanonicalized(t *testing.T) {
	status := 200
	title := "Shared"
	pages := []SlimPage{
		{ID: "a", URL: "https://example.com/a", StatusCode: &status, FetchClass: FetchOK, Title: title, IsIndexable: true},
		{ID: "b", URL: "https://example.com/b", StatusCode: &status, FetchClass: FetchOK, Title: title, IsIndexable: false},
		{ID: "c", URL: "https://example.com/c", StatusCode: &status, FetchClass: FetchOK, Title: title, IsIndexable: true, CanonicalURL: "https://example.com/other"},
	}
	if issues := FindDuplicates(pages); len(issues) != 0 {
		t.Fatalf("expected no duplicates, got %v", issues)
	}
}

func TestFindRedirectChainsAndLoops(t *testing.T) {
	status := func(code int) *int { return &code }
	pages := []SlimPage{
		{ID: "a", URL: "https://example.com/a", StatusCode: status(301), FetchClass: FetchOK, RedirectURL: "https://example.com/b"},
		{ID: "b", URL: "https://example.com/b", StatusCode: status(302), FetchClass: FetchOK, RedirectURL: "https://example.com/c"},
		{ID: "c", URL: "https://example.com/c", StatusCode: status(200), FetchClass: FetchOK},
		{ID: "x", URL: "https://example.com/x", StatusCode: status(301), FetchClass: FetchOK, RedirectURL: "https://example.com/y"},
		{ID: "y", URL: "https://example.com/y", StatusCode: status(301), FetchClass: FetchOK, RedirectURL: "https://example.com/x"},
	}
	set := map[IssueType]int{}
	for _, issue := range FindRedirectChainsAndLoops(pages) {
		set[issue.IssueType]++
	}
	if set[IssueRedirectChain] != 1 {
		t.Errorf("chain count = %d, want 1", set[IssueRedirectChain])
	}
	if set[IssueRedirectLoop] != 1 {
		t.Errorf("loop count = %d, want 1", set[IssueRedirectLoop])
	}
}

func TestFindRedirectSelfLoop(t *testing.T) {
	status := 301
	pages := []SlimPage{{ID: "a", URL: "https://example.com/a", StatusCode: &status, FetchClass: FetchOK, RedirectURL: "https://example.com/a"}}
	issues := FindRedirectChainsAndLoops(pages)
	if len(issues) != 1 || issues[0].IssueType != IssueRedirectLoop {
		t.Fatalf("issues = %v", issues)
	}
}

func TestIssueSeverityDefaultsToWarning(t *testing.T) {
	if severityOf("unknown-type") != SeverityWarning {
		t.Fatal("unknown issue types should default to warning")
	}
	if severityOf(IssueMissingTitle) != SeverityCritical {
		t.Fatal("missing-title should be critical")
	}
	if _, ok := DescribeIssueType(string(IssueDeepPage)); !ok {
		t.Fatal("deep-page descriptor missing")
	}
}

// A Hindi title of 40 characters is over 100 bytes; it is not too long.
func TestTitleLengthCountsCharactersNotBytes(t *testing.T) {
	page := okPage()
	page.Title = strings.Repeat("होटल ", 8) // 40 characters, 120+ bytes
	if set := issueTypes(runPageReporters(page)); set[IssueTitleTooLong] {
		t.Fatal("a 40-character Hindi title was reported as too long")
	}
	page.Title = strings.Repeat("ह", 61)
	issues := runPageReporters(page)
	for _, issue := range issues {
		if issue.IssueType == IssueTitleTooLong {
			if issue.Details["length"] != 61 || issue.Details["title"] != page.Title {
				t.Fatalf("details = %v, want length 61 and the title", issue.Details)
			}
			return
		}
	}
	t.Fatal("a 61-character title was not reported")
}

// The writer needs to know which heading jumps and which images lack alt text.
func TestPageIssuesNameWhatToFix(t *testing.T) {
	page := okPage()
	page.HeadingOrder = []int{1, 2, 4}
	page.Images = []ImageRef{{Src: "/hero.jpg"}, {Src: "/logo.svg", AltPresent: true}, {Src: "/pixel.gif", Width: "1", Height: "1"}, {Src: "/deco.png", Role: "presentation"}}
	page.ImagesMissingAlt, page.ImagesTotal = 1, 4
	found := map[IssueType]map[string]any{}
	for _, issue := range runPageReporters(page) {
		found[issue.IssueType] = issue.Details
	}
	if found[IssueHeadingOrderSkip]["jump"] != "H2 → H4" {
		t.Fatalf("heading skip details = %v", found[IssueHeadingOrderSkip])
	}
	if images, _ := found[IssueImagesMissingAlt]["images"].([]string); !slices.Equal(images, []string{"/hero.jpg"}) {
		t.Fatalf("missing alt images = %v, want only /hero.jpg", found[IssueImagesMissingAlt]["images"])
	}
}
