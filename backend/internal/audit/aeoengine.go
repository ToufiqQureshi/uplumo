package audit

import (
	"fmt"
	"strings"
)

const (
	aeoAccess    = "access"
	aeoHTML      = "html"
	aeoGoogle    = "google-snippets"
	aeoEvidence  = "evidence"
	aeoSevereCap = 39
)

var aeoCategories = []categoryDef{
	{ID: aeoAccess, Name: "AI crawler access", Weight: 45},
	{ID: aeoHTML, Name: "Content in initial HTML", Weight: 35},
	{ID: aeoGoogle, Name: "Google snippet eligibility", Weight: 20},
	{ID: aeoEvidence, Name: "Page observations"},
}

var aeoSearchCrawlers = []struct{ token, provider string }{
	{"oai-searchbot", "ChatGPT search"},
	{"claude-searchbot", "Claude search"},
	{"perplexitybot", "Perplexity search"},
}

// ScoreAEO measures observed access and HTML signals on the fetched URL.
func ScoreAEO(snap PageSnapshot) PageReport {
	return scoreEngine(snap, KindAEO, aeoCategories, aeoSevereCap, aeoChecks)
}

func aeoChecks(snap PageSnapshot) []PageCheck {
	checks := []PageCheck{noJavaScriptCheck(snap.Page)}
	var groups []robotsGroup
	if snap.Robots != nil {
		groups, _ = parseRobotsGroups(*snap.Robots, snap.Origin)
	}
	for _, crawler := range aeoSearchCrawlers {
		c := newCheck(crawler.token, aeoAccess, sevMedium, crawler.provider,
			"The robots.txt rule controls crawling for this provider's search crawler.")
		switch {
		case !snap.robotsKnown():
			c.set(CheckInfo, snap.robotsUnavailable(), "")
		case !robotsAllowed(snap.URL, selectRobotsRules(groups, crawler.token)):
			c.set(CheckFail, "robots.txt disallows "+crawler.token+" for "+snap.URL+".",
				"Review the matching Disallow rule if you want this URL available to "+crawler.provider+".")
		default:
			c.set(CheckPass, "No robots.txt rule disallows "+crawler.token+" for this URL.", "")
		}
		checks = append(checks, c)
	}

	google := newCheck("google-ai", aeoGoogle, sevMedium, "Google AI Overviews and AI Mode",
		"Google requires a page to be indexed and eligible to appear with a snippet.")
	directives := snap.Analysis.googleDirectives
	switch {
	case snap.robotsKnown() && !robotsAllowed(snap.URL, selectRobotsRules(groups, "googlebot")):
		google.set(CheckFail, "robots.txt disallows Googlebot for this URL.",
			"Review the matching Disallow rule if Google should crawl this page.")
	case directives.noIndex || directives.noSnippet:
		var restrictions []string
		if directives.noIndex {
			restrictions = append(restrictions, "noindex or none")
		}
		if directives.noSnippet {
			restrictions = append(restrictions, "nosnippet or max-snippet:0")
		}
		google.set(CheckFail, "The page sends a restriction applicable to Googlebot ("+strings.Join(restrictions, " and ")+").",
			"Review the HTML robots tags and X-Robots-Tag headers if Google should index the page and show a snippet.")
	case snap.Page.AI.SnippetTextWords > 0 && snap.Page.AI.NoSnippetWords == snap.Page.AI.SnippetTextWords:
		google.set(CheckWarn, fmt.Sprintf("All %d sampled content words are inside data-nosnippet elements.", snap.Page.AI.SnippetTextWords),
			"Review the marked sections if you want Google to use this text in snippets.")
	case !snap.robotsKnown():
		google.set(CheckInfo, snap.robotsUnavailable(), "")
	default:
		google.set(CheckPass, "No Googlebot crawl, noindex or page-wide snippet restriction observed. Check indexing in Search Console.", "")
	}
	checks = append(checks, google)

	ai := snap.Page.AI
	if ai.NoSnippetWords > 0 {
		c := newCheck("snippet-exclusions", aeoEvidence, sevLow, "Text marked data-nosnippet",
			"Google excludes text marked by supported data-nosnippet elements from its snippets.")
		c.set(CheckInfo, fmt.Sprintf("Detected %d words in marked HTML elements.", ai.NoSnippetWords), "")
		checks = append(checks, c)
	}
	if ai.Author || pageDate(ai) != "" {
		c := newCheck("author-date", aeoEvidence, sevLow, "Declared author and dates",
			"The page can declare authorship and dates in its HTML and structured data.")
		var found []string
		if ai.Author {
			found = append(found, "Author signal detected")
		}
		if date := pageDate(ai); date != "" {
			found = append(found, "Declared date "+date)
		}
		c.set(CheckInfo, strings.Join(found, ". ")+".", "")
		checks = append(checks, c)
	}
	if snap.LLMs {
		c := newCheck("llms-txt", aeoEvidence, sevLow, "llms.txt file",
			"An optional file some tools can read.")
		c.set(CheckInfo, "Public text found at "+snap.Origin+"/llms.txt.", "")
		checks = append(checks, c)
	}
	for _, check := range snap.related {
		switch check.ID {
		case "related-coverage", "similar-content", "offer-price-conflict", "related-app-shell":
			check.Category = aeoEvidence
			checks = append(checks, check)
		}
	}
	return checks
}

func noJavaScriptCheck(page CrawledPageResult) PageCheck {
	c := newCheck("no-javascript", aeoHTML, sevCritical, "Text in the initial HTML",
		"Clients that fetch HTML without running scripts rely on the server response for page text.")
	switch {
	case page.WordCount == 0:
		c.set(CheckFail, "No body text was detected in the HTML response.",
			"If the page contains information users should find, serve that text in the initial HTML.")
	case page.JavaScriptShell:
		c.set(CheckWarn, fmt.Sprintf("The initial HTML resembles an app shell with %d detected words.", page.WordCount),
			"Compare the initial HTML with the rendered page. Server-render any important text that is missing.")
	default:
		c.set(CheckPass, fmt.Sprintf("%d words were detected in the initial HTML.", page.WordCount), "")
	}
	return c
}
