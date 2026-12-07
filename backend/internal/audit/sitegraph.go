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
// entry per crawled URL plus a few samples each.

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
	seen    map[string]struct{}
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
		inlinks: map[string]*inlinks{}, errorPages: map[string]CrawledPageResult{},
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
		g.errorPages[page.URL] = page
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
		entry := g.inlinks[next]
		if entry == nil {
			entry = &inlinks{seen: map[string]struct{}{}}
			g.inlinks[next] = entry
		}
		if _, counted := entry.seen[page.URL]; counted {
			continue
		}
		entry.seen[page.URL] = struct{}{}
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

	if complete {
		for _, page := range g.sitemapPages {
			if entry := g.inlinks[page.URL]; entry == nil || entry.pages == 0 {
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
