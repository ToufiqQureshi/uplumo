package audit

import (
	"net/url"
	"slices"
	"strings"
	"unicode/utf8"
)

// The crawl keeps a small picture of the whole site while it runs, so the
// report can say where a problem comes from instead of only where it shows:
// which pages link to a broken URL, which sitemap pages nothing links to, and
// which pages point at the other host (www or not). Memory stays bounded: one
// entry per linked URL with a count and a few samples.

const (
	// linkSourceSample caps the "linked from" pages kept per target.
	linkSourceSample = 5
	// siteIssueSample caps the example URLs a site-wide issue lists.
	siteIssueSample = 10
	// anchorMaxRunes caps a stored anchor text.
	anchorMaxRunes = 80
)

// LinkSource is one page that links to a URL, with the link's text.
type LinkSource struct {
	URL    string `json:"url"`
	Anchor string `json:"anchor,omitempty"`
}

// inlinks counts the pages that link to one URL and keeps a few of them.
type inlinks struct {
	pages   int
	sources []LinkSource
}

// siteGraph is what the crawl learns about the site as a whole.
type siteGraph struct {
	// startURL is the normalized page the crawl began at; its host is the
	// site's host.
	startURL  string
	startHost string
	// otherHost is the same site with or without "www.".
	otherHost string
	inlinks   map[string]*inlinks
	// errorPages holds the crawled URLs that answered 4xx or 5xx.
	errorPages map[string]CrawledPageResult
	// redirects maps a crawled URL that redirects within the site to its
	// target: a link to it is a link to the target.
	redirects map[string]string
	// redirectIDs holds the stored row ID of each redirecting URL.
	redirectIDs map[string]string
	// startTitle is the start page's title, to tell the other host serving the
	// same site from a parked page.
	startTitle string
	// jsShell: some page needs JavaScript to show its links, so the crawl
	// cannot know which pages nothing links to.
	jsShell bool
	// unreadPages counts crawled URLs whose links could not be read: the fetch
	// failed, was blocked or rate limited.
	unreadPages int
	// sitemapPages are the crawled, indexable HTML pages listed in a sitemap.
	sitemapPages []CrawledPageResult
	// okHTML counts the crawled, indexable 2xx HTML pages.
	okHTML int
	// withoutHSTS lists HTTPS pages served without an active HSTS header.
	withoutHSTS []string
	hstsChecked int
	// withoutCanonical lists indexable pages that declare no canonical.
	withoutCanonical []string
	// otherHostLinks lists the pages that link to the other host, and
	// otherHostLinkCount how many there are.
	otherHostLinks     []string
	otherHostLinkCount int
}

func newSiteGraph(startURL string) *siteGraph {
	host := hostOf(startURL)
	other := "www." + host
	if strings.HasPrefix(host, "www.") {
		other = strings.TrimPrefix(host, "www.")
	}
	return &siteGraph{
		startURL: startURL, startHost: host, otherHost: other,
		inlinks: map[string]*inlinks{}, errorPages: map[string]CrawledPageResult{}, redirects: map[string]string{},
		redirectIDs: map[string]string{},
	}
}

// onSiteHost rewrites a link to the other host (www or not) onto the start
// host. Both hosts serve one site: crawling both would spend the page limit on
// copies and report every copy as a duplicate. It reports whether it rewrote.
func (g *siteGraph) onSiteHost(target string) (string, bool) {
	parsed, err := url.Parse(target)
	if err != nil || !strings.EqualFold(parsed.Hostname(), g.otherHost) {
		return target, false
	}
	start, err := url.Parse(g.startURL)
	if err != nil {
		return target, false
	}
	parsed.Host = start.Host
	parsed.Scheme = start.Scheme
	return serialize(parsed), true
}

// addPage records one crawled page and its outgoing internal links. It returns
// the internal link targets, normalized and moved onto the start host.
func (g *siteGraph) addPage(page CrawledPageResult) []string {
	if page.StatusCode >= 400 && page.FetchClass != FetchBlocked && page.FetchClass != FetchRateLimited {
		g.errorPages[page.URL] = CrawledPageResult{ID: page.ID, URL: page.URL, StatusCode: page.StatusCode, InSitemap: page.InSitemap}
	}
	if page.StatusCode >= 300 && page.StatusCode < 400 && page.RedirectURL != "" {
		if target, ok := normalizeURL(page.RedirectURL, page.URL); ok {
			target, _ = g.onSiteHost(target)
			g.redirects[page.URL] = target
			g.redirectIDs[page.URL] = page.ID
		}
	}
	if page.FetchClass != FetchOK {
		g.unreadPages++
	}
	if page.JavaScriptShell {
		g.jsShell = true
	}
	if page.URL == g.startURL {
		g.startTitle = page.Title
	}
	okHTML := page.FetchClass == FetchOK && page.StatusCode >= 200 && page.StatusCode < 300 && page.IsHTML
	if okHTML && page.IsIndexable && !page.JavaScriptShell {
		g.okHTML++
		if page.InSitemap && page.URL != g.startURL {
			g.sitemapPages = append(g.sitemapPages, CrawledPageResult{ID: page.ID, URL: page.URL})
		}
		if page.CanonicalURL == "" && page.HeaderCanonicalURL == "" {
			g.withoutCanonical = append(g.withoutCanonical, page.URL)
		}
	}
	if okHTML && strings.HasPrefix(page.URL, "https://") && page.AI.HSTS != nil {
		g.hstsChecked++
		if !*page.AI.HSTS {
			g.withoutHSTS = append(g.withoutHSTS, page.URL)
		}
	}

	targets := make([]string, 0, len(page.Links))
	// addPage runs once per crawled URL, so counting each target once per page
	// counts the linking pages.
	counted := map[string]struct{}{}
	linksOtherHost := false
	for _, link := range page.Links {
		if !link.IsInternal {
			continue
		}
		next, ok := normalizeURL(link.TargetURL, "")
		if !ok {
			continue
		}
		next, rewritten := g.onSiteHost(next)
		linksOtherHost = linksOtherHost || rewritten
		targets = append(targets, next)
		if next == page.URL {
			continue
		}
		if _, done := counted[next]; done {
			continue
		}
		counted[next] = struct{}{}
		entry := g.inlinks[next]
		if entry == nil {
			entry = &inlinks{}
			g.inlinks[next] = entry
		}
		entry.pages++
		if len(entry.sources) < linkSourceSample {
			entry.sources = append(entry.sources, LinkSource{URL: page.URL, Anchor: truncateRunes(strings.TrimSpace(link.Anchor), anchorMaxRunes)})
		}
	}
	if linksOtherHost {
		g.otherHostLinkCount++
		if len(g.otherHostLinks) < siteIssueSample {
			g.otherHostLinks = append(g.otherHostLinks, page.URL)
		}
	}
	return targets
}

// issues turns what the crawl learned into issues. complete says whether the
// crawl visited every page it found: only then can "nothing links here" be
// true.
func (g *siteGraph) issues(complete bool) []DetectedIssue {
	issues := []DetectedIssue{}
	errorURLs := make([]string, 0, len(g.errorPages))
	for pageURL := range g.errorPages {
		errorURLs = append(errorURLs, pageURL)
	}
	slices.Sort(errorURLs)
	for _, pageURL := range errorURLs {
		issues = append(issues, g.errorIssue(g.errorPages[pageURL]))
	}

	issues = append(issues, g.redirectLinkIssues()...)

	// A page that needs JavaScript hides its links from the crawl, so nothing
	// can be called an orphan then.
	if complete && !g.jsShell {
		linkedViaRedirect := map[string]bool{}
		for from, to := range g.redirects {
			if entry := g.inlinks[from]; entry != nil && entry.pages > 0 {
				linkedViaRedirect[to] = true
			}
		}
		for _, page := range g.sitemapPages {
			if entry := g.inlinks[page.URL]; (entry == nil || entry.pages == 0) && !linkedViaRedirect[page.URL] {
				pageID := page.ID
				issues = append(issues, DetectedIssue{IssueType: IssueOrphanPage, PageID: &pageID, PageURL: page.URL, Details: map[string]any{"inSitemap": true}})
			}
		}
	}

	if len(g.withoutHSTS) > 0 {
		issues = append(issues, DetectedIssue{IssueType: IssueMissingHSTS, PageURL: g.startURL, Details: map[string]any{
			"siteWide": true, "pagesWithout": len(g.withoutHSTS), "pagesChecked": g.hstsChecked, "examples": sample(g.withoutHSTS),
		}})
	}
	if len(g.withoutCanonical) > 0 {
		issues = append(issues, DetectedIssue{IssueType: IssueMissingCanonical, PageURL: g.startURL, Details: map[string]any{
			"siteWide": true, "pagesWithout": len(g.withoutCanonical), "pagesChecked": g.okHTML, "examples": sample(g.withoutCanonical),
		}})
	}
	if g.otherHostLinkCount > 0 {
		issues = append(issues, DetectedIssue{IssueType: IssueLinksToOtherHost, PageURL: g.startURL, Details: map[string]any{
			"siteWide": true, "otherHost": g.otherHost, "pages": g.otherHostLinkCount, "examples": g.otherHostLinks,
		}})
	}
	return issues
}

// redirectLinkIssues reports each redirecting URL that the site's own pages
// still link to, with those pages and the address the link should use.
func (g *siteGraph) redirectLinkIssues() []DetectedIssue {
	from := make([]string, 0, len(g.redirects))
	for pageURL := range g.redirects {
		if entry := g.inlinks[pageURL]; entry != nil && entry.pages > 0 {
			from = append(from, pageURL)
		}
	}
	slices.Sort(from)
	issues := make([]DetectedIssue, 0, len(from))
	for _, pageURL := range from {
		entry := g.inlinks[pageURL]
		pageID := g.redirectIDs[pageURL]
		issues = append(issues, DetectedIssue{IssueType: IssueInternalLinkRedirect, PageID: &pageID, PageURL: pageURL, Details: map[string]any{
			"redirectsTo": g.redirects[pageURL], "linkedFrom": entry.sources, "linkCount": entry.pages,
		}})
	}
	return issues
}

// errorIssue reports a URL that answered with an error. When pages of the site
// link to it, the fix is on those pages, so they are named.
func (g *siteGraph) errorIssue(page CrawledPageResult) DetectedIssue {
	details := map[string]any{"statusCode": page.StatusCode}
	if page.InSitemap {
		details["inSitemap"] = true
	}
	issueType := IssueBrokenPage
	if entry := g.inlinks[page.URL]; entry != nil && entry.pages > 0 {
		issueType = IssueBrokenInternalLink
		details["linkedFrom"] = entry.sources
		details["linkCount"] = entry.pages
	}
	if page.StatusCode >= 500 {
		issueType = IssueServerError
	}
	pageID := page.ID
	return DetectedIssue{IssueType: issueType, PageID: &pageID, PageURL: page.URL, Details: details}
}

func sample(urls []string) []string {
	return urls[:min(len(urls), siteIssueSample)]
}

func truncateRunes(value string, limit int) string {
	if utf8.RuneCountInString(value) <= limit {
		return value
	}
	runes := []rune(value)
	return string(runes[:limit]) + "…"
}
