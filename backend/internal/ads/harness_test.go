package ads

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
	"github.com/toufiqqureshi/uplumo/backend/internal/kv"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

const clientID = "1234567890"

func adsDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	source := os.Getenv("TEST_DATABASE_URL")
	if source == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required in CI")
		}
		t.Skip("TEST_DATABASE_URL is unavailable")
	}
	pool, err := pgxpool.New(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func adsRedis(t *testing.T) *redis.Client {
	t.Helper()
	url := os.Getenv("TEST_REDIS_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_REDIS_URL required in CI")
		}
		t.Skip("TEST_REDIS_URL is unavailable")
	}
	client, err := kv.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func fixture(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// fakeBilling stands in for the billing service.
type fakeBilling struct{ unlimited bool }

func (b fakeBilling) IsUnlimited(context.Context, string) (bool, error) { return b.unlimited, nil }
func (b fakeBilling) AdsCanBuy(context.Context, string) (bool, error)   { return true, nil }

// fakeGoogle is an httptest Google Ads API. It counts the operations Google
// would count; it records any request that carries a developer-token header,
// which Google no longer wants.
type fakeGoogle struct {
	srv *httptest.Server
	t   *testing.T

	noToken, searches, mutations, mutateOps, suggests, lists atomic.Int64
	mutateStatus, failStatus                                 atomic.Int32
	failBody                                                 string
	doubleBudget                                             atomic.Bool

	mu       sync.Mutex
	locale   string
	live     Draft
	currency map[string]string
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	g := &fakeGoogle{t: t, currency: map[string]string{}}
	g.srv = httptest.NewServer(http.HandlerFunc(g.handle))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *fakeGoogle) setLive(d Draft) {
	g.mu.Lock()
	g.live = d
	g.mu.Unlock()
}

func (g *fakeGoogle) lastLocale() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.locale
}

func (g *fakeGoogle) handle(w http.ResponseWriter, r *http.Request) {
	if len(r.Header.Values("developer-token")) > 0 {
		g.noToken.Add(1)
	}
	if status := int(g.failStatus.Load()); status != 0 {
		if g.failBody != "" {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, g.failBody)
			return
		}
	}
	if r.Header.Get("Authorization") != "Bearer fake-provider-token" {
		g.t.Error("Google request lacked the expected grant")
	}
	switch {
	case r.URL.Path == "/customers:listAccessibleCustomers":
		g.lists.Add(1)
		_, _ = io.WriteString(w, fixture(g.t, "list_accessible_customers.json"))
	case r.URL.Path == "/geoTargetConstants:suggest":
		g.suggests.Add(1)
		var body struct {
			Locale string `json:"locale"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		g.mu.Lock()
		g.locale = body.Locale
		g.mu.Unlock()
		_, _ = io.WriteString(w, fixture(g.t, "suggest_geo.json"))
	case strings.HasSuffix(r.URL.Path, ":mutate"):
		g.mutate(w, r)
	default:
		g.search(w, r)
	}
}

func (g *fakeGoogle) mutate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Operations     []map[string]json.RawMessage `json:"mutateOperations"`
		PartialFailure bool                         `json:"partialFailure"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.PartialFailure || len(body.Operations) == 0 {
		g.t.Errorf("bad mutate: %v", err)
		w.WriteHeader(400)
		return
	}
	g.mutations.Add(1)
	g.mutateOps.Add(int64(len(body.Operations)))
	if status := int(g.mutateStatus.Load()); status != 0 {
		w.WriteHeader(status)
		return
	}
	if len(body.Operations) > 1 {
		if !strings.Contains(string(body.Operations[1]["campaignOperation"]), `"status":"PAUSED"`) {
			g.t.Error("submit created a serving campaign")
		}
		time.Sleep(30 * time.Millisecond)
		_, _ = io.WriteString(w, fixture(g.t, "mutate_create.json"))
		return
	}
	var op struct {
		Campaign struct {
			Update struct {
				ResourceName string `json:"resourceName"`
			} `json:"update"`
		} `json:"campaignOperation"`
	}
	_ = json.Unmarshal(mustMarshal(body.Operations[0]), &op)
	_, _ = fmt.Fprintf(w, `{"mutateOperationResponses":[{"campaignResult":{"resourceName":%q}}]}`, op.Campaign.Update.ResourceName)
}

func mustMarshal(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

func (g *fakeGoogle) search(w http.ResponseWriter, r *http.Request) {
	g.searches.Add(1)
	var body struct {
		Query string `json:"query"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case strings.Contains(body.Query, "FROM customer"):
		id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/customers/"), "/googleAds:search")
		currency := g.currency[id]
		if currency == "" {
			currency = "USD"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{"customer": map[string]any{
			"id": id, "descriptiveName": "Test account " + id, "currencyCode": currency, "timeZone": "UTC", "testAccount": true, "status": "ENABLED"}}}})
	case strings.Contains(body.Query, "FROM conversion_action"):
		_, _ = io.WriteString(w, `{"results":[{"conversionAction":{"id":"456","resourceName":"customers/1234567890/conversionActions/456","name":"Lead","category":"SUBMIT_LEAD_FORM"}}]}`)
	case strings.Contains(body.Query, "FROM language_constant"):
		_, _ = io.WriteString(w, `{"results":[{"languageConstant":{"id":"1000","name":"English"}}]}`)
	case strings.Contains(body.Query, "metrics.all_conversions"):
		_, _ = io.WriteString(w, `{"results":[{"metrics":{"allConversions":2}}]}`)
	case strings.Contains(body.Query, "metrics.cost_micros"):
		_, _ = io.WriteString(w, `{"results":[{"metrics":{"costMicros":"50000000","clicks":"10","impressions":"100"}}]}`)
	case strings.Contains(body.Query, "campaign.name LIKE"):
		_, _ = io.WriteString(w, `{"results":[{"campaign":{"id":"123"}}]}`)
	default:
		g.mu.Lock()
		live := g.live
		g.mu.Unlock()
		budget := live.BudgetMicros
		if g.doubleBudget.Load() {
			budget *= 2
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{map[string]any{
			"campaign":       map[string]any{"status": "PAUSED", "startDateTime": live.Start, "endDateTime": live.End},
			"campaignBudget": map[string]string{"totalAmountMicros": fmt.Sprint(budget)},
		}}})
	}
}

// env is one workspace with a project, a Google grant and an Ads service
// talking to the fake Google.
type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	scope  Scope
	svc    *Service
	google *fakeGoogle
	mux    *http.ServeMux
	draft  Draft
}

type envOptions struct {
	unlimited bool
	quota     Quota
	fxURL     string
	redis     bool
}

func newEnv(t *testing.T, opt envOptions) *env {
	t.Helper()
	pool := adsDB(t)
	cipher, err := google.NewTokenCipher("test", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := cipher.Encrypt("fake-provider-token")
	if err != nil {
		t.Fatal(err)
	}
	stamp := fmt.Sprint(time.Now().UnixNano())
	scope := Scope{"ads-org-" + stamp, "ads-project-" + stamp, "ads-user-" + stamp}
	if _, err := pool.Exec(t.Context(), `INSERT INTO "user" (id,name,email,email_verified,created_at,updated_at) VALUES ($1,'Test',$2,true,now(),now())`, scope.User, stamp+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// Tables keyed by a plain project id have no foreign key to clear them.
		for _, table := range []string{"go_rank_tracking_configs", "go_saved_keywords", "go_audits"} {
			if _, err := pool.Exec(ctx, `DELETE FROM `+table+` WHERE project_id=$1`, scope.Project); err != nil {
				t.Error(err)
			}
		}
		if _, err := pool.Exec(ctx, `DELETE FROM organization WHERE id=$1`, scope.Organization); err != nil {
			t.Error(err)
		}
		if _, err := pool.Exec(ctx, `DELETE FROM "user" WHERE id=$1`, scope.User); err != nil {
			t.Error(err)
		}
	})
	if _, err := pool.Exec(t.Context(), `INSERT INTO organization (id,name,slug,created_at) VALUES ($1,'Test',$1,now())`, scope.Organization); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO projects (id,organization_id,name,domain) VALUES ($1,$2,'Test','example.invalid')`, scope.Project, scope.Organization); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `INSERT INTO account(id,user_id,provider_id,account_id,access_token,access_token_expires_at,created_at,updated_at)
		VALUES ($2,$2,'google-ads','google-user',$1,now()+interval '1 hour',now(),now())`, sealed, scope.User); err != nil {
		t.Fatal(err)
	}
	g := newFakeGoogle(t)
	quota := opt.quota
	quota.DB = pool
	if quota.Now == nil {
		// Each test counts on a day of its own so runs never share a total.
		day := freshDay(t, pool)
		quota.Now = func() time.Time { return day }
	}
	fx := FX{URL: opt.fxURL}
	if opt.redis {
		fx.Redis = adsRedis(t)
	}
	svc := &Service{
		Repo:      Repository{DB: pool},
		Providers: map[string]Provider{ProviderGoogle: Client{BaseURL: g.srv.URL, HTTP: g.srv.Client()}},
		Tokens:    &google.TokenService{Pool: pool, Cipher: cipher},
		Quota:     quota,
		FX:        fx,
		Billing:   fakeBilling{unlimited: opt.unlimited},
	}
	now := time.Now().UTC()
	e := &env{t: t, pool: pool, scope: scope, svc: svc, google: g, draft: Draft{
		ConversionAction: "customers/1234567890/conversionActions/456", PoliticalDeclaration: true, Name: "Local search", LandingPage: "https://example.invalid/contact",
		LocationID: "2840", LanguageID: "1000", Keywords: []string{"accounting service"},
		Headlines:    []string{"Local accounting", "Talk to an accountant", "Book an appointment"},
		Descriptions: []string{"Book a consultation.", "Review available services."}, BudgetMicros: 140_000_000, MaxCPCMicros: 1_000_000,
		Start: now.Add(24 * time.Hour).Format(dateTime), End: now.Add(15 * 24 * time.Hour).Format(dateTime)}}
	g.setLive(e.draft)
	handler := Handler{Service: svc, OAuth: &google.OAuthService{}, Logger: slog.New(slog.NewTextHandler(testLog{t}, nil)), Origin: DashboardOrigin, MainOrigin: "https://uplumo.com",
		Currency: func(*http.Request) string { return plans.USD }}
	e.mux = http.NewServeMux()
	middleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role := r.Header.Get("X-Test-Role")
			if role == "" {
				role = "owner"
			}
			ctx := auth.WithUser(r.Context(), auth.User{ID: scope.User, OrganizationID: scope.Organization, Role: role})
			next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(ctx, scope.Organization)))
		})
	}
	handler.Mount(e.mux, middleware, func(n http.Handler) http.Handler { return n })
	return e
}

// grantAds gives the workspace an Uplumo Ads tier.
func (e *env) grantAds(packID string, start, until time.Time, periods int) {
	e.t.Helper()
	if _, err := e.pool.Exec(e.t.Context(), `INSERT INTO go_ads_access (organization_id,pack_id,period_start,active_until,periods) VALUES ($1,$2,$3,$4,$5)
		ON CONFLICT (organization_id) DO UPDATE SET pack_id=$2,period_start=$3,active_until=$4,periods=$5`, e.scope.Organization, packID, start, until, periods); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) activeTier(packID string) {
	e.t.Helper()
	e.grantAds(packID, time.Now().Add(-time.Hour), time.Now().Add(29*24*time.Hour), 1)
}

func (e *env) connect(currency string) {
	e.t.Helper()
	if err := e.svc.Repo.Connect(e.t.Context(), e.scope, ProviderGoogle, Account{ID: clientID, Currency: currency, TimeZone: "UTC", Test: true}, "google-user", "", 0); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) request(method, path, origin, role string, value any, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	data, _ := json.Marshal(value)
	r := httptest.NewRequestWithContext(e.t.Context(), method, "https://uplumo.com/api/v1/projects/"+e.scope.Project+"/ads"+path, strings.NewReader(string(data)))
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Test-Role", role)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	rec := httptest.NewRecorder()
	e.mux.ServeHTTP(rec, r)
	return rec
}

// post sends a POST as the workspace owner from the Ads dashboard.
func (e *env) post(path string, value any, headers ...string) *httptest.ResponseRecorder {
	e.t.Helper()
	return e.request("POST", path, DashboardOrigin, "", value, headers...)
}

func (e *env) expect(rec *httptest.ResponseRecorder, status int) {
	e.t.Helper()
	if rec.Code != status {
		e.t.Fatalf("status %d, expected %d: %s", rec.Code, status, rec.Body.String())
	}
}

// storedCampaign stores a campaign Google already holds, in state.
func (e *env) storedCampaign(id, providerID, state string, budget int64) Campaign {
	e.t.Helper()
	d := e.draft
	d.BudgetMicros = budget
	data, _ := json.Marshal(d)
	if _, err := e.pool.Exec(e.t.Context(), `INSERT INTO go_ads_campaigns (id,provider,project_id,organization_id,customer_id,draft,state,provider_id)
		VALUES ($1,'google',$2,$3,$4,$5,$7,$6)`, id, e.scope.Project, e.scope.Organization, clientID, data, providerID, state); err != nil {
		e.t.Fatal(err)
	}
	c, err := e.svc.Repo.campaign(e.t.Context(), e.scope, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return c
}

// opsToday is how many Google operations the workspace has reserved today.
func (e *env) opsToday() int {
	e.t.Helper()
	left, limit, err := e.svc.Quota.Left(e.t.Context(), e.scope.Organization, ProviderGoogle)
	if err != nil {
		e.t.Fatal(err)
	}
	return limit - left
}

// googleOps is every operation the fake Google counted.
func (e *env) googleOps() int {
	g := e.google
	return int(g.searches.Load() + g.suggests.Load() + g.lists.Load() + g.mutateOps.Load())
}

// testLog sends server logs to the test output.
type testLog struct{ t *testing.T }

func (l testLog) Write(p []byte) (int, error) {
	l.t.Helper()
	l.t.Log(strings.TrimSpace(string(p)))
	return len(p), nil
}

// freshDay is a far-future UTC day nothing else counted on: its rows are
// cleared first so a run never inherits another run's totals.
func freshDay(t *testing.T, pool *pgxpool.Pool) time.Time {
	t.Helper()
	day := time.Date(2100, 1, 1, 12, 0, 0, 0, time.UTC).AddDate(0, 0, int(time.Now().UnixNano()%30000))
	if _, err := pool.Exec(t.Context(), `DELETE FROM go_ads_api_usage WHERE day = $1`, day.Format(time.DateOnly)); err != nil {
		t.Fatal(err)
	}
	return day
}
