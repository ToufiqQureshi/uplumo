package site

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"html/template"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	planCatalog "github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

func newSite(t *testing.T, publicURL *url.URL) *Site {
	t.Helper()
	s, err := New(publicURL, nil, true)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	return s
}

func TestPricingOffersUplumoAdsOnlyWhenItRuns(t *testing.T) {
	origin := &url.URL{Scheme: "https", Host: "uplumo.com"}
	for _, on := range []bool{false, true} {
		s, err := New(origin, nil, on)
		if err != nil {
			t.Fatal(err)
		}
		page := get(s.ServePricing, "/pricing", nil).Body.String()
		if got := strings.Contains(page, "Uplumo Ads Starter"); got != on {
			t.Errorf("Ads on = %v: pricing shows the Ads tiers = %v", on, got)
		}
	}
}

func get(handler http.HandlerFunc, target string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
	maps.Copy(req.Header, header)
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func TestFormatINR(t *testing.T) {
	tests := map[int]string{
		0:         "₹0",
		7:         "₹7",
		999:       "₹999",
		1000:      "₹1,000",
		1499:      "₹1,499",
		99999:     "₹99,999",
		100000:    "₹1,00,000",
		1234567:   "₹12,34,567",
		12345678:  "₹1,23,45,678",
		123456789: "₹12,34,56,789",
	}
	for rupees, want := range tests {
		if got := formatINR(rupees); got != want {
			t.Errorf("formatINR(%d) = %q, want %q", rupees, got, want)
		}
	}
}

type jsonLDNode struct {
	Type   string `json:"@type"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Logo   string `json:"logo"`
	Offers []struct {
		Name     string `json:"name"`
		Price    string `json:"price"`
		Currency string `json:"priceCurrency"`
	} `json:"offers"`
	MainEntity []struct {
		Name           string `json:"name"`
		AcceptedAnswer struct {
			Text string `json:"text"`
		} `json:"acceptedAnswer"`
	} `json:"mainEntity"`
	ItemListElement []struct {
		Position int    `json:"position"`
		Name     string `json:"name"`
		Item     string `json:"item"`
	} `json:"itemListElement"`
}

type jsonLDDoc struct {
	Context string       `json:"@context"`
	Graph   []jsonLDNode `json:"@graph"`
}

// node returns the graph's only node of type typ, failing when there is not
// exactly one.
func (d jsonLDDoc) node(t *testing.T, typ string) jsonLDNode {
	t.Helper()
	var found []jsonLDNode
	for _, n := range d.Graph {
		if n.Type == typ {
			found = append(found, n)
		}
	}
	if len(found) != 1 {
		t.Fatalf("JSON-LD has %d %s nodes, want 1", len(found), typ)
	}
	return found[0]
}

// has reports whether the graph has a node of type typ.
func (d jsonLDDoc) has(typ string) bool {
	return slices.ContainsFunc(d.Graph, func(n jsonLDNode) bool { return n.Type == typ })
}

var jsonLDBlock = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

func parseJSONLD(t *testing.T, body string) jsonLDDoc {
	t.Helper()
	blocks := jsonLDBlock.FindAllStringSubmatch(body, -1)
	if len(blocks) != 1 {
		t.Fatalf("found %d JSON-LD blocks, want 1", len(blocks))
	}
	var doc jsonLDDoc
	if err := json.Unmarshal([]byte(blocks[0][1]), &doc); err != nil {
		t.Fatalf("JSON-LD %s does not parse: %v", blocks[0][1], err)
	}
	return doc
}

func TestPagesCarryTheirMetadata(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	tests := []struct {
		name      string
		serve     http.HandlerFunc
		canonical string
		cache     string
	}{
		{name: "landing", serve: s.ServeLanding, canonical: "https://uplumo.com/", cache: "no-cache, no-transform"},
		{name: "pricing", serve: s.ServePricing, canonical: "https://uplumo.com/pricing", cache: "public, max-age=300, no-transform"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := get(tt.serve, "/", nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			for header, want := range map[string]string{
				"Content-Type":            "text/html; charset=utf-8",
				"Cache-Control":           tt.cache,
				"Content-Security-Policy": contentSecurityPolicy,
				"X-Content-Type-Options":  "nosniff",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("%s = %q, want %q", header, got, want)
				}
			}

			body := rec.Body.String()
			for _, want := range []string{
				`<html lang="en-IN" data-theme="uplumo">`,
				`<link rel="canonical" href="` + tt.canonical + `">`,
				`<meta property="og:url" content="` + tt.canonical + `">`,
				`<meta property="og:image" content="https://uplumo.com/site/social-card.png?v=` + s.versions["social-card.png"] + `">`,
				`<meta name="twitter:card" content="summary_large_image">`,
				`href="/sign-up"`,
				`<button class="theme-toggle" id="site-theme" type="button"`,
				`src="/site/theme.js?v=` + s.versions["theme.js"] + `"`,
				"₹999",
				"₹2,499",
				"₹4,999",
			} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %s", want)
				}
			}
			for _, tag := range []string{"<title>", `<meta name="description" content="`, `<meta property="og:title" content="`, "<h1>", "<main "} {
				if n := strings.Count(body, tag); n != 1 {
					t.Errorf("page has %d %s, want exactly 1", n, tag)
				}
			}
			if strings.Contains(strings.ToLower(body), "openseo") {
				t.Error("page mentions OpenSEO")
			}

			doc := parseJSONLD(t, body)
			if doc.Context != "https://schema.org" {
				t.Fatalf("JSON-LD = %+v, want a schema.org graph", doc)
			}
			org, app := doc.node(t, "Organization"), doc.node(t, "SoftwareApplication")
			if site := doc.node(t, "WebSite"); site.URL != "https://uplumo.com/" || site.Name != "Uplumo" {
				t.Errorf("WebSite = %+v", site)
			}
			// The page's visible questions are its FAQPage, one for one.
			faq := doc.node(t, "FAQPage").MainEntity
			if n := strings.Count(body, "<summary>"); len(faq) == 0 || len(faq) != n {
				t.Errorf("FAQPage has %d questions, page shows %d", len(faq), n)
			}
			if org.Type != "Organization" || org.URL != "https://uplumo.com/" || org.Logo != "https://uplumo.com/site/logo.svg" {
				t.Errorf("Organization = %+v", org)
			}
			if app.Type != "SoftwareApplication" || app.Name != "Uplumo" || len(app.Offers) != 4 {
				t.Fatalf("SoftwareApplication = %+v", app)
			}
			for i, want := range []string{"0", "999", "2499", "4999"} {
				if o := app.Offers[i]; o.Price != want || o.Currency != "INR" {
					t.Errorf("offer %d = %+v, want %s INR", i, o, want)
				}
			}
		})
	}
}

// Pages served to every visitor carry no visible prices, so their plan
// offers are in US dollars, the global currency, never rupees alone.
func TestSharedPagesDescribePlansInDollars(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	pages := map[string]*httptest.ResponseRecorder{"/blog": get(s.ServeBlog, "/blog", nil)}
	for _, path := range InfoPaths() {
		pages[path] = get(s.ServeInfo, path, nil)
	}
	want := plansFor(planCatalog.USD)
	for path, rec := range pages {
		offers := parseJSONLD(t, rec.Body.String()).node(t, "SoftwareApplication").Offers
		if len(offers) != len(want) {
			t.Fatalf("%s has %d offers, want %d", path, len(offers), len(want))
		}
		for i, o := range offers {
			if o.Currency != "USD" || o.Price != strconv.Itoa(want[i].Amount) {
				t.Errorf("%s offer %d = %+v, want %d USD from the plan catalog", path, i, o, want[i].Amount)
			}
		}
	}
}

// The public URL comes from configuration, but it reaches HTML attributes
// and a script block, so it must not be able to break out of either.
func TestPagesEscapeThePublicURL(t *testing.T) {
	hostile := &url.URL{Scheme: "https", Host: `x"><script>alert(1)</script>`}
	s := newSite(t, hostile)
	body := get(s.ServeLanding, "/", nil).Body.String()

	if strings.Contains(body, "<script>alert(1)") {
		t.Fatal("the public URL was written into the page unescaped")
	}
	if !strings.Contains(body, `<link rel="canonical" href="https://x%22%3e%3cscript%3ealert%281%29%3c%2Fscript%3e/">`) {
		t.Errorf("canonical link is not URL-escaped:\n%s", body[:strings.Index(body, "<style>")])
	}
	org := parseJSONLD(t, body).Graph[0]
	if want := hostile.String() + "/"; org.URL != want {
		t.Errorf("JSON-LD url = %q, want %q intact", org.URL, want)
	}
}

func TestPagesAnswerConditionalRequests(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	etag := get(s.ServePricing, "/pricing", nil).Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if rec := get(s.ServePricing, "/pricing", http.Header{"If-None-Match": {etag}}); rec.Code != http.StatusNotModified {
		t.Errorf("status with a matching ETag = %d, want 304", rec.Code)
	}
	if other := get(s.ServeLanding, "/", nil).Header().Get("ETag"); other == etag {
		t.Error("landing and pricing share an ETag")
	}
}

var assetURL = regexp.MustCompile(`/site/[^"?]+\?v=[0-9a-f]+`)

// Every asset a page references must be servable at that URL and cacheable
// for good; any other version of the URL must be revalidated.
func TestAssets(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	page := get(s.ServeLanding, "/", nil).Body.String() + get(s.ServePricing, "/pricing", nil).Body.String()
	refs := assetURL.FindAllString(page, -1)
	videos := 0
	if len(refs) < 3 {
		t.Fatalf("pages reference %d assets, want the logo, the font and the social card", len(refs))
	}
	wantType := map[string]string{".svg": "image/svg+xml", ".png": "image/png", ".woff2": "font/woff2", ".js": "text/javascript; charset=utf-8", ".mp4": "video/mp4", ".webp": "image/webp"}
	for _, ref := range refs {
		rec := get(s.ServeAsset, ref, nil)
		ext := ref[strings.LastIndex(ref, "."):strings.Index(ref, "?")]
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Errorf("%s: status = %d, %d bytes", ref, rec.Code, rec.Body.Len())
		}
		if got := rec.Header().Get("Content-Type"); got != wantType[ext] {
			t.Errorf("%s: Content-Type = %q, want %q", ref, got, wantType[ext])
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("%s: Cache-Control = %q", ref, got)
		}
		// Safari plays a video only when the server answers byte ranges.
		if ext == ".mp4" {
			videos++
			part := get(s.ServeAsset, ref, http.Header{"Range": {"bytes=0-1"}})
			if part.Code != http.StatusPartialContent || part.Body.Len() != 2 {
				t.Errorf("%s: range request = %d, %d bytes", ref, part.Code, part.Body.Len())
			}
		}
	}
	if !strings.Contains(contentSecurityPolicy, "media-src 'self'") {
		t.Error("the page policy blocks the tour video")
	}
	if !strings.Contains(page, `poster="/site/product/tour-poster.webp?v=`) {
		t.Error("the tour video has no poster, so a phone that blocks autoplay shows a black box")
	}
	if videos != 2 {
		t.Errorf("landing references %d tour videos, want the wide and the tall one", videos)
	}

	stale := get(s.ServeAsset, "/site/logo.svg?v=0000000000000000", nil)
	if stale.Code != http.StatusOK || stale.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("stale version: status %d, Cache-Control %q; want 200 and no-cache", stale.Code, stale.Header().Get("Cache-Control"))
	}
	etag := stale.Header().Get("ETag")
	if rec := get(s.ServeAsset, "/site/logo.svg", http.Header{"If-None-Match": {etag}}); rec.Code != http.StatusNotModified {
		t.Errorf("revalidation with ETag %s: status = %d, want 304", etag, rec.Code)
	}

	for _, target := range []string{"/site/", "/site/missing.css", "/site/static/logo.svg", "/site/../site.go", "/site/LOGO.SVG"} {
		if rec := get(s.ServeAsset, target, nil); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status = %d, want 404", target, rec.Code)
		}
	}
}

func TestInfoPages(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	paths := InfoPaths()
	if len(paths) == 0 {
		t.Fatal("InfoPaths() is empty")
	}
	for _, path := range paths {
		t.Run(path, func(t *testing.T) {
			rec := get(s.ServeInfo, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if got := rec.Header().Get("Content-Security-Policy"); got != contentSecurityPolicy {
				t.Errorf("Content-Security-Policy = %q", got)
			}
			// Without no-transform Cloudflare rewrites the support address
			// into a placeholder that only a script can decode.
			if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "no-transform") {
				t.Errorf("Cache-Control = %q, want no-transform", got)
			}
			body := rec.Body.String()
			for _, want := range []string{
				`<link rel="canonical" href="https://uplumo.com` + path + `">`,
				`<footer>`,
				`href="/terms"`, `href="/privacy"`, `href="/refunds"`, `href="/about"`, `href="/contact"`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %s", want)
				}
			}
			for _, tag := range []string{"<title>", "<h1>", "<main ", "</main>"} {
				if n := strings.Count(body, tag); n != 1 {
					t.Errorf("page has %d %s, want exactly 1", n, tag)
				}
			}
		})
	}

	if rec := get(s.ServeInfo, "/no-such-page", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown path: status = %d, want 404", rec.Code)
	}
}

// Every link a public page carries must lead somewhere: another public page,
// an app route the SPA owns, an asset, a mail address or a named outside page.
func TestPagesHaveNoDeadLinks(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	known := map[string]bool{"/": true, "/pricing": true, "/blog": true, "/sign-in": true, "/sign-up": true}
	blogSourceHosts := map[string]bool{
		"developers.google.com": true,
		"developers.openai.com": true,
		"ads.openai.com":        true,
		"chatgpt.com":           true,
		"help.openai.com":       true,
		"openai.com":            true,
		"support.claude.com":    true,
		"support.google.com":    true,
		"www.google.com":        true,
		"www.indexnow.org":      true,
		"www.reddit.com":        true,
		"www.w3.org":            true,
		"www.semrush.com":       true,
		"ahrefs.com":            true,
		"help.ahrefs.com":       true,
		"peec.ai":               true,
		"docs.tryprofound.com":  true,
		"docs.perplexity.ai":    true,
		"blogs.bing.com":        true,
		"ubersuggest.com":       true,
		"otterly.ai":            true,
		"athenahq.ai":           true,
		"scrunch.com":           true,
		"higoodie.com":          true,
		"rankscale.ai":          true,
		"seranking.com":         true,
		"www.airops.com":        true,
		"www.hubspot.com":       true,
		"www.tryprofound.com":   true,
		"moz.com":               true,

		"www.bing.com":            true,
		"www.brightlocal.com":     true,
		"www.screamingfrog.co.uk": true,
		"search.google.com":       true,
		"agencyanalytics.com":     true,
		"dashthis.com":            true,
		"llmstxt.org":             true,
		"lookerstudio.google.com": true,
		"mangools.com":            true,
		"nightwatch.io":           true,
		"support.apple.com":       true,
		"whatagraph.com":          true,
		"www.accuranker.com":      true,
		"www.spyfu.com":           true,
		"www.swydo.com":           true,
	}
	// The privacy policy must point at Google's own policy and at the page
	// where a user removes our access. Any other outside link is a mistake.
	known["https://developers.google.com/terms/api-services-user-data-policy"] = true
	known["https://myaccount.google.com/permissions"] = true
	// The footer links Uplumo's own Product Hunt profile.
	known[productHuntURL] = true
	pages := map[string]http.HandlerFunc{"/": s.ServeLanding, "/pricing": s.ServePricing, "/blog": s.ServeBlog}
	for _, path := range InfoPaths() {
		known[path] = true
		pages[path] = s.ServeInfo
	}
	for slug := range s.posts {
		known["/blog/"+slug] = true
		pages["/blog/"+slug] = func(w http.ResponseWriter, r *http.Request) {
			r.SetPathValue("slug", slug)
			s.ServeBlogPost(w, r)
		}
	}
	href := regexp.MustCompile(`(?:href|src)="([^"]*)"`)
	for path, serve := range pages {
		for _, m := range href.FindAllStringSubmatch(get(serve, path, nil).Body.String(), -1) {
			link := m[1]
			switch {
			case strings.HasPrefix(link, AssetsPrefix):
				file, _, _ := strings.Cut(strings.TrimPrefix(link, AssetsPrefix), "?")
				if _, ok := s.versions[file]; !ok {
					t.Errorf("%s uses %q, which is not an embedded asset", path, link)
				}
			case strings.HasPrefix(link, "mailto:"+SupportEmail), strings.HasPrefix(link, "#"),
				strings.HasPrefix(link, "https://uplumo.com/"):
			case strings.HasPrefix(path, "/blog/") && isAllowedBlogSource(link, blogSourceHosts):
			case !known[link]:
				t.Errorf("%s links to %q, which no page serves", path, link)
			}
		}
	}
}

func isAllowedBlogSource(link string, allowedHosts map[string]bool) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && allowedHosts[u.Host]
}

func TestRobotsAndSitemap(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})

	robots := get(s.ServeRobots, "/robots.txt", nil)
	if ct := robots.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("robots Content-Type = %q", ct)
	}
	for _, want := range []string{"User-agent: *\n", "Allow: /\n", "Disallow: /api/\n", "Sitemap: https://uplumo.com/sitemap.xml\n"} {
		if !strings.Contains(robots.Body.String(), want) {
			t.Errorf("robots.txt lacks %q", want)
		}
	}
	// Every named crawler shares the one group, so none is left without the
	// Allow rule or the /api/ block, and none gets its own Disallow: /.
	body := robots.Body.String()
	for _, agent := range []string{"GPTBot", "OAI-SearchBot", "ChatGPT-User", "ClaudeBot", "Claude-SearchBot", "PerplexityBot", "Google-Extended", "Googlebot", "Bingbot", "Applebot-Extended"} {
		if !strings.Contains(body, "User-agent: "+agent+"\n") {
			t.Errorf("robots.txt lacks crawler %q", agent)
		}
	}
	if strings.Contains(body, "Disallow: /\n") {
		t.Error("robots.txt blocks the whole site")
	}
	if n := strings.Count(body, "Allow: /\n"); n != 1 {
		t.Errorf("robots.txt has %d Allow groups, want 1 shared group", n)
	}

	sitemap := get(s.ServeSitemap, "/sitemap.xml", nil)
	var doc struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(sitemap.Body.Bytes(), &doc); err != nil {
		t.Fatalf("sitemap.xml does not parse: %v", err)
	}
	got := map[string]bool{}
	for _, u := range doc.URLs {
		got[u.Loc] = true
	}
	want := append([]string{"/", "/pricing"}, InfoPaths()...)
	if len(s.posts) > 0 {
		want = append(want, "/blog")
	}
	for slug := range s.posts {
		want = append(want, "/blog/"+slug)
	}
	if len(got) != len(want) {
		t.Errorf("sitemap has %d URLs, want %d", len(got), len(want))
	}
	for _, path := range want {
		if !got["https://uplumo.com"+path] {
			t.Errorf("sitemap lacks %s", path)
		}
	}

	// The signed-in app is kept out, and no rule may catch a sitemap page.
	for _, rule := range []string{"Disallow: /p/\n", "Disallow: /settings\n", "Disallow: /billing\n", "Disallow: /ai$\n"} {
		if !strings.Contains(body, rule) {
			t.Errorf("robots.txt lacks %q", rule)
		}
	}
	for _, path := range want {
		for _, line := range strings.Split(body, "\n") {
			rule, ok := strings.CutPrefix(line, "Disallow: ")
			exact, isExact := strings.CutSuffix(rule, "$")
			if ok && ((isExact && path == exact) || (!isExact && strings.HasPrefix(path, rule))) {
				t.Errorf("robots.txt rule %q blocks public page %s", line, path)
			}
		}
	}

	// Every post lists its cover, which must be served, and the blog index
	// carries the newest post date.
	var images struct {
		URLs []struct {
			Loc     string `xml:"loc"`
			LastMod string `xml:"lastmod"`
			Image   string `xml:"image>loc"`
		} `xml:"url"`
	}
	if err := xml.Unmarshal(sitemap.Body.Bytes(), &images); err != nil {
		t.Fatal(err)
	}
	newest := ""
	for _, u := range images.URLs {
		if !strings.HasPrefix(u.Loc, "https://uplumo.com/blog/") {
			continue
		}
		newest = max(newest, u.LastMod)
		path := strings.TrimPrefix(u.Image, "https://uplumo.com")
		if u.Image == "" || get(s.ServeAsset, path, nil).Code != http.StatusOK {
			t.Errorf("%s image %q is missing or not served", u.Loc, u.Image)
		}
	}
	for _, u := range images.URLs {
		if u.Loc == "https://uplumo.com/blog" && u.LastMod != newest {
			t.Errorf("blog index lastmod = %q, want newest post %q", u.LastMod, newest)
		}
	}
}

func TestPricingPageShowsWhatThePlanCatalogEnforces(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	rec := httptest.NewRecorder()
	s.ServePricing(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/pricing", nil))
	body := rec.Body.String()
	for _, want := range []string{
		"<th scope=\"row\">Websites</th><td>1</td><td>1</td><td>3</td><td>10</td>",
		"<th scope=\"row\">Team members</th><td>1</td><td>1</td><td>3</td><td>5</td>",
		"<th scope=\"row\">Monthly credits</th><td>0</td><td>4,000</td><td>10,000</td><td>15,000</td>",
		"<th scope=\"row\">Rank tracking</th><td>—</td><td>50 keywords, weekly checks</td><td>200 keywords, weekly checks</td><td>400 keywords, weekly checks</td>",
		"<th scope=\"row\">Rank check depth</th><td>—</td><td>Top 30</td><td>Top 40</td><td>Top 40</td>",
		"<th scope=\"row\">Keyword research and SERP analysis</th><td>—</td><td>Included</td><td>Included</td><td>Included</td>",
		"<th scope=\"row\">AI Visibility</th><td>—</td><td>—</td><td>Included</td><td>Included</td>",
		"<th scope=\"row\">White-label reports</th><td>—</td><td>—</td><td>—</td><td>Included</td>",
		"<th scope=\"row\">Buy extra credits</th><td>—</td><td>—</td><td>Included</td><td>Included</td>",
		"<th scope=\"row\">Add more websites</th><td>—</td><td>Included</td><td>Included</td><td>Included</td>",
		"<th scope=\"row\">Monthly price</th><td>Free</td><td>₹999</td><td>₹2,499</td><td>₹4,999</td>",
		"<th scope=\"row\">5,000 credits</th><td>₹1,499</td><td>On Pro and Business</td>",
		"<th scope=\"row\">15,000 credits</th><td>₹3,999</td><td>On Pro and Business</td>",
		"<th scope=\"row\">1 more website</th><td>₹999</td><td>On Basic, Pro and Business</td>",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("pricing page lacks the row %s", want)
		}
	}
	// Each card shows its headline numbers and only what it adds to the plan
	// below (owner, 14 Dec 2026: a full list per card is boring); the
	// comparison table lists every feature.
	stat := func(value, label string) string { return "<div><dt>" + label + "</dt><dd>" + value + "</dd></div>" }
	for _, tc := range []struct {
		plan         string
		want, absent []string
	}{
		{"Free", []string{"No paid credits", stat("1", "website"), "What you get", "<strong>Uplumo Analytics with AI traffic detection</strong>", "<strong>Starter site audit</strong><span>Up to 50 pages"}, []string{"Everything in", "Add-ons:", "Rank tracking"}},
		{"Basic", []string{"4,000 credits / month", stat("1", "website"), stat("1", "team member"), stat("50", "tracked keywords"), "Everything in Free, plus", "<strong>Rank tracking for 50 keywords</strong><span>Checked weekly down to the top 30. See your position, who ranks above you, the competitor sites that beat you most", "<strong>2 weekly SEO opportunities per website</strong>", "<strong>Full site audit</strong><span>Up to 10,000 pages", "<strong>Keyword research and SERP analysis</strong>", "<strong>Publish articles to WordPress</strong>", "<strong>" + planCatalog.FixItHighlight + "</strong>", "Add more websites for ₹999 a month each", "Add GrowMy, your AI SEO analyst, for ₹5,499 per 30 days"}, []string{"Uplumo Analytics with AI traffic detection", "Backlink research"}},
		{"Pro", []string{"10,000 credits / month", stat("3", "websites"), stat("3", "team members"), stat("200", "tracked keywords"), "Everything in Basic, plus", "<strong>Rank tracking for 200 keywords</strong><span>Checked weekly down to the top 40.", "<strong>5 weekly SEO opportunities per website</strong>", "<strong>Backlink research</strong><span>Referring domains, new and lost links, top pages and spam score, for your site or any competitor", "<strong>AI Visibility</strong><span>Track up to 30 questions and 5 competitors", "Extra credit packs"}, []string{"Publish articles to WordPress", "Keyword research and SERP analysis", "White-label"}},
		{"Business", []string{"15,000 credits / month", stat("10", "websites"), stat("5", "team members"), stat("400", "tracked keywords"), "Everything in Pro, plus", "<strong>Rank tracking for 400 keywords</strong>", "<strong>10 weekly SEO opportunities per website</strong>", "<strong>White-label reports</strong><span>Client reports under your own name, logo and colours.", "Add more websites for ₹999 a month each"}, []string{"Backlink research", "AI Visibility</strong>"}},
	} {
		start := strings.Index(body, `<h3 id="plan-`+tc.plan+`">`)
		if start < 0 {
			t.Errorf("pricing page lacks %s card", tc.plan)
			continue
		}
		end := strings.Index(body[start:], "</article>")
		if end < 0 {
			t.Errorf("pricing page has no end to %s card", tc.plan)
			continue
		}
		card := body[start : start+end]
		for _, want := range tc.want {
			if !strings.Contains(card, want) {
				t.Errorf("%s card lacks %q", tc.plan, want)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(card, absent) {
				t.Errorf("%s card repeats %q", tc.plan, absent)
			}
		}
	}
	for _, row := range []string{planCatalog.FixItHighlight, "Local Visibility on Google Maps", "Weekly SEO opportunities per website", "Backlink and competitor research", "White-label reports"} {
		if !strings.Contains(body, `<th scope="row">`+row+`</th>`) {
			t.Errorf("comparison table lacks %q", row)
		}
	}
}

// The site carries no personal name, phone number or address of the owner;
// the owner asked for that.
func TestPublicPagesCarryNoPersonalContactDetails(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	pages := map[string]http.HandlerFunc{"/": s.ServeLanding, "/pricing": s.ServePricing, "/blog": s.ServeBlog}
	for _, path := range InfoPaths() {
		pages[path] = s.ServeInfo
	}
	for path, serve := range pages {
		body := get(serve, path, nil).Body.String()
		for _, banned := range []string{"Toufiq", "Qureshi", "+91", "96654", "operated by", "<h2>Phone</h2>", "<h2>Post</h2>"} {
			if strings.Contains(body, banned) {
				t.Errorf("%s contains %q", path, banned)
			}
		}
	}
}

// Prevent sales copy from turning observable signals into unsupported promises.
func TestPublicPagesKeepMeasurementClaimsHonest(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	pages := map[string]http.HandlerFunc{"/": s.ServeLanding, "/pricing": s.ServePricing}
	for _, path := range InfoPaths() {
		pages[path] = s.ServeInfo
	}
	for path, serve := range pages {
		t.Run(path, func(t *testing.T) {
			body := get(serve, path, nil).Body.String()
			for _, claim := range []string{
				"Most picked",
				"Most AI traffic shows up as",
				"Most visits from ChatGPT",
				"tells you which assistant sent each visitor",
				"no row caps on our own data",
			} {
				if strings.Contains(body, claim) {
					t.Errorf("public page repeats unsupported claim %q", claim)
				}
			}
		})
	}
	body := get(s.ServeLanding, "/", nil).Body.String()
	if !strings.Contains(body, "Without an identifying referrer or tag") {
		t.Error("AI traffic explanation must disclose missing attribution")
	}
}

func TestPricesFollowTheVisitorsCountry(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	page := func(handler http.HandlerFunc, target string) *httptest.ResponseRecorder {
		return get(handler, target, nil)
	}
	usd := []string{
		"<th scope=\"row\">Monthly price</th><td>Free</td><td>$15</td><td>$39</td><td>$69</td>",
		"<th scope=\"row\">5,000 credits</th><td>$19 &#43; tax</td>",
		"<th scope=\"row\">15,000 credits</th><td>$59 &#43; tax</td>",
		"<th scope=\"row\">1 more website</th><td>$12 &#43; tax</td>",
		"Add more websites for $12 a month each",
		"Add GrowMy, your AI SEO analyst, for $69 &#43; tax per 30 days",
		"<th scope=\"row\">GrowMy, AI SEO analyst (30 days)</th><td>$69 &#43; tax</td>",
		"in US dollars, plus the sales tax or VAT of your country, which our reseller Paddle adds at checkout. In India, plans are priced and billed in Indian rupees",
		"/month &#43; tax",
		`"priceCurrency":"USD"`,
	}
	inr := []string{
		"<th scope=\"row\">Monthly price</th><td>Free</td><td>₹999</td><td>₹2,499</td><td>₹4,999</td>",
		"Add more websites for ₹999 a month each",
		"Add GrowMy, your AI SEO analyst, for ₹5,499 per 30 days",
		"in Indian rupees. Outside India, plans are priced and billed in US dollars",
		`"priceCurrency":"INR"`,
	}
	expect := func(t *testing.T, rec *httptest.ResponseRecorder, want, notWant []string) {
		t.Helper()
		body := rec.Body.String()
		for _, w := range want {
			if !strings.Contains(body, w) {
				t.Errorf("page lacks %q", w)
			}
		}
		for _, w := range notWant {
			if strings.Contains(body, w) {
				t.Errorf("page shows %q from the other currency", w)
			}
		}
	}

	// Until checkout bills in dollars, everyone sees rupees, cached as before.
	rec := page(s.ServePricing, "/pricing")
	expect(t, rec, inr, usd)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=300, no-transform" {
		t.Errorf("rupee-only pricing Cache-Control = %q", got)
	}

	country := "US"
	s.ShowUSD(func(*http.Request) string { return country })
	for _, tc := range []struct {
		country       string
		want, notWant []string
	}{
		{"US", usd, inr},
		{"GB", usd, inr},
		{"IN", inr, usd},
		{"", inr, usd},
	} {
		t.Run(tc.country, func(t *testing.T) {
			country = tc.country
			rec := page(s.ServePricing, "/pricing")
			expect(t, rec, tc.want, tc.notWant)
			// A shared cache must never hand one country's prices to another.
			if got := rec.Header().Get("Cache-Control"); got != "private, max-age=300, no-transform" {
				t.Errorf("pricing Cache-Control = %q, want private", got)
			}
			landing := page(s.ServeLanding, "/")
			expect(t, landing, tc.want[len(tc.want)-1:], tc.notWant[len(tc.notWant)-1:])
			if got := landing.Header().Get("Cache-Control"); got != "private, no-cache, no-transform" {
				t.Errorf("landing Cache-Control = %q, want private", got)
			}
		})
	}
}

func TestPricingPaymentFAQMatchesCurrency(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	for _, tc := range []struct {
		country string
		answer  string
	}{
		{"US", "Outside India, you pay in US dollars through Paddle. Paddle adds any applicable sales tax or VAT at checkout."},
		{"IN", "Through Razorpay with UPI, cards or netbanking. Prices are in Indian rupees. Customers outside India pay in US dollars."},
	} {
		t.Run(tc.country, func(t *testing.T) {
			s.ShowUSD(func(*http.Request) string { return tc.country })
			body := get(s.ServePricing, "/pricing", nil).Body.String()
			// Remove the JSON-LD before checking what customers see on the page.
			visible := jsonLDBlock.ReplaceAllString(body, "")
			if !strings.Contains(visible, tc.answer) {
				t.Errorf("visible pricing FAQ lacks %q", tc.answer)
			}
			faq := parseJSONLD(t, body).node(t, "FAQPage")
			for _, entry := range faq.MainEntity {
				if entry.Name == "How do I pay?" {
					if got := entry.AcceptedAnswer.Text; got != tc.answer {
						t.Errorf("structured payment answer = %q, want %q", got, tc.answer)
					}
					return
				}
			}
			t.Error("structured FAQ lacks the payment question")
		})
	}
}

func TestFormatMoney(t *testing.T) {
	for _, tc := range []struct {
		amount   int64
		currency string
		want     string
	}{
		{0, "USD", "$0"}, {15, "USD", "$15"}, {1000, "USD", "$1,000"}, {1234567, "USD", "$1,234,567"},
		{999, "INR", "₹999"}, {100000, "INR", "₹1,00,000"},
	} {
		if got := formatMoney(tc.amount, tc.currency); got != tc.want {
			t.Errorf("formatMoney(%d, %s) = %q, want %q", tc.amount, tc.currency, got, tc.want)
		}
	}
}

// A product page answers its questions on the page and repeats exactly those
// questions as FAQPage data, under a Home > page breadcrumb. Policy pages
// carry neither FAQ nor product questions.
func TestProductPagesAnswerTheirQuestions(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	products := 0
	for _, p := range infoPages {
		t.Run(p.path, func(t *testing.T) {
			body := get(s.ServeInfo, p.path, nil).Body.String()
			doc := parseJSONLD(t, body)
			crumbs := doc.node(t, "BreadcrumbList").ItemListElement
			if len(crumbs) != 2 || crumbs[0].Item != "https://uplumo.com/" || crumbs[1].Item != "https://uplumo.com"+p.path || crumbs[1].Name != pageName(p.title) {
				t.Errorf("breadcrumb = %+v", crumbs)
			}
			if !p.product {
				if doc.has("FAQPage") || strings.Contains(body, "<summary>") {
					t.Error("policy page carries FAQ questions")
				}
				return
			}
			products++
			faq := doc.node(t, "FAQPage").MainEntity
			if len(faq) < 4 || len(faq) != len(p.faq) {
				t.Fatalf("FAQPage has %d questions, want the page's %d (at least 4)", len(faq), len(p.faq))
			}
			if n := strings.Count(body, "<summary>"); n != len(faq) {
				t.Errorf("page shows %d questions, FAQPage has %d", n, len(faq))
			}
			for i, qa := range faq {
				if qa.Name != p.faq[i].Question || qa.AcceptedAnswer.Text != p.faq[i].Answer || qa.AcceptedAnswer.Text == "" {
					t.Errorf("question %d = %+v, want %+v", i, qa, p.faq[i])
				}
				if !strings.Contains(body, "<summary>"+template.HTMLEscapeString(qa.Name)+"</summary>") {
					t.Errorf("page does not show question %q", qa.Name)
				}
			}
			if !strings.Contains(body, `href="`+p.path+`"`) {
				t.Errorf("footer does not link to %s", p.path)
			}
		})
	}
	if products < 8 {
		t.Errorf("%d product pages, want at least 8", products)
	}
}

// A page that says which plans include a feature names exactly the plans the
// feature check allows.
func TestPlansWithFollowsTheCatalog(t *testing.T) {
	for _, feature := range []planCatalog.Feature{planCatalog.AIVisibility, planCatalog.WhiteLabel, planCatalog.Keywords, planCatalog.LocalVisibility, planCatalog.FullAudit} {
		got := plansWith(feature)
		for _, plan := range planCatalog.Catalog() {
			if named := strings.Contains(got, plan.Name); named != plan.Allows(feature) {
				t.Errorf("plansWith(%s) = %q: names %s = %v, plan allows it = %v", feature, got, plan.Name, named, plan.Allows(feature))
			}
		}
	}
	if got := plansWith("no_such_feature"); got != "" {
		t.Errorf("plansWith(unknown) = %q, want empty", got)
	}
}

func TestLLMsTxt(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	rec := get(s.ServeLLMs, "/llms.txt", nil)
	if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	if !strings.HasPrefix(body, "# Uplumo\n\n> "+organizationDescription+"\n") {
		t.Errorf("llms.txt starts %.120q, want the heading and summary", body)
	}
	product, optional := strings.Index(body, "## Product\n"), strings.Index(body, "## Optional\n")
	if product < 0 || optional < product {
		t.Fatalf("llms.txt sections out of order: Product at %d, Optional at %d", product, optional)
	}
	for _, p := range infoPages {
		link := "](https://uplumo.com" + p.path + "): " + p.description + "\n"
		at := strings.Index(body, link)
		if at < 0 {
			t.Errorf("llms.txt lacks %s", p.path)
			continue
		}
		if p.product != (at < optional) {
			t.Errorf("%s is in the wrong section", p.path)
		}
	}
	// Until checkout bills in dollars, no dollar price shows.
	for _, plan := range planCatalog.Catalog() {
		want := "- " + plan.Name + ": " + formatMoney(int64(plan.Price(planCatalog.INR)), planCatalog.INR) + " a month. "
		if !strings.Contains(body, want) {
			t.Errorf("llms.txt lacks plan line %q", want)
		}
	}
	if strings.Contains(body, "$") {
		t.Error("llms.txt shows a dollar price before USD billing is on")
	}
	s.ShowUSD(func(*http.Request) string { return "US" })
	usd := get(s.ServeLLMs, "/llms.txt", nil).Body.String()
	for _, plan := range planCatalog.Catalog() {
		want := "- " + plan.Name + ": " + formatMoney(int64(plan.Price(planCatalog.USD)), planCatalog.USD) + " a month (" +
			formatMoney(int64(plan.Price(planCatalog.INR)), planCatalog.INR) + " in India)"
		if !strings.Contains(usd, want) {
			t.Errorf("llms.txt with USD billing lacks plan line %q", want)
		}
	}
	posts, err := loadPosts(mustSub(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, post := range posts {
		if !strings.Contains(body, "](https://uplumo.com/blog/"+post.Slug+"): ") {
			t.Errorf("llms.txt lacks guide %s", post.Slug)
		}
	}
	if strings.Contains(strings.ToLower(body), "openseo") {
		t.Error("llms.txt mentions OpenSEO")
	}
}

func mustSub(t *testing.T) fs.FS {
	t.Helper()
	files, err := fs.Sub(blogFS, "blog")
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestPricingPageDoesNotSellTheRemovedAssistant(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	rec := httptest.NewRecorder()
	s.ServePricing(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/pricing", nil))
	if strings.Contains(rec.Body.String(), "SAM") {
		t.Fatal("the pricing page still lists the SAM assistant, which no longer exists")
	}
}

// The GrowMy add-on is not a credit pack: the pricing page must not promise
// it works like one.
func TestPricingDescribesTheRifzaAddOn(t *testing.T) {
	for _, offer := range packOffers(planCatalog.INR) {
		if offer.Name != "GrowMy, AI SEO analyst (30 days)" {
			continue
		}
		if !strings.Contains(offer.Detail, "for 30 days from payment, with 15,000 GrowMy credits of its own") || strings.Contains(offer.Detail, "monthly credits") {
			t.Fatalf("rifza pack detail = %q", offer.Detail)
		}
		return
	}
	t.Fatal("the pricing page lists no GrowMy add-on")
}

func TestLandingNamesIntegrations(t *testing.T) {
	origin := &url.URL{Scheme: "https", Host: "uplumo.com"}
	tests := []struct {
		name         string
		integrations Integrations
		want, absent []string
	}{
		{
			name:         "apps waiting for review are coming soon",
			integrations: Integrations{{ID: "webflow", Name: "Webflow"}, {ID: "wix", Name: "Wix", Soon: true}, {ID: "shopify", Name: "Shopify", Soon: true}},
			want:         []string{"Works with and integrates with", "<span>Webflow</span></li>", `<span class="sr-only">Wix</span> <span class="sticker sm">Soon</span></li>`, "Works with Webflow:", "Wix and Shopify coming soon."},
		},
		{
			name:         "every app live",
			integrations: Integrations{{ID: "webflow", Name: "Webflow"}, {ID: "wix", Name: "Wix"}, {ID: "shopify", Name: "Shopify"}},
			want:         []string{"<span>Shopify</span></li>", "Works with Webflow, Wix and Shopify:"},
			absent:       []string{"Soon</span>", "coming soon."},
		},
		{
			name:   "no integrations hides the strip",
			absent: []string{"Works with and integrates with"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := New(origin, tt.integrations, false)
			if err != nil {
				t.Fatal(err)
			}
			body := get(s.ServeLanding, "/", nil).Body.String()
			if logos := strings.Count(body, `<svg aria-hidden="true" focusable="false" fill="currentColor"`); logos != len(tt.integrations) {
				t.Errorf("landing shows %d platform logos, want %d", logos, len(tt.integrations))
			}
			for _, w := range tt.want {
				if !strings.Contains(body, w) {
					t.Errorf("landing lacks %q", w)
				}
			}
			for _, a := range tt.absent {
				if strings.Contains(body, a) {
					t.Errorf("landing shows %q", a)
				}
			}
		})
	}
}

func TestFooterLinksProductHunt(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	body := get(s.ServeLanding, "/", nil).Body.String()
	if !strings.Contains(body, `href="https://www.producthunt.com/@uplumo"`) {
		t.Error("footer lacks the Product Hunt link")
	}
	if !strings.Contains(body, `"sameAs":["https://www.producthunt.com/@uplumo"]`) {
		t.Error("Organization JSON-LD lacks sameAs Product Hunt")
	}
}

func TestUnknownPlatformLogoFailsTheBuild(t *testing.T) {
	if _, err := New(&url.URL{Scheme: "https", Host: "uplumo.com"}, Integrations{{ID: "squarespace", Name: "Squarespace"}}, false); err == nil {
		t.Fatal("New() = nil error, want an error for a platform without a logo")
	}
}

// The Content-Security-Policy allows no data: images, so CSS must not use
// them: the browser would drop the image and log an error.
func TestStylesUseNoDataImages(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	for path, serve := range map[string]http.HandlerFunc{"/": s.ServeLanding, "/pricing": s.ServePricing} {
		if body := get(serve, path, nil).Body.String(); strings.Contains(body, "url(\"data:") || strings.Contains(body, "url(data:") {
			t.Errorf("%s uses a data: image the CSP blocks", path)
		}
	}
}

// GA4 sends hits to www.google.com/g/collect as well as google-analytics.com;
// the policy blocked them on every public page (seen live 17 Dec 2026).
func TestThePolicyLetsGoogleAnalyticsHitsThrough(t *testing.T) {
	for _, directive := range []string{"connect-src", "img-src"} {
		var found bool
		for part := range strings.SplitSeq(contentSecurityPolicy, ";") {
			fields := strings.Fields(part)
			if len(fields) > 0 && fields[0] == directive {
				found = slices.Contains(fields, "https://www.google.com")
			}
		}
		if !found {
			t.Errorf("%s does not allow https://www.google.com", directive)
		}
	}
}

// The free audit switches between SEO and AEO without a reload, so the page
// carries both titles for free-audit.js to put on the browser tab.
func TestFreeAuditPageCarriesBothTabTitles(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	for _, path := range []string{FreeAuditPath, FreeAEOAuditPath} {
		body := get(s.ServeInfo, path, nil).Body.String()
		for _, want := range []string{
			`data-title-seo="` + freeSEOAuditTitle + `"`,
			`data-title-aeo="` + freeAEOAuditTitle + `"`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: page lacks %s", path, want)
			}
		}
	}
}

// The careers page lists the roles the owner opened (19 Dec 2026), every one
// remote in India, with its pay, a full description and an apply button that
// opens the page's own form, never an email app.
func TestCareersListsRemoteRoles(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	body := get(s.ServeInfo, "/careers", nil).Body.String()
	want := map[string]int{"sales": 4, "marketing": 4, "engineering": 11, "internship": 1}
	total := 0
	for team, n := range want {
		if got := strings.Count(body, `data-job="`+team+`"`); got != n {
			t.Errorf("%s roles = %d, want %d", team, got, n)
		}
		total += n
	}
	if got := strings.Count(body, "· Remote, India ·"); got != total {
		t.Errorf("remote India roles = %d, want %d", got, total)
	}
	for _, section := range []string{"What you will do", "Your first 90 days", "What you need"} {
		if got := strings.Count(body, "<h4>"+section+"</h4>"); got != total {
			t.Errorf("roles with %q = %d, want %d", section, got, total)
		}
	}
	if strings.Contains(body, "mailto:"+SupportEmail+"?subject=Application") {
		t.Error("an apply link still opens an email app")
	}
	if got := strings.Count(body, `href="#apply" data-apply-role="`); got != total {
		t.Errorf("apply buttons = %d, want %d", got, total)
	}
	// The form names every role, plus the open application, and posts to
	// the careers API with the CV as a PDF.
	if got := strings.Count(body, "<option value=\""); got != total+2 {
		t.Errorf("role options = %d, want every role, the open application and the prompt", got)
	}
	for _, part := range []string{
		`action="/api/v1/careers/applications" method="post" enctype="multipart/form-data"`,
		`<option value="open">Open application</option>`,
		`name="cv" type="file" accept="application/pdf,.pdf" required`,
		`name="website" tabindex="-1"`, "careers.js",
	} {
		if !strings.Contains(body, part) {
			t.Errorf("careers form lacks %s", part)
		}
	}
	// Pay the owner set per team: sales, marketing, engineers, and the
	// forward deployed engineer, and the intern's stipend.
	for pay, n := range map[string]int{"Full-time · ₹3–4 lakh a year": 4, "Full-time · ₹2–3 lakh a year": 4, "Full-time · ₹4–7 lakh a year": 10, "Full-time · ₹6–7 lakh a year": 1, "6 months · ₹25,000 a month stipend": 1} {
		if got := strings.Count(body, pay); got != n {
			t.Errorf("roles paying %s = %d, want %d", pay, got, n)
		}
	}
	landing := get(s.ServeLanding, "/", nil).Body.String()
	if !strings.Contains(landing, `href="/careers"`) {
		t.Error("footer does not link the careers page")
	}
}

// The terms state the referral program from the plan catalog, so the page
// cannot promise a rate or a minimum the payouts do not use.
func TestTermsStateTheReferralProgramFromTheCatalog(t *testing.T) {
	s := newSite(t, &url.URL{Scheme: "https", Host: "uplumo.com"})
	terms := get(s.ServeInfo, "/terms", nil).Body.String()
	for _, want := range []string{
		"Business plan, 30%; Pro plan, 30%; GrowMy, AI SEO analyst (30 days), 15%;",
		"For 6 months from the referred workspace's first payment",
		"available 7 business days", "within 60 days",
		"reaches $50 (dollar wallet) or ₹4,000 (rupee wallet)",
		"We pay by hand within 14 days of the request",
	} {
		if !strings.Contains(terms, want) {
			t.Errorf("terms lack %q", want)
		}
	}
	if privacy := get(s.ServeInfo, "/privacy", nil).Body.String(); !strings.Contains(privacy, "<code>uplumo_ref</code> keeps the referrer's code for up to 60 days") {
		t.Error("privacy policy does not name the referral cookie")
	}
}
