package audit

import (
	"fmt"
	"strings"
)

const (
	aeoAccess    = "access"
	aeoHTML      = "html"
	aeoGoogle    = "google-snippets"
	aeoAnswer    = "answers"
	aeoTrust     = "trust"
	aeoEvidence  = "evidence"
	aeoSevereCap = 39
)

// aeoCategories weigh answer-ready content most: open robots.txt rules are
// the default on most sites, so access alone must not make a page look ready.
// A blocked crawler or a page without text still fails and caps the score.
var aeoCategories = []categoryDef{
	{ID: aeoAccess, Name: "AI crawler access", Weight: 20},
	{ID: aeoHTML, Name: "Content in initial HTML", Weight: 15},
	{ID: aeoGoogle, Name: "Google snippet eligibility", Weight: 10},
	{ID: aeoAnswer, Name: "Answer-ready content", Weight: 40},
	{ID: aeoTrust, Name: "Author and identity", Weight: 15},
	{ID: aeoEvidence, Name: "Page observations"},
}

// Answer-ready thresholds of the AEO engine.
const (
	// aeoQuestionHeadings is how many question headings pass the check.
	aeoQuestionHeadings = 2
	// aeoLeadMin and aeoLeadMax bound a first paragraph that answers up front.
	aeoLeadMin = 20
	aeoLeadMax = 90
)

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
		c := newCheck(crawler.token, aeoAccess, sevHigh, crawler.provider,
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

	google := newCheck("google-ai", aeoGoogle, sevHigh, "Google AI Overviews and AI Mode",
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
	checks = append(checks, answerChecks(ai)...)
	checks = append(checks, authorDateCheck(ai), identityCheck(ai))
	if ai.NoSnippetWords > 0 {
		c := newCheck("snippet-exclusions", aeoEvidence, sevLow, "Text marked data-nosnippet",
			"Google excludes text marked by supported data-nosnippet elements from its snippets.")
		c.set(CheckInfo, fmt.Sprintf("Detected %d words in marked HTML elements.", ai.NoSnippetWords), "")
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

// answerChecks score whether the page's text is shaped the way answer engines
// quote it: questions as headings, a short direct answer under each, a lead
// that answers up front, lists or tables, and concrete figures.
func answerChecks(ai AIPageSignals) []PageCheck {
	questions := newCheck("question-headings", aeoAnswer, sevMedium, "Questions as headings",
		"AI answers start from a question. Headings phrased as the questions people ask match those prompts directly.")
	switch {
	case ai.QuestionHeadings >= aeoQuestionHeadings:
		questions.set(CheckPass, fmt.Sprintf("%d H2 or H3 headings are questions.", ai.QuestionHeadings), "")
	default:
		questions.set(CheckWarn, fmt.Sprintf("%d H2 or H3 headings are questions.", ai.QuestionHeadings),
			"Turn the main sections into the questions your customers ask, for example \"How much does it cost?\".")
	}

	direct := newCheck("direct-answers", aeoAnswer, sevHigh, "Short direct answers",
		"Answer engines quote a self-contained paragraph of about 25 to 80 words that answers the heading above it.")
	if ai.AnswerCapsules > 0 {
		direct.set(CheckPass, fmt.Sprintf("%d question headings are answered by a 25 to 80 word paragraph.", ai.AnswerCapsules), "")
	} else {
		direct.set(CheckWarn, "No question heading is followed by a 25 to 80 word answer.",
			"Under each question heading, answer it in the first 2 or 3 sentences before adding detail.")
	}

	lead := newCheck("lead-answer", aeoAnswer, sevMedium, "Answer up front",
		"The first paragraph is the text AI engines read first. A short summary there is the likeliest to be quoted.")
	switch {
	case ai.LeadWords >= aeoLeadMin && ai.LeadWords <= aeoLeadMax:
		lead.set(CheckPass, fmt.Sprintf("The first paragraph is %d words.", ai.LeadWords), "")
	case ai.LeadWords > aeoLeadMax:
		lead.set(CheckWarn, fmt.Sprintf("The first paragraph is %d words.", ai.LeadWords),
			"Open with a 2 or 3 sentence summary of what the page answers, then go into detail.")
	default:
		lead.set(CheckWarn, fmt.Sprintf("The first paragraph is %d words.", ai.LeadWords),
			"Open the main content with a 2 or 3 sentence summary: who you are, what you offer and for whom.")
	}

	structure := newCheck("lists-tables", aeoAnswer, sevLow, "Lists and tables",
		"Steps, options and comparisons in lists or tables are easy for AI engines to lift into an answer.")
	if ai.Lists+ai.Tables > 0 {
		structure.set(CheckPass, fmt.Sprintf("%d lists and %d tables in the main content.", ai.Lists, ai.Tables), "")
	} else {
		structure.set(CheckWarn, "No lists or tables in the main content.",
			"Put steps, features, prices or comparisons in a list or table.")
	}

	facts := newCheck("facts", aeoAnswer, sevLow, "Concrete figures",
		"Answers that cite numbers (prices, percentages, counts) are more specific, and AI engines prefer specific sources.")
	if ai.Statistics > 0 {
		facts.set(CheckPass, fmt.Sprintf("%d figures such as prices or percentages in the text.", ai.Statistics), "")
	} else {
		facts.set(CheckWarn, "No prices, percentages or other figures in the text.",
			"Add the facts a buyer compares: prices, sizes, delivery times, years in business or results.")
	}
	return []PageCheck{questions, direct, lead, structure, facts}
}

// authorDateCheck scores whether the page says who wrote it and when.
func authorDateCheck(ai AIPageSignals) PageCheck {
	c := newCheck("author-date", aeoTrust, sevMedium, "Author and date",
		"AI engines favour sources that show who is responsible for the content and how current it is.")
	date := pageDate(ai)
	switch {
	case ai.Author && date != "":
		c.set(CheckPass, "Author signal and date "+date+" declared.", "")
	case ai.Author:
		c.set(CheckWarn, "An author is declared, but no publish or update date.",
			"Add datePublished and dateModified (in JSON-LD or article meta tags) and keep them current.")
	case date != "":
		c.set(CheckWarn, "Date "+date+" declared, but no author.",
			"Name the author or business responsible for the page (a byline, meta author or JSON-LD author).")
	default:
		c.set(CheckWarn, "No author and no date declared.",
			"Add a byline with the author or business name and a visible last-updated date, also in JSON-LD.")
	}
	return c
}

// identityCheck scores whether structured data names the business and links
// its profiles elsewhere, which lets an engine tie the page to a known entity.
func identityCheck(ai AIPageSignals) PageCheck {
	c := newCheck("identity", aeoTrust, sevMedium, "Business identity",
		"Organization structured data with sameAs links tells AI engines which real business stands behind the page.")
	switch {
	case ai.BusinessName != "" && ai.SameAs > 0:
		c.set(CheckPass, fmt.Sprintf("%q is declared with %d sameAs profile links.", ai.BusinessName, ai.SameAs), "")
	case ai.BusinessName != "":
		c.set(CheckWarn, fmt.Sprintf("%q is declared without sameAs profile links.", ai.BusinessName),
			"Add sameAs links to the business's official profiles (social pages, maps listing, directories) in the Organization JSON-LD.")
	default:
		c.set(CheckWarn, "No Organization or business structured data names who runs the site.",
			"Add Organization (or LocalBusiness) JSON-LD with name, url, logo and sameAs links.")
	}
	return c
}
