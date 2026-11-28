package gsc

import (
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

func inspectFixture(t *testing.T) (*Service, *fakeGoogle, *memoryCache, *siteServer) {
	t.Helper()
	site := newSiteServer(t, nil)
	google := &fakeGoogle{}
	cache := newMemoryCache()
	return newIndexingService(site, google, cache), google, cache, site
}

func TestInspectIndexingRefusesBadRequestsBeforeGoogle(t *testing.T) {
	service, google, _, site := inspectFixture(t)
	eleven := make([]string, 11)
	for i := range eleven {
		eleven[i] = site.URL + "/p" + string(rune('a'+i))
	}
	tests := []struct {
		name string
		urls []string
	}{
		{name: "none", urls: nil},
		{name: "eleven", urls: eleven},
		{name: "not a url", urls: []string{"not a url"}},
		{name: "other site", urls: []string{"https://other.example/page"}},
		{name: "one good one foreign", urls: []string{site.URL + "/a", "https://other.example/page"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.InspectIndexing(t.Context(), "org-1", "project-1", test.urls)
			if !IsValidationError(err) {
				t.Fatalf("err = %v, want a validation error (HTTP 400)", err)
			}
		})
	}
	if _, _, inspect, _ := google.counts(); inspect != 0 {
		t.Fatalf("%d Google calls for refused requests", inspect)
	}
}

func TestInspectIndexingUsesCacheAndCountsEachAddressOnce(t *testing.T) {
	service, google, _, site := inspectFixture(t)
	urls := []string{site.URL + "/a", site.URL + "/b", site.URL + "/a"}
	first, err := service.InspectIndexing(t.Context(), "org-1", "project-1", urls)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Results) != 2 || first.InspectionsRemaining != 1798 {
		t.Fatalf("duplicate address must be inspected once: results=%d remaining=%d", len(first.Results), first.InspectionsRemaining)
	}
	summary := first.Results[0].Inspection
	if summary == nil || summary.CoverageState != "Crawled - currently not indexed" || summary.Verdict != "NEUTRAL" || summary.GoogleCanonical != site.URL+"/a" ||
		summary.RobotsTxtState != "ALLOWED" || summary.IndexingState != "INDEXING_ALLOWED" || summary.PageFetchState != "SUCCESSFUL" ||
		summary.MobileUsability != "PASS" || summary.LastCrawlTime == "" || summary.InspectionResultLink == "" {
		t.Fatalf("summary = %+v", summary)
	}
	second, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a", site.URL + "/b"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, inspect, _ := google.counts(); inspect != 2 {
		t.Fatalf("cached addresses called Google again: %d calls", inspect)
	}
	if !second.Results[0].Cached || !second.Results[1].Cached || second.InspectionsRemaining != 1798 {
		t.Fatalf("second = %+v", second)
	}
	// A different workspace never sees this project's cached result.
	if _, err := service.InspectIndexing(t.Context(), "org-1", "project-2", []string{site.URL + "/a"}); err != nil {
		t.Fatal(err)
	}
	if _, _, inspect, _ := google.counts(); inspect != 3 {
		t.Fatalf("another project reused a cached result: %d calls", inspect)
	}
}

func TestInspectIndexingStopsAtDailyAllowance(t *testing.T) {
	service, google, cache, site := inspectFixture(t)
	quotaKey := inspectionQuotaKey(site.property(), service.Now())
	cache.counters[quotaKey] = 1800
	_, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a", site.URL + "/b"})
	var refused reportError
	if !errors.As(err, &refused) || refused.code != "gsc_inspection_quota" || refused.status != http.StatusTooManyRequests {
		t.Fatalf("err = %v, want gsc_inspection_quota 429", err)
	}
	if _, _, inspect, _ := google.counts(); inspect != 0 || cache.counters[quotaKey] != 1800 {
		t.Fatalf("refused request called Google %d times, counter %d", inspect, cache.counters[quotaKey])
	}

	// One check left: the first address is answered, the second is refused by name.
	cache.counters[quotaKey] = 1799
	out, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a", site.URL + "/b"})
	if err != nil {
		t.Fatal(err)
	}
	answered := 0
	for _, result := range out.Results {
		if result.Inspection != nil {
			answered++
		} else if result.Error == "" {
			t.Fatalf("refused address has no message: %+v", result)
		}
	}
	if _, _, inspect, _ := google.counts(); answered != 1 || inspect != 1 || out.InspectionsRemaining != 0 {
		t.Fatalf("answered=%d google calls=%d remaining=%d", answered, inspect, out.InspectionsRemaining)
	}

	// The next UTC day has a fresh allowance.
	service.Now = func() time.Time { return time.Date(2026, time.November, 28, 0, 0, 1, 0, time.UTC) }
	if out, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/c"}); err != nil || out.InspectionsRemaining != 1799 {
		t.Fatalf("next day: remaining=%d err=%v", out.InspectionsRemaining, err)
	}
}

func TestInspectIndexingConcurrentRequestsShareOneCall(t *testing.T) {
	service, google, cache, site := inspectFixture(t)
	google.inspectDelay = 150 * time.Millisecond
	urls := []string{site.URL + "/a", site.URL + "/b"}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := service.InspectIndexing(t.Context(), "org-1", "project-1", urls); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if _, _, inspect, _ := google.counts(); inspect != 2 {
		t.Fatalf("10 identical clicks made %d Google calls, want 2 (one per address)", inspect)
	}
	if used := cache.counters[inspectionQuotaKey(site.property(), service.Now())]; used != 2 {
		t.Fatalf("allowance counted %d, want 2", used)
	}
}

func TestInspectIndexingProviderFailures(t *testing.T) {
	t.Run("revoked grant fails the whole click", func(t *testing.T) {
		service, google, _, site := inspectFixture(t)
		google.inspectErr = apiError(http.StatusUnauthorized)
		_, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a"})
		var reconnect reportError
		if !errors.As(err, &reconnect) || reconnect.code != "gsc_reconnect_required" {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("one failing address is reported inline and not cached", func(t *testing.T) {
		service, google, cache, site := inspectFixture(t)
		google.inspectErr = apiError(http.StatusTooManyRequests)
		out, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a"})
		if err != nil || len(out.Results) != 1 || out.Results[0].Error == "" || out.Results[0].Inspection != nil {
			t.Fatalf("out=%+v err=%v", out, err)
		}
		if len(cache.values) != 0 {
			t.Fatal("a failed check was cached")
		}
	})
	t.Run("without a cache checks are off", func(t *testing.T) {
		service, google, _, site := inspectFixture(t)
		service.Cache = nil
		_, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a"})
		var unavailable reportError
		if !errors.As(err, &unavailable) || unavailable.status != http.StatusServiceUnavailable {
			t.Fatalf("err = %v", err)
		}
		if _, _, inspect, _ := google.counts(); inspect != 0 {
			t.Fatal("Google was called without a way to enforce the daily allowance")
		}
	})
}

func apiError(status int) error { return google.APIError{Status: status} }

func TestInspectIndexingOpenBreakerIsBusyAndDoesNotUseTheAllowance(t *testing.T) {
	service, fake, cache, site := inspectFixture(t)
	fake.inspectErr = google.ErrTemporarilyUnavailable
	_, err := service.InspectIndexing(t.Context(), "org-1", "project-1", []string{site.URL + "/a", site.URL + "/b"})
	var busy reportError
	if !errors.As(err, &busy) || busy.code != "gsc_busy" || busy.status != http.StatusServiceUnavailable {
		t.Fatalf("err = %v, want gsc_busy 503", err)
	}
	if used := cache.counters[inspectionQuotaKey(site.property(), service.Now())]; used != 0 {
		t.Fatalf("allowance used = %d, want 0 when nothing reached Google", used)
	}
	if len(cache.values) != 0 {
		t.Fatal("a refused check was cached")
	}
}
