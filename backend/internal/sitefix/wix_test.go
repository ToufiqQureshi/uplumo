package sitefix

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	wixInstance   = "inst-1"
	wixTestSecret = "wix-test-secret"
)

// fakeWix serves the token, instance and Item SEO Tags endpoints.
type fakeWix struct {
	mu          sync.Mutex
	tokenCalls  int
	items       map[string][]wixTag
	draftOnly   bool
	notReady    bool
	lastPatch   map[string]any
	listCursors []string
}

func newFakeWix(t *testing.T) (*fakeWix, *Wix) {
	t.Helper()
	f := &fakeWix{items: map[string][]wixTag{
		"home":  {{Type: "meta", Props: map[string]string{"name": "robots", "content": "noindex"}}, {Type: "title", Children: "Old home"}},
		"about": nil,
	}}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	w := NewWix("app-1", wixTestSecret, srv.Client())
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
	case "/oauth2/token":
		if in["instance_id"] != wixInstance || in["client_secret"] != wixTestSecret {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		f.tokenCalls++
		write(map[string]any{"access_token": "app-token", "expires_in": 14400})
		return
	case "/apps/v1/instance":
		if r.Header.Get("Authorization") != "app-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		write(map[string]any{"instance": map[string]string{"instanceId": wixInstance},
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
	case f.notReady:
		w.WriteHeader(http.StatusPreconditionRequired)
		write(map[string]any{"message": "site is not published"})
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

// signInstance builds a signedInstance the way Wix does: base64url
// HMAC-SHA256 of the base64url JSON, no padding.
func signInstance(secret, instanceID string, at time.Time) string {
	raw, _ := json.Marshal(map[string]any{"instanceId": instanceID, "signDate": at.UTC().Format(time.RFC3339Nano), "permissions": "OWNER"})
	data := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(data))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) + "." + data
}

func TestWixInstallLinkKeepsStateOnTheReturnURL(t *testing.T) {
	_, w := newFakeWix(t)
	w.ShareURLID = "share-1"
	link, err := w.AuthorizeURL("st", "https://uplumo.com/cb?x=1", "")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	back, _ := url.Parse(u.Query().Get("postInstallationUrl"))
	if u.Query().Get("appId") != "app-1" || u.Query().Get("shareUrlId") != "share-1" ||
		back.Host != "uplumo.com" || back.Path != "/cb" || back.Query().Get("state") != "st" || back.Query().Get("x") != "1" {
		t.Errorf("install link = %s", link)
	}
	w.ShareURLID = ""
	if link, _ := w.AuthorizeURL("st", "https://uplumo.com/cb", ""); strings.Contains(link, "shareUrlId") {
		t.Errorf("listed app link carries shareUrlId: %s", link)
	}
}

func TestWixInstallTrustsOnlyAFreshInstanceWixSigned(t *testing.T) {
	f, w := newFakeWix(t)
	now := time.Unix(1_800_000_000, 0)
	w.Now = func() time.Time { return now }
	good := signInstance(wixTestSecret, wixInstance, now.Add(-time.Minute))
	tampered := good[:len(good)-2] + "AA"
	for name, q := range map[string]url.Values{
		"missing signature":   {"instanceId": {wixInstance}},
		"missing instance":    {"signedInstance": {good}},
		"wrong secret":        {"instanceId": {wixInstance}, "signedInstance": {signInstance("other-secret", wixInstance, now)}},
		"tampered data":       {"instanceId": {wixInstance}, "signedInstance": {tampered}},
		"other instance":      {"instanceId": {"someone-else"}, "signedInstance": {good}},
		"old signature":       {"instanceId": {wixInstance}, "signedInstance": {signInstance(wixTestSecret, wixInstance, now.Add(-stateLifetime-time.Minute))}},
		"signed in future":    {"instanceId": {wixInstance}, "signedInstance": {signInstance(wixTestSecret, wixInstance, now.Add(time.Hour))}},
		"not a signed string": {"instanceId": {wixInstance}, "signedInstance": {"nodot"}},
	} {
		if _, _, err := w.Exchange(t.Context(), q, ""); !matches(err, ValidationError("")) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if f.tokenCalls != 0 {
		t.Fatalf("token requested for an unverified install: %d", f.tokenCalls)
	}
	secret, site, err := w.Exchange(t.Context(), url.Values{"instanceId": {wixInstance}, "signedInstance": {good}, "state": {"st"}}, "")
	if err != nil || secret != wixInstance || site != (Site{ID: "site-9", Name: "Studio", URL: "https://studio.com"}) {
		t.Fatalf("exchange = %q, %+v, %v", secret, site, err)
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

func TestWixSiteNotReadyIsExplainedNotAnOutage(t *testing.T) {
	f, w := newFakeWix(t)
	c := Credentials{SiteID: "site-9", Secret: wixInstance}
	f.notReady = true
	if _, err := w.Pages(t.Context(), c); !matches(err, errWixNotReady) || matches(err, ErrPlatformDown) {
		t.Errorf("pages err = %v", err)
	}
	if err := w.Update(t.Context(), c, Page{ID: "home"}, SEO{Title: ptr("x")}); !matches(err, ValidationError("")) {
		t.Errorf("update err = %v", err)
	}
}
