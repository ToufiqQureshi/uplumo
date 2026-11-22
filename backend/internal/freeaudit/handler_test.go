package freeaudit

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/audit"
	"github.com/toufiqqureshi/uplumo/backend/internal/site"
)

// docxRouteMux mounts the report routes on a fresh mux.
func docxRouteMux(t *testing.T, svc *Service) *http.ServeMux {
	t.Helper()
	pages, err := site.New(&url.URL{Scheme: "https", Host: "uplumo.com"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Mount(mux, Deps{Service: svc, Pages: pages, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		ClientIP: func(*http.Request) string { return "203.0.113.7" }, Logo: site.ReportLogoPNG()})
	return mux
}

func getDocx(t *testing.T, mux *http.ServeMux, query string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, DocxPath+query, nil))
	return rec
}

func TestDocxRouteServesOnlyCachedReports(t *testing.T) {
	checker := &fakeChecker{reachable: true}
	svc := newService(t, checker)
	mux := docxRouteMux(t, svc)

	cases := map[string]struct {
		query  string
		status int
		run    bool
	}{
		"not cached yet":  {"?url=example.com", http.StatusNotFound, false},
		"missing address": {"", http.StatusBadRequest, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			rec := getDocx(t, mux, tc.query)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if checker.checks.Load() != 0 {
				t.Fatalf("the docx route ran %d fresh checks, want 0", checker.checks.Load())
			}
		})
	}

	// A check fills the cache; the Word file then comes from it.
	if _, err := svc.Run(context.Background(), "example.com", "203.0.113.7", audit.KindSEO); err != nil {
		t.Fatal(err)
	}
	if checker.checks.Load() != 1 {
		t.Fatalf("checks = %d, want 1", checker.checks.Load())
	}
	rec := getDocx(t, mux, "?url="+url.QueryEscape("example.com"))
	if rec.Code != http.StatusOK {
		t.Fatalf("cached report status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != docxContentType {
		t.Fatalf("content type = %q", got)
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="uplumo-seo-audit-example.com.docx"` {
		t.Fatalf("content disposition = %q", got)
	}
	reader, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len()))
	if err != nil {
		t.Fatalf("response is not a zip: %v", err)
	}
	if len(reader.File) == 0 {
		t.Fatalf("empty docx")
	}
	if checker.checks.Load() != 1 {
		t.Fatalf("checks after the download = %d, want still 1", checker.checks.Load())
	}

	// An address that was never checked is still not checked.
	rec = getDocx(t, mux, "?url="+url.QueryEscape("other.example"))
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Run the audit") {
		t.Fatalf("uncached address: status %d body %q", rec.Code, rec.Body.String())
	}
	if checker.checks.Load() != 1 {
		t.Fatalf("checks = %d, want 1 after an uncached request", checker.checks.Load())
	}
}

func TestDocxRouteRefusesBadAddresses(t *testing.T) {
	checker := &fakeChecker{reachable: true}
	svc := newService(t, checker)
	mux := docxRouteMux(t, svc)
	rec := getDocx(t, mux, "?url="+url.QueryEscape("http://127.0.0.1/"))
	if rec.Code == http.StatusOK {
		t.Fatalf("a private address produced a report: %d", rec.Code)
	}
	if checker.checks.Load() != 0 {
		t.Fatalf("checks = %d, want 0", checker.checks.Load())
	}
}

func TestToggleReadsTheCacheAndNeverChecks(t *testing.T) {
	checker := &fakeChecker{reachable: true}
	svc := newService(t, checker)
	pages, err := site.New(&url.URL{Scheme: "https", Host: "uplumo.com"})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Mount(mux, Deps{Service: svc, Pages: pages, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		ClientIP: func(*http.Request) string { return "203.0.113.8" }})
	get := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, ReportPath+query, nil))
		return rec
	}
	// Nothing cached yet: a cached-only request is refused and checks nothing.
	if rec := get("?url=example.com&type=aeo&cached=1"); rec.Code != http.StatusNotFound {
		t.Fatalf("uncached toggle status = %d, want 404", rec.Code)
	}
	if checker.checks.Load() != 0 {
		t.Fatalf("toggle ran %d checks, want 0", checker.checks.Load())
	}
	if rec := get("?url=example.com&type=seo"); rec.Code != http.StatusOK {
		t.Fatalf("SEO report status = %d", rec.Code)
	}
	// The AEO toggle now comes from the cache.
	rec := get("?url=example.com&type=aeo&cached=1")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "AEO score") {
		t.Fatalf("cached AEO toggle: status %d body %.120s", rec.Code, rec.Body.String())
	}
	if checker.checks.Load() != 1 || checker.probes.Load() != 1 {
		t.Fatalf("checks = %d, probes = %d after the toggle: want 1 and 1 (no request to the site)", checker.checks.Load(), checker.probes.Load())
	}
}

func TestDocxRouteNamesTheReportKind(t *testing.T) {
	checker := &fakeChecker{reachable: true}
	svc := newService(t, checker)
	mux := docxRouteMux(t, svc)
	if _, err := svc.Run(context.Background(), "example.com", "203.0.113.7", audit.KindAEO); err != nil {
		t.Fatal(err)
	}
	rec := getDocx(t, mux, "?url="+url.QueryEscape("example.com")+"&type=aeo")
	if rec.Code != http.StatusOK {
		t.Fatalf("AEO docx status = %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Disposition"); got != `attachment; filename="uplumo-aeo-audit-example.com.docx"` {
		t.Fatalf("content disposition = %q", got)
	}
	parts := unzipDocx(t, rec.Body.Bytes())
	if !strings.Contains(string(parts["word/document.xml"]), "AEO audit report") {
		t.Fatalf("AEO docx does not say AEO audit report")
	}
	if rec := getDocx(t, mux, "?url=example.com&type=nope"); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad type status = %d, want 400", rec.Code)
	}
	if checker.checks.Load() != 1 {
		t.Fatalf("checks = %d, want 1", checker.checks.Load())
	}
}

type unavailableQuota struct{ err error }

func (l unavailableQuota) Allow(context.Context, string, int, time.Duration) (bool, time.Duration, error) {
	return false, 9*time.Second + time.Millisecond, l.err
}
func TestPublicRoutesRequireQuotaBeforeChecking(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		retry  string
	}{
		{nil, 429, "10"}, {errors.New("unavailable"), 503, "60"},
	} {
		checker := &fakeChecker{}
		mux := docxRouteMux(t, New(checker, nil, unavailableQuota{tc.err}, slog.Default()))
		for _, path := range []string{ReportPath + "?url=example.com", ReportPath + "?url=example.com&cached=1", DocxPath + "?url=example.com"} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil))
			if rec.Code != tc.status || rec.Header().Get("Retry-After") != tc.retry || checker.probes.Load() != 0 || checker.checks.Load() != 0 {
				t.Fatalf("%s: status %d, retry %q", path, rec.Code, rec.Header().Get("Retry-After"))
			}
		}
	}
}
