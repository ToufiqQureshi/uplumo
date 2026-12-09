package sitefix

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const (
	shopifyTestSecret = "test-app-secret"
	testShop          = "acme.myshopify.com"
)

// fakeShopify is an in-memory store: token endpoint plus the GraphQL calls
// the provider makes.
type fakeShopify struct {
	mu        sync.Mutex
	access    string
	refresh   string
	expiresIn int64
	products  map[string]*shopifySEO
	pages     map[string]map[string]string
	forms     []url.Values
	refreshes atomic.Int32
	throttle  bool
}

func newFakeShopify(t *testing.T) (*fakeShopify, *Shopify) {
	t.Helper()
	f := &fakeShopify{access: "acc-1", refresh: "ref-1", expiresIn: 3600,
		products: map[string]*shopifySEO{"gid://shopify/Product/1": {Title: "Mug", Description: "Old mug"}},
		pages:    map[string]map[string]string{"gid://shopify/Page/7": {"title_tag": "About us"}}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	s := NewShopify("client-1", shopifyTestSecret, srv.Client())
	s.Scheme, s.Host = "http", u.Host
	return f, s
}

func (f *fakeShopify) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/admin/oauth/access_token" {
		_ = r.ParseForm()
		f.forms = append(f.forms, r.PostForm)
		switch {
		case r.PostForm.Get("client_secret") != shopifyTestSecret:
			w.WriteHeader(http.StatusUnauthorized)
			return
		case r.PostForm.Get("grant_type") == "refresh_token":
			if r.PostForm.Get("refresh_token") != f.refresh {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			n := f.refreshes.Add(1)
			f.access, f.refresh = fmt.Sprintf("acc-%d", n+1), fmt.Sprintf("ref-%d", n+1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": f.access, "refresh_token": f.refresh, "expires_in": f.expiresIn})
		return
	}
	if r.Header.Get("X-Shopify-Access-Token") != f.access {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.throttle {
		_ = json.NewEncoder(w).Encode(map[string]any{"errors": []any{map[string]any{"extensions": map[string]string{"code": "THROTTLED"}}}})
		return
	}
	var in struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	data := f.answer(in.Query, in.Variables)
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func (f *fakeShopify) pageNode(gid string) map[string]any {
	n := map[string]any{"id": gid, "title": "About", "handle": "about"}
	for k, alias := range map[string]string{"title_tag": "titleTag", "description_tag": "descriptionTag"} {
		if v, ok := f.pages[gid][k]; ok {
			n[alias] = map[string]string{"value": v}
		}
	}
	return n
}

func (f *fakeShopify) answer(q string, vars map[string]any) map[string]any {
	ok := map[string]any{"userErrors": []any{}}
	switch {
	case strings.Contains(q, "shop {"):
		return map[string]any{"shop": map[string]any{"name": "Acme", "primaryDomain": map[string]string{"url": "https://acme.com"}}}
	case strings.Contains(q, "pages(first"):
		var nodes []any
		for _, gid := range slices.Sorted(mapsKeys(f.pages)) {
			nodes = append(nodes, f.pageNode(gid))
		}
		return map[string]any{"pages": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": nodes}}
	case strings.Contains(q, "products(first"):
		var nodes []any
		for _, gid := range slices.Sorted(mapsKeys(f.products)) {
			nodes = append(nodes, map[string]any{"id": gid, "title": "Mug", "handle": "mug", "seo": f.products[gid]})
		}
		return map[string]any{"products": map[string]any{"pageInfo": map[string]any{"hasNextPage": false}, "nodes": nodes}}
	case strings.Contains(q, "node(id"):
		gid, _ := vars["id"].(string)
		if seo, found := f.products[gid]; found && strings.Contains(q, "Product") {
			return map[string]any{"node": map[string]any{"id": gid, "title": "Mug", "handle": "mug", "seo": seo}}
		}
		if _, found := f.pages[gid]; found && strings.Contains(q, "on Page") {
			return map[string]any{"node": f.pageNode(gid)}
		}
		return map[string]any{"node": nil}
	case strings.Contains(q, "productUpdate"):
		p, _ := vars["p"].(map[string]any)
		seo, _ := p["seo"].(map[string]any)
		cur := f.products[p["id"].(string)]
		if v, has := seo["title"].(string); has {
			cur.Title = v
		}
		if v, has := seo["description"].(string); has {
			cur.Description = v
		}
		return map[string]any{"productUpdate": ok}
	case strings.Contains(q, "metafieldsSet"), strings.Contains(q, "metafieldsDelete"):
		list, _ := vars["m"].([]any)
		for _, raw := range list {
			m, _ := raw.(map[string]any)
			owner, key := m["ownerId"].(string), m["key"].(string)
			if v, has := m["value"].(string); has {
				f.pages[owner][key] = v
			} else {
				delete(f.pages[owner], key)
			}
		}
		if strings.Contains(q, "metafieldsSet") {
			return map[string]any{"metafieldsSet": ok}
		}
		return map[string]any{"metafieldsDelete": ok}
	}
	return nil
}

func mapsKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// signed is a callback query as Shopify would sign it.
func signed(q url.Values) url.Values {
	keys := slices.Sorted(mapsKeys(q))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	mac := hmac.New(sha256.New, []byte(shopifyTestSecret))
	mac.Write([]byte(strings.Join(parts, "&")))
	q.Set("hmac", hex.EncodeToString(mac.Sum(nil)))
	return q
}

func shopifyCreds(t *testing.T, s *Shopify, saved *[]string) Credentials {
	t.Helper()
	secret, _, err := s.Exchange(t.Context(), signed(url.Values{"code": {"c1"}, "shop": {testShop}, "state": {"x"}}), "")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	return Credentials{SiteID: testShop, Secret: secret, Save: func(_ context.Context, v string) error {
		mu.Lock()
		defer mu.Unlock()
		*saved = append(*saved, v)
		return nil
	}}
}

func TestCleanShop(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"acme", "acme.myshopify.com"},
		{" ACME.myshopify.com ", "acme.myshopify.com"},
		{"https://acme.myshopify.com/admin", "acme.myshopify.com"},
		{"acme.com", ""},
		{"evil.com/acme.myshopify.com", ""},
		{"acme.myshopify.com.evil.com", ""},
		{"ácme", ""},
		{"", ""},
	} {
		got, err := CleanShop(tc.in)
		if got != tc.want || (tc.want == "") != (err != nil) {
			t.Errorf("CleanShop(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
}

func TestShopifyExchangeChecksTheSignatureAndAsksForAnExpiringToken(t *testing.T) {
	f, s := newFakeShopify(t)
	good := signed(url.Values{"code": {"c1"}, "shop": {testShop}, "state": {"x"}, "timestamp": {"1"}})
	tampered := signed(url.Values{"code": {"c1"}, "shop": {testShop}, "state": {"x"}})
	tampered.Set("shop", "other.myshopify.com")
	notShopify := signed(url.Values{"code": {"c1"}, "shop": {"evil.com"}, "state": {"x"}})
	notExact := signed(url.Values{"code": {"c1"}, "shop": {"https://" + testShop + "/x"}, "state": {"x"}})
	for name, q := range map[string]url.Values{"tampered": tampered, "not shopify": notShopify, "not exact": notExact, "unsigned": {"code": {"c1"}, "shop": {testShop}}} {
		if _, _, err := s.Exchange(t.Context(), q, ""); !matches(err, ValidationError("")) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if len(f.forms) != 0 {
		t.Fatalf("token endpoint called for a bad callback: %v", f.forms)
	}
	secret, site, err := s.Exchange(t.Context(), good, "")
	if err != nil {
		t.Fatal(err)
	}
	if site != (Site{ID: testShop, Name: "Acme", URL: "https://acme.com"}) {
		t.Errorf("site = %+v", site)
	}
	if f.forms[0].Get("expiring") != "1" || f.forms[0].Get("code") != "c1" {
		t.Errorf("exchange form = %v", f.forms[0])
	}
	if !strings.Contains(secret, "ref-1") {
		t.Errorf("secret keeps no refresh token: %s", secret)
	}
}

func TestShopifyRefreshesOnceAndStoresTheRotatedToken(t *testing.T) {
	f, s := newFakeShopify(t)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	var saved []string
	c := shopifyCreds(t, s, &saved)
	if _, err := s.Pages(t.Context(), c); err != nil || f.refreshes.Load() != 0 {
		t.Fatalf("fresh token refreshed: %v, %d", err, f.refreshes.Load())
	}
	now = now.Add(58 * time.Minute)
	var wg sync.WaitGroup
	errs := make(chan error, 5)
	for range 5 {
		wg.Go(func() {
			_, err := s.Page(t.Context(), c, "product:gid://shopify/Product/1")
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	failed := 0
	for err := range errs {
		if err != nil {
			failed++
		}
	}
	// Every caller holds the old secret; only one may spend its refresh
	// token, the rest reuse the rotated pair.
	if f.refreshes.Load() != 1 || len(saved) != 1 || !strings.Contains(saved[0], "ref-2") {
		t.Fatalf("refreshes = %d, saved = %v", f.refreshes.Load(), saved)
	}
	if failed != 0 {
		t.Errorf("%d callers failed after the rotation", failed)
	}
}

func TestShopifyPagesAndUpdates(t *testing.T) {
	f, s := newFakeShopify(t)
	var saved []string
	c := shopifyCreds(t, s, &saved)
	pages, err := s.Pages(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0].ID != "page:gid://shopify/Page/7" || pages[0].Title != "About us" || pages[0].URL != "https://"+testShop+"/pages/about" ||
		pages[1].Description != "Old mug" || pages[1].Path != "/products/mug" {
		t.Fatalf("pages = %+v", pages)
	}
	if err := s.Update(t.Context(), c, pages[1], SEO{Title: ptr("Hand-thrown mug")}); err != nil {
		t.Fatal(err)
	}
	if got := *f.products["gid://shopify/Product/1"]; got != (shopifySEO{Title: "Hand-thrown mug", Description: "Old mug"}) {
		t.Errorf("product seo = %+v", got)
	}
	if err := s.Update(t.Context(), c, pages[0], SEO{Title: ptr(""), Description: ptr("Who we are")}); err != nil {
		t.Fatal(err)
	}
	if got := f.pages["gid://shopify/Page/7"]; len(got) != 1 || got["description_tag"] != "Who we are" {
		t.Errorf("page metafields = %v", got)
	}
	for _, id := range []string{"page:gid://shopify/Page/404", "blog:gid://shopify/Blog/1", "product:42"} {
		if _, err := s.Page(t.Context(), c, id); !matches(err, ErrPageGone) {
			t.Errorf("Page(%s) err = %v", id, err)
		}
	}
	f.throttle = true
	if _, err := s.Pages(t.Context(), c); !matches(err, ErrRateLimited) {
		t.Errorf("throttled err = %v", err)
	}
	if err := s.Publish(t.Context(), c); !matches(err, ErrNoPublish) {
		t.Errorf("publish err = %v", err)
	}
}

// Codex review on #401: if storing the rotated pair fails once, a later
// request stores it, so the spent refresh token never strands the store.
func TestShopifyRetriesStoringARotatedToken(t *testing.T) {
	f, s := newFakeShopify(t)
	now := time.Unix(1_800_000_000, 0)
	s.Now = func() time.Time { return now }
	var saved []string
	c := shopifyCreds(t, s, &saved)
	failing := c
	failing.Save = func(context.Context, string) error { return errors.New("database down") }
	now = now.Add(58 * time.Minute)
	if _, err := s.Page(t.Context(), failing, "product:gid://shopify/Product/1"); err == nil {
		t.Fatal("a rotation that could not be stored reported success")
	}
	for range 2 {
		if _, err := s.Page(t.Context(), c, "product:gid://shopify/Product/1"); err != nil {
			t.Fatal(err)
		}
	}
	if f.refreshes.Load() != 1 || len(saved) != 1 || !strings.Contains(saved[0], "ref-2") {
		t.Fatalf("refreshes = %d, saved = %v", f.refreshes.Load(), saved)
	}
}
