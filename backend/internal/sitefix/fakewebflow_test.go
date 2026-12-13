package sitefix

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const fakeToken = "wf-test-token"

// fakeWebflow is a Webflow Data API that keeps pages in memory and records
// every write.
type fakeWebflow struct {
	mu        sync.Mutex
	pages     map[string]*webflowPage
	order     []string
	puts      []map[string]any
	publishes []map[string]any
	// status, when set, answers every request with it.
	status int
	// readDelay slows every page read, so concurrent fixes overlap.
	readDelay time.Duration
}

func newFakeWebflow(t *testing.T, pages int) (*fakeWebflow, Webflow) {
	t.Helper()
	f := &fakeWebflow{pages: map[string]*webflowPage{}}
	for i := range pages {
		id := fmt.Sprintf("page%03d", i)
		f.pages[id] = &webflowPage{ID: id, SiteID: "site1", Title: fmt.Sprintf("Page %d", i), Slug: fmt.Sprintf("p-%d", i), PublishedPath: fmt.Sprintf("/p-%d", i)}
		f.order = append(f.order, id)
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, Webflow{HTTP: srv.Client(), BaseURL: srv.URL}
}

func (f *fakeWebflow) page(id string) webflowPage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.pages[id]
}

func (f *fakeWebflow) writes() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.puts)
}

func (f *fakeWebflow) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/v2/pages/") && f.readDelay > 0 {
		// The page is read now and answered later, like a slow network:
		// a write in between does not change this answer.
		p, ok := f.pages[strings.TrimPrefix(r.URL.Path, "/v2/pages/")]
		var snapshot webflowPage
		if ok {
			snapshot = *p
		}
		delay := f.readDelay
		f.mu.Unlock()
		time.Sleep(delay)
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(snapshot)
		return
	}
	defer f.mu.Unlock()
	if f.status != 0 {
		w.WriteHeader(f.status)
		_, _ = w.Write([]byte(`{"message":"provider secret detail"}`))
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+fakeToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/v2/sites":
		write(map[string]any{"sites": []webflowSite{{ID: "site1", DisplayName: "Acme", ShortName: "acme", CustomDomains: []webflowDomain{{ID: "dom1", URL: "acme.com"}}}}})
	case r.Method == http.MethodGet && len(parts) == 3 && parts[1] == "sites":
		if parts[2] != "site1" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		write(webflowSite{ID: "site1", DisplayName: "Acme", ShortName: "acme", CustomDomains: []webflowDomain{{ID: "dom1", URL: "acme.com"}}})
	case r.Method == http.MethodGet && len(parts) == 4 && parts[3] == "pages":
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		out := []webflowPage{}
		for _, id := range f.order[min(offset, len(f.order)):min(offset+limit, len(f.order))] {
			out = append(out, *f.pages[id])
		}
		write(map[string]any{"pages": out, "pagination": map[string]int{"limit": limit, "offset": offset, "total": len(f.order)}})
	case len(parts) == 3 && parts[1] == "pages":
		p, ok := f.pages[parts[2]]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Method == http.MethodPut {
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			f.puts = append(f.puts, body)
			seo, _ := body["seo"].(map[string]any)
			p.SEO.Title, _ = seo["title"].(string)
			p.SEO.Description, _ = seo["description"].(string)
		}
		write(p)
	case r.Method == http.MethodPost && len(parts) == 4 && parts[3] == "publish":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.publishes = append(f.publishes, body)
		w.WriteHeader(http.StatusAccepted)
		write(map[string]any{})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
