package gsc

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

func submitFixture(t *testing.T, scope string) (*Service, *fakeGoogle, *memoryCache, *siteServer) {
	t.Helper()
	site := newSiteServer(t, nil)
	fake := &fakeGoogle{}
	cache := newMemoryCache()
	service := newIndexingService(site, fake, cache)
	service.Scopes = scopeStub{scope: scope}
	return service, fake, cache, site
}

func TestSubmitSitemapRefusesBeforeGoogle(t *testing.T) {
	service, fake, _, site := submitFixture(t, google.GSCWriteScope)
	host := strings.TrimPrefix(site.URL, "http://")
	tests := []struct {
		name, address string
	}{
		{name: "empty", address: ""},
		{name: "not absolute", address: "/sitemap.xml"},
		{name: "wrong scheme", address: "ftp://" + host + "/sitemap.xml"},
		{name: "other host", address: "https://evil.example/sitemap.xml"},
		{name: "host as a prefix trick", address: site.URL + ".evil.example/sitemap.xml"},
		{name: "credentials", address: "http://user:pw@" + host + "/sitemap.xml"},
		{name: "too long", address: site.URL + "/" + strings.Repeat("a", 2100)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", test.address); !IsValidationError(err) {
				t.Fatalf("err = %v, want a validation error (HTTP 400)", err)
			}
		})
	}
	if _, _, _, submit := fake.counts(); submit != 0 {
		t.Fatalf("%d Google calls for refused addresses", submit)
	}
}

func TestSubmitSitemapNeedsWriteScope(t *testing.T) {
	tests := []struct {
		name, scope string
		wantErr     bool
	}{
		{name: "read-only grant", scope: "openid,email,profile,https://www.googleapis.com/auth/webmasters.readonly", wantErr: true},
		{name: "read-only, space separated", scope: "openid email https://www.googleapis.com/auth/webmasters.readonly", wantErr: true},
		{name: "write grant", scope: "openid,email,profile," + google.GSCWriteScope},
		{name: "unknown scope lets Google decide", scope: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service, fake, _, site := submitFixture(t, test.scope)
			_, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml")
			_, _, _, submit := fake.counts()
			if test.wantErr {
				var need reportError
				if !errors.As(err, &need) || need.code != "gsc_write_scope_required" || submit != 0 {
					t.Fatalf("err = %v, google calls = %d", err, submit)
				}
				return
			}
			if err != nil || submit != 1 {
				t.Fatalf("err = %v, google calls = %d", err, submit)
			}
		})
	}
}

func TestSubmitSitemapSendsOnceAndClearsIndexingCache(t *testing.T) {
	service, fake, cache, site := submitFixture(t, google.GSCWriteScope)
	site.files = map[string]string{"/sitemap.xml": urlset(site.URL + "/a")}
	fake.sitemaps = []SitemapStatus{{Path: site.URL + "/sitemap.xml"}}
	if _, err := service.GetIndexing(t.Context(), "org-1", "project-1"); err != nil {
		t.Fatal(err)
	}
	if len(cache.values) == 0 {
		t.Fatal("indexing answer was not cached")
	}
	result, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml")
	if err != nil || !result.Submitted {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if _, _, _, submit := fake.counts(); submit != 1 || fake.submitted[0] != site.URL+"/sitemap.xml" {
		t.Fatalf("submits = %d %v", submit, fake.submitted)
	}
	if len(cache.values) != 0 {
		t.Fatal("submitting must clear the cached indexing answer")
	}
}

func TestSubmitSitemapRateLimit(t *testing.T) {
	service, fake, _, site := submitFixture(t, google.GSCWriteScope)
	for i := range 10 {
		if _, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml"); err != nil {
			t.Fatalf("submit %d: %v", i+1, err)
		}
	}
	_, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml")
	var limited reportError
	if !errors.As(err, &limited) || limited.code != "gsc_submit_rate_limited" || limited.status != http.StatusTooManyRequests {
		t.Fatalf("11th submit err = %v", err)
	}
	if _, _, _, submit := fake.counts(); submit != 10 {
		t.Fatalf("Google got %d submits, want 10", submit)
	}
	// Another project and the next hour are separate allowances.
	if _, err := service.SubmitSitemap(t.Context(), "org-1", "project-2", "user-1", site.URL+"/sitemap.xml"); err != nil {
		t.Fatalf("other project: %v", err)
	}
	service.Now = func() time.Time { return time.Date(2026, time.November, 27, 13, 0, 0, 0, time.UTC) }
	if _, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml"); err != nil {
		t.Fatalf("next hour: %v", err)
	}
}

func TestSubmitSitemapClientSendsOnePutWithEscapedPath(t *testing.T) {
	var calls atomic.Int64
	var gotMethod, gotPath, gotAuth string
	var gotBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		gotMethod, gotPath, gotAuth = r.Method, r.URL.EscapedPath(), r.Header.Get("Authorization")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusNoContent) // Google answers with an empty body.
	}))
	defer server.Close()
	client := Client{API: &google.APIClient{Tokens: staticToken{}, Client: server.Client()}, UserID: "user", BaseURL: server.URL}
	if err := client.SubmitSitemap(t.Context(), "https://example.com/", "https://example.com/sitemap.xml?a=b&c=d"); err != nil {
		t.Fatal(err)
	}
	want := "/sites/https:%2F%2Fexample.com%2F/sitemaps/https:%2F%2Fexample.com%2Fsitemap.xml%3Fa=b&c=d"
	if calls.Load() != 1 || gotMethod != http.MethodPut || gotPath != want || gotAuth != "Bearer test" || len(gotBody) != 0 {
		t.Fatalf("calls=%d method=%s path=%s auth=%q body=%q", calls.Load(), gotMethod, gotPath, gotAuth, gotBody)
	}
	if err := client.SubmitSitemap(t.Context(), "sc-domain:example.com", "https://example.com/s.xml"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(gotPath, "/sites/sc-domain:example.com/sitemaps/https:%2F%2Fexample.com%2Fs.xml") {
		t.Fatalf("domain property path = %s", gotPath)
	}
}

func TestSubmitSitemapMapsGoogleRefusals(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantCode string
	}{
		{name: "scope", status: 403, body: `{"error":{"errors":[{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`, wantCode: "gsc_write_scope_required"},
		{name: "scope in details", status: 403, body: `{"error":{"details":[{"reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`, wantCode: "gsc_write_scope_required"},
		{name: "not allowed on the property", status: 403, body: `{"error":{"errors":[{"reason":"forbidden"}]}}`, wantCode: "gsc_submit_forbidden"},
		{name: "rejected address", status: 400, body: `{}`, wantCode: "gsc_sitemap_rejected"},
		{name: "rate limited by Google", status: 429, body: `{}`, wantCode: "gsc_rate_limited"},
		{name: "server error", status: 500, body: `{}`, wantCode: "gsc_upstream_unavailable"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var calls atomic.Int64
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			client := &Client{API: &google.APIClient{Tokens: staticToken{}, Client: server.Client()}, UserID: "user", BaseURL: server.URL}
			site := newSiteServer(t, nil)
			service := newIndexingService(site, &fakeGoogle{}, newMemoryCache())
			service.NewClient = func(string, string) SearchClient { return client }
			_, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "user-1", site.URL+"/sitemap.xml")
			var mapped reportError
			if !errors.As(err, &mapped) || mapped.code != test.wantCode {
				t.Fatalf("err = %v, want %s", err, test.wantCode)
			}
			if calls.Load() != 1 {
				t.Fatalf("Google was called %d times; a submit is never retried", calls.Load())
			}
		})
	}
}

func TestSubmitSitemapTellsATeammateOnlyTheConnectorCanAllowIt(t *testing.T) {
	service, fake, _, site := submitFixture(t, "openid,email,https://www.googleapis.com/auth/webmasters.readonly")
	_, err := service.SubmitSitemap(t.Context(), "org-1", "project-1", "teammate", site.URL+"/sitemap.xml")
	var mapped reportError
	if !errors.As(err, &mapped) || mapped.code != "gsc_write_scope_owner" {
		t.Fatalf("err = %v, want gsc_write_scope_owner", err)
	}
	if _, _, _, submit := fake.counts(); submit != 0 {
		t.Fatalf("google calls = %d", submit)
	}
}

func TestThereIsNoSitemapDeleteRoute(t *testing.T) {
	mux := http.NewServeMux()
	pass := func(next http.Handler) http.Handler { return next }
	MountPerformance(mux, PerformanceDeps{WithSession: pass, WithProjectAccess: pass})
	for _, path := range []string{
		"/api/v1/projects/p1/gsc/search-performance/sitemaps",
		"/api/v1/projects/p1/gsc/search-performance/sitemaps/submit",
		"/api/v1/projects/p1/gsc/search-performance/sitemaps/delete",
	} {
		for _, method := range []string{http.MethodDelete, http.MethodPut, http.MethodGet} {
			request := httptest.NewRequestWithContext(t.Context(), method, path, nil)
			if _, pattern := mux.Handler(request); strings.HasPrefix(pattern, method+" ") {
				t.Errorf("%s %s is routed (%q)", method, path, pattern)
			}
		}
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/p1/gsc/search-performance/sitemaps/delete", nil)
	if _, pattern := mux.Handler(request); pattern != "" {
		t.Errorf("POST sitemaps/delete is routed (%q)", pattern)
	}
}
