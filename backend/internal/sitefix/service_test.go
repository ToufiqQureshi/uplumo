package sitefix

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

// plainCipher marks the text so a test can see it was encrypted.
type plainCipher struct{}

func (plainCipher) Encrypt(s string) (string, error) { return "enc:" + s, nil }
func (plainCipher) Decrypt(s string) (string, error) {
	if !strings.HasPrefix(s, "enc:") {
		return "", errors.New("not encrypted")
	}
	return strings.TrimPrefix(s, "enc:"), nil
}

type switchPlans struct{ paid atomic.Bool }

func (p *switchPlans) HasPaidPlan(context.Context, string) (bool, error) { return p.paid.Load(), nil }

type env struct {
	svc                       *Service
	fake                      *fakeWebflow
	plans                     *switchPlans
	org, otherOrg, user, proj string
}

func testEnv(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgdb.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	suffix := rand.Text()
	e := &env{org: "fix-org-" + suffix, otherOrg: "fix-other-" + suffix, user: "fix-user-" + suffix, proj: "fix-proj-" + suffix, plans: &switchPlans{}}
	e.plans.paid.Store(true)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organization(id,name,slug,created_at) VALUES($1,'W',$1,now()),($2,'O',$2,now())`, []any{e.org, e.otherOrg}},
		{`INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Acme','acme.com')`, []any{e.proj, e.org}},
	} {
		if _, err := db.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organization WHERE id = ANY($1)`, []string{e.org, e.otherOrg})
	})
	var wf Webflow
	e.fake, wf = newFakeWebflow(t, 3)
	e.fake.pages["page000"].SEO = webflowSEO{Title: "Home", Description: "Old description"}
	e.svc = &Service{Repo: Repository{DB: db}, Cipher: plainCipher{}, Plans: e.plans, Providers: map[string]Provider{PlatformWebflow: wf}}
	return e
}

func (e *env) connect(t *testing.T) {
	t.Helper()
	if _, err := e.svc.Connect(t.Context(), e.org, e.proj, e.user, ConnectInput{Platform: PlatformWebflow, Token: " " + fakeToken + "\n", SiteID: "site1"}); err != nil {
		t.Fatal(err)
	}
}

func ptr(s string) *string { return &s }

// matches is errors.Is, with any ValidationError matching ValidationError("").
func matches(err, want error) bool {
	if _, isInvalid := errors.AsType[ValidationError](want); isInvalid {
		_, ok := errors.AsType[ValidationError](err)
		return ok
	}
	return errors.Is(err, want)
}

func TestConnectStoresOnlyAnAcceptedTokenEncrypted(t *testing.T) {
	e := testEnv(t)
	for _, tc := range []struct {
		name string
		in   ConnectInput
		want error
	}{
		{"wrong token", ConnectInput{Platform: PlatformWebflow, Token: "nope", SiteID: "site1"}, ErrBadToken},
		{"site the token cannot reach", ConnectInput{Platform: PlatformWebflow, Token: fakeToken, SiteID: "other"}, ValidationError("")},
		{"platform not set up", ConnectInput{Platform: PlatformWix, Token: fakeToken, SiteID: "site1"}, ErrPlatformMissing},
		{"token with spaces inside", ConnectInput{Platform: PlatformWebflow, Token: "a b", SiteID: "site1"}, ValidationError("")},
	} {
		_, err := e.svc.Connect(t.Context(), e.org, e.proj, e.user, tc.in)
		if !matches(err, tc.want) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	if st, err := e.svc.Status(t.Context(), e.org, e.proj, false); err != nil || st.Connection != nil {
		t.Fatalf("a refused connect was stored: %+v %v", st, err)
	}
	e.connect(t)
	var secret string
	if err := e.svc.Repo.DB.QueryRow(t.Context(), `SELECT secret_ciphertext FROM go_site_fix_connections WHERE project_id=$1`, e.proj).Scan(&secret); err != nil || secret != "enc:"+fakeToken {
		t.Fatalf("stored secret = %q %v", secret, err)
	}
	st, err := e.svc.Status(t.Context(), e.org, e.proj, false)
	if err != nil || st.Connection == nil || st.Connection.SiteURL != "https://acme.com" || !st.Connection.CanPublish || len(st.Platforms) != 1 {
		t.Fatalf("status = %+v %v", st, err)
	}
	if _, err := e.svc.Status(t.Context(), e.otherOrg, e.proj, false); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other workspace status err = %v", err)
	}
	if _, err := e.svc.Pages(t.Context(), e.otherOrg, e.proj); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("other workspace pages err = %v", err)
	}
}

func TestApplyRecordsOldValueAndUndoPutsItBack(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	pages, err := e.svc.Pages(t.Context(), e.org, e.proj)
	if err != nil || len(pages) != 3 {
		t.Fatalf("pages = %+v %v", pages, err)
	}
	res, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page000", Title: ptr("  Acme   chai — the best tea in town "), Description: ptr("Old description")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Fixes) != 1 || res.Fixes[0].Field != FieldTitle || res.Fixes[0].OldValue != "Home" || res.Fixes[0].NewValue != "Acme chai — the best tea in town" {
		t.Fatalf("fixes = %+v (an unchanged description must not be a fix)", res.Fixes)
	}
	if got := e.fake.page("page000").SEO; got.Title != "Acme chai — the best tea in town" || got.Description != "Old description" {
		t.Fatalf("live seo = %+v", got)
	}
	if res.Page.Title != "Acme chai — the best tea in town" {
		t.Fatalf("page = %+v", res.Page)
	}
	if _, err := e.svc.Undo(t.Context(), e.otherOrg, e.proj, res.Fixes[0].ID); err == nil {
		t.Fatal("another workspace undid a fix")
	}
	fix, err := e.svc.Undo(t.Context(), e.org, e.proj, res.Fixes[0].ID)
	if err != nil || fix.Status != StatusUndone || fix.UndoneAt == nil {
		t.Fatalf("undo = %+v %v", fix, err)
	}
	if got := e.fake.page("page000").SEO.Title; got != "Home" {
		t.Fatalf("title after undo = %q", got)
	}
	if _, err := e.svc.Undo(t.Context(), e.org, e.proj, res.Fixes[0].ID); err == nil {
		t.Fatal("undid twice")
	}
	history, err := e.svc.History(t.Context(), e.org, e.proj)
	if err != nil || len(history) != 1 || history[0].Status != StatusUndone {
		t.Fatalf("history = %+v %v", history, err)
	}
}

func TestUndoNeverOverwritesALaterEditOnTheSite(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	res, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page001", Description: ptr("A description written in Uplumo")})
	if err != nil {
		t.Fatal(err)
	}
	e.fake.mu.Lock()
	e.fake.pages["page001"].SEO.Description = "Edited in Webflow later"
	e.fake.mu.Unlock()
	writes := e.fake.writes()
	if _, err := e.svc.Undo(t.Context(), e.org, e.proj, res.Fixes[0].ID); !errors.Is(err, ErrChangedSince) {
		t.Fatalf("undo err = %v", err)
	}
	if e.fake.writes() != writes || e.fake.page("page001").SEO.Description != "Edited in Webflow later" {
		t.Fatal("undo wrote over the customer's later edit")
	}
}

func TestApplyValidationAndTemplates(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	template := "col"
	e.fake.pages["page002"].CollectionID = &template
	for _, tc := range []struct {
		name string
		in   ApplyInput
		want error
	}{
		{"nothing to change", ApplyInput{PageID: "page000"}, ValidationError("")},
		{"blank title", ApplyInput{PageID: "page000", Title: ptr("   ")}, ValidationError("")},
		{"huge title", ApplyInput{PageID: "page000", Title: ptr(strings.Repeat("ü", maxTitleRunes+1))}, ValidationError("")},
		{"template page", ApplyInput{PageID: "page002", Title: ptr("New")}, ErrNotEditable},
		{"gone page", ApplyInput{PageID: "nope", Title: ptr("New")}, ErrPageGone},
	} {
		_, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, tc.in)
		if !matches(err, tc.want) {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	if e.fake.writes() != 0 {
		t.Fatalf("rejected input reached Webflow: %d writes", e.fake.writes())
	}
	// A title at the limit, in a non-Latin script, is accepted.
	if _, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page000", Title: ptr(strings.Repeat("चा", maxTitleRunes/2))}); err != nil {
		t.Fatal(err)
	}
}

func TestDoubleClickRecordsOneFix(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	e.fake.readDelay = 50 * time.Millisecond
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page000", Title: ptr("Same new title")}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	history, err := e.svc.History(t.Context(), e.org, e.proj)
	if err != nil || len(history) != 1 || e.fake.writes() != 1 {
		t.Fatalf("history = %d writes = %d err = %v, want 1 and 1", len(history), e.fake.writes(), err)
	}
}

func TestPlanGateAndPublish(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	if err := e.svc.Publish(t.Context(), e.org, e.proj); err != nil || len(e.fake.publishes) != 1 {
		t.Fatalf("publish err = %v publishes = %d", err, len(e.fake.publishes))
	}
	e.plans.paid.Store(false)
	if _, err := e.svc.Pages(t.Context(), e.org, e.proj); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("free pages err = %v", err)
	}
	if _, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page000", Title: ptr("x title")}); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("free apply err = %v", err)
	}
	if err := e.svc.Disconnect(t.Context(), e.org, e.proj); err != nil {
		t.Fatal(err)
	}
	if st, _ := e.svc.Status(t.Context(), e.org, e.proj, false); st.Connection != nil || st.Allowed {
		t.Fatalf("status after disconnect = %+v", st)
	}
}

func TestIssuesCountCharacters(t *testing.T) {
	for _, tc := range []struct {
		page Page
		want string
	}{
		{Page{}, "missing-title,missing-meta-description"},
		{Page{Title: strings.Repeat("चा", 25), Description: strings.Repeat("मसाला ", 20)}, ""},
		{Page{Title: "Hi", Description: strings.Repeat("x", 161)}, "title-too-short,meta-description-too-long"},
	} {
		if got := strings.Join(Issues(tc.page), ","); got != tc.want {
			t.Errorf("issues = %q, want %q", got, tc.want)
		}
	}
}

func TestHandlerRoutes(t *testing.T) {
	e := testEnv(t)
	mux := http.NewServeMux()
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(auth.WithProjectOrganization(r.Context(), e.org), auth.User{ID: e.user})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	pass := func(h http.Handler) http.Handler { return h }
	Mount(mux, Deps{Service: e.svc, WithSession: withUser, WithProjectAccess: pass, Logger: slog.New(slog.DiscardHandler)})
	call := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+e.proj+"/site-fix/"+path, bytes.NewBufferString(body)))
		return rec
	}
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"pages", `{}`, http.StatusConflict},
		{"sites", `{"platform":"webflow","token":"bad"}`, http.StatusBadRequest},
		{"sites", `{"platform":"webflow","token":"` + fakeToken + `"}`, http.StatusOK},
		{"connect", `{"platform":"webflow","token":"` + fakeToken + `","siteId":"site1"}`, http.StatusOK},
		{"pages", `{}`, http.StatusOK},
		{"apply", `{"pageId":"page001","title":"A brand new title"}`, http.StatusOK},
		{"apply", `not json`, http.StatusBadRequest},
		{"history", `{}`, http.StatusOK},
		{"publish", `{}`, http.StatusOK},
	} {
		rec := call(tc.path, tc.body)
		if rec.Code != tc.code {
			t.Errorf("%s %s = %d %s", tc.path, tc.body, rec.Code, rec.Body)
		}
		if strings.Contains(rec.Body.String(), fakeToken) {
			t.Errorf("%s answer contains the token", tc.path)
		}
	}
	var st StatusView
	rec := call("status", `{}`)
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || st.Connection == nil {
		t.Fatalf("status = %s", rec.Body)
	}
	e.fake.mu.Lock()
	e.fake.status = http.StatusTooManyRequests
	e.fake.mu.Unlock()
	if rec := call("pages", `{}`); rec.Code != http.StatusTooManyRequests || strings.Contains(rec.Body.String(), "secret detail") {
		t.Fatalf("rate limit = %d %s", rec.Code, rec.Body)
	}
}

// Codex review on #400: a token that reaches several Webflow sites must not
// let a project change a page of a site it did not connect.
func TestApplyRefusesAPageOfAnotherSite(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	e.fake.mu.Lock()
	e.fake.pages["foreign"] = &webflowPage{ID: "foreign", SiteID: "other-site", Title: "Theirs", Slug: "theirs"}
	e.fake.mu.Unlock()
	if _, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "foreign", Title: ptr("Not yours")}); !errors.Is(err, ErrPageGone) {
		t.Fatalf("err = %v", err)
	}
	if e.fake.writes() != 0 || e.fake.page("foreign").SEO.Title != "" {
		t.Fatal("a page of an unconnected site was changed")
	}
}

// Codex review on #400: a save that changes nothing answers "fixes": [],
// never null, which the screen's schema would reject.
func TestApplyThatChangesNothingAnswersAnEmptyList(t *testing.T) {
	e := testEnv(t)
	e.connect(t)
	res, err := e.svc.Apply(t.Context(), e.org, e.proj, e.user, ApplyInput{PageID: "page000", Title: ptr("Home")})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	if !strings.Contains(string(raw), `"fixes":[]`) {
		t.Fatalf("answer = %s", raw)
	}
}
