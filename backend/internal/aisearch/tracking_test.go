package aisearch

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/jobs"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend/spendtest"
)

func validTracking() TrackingConfig {
	return TrackingConfig{Brand: "Acme", Domain: "acme.com", Competitors: []TrackedBrand{{"Other", "other.com"}}, Prompts: []TrackedPrompt{{Text: "Which service should I choose?", Topic: "General"}}, Engines: []string{"chat_gpt", "gemini"}, LocationCode: 2840, LanguageCode: "en", Interval: "weekly", MaxCreditsPerRun: 10}
}
func TestTrackingRejectsInvalidPaidInputs(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*TrackingConfig)
	}{
		{"private domain", func(c *TrackingConfig) { c.Domain = "localhost" }},
		{"unknown engine", func(c *TrackingConfig) { c.Engines = []string{"unknown"} }},
		{"invalid country", func(c *TrackingConfig) { c.LocationCode = 1 }},
		{"invalid language", func(c *TrackingConfig) { c.LanguageCode = "nonsense" }},
		{"empty prompts", func(c *TrackingConfig) { c.Prompts = nil }},
		{"duplicate whitespace", func(c *TrackingConfig) {
			c.Prompts = append(c.Prompts, TrackedPrompt{Text: "Which  service should I choose?"})
		}},
		{"oversize prompt", func(c *TrackingConfig) { c.Prompts[0].Text = strings.Repeat("🙂", 251) }},
		{"paused schedule", func(c *TrackingConfig) { c.Enabled = true; c.Prompts[0].Paused = true }},
		{"own competitor", func(c *TrackingConfig) { c.Competitors[0].Domain = c.Domain }},
		{"unsupported interval", func(c *TrackingConfig) { c.Interval = "hourly" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := validTracking()
			tc.change(&c)
			if c.validate() == nil {
				t.Fatal("invalid paid request accepted")
			}
		})
	}
}
func TestTrackingEstimateAndFairScope(t *testing.T) {
	c := validTracking()
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	e := c.estimate()
	if e.Answers != 2 || e.Credits != 4 || e.MonthlyCredits != 18 {
		t.Fatalf("estimate=%+v", e)
	}
	same := validTracking()
	same.Prompts[0].Topic = "Renamed"
	same.Interval = "daily"
	same.Enabled = true
	same.MaxCreditsPerRun = 999
	if trackingScope(c) != trackingScope(same) {
		t.Fatal("topic or schedule changed comparison cohort")
	}
	same.Prompts[0].Text = "Another exact question"
	if trackingScope(c) == trackingScope(same) {
		t.Fatal("different prompts must not be compared")
	}
	c.Engines = []string{"claude"}
	// One prompt on one model API answer: its $0.10 ceiling, 128 credits (it was
	// $0.50, 640 credits, ten times what an answer bills).
	if c.estimate().Credits != 128 {
		t.Fatal("model API ceiling missing")
	}
}
func TestTrackingEvidenceSeparatesCitationsFromMentions(t *testing.T) {
	got, err := parseTrackingAnswer([]byte(`{"markdown":"Compare services [acme.com](https://acme.com).","sources":[{"url":"javascript:alert(1)"},{"url":"https://acme.com/guide"},{"url":"https://acme.com/guide"}]}`), "gemini")
	text, citations := got.Text, got.Citations
	if err != nil || len(citations) != 1 {
		t.Fatalf("citations=%+v err=%v", citations, err)
	}
	if mentionsBrand(trackingProse(text), "Acme") {
		t.Fatal("citation-only brand counted as prose mention")
	}
	if !mentionsBrand(trackingProse("**Acme** is named here."), "Acme") {
		t.Fatal("genuine mention disappeared")
	}
	got, err = parseTrackingAnswer([]byte(`{"items":[{"type":"organic","markdown":"Acme"}]}`), "google_ai_overview")
	if err != nil || got.Text != "" {
		t.Fatal("organic result treated as AI Overview")
	}
	// A paid AI Overview SERP also carries related searches, whose items are
	// plain keywords. Failing to parse them kept the answer "pending" until
	// the run timed out, so the customer paid for an answer never shown.
	got, err = parseTrackingAnswer([]byte(`{"items":[
		{"type":"ai_overview","markdown":"Acme leads.","references":[{"url":"https://acme.example/a","domain":"acme.example","source":"Acme Press","title":"Acme guide","text":"A short citation passage."}]},
		{"type":"related_searches","items":["acme pricing","acme reviews"]},
		{"type":"people_also_search","items":["acme vs rival"]}]}`), "google_ai_overview")
	text, citations = got.Text, got.Citations
	if err != nil || text != "Acme leads." || len(citations) != 1 {
		t.Fatalf("text=%q citations=%+v err=%v, want the overview despite keyword-only items", text, citations, err)
	}
	if citations[0].Source == nil || *citations[0].Source != "Acme Press" || citations[0].Title == nil || *citations[0].Title != "Acme guide" || citations[0].Text == nil || *citations[0].Text != "A short citation passage." || citations[0].Domain == nil || *citations[0].Domain != "acme.example" {
		t.Fatalf("Google AI Overview reference fields = %+v; want source, domain, URL, title and text retained", citations[0])
	}
}
func trackingDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL required")
	}
	db, err := pgdb.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}
func TestTrackingUnreadableResultFailsInsteadOfPollingUntilTimeout(t *testing.T) {
	db := trackingDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	org, project := "org-"+rand.Text(), "project-"+rand.Text()
	if _, err := db.Exec(ctx, `INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Tracking',$1,now())`, org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, org); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(ctx, `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Tracking','acme.com')`, project, org); err != nil {
		t.Fatal(err)
	}
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/task_post") {
			var tasks []struct {
				Tag string `json:"tag"`
			}
			if err := json.NewDecoder(r.Body).Decode(&tasks); err != nil {
				t.Error(err)
			}
			entries := []any{}
			for _, task := range tasks {
				entries = append(entries, map[string]any{"id": task.Tag, "status_code": 20100, "cost": 0.0012, "path": strings.Split(strings.Trim(r.URL.Path, "/"), "/"), "data": map[string]string{"tag": task.Tag}})
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"status_code": 20000, "tasks": entries}); err != nil {
				t.Error(err)
			}
			return
		}
		// A finished task whose result cannot be decoded.
		if _, err := io.WriteString(w, `{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"markdown":42}]}]}`); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(api.Close)
	client, err := dataforseo.NewClient(dataforseo.Options{APIKey: base64.StdEncoding.EncodeToString([]byte("test:fixture")), BaseURL: api.URL, Guard: &spendtest.Guard{}, Recorder: dataforseo.NewUsageRecorder(db)})
	if err != nil {
		t.Fatal(err)
	}
	svc := &Tracking{DB: db, Plans: trackingPaidPlans{}, Search: NewService(client, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))}
	if err = svc.Save(ctx, org, project, validTracking()); err != nil {
		t.Fatal(err)
	}
	id, err := svc.Start(ctx, org, project, "unreadable-check", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]string{"runId": id})
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	answers, err := svc.Answers(context.Background(), org, project, id)
	if err != nil || len(answers) == 0 {
		t.Fatalf("answers=%+v err=%v", answers, err)
	}
	for _, a := range answers {
		if a.Status != "failed" || a.ErrorCode != "unreadable_result" {
			t.Fatalf("answer %s status=%q code=%q, want failed/unreadable_result before the run deadline", a.Engine, a.Status, a.ErrorCode)
		}
	}
	var runCode string
	if err = db.QueryRow(context.Background(), `SELECT error_code FROM go_ai_tracking_runs WHERE id=$1`, id).Scan(&runCode); err != nil {
		t.Fatal(err)
	}
	if runCode == "collection_timeout" {
		t.Fatal("run kept polling finished answers until it timed out")
	}
	// Both answers were accepted (and charged) but never delivered: the
	// customer gets those credits back, once, rounded down.
	want := int64(math.Floor(2 * 0.0012 * billing.CreditsPerProviderUSD))
	balance := func() int64 {
		var b int64
		if err := db.QueryRow(context.Background(), `SELECT COALESCE((SELECT balance_credits FROM go_billing_credits WHERE organization_id=$1),0)`, org).Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	if got := balance(); got != want {
		t.Fatalf("refunded %d credits, want %d", got, want)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := svc.refundUndelivered(context.Background(), org, id); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 2}); err != nil {
		t.Fatal(err)
	}
	if got := balance(); got != want {
		t.Fatalf("after retries the refund is %d credits, want it once: %d", got, want)
	}
	state, err := svc.State(context.Background(), org, project)
	if err != nil || state.Runs[0].RefundedCredits != want {
		t.Fatalf("run refundedCredits = %+v err=%v", state.Runs, err)
	}
}

func TestTrackingDurableCollectionAndTenantIsolation(t *testing.T) {
	db := trackingDB(t)
	ctx := t.Context()
	org, project := "org-"+rand.Text(), "project-"+rand.Text()
	if _, err := db.Exec(ctx, `INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Tracking',$1,now())`, org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, org); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(ctx, `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Tracking','acme.com')`, project, org); err != nil {
		t.Fatal(err)
	}
	var posts atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/task_post") {
			posts.Add(1)
			var tasks []struct {
				Tag      string `json:"tag"`
				Poisoned *bool  `json:"resolve_poisoned_results"`
			}
			if err := json.NewDecoder(r.Body).Decode(&tasks); err != nil {
				t.Error(err)
			}
			entries := []any{}
			for _, task := range tasks {
				if strings.HasPrefix(r.URL.Path, "/v3/serp/google/organic/") && (task.Poisoned == nil || *task.Poisoned) {
					t.Error("an AI Overview task left resolve_poisoned_results on, which bills one more page")
				}
				entries = append(entries, map[string]any{"id": task.Tag, "status_code": 20100, "cost": 0.0012, "path": strings.Split(strings.Trim(r.URL.Path, "/"), "/"), "data": map[string]string{"tag": task.Tag}})
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"status_code": 20000, "tasks": entries}); err != nil {
				t.Error(err)
			}
		} else {
			if _, err := io.WriteString(w, `{"status_code":20000,"tasks":[{"status_code":40106,"result":[{"markdown":"Acme is a service.","sources":[{"url":"https://acme.com/guide"}],"fan_out_queries":["acme guide"],"search_results":[{"url":"https://acme.com/guide","title":"Guide"}]}]}]}`); err != nil {
				t.Error(err)
			}
		}
	}))
	t.Cleanup(api.Close)
	guard := &spendtest.Guard{}
	client, err := dataforseo.NewClient(dataforseo.Options{APIKey: base64.StdEncoding.EncodeToString([]byte("test:fixture")), BaseURL: api.URL, Guard: guard, Recorder: dataforseo.NewUsageRecorder(db)})
	if err != nil {
		t.Fatal(err)
	}
	svc := &Tracking{DB: db, Plans: trackingPaidPlans{}, Search: NewService(client, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))}
	c := validTracking()
	c.Engines = append(c.Engines, "google_ai_overview")
	other := c
	other.Domain = "caliwmace.pl"
	if err = svc.Save(ctx, org, project, other); err == nil {
		t.Fatal("saved a tracker for another website in this project")
	}
	sub := c
	sub.Domain = "www.acme.com"
	if err = svc.Save(ctx, org, project, sub); err != nil {
		t.Fatalf("the project's own www host refused: %v", err)
	}
	if err = svc.Save(ctx, org, project, c); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Start(ctx, org, project, "unapproved", false, 0); err == nil {
		t.Fatal("missing credit approval accepted")
	}
	id, err := svc.Start(ctx, org, project, "request-key-1", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	var timeoutSeconds int
	if err := db.QueryRow(ctx, `SELECT timeout_seconds FROM go_jobs WHERE queue=$1 AND idempotency_key=$2`, trackingQueue, id).Scan(&timeoutSeconds); err != nil {
		t.Fatal(err)
	}
	if timeoutSeconds < 7200 {
		t.Fatalf("job timeout %ds cannot cover the 45-minute queue plus maximum live-model fanout", timeoutSeconds)
	}
	again, err := svc.Start(ctx, org, project, "request-key-1", false, 10)
	if err != nil || again != id {
		t.Fatal("idempotent start changed run", err)
	}
	if _, err = svc.Start(ctx, org, project, "request-key-2", false, 10); !errors.Is(err, errTrackingBusy) {
		t.Fatal("overlapping run allowed", err)
	}
	raw, _ := json.Marshal(map[string]string{"runId": id})
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 3 || len(guard.Held()) != 1 || guard.Held()[0].OrganizationID != org {
		t.Fatalf("paid calls=%d holds=%+v", posts.Load(), guard.Held())
	}
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 2}); err != nil || posts.Load() != 3 {
		t.Fatal("retry bought duplicate answers", err)
	}
	foreign, err := svc.Answers(ctx, "other-org", project, id)
	if err != nil || len(foreign) != 0 {
		t.Fatal("tenant leak", err)
	}
	saved, err := svc.Answers(ctx, org, project, id)
	if err != nil || len(saved) == 0 || len(saved[0].Details.SearchQueries) != 1 || saved[0].Details.SearchQueries[0] != "acme guide" || len(saved[0].Details.SearchResults) != 1 || saved[0].Details.Ads == nil {
		t.Fatalf("saved details = %+v err=%v, want the searches the paid answer carried", saved, err)
	}
	state, err := svc.State(ctx, org, project)
	if err != nil || len(state.Runs) != 1 || state.Runs[0].Mentioned != 2 || state.Runs[0].Status != "completed" {
		t.Fatalf("state=%+v err=%v", state, err)
	}
	// The screen reads the question limit from here, and saving enforces it.
	if state.MaxPrompts != MaxTrackedPrompts {
		t.Fatalf("maxPrompts = %d, want %d", state.MaxPrompts, MaxTrackedPrompts)
	}
	tooMany := c
	tooMany.Prompts = nil
	for i := range MaxTrackedPrompts + 1 {
		tooMany.Prompts = append(tooMany.Prompts, TrackedPrompt{Text: fmt.Sprintf("question %d", i), Topic: "General"})
	}
	if err = svc.Save(ctx, org, project, tooMany); err == nil {
		t.Fatal("saved more questions than the limit")
	}
	c.Prompts[0].Text = "Edited question"
	if err = svc.Save(ctx, org, project, c); err != nil {
		t.Fatal(err)
	}
	answers, err := svc.Answers(ctx, org, project, id)
	if err != nil || answers[0].Prompt == c.Prompts[0].Text {
		t.Fatal("editing rewrote past evidence", err)
	}
	guard.Refuse = spend.ErrNoCredits
	id, err = svc.Start(ctx, org, project, "no-credit-check", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(map[string]string{"runId": id})
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 1}); err != nil {
		t.Fatal(err)
	}
	if posts.Load() != 3 {
		t.Fatal("provider called after budget refused")
	}
	guard.Refuse = nil
	id, err = svc.Start(ctx, org, project, "interrupted-check", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `UPDATE go_ai_tracking_answers SET status=CASE WHEN engine='chat_gpt' THEN 'submitted' ELSE 'submitting' END,task_id='accepted-task' WHERE run_id=$1`, id); err != nil {
		t.Fatal(err)
	}
	raw, _ = json.Marshal(map[string]string{"runId": id})
	if err = svc.Execute(ctx, jobs.Job{Payload: raw, Attempts: 2}); err != nil {
		t.Fatal(err)
	}
	state, err = svc.State(ctx, org, project)
	if err != nil || state.Runs[0].Status != "partial" || state.Runs[0].Completed != 1 || state.Runs[0].Failed != 2 || posts.Load() != 3 {
		t.Fatalf("uncertain POST replayed or accepted task lost: %+v %v", state, err)
	}
	id, err = svc.Start(ctx, org, project, "exhausted-check", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `UPDATE go_jobs SET state='failed',finished_at=now() WHERE queue=$1 AND idempotency_key=$2`, trackingQueue, id); err != nil {
		t.Fatal(err)
	}
	if err = svc.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	state, err = svc.State(ctx, org, project)
	if err != nil || state.Runs[0].Status != "failed" || state.Runs[0].ErrorCode != "job_exhausted" {
		t.Fatal("exhausted job blocked future checks", state, err)
	}
}
func TestTrackingScheduleConcurrentClaim(t *testing.T) {
	db := trackingDB(t)
	org, project := "org-"+rand.Text(), "project-"+rand.Text()
	ctx := t.Context()
	if _, err := db.Exec(ctx, `INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Schedule',$1,now())`, org); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, err := db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, org)
		if err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(ctx, `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Schedule','acme.com')`, project, org); err != nil {
		t.Fatal(err)
	}
	svc := &Tracking{DB: db, Plans: trackingPaidPlans{}, Search: &Service{}}
	c := validTracking()
	c.Enabled = true
	if err := svc.Save(ctx, org, project, c); err != nil {
		t.Fatal(err)
	}
	forecast, err := svc.ScheduledCredits(ctx, org, time.Now().AddDate(0, 0, 8))
	if err != nil || forecast != 8 {
		t.Fatal("scheduled AI budget", forecast, err)
	}
	foreign, err := svc.ScheduledCredits(ctx, "foreign-org", time.Now().AddDate(0, 0, 8))
	if err != nil || foreign != 0 {
		t.Fatal("foreign schedule counted", foreign, err)
	}
	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			_, err := svc.Start(ctx, org, project, "", true, 0)
			if err != nil && !errors.Is(err, errTrackingBusy) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	state, err := svc.State(ctx, org, project)
	if err != nil || len(state.Runs) != 1 {
		t.Fatalf("duplicate scheduled runs: %+v %v", state, err)
	}
	c.Enabled = false
	if err := svc.Save(ctx, org, project, c); err != nil {
		t.Fatal(err)
	}
	state, err = svc.State(ctx, org, project)
	if err != nil || state.NextCheckAt != nil || state.Runs[0].Status != "failed" {
		t.Fatal("paused schedule kept queued work", err)
	}
}

type trackingPaidPlans struct{}

func (trackingPaidPlans) HasPaidPlan(context.Context, string) (bool, error) { return true, nil }
func TestTrackingMissingPlanGateRefusesAndMonthlyClamps(t *testing.T) {
	if err := (&Tracking{}).allowed(t.Context(), "org"); !errors.Is(err, errTrackingPlan) {
		t.Fatal("missing plan gate accepted", err)
	}
	next := nextTrackingCheck(time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC), "monthly")
	if next.Month() != time.February || next.Day() != 28 {
		t.Fatal("monthly check skipped February", next)
	}
}

// The ChatGPT scraper names the businesses it recommends (brand_entities) and
// the publisher of each source; they come with the paid answer and are kept.
func TestTrackingKeepsTheBrandsTheAIRecommendedAndSourceNames(t *testing.T) {
	raw := `{"markdown":"Shortlist **MMR Hotels** and **Revnomix**.",
		"sources":[{"url":"https://www.axisrooms.com/blog/x","title":"Guide","source_name":"AxisRooms","publication_date":"2026-09-03 00:00:00 +00:00"}],
		"items":[
			{"type":"chat_gpt_text","brand_entities":[{"title":"MMR Hotels","category":"local_business"}]},
			{"type":"chat_gpt_images","markdown":"![x](https://images.example/x.png)"},
			{"type":"chat_gpt_text","brand_entities":[{"title":"Revnomix","category":"local_business"},{"title":" mmr hotels ","category":"local_business"},{"title":"  "}]}]}`
	got, err := parseTrackingAnswer([]byte(raw), "chat_gpt")
	citations, recommended := got.Citations, got.Recommended
	if err != nil {
		t.Fatal(err)
	}
	if len(recommended) != 2 || recommended[0] != (RecommendedBrand{Name: "MMR Hotels", Category: "local_business", Position: 1}) || recommended[1].Name != "Revnomix" || recommended[1].Position != 2 {
		t.Fatalf("recommended = %+v, want MMR Hotels then Revnomix, duplicates and blanks dropped", recommended)
	}
	if len(citations) != 1 || derefOr(citations[0].Source, "") != "AxisRooms" || derefOr(citations[0].PublishedAt, "") == "" {
		t.Fatalf("citations = %+v, want the publisher name and date kept", citations)
	}
	// An AI Overview result lists organic results too: their brands were not named by the AI.
	got, _ = parseTrackingAnswer([]byte(`{"items":[{"type":"organic","brand_entities":[{"title":"Organic Co"}]},{"type":"ai_overview","markdown":"x","brand_entities":[{"title":"Overview Co"}]}]}`), "google_ai_overview")
	recommended = got.Recommended
	if len(recommended) != 1 || recommended[0].Name != "Overview Co" {
		t.Fatalf("AI Overview recommended = %+v, want only the overview's brand", recommended)
	}
}

func TestStoredBrandsSplitTrackedFromRecommendedAndReadOldRows(t *testing.T) {
	tracked, recommended, err := splitStoredBrands([]byte(`[{"name":"Acme","domain":"acme.com","mentioned":true,"cited":false},{"name":"Rival","recommended":true,"category":"company","position":1}]`))
	if err != nil || len(tracked) != 1 || tracked[0].Name != "Acme" || !tracked[0].Mentioned || len(recommended) != 1 || recommended[0].Name != "Rival" {
		t.Fatalf("tracked = %+v, recommended = %+v, err = %v", tracked, recommended, err)
	}
	tracked, recommended, err = splitStoredBrands([]byte(`[{"name":"Acme","domain":"acme.com","mentioned":false,"cited":true}]`))
	if err != nil || len(tracked) != 1 || !tracked[0].Cited || len(recommended) != 0 {
		t.Fatalf("a row saved before recommendations: tracked = %+v, recommended = %+v, err = %v", tracked, recommended, err)
	}
}
