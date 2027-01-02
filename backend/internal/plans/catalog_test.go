package plans

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
)

func TestCatalogMatchesTheOwnersPlanTable(t *testing.T) {
	want := []struct {
		id                                   string
		price, usd, sites, keywords, members int
		credits                              int64
	}{
		{Free, 0, 0, 1, 0, 1, 0},
		{Basic, 999, 15, 1, 50, 1, 4000},
		{Pro, 2499, 39, 3, 200, 3, 10000},
		{Business, 4999, 69, 10, 400, 5, 15000},
	}
	got := Catalog()
	if len(got) != len(want) {
		t.Fatalf("catalog has %d plans, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.id || g.PriceINR != w.price || g.PriceUSD != w.usd || g.Sites != w.sites || g.TrackedKeywords != w.keywords || g.Members != w.members || g.MonthlyCredits != w.credits {
			t.Errorf("plan %d = %s ₹%d $%d, %d sites, %d keywords, %d members, %d credits; want %+v",
				i, g.ID, g.PriceINR, g.PriceUSD, g.Sites, g.TrackedKeywords, g.Members, g.MonthlyCredits, w)
		}
		if g.Name == "" || g.Summary == "" || len(g.Offers()) == 0 {
			t.Errorf("plan %s has no name, summary or offers to show a customer", g.ID)
		}
		if g.TrackedKeywords > 0 && g.RankSchedule != RankScheduleWeekly {
			t.Errorf("plan %s rank schedule = %q, want weekly", g.ID, g.RankSchedule)
		}
	}
	if !slices.Equal(Paid(), []string{Basic, Pro, Business}) {
		t.Errorf("Paid() = %v", Paid())
	}
}

func TestEachPlanIncludesExactlyItsFeatures(t *testing.T) {
	all := []Feature{GoogleData, Keywords, RankTracking, FullAudit, Publishing, Backlinks, DomainResearch, AIVisibility, AIWriting, WhiteLabel, IndexNow, CreditPacks, SiteAddOn}
	want := map[string][]Feature{
		Free:     nil,
		Basic:    {GoogleData, Keywords, RankTracking, FullAudit, Publishing, AIWriting, IndexNow, SiteAddOn},
		Pro:      {GoogleData, Keywords, RankTracking, FullAudit, Publishing, AIWriting, IndexNow, SiteAddOn, Backlinks, DomainResearch, AIVisibility, CreditPacks},
		Business: all,
	}
	for id, included := range want {
		plan, ok := Get(id)
		if !ok {
			t.Fatalf("Get(%q) not found", id)
		}
		for _, feature := range all {
			if got, want := plan.Allows(feature), slices.Contains(included, feature); got != want {
				t.Errorf("%s allows %s = %v, want %v", id, feature, got, want)
			}
		}
	}
	if _, ok := Get("enterprise"); ok {
		t.Error("Get found a plan that is not in the catalog")
	}
}

func TestUnlimitedAllowsEverythingAndHasNoLimits(t *testing.T) {
	for _, feature := range businessFeatures {
		if !Unlimited.Allows(feature) {
			t.Errorf("Unlimited does not allow %s", feature)
		}
	}
	if Unlimited.Sites != 0 || Unlimited.TrackedKeywords != 0 || Unlimited.Members != 0 {
		t.Errorf("Unlimited carries limits: %+v", Unlimited)
	}
}

func TestCallersCannotChangeTheCatalog(t *testing.T) {
	first, _ := Get(Pro)
	first.features[0] = "mutated"
	Catalog()[2].features[0] = "mutated"

	second, _ := Get(Pro)
	if !second.Allows(GoogleData) {
		t.Fatal("a caller's change reached the shared catalog")
	}
	// Basic's list is the base of Pro's and Business's; they must not share it.
	if basic, _ := Get(Basic); basic.Allows(Backlinks) || basic.Allows(WhiteLabel) || basic.Allows(CreditPacks) {
		t.Fatal("Basic picked up a feature of a higher plan")
	}
}

// Credits are worth 1/1280 of a US dollar of provider cost (1,000 per dollar
// with a 1.28 markup). A plan's grant is the most one workspace can cost
// Uplumo in a month, so it must stay well under the price.
func TestNoPlanCanCostMoreThanAThirdOfItsPrice(t *testing.T) {
	const inrPerUSD = 90.0 // a rupee that has weakened, to keep a margin
	for _, plan := range Catalog() {
		providerINR := float64(plan.MonthlyCredits) / 1280 * inrPerUSD
		if providerINR > float64(plan.PriceINR)/3 {
			t.Errorf("%s: credits can cost ₹%.0f a month at the provider, more than a third of ₹%d", plan.ID, providerINR, plan.PriceINR)
		}
		// The USD price is set on its own, so it needs the same margin.
		if providerUSD := float64(plan.MonthlyCredits) / 1280; providerUSD > float64(plan.PriceUSD)/3 {
			t.Errorf("%s: credits can cost $%.2f a month at the provider, more than a third of $%d", plan.ID, providerUSD, plan.PriceUSD)
		}
	}
}

// hasOffer reports whether the plan's card lists an offer titled title.
func hasOffer(plan Definition, title string) bool {
	return slices.ContainsFunc(plan.Offers(), func(o Offer) bool { return o.Title == title })
}

// The card states the keyword limit the plan enforces, so the pricing page
// never promises more than KeywordLimit allows.
func TestRankTrackingOfferMatchesTheLimit(t *testing.T) {
	for _, plan := range Catalog() {
		want := fmt.Sprintf("Rank tracking for %d keywords", plan.TrackedKeywords)
		if got := hasOffer(plan, want); got != plan.Allows(RankTracking) {
			t.Errorf("%s offers %q = %v, want %v", plan.ID, want, got, plan.Allows(RankTracking))
		}
	}
}

// A plan's tracked keywords, checked weekly at its deepest allowed depth with
// the scheduled (queued) price, must fit in its monthly credits, or the rank
// tracking it sells runs out of credits mid-month.
func TestWeeklyRankTrackingFitsInTheMonthlyCredits(t *testing.T) {
	const checksPerMonth = 4.35
	for _, plan := range Catalog() {
		if plan.TrackedKeywords == 0 {
			continue
		}
		if plan.MaxSerpDepth < 10 || plan.MaxSerpDepth > 100 || plan.MaxSerpDepth%10 != 0 {
			t.Fatalf("%s: MaxSerpDepth %d is not 10 to 100 in steps of 10", plan.ID, plan.MaxSerpDepth)
		}
		perCheckUSD := dataforseo.SerpCostUSD(plan.MaxSerpDepth, true)
		credits := math.Ceil(float64(plan.TrackedKeywords) * checksPerMonth * perCheckUSD * 1280)
		if credits > float64(plan.MonthlyCredits) {
			t.Errorf("%s: weekly rank tracking costs %.0f credits a month, over the %d it grants", plan.ID, credits, plan.MonthlyCredits)
		}
	}
}

// A bigger credit pack must cost less per credit than a smaller one, in every
// currency: at $59 the 15,000 pack cost more than three 5,000 packs ($57).
func TestABiggerCreditPackCostsLessPerCredit(t *testing.T) {
	var credits []Pack
	for _, p := range Packs() {
		if p.Credits > 0 {
			credits = append(credits, p)
		}
	}
	if len(credits) < 2 {
		t.Fatalf("found %d credit packs, want at least 2 to compare", len(credits))
	}
	slices.SortFunc(credits, func(a, b Pack) int { return cmp.Compare(a.Credits, b.Credits) })
	for _, currency := range []string{INR, USD} {
		for i, big := range credits[1:] {
			small := credits[i]
			if big.Price(currency)*small.Credits >= small.Price(currency)*big.Credits {
				t.Errorf("%s: %s at %d is not cheaper per credit than %s at %d", currency, big.ID, big.Price(currency), small.ID, small.Price(currency))
			}
		}
	}
}

func TestPacksMatchTheOwnersPrices(t *testing.T) {
	want := []Pack{
		{ID: "credits_5000", PriceINR: 1499, PriceUSD: 19, Credits: 5000, Feature: CreditPacks},
		{ID: "credits_15000", PriceINR: 3999, PriceUSD: 49, Credits: 15000, Feature: CreditPacks},
		{ID: "sites_1", PriceINR: 999, PriceUSD: 12, Sites: 1, Feature: SiteAddOn},
		// GrowMy (owner, 9 Dec 2026): ₹5,499 / $69 for 30 days and 15,000 of
		// its own credits, never workspace credits.
		{ID: "rifza_30", PriceINR: 5499, PriceUSD: 69, RifzaDays: 30, RifzaCredits: 15000, Feature: RifzaAddOn},
		// Uplumo Ads (owner, 14 Dec 2026): never workspace credits.
		{ID: "ads_starter_30", PriceINR: 1499, PriceUSD: 29, AdsDays: 30, AdSpendINR: 25000, AdSpendUSD: 500, AdAccounts: 1, Feature: AdsAddOn},
		{ID: "ads_growth_30", PriceINR: 4999, PriceUSD: 99, AdsDays: 30, AdSpendINR: 100000, AdSpendUSD: 2000, AdAccounts: 3, Feature: AdsAddOn},
		{ID: "ads_scale_30", PriceINR: 14999, PriceUSD: 299, AdsDays: 30, AdSpendINR: 500000, AdSpendUSD: 10000, AdAccounts: 10, Feature: AdsAddOn},
	}
	got := Packs()
	if len(got) != len(want) {
		t.Fatalf("Packs() has %d packs, want %d", len(got), len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.ID || g.PriceINR != w.PriceINR || (w.PriceUSD != 0 && g.PriceUSD != w.PriceUSD) || g.Credits != w.Credits || g.Sites != w.Sites ||
			g.RifzaDays != w.RifzaDays || g.AdsDays != w.AdsDays || g.AdSpendINR != w.AdSpendINR || g.AdSpendUSD != w.AdSpendUSD || g.AdAccounts != w.AdAccounts || g.RifzaCredits != w.RifzaCredits || g.Feature != w.Feature || g.Name == "" {
			t.Errorf("pack %d = %+v, want %+v", i, g, w)
		}
		kinds := 0
		for _, adds := range []bool{g.Credits > 0, g.Sites > 0, g.RifzaDays > 0, g.AdsDays > 0} {
			if adds {
				kinds++
			}
		}
		if kinds != 1 {
			t.Errorf("pack %s must add exactly one of credits, sites, GrowMy days or Ads days", g.ID)
		}
		if p, ok := GetPack(g.ID); !ok || p != g {
			t.Errorf("GetPack(%q) = %+v, %v", g.ID, p, ok)
		}
	}
	if _, ok := GetPack("agency"); ok {
		t.Error("GetPack found a pack that is not sold")
	}
	free, _ := Get(Free)
	if free.Allows(AdsAddOn) {
		t.Error("the Free plan can buy Uplumo Ads")
	}
	if AdsGoogleDailyOpsPerWorkspace != 300 || AdsGoogleDailyOpsTotal != 2700 {
		t.Error("Google Ads daily operation limits changed")
	}
	if free.Allows(CreditPacks) || free.Allows(SiteAddOn) {
		t.Error("Free may buy packs; only paid plans may")
	}
	if basic, _ := Get(Basic); basic.Allows(CreditPacks) {
		t.Error("Basic may buy credit packs; only Pro and Business may")
	}
	for _, id := range Paid() {
		if plan, _ := Get(id); !plan.Allows(SiteAddOn) {
			t.Errorf("%s cannot buy extra websites; every paid plan may", id)
		}
	}
}

// Only plans that include CreditPacks may buy one, so a pack must not sell a
// credit for less than the cheapest such plan's grant does, and its credits
// must never cost Uplumo more than a third of its price at the provider.
func TestCreditPacksKeepTheMargin(t *testing.T) {
	const inrPerUSD = 90.0
	cheapest := math.Inf(1)
	for _, plan := range Catalog() {
		if plan.Allows(CreditPacks) {
			cheapest = min(cheapest, float64(plan.PriceINR)/float64(plan.MonthlyCredits))
		}
	}
	for _, pack := range Packs() {
		if pack.Credits == 0 {
			continue
		}
		if perCredit := float64(pack.PriceINR) / float64(pack.Credits); perCredit < cheapest {
			t.Errorf("%s costs ₹%.3f a credit, less than a plan's ₹%.3f", pack.ID, perCredit, cheapest)
		}
		if providerINR := float64(pack.Credits) / 1280 * inrPerUSD; providerINR > float64(pack.PriceINR)/3 {
			t.Errorf("%s can cost ₹%.0f at the provider, more than a third of ₹%d", pack.ID, providerINR, pack.PriceINR)
		}
	}
}

func TestCurrencyFor(t *testing.T) {
	for country, want := range map[string]string{"IN": INR, "": INR, "US": USD, "GB": USD, "AE": USD} {
		if got := CurrencyFor(country); got != want {
			t.Errorf("CurrencyFor(%q) = %s, want %s", country, got, want)
		}
	}
	pro, _ := Get(Pro)
	if pro.Price(INR) != 2499 || pro.Price(USD) != 39 || pro.Price("EUR") != 0 {
		t.Errorf("Pro prices = %d INR, %d USD, %d EUR; want 2499, 39, 0", pro.Price(INR), pro.Price(USD), pro.Price("EUR"))
	}
}

// The weekly opportunities each plan gets are the owner's numbers (Free 0,
// Basic 2, Pro 5, Business 10), and the card line is written from the same
// field, so the page cannot promise more than the plan enforces.
func TestWeeklyOpportunitiesPerPlan(t *testing.T) {
	want := map[string]int{Free: 0, Basic: 2, Pro: 5, Business: 10}
	for id, n := range want {
		plan, ok := Get(id)
		if !ok || plan.WeeklyOpportunities != n {
			t.Errorf("%s weekly opportunities = %d, want %d", id, plan.WeeklyOpportunities, n)
		}
		line := OpportunitiesHighlight(n)
		if got := hasOffer(plan, line); got != (n > 0) {
			t.Errorf("%s card has the opportunities line %q = %v, want %v", id, line, got, n > 0)
		}
		if n == 0 {
			for _, o := range plan.Offers() {
				if strings.Contains(o.Title+o.Detail, "opportunit") {
					t.Errorf("%s card promises opportunities: %+v", id, o)
				}
			}
		}
	}
	if Unlimited.WeeklyOpportunities != 10 {
		t.Errorf("Unlimited opportunities = %d, want the Business number", Unlimited.WeeklyOpportunities)
	}
	if OpportunitiesHighlight(1) != "1 weekly SEO opportunity per website" {
		t.Error("the singular line is wrong")
	}
}

func TestEveryPaidPlanOffersMonthlyClientReports(t *testing.T) {
	if free, _ := Get(Free); hasOffer(free, ClientReportsOffer) {
		t.Error("Free card offers client reports it cannot build")
	}
	for _, id := range Paid() {
		plan, ok := Get(id)
		if !ok || !hasOffer(plan, ClientReportsOffer) {
			t.Errorf("%s card does not mention monthly client reports", id)
		}
		if !plan.Allows(GoogleData) {
			t.Errorf("%s card promises client report emails its plan cannot send", id)
		}
	}
}

// Fix-it is listed on exactly the plans whose Publishing feature lets it run.
func TestFixItLineMatchesPublishing(t *testing.T) {
	for _, plan := range Catalog() {
		if got := hasOffer(plan, FixItHighlight); got != plan.Allows(Publishing) {
			t.Errorf("%s lists Fix-it = %v, but Publishing = %v", plan.ID, got, plan.Allows(Publishing))
		}
	}
}
