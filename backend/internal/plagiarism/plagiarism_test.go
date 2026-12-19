package plagiarism

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// fakeGuard records holds and what each was settled at.
type fakeGuard struct {
	mu       sync.Mutex
	holds    []spend.Request
	customer []float64
	provider []float64
	refuse   error
}

type fakeHold struct{ g *fakeGuard }

func (h fakeHold) Settle(ctx context.Context, usd float64) error {
	return h.SettleProviderCost(ctx, usd, usd, "")
}

func (h fakeHold) SettleProviderCost(_ context.Context, providerUSD, customerUSD float64, _ string) error {
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.g.customer = append(h.g.customer, customerUSD)
	h.g.provider = append(h.g.provider, providerUSD)
	return nil
}

func (g *fakeGuard) Hold(_ context.Context, req spend.Request) (spend.Hold, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.refuse != nil {
		return nil, g.refuse
	}
	g.holds = append(g.holds, req)
	return fakeHold{g}, nil
}

// fakeCopyscape answers like the Copyscape Premium API (JSON fields from
// copyscape.com/api-guide.php).
type fakeCopyscape struct {
	mu       sync.Mutex
	requests []url.Values
	answer   string
	status   int
}

func (f *fakeCopyscape) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	f.mu.Lock()
	f.requests = append(f.requests, r.PostForm)
	answer, status := f.answer, f.status
	f.mu.Unlock()
	if status != 0 {
		w.WriteHeader(status)
	}
	_, _ = w.Write([]byte(answer))
}

const copiedAnswer = `{"querywords":300,"cost":0.04,"count":3,"result":[
	{"url":"https://copier.example/post","title":"Copied post","textsnippet":"... agencies track rankings ...","minwordsmatched":40},
	{"url":"https://www.acme.test/blog","title":"Ours","textsnippet":"...","minwordsmatched":300},
	{"url":"https://big.example/a","title":"Big copy","textsnippet":"...","minwordsmatched":120}]}`

type env struct {
	db             *pgxpool.Pool
	svc            *Service
	guard          *fakeGuard
	cs             *fakeCopyscape
	org, project   string
	other, foreign string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}
	ctx := t.Context()
	db, err := pgdb.Open(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	e := &env{db: db, guard: &fakeGuard{}, cs: &fakeCopyscape{answer: copiedAnswer}, org: "org-" + rand.Text(), other: "org-" + rand.Text(), project: "p-" + rand.Text(), foreign: "p-" + rand.Text()}
	for _, org := range []string{e.org, e.other} {
		if _, err := db.Exec(ctx, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, $1, $1, now())`, org); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.WithoutCancel(ctx), `DELETE FROM organization WHERE id = ANY($1)`, []string{e.org, e.other})
	})
	if _, err := db.Exec(ctx, `INSERT INTO projects (id, organization_id, name, domain) VALUES ($1, $2, 'Acme', 'https://www.acme.test/'), ($3, $4, 'Other', 'other.test')`,
		e.project, e.org, e.foreign, e.other); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(e.cs)
	t.Cleanup(server.Close)
	e.svc = &Service{
		DB:        db,
		Copyscape: &Copyscape{Endpoint: server.URL, User: "acme", Key: "test-key", Client: server.Client()},
		Guard:     e.guard,
		Credits:   testCredits,
		Now:       func() time.Time { return time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC) },
	}
	return e
}

// testCredits rounds up like billing.CreditsForUSD at 1,280 credits a dollar.
func testCredits(usd float64) int64 { return int64(usd*1280 + 0.999) }

func words(n int) string {
	w := make([]string, n)
	for i := range w {
		w[i] = fmt.Sprintf("word%d", i)
	}
	return strings.Join(w, " ")
}

func TestCopyscapePrice(t *testing.T) {
	cases := map[int]float64{60: 0.03, 200: 0.03, 201: 0.04, 300: 0.04, 301: 0.05, 1000: 0.11, 3000: 0.31}
	for n, want := range cases {
		if got := copyscapeUSD(n); got != want {
			t.Errorf("copyscapeUSD(%d) = %v, want %v", n, got, want)
		}
	}
	p := (&Service{Credits: testCredits}).Price()
	if p.MaxWords != plans.PlagiarismMaxWords || len(p.Credits) != 29 || p.Credits[0] != 39 || p.Credits[8] != 141 || p.Credits[28] != 397 {
		t.Fatalf("price = %+v", p)
	}
}

func TestACheckListsOtherSitesAndChargesTheShownPrice(t *testing.T) {
	e := newEnv(t)
	text := words(300)
	credits := testCredits(copyscapeUSD(300))
	got, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: "  " + text + "\n", Credits: credits})
	if err != nil {
		t.Fatal(err)
	}
	if len(e.cs.requests) != 1 {
		t.Fatalf("copyscape called %d times", len(e.cs.requests))
	}
	req := e.cs.requests[0]
	if req.Get("o") != "csearch" || req.Get("f") != "json" || req.Get("t") != text || req.Get("i") != "acme.test" || req.Get("l") != "0.04" || req.Get("k") != "test-key" {
		t.Fatalf("copyscape request = %v", req)
	}
	if got.Words != 300 || got.Largest != 120 || got.Credits != credits || len(got.Sources) != 2 || got.Sources[0].Domain != "big.example" || got.Sources[1].Domain != "copier.example" {
		t.Fatalf("result = %+v (own site must not count; biggest first)", got)
	}
	if len(e.guard.holds) != 1 || e.guard.holds[0].EstimateUSD != 0.04 || e.guard.customer[0] != 0.04 || e.guard.provider[0] != 0.04 {
		t.Fatalf("holds %+v, customer %v, provider %v", e.guard.holds, e.guard.customer, e.guard.provider)
	}
	// The same text again is answered from the saved check: free.
	again, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: strings.ToUpper(text), Credits: credits})
	if err != nil || !again.Reused || again.Credits != 0 || len(again.Sources) != 2 || len(e.cs.requests) != 1 || len(e.guard.holds) != 1 {
		t.Fatalf("again = %+v, %v; calls %d, holds %d", again, err, len(e.cs.requests), len(e.guard.holds))
	}
	// A week later it is bought again.
	e.svc.Now = func() time.Time { return time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC) }
	if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: text, Credits: credits}); err != nil || len(e.cs.requests) != 2 {
		t.Fatalf("after a week: %v, calls %d", err, len(e.cs.requests))
	}
}

func TestFailedSearchesChargeNothingAndAreNotSaved(t *testing.T) {
	cases := []struct{ name, answer string }{
		{"copyscape error", `{"error":"Insufficient credit"}`},
		{"not json", `<html>`},
		{"over the spend limit", `{"error":"Over spend limit","cost":0}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.cs.answer = tc.answer
			_, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: words(100), Credits: testCredits(0.03)})
			if !errors.Is(err, ErrCopyscape) {
				t.Fatalf("err = %v", err)
			}
			if len(e.guard.customer) != 1 || e.guard.customer[0] != 0 {
				t.Fatalf("customer charged %v", e.guard.customer)
			}
			var saved int
			_ = e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_plagiarism_checks WHERE project_id = $1`, e.project).Scan(&saved)
			if saved != 0 {
				t.Fatal("a failed check was saved")
			}
		})
	}
	t.Run("server error", func(t *testing.T) {
		e := newEnv(t)
		e.cs.answer, e.cs.status = "oops", http.StatusBadGateway
		if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: words(100), Credits: testCredits(0.03)}); !errors.Is(err, ErrCopyscape) || e.guard.customer[0] != 0 {
			t.Fatalf("err = %v, charged %v", err, e.guard.customer)
		}
	})
}

func TestChecksThatCannotRunBuyNothing(t *testing.T) {
	e := newEnv(t)
	ok := testCredits(copyscapeUSD(100))
	cases := []struct {
		name, project, text string
		credits             int64
		want                error
	}{
		{"too short", e.project, words(59), ok, nil},
		{"too long", e.project, words(plans.PlagiarismMaxWords + 1), ok, nil},
		{"another workspace's website", e.foreign, words(100), ok, nil},
		{"price shown is stale", e.project, words(100), ok + 1, ErrPriceChanged},
		{"invalid text", e.project, words(100) + " \xff", ok, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := e.svc.Check(t.Context(), e.org, tc.project, Input{Text: tc.text, Credits: tc.credits})
			if !errors.As(err, new(ValidationError)) || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	e.guard.refuse = spend.ErrNoCredits
	if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: words(100), Credits: ok}); !errors.Is(err, spend.ErrNoCredits) {
		t.Fatalf("no credits: %v", err)
	}
	if len(e.cs.requests) != 0 {
		t.Fatalf("copyscape called %d times", len(e.cs.requests))
	}
}

func TestUnicodeTextIsCountedAndSent(t *testing.T) {
	e := newEnv(t)
	text := strings.TrimSpace(strings.Repeat("यह हिंदी वाक्य है ", 20))
	if _, err := e.svc.Check(t.Context(), e.org, e.project, Input{Text: text, Credits: testCredits(0.03)}); err != nil {
		t.Fatal(err)
	}
	if e.cs.requests[0].Get("t") != text || e.cs.requests[0].Get("e") != "UTF-8" {
		t.Fatalf("sent %q", e.cs.requests[0].Get("t"))
	}
}
