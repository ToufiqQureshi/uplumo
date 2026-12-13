package billing

import (
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// The hint next to a button must not promise much less than the click costs.
// The figures are what the provider billed for one live click on 16-19 Oct 2026
// (database rows in go_dataforseo_usage), summed over the tasks of that click.
func TestTypicalCostHintsAreNotBelowWhatALiveClickBilled(t *testing.T) {
	billedPerClick := map[string]float64{
		string(spend.KeywordResearch): 0.0461,  // suggestions + ideas + SERP
		string(spend.DomainResearch):  0.03012, // domain_rank_overview 0.01212 + ranked_keywords 0.018
		// 21 Oct: summary 0.024036 + history 0.024432 + a 1,000-row table at the
		// measured $0.024 + $0.000036 a row (200 rows billed 0.0312).
		string(spend.Backlinks): 0.024036 + 0.024432 + 0.024 + 1000*0.000036,
		// The site audit's off-page check buys the summary and history only.
		string(spend.Backlinks) + ":" + ActionBacklinksOverview: 0.024036 + 0.024432,
		// Brand lookup, 22 Oct (dellaresorts.com, India): target metrics 0.101 +
		// the Google prompt sample of 82 rows 0.182.
		string(spend.AIVisibility) + ":" + ActionBrandLookup: 0.101 + 0.182,
	}
	hints := map[string]int64{}
	for _, cost := range ActionCosts() {
		key := string(cost.Feature)
		if cost.Action != "" {
			key += ":" + cost.Action
		}
		hints[key] = cost.Credits
	}
	for key, usd := range billedPerClick {
		billed := CreditsForUSD(usd)
		if hints[key] < billed || hints[key] > billed*5/4 {
			t.Errorf("%s hint = %d credits, want %d to %d (what a live click billed, at most 25%% above)", key, hints[key], billed, billed*5/4)
		}
	}
}

// The maximum shown before an AI visibility action is its worst-case hold, so
// a customer is never charged more than the screen said.
func TestPublishedMaximumsMatchTheirWorstCaseHolds(t *testing.T) {
	want := map[string]int64{
		ActionBrandLookup:    CreditsForUSD(dataforseo.BrandLookupCeilingUSD(2, true)),
		ActionPromptExplorer: CreditsForUSD(dataforseo.PromptExplorerCeilingUSD(4)),
	}
	for _, cost := range ActionCosts() {
		if cost.Feature == spend.SiteAudit && cost.Action == ActionJavaScriptRender {
			if cost.Credits != CreditsForUSD(dataforseo.OnPageJavaScriptCostUSD(1)) || cost.MaxCredits != 39 {
				t.Errorf("JavaScript rendering price = %d/%d credits, want %d/39", cost.Credits, cost.MaxCredits, CreditsForUSD(dataforseo.OnPageJavaScriptCostUSD(1)))
			}
			continue
		}
		if cost.Feature == spend.Backlinks && cost.Action == ActionBacklinksOverview {
			// Two tasks, each held at its list estimate: 77 + 77 credits.
			summary := CreditsForUSD(dataforseo.EstimateUSD("/v3/backlinks/summary/live", []byte(`[{"target":"example.com"}]`)))
			history := CreditsForUSD(dataforseo.EstimateUSD("/v3/backlinks/history/live", []byte(`[{"target":"example.com"}]`)))
			if cost.MaxCredits != summary+history || cost.MaxCredits <= cost.Credits {
				t.Errorf("backlinks overview max = %d credits, want %d", cost.MaxCredits, summary+history)
			}
			continue
		}
		if cost.Feature == spend.KeywordResearch && cost.Action == ActionContentBrief {
			// The dedicated quote test verifies this cost against its provider hold.
			continue
		}
		if cost.Feature != spend.AIVisibility {
			if cost.MaxCredits != 0 {
				t.Errorf("%s/%s unexpectedly shows a maximum of %d credits", cost.Feature, cost.Action, cost.MaxCredits)
			}
			continue
		}
		if cost.MaxCredits != want[cost.Action] || cost.MaxCredits <= cost.Credits {
			t.Errorf("%s max = %d credits, want %d and above the typical %d", cost.Action, cost.MaxCredits, want[cost.Action], cost.Credits)
		}
		delete(want, cost.Action)
	}
	if len(want) != 0 {
		t.Fatalf("missing AI visibility actions: %v", want)
	}
}

// The maximum shown for a weekly opportunities run is the sum of its two
// holds, each rounded up to whole credits, at the published prices (keyword
// overview $0.012 + $0.00012 a keyword; queued SERP $0.0006 each; 3 competitor
// page reads at $0.00015 each per opportunity).
func TestOpportunityRunMaximums(t *testing.T) {
	for _, tc := range []struct {
		n       int
		labs    bool
		credits int64
	}{
		{2, true, 20},  // Basic: 18 + 2
		{5, true, 23},  // Pro: 20 + 3
		{10, true, 31}, // Business: 25 + 6
		{5, false, 7},  // no Labs market: SERPs 4 + reads 3
		{0, true, 0},   // nothing picked, nothing held
		{1, true, 18},  // smallest run: 17 + 1
	} {
		enrich, parse := OpportunityRunCeilings(tc.n, tc.labs)
		if tc.n > 0 && (enrich <= 0 || parse <= 0) {
			t.Errorf("n=%d: ceilings %v/%v must both hold something", tc.n, enrich, parse)
		}
		if got := OpportunityRunMaxCredits(tc.n, tc.labs); got != tc.credits {
			t.Errorf("n=%d labs=%v: max = %d credits, want %d", tc.n, tc.labs, got, tc.credits)
		}
	}
	if CreditsForUSD(OpportunityRunMaxUSD(5, true)) > OpportunityRunMaxCredits(5, true) {
		t.Error("the run's total must never be above the sum of its holds")
	}
}

func TestJavaScriptRenderPriceIsFromThePublishedBatchCost(t *testing.T) {
	if got := ActionMaxCredits(spend.SiteAudit, ActionJavaScriptRender); got != 39 {
		t.Fatalf("JavaScript rendering max = %d credits, want 39", got)
	}
}

func TestSearchBriefQuoteIncludesItsMaximumCustomerCharge(t *testing.T) {
	want := CreditsForUSD(ContentBriefMaxUSD())
	for _, cost := range ActionCosts() {
		if cost.Feature == spend.Backlinks && cost.Action == ActionBacklinksOverview {
			// Two tasks, each held at its list estimate: 77 + 77 credits.
			summary := CreditsForUSD(dataforseo.EstimateUSD("/v3/backlinks/summary/live", []byte(`[{"target":"example.com"}]`)))
			history := CreditsForUSD(dataforseo.EstimateUSD("/v3/backlinks/history/live", []byte(`[{"target":"example.com"}]`)))
			if cost.MaxCredits != summary+history || cost.MaxCredits <= cost.Credits {
				t.Errorf("backlinks overview max = %d credits, want %d", cost.MaxCredits, summary+history)
			}
			continue
		}
		if cost.Feature == spend.KeywordResearch && cost.Action == ActionContentBrief {
			if cost.Credits != want || cost.MaxCredits != want {
				t.Fatalf("search brief quote = %d/%d credits, want %d for its full SERP and eight page reads", cost.Credits, cost.MaxCredits, want)
			}
			if ActionMaxCredits(spend.KeywordResearch, ActionContentBrief) != want {
				t.Fatalf("search brief maximum = %d credits, want %d", ActionMaxCredits(spend.KeywordResearch, ActionContentBrief), want)
			}
			return
		}
	}
	t.Fatalf("missing billing quote for %s/%s", spend.KeywordResearch, ActionContentBrief)
}

func TestRankTrackingTypicalCostUsesThePublishedTop30QueuedRate(t *testing.T) {
	for _, cost := range ActionCosts() {
		if cost.Feature == spend.RankTracking {
			if cost.Credits != CreditsForUSD(dataforseo.SerpAIOverviewCostUSD(30, true)) {
				t.Fatalf("rank tracking typical cost = %d credits, want the published top-30 Standard rate", cost.Credits)
			}
			return
		}
	}
	t.Fatal("rank tracking typical cost is missing")
}
