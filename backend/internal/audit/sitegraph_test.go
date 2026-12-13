package audit

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// shopSite serves one small site on two hosts. The www host answers with the
// same pages instead of redirecting (the root cause of dozens of duplicate
// issues), /contact links to a mistyped email address that 404s, /hidden is
// only in the sitemap, and the server sends no HSTS. robots.txt disallows the
// given paths.
func shopSite(t *testing.T, wwwRedirects bool, disallow ...string) *httptest.Server {
	t.Helper()
	page := func(title, body string) string {
		return `<!doctype html><html lang="en"><head><meta name="viewport" content="width=device-width">
<title>` + title + `</title>
<meta name="description" content="A meta description that is comfortably longer than the minimum length the audit checks for.">
</head><body><h1>` + title + `</h1>` + body + `<p>` + auditFiller + `</p></body></html>`
	}
	pages := map[string]string{
		"/":        page("Home of the example shop online", `<a href="/about">About us</a> <a href="/contact">Contact</a>`),
		"/about":   page("About the example shop and team", `<a href="/">Home</a> <a href="http://www.audit.test/contact">Contact</a>`),
		"/contact": page("Contact the example shop today", `<a href="/">Home</a> <a href="sales@audit.test">Email us</a>`),
		"/hidden":  page("An old landing page nobody links", `<a href="/">Home</a>`),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wwwRedirects && strings.HasPrefix(r.Host, "www.") {
			http.Redirect(w, r, "http://audit.test"+r.URL.Path, http.StatusMovedPermanently) //nolint:gosec // test server: always the fixed test host
			return
		}
		switch r.URL.Path {
		case "/robots.txt":
			rules := "User-agent: *\n"
			for _, path := range disallow {
				rules += "Disallow: " + path + "\n"
			}
			_, _ = w.Write([]byte(rules + "Sitemap: http://audit.test/sitemap.xml\n"))
			return
		case "/sitemap.xml":
			w.Header().Set("Content-Type", "application/xml")
			_, _ = w.Write([]byte(`<?xml version="1.0"?><urlset><url><loc>http://audit.test/</loc></url><url><loc>http://audit.test/hidden</loc></url><url><loc>http://audit.test/about</loc></url></urlset>`))
			return
		}
		body, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func runShopAudit(t *testing.T, server *httptest.Server, maxPages int) (*memoryStore, map[IssueType][]DetectedIssue) {
	t.Helper()
	store := newMemoryStore()
	config := Config{MaxPages: maxPages, LighthouseStrategy: LighthouseNone}
	seedAudit(t, store, config)
	guard := &Guard{
		Resolver: fakeResolver{addrs: map[string][]string{"audit.test": {"93.184.216.34"}, "www.audit.test": {"93.184.216.34"}}},
		Client:   dialAllTo(server),
	}
	runner := NewRunner(RunnerConfig{Repository: store, Guard: guard, Logger: discardLogger()})
	job := JobPayload{AuditID: "audit-1", ProjectID: "proj-1", StartURL: "http://audit.test/", OrganizationID: "org-1", Config: config}
	if err := runner.Run(context.Background(), job); err != nil {
		t.Fatalf("run: %v", err)
	}
	found := map[IssueType][]DetectedIssue{}
	for _, issue := range store.issues["audit-1"] {
		found[issue.IssueType] = append(found[issue.IssueType], issue)
	}
	return store, found
}

func TestCrawlReportsRootCausesOnce(t *testing.T) {
	store, found := runShopAudit(t, shopSite(t, false), 50)

	// The www copy is one root cause, found by asking the other host once.
	if got := found[IssueHostNotRedirected]; len(got) != 1 || got[0].Details["url"] != "http://www.audit.test/" {
		t.Fatalf("host-not-redirected = %+v", got)
	}
	// Links to the www copy are followed on the main host: no page is crawled
	// twice, so nothing is a duplicate of itself.
	for _, page := range store.pages["audit-1"] {
		if strings.Contains(page.URL, "www.") {
			t.Fatalf("crawled the www copy %s", page.URL)
		}
	}
	if len(found[IssueDuplicateTitle])+len(found[IssueDuplicateContent]) != 0 {
		t.Fatalf("duplicates = %+v %+v", found[IssueDuplicateTitle], found[IssueDuplicateContent])
	}
	if got := found[IssueLinksToOtherHost]; len(got) != 1 || got[0].Details["pages"] != 1 {
		t.Fatalf("links-to-other-host = %+v", got)
	}

	// The mistyped address is reported with the page and text that link to it.
	broken := found[IssueBrokenInternalLink]
	if len(broken) != 1 || broken[0].PageURL != "http://audit.test/sales@audit.test" {
		t.Fatalf("broken-internal-link = %+v", broken)
	}
	sources, _ := broken[0].Details["linkedFrom"].([]LinkSource)
	if !slices.Equal(sources, []LinkSource{{URL: "http://audit.test/contact", Anchor: "Email us"}}) || broken[0].Details["linkCount"] != 1 {
		t.Fatalf("linked from = %+v", broken[0].Details)
	}
	if len(found[IssueBrokenPage]) != 0 {
		t.Fatalf("the linked 404 was also reported as a plain broken page: %+v", found[IssueBrokenPage])
	}

	// /hidden is in the sitemap and nothing links to it; /about is linked.
	if got := found[IssueOrphanPage]; len(got) != 1 || got[0].PageURL != "http://audit.test/hidden" || got[0].PageID == nil {
		t.Fatalf("orphan pages = %+v", got)
	}

	// Site-wide settings are one issue, not one per page.
	if got := found[IssueMissingCanonical]; len(got) != 1 || got[0].Details["pagesWithout"] != 4 {
		t.Fatalf("missing-canonical = %+v", got)
	}

	audit, _ := store.GetAuditForProject(context.Background(), "audit-1", "proj-1")
	if audit.CrawlComplete == nil || !*audit.CrawlComplete || audit.PagesTotal != audit.PagesCrawled || audit.PagesCrawled != 5 {
		t.Fatalf("audit = crawled %d, total %d, complete %v; want 5, 5, true", audit.PagesCrawled, audit.PagesTotal, audit.CrawlComplete)
	}
}

func TestCrawlAcceptsAWWWRedirect(t *testing.T) {
	_, found := runShopAudit(t, shopSite(t, true), 50)
	if len(found[IssueHostNotRedirected]) != 0 {
		t.Fatalf("a redirecting www host was reported: %+v", found[IssueHostNotRedirected])
	}
	// The links to it still cost a redirect and are still named.
	if len(found[IssueLinksToOtherHost]) != 1 {
		t.Fatalf("links-to-other-host = %+v", found[IssueLinksToOtherHost])
	}
}

// A crawl stopped by the page limit has not seen every link, so it cannot
// claim a page is an orphan, and it says the site was not fully checked.
func TestCrawlStoppedByTheLimitClaimsNoOrphans(t *testing.T) {
	// Three pages: the home page, /about and /hidden; /contact is never
	// reached, and it might have linked to /hidden.
	store, found := runShopAudit(t, shopSite(t, false), 3)
	if !slices.ContainsFunc(store.pages["audit-1"], func(page CrawledPageResult) bool { return page.URL == "http://audit.test/hidden" }) {
		t.Fatal("the test needs /hidden crawled")
	}
	if len(found[IssueOrphanPage]) != 0 {
		t.Fatalf("orphans from an incomplete crawl: %+v", found[IssueOrphanPage])
	}
	audit, _ := store.GetAuditForProject(context.Background(), "audit-1", "proj-1")
	if audit.CrawlComplete == nil || *audit.CrawlComplete || audit.PagesTotal != 3 {
		t.Fatalf("crawl complete = %v, total = %d; want false, 3", audit.CrawlComplete, audit.PagesTotal)
	}
}

// A page the crawl may not read (here robots.txt) might link to /hidden, so
// the crawl is not complete and names no orphan.
func TestCrawlWithAnUnreadPageClaimsNoOrphans(t *testing.T) {
	store, found := runShopAudit(t, shopSite(t, false, "/contact"), 50)
	if len(found[IssueOrphanPage]) != 0 {
		t.Fatalf("orphans while /contact was unread: %+v", found[IssueOrphanPage])
	}
	audit, _ := store.GetAuditForProject(context.Background(), "audit-1", "proj-1")
	if audit.CrawlComplete == nil || *audit.CrawlComplete {
		t.Fatalf("crawl complete = %v, want false", audit.CrawlComplete)
	}
}

func TestSiteGraphOrphans(t *testing.T) {
	page := func(url string, inSitemap bool, links ...string) CrawledPageResult {
		result := CrawledPageResult{ID: url, URL: url, StatusCode: 200, FetchClass: FetchOK, IsHTML: true, IsIndexable: true, InSitemap: inSitemap, Title: url}
		for _, link := range links {
			result.Links = append(result.Links, PageLink{TargetURL: link, IsInternal: true})
		}
		return result
	}
	orphans := func(graph *siteGraph) []string {
		urls := []string{}
		for _, issue := range graph.issues(true) {
			if issue.IssueType == IssueOrphanPage {
				urls = append(urls, issue.PageURL)
			}
		}
		return urls
	}

	// The menu links to /about, which redirects to the /about/ the sitemap lists.
	graph := newSiteGraph("https://example.com/")
	graph.addPage(page("https://example.com/", false, "https://example.com/about"))
	graph.addPage(CrawledPageResult{ID: "r", URL: "https://example.com/about", StatusCode: 301, FetchClass: FetchOK, RedirectURL: "https://example.com/about/"})
	graph.addPage(page("https://example.com/about/", true))
	graph.addPage(page("https://example.com/lost", true))
	if got := orphans(graph); !slices.Equal(got, []string{"https://example.com/lost"}) {
		t.Fatalf("orphans = %v, want only /lost", got)
	}

	// A page that needs JavaScript hides its links: no page is an orphan.
	shell := page("https://example.com/app", false)
	shell.JavaScriptShell = true
	graph.addPage(shell)
	if got := orphans(graph); len(got) != 0 {
		t.Fatalf("orphans with an app shell = %v", got)
	}
}

func TestSiteGraphReportsHSTSOncePerSite(t *testing.T) {
	graph := newSiteGraph("https://example.com/")
	off, on := false, true
	for i := range 12 {
		hsts := &off
		if i == 0 {
			hsts = &on
		}
		graph.addPage(CrawledPageResult{
			ID: fmt.Sprint(i), URL: fmt.Sprintf("https://example.com/p%d", i), StatusCode: 200, FetchClass: FetchOK,
			IsHTML: true, IsIndexable: true, CanonicalURL: "https://example.com/", AI: AIPageSignals{HSTS: hsts},
		})
	}
	var hsts []DetectedIssue
	for _, issue := range graph.issues(true) {
		if issue.IssueType == IssueMissingHSTS {
			hsts = append(hsts, issue)
		}
	}
	if len(hsts) != 1 || hsts[0].Details["pagesWithout"] != 11 || hsts[0].Details["pagesChecked"] != 12 || len(hsts[0].Details["examples"].([]string)) != siteIssueSample {
		t.Fatalf("hsts = %+v", hsts)
	}
}

func TestProbeSiteHostsHTTPS(t *testing.T) {
	// The two probes run at once.
	var mu sync.Mutex
	asked := []string{}
	fetch := func(_ context.Context, rawURL string) CrawlResult {
		mu.Lock()
		asked = append(asked, rawURL)
		mu.Unlock()
		if strings.HasPrefix(rawURL, "http://") {
			return CrawlResult{CrawledPageResult: CrawledPageResult{StatusCode: 200, FetchClass: FetchOK, IsHTML: true, Title: "Shop"}}
		}
		return CrawlResult{CrawledPageResult: CrawledPageResult{StatusCode: 301, FetchClass: FetchOK, RedirectURL: "https://shop.example/"}}
	}
	issues := probeSiteHosts(context.Background(), fetch, "https://www.shop.example/en/", "shop.example", "Shop")
	slices.Sort(asked)
	if !slices.Equal(asked, []string{"http://www.shop.example/", "https://shop.example/"}) {
		t.Fatalf("asked %v", asked)
	}
	if len(issues) != 1 || issues[0].IssueType != IssueHTTPNotRedirected {
		t.Fatalf("issues = %+v", issues)
	}
	if got := probeSiteHosts(context.Background(), fetch, "https://10.0.0.1/", "www.10.0.0.1", "Shop"); len(got) != 0 {
		t.Fatalf("an IP address has no www host: %+v", got)
	}
	// A parked or default page on the other address is another site.
	if got := probeSiteHosts(context.Background(), fetch, "https://www.shop.example/en/", "shop.example", "Welcome to nginx"); len(got) != 0 {
		t.Fatalf("a page with another title is not a copy of the site: %+v", got)
	}
}

func TestSiteGraphErrorPages(t *testing.T) {
	graph := newSiteGraph("https://example.com/")
	link := func(from, to, anchor string) {
		graph.addPage(CrawledPageResult{ID: from, URL: from, StatusCode: 200, FetchClass: FetchOK, IsHTML: true, IsIndexable: true,
			Links: []PageLink{{TargetURL: to, Anchor: anchor, IsInternal: true}, {TargetURL: to, Anchor: "again", IsInternal: true}}})
	}
	link("https://example.com/", "https://example.com/gone", "Old offer")
	link("https://example.com/blog", "https://www.example.com/down", "Status")
	graph.addPage(CrawledPageResult{ID: "g", URL: "https://example.com/gone", StatusCode: 404, FetchClass: FetchOK})
	graph.addPage(CrawledPageResult{ID: "d", URL: "https://example.com/down", StatusCode: 503, FetchClass: FetchOK})
	graph.addPage(CrawledPageResult{ID: "s", URL: "https://example.com/sitemap-only", StatusCode: 410, FetchClass: FetchOK, InSitemap: true})
	graph.addPage(CrawledPageResult{ID: "b", URL: "https://example.com/blocked", StatusCode: 403, FetchClass: FetchBlocked})

	got := map[string]DetectedIssue{}
	for _, issue := range graph.issues(true) {
		switch issue.IssueType {
		case IssueBrokenInternalLink, IssueBrokenPage, IssueServerError:
			got[issue.PageURL] = issue
		}
	}
	if len(got) != 3 {
		t.Fatalf("error issues = %+v; a page our crawler was blocked from is not broken", got)
	}
	gone := got["https://example.com/gone"]
	if gone.IssueType != IssueBrokenInternalLink || gone.Details["linkCount"] != 1 ||
		!slices.Equal(gone.Details["linkedFrom"].([]LinkSource), []LinkSource{{URL: "https://example.com/", Anchor: "Old offer"}}) {
		t.Fatalf("gone = %+v; one page links to it, counted once", gone)
	}
	if down := got["https://example.com/down"]; down.IssueType != IssueServerError || down.Details["linkCount"] != 1 {
		t.Fatalf("down = %+v; the link to the www address counts for the main one", down)
	}
	if only := got["https://example.com/sitemap-only"]; only.IssueType != IssueBrokenPage || only.Details["inSitemap"] != true {
		t.Fatalf("sitemap-only = %+v", only)
	}
}

// gallerySite links its photos and brochure straight from the menu and still
// links two old addresses that now redirect, like a hotel site after a
// rename. Only /, /rooms-new, /about-us and /contact are web pages.
func gallerySite(t *testing.T, requests *sync.Map) *httptest.Server {
	t.Helper()
	page := func(title, body string) string {
		return `<!doctype html><html lang="en"><head><meta name="viewport" content="width=device-width">
<title>` + title + `</title><meta name="description" content="A meta description that is comfortably longer than the minimum length the audit checks for.">
</head><body><h1>` + title + `</h1>` + body + `<p>` + auditFiller + `</p></body></html>`
	}
	menu := `<a href="/rooms">Rooms</a> <a href="/about">About</a> <a href="/contact">Contact</a>
<a href="/photos/Pool.JPG">Pool</a> <a href="/brochure.pdf?v=2">Brochure</a> <a href="/menu.png">Menu</a>`
	pages := map[string]string{
		"/":          page("Home of the example lake hotel", menu),
		"/rooms-new": page("Rooms at the example lake hotel", menu),
		"/about-us":  page("About the example lake hotel", menu),
		"/contact":   page("Contact the example lake hotel", menu),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests != nil {
			requests.Store(r.URL.Path, true)
		}
		switch r.URL.Path {
		case "/robots.txt", "/sitemap.xml":
			http.NotFound(w, r)
			return
		case "/rooms":
			http.Redirect(w, r, "/rooms-new", http.StatusMovedPermanently)
			return
		case "/about":
			http.Redirect(w, r, "/about-us", http.StatusMovedPermanently)
			return
		}
		body, ok := pages[r.URL.Path]
		if !ok {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("binary"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCrawlSkipsFilesAndFollowsRedirectsWithoutSpendingThePageLimit(t *testing.T) {
	var requests sync.Map
	store, found := runShopAudit(t, gallerySite(t, &requests), 4)

	for _, file := range []string{"/photos/Pool.JPG", "/brochure.pdf", "/menu.png"} {
		if _, fetched := requests.Load(file); fetched {
			t.Errorf("fetched the file %s as a page", file)
		}
	}
	crawled := map[string]bool{}
	for _, page := range store.pages["audit-1"] {
		crawled[strings.TrimPrefix(page.URL, "http://audit.test")] = true
	}
	// The limit of 4 covers the four real pages; the two redirects are saved
	// too but do not use it.
	for _, path := range []string{"/", "/rooms-new", "/about-us", "/contact", "/rooms", "/about"} {
		if !crawled[path] {
			t.Errorf("did not crawl %s; crawled %v", path, crawled)
		}
	}
	audit, _ := store.GetAuditForProject(context.Background(), "audit-1", "proj-1")
	if audit.PagesCrawled != 4 || audit.PagesTotal != 4 {
		t.Fatalf("pages crawled %d, total %d; want 4 (redirects are free)", audit.PagesCrawled, audit.PagesTotal)
	}

	got := found[IssueInternalLinkRedirect]
	if len(got) != 2 {
		t.Fatalf("internal-link-redirect = %+v, want /about and /rooms", got)
	}
	if got[0].PageURL != "http://audit.test/about" || got[0].Details["redirectsTo"] != "http://audit.test/about-us" || got[0].PageID == nil || *got[0].PageID == "" {
		t.Fatalf("first redirect issue = %+v", got[0])
	}
	if got[0].Details["linkCount"] != 4 {
		t.Fatalf("linkCount = %v, want all 4 pages", got[0].Details["linkCount"])
	}
}

func TestCrawlRedirectsStopAtTwiceThePageLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/robots.txt", "/sitemap.xml":
			http.NotFound(w, r)
		case "/":
			w.Header().Set("Content-Type", "text/html")
			links := ""
			for i := range 40 {
				links += fmt.Sprintf(`<a href="/old%d">Old %d</a>`, i, i)
			}
			_, _ = w.Write([]byte(`<html><head><title>Home</title></head><body>` + links + `</body></html>`))
		default:
			// Every old address redirects to another redirect.
			http.Redirect(w, r, r.URL.Path+"x", http.StatusMovedPermanently) //nolint:gosec // test server: a path on the same test host
		}
	}))
	t.Cleanup(server.Close)
	store, _ := runShopAudit(t, server, 10)
	if fetched := len(store.pages["audit-1"]); fetched > 20 {
		t.Fatalf("fetched %d URLs for a 10-page audit; the cap is 20", fetched)
	}
	audit, _ := store.GetAuditForProject(context.Background(), "audit-1", "proj-1")
	if audit.CrawlComplete == nil || *audit.CrawlComplete {
		t.Fatalf("a crawl stopped by the cap claims to be complete")
	}
}
