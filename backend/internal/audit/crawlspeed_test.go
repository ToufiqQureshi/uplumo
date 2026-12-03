package audit

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestCrawlerRequestTimeoutBoundsHangingPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	guard := &Guard{
		Resolver: fakeResolver{addrs: map[string][]string{"audit.test": {"93.184.216.34"}}},
		Client:   dialAllTo(server),
	}
	crawler := NewCrawler(CrawlerOptions{Guard: guard, RequestTimeout: 150 * time.Millisecond})
	started := time.Now()
	result := crawler.FetchPage(context.Background(), "http://audit.test/hang")
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("hanging page held the crawl for %s", elapsed)
	}
	if result.FetchClass != FetchError {
		t.Fatalf("class = %s, want %s", result.FetchClass, FetchError)
	}
}

func TestCrawlerKeepsRetryAfterOn429(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	result := newTestCrawler(server, 0).FetchPage(context.Background(), "http://audit.test/limited")
	if result.FetchClass != FetchRateLimited || result.RetryAfter != "120" {
		t.Fatalf("class=%s retryAfter=%q", result.FetchClass, result.RetryAfter)
	}
}

func TestThrottleBackoffGivesUpOnPauseLongerThanMax(t *testing.T) {
	throttle := NewCrawlThrottle(time.Now().Add(time.Hour), nil, nil)
	throttle.SetBackoff(time.Second, 30*time.Second)
	started := time.Now()
	allowed, err := throttle.Backoff(context.Background(), 0, "3600")
	if err != nil || allowed {
		t.Fatalf("allowed=%v err=%v, want a stop", allowed, err)
	}
	if !throttle.Stopped() {
		t.Fatal("throttle must be stopped so the crawl reports the rate limit")
	}
	if time.Since(started) > time.Second {
		t.Fatal("backoff slept instead of stopping")
	}
	if state := throttle.State(); state.PausedUntilMs != 0 {
		t.Fatalf("a pause that was not taken was recorded: %+v", state)
	}
}

func TestRunnerFetchesABatchInParallel(t *testing.T) {
	var inFlight, peak atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/robots.txt", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("User-agent: *\n")) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if r.URL.Path == "/" {
			_, _ = w.Write([]byte(`<!doctype html><html><head><title>Home page title for the audit</title></head><body><h1>Home</h1><a href="/a">a</a><a href="/b">b</a><a href="/c">c</a>` + auditFiller + `</body></html>`))
			return
		}
		now := inFlight.Add(1)
		defer inFlight.Add(-1)
		for {
			old := peak.Load()
			if now <= old || peak.CompareAndSwap(old, now) {
				break
			}
		}
		time.Sleep(200 * time.Millisecond)
		_, _ = w.Write([]byte(`<!doctype html><html><head><title>Inner page title for the audit</title></head><body><h1>Inner</h1>` + auditFiller + `</body></html>`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	store := newMemoryStore()
	config := Config{MaxPages: 10, LighthouseStrategy: LighthouseNone}
	seedAudit(t, store, config)
	runner := newTestRunner(store, server, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := JobPayload{AuditID: "audit-1", ProjectID: "proj-1", OrganizationID: "org-1", StartURL: "http://audit.test/", Config: config}
	if err := runner.Run(ctx, job); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got := len(store.pages["audit-1"]); got != 4 {
		t.Fatalf("pages = %d, want 4", got)
	}
	if peak.Load() < 2 {
		t.Fatalf("peak concurrent fetches = %d, want the batch fetched side by side", peak.Load())
	}
}
