package sitefix

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const wixInstance = "inst-1"

// fakeWix serves the OAuth, instance and Item SEO Tags endpoints.
type fakeWix struct {
	mu          sync.Mutex
	tokenCalls  int
	items       map[string][]wixTag
	draftOnly   bool
	lastPatch   map[string]any
	reportedID  string
	listCursors []string
}

func newFakeWix(t *testing.T) (*fakeWix, *Wix) {
	t.Helper()
	f := &fakeWix{reportedID: wixInstance, items: map[string][]wixTag{
		"home":  {{Type: "meta", Props: map[string]string{"name": "robots", "content": "noindex"}}, {Type: "title", Children: "Old home"}},
		"about": nil,
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	w := NewWix("app-1", "wix-test-secret", srv.Client())
	w.BaseURL, w.Installer = srv.URL, srv.URL+"/installer"
	return f, w
}

func (f *fakeWix) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch r.URL.Path {
	case "/oauth/access":
		if in["code"] != "good" || in["client_secret"] != "wix-test-secret" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		write(map[string]string{"access_token": "install-token"})
		return
	case "/oauth2/token":
		if in["instance_id"] != wixInstance {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.tokenCalls++
		write(map[string]any{"access_token": "app-token", "expires_in": 14400})
		return
	case "/apps/v1/instance":
		if r.Header.Get("Authorization") != "install-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		write(map[string]any{"instance": map[string]string{"instanceId": f.reportedID},
			"site": map[string]string{"siteId": "site-9", "siteDisplayName": "Studio", "url": "https://studio.com"}})
		return
	}
	if r.Header.Get("Authorization") != "app-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/promote/seo/v1/item-seo-tags/STATIC_PAGE")
	id = strings.TrimPrefix(id, "/")
	item := func(id string) map[string]any {
		return map[string]any{"itemId": id, "tags": f.items[id], "resolvedTags": []any{
			map[string]any{"tag": map[string]any{"type": "title", "children": strings.ToUpper(id) + " | Studio"}},
			map[string]any{"tag": map[string]any{"type": "link", "props": map[string]string{"rel": "canonical", "href": "https://studio.com/" + id}}},
		}}
	}
	switch {
	case id == "":
		f.listCursors = append(f.listCursors, r.URL.Query().Get("paging.cursor"))
		if r.URL.Query().Get("paging.cursor") == "" {
			write(map[string]any{"itemSeoTags": []any{item("home")}, "pagingMetadata": map[string]any{"hasNext": true, "cursors": map[string]string{"next": "c2"}}})
			return
		}
		write(map[string]any{"itemSeoTags": []any{item("about")}, "pagingMetadata": map[string]any{"hasNext": false}})
	case f.items[id] == nil && id != "about":
		w.WriteHeader(http.StatusNotFound)
	case r.Method == http.MethodPatch:
		f.lastPatch = in
		raw, _ := json.Marshal(in["itemSeoTags"].(map[string]any)["tags"])
		var tags []wixTag
		_ = json.Unmarshal(raw, &tags)
		f.items[id] = tags
		if f.draftOnly {
			w.WriteHeader(http.StatusPreconditionRequired)
			write(map[string]any{"details": map[string]any{"applicationError": map[string]string{"code": wixDraftOnly}}})
			return
		}
		write(map[string]any{"itemSeoTags": item(id)})
	default:
		write(map[string]any{"itemSeoTags": item(id)})
	}
}

func TestWixInstallBindsTheInstanceWixReports(t *testing.T) {
	f, w := newFakeWix(t)
	link, _ := w.AuthorizeURL("st", "https://uplumo.com/cb", "")
	if u, _ := url.Parse(link); u.Query().Get("state") != "st" || u.Query().Get("appId") != "app-1" || u.Query().Get("redirectUrl") != "https://uplumo.com/cb" {
		t.Errorf("install link = %s", link)
	}
	if _, _, err := w.Exchange(t.Context(), url.Values{"code": {"bad"}}, ""); !matches(err, ValidationError("")) {
		t.Errorf("bad code err = %v", err)
	}
	if _, _, err := w.Exchange(t.Context(), url.Values{"code": {"good"}, "instanceId": {"someone-else"}}, ""); !matches(err, ValidationError("")) {
		t.Errorf("mismatched instance err = %v", err)
	}
	secret, site, err := w.Exchange(t.Context(), url.Values{"code": {"good"}, "instanceId": {wixInstance}}, "")
	if err != nil || secret != wixInstance || site != (Site{ID: "site-9", Name: "Studio", URL: "https://studio.com"}) {
		t.Fatalf("exchange = %q, %+v, %v", secret, site, err)
	}
	f.reportedID = ""
	if _, _, err := w.Exchange(t.Context(), url.Values{"code": {"good"}}, ""); !matches(err, ValidationError("")) {
		t.Errorf("no instance err = %v", err)
	}
}

func TestWixListsPagesAndReusesItsToken(t *testing.T) {
	f, w := newFakeWix(t)
	now := time.Unix(1_800_000_000, 0)
	w.Now = func() time.Time { return now }
	c := Credentials{SiteID: "site-9", Secret: wixInstance}
	pages, err := w.Pages(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 2 || pages[0] != (Page{ID: "home", Name: "HOME | Studio", Path: "/home", URL: "https://studio.com/home", Title: "Old home", SEOTitle: "Old home", Editable: true}) ||
		pages[1].Title != "ABOUT | Studio" || pages[1].SEOTitle != "" {
		t.Fatalf("pages = %+v", pages)
	}
	if strings.Join(f.listCursors, ",") != ",c2" {
		t.Errorf("cursors = %v", f.listCursors)
	}
	if _, err := w.Page(t.Context(), c, "home"); err != nil || f.tokenCalls != 1 {
		t.Fatalf("token calls = %d, err = %v", f.tokenCalls, err)
	}
	now = now.Add(4 * time.Hour)
	if _, err := w.Page(t.Context(), c, "home"); err != nil || f.tokenCalls != 2 {
		t.Errorf("expiring token not renewed: calls = %d, err = %v", f.tokenCalls, err)
	}
	if _, err := w.Page(t.Context(), c, "gone"); !matches(err, ErrPageGone) {
		t.Errorf("missing page err = %v", err)
	}
}

func TestWixUpdateKeepsOtherTagsAndPublishesThePage(t *testing.T) {
	f, w := newFakeWix(t)
	c := Credentials{SiteID: "site-9", Secret: wixInstance}
	if err := w.Update(t.Context(), c, Page{ID: "home"}, SEO{Description: ptr("Pottery classes")}); err != nil {
		t.Fatal(err)
	}
	want := []wixTag{
		{Type: "meta", Props: map[string]string{"name": "robots", "content": "noindex"}},
		{Type: "title", Children: "Old home"},
		{Type: "meta", Props: map[string]string{"name": "description", "content": "Pottery classes"}},
	}
	raw, _ := json.Marshal(f.items["home"])
	wantRaw, _ := json.Marshal(want)
	if string(raw) != string(wantRaw) || f.lastPatch["publish"] != true || f.lastPatch["fieldMask"] != "tags" {
		t.Fatalf("tags = %s, patch = %v", raw, f.lastPatch)
	}
	if err := w.Update(t.Context(), c, Page{ID: "home"}, SEO{Title: ptr("")}); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.Page(t.Context(), c, "home"); p.SEOTitle != "" || p.Title != "HOME | Studio" || p.Description != "Pottery classes" {
		t.Errorf("after clearing title: %+v", p)
	}
	f.draftOnly = true
	if err := w.Update(t.Context(), c, Page{ID: "about"}, SEO{Title: ptr("About the studio")}); err != nil {
		t.Errorf("unpublished site err = %v", err)
	}
	if err := w.Publish(t.Context(), c); !matches(err, ErrNoPublish) {
		t.Errorf("publish err = %v", err)
	}
}
