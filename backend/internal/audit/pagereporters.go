package audit

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// DetectedIssue is one issue found on a page. Cross-page checks (duplicates,
// redirect chains) also produce these.
type DetectedIssue struct {
	IssueType IssueType `json:"issueType"`
	// PageID is nil for issues that are not tied to a page.
	PageID  *string        `json:"pageId"`
	PageURL string         `json:"pageUrl"`
	Details map[string]any `json:"details,omitempty"`
	// DedupeKey distinguishes multiple issues of the same type on the same page
	// (e.g. one broken-internal-link issue per target). It is part of the
	// deterministic row id, so step retries do not duplicate issues.
	DedupeKey string `json:"dedupeKey,omitempty"`
}

// The ranges a page's title and meta description should fall in, counted
// in characters (not bytes, so Hindi or Japanese text is measured fairly).
// Fix-it uses the same ranges.
const (
	TitleMaxChars           = 60
	TitleMinChars           = 10
	MetaDescriptionMaxChars = 160
	MetaDescriptionMinChars = 70
)

const (
	thinContentWords     = 150
	slowResponseReportMs = 1500
	deepPageDepth        = 5
)

// runPageReporters runs the pure per-page checks over one crawled page and
// returns the issues found. Mirrors runPageReporters.
func runPageReporters(page CrawledPageResult) []DetectedIssue {
	issues := make([]DetectedIssue, 0, 6)
	report := func(issueType IssueType, details map[string]any) {
		pageID := page.ID
		issues = append(issues, DetectedIssue{IssueType: issueType, PageID: &pageID, PageURL: page.URL, Details: details})
	}

	switch page.FetchClass {
	case FetchBlocked:
		report(IssueBlockedPage, map[string]any{"statusCode": page.StatusCode})
		return issues
	case FetchRateLimited:
		report(IssueRateLimitedPage, map[string]any{"statusCode": page.StatusCode})
		return issues
	case FetchError:
		return issues
	}

	// Error pages are reported once the crawl knows which pages link to them
	// (siteGraph.errorIssue), because the fix is usually on those pages.
	if page.StatusCode >= 400 {
		return issues
	}
	// Redirects are normal on their own; chains and loops are flagged in the
	// cross-page checks.
	if page.StatusCode >= 300 {
		return issues
	}

	if page.ResponseTimeMs > slowResponseReportMs {
		report(IssueSlowResponse, map[string]any{"responseTimeMs": page.ResponseTimeMs})
	}

	// Content checks only make sense for analyzed HTML documents (a PDF has no
	// title tag to miss).
	if !page.IsHTML {
		return issues
	}

	if !page.IsIndexable {
		report(IssueNoindexPage, map[string]any{"robotsMeta": nullable(page.RobotsMeta), "xRobotsTag": nullable(page.XRobotsTag)})
		if page.InSitemap {
			report(IssueSitemapNoindex, nil)
		}
	}
	if page.CanonicalURL != "" && page.HeaderCanonicalURL != "" && normalizedCanonical(page.CanonicalURL, page.URL) != normalizedCanonical(page.HeaderCanonicalURL, page.URL) {
		report(IssueCanonicalConflict, map[string]any{"htmlCanonical": page.CanonicalURL, "headerCanonical": page.HeaderCanonicalURL})
	}
	effectiveCanonical := page.CanonicalURL
	if effectiveCanonical == "" {
		effectiveCanonical = page.HeaderCanonicalURL
	}
	canonical := normalizedCanonical(effectiveCanonical, page.URL)
	current := normalizedCanonical(page.URL, page.URL)
	if canonical != "" && canonical != current {
		report(IssueCanonicalizedPage, map[string]any{"canonicalUrl": effectiveCanonical})
		if page.InSitemap {
			report(IssueSitemapNoncanonical, map[string]any{"canonicalUrl": canonical})
		}
	}
	if canonicalIsRelative(page.CanonicalURL) {
		report(IssueRelativeCanonical, map[string]any{"canonicalUrl": page.CanonicalURL})
	}
	// HSTS is a server setting, so siteGraph reports it once for the site.

	if page.CrawlDepth != nil && *page.CrawlDepth >= deepPageDepth {
		report(IssueDeepPage, map[string]any{"crawlDepth": *page.CrawlDepth})
	}

	// The initial app shell cannot establish what the rendered page is missing,
	// so report the coverage gap instead of thin-content/missing-heading claims.
	// But skip this check for noindex pages (they're not meant for public indexing).
	if page.JavaScriptShell && page.IsIndexable {
		report(IssueJavaScriptRenderingSuspected, map[string]any{"wordCount": page.WordCount})
		return issues
	}

	if tech := page.Technical; tech.Measured {
		if !validHTMLLanguage(tech.HTMLLanguage) {
			report(IssueInvalidHTMLLanguage, map[string]any{"language": tech.HTMLLanguage})
		}
		if !tech.Viewport {
			report(IssueMissingViewport, nil)
		}
		if tech.Titles > 1 {
			report(IssueMultipleTitles, map[string]any{"count": tech.Titles})
		}
		if tech.Descriptions > 1 {
			report(IssueMultipleDescriptions, map[string]any{"count": tech.Descriptions})
		}
		if tech.Canonicals > 1 {
			report(IssueMultipleCanonicals, map[string]any{"count": tech.Canonicals})
		}
		if tech.ImagesWithoutSize > 0 {
			report(IssueImagesMissingSize, map[string]any{"count": tech.ImagesWithoutSize})
		}
		if len(tech.InsecureForms) > 0 {
			report(IssueInsecureForm, map[string]any{"targets": tech.InsecureForms})
		}
		if len(tech.Hreflangs) > 0 {
			self, fallback := false, false
			for _, target := range tech.Hreflangs {
				self = self || normalizedCanonical(target.URL, page.URL) == current
				fallback = fallback || target.Language == "x-default"
			}
			if !self {
				report(IssueHreflangNoSelf, nil)
			}
			if !fallback {
				report(IssueHreflangNoDefault, nil)
			}
		}
	}

	var insecureLinks, nofollow []string
	parsedPage, _ := url.Parse(page.URL)
	for _, link := range page.Links {
		if parsedPage != nil && parsedPage.Scheme == "https" && strings.HasPrefix(strings.ToLower(link.TargetURL), "http://") && len(insecureLinks) < 20 {
			insecureLinks = append(insecureLinks, link.TargetURL)
		}
		if link.IsInternal && link.IsNofollow && len(nofollow) < 20 {
			nofollow = append(nofollow, link.TargetURL)
		}
	}
	if len(insecureLinks) > 0 {
		report(IssueHTTPLinks, map[string]any{"targets": insecureLinks})
	}
	if len(nofollow) > 0 {
		report(IssueInternalNofollow, map[string]any{"targets": nofollow})
	}

	// Title, description and heading checks are about how the page shows in
	// search. A noindex page never shows there, so they would only be noise.
	if !page.IsIndexable {
		return issues
	}

	titleChars := utf8.RuneCountInString(page.Title)
	switch {
	case page.Title == "":
		report(IssueMissingTitle, nil)
	case titleChars > TitleMaxChars:
		report(IssueTitleTooLong, map[string]any{"length": titleChars, "title": page.Title})
	case titleChars < TitleMinChars:
		report(IssueTitleTooShort, map[string]any{"length": titleChars, "title": page.Title})
	}

	descriptionChars := utf8.RuneCountInString(page.MetaDescription)
	switch {
	case page.MetaDescription == "":
		report(IssueMissingMetaDescription, nil)
	case descriptionChars > MetaDescriptionMaxChars:
		report(IssueMetaDescriptionTooLong, map[string]any{"length": descriptionChars, "description": page.MetaDescription})
	case descriptionChars < MetaDescriptionMinChars:
		report(IssueMetaDescriptionTooShort, map[string]any{"length": descriptionChars, "description": page.MetaDescription})
	}

	if missing := missingOpenGraph(page); len(missing) > 0 {
		report(IssueMissingOpenGraph, map[string]any{"missing": missing})
	}
	if page.AI.LDJSONBroken > 0 {
		report(IssueInvalidStructuredData, map[string]any{"brokenBlocks": page.AI.LDJSONBroken, "blocks": page.AI.LDJSONBlocks})
	}

	switch {
	case page.H1Count == 0:
		report(IssueMissingH1, nil)
	case page.H1Count > 1:
		report(IssueMultipleH1, map[string]any{"h1Count": page.H1Count})
	}
	if from, to, ok := headingLevelSkip(page.HeadingOrder); ok {
		report(IssueHeadingOrderSkip, map[string]any{"jump": fmt.Sprintf("H%d → H%d", from, to)})
	}

	if page.IsIndexable && page.WordCount < thinContentWords {
		report(IssueThinContent, map[string]any{"wordCount": page.WordCount})
	}
	if page.ImagesMissingAlt > 0 {
		report(IssueImagesMissingAlt, map[string]any{"imagesMissingAlt": page.ImagesMissingAlt, "imagesTotal": page.ImagesTotal, "images": imagesWithoutAlt(page.Images)})
	}

	if page.IsIndexable && len(page.Links) == 0 {
		report(IssueNoOutgoingLinks, nil)
	}

	return issues
}

// headingLevelSkip returns the first place the heading order skips a level,
// such as an H2 followed by an H4.
func headingLevelSkip(headingOrder []int) (from, to int, ok bool) {
	for i := 1; i < len(headingOrder); i++ {
		if headingOrder[i] > headingOrder[i-1]+1 {
			return headingOrder[i-1], headingOrder[i], true
		}
	}
	return 0, 0, false
}

// imagesWithoutAlt lists the images counted as missing alt text (the same
// rules as applyAnalysis), so the writer knows which ones to describe.
func imagesWithoutAlt(images []ImageRef) []string {
	sources := []string{}
	for _, image := range images {
		role := strings.ToLower(image.Role)
		if image.AltPresent || role == "presentation" || role == "none" ||
			strings.EqualFold(image.AriaHidden, "true") || isTrackingPixel(image.Width, image.Height) || image.Src == "" {
			continue
		}
		if !slices.Contains(sources, image.Src) {
			sources = append(sources, image.Src)
		}
		if len(sources) == siteIssueSample {
			break
		}
	}
	return sources
}

// nullable returns nil for an empty string so the JSON details omit it, mirroring
// the TypeScript's nullable detail values.
func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

// missingOpenGraph lists the share-preview tags a page lacks.
func missingOpenGraph(page CrawledPageResult) []string {
	missing := []string{}
	if strings.TrimSpace(page.OgTitle) == "" {
		missing = append(missing, "og:title")
	}
	if strings.TrimSpace(page.OgDescription) == "" {
		missing = append(missing, "og:description")
	}
	if strings.TrimSpace(page.OgImage) == "" {
		missing = append(missing, "og:image")
	}
	return missing
}
