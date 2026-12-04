package opportunities

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
)

func draftCount(t *testing.T, fx *fixture) int {
	t.Helper()
	var n int
	if err := fx.pool.QueryRow(t.Context(), `SELECT count(*) FROM go_content_drafts WHERE project_id = $1`, fx.project).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestWriteNewArticleReusesItsDraftEvenWithConcurrentClicks(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	fx.runScheduled()
	cards := fx.opportunities()
	ctx := t.Context()

	var wg sync.WaitGroup
	var mu sync.Mutex
	ids := map[string]int{}
	var failures atomic.Int32
	for range 8 {
		wg.Go(func() {
			id, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, cards[0].ID)
			if err != nil {
				failures.Add(1)
				t.Errorf("OpenDraft: %v", err)
				return
			}
			mu.Lock()
			ids[id]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if len(ids) != 1 || failures.Load() != 0 || draftCount(t, fx) != 1 {
		t.Fatalf("eight clicks made %d distinct drafts (%v), %d stored; want exactly one", len(ids), ids, draftCount(t, fx))
	}
	var draftID string
	for id := range ids {
		draftID = id
	}
	// A later visit reopens the same draft, edits intact.
	draft, err := fx.svc.Drafts.Get(ctx, fx.project, draftID)
	if err != nil || draft.TargetKeyword != "kw0" || draft.Title != "Kw0" || !strings.Contains(draft.Content, "Is kw0 worth it?") || !strings.Contains(draft.Content, "## Sizing guide") {
		t.Fatalf("draft = %+v, %v", draft, err)
	}
	if _, err := fx.svc.Drafts.Save(ctx, fx.project, contenteditor.Input{ID: draftID, Title: "My edits", Content: "mine"}); err != nil {
		t.Fatal(err)
	}
	again, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, cards[0].ID)
	if err != nil || again != draftID {
		t.Fatalf("second visit = %q, %v; want %q", again, err, draftID)
	}
	if got, _ := fx.svc.Drafts.Get(ctx, fx.project, draftID); got.Content != "mine" {
		t.Fatalf("the draft was overwritten: %q", got.Content)
	}
	if o, _ := fx.svc.Store.Opportunity(ctx, fx.org, fx.project, cards[0].ID); o.DraftID != draftID {
		t.Fatalf("card draft id = %q", o.DraftID)
	}
	// Another card gets its own draft.
	other, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, cards[1].ID)
	if err != nil || other == draftID || draftCount(t, fx) != 2 {
		t.Fatalf("second card = %q, %v", other, err)
	}
	// A draft the customer deleted is made again, once.
	if err := fx.svc.Drafts.Delete(ctx, fx.project, draftID); err != nil {
		t.Fatal(err)
	}
	fresh, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, cards[0].ID)
	if err != nil || fresh == draftID || draftCount(t, fx) != 2 {
		t.Fatalf("after deleting = %q, %v", fresh, err)
	}
	// Nothing paid was called for any of it.
	if labs, post, _, parse, _ := fx.dfs.counts(); labs != 1 || post != 1 || parse != 6 {
		t.Fatalf("calls changed: %d/%d/%d", labs, post, parse)
	}
}

// Two servers (two services, so no shared in-process guard) clicked at once:
// the compare and set on the card keeps one draft and deletes the loser's.
func TestWriteNewArticleAcrossTwoServersKeepsOneDraft(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	fx.runScheduled()
	card := fx.opportunities()[0]
	second := &Service{Store: fx.svc.Store, Source: fx.src, Drafts: fx.svc.Drafts, Logger: fx.svc.Logger, Now: fx.svc.Now}
	var mu sync.Mutex
	ids := map[string]bool{}
	var wg sync.WaitGroup
	for i := range 12 {
		svc := fx.svc
		if i%2 == 1 {
			svc = second
		}
		wg.Go(func() {
			id, err := svc.OpenDraft(t.Context(), fx.org, fx.project, card.ID)
			if err != nil {
				t.Errorf("OpenDraft: %v", err)
				return
			}
			mu.Lock()
			ids[id] = true
			mu.Unlock()
		})
	}
	wg.Wait()
	if draftCount(t, fx) != 1 {
		t.Fatalf("%d drafts stored after twelve clicks on two servers, want 1 (ids seen %v)", draftCount(t, fx), ids)
	}
	final, _ := fx.svc.Store.Opportunity(t.Context(), fx.org, fx.project, card.ID)
	if final.DraftID == "" {
		t.Fatal("the card kept no draft id")
	}
	if again, err := second.OpenDraft(t.Context(), fx.org, fx.project, card.ID); err != nil || again != final.DraftID {
		t.Fatalf("later click = %q, %v; want %q", again, err, final.DraftID)
	}
}

func TestWriteNewArticleIsScopedAndOptional(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	fx.runScheduled()
	card := fx.opportunities()[0]
	ctx := t.Context()
	if _, err := fx.svc.OpenDraft(ctx, "someone-else", fx.project, card.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another workspace = %v, want ErrNotFound", err)
	}
	if _, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing card = %v", err)
	}
	if draftCount(t, fx) != 0 {
		t.Fatal("a refused click made a draft")
	}
	fx.svc.Drafts = nil
	if _, err := fx.svc.OpenDraft(ctx, fx.org, fx.project, card.ID); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no draft store = %v", err)
	}
	mux := testMux(fx, fx.org)
	if code, _ := call(t, mux, fx.project, "draft", `{"id":"`+card.ID+`"}`); code != http.StatusServiceUnavailable {
		t.Fatalf("route without a draft store = %d", code)
	}
}

func TestNewArticleInputBuildsTheOutline(t *testing.T) {
	o := Opportunity{Query: "  how to clean   suede shoes ", Enrichment: &Enrichment{
		Questions: []string{"Can you wash suede?", "can you wash suede?"},
		Competitors: []CompetitorPage{
			{Headings: []string{"Tools you need", "Steps"}},
			{Headings: []string{"Tools  you need", "Aftercare", "Aftercare"}},
		},
	}}
	in := NewArticleInput(o)
	if in.Title != "How to clean suede shoes" || in.TargetKeyword != "how to clean suede shoes" || in.Slug != "how-to-clean-suede-shoes" {
		t.Fatalf("input = %+v", in)
	}
	if in.Content != "## Can you wash suede?\n\n## Tools you need\n\n" {
		t.Fatalf("content = %q", in.Content)
	}
	if hi := NewArticleInput(Opportunity{Query: "जूते कैसे चुनें"}); hi.Slug != "जूते-कैसे-चुनें" || hi.Content != "" {
		t.Fatalf("hindi = %+v", hi)
	}
	var many Enrichment
	for i := range 30 {
		many.Questions = append(many.Questions, strings.Repeat("q", i+1)+"?")
	}
	if n := strings.Count(NewArticleInput(Opportunity{Query: "x", Enrichment: &many}).Content, "## "); n != maxOutlineHeadings {
		t.Fatalf("headings = %d, want the cap %d", n, maxOutlineHeadings)
	}
}
