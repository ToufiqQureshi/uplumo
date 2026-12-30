package opportunities

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL must be set in CI")
		}
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	pool, err := pgdb.Open(t.Context(), url)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	return pool
}

// fakeDFS is DataForSEO as an httptest server: it answers the four endpoints
// a run uses, reports a cost per task like the real one, and counts what it
// was asked, so a test can assert the exact paid calls.
type fakeDFS struct {
	srv *httptest.Server
	mu  sync.Mutex

	labs, post, get, parse int // requests per endpoint
	postTasks              int // tasks inside the task_post requests
	poisonedPages          int // extra pages billed for resolve_poisoned_results
	paidTasks              int // tasks the provider billed
	labsKeywords           [][]string
	parsed                 []string

	parseDelay            time.Duration // how long a page read takes
	inflight, maxInflight int

	failLabs    bool
	failSerpFor map[string]bool
	failParse   bool
	keywordOf   map[string]string
}

func newFakeDFS(t *testing.T) *fakeDFS {
	f := &fakeDFS{failSerpFor: map[string]bool{}, keywordOf: map[string]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDFS) counts() (labs, post, get, parse, paid int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.labs, f.post, f.get, f.parse, f.paidTasks
}

func reply(w http.ResponseWriter, tasks ...map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"status_code": 20000, "status_message": "Ok.", "tasks": tasks})
}

func (f *fakeDFS) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.URL.Path == "/v3/dataforseo_labs/google/keyword_overview/live":
		f.labs++
		var in []struct {
			Keywords []string `json:"keywords"`
		}
		_ = json.Unmarshal(body, &in)
		f.labsKeywords = append(f.labsKeywords, in[0].Keywords)
		cost := 0.012 + 0.00012*float64(len(in[0].Keywords))
		path := []string{"v3", "dataforseo_labs", "google", "keyword_overview", "live"}
		if f.failLabs {
			f.paidTasks++
			reply(w, map[string]any{"status_code": 40501, "path": path, "cost": 0.0})
			return
		}
		f.paidTasks++
		items := []map[string]any{}
		for i, k := range in[0].Keywords {
			items = append(items, map[string]any{"keyword": k,
				"keyword_info":       map[string]any{"search_volume": 1000 + i, "cpc": 1.5},
				"keyword_properties": map[string]any{"keyword_difficulty": 40 + i},
				"search_intent_info": map[string]any{"main_intent": "commercial"}})
		}
		reply(w, map[string]any{"status_code": 20000, "path": path, "cost": cost, "result": []map[string]any{{"items": items}}})
	case r.URL.Path == "/v3/serp/google/organic/task_post":
		f.post++
		var in []struct {
			Keyword string `json:"keyword"`
			Tag     string `json:"tag"`
			Depth   int    `json:"depth"`
			// A pointer: left out, DataForSEO turns it on and bills a page more.
			Poisoned *bool `json:"resolve_poisoned_results"`
		}
		_ = json.Unmarshal(body, &in)
		f.postTasks += len(in)
		tasks := []map[string]any{}
		for _, t := range in {
			f.paidTasks++
			id := "task-" + rand.Text()
			f.keywordOf[id] = t.Keyword
			cost := 0.0006
			if t.Poisoned == nil || *t.Poisoned {
				cost = 0.0012
				f.poisonedPages++
			}
			tasks = append(tasks, map[string]any{"id": id, "status_code": 20100, "cost": cost,
				"path": []string{"v3", "serp", "google", "organic", "task_post"}, "data": map[string]any{"tag": t.Tag}})
		}
		reply(w, tasks...)
	case strings.HasPrefix(r.URL.Path, "/v3/serp/google/organic/task_get/advanced/"):
		f.get++
		id := strings.TrimPrefix(r.URL.Path, "/v3/serp/google/organic/task_get/advanced/")
		if f.failSerpFor[f.keywordOf[id]] {
			reply(w, map[string]any{"status_code": 40501, "status_message": "Invalid Field", "cost": 0.0, "path": []string{"v3"}})
			return
		}
		items := []map[string]any{{"type": "people_also_ask", "items": []map[string]any{{"title": "Is " + f.keywordOf[id] + " worth it?"}}}}
		for i, d := range []string{"rival1.com", "example.com", "rival2.com", "rival3.com", "rival4.com"} {
			items = append(items, map[string]any{"type": "organic", "rank_group": i + 1, "domain": d, "url": "https://" + d + "/" + strings.ReplaceAll(f.keywordOf[id], " ", "-"), "title": d})
		}
		reply(w, map[string]any{"status_code": 20000, "cost": 0.0006, "path": []string{"v3"}, "result": []map[string]any{{"items": items}}})
	case r.URL.Path == "/v3/on_page/content_parsing/live":
		f.parse++
		var in []struct {
			URL string `json:"url"`
		}
		_ = json.Unmarshal(body, &in)
		f.parsed = append(f.parsed, in[0].URL)
		f.paidTasks++
		f.inflight++
		f.maxInflight = max(f.maxInflight, f.inflight)
		delay := f.parseDelay
		f.mu.Unlock()
		time.Sleep(delay)
		f.mu.Lock()
		f.inflight--
		path := []string{"v3", "on_page", "content_parsing", "live"}
		if f.failParse {
			reply(w, map[string]any{"status_code": 40501, "path": path, "cost": 0.0})
			return
		}
		reply(w, map[string]any{"status_code": 20000, "path": path, "cost": 0.00015, "result": []map[string]any{{"items": []map[string]any{{
			"page_content": map[string]any{"main_topic": []map[string]any{{"h_title": "Sizing guide", "main_title": "Title"}, {"h_title": "Care"}}}}}}}})
	default:
		http.NotFound(w, r)
	}
}

type fakeSource struct {
	mu          sync.Mutex
	inputsCalls int
	metricCalls int
	inputs      func() *gsc.OpportunityInputs
	metrics     func(query, page string) (gsc.PageMetrics, bool, error)
	err         error
}

func (s *fakeSource) GetOpportunityInputs(context.Context, string, string, []string) (*gsc.OpportunityInputs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.inputsCalls++
	if s.err != nil {
		return nil, s.err
	}
	return s.inputs(), nil
}

func (s *fakeSource) GetQueryMetrics(_ context.Context, _, _, query, page string) (gsc.PageMetrics, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.metricCalls++
	if s.metrics == nil {
		return gsc.PageMetrics{}, false, nil
	}
	return s.metrics(query, page)
}

type connected struct{ err error }

func (c connected) GetByProjectID(context.Context, string, string) (gsc.Connection, error) {
	return gsc.Connection{SiteURL: "https://example.com/"}, c.err
}

type planLimit struct {
	mu sync.Mutex
	n  int
}

func (p *planLimit) WeeklyOpportunityLimit(context.Context, string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.n, nil
}

type pages struct{}

func (pages) Headings(context.Context, string, string) ([]string, error) {
	return []string{"Care"}, nil
}

// strikingInputs is a site with n searches sitting just off page one, the
// biggest first, each on its own page.
func strikingInputs(n int) func() *gsc.OpportunityInputs {
	return func() *gsc.OpportunityInputs {
		in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true, CTRCurve: map[int]float64{5: 0.1}}
		for i := range n {
			page := fmt.Sprintf("https://example.com/p%d", i)
			in.Queries = append(in.Queries, gsc.OpportunityQuery{Query: fmt.Sprintf("kw%d", i), Impressions: float64(5000 - i*100), Clicks: 10, Position: 12,
				Pages: []gsc.OpportunityPage{{Page: page, Impressions: float64(5000 - i*100), Clicks: 10, Position: 12}}})
		}
		return in
	}
}

type fixture struct {
	t       *testing.T
	pool    *pgxpool.Pool
	svc     *Service
	dfs     *fakeDFS
	src     *fakeSource
	plan    *planLimit
	ledger  *billing.CreditLedgerService
	org     string
	project string
	now     time.Time
}

type fixtureOptions struct {
	limit    int
	credits  int64
	location int
	language string
	noDFS    bool
}

// wednesday is a fixed "now": Wednesday 9 Dec 2026, 12:00 UTC (ISO week 50).
var wednesday = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func newFixture(t *testing.T, o fixtureOptions) *fixture {
	t.Helper()
	pool := testPool(t)
	ctx := t.Context()
	if o.location == 0 {
		o.location, o.language = 2840, "en"
	}
	fx := &fixture{t: t, pool: pool, dfs: newFakeDFS(t), src: &fakeSource{inputs: strikingInputs(12)}, plan: &planLimit{n: o.limit},
		ledger: billing.NewCreditLedgerService(pool), org: "opp-org-" + rand.Text(), project: "opp-proj-" + rand.Text(), now: wednesday}
	fx.insertOrg(fx.org)
	fx.insertProject(fx.org, fx.project, "example.com", o.location, o.language)
	if o.credits > 0 {
		if err := fx.ledger.AddCredits(ctx, fx.org, o.credits, "test grant"); err != nil {
			t.Fatal(err)
		}
	}
	logger := slog.New(slog.DiscardHandler)
	guard, err := billing.NewSpendGuard(pool, fx.ledger, 1e9, true, logger)
	if err != nil {
		t.Fatal(err)
	}
	client, err := dataforseo.NewClient(dataforseo.Options{BaseURL: fx.dfs.srv.URL, APIKey: base64.StdEncoding.EncodeToString([]byte("test:secret")),
		Recorder: dataforseo.NewUsageRecorder(pool), Guard: guard, MaxRetries: 1})
	if err != nil {
		t.Fatal(err)
	}
	fx.svc = &Service{Store: Store{DB: pool}, Source: fx.src, Connections: connected{}, Plans: fx.plan, Credits: fx.ledger,
		Pages: pages{}, Drafts: contenteditor.Repository{DB: pool}, Logger: logger, Now: func() time.Time { return fx.now }}
	if !o.noDFS {
		fx.svc.Enricher = &Enricher{Client: client, Logger: logger, PollWaits: []time.Duration{time.Millisecond, time.Millisecond},
			Sleep: func(context.Context, time.Duration) error { return nil }}
	}
	return fx
}

func (fx *fixture) insertOrg(org string) {
	fx.t.Helper()
	if _, err := fx.pool.Exec(fx.t.Context(), `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, 'Opp test', $1, now())`, org); err != nil {
		fx.t.Fatal(err)
	}
	fx.t.Cleanup(func() {
		_, _ = fx.pool.Exec(context.WithoutCancel(fx.t.Context()), `DELETE FROM organization WHERE id = $1`, org)
	})
}

func (fx *fixture) insertProject(org, id, domain string, location int, language string) {
	fx.t.Helper()
	if _, err := fx.pool.Exec(fx.t.Context(), `INSERT INTO projects (id, organization_id, name, domain, location_code, language_code) VALUES ($1, $2, 'Example Store', $3, $4, $5)`,
		id, org, domain, location, language); err != nil {
		fx.t.Fatal(err)
	}
}

// useFree marks the site's free run as already used, so the next run is paid.
func (fx *fixture) useFree() {
	fx.t.Helper()
	if _, err := fx.pool.Exec(fx.t.Context(), `INSERT INTO go_opportunity_free_runs (organization_id, site_key, run_id) VALUES ($1, 'example.com', 'seed')`, fx.org); err != nil {
		fx.t.Fatal(err)
	}
}

func (fx *fixture) due() DueSchedule {
	return DueSchedule{ScheduleRow: ScheduleRow{ProjectID: fx.project, OrgID: fx.org, Enabled: true, Weekday: 3},
		Project: Project{ID: fx.project, Name: "Example Store", Domain: "example.com", LocationCode: 2840, LanguageCode: "en"}}
}

// runScheduled claims and finishes one scheduled run, and returns it.
func (fx *fixture) runScheduled() Run {
	fx.t.Helper()
	d := fx.due()
	if p, err := fx.svc.Store.ProjectInfo(fx.t.Context(), fx.org, fx.project); err == nil {
		d.Project = p
	}
	started, err := fx.svc.StartScheduled(fx.t.Context(), d)
	if err != nil || !started {
		fx.t.Fatalf("StartScheduled = %v, %v", started, err)
	}
	fx.svc.Wait()
	run, err := fx.svc.Store.LatestRun(fx.t.Context(), fx.org, fx.project)
	if err != nil || run == nil {
		fx.t.Fatalf("latest run = %v, %v", run, err)
	}
	return *run
}

func (fx *fixture) balance() int64 {
	fx.t.Helper()
	b, err := fx.ledger.GetBalance(fx.t.Context(), fx.org)
	if err != nil {
		fx.t.Fatal(err)
	}
	return b
}

func (fx *fixture) opportunities() []Opportunity {
	fx.t.Helper()
	o, err := fx.svc.Store.LatestOpportunities(fx.t.Context(), fx.org, fx.project)
	if err != nil {
		fx.t.Fatal(err)
	}
	return o
}

func (fx *fixture) usageRows() int {
	fx.t.Helper()
	var n int
	if err := fx.pool.QueryRow(fx.t.Context(), `SELECT count(*) FROM go_dataforseo_usage WHERE organization_id = $1`, fx.org).Scan(&n); err != nil {
		fx.t.Fatal(err)
	}
	return n
}

func (fx *fixture) providerSpendUSD() float64 {
	fx.t.Helper()
	var usd float64
	if err := fx.pool.QueryRow(fx.t.Context(), `SELECT COALESCE(sum(cost_usd), 0)::float8 FROM go_provider_spend WHERE organization_id = $1`, fx.org).Scan(&usd); err != nil {
		fx.t.Fatal(err)
	}
	return usd
}
