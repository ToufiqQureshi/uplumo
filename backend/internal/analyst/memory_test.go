package analyst

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
)

func TestOwnerAnswersGrowMysQuestions(t *testing.T) {
	e := testEnv(t)
	m, err := e.svc.Memory(t.Context(), e.org, e.project)
	if err != nil || len(m.Facts) != 0 || len(m.Questions) != 5 || m.Questions[0].Topic != TopicBusiness || m.Max != maxFacts {
		t.Fatalf("empty memory = %+v, %v", m, err)
	}
	m, err = e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicBusiness, Fact: "  Handmade   leather bags  "})
	if err != nil || len(m.Facts) != 1 || m.Facts[0].Fact != "Handmade leather bags" || m.Facts[0].Source != FactByOwner {
		t.Fatalf("after add = %+v, %v", m, err)
	}
	if len(m.Questions) != 4 || m.Questions[0].Topic != TopicAudience {
		t.Fatalf("the business question is still open: %+v", m.Questions)
	}
	m, err = e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicAudience, Fact: "Kunden in München und Wien 👜"})
	if err != nil || m.Facts[1].Fact != "Kunden in München und Wien 👜" {
		t.Fatalf("unicode fact = %+v, %v", m, err)
	}
	m, err = e.svc.UpdateFact(t.Context(), e.org, e.project, FactInput{ID: m.Facts[0].ID, Fact: "Leather bags and belts"})
	if err != nil || m.Facts[0].Fact != "Leather bags and belts" {
		t.Fatalf("after update = %+v, %v", m, err)
	}
	m, err = e.svc.DeleteFact(t.Context(), e.org, e.project, m.Facts[0].ID)
	if err != nil || len(m.Facts) != 1 || m.Questions[0].Topic != TopicBusiness {
		t.Fatalf("after delete = %+v, %v", m, err)
	}
}

func TestFactsAreChecked(t *testing.T) {
	e := testEnv(t)
	ok := FactInput{Topic: TopicPages, Fact: "/pricing"}
	if _, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, ok); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		in   FactInput
	}{
		{"empty", FactInput{Topic: TopicPages, Fact: "   "}},
		{"too long", FactInput{Topic: TopicPages, Fact: strings.Repeat("é", maxFactRunes+1)}},
		{"unknown topic", FactInput{Topic: "secrets", Fact: "x"}},
		{"duplicate, any case", FactInput{Topic: TopicOther, Fact: "/PRICING"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, tt.in); !matchesValidation(err) {
				t.Fatalf("err = %v, want a validation error", err)
			}
		})
	}
	if _, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicPages, Fact: strings.Repeat("é", maxFactRunes)}); err != nil {
		t.Fatalf("a fact of exactly %d characters was refused: %v", maxFactRunes, err)
	}
}

func TestMemoryHoldsAtMostThirtyFactsEvenUnderConcurrency(t *testing.T) {
	e := testEnv(t)
	for i := range maxFacts - 1 {
		if _, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicOther, Fact: fmt.Sprintf("fact %d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	var wg sync.WaitGroup
	const racers = 20
	errs := make(chan error, racers)
	start := make(chan struct{})
	for i := range racers {
		wg.Go(func() {
			<-start
			_, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicOther, Fact: fmt.Sprintf("race %d", i)})
			errs <- err
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	saved := 0
	for err := range errs {
		switch {
		case err == nil:
			saved++
		case !errors.Is(err, errMemoryFull):
			t.Fatalf("unexpected err %v", err)
		}
	}
	m, _ := e.svc.Memory(t.Context(), e.org, e.project)
	if saved != 1 || len(m.Facts) != maxFacts {
		t.Fatalf("saved %d, facts %d; want 1 and %d", saved, len(m.Facts), maxFacts)
	}
}

func TestMemoryBelongsToItsWorkspace(t *testing.T) {
	e := testEnv(t)
	m, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicBusiness, Fact: "Bags"})
	if err != nil {
		t.Fatal(err)
	}
	id := m.Facts[0].ID
	if _, err := e.svc.Memory(t.Context(), "another-org", e.project); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another workspace read = %v", err)
	}
	if _, err := e.svc.DeleteFact(t.Context(), "another-org", e.project, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another workspace delete = %v", err)
	}
	// Another website of the same workspace cannot reach this fact either.
	other := e.project + "-b"
	if _, err := e.db.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Other','other.com')`, other, e.org); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.DeleteFact(t.Context(), e.org, other, id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete through another website = %v", err)
	}
	if _, err := e.svc.UpdateFact(t.Context(), e.org, other, FactInput{ID: id, Fact: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update through another website = %v", err)
	}
	if _, err := e.svc.UpdateFact(t.Context(), e.org, e.project, FactInput{ID: "rzf_missing", Fact: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing fact update = %v", err)
	}
	e.plans.paid.Store(false)
	if _, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicPages, Fact: "/x"}); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("without the add-on = %v", err)
	}
}

func TestGrowMyAnswersWithWhatItKnowsAndAsksOneQuestion(t *testing.T) {
	c := newChatEnv(t)
	if _, err := c.svc.AddFact(t.Context(), c.org, c.project, c.user, FactInput{Topic: TopicBusiness, Fact: "We sell leather bags"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ask(t, "k1", "What should I write about?", false); err != nil {
		t.Fatal(err)
	}
	system := c.llm.reqs[0].Messages[0].Content
	for _, want := range []string{"[business] We sell leather bags", "You do not know yet", "(audience)", "ONE short question"} {
		if !strings.Contains(system, want) {
			t.Fatalf("system prompt lacks %q:\n%s", want, system)
		}
	}
	if strings.Contains(system, "(business)") {
		t.Fatal("GrowMy is told it does not know the business, which the owner already answered")
	}
}

func TestGrowMyRemembersWhatTheOwnerSaysInTheChat(t *testing.T) {
	remember := func(fact string) openrouter.ToolCall {
		return toolCall("remember", fmt.Sprintf(`{"topic":"audience","fact":%q}`, fact))
	}
	c := newChatEnv(t,
		askTools(remember("We only sell in the UK"), remember("Buyers are agencies"), remember("Mostly London"), remember("A fourth fact")),
		openrouter.Result{Text: "Saved: you sell in the UK.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	turn, err := c.ask(t, "k1", "Remember: we only sell in the UK, to agencies, mostly London.", false)
	if err != nil || len(turn.Tools) != 1 || turn.Tools[0] != "remember" {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
	m, _ := c.svc.Memory(t.Context(), c.org, c.project)
	if len(m.Facts) != maxRemembersTurn || m.Facts[0].Source != FactByGrowMy || m.Facts[0].Topic != TopicAudience {
		t.Fatalf("facts = %+v, want %d saved by GrowMy", m.Facts, maxRemembersTurn)
	}
	last := c.llm.reqs[1].Messages[len(c.llm.reqs[1].Messages)-1]
	if !strings.Contains(last.Content, "Not saved: at most") {
		t.Fatalf("the fourth fact was not refused: %+v", last)
	}
	// Remembering is free: only the two model steps were held.
	if len(c.meter.holds) != 2 {
		t.Fatalf("holds = %d, want 2 model steps", len(c.meter.holds))
	}
}

func TestMemoryRoutes(t *testing.T) {
	e := testEnv(t)
	mux := http.NewServeMux()
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(auth.WithProjectOrganization(r.Context(), e.org), auth.User{ID: e.user})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	Mount(mux, Deps{Service: e.svc, WithSession: withUser, WithProjectAccess: func(h http.Handler) http.Handler { return h }, Logger: slog.New(slog.DiscardHandler)})
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+e.project+"/analyst/"+path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := post("memory/add", `{"topic":"business","fact":"Bags"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"fact":"Bags"`) {
		t.Fatalf("add = %d %s", rec.Code, rec.Body)
	}
	if rec := post("memory/add", `{"topic":"business","fact":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty add = %d %s", rec.Code, rec.Body)
	}
	m, _ := e.svc.Memory(t.Context(), e.org, e.project)
	if rec := post("memory/update", fmt.Sprintf(`{"id":%q,"fact":"Bags and belts"}`, m.Facts[0].ID)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Bags and belts") {
		t.Fatalf("update = %d %s", rec.Code, rec.Body)
	}
	if rec := post("memory/delete", fmt.Sprintf(`{"id":%q}`, m.Facts[0].ID)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"facts":[]`) {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if rec := post("memory/delete", `{"id":"rzf_gone"}`); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d %s", rec.Code, rec.Body)
	}
	if rec := post("memory", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"questions":[`) {
		t.Fatalf("memory = %d %s", rec.Code, rec.Body)
	}
}

// Adding a fact takes the website's lock, so two requests at once cannot both
// pass the limit check.
func TestAddingAFactWaitsForTheWebsitesLock(t *testing.T) {
	e := testEnv(t)
	tx, err := e.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), `SELECT pg_advisory_xact_lock(hashtextextended('growmy-facts:' || $1, 0))`, e.project); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.AddFact(t.Context(), e.org, e.project, e.user, FactInput{Topic: TopicOther, Fact: "waits"})
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("AddFact did not wait for the lock: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
