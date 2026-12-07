package opportunities

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// smallSite is shaped like a real young site: one page ranks just off page
// one for 52 related searches (5 to 18 impressions each, positions 15 to 20),
// a long tail of searches with one or two impressions, and a few rare long
// searches far down that are worth a tenth of a click a month.
func smallSite(host string) *gsc.OpportunityInputs {
	page := "https://" + host + "/keyword-rank-tracker"
	in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true}
	add := func(q string, impressions, position float64, page string) {
		in.Queries = append(in.Queries, gsc.OpportunityQuery{Query: q, Impressions: impressions, Position: position,
			Pages: []gsc.OpportunityPage{{Page: page, Impressions: impressions, Position: position}}})
	}
	add("google keyword ranking checker", 18, 18.4, page)
	add("google keyword ranking checker tool", 13, 17.2, page)
	add("keyword tracker google", 10, 16, page)
	add("multi keyword rank checker", 10, 19, page)
	for i := range 48 {
		add(fmt.Sprintf("rank checker variant %d", i), float64(5+i%5), 15+float64(i%6), page)
	}
	for i := range 250 {
		add(fmt.Sprintf("misc term %d", i), float64(1+i%2), float64(3+i%40), fmt.Sprintf("https://%s/p%d", host, i%20))
	}
	for i := range 3 {
		add(fmt.Sprintf("how do i check where my website ranks on google in city %d", i), 10, 32, "https://"+host+"/")
	}
	return in
}

func TestASmallSiteGetsOneRealCardForTheWholeFamilyOfSearches(t *testing.T) {
	got := SelectCandidates(smallSite("uplumo.com"), SelectOptions{Limit: 2, Languages: []string{"en"}, Domain: "uplumo.com"})
	if len(got) != 1 {
		t.Fatalf("cards = %d (%+v), want the one page card and nothing worth under a click", len(got), got)
	}
	c := got[0]
	if c.Kind != KindStriking || c.Page != "https://uplumo.com/keyword-rank-tracker" || c.Query != "google keyword ranking checker" {
		t.Fatalf("card = %s %q on %s: the strongest search is the keyword of the page's card", c.Kind, c.Query, c.Page)
	}
	if c.Metrics.QueryCount != 52 || len(c.Metrics.Queries) != DefaultRules().TopQueries || c.Metrics.Queries[0].Query != "google keyword ranking checker" {
		t.Fatalf("grouped searches = %d, listed %+v", c.Metrics.QueryCount, c.Metrics.Queries)
	}
	var impressions float64
	for _, q := range smallSite("uplumo.com").Queries[:52] {
		impressions += q.Impressions
	}
	if c.Metrics.Impressions != impressions || c.Impact < DefaultRules().MinImpactClicks || c.Action() != ActionEditPage {
		t.Fatalf("impressions %v (want the family's %v), impact %v, action %v", c.Metrics.Impressions, impressions, c.Impact, c.Action())
	}
	if !c.Metrics.FallbackCurve {
		t.Error("a young site has no click curve of its own: the card must say typical rates")
	}
	// The same data under the old fixed floor of 20 impressions found nothing.
	old := DefaultRules()
	old.FloorPercentile, old.FloorMin = 0, 20
	if got := SelectCandidates(smallSite("uplumo.com"), SelectOptions{Limit: 2, Domain: "uplumo.com", Rules: old}); len(got) != 0 {
		t.Fatalf("fixed floor 20 gave %d cards; the fixture must be one that only a scaled floor serves", len(got))
	}
}

func TestTheImpressionsFloorScalesWithTheSite(t *testing.T) {
	r := DefaultRules()
	row := func(impressions float64) gsc.OpportunityQuery { return gsc.OpportunityQuery{Impressions: impressions} }
	cases := []struct {
		name    string
		queries []gsc.OpportunityQuery
		want    float64
	}{
		{"no searches: the minimum", nil, 3},
		{"tiny site: never below the minimum", []gsc.OpportunityQuery{row(1), row(1), row(2)}, 3},
		{"middling site", []gsc.OpportunityQuery{row(1), row(5), row(9), row(20), row(30)}, 9},
		{"larger site: the floor rises with it", []gsc.OpportunityQuery{row(1), row(8), row(12), row(30), row(40)}, 12},
		{"huge searches never push the floor past the free analysis' own 20", []gsc.OpportunityQuery{row(10), row(40), row(60), row(900), row(5000)}, 20},
	}
	for _, tc := range cases {
		if got := r.impressionsFloor(tc.queries); got != tc.want {
			t.Errorf("%s: floor = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestACardWorthLessThanAClickIsNeverSelected(t *testing.T) {
	// 10 impressions at position 12: about 0.22 clicks a month at typical rates.
	in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true}
	for i := range 6 {
		in.Queries = append(in.Queries, queryRow(fmt.Sprintf("tiny %d", i), 10, 0, 12, fmt.Sprintf("/t%d", i)))
	}
	if got := SelectCandidates(in, SelectOptions{Limit: 5}); len(got) != 0 {
		t.Fatalf("selected %+v: nothing worth less than %v click(s) a month may be shown or bought", got, DefaultRules().MinImpactClicks)
	}
	// The same searches on one page add up to a real card.
	in.Queries = nil
	for i := range 6 {
		in.Queries = append(in.Queries, queryRow(fmt.Sprintf("tiny %d", i), 40, 0, 12, "/one"))
	}
	got := SelectCandidates(in, SelectOptions{Limit: 5})
	if len(got) != 1 || got[0].Metrics.QueryCount != 6 || got[0].Impact < 1 {
		t.Fatalf("grouped = %+v, want one card for the six searches", got)
	}
}

func TestAPageThatAlreadyRanksIsImprovedNotRewrittenFromScratch(t *testing.T) {
	long := "how do i choose running shoes for flat feet and wide toes"
	in := inputsWith(queryRow(long, 600, 0, 35, "/shoe-guide"))
	in.Queries = append(in.Queries, gsc.OpportunityQuery{Query: "how to waterproof leather boots for winter hiking", Impressions: 600, Position: 50})
	got := SelectCandidates(in, SelectOptions{Limit: 5, Languages: []string{"en"}, Rules: legacyRules()})
	byQuery := map[string]Candidate{}
	for _, c := range got {
		byQuery[c.Query] = c
	}
	if c := byQuery[long]; c.Kind != KindWeakPage || c.Action() != ActionEditPage || c.Page != "/shoe-guide" {
		t.Errorf("a page ranks at 35: %+v", c)
	}
	if c := byQuery["how to waterproof leather boots for winter hiking"]; c.Kind != KindContentGap || c.Action() != ActionNewArticle {
		t.Errorf("no page ranks at all: %+v", c)
	}
	steps := BuildSteps(byQuery[long], nil)[0]
	if strings.Contains(steps, "Write a new article") || !strings.Contains(steps, "Expand this page") {
		t.Errorf("a card for an existing page told the customer to write a new one: %q", steps)
	}
}

func TestOwnHost(t *testing.T) {
	for in, want := range map[string]string{
		"theshalimarhotel.com":             "theshalimarhotel.com",
		"WWW.Example.com":                  "example.com",
		"https://www.example.com/blog?x=1": "example.com",
		"shop.example.co.in":               "shop.example.co.in",
		"http://example.com:8080/":         "example.com",
		"":                                 "",
		"  ":                               "",
		"https://bücher.example/":          "bücher.example",
		"https://example.com./":            "example.com",
		"example.com/path/with spaces":     "example.com",
		"https://[::1]:80/":                "::1",
		"https://www.WWW.example.com/":     "www.example.com",
	} {
		if got := OwnHost(in); got != want {
			t.Errorf("OwnHost(%q) = %q, want %q", in, got, want)
		}
	}
	for page, want := range map[string]bool{
		"https://example.com/a":           false,
		"https://www.example.com/a":       false,
		"https://WWW.EXAMPLE.COM./a":      false,
		"/relative":                       false,
		"":                                false,
		"https://blog.example.com/a":      true,
		"https://example.com.evil.test/a": true,
		"https://notexample.com/a":        true,
	} {
		if got := foreign(page, "example.com"); got != want {
			t.Errorf("foreign(%q) = %v, want %v", page, got, want)
		}
	}
	if foreign("https://anything.test/", "") {
		t.Error("without a domain nothing can be called foreign")
	}
}

// spamSite is the owner's screenshot: spam subdomains got clicks, one real
// page of the site vanished from Google, and one legitimate page ranks.
func spamSite(root string) *gsc.OpportunityInputs {
	in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true}
	add := func(q string, impressions, clicks, position float64, page string) {
		in.Queries = append(in.Queries, gsc.OpportunityQuery{Query: q, Impressions: impressions, Clicks: clicks, Position: position,
			Pages: []gsc.OpportunityPage{{Page: page, Impressions: impressions, Clicks: clicks, Position: position}}})
	}
	add("geraitogel login", 5000, 400, 9, "https://geraitogel."+root+"/")
	add("togelin resmi", 3000, 200, 11, "https://togelin."+root+"/")
	add("hotel near the airport", 900, 3, 12, "https://www."+root+"/rooms")
	in.Decaying = []gsc.Decay{
		{Page: "https://geraitogel." + root + "/", Clicks: [3]float64{1849, 900, 0}, LostClicks: 1849},
		{Page: "https://www." + root + "/old-offer", Clicks: [3]float64{300, 150, 0}, LostClicks: 300},
		{Page: "https://www." + root + "/spa", Clicks: [3]float64{200, 140, 90}, LostClicks: 110, Impressions: 2500},
	}
	return in
}

func TestSpamSubdomainsGetOneFreeWarningAndNoNormalCards(t *testing.T) {
	got := SelectCandidates(spamSite("theshalimarhotel.com"), SelectOptions{Limit: 5, Domain: "theshalimarhotel.com"})
	if len(got) == 0 || got[0].Kind != KindForeignHosts {
		t.Fatalf("first card = %+v, want the subdomain warning on top", got)
	}
	w := got[0]
	hosts := []string{}
	for _, h := range w.Metrics.Hosts {
		hosts = append(hosts, h.Host)
	}
	if !slices.Equal(hosts, []string{"geraitogel.theshalimarhotel.com", "togelin.theshalimarhotel.com"}) {
		t.Fatalf("hosts = %v, want the two the data shows, most clicks first", hosts)
	}
	if w.Action() != ActionOpenPage || w.Page != "https://geraitogel.theshalimarhotel.com/" || w.Impact != 0 || !w.Kind.Free() {
		t.Fatalf("warning = %+v: free, opens the biggest host's page", w)
	}
	steps := BuildSteps(w, nil)
	if !strings.Contains(steps[0], "subdomains you may not run: geraitogel.theshalimarhotel.com (1849 clicks), togelin.theshalimarhotel.com (200 clicks)") ||
		!strings.Contains(steps[0], "spam or a hacked DNS record") {
		t.Errorf("warning text = %q", steps[0])
	}
	kinds := map[Kind]int{}
	for _, c := range got {
		kinds[c.Kind]++
		if c.Kind != KindForeignHosts && (strings.Contains(c.Page, "geraitogel") || strings.Contains(c.Page, "togelin")) {
			t.Errorf("a card on a host that is not the website's: %+v", c)
		}
	}
	if kinds[KindForeignHosts] != 1 {
		t.Errorf("warnings = %d, want one", kinds[KindForeignHosts])
	}
	if kinds[KindDecay] != 1 || kinds[KindStriking] != 1 {
		t.Errorf("kinds = %v, want the spa refresh and the rooms page", kinds)
	}
	dropped := []Candidate{}
	for _, c := range got {
		if c.Kind == KindDroppedPage {
			dropped = append(dropped, c)
		}
		if c.Kind == KindDecay && c.Page == "https://www.theshalimarhotel.com/old-offer" {
			t.Errorf("a page gone from Google was offered as a refresh: %+v", c)
		}
	}
	if len(dropped) != 1 || dropped[0].Page != "https://www.theshalimarhotel.com/old-offer" || dropped[0].Action() != ActionOpenPage {
		t.Fatalf("dropped = %+v, want one card for the old offer", dropped)
	}
	steps = BuildSteps(dropped[0], nil)
	if !strings.Contains(steps[0], "fell from 300 to 0") || strings.Contains(strings.Join(steps, " "), "0.0") ||
		!strings.Contains(steps[1], "URL Inspection") || !strings.Contains(steps[2], "redirect") {
		t.Errorf("dropped steps = %q", steps)
	}
	// Ignoring the warning keeps it away; a new host brings it back.
	again := SelectCandidates(spamSite("theshalimarhotel.com"), SelectOptions{Limit: 5, Domain: "theshalimarhotel.com", Settled: map[string]bool{w.DedupeKey: true}})
	if again[0].Kind == KindForeignHosts {
		t.Error("an ignored warning came back")
	}
	// Without a domain nothing can be called foreign.
	if got := SelectCandidates(spamSite("theshalimarhotel.com"), SelectOptions{Limit: 5}); got[0].Kind == KindForeignHosts {
		t.Error("a warning without knowing the website's own host")
	}
}

func TestNoMoreThanThreeDroppedPagesAreShown(t *testing.T) {
	in := &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true}
	for i := range 6 {
		in.Decaying = append(in.Decaying, gsc.Decay{Page: fmt.Sprintf("https://example.com/gone%d", i), Clicks: [3]float64{float64(100 + i*10), 50, 0}, LostClicks: float64(100 + i*10)})
	}
	got := SelectCandidates(in, SelectOptions{Limit: 1, Domain: "example.com"})
	if len(got) != 3 || got[0].Page != "https://example.com/gone5" {
		t.Fatalf("dropped = %+v, want the three biggest losses (and none counted against the plan's number)", got)
	}
}

func TestStepsNeverShowAFractionOfAClickLost(t *testing.T) {
	c := Candidate{Kind: KindDecay, Query: "q", Impact: 3, Metrics: Metrics{ClicksByWindow: []float64{1849, 900.4, 0}}}
	if got := BuildSteps(c, nil)[0]; !strings.Contains(got, "fell from 1849 to 0 over") {
		t.Errorf("decay step = %q: clicks are whole numbers", got)
	}
}
