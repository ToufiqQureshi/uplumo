package opportunities

import (
	"slices"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// A young site's family of searches on one page is one card and one paid
// search: the strongest query is the only keyword bought, whatever the family's
// size.
func TestAFamilyOfSearchesOnOnePageBuysExactlyOneKeyword(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	fx.src.inputs = func() *gsc.OpportunityInputs { return smallSite("example.com") }
	run := fx.runScheduled()

	labs, post, get, parse, paid := fx.dfs.counts()
	if labs != 1 || post != 1 || fx.dfs.postTasks != 1 || get != 1 || parse != 3 || paid != 1+1+3 || fx.usageRows() != paid {
		t.Fatalf("calls: overview %d, task_post %d (%d tasks), task_get %d, page reads %d, billed %d; want 1, 1 (1), 1, 3, 5: one card, one keyword",
			labs, post, fx.dfs.postTasks, get, parse, paid)
	}
	if len(fx.dfs.labsKeywords[0]) != 1 || fx.dfs.labsKeywords[0][0] != "google keyword ranking checker" {
		t.Fatalf("keywords bought = %v, want only the strongest search", fx.dfs.labsKeywords)
	}
	cards := fx.opportunities()
	if run.Status != RunCompleted || len(cards) != 1 || run.Opportunities != 1 {
		t.Fatalf("run = %+v, cards = %d", run, len(cards))
	}
	c := cards[0]
	if c.Kind != KindStriking || c.Action != ActionEditPage || c.Page != "https://example.com/keyword-rank-tracker" || c.Metrics.QueryCount != 52 ||
		len(c.Metrics.Queries) != 5 || c.Enrichment == nil || c.Enrichment.SerpStatus != PartOK {
		t.Fatalf("card = %+v", c)
	}
	if run.CreditsCharged > run.MaxCredits || run.MaxCredits != int(billing.OpportunityRunMaxCredits(2, true)) {
		t.Fatalf("charged %d of a shown maximum %d", run.CreditsCharged, run.MaxCredits)
	}
}

// Nothing worth a click a month passes: no provider is called, the run is
// skipped as not enough data and charges nothing, and the free run comes back.
func TestARunWithNothingWorthBuyingIsSkippedAndKeepsTheFreeRun(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	fx.src.inputs = func() *gsc.OpportunityInputs {
		in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true}
		for i := range 8 {
			in.Queries = append(in.Queries, queryRow("how to tie a tie "+string(rune('a'+i)), 8, 0, 14, "https://example.com/tie-"+string(rune('a'+i))))
		}
		return in
	}
	run, err := fx.svc.StartFreeRun(t.Context(), fx.org, fx.project, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	fx.svc.Wait()
	done, err := fx.svc.Store.Run(t.Context(), fx.org, fx.project, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if done.Status != RunSkipped || done.SkipReason != SkipNotEnoughData || done.CreditsCharged != 0 || done.Opportunities != 0 {
		t.Fatalf("run = %+v, want skipped as not enough data", done)
	}
	if labs, post, get, parse, paid := fx.dfs.counts(); labs+post+get+parse+paid != 0 || fx.usageRows() != 0 || fx.balance() != 5000 {
		t.Fatalf("a run with nothing worth buying bought something: %d/%d/%d/%d", labs, post, get, parse)
	}
	o, err := fx.svc.Overview(t.Context(), fx.org, fx.project)
	if err != nil || !o.FreeRunAvailable || len(o.Opportunities) != 0 {
		t.Fatalf("overview = %+v, %v: the free run must be given back", o, err)
	}
}

// The owner's screenshot: spam subdomains and a dead page produce the warning
// card and the "dropped out of Google" card, nothing to refresh, no paid call,
// and the free run is not used up.
func TestSpamSubdomainsAndADeadPageCostNothing(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	fx.src.inputs = func() *gsc.OpportunityInputs {
		in := spamSite("example.com")
		in.Queries, in.Decaying = in.Queries[:2], in.Decaying[:2] // the spam hosts and the dead page only
		return in
	}
	run, err := fx.svc.StartFreeRun(t.Context(), fx.org, fx.project, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	fx.svc.Wait()
	done, _ := fx.svc.Store.Run(t.Context(), fx.org, fx.project, run.ID)
	if done.Status != RunCompleted || done.CreditsCharged != 0 || done.Opportunities != 2 {
		t.Fatalf("run = %+v, want completed with the two free cards", done)
	}
	if labs, post, get, parse, paid := fx.dfs.counts(); labs+post+get+parse+paid != 0 || fx.usageRows() != 0 || fx.providerSpendUSD() != 0 || fx.balance() != 5000 {
		t.Fatalf("free cards bought something: %d/%d/%d/%d", labs, post, get, parse)
	}
	kinds := []Kind{}
	for _, c := range fx.opportunities() {
		kinds = append(kinds, c.Kind)
		wantAction := ActionOpenPage
		if c.Kind == KindForeignHosts {
			wantAction = ActionReviewAddresses
		}
		if c.Action != wantAction || c.Enrichment != nil || c.Kind == KindDecay {
			t.Errorf("card = %+v: expected free action %s", c, wantAction)
		}
	}
	slices.Sort(kinds)
	if !slices.Equal(kinds, []Kind{KindDroppedPage, KindForeignHosts}) {
		t.Fatalf("kinds = %v", kinds)
	}
	if o, _ := fx.svc.Overview(t.Context(), fx.org, fx.project); !o.FreeRunAvailable {
		t.Fatal("a run that bought nothing used up the free run")
	}
}
