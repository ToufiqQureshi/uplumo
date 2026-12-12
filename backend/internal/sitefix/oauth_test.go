package sitefix

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
)

func oauthEnv(t *testing.T) (*env, *fakeShopify, func(ctx context.Context, userID, projectID string) (string, error)) {
	t.Helper()
	e := testEnv(t)
	f, shop := newFakeShopify(t)
	e.svc.Providers[PlatformShopify] = shop
	e.svc.Live = map[string]bool{PlatformShopify: true}
	e.svc.States = States{Key: []byte("test-state-key")}
	e.svc.PublicURL = "https://uplumo.test/"
	access := func(_ context.Context, userID, projectID string) (string, error) {
		if userID == e.user && projectID == e.proj {
			return e.org, nil
		}
		return "", auth.ErrProjectNotFound
	}
	return e, f, access
}

// install starts an install and returns the callback Shopify would send.
func install(t *testing.T, e *env) url.Values {
	t.Helper()
	link, err := e.svc.StartOAuth(t.Context(), e.org, e.proj, e.user, PlatformShopify, "Acme", false)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(link)
	if u.Path != "/admin/oauth/authorize" || u.Query().Get("redirect_uri") != "https://uplumo.test/api/v1/site-fix/oauth/shopify/callback" {
		t.Fatalf("install link = %s", link)
	}
	return signed(url.Values{"code": {"c1"}, "shop": {testShop}, "state": {u.Query().Get("state")}})
}

func TestOAuthStateIsBoundToPersonProjectAndTime(t *testing.T) {
	e, _, access := oauthEnv(t)
	cb := install(t, e)
	other := States{Key: []byte("another-key")}
	forged, _ := other.sign(oauthState{Org: e.org, Project: e.proj, User: e.user, Platform: PlatformShopify, Expires: time.Now().Add(time.Hour).Unix()})
	for _, tc := range []struct {
		name, user, platform, state string
		now                         time.Time
	}{
		{"another person", "intruder", PlatformShopify, cb.Get("state"), time.Now()},
		{"another platform", e.user, PlatformWix, cb.Get("state"), time.Now()},
		{"expired", e.user, PlatformShopify, cb.Get("state"), time.Now().Add(stateLifetime + time.Minute)},
		{"forged", e.user, PlatformShopify, forged, time.Now()},
		{"empty", e.user, PlatformShopify, "", time.Now()},
	} {
		e.svc.Now = func() time.Time { return tc.now }
		q := signed(url.Values{"code": {"c1"}, "shop": {testShop}, "state": {tc.state}})
		if project, err := e.svc.FinishOAuth(t.Context(), tc.user, tc.platform, q, access); project != "" || !matches(err, ValidationError("")) {
			t.Errorf("%s: project %q err %v", tc.name, project, err)
		}
	}
	e.svc.Now = nil
	if st, _ := e.svc.Status(t.Context(), e.org, e.proj, false); st.Connection != nil {
		t.Fatal("a rejected callback connected the site")
	}
	lost := func(context.Context, string, string) (string, error) { return "", auth.ErrProjectNotFound }
	moved := func(context.Context, string, string) (string, error) { return e.otherOrg, nil }
	for name, a := range map[string]func(context.Context, string, string) (string, error){"removed": lost, "moved": moved} {
		if project, err := e.svc.FinishOAuth(t.Context(), e.user, PlatformShopify, cb, a); project != "" || !matches(err, ErrNotFound) {
			t.Errorf("%s project: %q %v", name, project, err)
		}
	}
}

func TestOAuthInstallConnectsAndFixesWithRotatingTokens(t *testing.T) {
	e, f, access := oauthEnv(t)
	e.plans.paid.Store(false)
	if _, err := e.svc.StartOAuth(t.Context(), e.org, e.proj, e.user, PlatformShopify, "acme", false); !matches(err, ErrPlanRequired) {
		t.Fatalf("free plan start err = %v", err)
	}
	e.plans.paid.Store(true)
	if _, err := e.svc.StartOAuth(t.Context(), e.org, e.proj, e.user, PlatformWebflow, "", false); !matches(err, ValidationError("")) {
		t.Errorf("token platform start err = %v", err)
	}
	if project, err := e.svc.FinishOAuth(t.Context(), e.user, PlatformShopify, install(t, e), access); err != nil || project != e.proj {
		t.Fatalf("finish = %q %v", project, err)
	}
	st, err := e.svc.Status(t.Context(), e.org, e.proj, false)
	if err != nil || st.Connection == nil || st.Connection.Platform != PlatformShopify || st.Connection.SiteName != "Acme" || st.Connection.CanPublish {
		t.Fatalf("status = %+v, %v", st.Connection, err)
	}
	var shop *PlatformInfo
	for i := range st.Platforms {
		if st.Platforms[i].ID == PlatformShopify {
			shop = &st.Platforms[i]
		}
	}
	if shop == nil || !shop.Install || !shop.NeedsShop {
		t.Errorf("platforms = %+v", st.Platforms)
	}

	// The hour-long token lapses; the next fix rotates it and stores the new
	// pair, so the one after that needs no refresh.
	e.svc.Providers[PlatformShopify].(*Shopify).Now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	id := "product:gid://shopify/Product/1"
	if _, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: id, Title: ptr("Hand-thrown mug")}); err != nil {
		t.Fatal(err)
	}
	conn, err := e.svc.Repo.connection(t.Context(), e.org, e.proj)
	if err != nil || !strings.Contains(conn.SecretCiphertext, `"r":"ref-2"`) || !strings.HasPrefix(conn.SecretCiphertext, "enc:") {
		t.Fatalf("stored secret = %q, %v", conn.SecretCiphertext, err)
	}
	if f.products["gid://shopify/Product/1"].Title != "Hand-thrown mug" || f.refreshes.Load() != 1 {
		t.Errorf("product = %+v, refreshes = %d", f.products["gid://shopify/Product/1"], f.refreshes.Load())
	}
}

func TestOAuthCallbackRoute(t *testing.T) {
	e, _, access := oauthEnv(t)
	mux := http.NewServeMux()
	asUser := func(id string) func(http.Handler) http.Handler {
		return func(h http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				h.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), auth.User{ID: id})))
			})
		}
	}
	user := e.user
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { asUser(user)(h).ServeHTTP(w, r) })
	}
	Mount(mux, Deps{Service: e.svc, WithSession: withUser, WithProjectAccess: func(h http.Handler) http.Handler { return h },
		AuthorizeProject: access, Logger: slog.New(slog.DiscardHandler)})
	get := func(q url.Values) string {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/site-fix/oauth/shopify/callback?"+q.Encode(), nil))
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("callback = %d %s", rec.Code, rec.Body)
		}
		return rec.Header().Get("Location")
	}
	cb := install(t, e)
	user = "intruder"
	if loc := get(cb); loc != "/" {
		t.Errorf("another person's callback went to %s", loc)
	}
	user = e.user
	bad := url.Values{"code": {"c1"}, "shop": {testShop}, "state": {cb.Get("state")}, "hmac": {"00"}}
	if loc := get(bad); loc != "/p/"+e.proj+"/fix-it?error=install_failed" {
		t.Errorf("unsigned callback went to %s", loc)
	}
	if loc := get(cb); loc != "/p/"+e.proj+"/fix-it?connected=shopify" {
		t.Errorf("good callback went to %s", loc)
	}
}

func TestAppPlatformIsComingSoonUntilLive(t *testing.T) {
	e, _, _ := oauthEnv(t)
	var staff bool
	var staffErr error
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(auth.WithProjectOrganization(r.Context(), e.org), auth.User{ID: e.user})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	mux := http.NewServeMux()
	Mount(mux, Deps{Service: e.svc, WithSession: withUser, WithProjectAccess: func(h http.Handler) http.Handler { return h },
		IsStaff: func(_ context.Context, u auth.User) (bool, error) {
			if u.ID != e.user {
				t.Errorf("staff check for %q", u.ID)
			}
			return staff, staffErr
		}, Logger: slog.New(slog.DiscardHandler)})
	call := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+e.proj+"/site-fix/"+path, strings.NewReader(body)))
		return rec
	}
	soon := func() map[string]PlatformInfo {
		rec := call("status", `{}`)
		var st StatusView
		if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
			t.Fatalf("status = %d %s", rec.Code, rec.Body)
		}
		out := map[string]PlatformInfo{}
		for _, p := range st.Platforms {
			out[p.ID] = p
		}
		return out
	}
	for _, tc := range []struct {
		name       string
		live       map[string]bool
		staff      bool
		wantSoon   bool
		wantCan    bool
		wantStart  int
		wantAnswer string
	}{
		{"in review, customer", nil, false, true, false, http.StatusConflict, "coming_soon"},
		{"in review, other app live", map[string]bool{PlatformWix: true}, false, true, false, http.StatusConflict, "coming_soon"},
		{"in review, staff sees it as soon and can test", nil, true, true, true, http.StatusOK, "admin/oauth/authorize"},
		{"live, customer", map[string]bool{PlatformShopify: true}, false, false, true, http.StatusOK, "admin/oauth/authorize"},
	} {
		e.svc.Live, staff = tc.live, tc.staff
		got := soon()
		if shop := got[PlatformShopify]; shop.Soon != tc.wantSoon || shop.CanConnect != tc.wantCan || got[PlatformWebflow].Soon || !got[PlatformWebflow].CanConnect {
			t.Errorf("%s: soon = %v", tc.name, got)
		}
		rec := call("oauth/start", `{"platform":"shopify","shop":"acme"}`)
		if rec.Code != tc.wantStart || !strings.Contains(rec.Body.String(), tc.wantAnswer) {
			t.Errorf("%s: start = %d %s", tc.name, rec.Code, rec.Body)
		}
	}
	e.svc.Live, staff = nil, false
	if rec := call("connect", `{"platform":"webflow","token":"`+fakeToken+`","siteId":"site1"}`); rec.Code != http.StatusOK {
		t.Errorf("webflow connect while apps are in review = %d %s", rec.Code, rec.Body)
	}
	staffErr = errors.New("db down")
	if rec := call("status", `{}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("status with a failing staff check = %d", rec.Code)
	}
	if rec := call("oauth/start", `{"platform":"shopify","shop":"acme"}`); rec.Code != http.StatusInternalServerError {
		t.Errorf("start with a failing staff check = %d", rec.Code)
	}
}
