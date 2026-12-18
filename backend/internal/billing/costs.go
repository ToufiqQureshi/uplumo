package billing

import (
	"strconv"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// ActionCost is about what one action of a feature costs, for the Billing
// screen and the hints next to each action. It is a typical figure from
// DataForSEO's and the AI models' published prices: the real cost is charged
// per request, and a request is held at its maximum before it is sent.
type ActionCost struct {
	Feature spend.Feature `json:"feature"`
	// Unit is the action the credits are for, in the customer's words.
	Unit string `json:"unit"`
	// Credits is the typical cost of one unit.
	Credits int64 `json:"credits"`
	// Action tells apart actions of one feature that cost very differently,
	// such as a brand lookup and a prompt explorer run. It is empty when the
	// feature has one action.
	Action string `json:"action,omitempty"`
	// MaxCredits is the most one unit can charge (its hold), shown before the
	// action where it is far above the typical cost. Zero when not shown.
	MaxCredits int64 `json:"maxCredits,omitempty"`
}

// typicalUSD is the provider cost of one typical action, per feature. The
// lookups were measured on the live site (what the provider billed for one
// click), not taken from a price list, because one click buys several tasks:
// a keyword search is suggestions, ideas and a SERP; a domain report is a rank
// overview and its keyword rows; a backlink report is a summary and its rows;
// a brand lookup is the totals task
// ($0.101) and one prompt sample ($0.10 + $0.001 a row; $0.143-0.182 measured
// for an 80-mention brand). A brand AI never mentions stops after the totals
// ($0.101); the US market adds ChatGPT's sample. maxUSD is set for the AI
// visibility actions, whose holds are several times their typical cost; it is
// the worst case (US market, competitors, web search).
var typicalUSD = []struct {
	feature spend.Feature
	action  string
	unit    string
	usd     float64
	maxUSD  float64
}{
	{spend.RankTracking, "", "keyword check (top 30, scheduled)", dataforseo.SerpAIOverviewCostUSD(30, true), 0},
	{spend.SiteAudit, ActionJavaScriptRender, "JavaScript-rendered page (up to 20 app shells per audit)", dataforseo.OnPageJavaScriptCostUSD(1), dataforseo.OnPageJavaScriptCostUSD(20)},
	{spend.KeywordResearch, "", "keyword search", 0.047, 0},
	{spend.KeywordResearch, ActionContentBrief, "search brief", ContentBriefMaxUSD(), ContentBriefMaxUSD()},
	{spend.AIWriting, ActionPlagiarismCheck, "plagiarism check (six sentences searched on Google)", PlagiarismCheckUSD(), 0},
	{spend.KeywordResearch, ActionWeeklyOpportunities, "weekly SEO opportunities run for one website (Pro's number of opportunities; the tab shows the exact maximum for your plan)", OpportunityRunMaxUSD(proOpportunities(), true), 0},
	{spend.DomainResearch, "", "domain report tab", 0.031, 0},
	// Summary $0.024 + history $0.024 + the first 1,000 table rows $0.06.
	{spend.Backlinks, "", "backlink report", 0.108, 0},
	// The audit's off-page check buys only the overview: the summary and its
	// one-year history ($0.024036 + $0.024432 billed on 21 Oct); held at their
	// list ceilings.
	{spend.Backlinks, ActionBacklinksOverview, "backlink summary (totals and 1-year trend)", 0.0485, BacklinksOverviewMaxUSD()},
	{spend.AIVisibility, ActionPromptExplorer, "prompt on 4 AI models", 0.1, dataforseo.PromptExplorerCeilingUSD(4)},
	{spend.AIVisibility, ActionBrandLookup, "brand lookup (less when AI has no data, more with competitors)", 0.29, dataforseo.BrandLookupCeilingUSD(2, true)},
	{spend.AIAssistant, "", "AI assistant reply", 0.03, 0},
	{spend.AIWriting, "", "AI writing action", 0.01, 0},
}

// Actions of the AI visibility feature that ActionCost tells apart.
const (
	ActionPromptExplorer   = "prompt_explorer"
	ActionBrandLookup      = "brand_lookup"
	ActionJavaScriptRender = "javascript_render"
	ActionContentBrief     = "content_brief"
	ActionPlagiarismCheck  = "plagiarism_check"
	// ActionWeeklyOpportunities is one weekly SEO opportunities run.
	ActionWeeklyOpportunities = "weekly_opportunities"
	// ActionBacklinksOverview is the backlink totals and trend, without rows.
	ActionBacklinksOverview = "overview"
)

// BacklinksOverviewMaxUSD is the most the backlinks overview (summary plus
// history, two tasks) can be held at before it is sent.
func BacklinksOverviewMaxUSD() float64 {
	return dataforseo.EstimateUSD("/v3/backlinks/summary/live", []byte(`[{}]`)) +
		dataforseo.EstimateUSD("/v3/backlinks/history/live", []byte(`[{}]`))
}

const (
	// OpportunityCompetitorPages is how many competitor pages one opportunity
	// reads for their headings (the top results, never the customer's own).
	OpportunityCompetitorPages = 3
	// OpportunitySerpDepth is the depth of each opportunity's SERP: the first
	// ten results, the smallest billed unit.
	OpportunitySerpDepth = 10
)

func proOpportunities() int {
	pro, _ := plans.Get(plans.Pro)
	return pro.WeeklyOpportunities
}

// OpportunityRunCeilings are the two spend holds of one weekly opportunities
// run for n opportunities: the keyword overview plus the n queued SERPs (labs
// is false in a market Labs does not serve), then, once the SERPs are back,
// the competitor page reads. Their sum is the run's maximum; a run buys fewer
// when results are missing, never more.
func OpportunityRunCeilings(n int, labs bool) (enrichUSD, parseUSD float64) {
	if n <= 0 {
		return 0, 0
	}
	if labs {
		enrichUSD += dataforseo.KeywordOverviewCostUSD(n)
	}
	enrichUSD += float64(n) * dataforseo.SerpCostUSD(OpportunitySerpDepth, true)
	parseUSD = dataforseo.ContentParsingCostUSD(n * OpportunityCompetitorPages)
	return enrichUSD, parseUSD
}

// OpportunityRunMaxUSD is the most one run for n opportunities can cost.
func OpportunityRunMaxUSD(n int, labs bool) float64 {
	enrich, parse := OpportunityRunCeilings(n, labs)
	return enrich + parse
}

// OpportunityRunMaxCredits is the most credits one run for n opportunities can
// charge: each hold is rounded up to whole credits on its own, exactly as the
// spend guard reserves them, so this is the number the screen shows.
func OpportunityRunMaxCredits(n int, labs bool) int64 {
	enrich, parse := OpportunityRunCeilings(n, labs)
	return CreditsForUSD(enrich) + CreditsForUSD(parse)
}

const (
	// ContentBriefSERPDepth is the row count used for a content brief's SERP lookup.
	ContentBriefSERPDepth = 30
	// ContentBriefReadPageLimit is the maximum page reads included in a brief.
	ContentBriefReadPageLimit = 8
	// ContentBriefParseAttempts is the most page reads a brief may try,
	// unreadable pages included: every attempt may be billed.
	ContentBriefParseAttempts = 16
	// ContentBriefKeywordLimit is the most keyword suggestions a brief buys.
	ContentBriefKeywordLimit = 20
)

// ContentBriefMaxUSD keeps the quote and provider hold on the published rates.
func ContentBriefMaxUSD() float64 {
	return dataforseo.SerpAIOverviewCostUSD(ContentBriefSERPDepth, false) +
		dataforseo.ContentParsingCostUSD(ContentBriefParseAttempts) +
		dataforseo.EstimateUSD("/v3/dataforseo_labs/google/keyword_suggestions/live", []byte(`[{"limit":`+strconv.Itoa(ContentBriefKeywordLimit+1)+`}]`))
}

// ActionCosts lists the typical cost of every feature that spends credits.
func ActionCosts() []ActionCost {
	out := make([]ActionCost, len(typicalUSD))
	for i, c := range typicalUSD {
		out[i] = ActionCost{Feature: c.feature, Action: c.action, Unit: c.unit, Credits: CreditsForUSD(c.usd), MaxCredits: CreditsForUSD(c.maxUSD)}
	}
	return out
}

// ActionMaxCredits returns the catalog's maximum shown before one action.
func ActionMaxCredits(feature spend.Feature, action string) int64 {
	for _, cost := range ActionCosts() {
		if cost.Feature == feature && cost.Action == action {
			return cost.MaxCredits
		}
	}
	return 0
}

func featureNames() []string {
	features := spend.Features()
	names := make([]string, len(features))
	for i, f := range features {
		names[i] = string(f)
	}
	return names
}

// PlagiarismCheckUSD is the flat price of one plagiarism check
// (plans.PlagiarismCheckCredits) in provider dollars, the unit holds are in.
func PlagiarismCheckUSD() float64 {
	return float64(plans.PlagiarismCheckCredits) / CreditsPerProviderUSD
}
