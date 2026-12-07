package audit

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
)

// memoryShares mirrors the scoping of the SQL ShareStore.
type memoryShares struct {
	mu     sync.Mutex
	now    time.Time
	nextID int
	rows   []ShareRecord
	tokens map[string]string // token hash -> share id
}

func newMemoryShares(now time.Time) *memoryShares {
	return &memoryShares{now: now, tokens: map[string]string{}}
}

func (m *memoryShares) CreateShare(_ context.Context, organizationID, projectID, auditID string, role Role, days int, createdBy string) (string, ShareRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	token, hash, err := generateToken()
	if err != nil {
		return "", ShareRecord{}, err
	}
	m.nextID++
	record := ShareRecord{
		ID: "share-" + strconv.Itoa(m.nextID), OrganizationID: organizationID, ProjectID: projectID, AuditID: auditID,
		Role: role, TokenHash: hash, CreatedBy: createdBy, CreatedAt: m.now, ExpiresAt: m.now.AddDate(0, 0, days),
	}
	m.rows = append(m.rows, record)
	m.tokens[hash] = record.ID
	return token, record, nil
}

func (m *memoryShares) GetShareByToken(_ context.Context, hash string) (*ShareRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.rows {
		if m.rows[i].ID == m.tokens[hash] && m.rows[i].RevokedAt == nil && m.now.Before(m.rows[i].ExpiresAt) {
			row := m.rows[i]
			return &row, nil
		}
	}
	return nil, nil
}

func (m *memoryShares) ListSharesForAudit(_ context.Context, projectID, auditID string) ([]ShareRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []ShareRecord{}
	for _, row := range m.rows {
		if row.ProjectID == projectID && row.AuditID == auditID && row.RevokedAt == nil && m.now.Before(row.ExpiresAt) {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *memoryShares) RevokeShare(_ context.Context, projectID, auditID, shareID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.rows {
		if m.rows[i].ID == shareID && m.rows[i].ProjectID == projectID && m.rows[i].AuditID == auditID && m.rows[i].RevokedAt == nil {
			now := m.now
			m.rows[i].RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

type fakeLimiter struct {
	allow bool
	keys  []string
}

func (f *fakeLimiter) Allow(_ context.Context, key string, _ int, _ time.Duration) (bool, time.Duration, error) {
	f.keys = append(f.keys, key)
	return f.allow, 42 * time.Second, nil
}

type shareEnv struct {
	mux     *http.ServeMux
	store   *memoryStore
	shares  *memoryShares
	limiter *fakeLimiter
}

// newShareEnv has audit-a (proj-1, completed, developer and content issues)
// and audit-b (proj-2, completed, its own issue). The middleware authorizes
// whichever project the URL names, like requireProjectAccess does for a member.
func newShareEnv(t *testing.T) *shareEnv {
	t.Helper()
	store := newMemoryStore()
	config, _ := MarshalAuditConfig(Config{MaxPages: 50, LighthouseStrategy: LighthouseNone})
	seed := func(id, project, start string, issues []DetectedIssue) {
		if err := store.CreateAudit(t.Context(), CreateAuditInput{
			ID: id, ProjectID: project, StartedByUserID: "user-1", StartURL: start,
			WorkflowInstanceID: id, Config: config, PagesTotal: 10,
		}); err != nil {
			t.Fatal(err)
		}
		store.issues[id] = issues
		if err := store.CompleteAudit(t.Context(), id, id, 10, true); err != nil {
			t.Fatal(err)
		}
	}
	seed("audit-a", "proj-1", "https://a.example.com/", []DetectedIssue{
		{IssueType: IssueMissingViewport, PageURL: "https://a.example.com/x"},
		{IssueType: IssueMissingH1, PageURL: "https://a.example.com/y"},
	})
	seed("audit-b", "proj-2", "https://b.example.com/", []DetectedIssue{
		{IssueType: IssueMissingViewport, PageURL: "https://b.example.com/secret"},
	})
	service := newTestService(store, &recordingScheduler{}, nil, nil, nil, false, nil)
	env := &shareEnv{store: store, shares: newMemoryShares(time.Now().UTC().Truncate(time.Second)), limiter: &fakeLimiter{allow: true}}
	env.mux = http.NewServeMux()
	Mount(env.mux, Deps{
		Logger: discardLogger(), Service: service, Shares: env.shares, Limiter: env.limiter,
		PublicURL: &url.URL{Scheme: "https", Host: "uplumo.test"},
		ClientIP:  func(*http.Request) string { return "203.0.113.9" },
		WithSession: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), auth.User{ID: "user-1"})))
			})
		},
		WithProjectAccess: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(r.Context(), "org-1")))
			})
		},
	})
	return env
}

func (e *shareEnv) do(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, req)
	return rec
}

func (e *shareEnv) create(t *testing.T, project, audit, role string, days int) shareCreateResponse {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"auditId": audit, "role": role, "expiresInDays": days})
	rec := e.do(http.MethodPost, "/api/v1/projects/"+project+"/audit/shares/create", string(body))
	if rec.Code != http.StatusOK {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
	var out shareCreateResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *shareEnv) revoke(project, audit, shareID string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"auditId": audit, "shareId": shareID})
	return e.do(http.MethodPost, "/api/v1/projects/"+project+"/audit/shares/revoke", string(body))
}

func tokenOf(t *testing.T, link string) string {
	t.Helper()
	token, ok := strings.CutPrefix(link, "https://uplumo.test/r/audit/")
	if !ok || token == "" {
		t.Fatalf("link = %q", link)
	}
	return token
}

func (e *shareEnv) public(token string) *httptest.ResponseRecorder {
	return e.do(http.MethodGet, "/api/v1/public/audit-reports/"+token, "")
}

func assertPrivateHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	for key, want := range map[string]string{
		"Cache-Control": "no-store", "X-Robots-Tag": "noindex, nofollow", "Referrer-Policy": "no-referrer",
	} {
		if got := rec.Header().Get(key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestPublicReportServesOnlyThatAuditAndRole(t *testing.T) {
	env := newShareEnv(t)
	created := env.create(t, "proj-1", "audit-a", "developer", 30)
	if created.Role != RoleDeveloper || created.ExpiresAt != env.shares.now.AddDate(0, 0, 30).Format(time.RFC3339) {
		t.Fatalf("created = %+v", created)
	}
	rec := env.public(tokenOf(t, created.URL))
	if rec.Code != http.StatusOK {
		t.Fatalf("public = %d %s", rec.Code, rec.Body)
	}
	assertPrivateHeaders(t, rec)
	var report RoleReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Role != RoleDeveloper || report.Audit.ID != "audit-a" {
		t.Fatalf("report = %+v", report.Audit)
	}
	if len(report.Issues) != 1 || report.Issues[0].Type != "missing-viewport" {
		t.Fatalf("developer issues = %+v, want only missing-viewport", report.Issues)
	}
	if report.Issues[0].Snippet == "" {
		t.Error("developer report has no snippet for missing-viewport")
	}
	for _, leak := range []string{"b.example.com", "missing-h1", "audit-b"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Errorf("response leaks %q", leak)
		}
	}
	if len(env.limiter.keys) != 1 || env.limiter.keys[0] != "audit-report:203.0.113.9" {
		t.Errorf("limiter keys = %v", env.limiter.keys)
	}
}

func TestPublicReportUnavailableLooksTheSame(t *testing.T) {
	env := newShareEnv(t)
	expired := env.create(t, "proj-1", "audit-a", "seo", 1)
	revoked := env.create(t, "proj-1", "audit-a", "content", 30)
	live := env.create(t, "proj-1", "audit-a", "content", 30)

	if rec := env.revoke("proj-1", "audit-a", revoked.ID); rec.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	env.shares.now = env.shares.now.AddDate(0, 0, 2) // past the 1-day link
	if rec := env.public(tokenOf(t, live.URL)); rec.Code != http.StatusOK {
		t.Fatalf("live link = %d", rec.Code)
	}

	var bodies []string
	for name, token := range map[string]string{
		"expired": tokenOf(t, expired.URL), "revoked": tokenOf(t, revoked.URL),
		"wrong": "not-a-real-token", "too long": strings.Repeat("a", maxTokenLength+1),
	} {
		rec := env.public(token)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", name, rec.Code)
		}
		assertPrivateHeaders(t, rec)
		bodies = append(bodies, rec.Body.String())
	}
	for _, body := range bodies[1:] {
		if body != bodies[0] {
			t.Fatalf("404 bodies differ: %q vs %q", body, bodies[0])
		}
	}
}

func TestPublicReportRateLimited(t *testing.T) {
	env := newShareEnv(t)
	created := env.create(t, "proj-1", "audit-a", "seo", 30)
	env.limiter.allow = false
	rec := env.public(tokenOf(t, created.URL))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") != "42" {
		t.Fatalf("limited = %d retry %q", rec.Code, rec.Header().Get("Retry-After"))
	}
	assertPrivateHeaders(t, rec)
	if strings.Contains(rec.Body.String(), "issues") {
		t.Error("rate limited response carried report data")
	}
}

func TestSharesRefuseAnotherProjectsAudit(t *testing.T) {
	env := newShareEnv(t)
	own := env.create(t, "proj-1", "audit-a", "seo", 30)

	// A member of proj-2 (a different workspace) names audit-a under their own project.
	if rec := env.do(http.MethodPost, "/api/v1/projects/proj-2/audit/shares/create", `{"auditId":"audit-a","role":"seo","expiresInDays":30}`); rec.Code != http.StatusNotFound {
		t.Errorf("create = %d, want 404", rec.Code)
	}
	if rec := env.do(http.MethodPost, "/api/v1/projects/proj-2/audit/shares/list", `{"auditId":"audit-a"}`); rec.Code != http.StatusNotFound {
		t.Errorf("list = %d, want 404", rec.Code)
	}
	if rec := env.revoke("proj-2", "audit-a", own.ID); rec.Code != http.StatusNotFound {
		t.Errorf("revoke = %d, want 404", rec.Code)
	}
	// Their own audit, but another audit's share id.
	if rec := env.revoke("proj-2", "audit-b", own.ID); rec.Code != http.StatusNotFound {
		t.Errorf("revoke across audits = %d, want 404", rec.Code)
	}
	if rec := env.revoke("proj-1", "audit-a", "does-not-exist"); rec.Code != http.StatusNotFound {
		t.Errorf("revoke unknown = %d, want 404", rec.Code)
	}
	if len(env.shares.rows) != 1 || env.shares.rows[0].RevokedAt != nil {
		t.Fatalf("shares changed: %+v", env.shares.rows)
	}
	if rec := env.public(tokenOf(t, own.URL)); rec.Code != http.StatusOK {
		t.Fatalf("own link stopped working: %d", rec.Code)
	}
	if env.shares.rows[0].OrganizationID != "org-1" {
		t.Errorf("organization = %q, want org-1", env.shares.rows[0].OrganizationID)
	}
}

func TestListShares(t *testing.T) {
	env := newShareEnv(t)
	env.create(t, "proj-1", "audit-a", "seo", 7)
	env.create(t, "proj-2", "audit-b", "content", 7)
	env.create(t, "proj-1", "audit-a", "developer", 1)
	revoked := env.create(t, "proj-1", "audit-a", "content", 7)
	if rec := env.revoke("proj-1", "audit-a", revoked.ID); rec.Code != http.StatusOK {
		t.Fatalf("revoke = %d", rec.Code)
	}
	env.shares.now = env.shares.now.AddDate(0, 0, 2) // the 1-day link has expired
	rec := env.do(http.MethodPost, "/api/v1/projects/proj-1/audit/shares/list", `{"auditId":"audit-a"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d", rec.Code)
	}
	var out struct{ Shares []map[string]any }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Shares) != 1 || out.Shares[0]["role"] != "seo" {
		t.Fatalf("list body = %s err %v", rec.Body, err)
	}
	if _, leaked := out.Shares[0]["url"]; leaked || strings.Contains(rec.Body.String(), "token") {
		t.Errorf("list exposes the link: %s", rec.Body)
	}
}

func TestCreateShareValidation(t *testing.T) {
	env := newShareEnv(t)
	for name, test := range map[string]struct {
		path, body string
		want       int
	}{
		"bad role":     {"/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-a","role":"admin","expiresInDays":30}`, 400},
		"zero days":    {"/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-a","role":"seo","expiresInDays":0}`, 400},
		"91 days":      {"/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-a","role":"seo","expiresInDays":91}`, 400},
		"unknown json": {"/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-a","role":"seo","expiresInDays":5,"x":1}`, 400},
		"no audit":     {"/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"nope","role":"seo","expiresInDays":5}`, 404},
	} {
		if rec := env.do(http.MethodPost, test.path, test.body); rec.Code != test.want {
			t.Errorf("%s = %d, want %d", name, rec.Code, test.want)
		}
	}
	if len(env.shares.rows) != 0 {
		t.Fatalf("invalid requests created %d shares", len(env.shares.rows))
	}
	for _, days := range []int{1, 90} {
		env.create(t, "proj-1", "audit-a", "developer", days)
	}
}

func TestCreateShareNeedsFinishedAuditAndCapsLinks(t *testing.T) {
	env := newShareEnv(t)
	seedRunningAudit(t, env.store) // audit-1 in proj-1, still running
	if rec := env.do(http.MethodPost, "/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-1","role":"seo","expiresInDays":5}`); rec.Code != http.StatusConflict {
		t.Errorf("running audit = %d, want 409", rec.Code)
	}
	for range maxActiveSharesPerAudit {
		env.create(t, "proj-1", "audit-a", "seo", 5)
	}
	if rec := env.do(http.MethodPost, "/api/v1/projects/proj-1/audit/shares/create", `{"auditId":"audit-a","role":"seo","expiresInDays":5}`); rec.Code != http.StatusConflict {
		t.Errorf("26th link = %d, want 409", rec.Code)
	}
}

func TestShareRoutesUnavailableWithoutStore(t *testing.T) {
	mux := http.NewServeMux()
	passthrough := func(next http.Handler) http.Handler { return next }
	Mount(mux, Deps{Logger: discardLogger(), Service: newTestService(newMemoryStore(), &recordingScheduler{}, nil, nil, nil, false, nil), WithSession: passthrough, WithProjectAccess: passthrough})
	for path, body := range map[string]string{
		"create": `{"auditId":"a","role":"seo","expiresInDays":5}`,
		"list":   `{"auditId":"a"}`,
		"revoke": `{"auditId":"a","shareId":"s"}`,
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/v1/projects/p/audit/shares/"+path, strings.NewReader(body)))
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("shares/%s = %d, want 503", path, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/v1/public/audit-reports/abc", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("public without store = %d, want 404", rec.Code)
	}
}

func TestPublicReportLeavesOutIgnoredIssues(t *testing.T) {
	env := newShareEnv(t)
	if err := env.store.IgnoreIssue(t.Context(), "proj-1", IssueMissingViewport, "https://a.example.com/x", nil); err != nil {
		t.Fatal(err)
	}
	created := env.create(t, "proj-1", "audit-a", "developer", 30)
	rec := env.public(tokenOf(t, created.URL))
	if rec.Code != http.StatusOK {
		t.Fatalf("public = %d %s", rec.Code, rec.Body)
	}
	var report RoleReport
	if err := json.Unmarshal(rec.Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Issues) != 0 || report.Summary.Total != 0 {
		t.Fatalf("ignored issue still shared: %+v", report.Issues)
	}
}
