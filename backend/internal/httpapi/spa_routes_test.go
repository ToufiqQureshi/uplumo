package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// routeTreeFullPaths reads every page route the React router declares from the
// generated route tree, as spaRoutes spells them.
func routeTreeFullPaths(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "frontend", "src", "routeTree.gen.ts"))
	if err != nil {
		t.Fatalf("read route tree: %v", err)
	}
	seen := map[string]bool{}
	for _, m := range regexp.MustCompile(`fullPath: '([^']+)'`).FindAllStringSubmatch(string(raw), -1) {
		if p := strings.TrimSuffix(m[1], "/"); p != "" {
			seen[p] = true
		}
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	return paths
}

// A new screen must not silently start answering 404: the Go list has to be
// the route tree, no more and no less.
func TestSPARoutesMatchRouteTree(t *testing.T) {
	got := slices.Clone(spaRoutes)
	slices.Sort(got)
	want := routeTreeFullPaths(t)
	if len(want) < 40 {
		t.Fatalf("route tree gave only %d routes; the parser is broken", len(want))
	}
	for _, p := range want {
		if !slices.Contains(got, p) {
			t.Errorf("route %s is in frontend/src/routeTree.gen.ts but not in spaRoutes (spa_routes.go)", p)
		}
	}
	for _, p := range got {
		if !slices.Contains(want, p) {
			t.Errorf("spaRoutes lists %s, which the route tree does not have", p)
		}
	}
}

func TestSPAAnswers404ForUnknownPathsAnd200ForRoutes(t *testing.T) {
	handler := newTestHandler(t, nil, healthy, healthy)
	tests := []struct {
		name, target string
		want         int
	}{
		{"unknown top-level path", "/this-page-does-not-exist-qa", 404},
		{"unknown nested path", "/some/deep/unknown/path", 404},
		{"unknown path under an app prefix", "/billing/no-such-page", 404},
		{"unknown project screen", "/p/abc/no-such-screen", 404},
		{"project route without id is not a route", "/p", 404},
		{"unicode path", "/%E6%97%A5%E6%9C%AC%E8%AA%9E/%F0%9F%9A%80", 404},
		{"very long path", "/" + strings.Repeat("a", 5000), 404},
		{"very long nested path", strings.Repeat("/a", 3000), 404},
		{"unknown blog post is unchanged", "/blog/this-page-does-not-exist-qa", 404},
		{"billing", "/billing", 200},
		{"billing trailing slash", "/billing/", 200},
		{"project settings with query", "/p/abc/search-performance?tab=x", 200},
		{"project with unicode id", "/p/%E6%97%A5/keywords", 200},
		{"project root", "/p/abc", 200},
		{"project index with slash", "/p/abc/", 200},
		{"shared audit link", "/r/audit/tok", 200},
		{"asset", "/assets/app-abc123.js", 200},
		{"robots", "/robots.txt", 200},
		{"sitemap", "/sitemap.xml", 200},
		{"pricing", "/pricing", 200},
		{"blog index", "/blog", 200},
		{"liveness", "/healthz", 200},
		{"readiness", "/readyz", 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, tt.target, nil))
			if rec.Code != tt.want {
				t.Fatalf("GET %.60s status = %d, want %d", tt.target, rec.Code, tt.want)
			}
		})
	}
}

// Every route the router owns survives a hard reload, with each parameter
// filled in.
func TestEverySPARouteDeepLinkIs200(t *testing.T) {
	handler := newTestHandler(t, nil, healthy, healthy)
	param := regexp.MustCompile(`\$[A-Za-z]+`)
	for _, route := range routeTreeFullPaths(t) {
		target := param.ReplaceAllString(route, "id-1")
		for _, suffix := range []string{"", "/"} {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target+suffix, nil))
			if rec.Code != http.StatusOK || rec.Body.String() != appShell {
				t.Errorf("GET %s status = %d, want 200 with the app shell", target+suffix, rec.Code)
			}
		}
	}
}

// The 404 page is the app shell, so the app can draw its own not-found
// screen, but it must say "do not index" and carry the shell's headers.
func TestSPANotFoundKeepsShellAndHeaders(t *testing.T) {
	handler := newTestHandler(t, nil, healthy, healthy)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/this-page-does-not-exist-qa", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if rec.Body.String() != appShell {
		t.Errorf("body = %q, want the app shell", rec.Body.String())
	}
	for header, want := range map[string]string{
		"X-Robots-Tag":            "noindex",
		"Cache-Control":           "no-cache",
		"Content-Security-Policy": "frame-ancestors 'self'",
		"Content-Type":            "text/html; charset=utf-8",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequestWithContext(context.Background(), http.MethodHead, "/this-page-does-not-exist-qa", nil))
	if head.Code != http.StatusNotFound || head.Body.Len() != 0 {
		t.Errorf("HEAD status = %d with %d body bytes, want 404 and none", head.Code, head.Body.Len())
	}
}
