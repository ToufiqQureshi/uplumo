package audit

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// The SEO engine of the free audit: how well Google can crawl, index, read
// and rank one page. It reads the snapshot only; no provider is called.
//
// Categories and weights follow the crawl-first order of current technical
// SEO guides: crawl and index (30), on-page (30), performance and mobile (20),
// content and structured data (20). Core Web Vitals come from Chrome field
// data (CrUX) when a key is configured.

// Category IDs of the SEO engine.
const (
	seoCrawl       = "crawl"
	seoOnPage      = "onpage"
	seoPerformance = "performance"
	seoContent     = "content"
)

// seoCategories are the SEO engine's categories, in the order the report
// shows them, with their weights in the score.
var seoCategories = []categoryDef{
	{ID: seoCrawl, Name: "Crawl and index", Weight: 30},
	{ID: seoOnPage, Name: "On-page SEO", Weight: 30},
	{ID: seoPerformance, Name: "Performance and mobile", Weight: 20},
	{ID: seoContent, Name: "Content and structured data", Weight: 20},
}

// seoSevereCap caps the SEO score when a critical check fails: the page
// cannot be indexed, Googlebot is blocked, or it is not served over HTTPS.
const seoSevereCap = 49

const (
	freeGenericAnchorShare = 0.3
	freeHTMLWarnBytes      = 500 * 1024
	freeRenderBlockWarn    = 3
	freeRenderBlockFail    = 8
	freeJSONLDFail         = 3
	// Title and description lengths in characters. Google cuts titles at
	// about 600 pixels (roughly 60 characters) and descriptions at about 160.
	freeTitleMin       = 30
	freeTitleMax       = 65
	freeDescriptionMin = 70
	freeDescriptionMax = 160
	// freeThinWords is the word count under which a page rarely has enough
	// text to answer a search on its own; under freeBareWords it has almost
	// nothing for Google to rank.
	freeThinWords = 300
	freeBareWords = 100
	// freeFewInternalLinks is the internal link count under which a page
	// leaves visitors and crawlers with nowhere to go.
	freeFewInternalLinks = 3
	// freeUnsizedImages is how many images without width and height a page
	// can have before layout shifts become likely.
	freeUnsizedImages = 3
	// freeBrokenLinksFail is how many broken internal links fail the check.
	freeBrokenLinksFail = 3
)

// seoChecks builds the SEO engine's checks in the order the report shows them.
func seoChecks(snap PageSnapshot) []PageCheck {
	page := snap.Page
	ai := page.AI
	tech := page.Technical
	var checks []PageCheck
	add := func(check PageCheck) { checks = append(checks, check) }

	// Crawl and index.
	add(httpsCheck(page.URL))
	add(indexableCheck(snap.Analysis.googleDirectives))
	add(googlebotCheck(snap))
	add(statusCheck(snap.StatusCode))
	if !snap.sampledPage {
		add(redirectsCheck(snap.Redirects))
	}
	add(canonicalCheck(page))
	add(duplicateTagsCheck(tech))
	add(hreflangCheck(tech.Hreflangs, page.URL))
	if !snap.sampledPage {
		add(sitemapCheck(snap))
	}
	add(robotsCheck(snap))
	add(insecureLinksCheck(page, tech))

	// On-page SEO.
	add(titleCheck(page.Title, tech.SiteName))
	add(descriptionCheck(page.MetaDescription))
	add(h1Check(snap.Analysis.H1s))
	add(headingOrderCheck(page))
	add(imageAltCheck(page.ImagesTotal, snap.Analysis.imagesWithoutAlt))
	add(genericAnchorsCheck(page.Links))
	add(internalLinksCheck(page.Links))
	if !snap.sampledPage {
		add(brokenLinksCheck(snap.related))
	}
	add(socialPreviewCheck(page))
	add(languageCheck(tech))

	// Performance and mobile.
	add(webVitalsCheck(snap.Field))
	add(viewportCheck(tech))
	add(imageSizeCheck(tech))
	add(htmlSizeCheck(snap.HTMLBytes))
	add(renderBlockingCheck(tech))

	// Content and structured data.
	add(wordCountCheck(page.WordCount))
	add(structuredDataValidCheck(ai))
	add(schemaTypesCheck(ai))
	return append(checks, snap.related...)
}

// ScoreSEO scores the snapshot with the SEO engine.
func ScoreSEO(snap PageSnapshot) PageReport {
	return scoreEngine(snap, KindSEO, seoCategories, seoSevereCap, seoChecks)
}

func titleCheck(title, siteName string) PageCheck {
	c := newCheck("title", seoOnPage, sevHigh, "Page title",
		"Google uses the title as the blue link in search results. It is the first thing a searcher reads.")
	title = strings.TrimSpace(title)
	n := utf8.RuneCountInString(title)
	switch {
	case title == "":
		c.set(CheckFail, "No title text in the HTML.", "Write a unique title that describes this page.")
	case siteName != "" && strings.EqualFold(title, strings.TrimSpace(siteName)):
		c.set(CheckWarn, fmt.Sprintf("The title is only the site name %q.", title),
			"Start the title with what this page offers, then add the brand, for example \"Topic of the page | Brand\".")
	case n < freeTitleMin:
		c.set(CheckWarn, fmt.Sprintf("%q is %d characters, under %d.", title, n, freeTitleMin),
			"Use the room Google gives you: name the page's topic and who it is for in about 50 to 60 characters.")
	case n > freeTitleMax:
		c.set(CheckWarn, fmt.Sprintf("%q is %d characters. Google usually cuts titles after about %d.", title, n, freeTitleMax-5),
			"Put the most important words first and keep the title under 60 characters.")
	default:
		c.set(CheckPass, fmt.Sprintf("%q (%d characters).", title, n), "")
	}
	return c
}

func descriptionCheck(description string) PageCheck {
	c := newCheck("description", seoOnPage, sevMedium, "Meta description",
		"Google often shows the meta description under the title. A clear one gets more clicks for the same ranking.")
	description = strings.TrimSpace(description)
	n := utf8.RuneCountInString(description)
	switch {
	case description == "":
		c.set(CheckWarn, "No meta description in the HTML, so Google picks text from the page.",
			"Write a description of the page in 120 to 160 characters that says what the visitor gets.")
	case n < freeDescriptionMin:
		c.set(CheckWarn, fmt.Sprintf("The meta description is %d characters, under %d.", n, freeDescriptionMin),
			"Expand it to 120 to 160 characters: what the page offers and why to click.")
	case n > freeDescriptionMax:
		c.set(CheckWarn, fmt.Sprintf("The meta description is %d characters. Google usually cuts it after about %d.", n, freeDescriptionMax),
			"Put the key message in the first 150 characters.")
	default:
		c.set(CheckPass, fmt.Sprintf("Meta description present (%d characters).", n), "")
	}
	return c
}

func h1Check(headings []string) PageCheck {
	c := newCheck("h1", seoOnPage, sevMedium, "Main heading (H1)",
		"One clear H1 tells visitors and search engines what the page is about.")
	var texts []string
	for _, heading := range headings {
		if text := strings.TrimSpace(heading); text != "" {
			texts = append(texts, text)
		}
	}
	switch len(texts) {
	case 0:
		c.set(CheckWarn, "No H1 with text in the initial HTML.", "Add one H1 that names the page's main topic.")
	case 1:
		c.set(CheckPass, fmt.Sprintf("One H1: %q.", texts[0]), "")
	default:
		c.set(CheckWarn, fmt.Sprintf("%d H1 headings: %q.", len(texts), strings.Join(texts, "\", \"")),
			"Keep one H1 for the main topic and turn the others into H2 headings.")
	}
	return c
}

func headingOrderCheck(page CrawledPageResult) PageCheck {
	c := newCheck("heading-order", seoOnPage, sevLow, "Heading structure",
		"Headings in order (H1, then H2, then H3) make the page easy to scan for people and machines.")
	c.set(CheckPass, fmt.Sprintf("%d H2 and %d H3 headings, in order.", page.H2Count, page.H3Count), "")
	if hasHeadingLevelSkip(page.HeadingOrder) {
		c.set(CheckWarn, "Heading levels skip a step (for example H1 to H3).", "Change heading levels so they go down one step at a time.")
	}
	return c
}

func imageAltCheck(images, missing int) PageCheck {
	c := newCheck("image-alt", seoOnPage, sevMedium, "Image alt attributes",
		"Informative images need meaningful alternative text. Decorative images can use an empty alt attribute.")
	switch {
	case images == 0:
		c.set(CheckInfo, "No image elements were sampled.", "")
	case missing > 0:
		c.set(CheckWarn, fmt.Sprintf("%d of %d sampled image elements lack an alt attribute.", missing, images),
			"Add descriptive alt text to informative images and use alt=\"\" for decorative images.")
	default:
		c.set(CheckPass, fmt.Sprintf("All %d sampled image elements have an alt attribute.", images), "")
	}
	return c
}

// genericAnchorsCheck warns when most internal links say "click here" or
// "read more" instead of what the target is.
func genericAnchorsCheck(links []PageLink) PageCheck {
	c := newCheck("generic-anchors", seoOnPage, sevMedium, "Descriptive link text",
		"Link text such as \"click here\" tells search engines nothing about the page it points to.")
	const fix = "Write each internal link's text as the target's topic, for example \"our wedding cake prices\" instead of \"read more\"."
	internal, generic := 0, 0
	for _, link := range links {
		if !link.IsInternal {
			continue
		}
		internal++
		if isGenericAnchor(link.Anchor) {
			generic++
		}
	}
	switch {
	case internal == 0:
		c.set(CheckInfo, "No internal links to check.", "")
	case float64(generic)/float64(internal) > freeGenericAnchorShare:
		c.set(CheckWarn, fmt.Sprintf("%d of %d internal links use generic text such as \"click here\".", generic, internal), fix)
	default:
		c.set(CheckPass, fmt.Sprintf("%d of %d internal links use generic text.", generic, internal), "")
	}
	return c
}

func languageCheck(tech TechnicalSignals) PageCheck {
	c := newCheck("language", seoOnPage, sevLow, "Page language",
		"The lang attribute helps browsers and assistive technology use the correct language.")
	if !tech.Measured {
		c.set(CheckInfo, "The HTML language was not measured.", "")
		return c
	}
	if !validHTMLLanguage(tech.HTMLLanguage) {
		c.set(CheckWarn, "No valid lang attribute on <html>.", "Add a language such as lang=\"en\" to the <html> tag.")
		return c
	}
	c.set(CheckPass, "lang=\""+tech.HTMLLanguage+"\"", "")
	return c
}

// httpsCheck is critical: a page served over plain HTTP is not trusted.
func httpsCheck(pageURL string) PageCheck {
	c := newCheck("https", seoCrawl, sevCritical, "HTTPS",
		"HTTPS protects the connection between visitors and the page.")
	if strings.HasPrefix(pageURL, "https://") {
		c.set(CheckPass, "The page loads over HTTPS.", "")
		return c
	}
	c.set(CheckFail, "The page loads over plain HTTP.", "Install a TLS certificate and redirect HTTP to HTTPS.")
	return c
}

// indexableCheck is critical: noindex removes the page from search.
func indexableCheck(directives searchDirectives) PageCheck {
	c := newCheck("indexable", seoCrawl, sevCritical, "Google noindex directive",
		"Google can exclude a page from Search after crawling and reading a noindex directive.")
	if directives.noIndex {
		c.set(CheckFail, "The response contains noindex or none applicable to Googlebot.",
			"Review HTML robots tags and X-Robots-Tag headers if Google should index this page.")
		return c
	}
	c.set(CheckPass, "No noindex directive applicable to Googlebot was detected.", "")
	return c
}

// googlebotCheck is critical: a page robots.txt blocks for Googlebot cannot
// be crawled or ranked. It reads the rules that apply to Googlebot.
func googlebotCheck(snap PageSnapshot) PageCheck {
	c := newCheck("googlebot", seoCrawl, sevCritical, "Googlebot crawl rules",
		"A Disallow rule can prevent Google from crawling the page content.")
	switch {
	case !snap.robotsKnown():
		c.set(CheckInfo, snap.robotsUnavailable(), "")
	case snap.Robots == nil:
		c.set(CheckPass, fmt.Sprintf("robots.txt returned HTTP %d, with no rules to apply.", snap.RobotsStatus), "")
	default:
		groups, _ := parseRobotsGroups(*snap.Robots, snap.Origin)
		if !robotsAllowed(snap.URL, selectRobotsRules(groups, "googlebot")) {
			c.set(CheckFail, "robots.txt disallows Googlebot for "+snap.URL+".",
				"Review the matching Disallow rule if Google should crawl this URL.")
		} else {
			c.set(CheckPass, "No robots.txt rule disallows Googlebot for this URL.", "")
		}
	}
	return c
}

// statusCheck passes a 200 OK page; search engines expect 200 on pages they index.
func statusCheck(status int) PageCheck {
	c := newCheck("status", seoCrawl, sevHigh, "HTTP status",
		"Search engines index a page that answers 200 OK and drop pages that answer with an error.")
	if status == 200 {
		c.set(CheckPass, "HTTP 200 OK.", "")
		return c
	}
	c.set(CheckWarn, fmt.Sprintf("HTTP %d.", status), "Serve the page with 200 OK, not an error or redirect status.")
	return c
}

// redirectsCheck counts the redirects the page fetch followed.
func redirectsCheck(hops int) PageCheck {
	c := newCheck("redirects", seoCrawl, sevMedium, "Redirects during the page fetch",
		"These hops were observed after the initial URL probe.")
	switch hops {
	case 0:
		c.set(CheckPass, "No additional redirects during the page fetch.", "")
	case 1:
		c.set(CheckPass, "One redirect.", "")
	default:
		c.set(CheckWarn, fmt.Sprintf("%d redirects before the page.", hops),
			"Link straight to the final address and update internal links and the sitemap to use it.")
	}
	return c
}

func canonicalCheck(page CrawledPageResult) PageCheck {
	c := newCheck("canonical", seoCrawl, sevMedium, "Declared canonical URL",
		"The canonical is a hint about which URL Google should prefer when pages are equivalent.")
	htmlTarget := normalizedCanonical(page.CanonicalURL, page.URL)
	headerTarget := normalizedCanonical(page.HeaderCanonicalURL, page.URL)
	target := firstNonEmpty(htmlTarget, headerTarget)
	switch {
	case page.CanonicalURL != "" && htmlTarget == "" || page.HeaderCanonicalURL != "" && headerTarget == "":
		c.set(CheckWarn, "A canonical declaration has an invalid HTTP(S) target.", "Use a valid HTTP(S) URL for the preferred page.")
	case htmlTarget != "" && headerTarget != "" && htmlTarget != headerTarget:
		c.set(CheckFail, fmt.Sprintf("HTML canonical points to %s. HTTP Link header points to %s.", htmlTarget, headerTarget),
			"Set the HTML tag and HTTP Link header to the same preferred URL.")
	case target == "":
		c.set(CheckWarn, "No canonical URL is declared.",
			"Add <link rel=\"canonical\"> with this page's preferred address so copies with tracking parameters count as one page.")
	case target != normalizedCanonical(page.URL, page.URL):
		c.set(CheckInfo, "Declares another URL as preferred: "+target, "")
	default:
		c.set(CheckPass, "Declares the audited URL as preferred.", "")
	}
	return c
}

// duplicateTagsCheck fails when a page has two titles, descriptions or canonicals.
func duplicateTagsCheck(tech TechnicalSignals) PageCheck {
	c := newCheck("duplicate-tags", seoCrawl, sevHigh, "Duplicate tags",
		"Two titles, descriptions or canonical tags make search engines guess which one counts.")
	var repeated []string
	if tech.Titles > 1 {
		repeated = append(repeated, "title")
	}
	if tech.Descriptions > 1 {
		repeated = append(repeated, "meta description")
	}
	if tech.Canonicals > 1 {
		repeated = append(repeated, "canonical")
	}
	if len(repeated) > 0 {
		c.set(CheckFail, "More than one tag on the page: "+strings.Join(repeated, ", ")+".",
			"Keep one of each tag. Remove the extra ones from your theme or SEO plugin.")
		return c
	}
	c.set(CheckPass, "No duplicate title, meta description or canonical tags detected.", "")
	return c
}

// hreflangCheck checks self-reference in the HTML alternate set.
func hreflangCheck(targets []HreflangTarget, pageURL string) PageCheck {
	c := newCheck("hreflang", seoCrawl, sevMedium, "HTML language alternates",
		"Google uses hreflang to select language or region variants. This check reads the audited page's HTML.")
	if len(targets) == 0 {
		c.set(CheckInfo, "No hreflang declarations found in the HTML.", "")
		return c
	}
	self := normalizedCanonical(pageURL, pageURL)
	for _, target := range targets {
		if !strings.EqualFold(target.Language, "x-default") && normalizedCanonical(target.URL, pageURL) == self {
			c.set(CheckPass, fmt.Sprintf("%d HTML hreflang declarations, including a language entry for this URL.", len(targets)), "")
			return c
		}
	}
	c.set(CheckWarn, "HTML hreflang declarations omit a language entry for the audited URL.",
		"Include this page's URL with its own language or locale code in the alternate set.")
	return c
}

func sitemapCheck(snap PageSnapshot) PageCheck {
	c := newCheck("sitemap", seoCrawl, sevLow, "XML sitemap discovery",
		"A sitemap can help Google discover URLs, especially on large or new sites.")
	if snap.Sitemap == "" {
		c.set(CheckInfo, "No XML sitemap verified at the location checked.", "")
		return c
	}
	if snap.SitemapListsPage {
		if snap.Analysis.googleDirectives.noIndex {
			c.set(CheckWarn, "The checked sitemap lists this URL, but the response sends noindex to Googlebot.",
				"If this URL should appear in Search, review noindex. If exclusion is intentional, remove it from the sitemap.")
			return c
		}
		canonical := normalizedCanonical(firstNonEmpty(snap.Page.CanonicalURL, snap.Page.HeaderCanonicalURL), snap.URL)
		if canonical != "" && canonical != normalizedCanonical(snap.URL, snap.URL) {
			c.set(CheckWarn, "Sitemap "+snap.Sitemap+" lists this URL, while the page declares "+canonical+" as preferred.",
				"List the preferred URL in the sitemap and align the canonical declaration.")
			return c
		}
		c.set(CheckInfo, "The checked sitemap lists this URL: "+snap.Sitemap+".", "")
		return c
	}
	c.set(CheckInfo, "Recognized an XML sitemap at "+snap.Sitemap+". URL membership was not established.", "")
	return c
}

func robotsCheck(snap PageSnapshot) PageCheck {
	c := newCheck("robots-txt", seoCrawl, sevLow, "robots.txt response",
		"The response supplies the rules used by the crawler checks.")
	switch {
	case snap.Robots != nil:
		c.set(CheckInfo, "Read "+snap.Origin+"/robots.txt.", "")
	case snap.robotsKnown():
		c.set(CheckInfo, fmt.Sprintf("robots.txt returned HTTP %d.", snap.RobotsStatus), "")
	default:
		c.set(CheckInfo, snap.robotsUnavailable(), "")
	}
	return c
}

// insecureLinksCheck fails on forms that submit over plain HTTP and warns on
// links to http:// pages from an https page.
func insecureLinksCheck(page CrawledPageResult, tech TechnicalSignals) PageCheck {
	c := newCheck("mixed-content", seoCrawl, sevMedium, "Secure links and forms",
		"Forms or links to http:// pages can expose visitors' data.")
	insecureLinks := 0
	for _, link := range page.Links {
		if strings.HasPrefix(strings.ToLower(link.TargetURL), "http://") {
			insecureLinks++
		}
	}
	switch {
	case len(tech.InsecureForms) > 0:
		c.set(CheckFail, fmt.Sprintf("%d forms submit over plain HTTP.", len(tech.InsecureForms)), "Send every form to an https:// address.")
	case insecureLinks > 0 && strings.HasPrefix(page.URL, "https://"):
		c.set(CheckWarn, fmt.Sprintf("%d links point to http:// addresses.", insecureLinks), "Link to the https:// version of each page.")
	default:
		c.set(CheckPass, "No insecure forms or http:// links.", "")
	}
	return c
}

func viewportCheck(tech TechnicalSignals) PageCheck {
	c := newCheck("viewport", seoPerformance, sevHigh, "Mobile friendly viewport",
		"Without a viewport tag, phones show the desktop layout zoomed out.")
	if !tech.Measured {
		c.set(CheckInfo, "Viewport metadata was not measured.", "")
		return c
	}
	if !tech.Viewport {
		c.set(CheckFail, "No viewport meta tag.", "Add <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">.")
		return c
	}
	c.set(CheckPass, "Viewport meta tag is set.", "")
	return c
}

func imageSizeCheck(tech TechnicalSignals) PageCheck {
	c := newCheck("image-size", seoPerformance, sevMedium, "Image dimensions",
		"Images without width and height make the page jump while it loads, which hurts the layout shift score (CLS).")
	n := tech.ImagesWithoutSize
	switch {
	case !tech.Measured:
		c.set(CheckInfo, "Image dimensions were not measured.", "")
	case n > freeUnsizedImages:
		c.set(CheckWarn, fmt.Sprintf("%d images have no width or height attributes.", n),
			"Add width and height to each image (or reserve the space in CSS) so the page does not jump.")
	default:
		c.set(CheckPass, fmt.Sprintf("%d images without width or height attributes.", n), "")
	}
	return c
}

func htmlSizeCheck(bytes int) PageCheck {
	c := newCheck("html-size", seoPerformance, sevLow, "Page weight (HTML)",
		"A very large HTML file is slow to download on mobile networks.")
	if bytes > freeHTMLWarnBytes {
		c.set(CheckWarn, fmt.Sprintf("The HTML is %d KB.", bytes/1024), "Move inline scripts and styles into files and remove unused markup.")
		return c
	}
	c.set(CheckPass, fmt.Sprintf("The HTML is %d KB.", bytes/1024), "")
	return c
}

// renderBlockingCheck counts scripts in the head that stop the page from
// showing until they load (no async or defer).
func renderBlockingCheck(tech TechnicalSignals) PageCheck {
	c := newCheck("render-blocking", seoPerformance, sevMedium, "Scripts that block the page",
		"Classic external scripts without async or defer can block HTML parsing. The timing impact requires a browser measurement.")
	const fix = "Add defer to scripts that do not need to run before the page shows, or move them to the end of the body."
	n := tech.RenderBlockingScripts
	switch {
	case n > freeRenderBlockFail:
		c.set(CheckFail, fmt.Sprintf("%d classic external scripts in the head can block HTML parsing.", n), fix)
	case n > freeRenderBlockWarn:
		c.set(CheckWarn, fmt.Sprintf("%d classic external scripts in the head can block HTML parsing.", n), fix)
	default:
		c.set(CheckPass, fmt.Sprintf("%d potential parser-blocking scripts in the head.", n), "")
	}
	return c
}

// webVitalsCheck reads Chrome's real-visitor data. It is informational when
// no data exists, because a small site has too few visitors to measure.
func webVitalsCheck(field *StoredFieldData) PageCheck {
	c := newCheck("core-web-vitals", seoPerformance, sevHigh, "Speed for real visitors (Core Web Vitals)",
		"Google uses real Chrome visitors' measurements when it ranks pages. These show how the page felt to people who used it.")
	const fix = "Make the main image or text appear sooner, reserve space for images and banners so nothing jumps, and cut slow scripts."
	switch {
	case field == nil:
		c.set(CheckInfo, "Not measured: no real-visitor data source is set up.", "")
	case field.Status == FieldInsufficientData:
		c.set(CheckInfo, "Not enough real Chrome visitors to measure this page.", "")
	case field.Status != FieldAvailable:
		c.set(CheckInfo, "Real-visitor data could not be read right now.", "")
	case field.Scope == "origin":
		c.set(CheckInfo, "Only site-wide Chrome data was available. Page-level Core Web Vitals could not be assessed.", "")
	case field.CoreWebVitals == CoreWebVitalsPassed:
		c.set(CheckPass, "Passed for real Chrome visitors at the 75th percentile"+".", "")
	case field.CoreWebVitals == CoreWebVitalsFailed:
		c.set(CheckFail, "Failed for real Chrome visitors"+": "+slowMetrics(field.Metrics)+".", fix)
	default:
		c.set(CheckInfo, "Not enough metrics to assess Core Web Vitals.", "")
	}
	return c
}

// slowMetrics names the Core Web Vitals metrics that are not "good".
func slowMetrics(metrics []StoredFieldMetric) string {
	labels := map[string]string{"lcp": "LCP", "inp": "INP", "cls": "CLS"}
	var slow []string
	for _, metric := range metrics {
		if label, ok := labels[metric.Key]; ok && metric.Category != fieldGood {
			slow = append(slow, label)
		}
	}
	if len(slow) == 0 {
		return "a metric is not good"
	}
	return strings.Join(slow, ", ") + " not good"
}

func wordCountCheck(words int) PageCheck {
	c := newCheck("word-count", seoContent, sevHigh, "Amount of text",
		"Pages with little text rarely answer a search fully, so Google prefers a fuller page from a competitor.")
	if words < freeBareWords {
		c.set(CheckFail, fmt.Sprintf("%d words in the initial HTML, under %d.", words, freeBareWords),
			"Write the page out: what you offer, prices or specifications, common questions and why to choose you. Aim for at least 300 words.")
		return c
	}
	if words < freeThinWords {
		c.set(CheckWarn, fmt.Sprintf("%d words in the initial HTML, under %d.", words, freeThinWords),
			"Add useful text: what you offer, prices or specifications, common questions and why to choose you.")
		return c
	}
	c.set(CheckPass, fmt.Sprintf("%d words in the initial HTML.", words), "")
	return c
}

// structuredDataValidCheck counts JSON-LD blocks that do not parse. A parse
// error means search engines read no structured data from that block.
func structuredDataValidCheck(ai AIPageSignals) PageCheck {
	c := newCheck("structured-data-valid", seoContent, sevMedium, "Structured data parses",
		"JSON-LD must parse as JSON. This checks syntax without assessing eligibility for Google rich results.")
	const fix = "Validate each <script type=\"application/ld+json\"> block (a JSON validator or Google's Rich Results Test) and fix the commas, quotes and brackets."
	switch n := ai.LDJSONBroken; {
	case ai.LDJSONBlocks == 0:
		c.set(CheckInfo, "No JSON-LD structured data on the page.", "")
	case n == 0:
		c.set(CheckPass, fmt.Sprintf("All %d JSON-LD blocks parse.", ai.LDJSONBlocks), "")
	case n >= freeJSONLDFail:
		c.set(CheckFail, fmt.Sprintf("%d of %d JSON-LD blocks do not parse.", n, ai.LDJSONBlocks), fix)
	default:
		c.set(CheckWarn, fmt.Sprintf("%d of %d JSON-LD blocks do not parse.", n, ai.LDJSONBlocks), fix)
	}
	return c
}

// schemaTypesCheck passes when the page declares any structured data type.
func schemaTypesCheck(ai AIPageSignals) PageCheck {
	c := newCheck("schema-types", seoContent, sevMedium, "Structured data types",
		"Schema.org types tell Google what the page is: an organization, a product, an article or a FAQ. They can earn rich results.")
	if len(ai.SchemaTypes) == 0 {
		c.set(CheckWarn, "No schema.org types in JSON-LD.",
			"Add JSON-LD for what the page is (Organization or LocalBusiness on the home page, Product, Article or FAQPage elsewhere).")
		return c
	}
	types := slices.Compact(slices.Sorted(slices.Values(ai.SchemaTypes)))
	c.set(CheckPass, "Declared types: "+strings.Join(types, ", ")+".", "")
	return c
}

// internalLinksCheck warns when the page links to fewer than
// freeFewInternalLinks pages of its own site.
func internalLinksCheck(links []PageLink) PageCheck {
	c := newCheck("internal-links", seoOnPage, sevMedium, "Internal links",
		"Links to your other pages help Google find them and pass ranking strength between them.")
	internal := 0
	for _, link := range links {
		if link.IsInternal && !link.IsNofollow {
			internal++
		}
	}
	if internal < freeFewInternalLinks {
		c.set(CheckWarn, fmt.Sprintf("%d followed links to other pages of this site.", internal),
			"Link to your most important related pages from this page with descriptive text.")
		return c
	}
	c.set(CheckPass, fmt.Sprintf("%d followed links to other pages of this site.", internal), "")
	return c
}

// brokenLinksCheck scores the broken internal links the related-page sample
// found. Each one is also listed as its own finding.
func brokenLinksCheck(related []PageCheck) PageCheck {
	c := newCheck("broken-links", seoOnPage, sevMedium, "Broken internal links",
		"Links that end on an error page waste visitors and crawlers on a dead end.")
	broken := 0
	for _, check := range related {
		if check.ID == "broken-link" {
			broken++
		}
	}
	const fix = "Update each broken link to the right page or remove it. The findings below list them."
	switch {
	case broken >= freeBrokenLinksFail:
		c.set(CheckFail, fmt.Sprintf("%d sampled internal links return 404 or 410.", broken), fix)
	case broken == 1:
		c.set(CheckWarn, "1 sampled internal link returns 404 or 410.", fix)
	case broken > 1:
		c.set(CheckWarn, fmt.Sprintf("%d sampled internal links return 404 or 410.", broken), fix)
	default:
		c.set(CheckPass, "No sampled internal link returned 404 or 410.", "")
	}
	return c
}

// socialPreviewCheck reads the Open Graph tags a shared link shows.
func socialPreviewCheck(page CrawledPageResult) PageCheck {
	c := newCheck("social-preview", seoOnPage, sevLow, "Social share preview",
		"Open Graph tags set the title, text and image people see when the page is shared in chats and social apps.")
	var missing []string
	for _, tag := range []struct{ name, value string }{
		{"og:title", page.OgTitle}, {"og:description", page.OgDescription}, {"og:image", page.OgImage},
	} {
		if strings.TrimSpace(tag.value) == "" {
			missing = append(missing, tag.name)
		}
	}
	if len(missing) > 0 {
		c.set(CheckWarn, "Missing "+strings.Join(missing, ", ")+".",
			"Add og:title, og:description and og:image (at least 1200 by 630 pixels) so shares look clickable.")
		return c
	}
	c.set(CheckPass, "og:title, og:description and og:image are set.", "")
	return c
}
