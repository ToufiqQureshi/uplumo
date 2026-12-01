package gsc

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeGoogle stands in for Search Console and counts every call.
type fakeGoogle struct {
	mu            sync.Mutex
	sitemaps      []SitemapStatus
	rows          []SearchRow
	requests      []SearchRequest
	listCalls     int
	queryCalls    int
	inspectCalls  int
	submitCalls   int
	inspectErr    error
	inspectDelay  time.Duration
	inspectResult map[string]any
	submitErr     error
	submitted     []string
}

func (g *fakeGoogle) QuerySearchAnalytics(_ context.Context, _ string, request SearchRequest) ([]SearchRow, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.queryCalls++
	g.requests = append(g.requests, request)
	return g.rows, nil
}

func (g *fakeGoogle) ListSitemaps(context.Context, string) ([]SitemapStatus, bool, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.listCalls++
	return g.sitemaps, false, nil
}

func (g *fakeGoogle) InspectURL(_ context.Context, _, address, _ string) (map[string]any, error) {
	g.mu.Lock()
	g.inspectCalls++
	delay, err, result := g.inspectDelay, g.inspectErr, g.inspectResult
	g.mu.Unlock()
	time.Sleep(delay)
	if err != nil {
		return nil, err
	}
	if result == nil {
		result = map[string]any{"inspectionResultLink": "https://search.google.com/inspect?u=" + address, "indexStatusResult": map[string]any{"verdict": "NEUTRAL", "coverageState": "Crawled - currently not indexed", "lastCrawlTime": "2026-11-20T10:00:00Z", "googleCanonical": address, "userCanonical": address, "robotsTxtState": "ALLOWED", "indexingState": "INDEXING_ALLOWED", "pageFetchState": "SUCCESSFUL"}, "mobileUsabilityResult": map[string]any{"verdict": "PASS"}}
	}
	return result, nil
}

func (g *fakeGoogle) SubmitSitemap(_ context.Context, _, sitemapURL string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.submitCalls++
	g.submitted = append(g.submitted, sitemapURL)
	return g.submitErr
}

func (g *fakeGoogle) counts() (list, query, inspect, submit int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.listCalls, g.queryCalls, g.inspectCalls, g.submitCalls
}

type scopeStub struct{ scope string }

func (s scopeStub) GrantScope(context.Context, string, string) (string, error) { return s.scope, nil }

// siteServer serves sitemap files and counts how often each one is fetched.
type siteServer struct {
	*httptest.Server
	files map[string]string
	hits  atomic.Int64
}

func newSiteServer(t *testing.T, files map[string]string) *siteServer {
	t.Helper()
	site := &siteServer{files: files}
	site.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site.hits.Add(1)
		body, ok := site.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(site.Close)
	return site
}

func (s *siteServer) property() string { return s.URL + "/" }

func urlset(locs ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">`)
	for _, loc := range locs {
		fmt.Fprintf(&b, `<url><loc>%s</loc><image:image><image:loc>%s/img.png</image:loc></image:image></url>`, loc, loc)
	}
	b.WriteString(`</urlset>`)
	return b.String()
}

func sitemapIndex(locs ...string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">`)
	for _, loc := range locs {
		fmt.Fprintf(&b, `<sitemap><loc>%s</loc></sitemap>`, loc)
	}
	b.WriteString(`</sitemapindex>`)
	return b.String()
}

func newIndexingService(site *siteServer, google *fakeGoogle, cache Cache) *Service {
	return &Service{
		Connections: performanceConnectionStub{connection: Connection{SiteURL: site.property(), ConnectedByUserID: "user-1"}},
		NewClient:   func(string, string) SearchClient { return google },
		Now:         func() time.Time { return time.Date(2026, time.November, 27, 12, 0, 0, 0, time.UTC) },
		Cache:       cache,
		SitemapHTTP: site.Client(),
	}
}

func TestGetIndexingJoinsSitemapWithSearchAnalytics(t *testing.T) {
	var base string
	site := newSiteServer(t, nil)
	base = site.URL
	site.files = map[string]string{
		"/sitemap_index.xml": sitemapIndex(base+"/sitemap-a.xml", base+"/sitemap-b.xml", "https://evil.example/sitemap.xml"),
		"/sitemap-a.xml":     urlset(base+"/", base+"/pricing", base+"/blog/one/"),
		// /blog/one/ repeats (different slash) and a foreign address must not count.
		"/sitemap-b.xml": urlset(base+"/blog/one", base+"/blog/two", "https://evil.example/x"),
	}
	google := &fakeGoogle{
		sitemaps: []SitemapStatus{{Path: base + "/sitemap_index.xml", IsIndex: true}},
		rows: []SearchRow{
			{Keys: []string{base + "/"}, Impressions: 120, Clicks: 9},
			{Keys: []string{base + "/blog/one"}, Impressions: 30, Clicks: 1},
			{Keys: []string{base + "/not-in-sitemap"}, Impressions: 500, Clicks: 50},
			{Keys: []string{base + "/blog/two"}, Impressions: 0},
		},
	}
	service := newIndexingService(site, google, newMemoryCache())

	report, err := service.GetIndexing(t.Context(), "org-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts != (IndexingCounts{InSitemap: 4, Seen: 2, NotSeen: 2}) {
		t.Fatalf("counts = %+v, urls = %+v", report.Counts, report.URLs)
	}
	if len(report.URLs) != 4 || report.URLs[0].Seen || report.URLs[1].Seen || !report.URLs[2].Seen || report.URLs[2].Impressions != 120 {
		t.Fatalf("not-seen pages must come first, then seen by impressions: %+v", report.URLs)
	}
	if report.URLs[0].URL != base+"/blog/two" || report.URLs[1].URL != base+"/pricing" {
		t.Fatalf("not-seen order = %s, %s", report.URLs[0].URL, report.URLs[1].URL)
	}
	var foreignSkipped bool
	for _, read := range report.Sitemaps {
		foreignSkipped = foreignSkipped || (read.Path == "https://evil.example/sitemap.xml" && read.Error != "")
	}
	if !foreignSkipped || site.hits.Load() != 3 {
		t.Fatalf("foreign sitemap must be skipped without a fetch: reads=%+v hits=%d", report.Sitemaps, site.hits.Load())
	}
	list, query, inspect, _ := google.counts()
	if list != 1 || query != 1 || inspect != 0 {
		t.Fatalf("google calls list=%d query=%d inspect=%d, want 1/1/0", list, query, inspect)
	}
	request := google.requests[0]
	if len(request.Dimensions) != 1 || request.Dimensions[0] != "page" || request.RowLimit != 25_000 || request.StartDate != "2026-08-25" || request.EndDate != "2026-11-24" || request.Type != "web" {
		t.Fatalf("search analytics request = %+v", request)
	}
	if report.InspectionsLimit != 1800 || report.InspectionsRemaining != 1800 {
		t.Fatalf("allowance = %d of %d", report.InspectionsRemaining, report.InspectionsLimit)
	}

	// Switching tabs again inside the hour reads nothing from Google or the site.
	again, err := service.GetIndexing(t.Context(), "org-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	list, query, _, _ = google.counts()
	if list != 1 || query != 1 || site.hits.Load() != 3 || again.Counts != report.Counts {
		t.Fatalf("cache hit called out: list=%d query=%d hits=%d", list, query, site.hits.Load())
	}
}

func TestGetIndexingWithoutSitemapMakesNoSearchAnalyticsRead(t *testing.T) {
	site := newSiteServer(t, nil)
	google := &fakeGoogle{}
	report, err := newIndexingService(site, google, newMemoryCache()).GetIndexing(t.Context(), "org-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	_, query, _, _ := google.counts()
	if report.SitemapsSubmitted != 0 || len(report.URLs) != 0 || query != 0 || site.hits.Load() != 0 {
		t.Fatalf("report=%+v query=%d hits=%d", report, query, site.hits.Load())
	}
}

func TestGetIndexingCaps(t *testing.T) {
	t.Run("urls stop at 5000", func(t *testing.T) {
		site := newSiteServer(t, nil)
		locs := make([]string, 5100)
		for i := range locs {
			locs[i] = fmt.Sprintf("%s/p/%d", site.URL, i)
		}
		site.files = map[string]string{"/s.xml": urlset(locs...)}
		google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/s.xml"}}}
		report, err := newIndexingService(site, google, nil).GetIndexing(t.Context(), "org-1", "project-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(report.URLs) != 5000 || report.Counts.InSitemap != 5000 || !report.URLsTruncated {
			t.Fatalf("urls=%d counts=%+v truncated=%v", len(report.URLs), report.Counts, report.URLsTruncated)
		}
	})
	t.Run("a file cut before its own pages still says it was cut", func(t *testing.T) {
		site := newSiteServer(t, nil)
		locs := make([]string, 5001)
		for i := range locs {
			locs[i] = fmt.Sprintf("https://elsewhere.example/p/%d", i)
		}
		locs = append(locs, site.URL+"/mine")
		site.files = map[string]string{"/s.xml": urlset(locs...)}
		google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/s.xml"}}}
		report, err := newIndexingService(site, google, nil).GetIndexing(t.Context(), "org-1", "project-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(report.URLs) != 0 || !report.URLsTruncated {
			t.Fatalf("urls=%d truncated=%v", len(report.URLs), report.URLsTruncated)
		}
	})
	t.Run("sitemap files stop at 20", func(t *testing.T) {
		site := newSiteServer(t, nil)
		children := make([]string, 25)
		files := map[string]string{}
		for i := range children {
			children[i] = fmt.Sprintf("%s/c%d.xml", site.URL, i)
			files[fmt.Sprintf("/c%d.xml", i)] = urlset(fmt.Sprintf("%s/page-%d", site.URL, i))
		}
		files["/index.xml"] = sitemapIndex(children...)
		site.files = files
		google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/index.xml"}}}
		report, err := newIndexingService(site, google, nil).GetIndexing(t.Context(), "org-1", "project-1")
		if err != nil {
			t.Fatal(err)
		}
		if site.hits.Load() != 20 || !report.SitemapsTruncated || len(report.URLs) != 19 {
			t.Fatalf("files fetched=%d truncated=%v urls=%d", site.hits.Load(), report.SitemapsTruncated, len(report.URLs))
		}
	})
	t.Run("one file stops at 10 MiB", func(t *testing.T) {
		site := newSiteServer(t, nil)
		site.files = map[string]string{"/big.xml": urlset(site.URL+"/a") + strings.Repeat(" ", maxSitemapBytes+10)}
		google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/big.xml"}}}
		report, err := newIndexingService(site, google, nil).GetIndexing(t.Context(), "org-1", "project-1")
		if err != nil {
			t.Fatal(err)
		}
		if len(report.URLs) != 0 || len(report.Sitemaps) != 1 || !strings.Contains(report.Sitemaps[0].Error, "too large") {
			t.Fatalf("report = %+v", report)
		}
		if _, query, _, _ := google.counts(); query != 0 {
			t.Fatalf("an unreadable sitemap must not cause a Search Analytics read, got %d", query)
		}
	})
}

func TestGetIndexingConcurrentOpenReadsOnce(t *testing.T) {
	site := newSiteServer(t, nil)
	site.files = map[string]string{"/s.xml": urlset(site.URL + "/a")}
	google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/s.xml"}}}
	service := newIndexingService(site, google, newMemoryCache())
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := service.GetIndexing(t.Context(), "org-1", "project-1"); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if list, query, _, _ := google.counts(); list != 1 || query != 1 {
		t.Fatalf("8 simultaneous opens made list=%d query=%d reads", list, query)
	}
}

func TestGetIndexingAttachesCachedInspectionWithoutCallingGoogle(t *testing.T) {
	site := newSiteServer(t, nil)
	site.files = map[string]string{"/s.xml": urlset(site.URL+"/a", site.URL+"/b")}
	google := &fakeGoogle{sitemaps: []SitemapStatus{{Path: site.URL + "/s.xml"}}}
	service := newIndexingService(site, google, newMemoryCache())
	if _, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a"}); err != nil {
		t.Fatal(err)
	}
	report, err := service.GetIndexing(t.Context(), "org-1", "project-1")
	if err != nil {
		t.Fatal(err)
	}
	var inspected, plain int
	for _, item := range report.URLs {
		if item.Inspection != nil {
			inspected++
			if item.URL != site.URL+"/a" || item.Inspection.CoverageState != "Crawled - currently not indexed" {
				t.Fatalf("inspection on wrong row: %+v", item)
			}
		} else {
			plain++
		}
	}
	if _, _, inspect, _ := google.counts(); inspected != 1 || plain != 1 || inspect != 1 || report.InspectionsRemaining != 1799 {
		t.Fatalf("inspected=%d plain=%d google inspections=%d remaining=%d", inspected, plain, inspect, report.InspectionsRemaining)
	}
}

func TestParseSitemap(t *testing.T) {
	var zipped bytes.Buffer
	writer := gzip.NewWriter(&zipped)
	_, _ = writer.Write([]byte(urlset("https://example.test/gz")))
	_ = writer.Close()
	tests := []struct {
		name     string
		body     string
		wantKind string
		want     []string
		wantErr  bool
	}{
		{name: "page address only, not image address", body: urlset("https://example.test/a"), wantKind: "urlset", want: []string{"https://example.test/a"}},
		{name: "index", body: sitemapIndex("https://example.test/s1.xml"), wantKind: "sitemapindex", want: []string{"https://example.test/s1.xml"}},
		{name: "unicode address and spaces", body: `<urlset><url><loc>
		https://example.test/%E0%A4%AE</loc></url><url><loc>https://example.test/ü</loc></url></urlset>`, wantKind: "urlset", want: []string{"https://example.test/%E0%A4%AE", "https://example.test/ü"}},
		{name: "gzip", body: zipped.String(), wantKind: "urlset", want: []string{"https://example.test/gz"}},
		{name: "html page", body: "<html><body>no</body></html>", wantErr: true},
		{name: "empty", body: "", wantErr: true},
		{name: "broken xml", body: "<urlset><url><loc>x</url>", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			kind, locs, _, err := parseSitemap(strings.NewReader(test.body), 100)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err == nil && (kind != test.wantKind || strings.Join(locs, "|") != strings.Join(test.want, "|")) {
				t.Fatalf("kind=%q locs=%q", kind, locs)
			}
		})
	}
}

func TestPropertyMatcher(t *testing.T) {
	tests := []struct {
		site, address  string
		onHost, covers bool
	}{
		{site: "sc-domain:example.com", address: "https://example.com/a", onHost: true, covers: true},
		{site: "sc-domain:example.com", address: "http://blog.example.com/a", onHost: true, covers: true},
		{site: "sc-domain:example.com", address: "https://notexample.com/a"},
		{site: "sc-domain:example.com", address: "https://example.com.evil.test/a"},
		{site: "https://example.com/", address: "https://example.com", onHost: true, covers: true},
		{site: "https://example.com/", address: "https://www.example.com/a", onHost: false},
		{site: "https://example.com/", address: "http://example.com/a", onHost: true, covers: false},
		{site: "https://example.com/blog/", address: "https://example.com/blog/post", onHost: true, covers: true},
		{site: "https://example.com/blog/", address: "https://example.com/shop", onHost: true, covers: false},
		{site: "https://example.com/", address: "https://user:pw@example.com/", onHost: false}, //nolint:gosec // a fixture, not a credential,
		{site: "https://example.com/", address: "javascript:alert(1)", onHost: false},
		{site: "https://example.com/", address: "https://example.com/" + strings.Repeat("a", 2100), onHost: false},
	}
	for _, test := range tests {
		match, ok := newPropertyMatcher(test.site)
		if !ok {
			t.Fatalf("matcher for %q", test.site)
		}
		if got := match.OnHost(test.address); got != test.onHost {
			t.Errorf("%q OnHost(%.40q) = %v", test.site, test.address, got)
		}
		if got := match.Covers(test.address); got != test.covers {
			t.Errorf("%q Covers(%.40q) = %v", test.site, test.address, got)
		}
	}
	if _, ok := newPropertyMatcher("ftp://example.com/"); ok {
		t.Error("ftp property accepted")
	}
	if joinKey("https://Example.com/a/") != joinKey("http://example.com/a") || joinKey("https://example.com/a?x=1") == joinKey("https://example.com/a") {
		t.Error("joinKey must ignore scheme, host case and trailing slash but keep the query")
	}
}
