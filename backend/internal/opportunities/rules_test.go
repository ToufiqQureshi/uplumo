package opportunities

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

func TestClassifierBucketsByLanguage(t *testing.T) {
	tests := []struct {
		name       string
		languages  []string
		query      string
		question   bool
		commercial bool
	}{
		{"english how", []string{"en"}, "how to fix a leaking tap", true, false},
		{"english question mark", []string{"en"}, "leaking tap fix?", true, false},
		{"english word inside is not a question", []string{"en"}, "plumbing what ever", false, false},
		{"english buying", []string{"en"}, "best crm vs hubspot", false, true},
		{"hinglish anywhere", []string{"hi-latn"}, "sasta shoes kaise kharide", true, true},
		{"hindi script", []string{"hi"}, "जूते कैसे चुनें", true, false},
		{"india list covers hinglish and english", LanguagesFor("en", 2356), "kitna price hai", true, true},
		{"spanish accents", []string{"es"}, "cómo arreglar un grifo", true, false},
		{"french", []string{"fr"}, "pourquoi mon robinet fuit", true, false},
		{"german", []string{"de"}, "warum tropft der wasserhahn", true, false},
		{"portuguese two words", []string{"pt"}, "o que fazer quando", true, false},
		{"unknown language falls back to nothing", nil, "how to fix a tap", false, false},
		{"unicode case folding", []string{"es"}, "CÓMO arreglar", true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := NewClassifier(tc.languages)
			if got := c.IsQuestion(tc.query); got != tc.question {
				t.Errorf("IsQuestion(%q) = %v, want %v", tc.query, got, tc.question)
			}
			if got := c.IsCommercial(tc.query); got != tc.commercial {
				t.Errorf("IsCommercial(%q) = %v, want %v", tc.query, got, tc.commercial)
			}
		})
	}
	// Words with regex meaning in a list must stay literal.
	if NewClassifier([]string{"fr"}).IsQuestion("est.ce que") {
		t.Error("a dot in a question word must not match any character")
	}
}

func TestLanguagesForAndLongQueries(t *testing.T) {
	if got := LanguagesFor("hi", 2840); !slices.Equal(got, []string{"hi", "hi-latn", "en"}) {
		t.Errorf("hindi site = %v", got)
	}
	if got := LanguagesFor("en-GB", 2826); !slices.Equal(got, []string{"en"}) {
		t.Errorf("british english = %v", got)
	}
	if got := LanguagesFor("th", 2764); len(got) != 0 {
		t.Errorf("an unlisted language gets %v, want none (long searches only)", got)
	}
	if !IsLong("one two three four five six seven eight") || IsLong("one two three four five six seven") {
		t.Error("long means eight words or more")
	}
	// Eight words in a language without spaces between words never count: the
	// rule stays language-free and says nothing it cannot know.
	if IsLong("日本語のとても長い検索フレーズです") {
		t.Error("a search without spaces is one word")
	}
}

func TestBrandTermsAndSiteKey(t *testing.T) {
	cases := []struct {
		name, domain string
		want         []string
	}{
		{"Dellas Resort", "https://www.dellaresorts.com/", []string{"Dellas Resort", "dellaresorts"}},
		{"Example", "example.co.uk", []string{"Example"}},
		{"Shop", "shop.example.co.in", []string{"Shop", "example"}},
		{"", "localhost", nil},
	}
	for _, tc := range cases {
		if got := BrandTerms(tc.name, tc.domain); !slices.Equal(got, tc.want) {
			t.Errorf("BrandTerms(%q, %q) = %v, want %v", tc.name, tc.domain, got, tc.want)
		}
	}
	a := SiteKey(Project{ID: "p1", Domain: "https://WWW.Example.com/blog"})
	b := SiteKey(Project{ID: "p2", Domain: "example.com"})
	if a != b || a != "example.com" {
		t.Errorf("one site must have one key whatever the project id: %q %q", a, b)
	}
	if SiteKey(Project{ID: "p3"}) != "project:p3" {
		t.Error("a site without a domain is keyed by its project")
	}
}

// legacyRules is the original fixed floor of 20 impressions, for the tests
// that were written for it: no percentile, a floor of 20.
func legacyRules() Rules {
	r := DefaultRules()
	r.FloorPercentile, r.FloorMin = 0, 20
	return r
}

func queryRow(q string, impressions, clicks, position float64, page string) gsc.OpportunityQuery {
	return gsc.OpportunityQuery{Query: q, Impressions: impressions, Clicks: clicks, Position: position,
		Pages: []gsc.OpportunityPage{{Page: page, Impressions: impressions, Clicks: clicks, Position: position}}}
}

func inputsWith(queries ...gsc.OpportunityQuery) *gsc.OpportunityInputs {
	return &gsc.OpportunityInputs{Connected: true, WindowDays: 91, DecayAvailable: true,
		CTRCurve: map[int]float64{5: 0.10, 3: 0.2}, Queries: queries}
}

func TestSelectCandidatesFindsEachKindAndRanksByImpact(t *testing.T) {
	in := inputsWith(
		queryRow("red shoes", 900, 9, 11, "/red"),                                   // striking
		queryRow("tiny", 10, 0, 12, "/tiny"),                                        // under the floor
		queryRow("how do i choose running shoes for flat feet", 200, 0, 30, "/old"), // question far away
		queryRow("brand new thing", 500, 2, 3, "/new"),                              // on page one: no card
	)
	in.CTRGaps = []gsc.CTRGap{{Query: "blue shoes", Page: "/blue", Impressions: 1000, Clicks: 11, CTR: 0.011, Position: 3, ExpectedCTR: 0.2, PossibleClicks: 189}}
	in.Cannibalization = []gsc.Cannibalized{{Query: "shoe care", Leader: "/care", Impressions: 400, Clicks: 8,
		Pages: []gsc.CompetingPage{{Page: "/care", Position: 6}, {Page: "/guide", Position: 9}}}}
	in.Decaying = []gsc.Decay{{Page: "/care", Clicks: [3]float64{300, 200, 100}, LostClicks: 200, Impressions: 500}}
	in.Queries = append(in.Queries, queryRow("shoe care", 400, 8, 7, "/care"),
		// No page of the site shows for it at all: the only case for a new article.
		gsc.OpportunityQuery{Query: "how can i repair suede boots at home", Impressions: 300, Position: 40})

	got := SelectCandidates(in, SelectOptions{Limit: 10, Languages: []string{"en"}, Rules: legacyRules()})
	kinds := map[Kind]Candidate{}
	for _, c := range got {
		kinds[c.Kind] = c
		if c.Impact <= 0 || c.Metrics.WindowDays != 91 {
			t.Errorf("%+v needs a positive monthly impact and its window", c)
		}
	}
	for _, k := range []Kind{KindStriking, KindCTRGap, KindContentGap, KindWeakPage, KindDecay} {
		if _, ok := kinds[k]; !ok {
			t.Errorf("no %s card in %+v", k, got)
		}
	}
	// Cannibalization of "shoe care" competes with the decay card for that page
	// only by key: both are different cards (search vs page).
	if _, ok := kinds[KindCannibalization]; !ok {
		t.Errorf("no cannibalization card in %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Score > got[i-1].Score {
			t.Errorf("order broken at %d: %v then %v", i, got[i-1].Score, got[i].Score)
		}
	}
	// Striking: 900 impressions, 9 clicks, own curve at position 5 = 10%.
	// (900*0.10 - 9) / (91/30.4 months)
	wantStriking := (900*0.10 - 9) / (91.0 / 30.4)
	if d := kinds[KindStriking].Impact - wantStriking; d > 1e-9 || d < -1e-9 {
		t.Errorf("striking impact = %v, want %v from the site's own curve", kinds[KindStriking].Impact, wantStriking)
	}
	if kinds[KindStriking].Metrics.FallbackCurve {
		t.Error("the site has its own curve at position 5: no fallback")
	}
	if m := kinds[KindWeakPage].Metrics; !m.FallbackCurve || !m.Question || !m.LongQuery {
		t.Errorf("weak page = %+v: position 8 has no own curve, so typical rates apply", m)
	}
	if kinds[KindDecay].Query != "shoe care" || kinds[KindDecay].Page != "/care" {
		t.Errorf("a decaying page is searched by the search that brings it most clicks: %+v", kinds[KindDecay])
	}
	// A page of the site already ranks for the question (far down): improve that
	// page. Only a search no page shows for is a new article.
	if kinds[KindContentGap].Action() != ActionNewArticle || kinds[KindWeakPage].Action() != ActionEditPage ||
		kinds[KindWeakPage].Page != "/old" || kinds[KindStriking].Action() != ActionEditPage {
		t.Errorf("content gap %v, weak page %v: a new article only when no page ranks", kinds[KindContentGap].Action(), kinds[KindWeakPage].Action())
	}
}

func TestSelectCandidatesLimitsDedupesAndRespectsSettled(t *testing.T) {
	var qs []gsc.OpportunityQuery
	for i := range 12 {
		qs = append(qs, queryRow(fmt.Sprintf("keyword %d", i), float64(2000-i*100), 1, 12, fmt.Sprintf("/p%d", i)))
	}
	in := inputsWith(qs...)
	// The same search as a CTR gap too: still one card.
	in.CTRGaps = []gsc.CTRGap{{Query: "keyword 0", Page: "/p0", PossibleClicks: 5, Impressions: 2000}}
	for _, limit := range []int{2, 5, 10} {
		got := SelectCandidates(in, SelectOptions{Limit: limit, Rules: legacyRules()})
		if len(got) != limit {
			t.Errorf("limit %d gave %d cards: the plan number is a hard upper bound", limit, len(got))
		}
		seen := map[string]bool{}
		for _, c := range got {
			if seen[c.DedupeKey] {
				t.Errorf("limit %d: %q twice", limit, c.DedupeKey)
			}
			seen[c.DedupeKey] = true
		}
	}
	if got := SelectCandidates(in, SelectOptions{Limit: 0}); got != nil {
		t.Errorf("limit 0 (the Free plan) gave %d cards", len(got))
	}
	first := SelectCandidates(in, SelectOptions{Limit: 2, Rules: legacyRules()})
	got := SelectCandidates(in, SelectOptions{Limit: 2, Rules: legacyRules(), Settled: map[string]bool{first[0].DedupeKey: true}})
	if got[0].DedupeKey == first[0].DedupeKey || got[1].DedupeKey != first[1].DedupeKey && got[0].DedupeKey != first[1].DedupeKey {
		t.Errorf("a done or ignored search came back: %v then %v", first, got)
	}
	if SelectCandidates(&gsc.OpportunityInputs{}, SelectOptions{Limit: 5}) != nil || SelectCandidates(nil, SelectOptions{Limit: 5}) != nil {
		t.Error("not connected or no data must give nothing")
	}
}

func TestCommercialSearchesRankHigher(t *testing.T) {
	in := inputsWith(queryRow("crm pricing", 1000, 5, 12, "/a"), queryRow("crm history", 1050, 5, 12, "/b"))
	got := SelectCandidates(in, SelectOptions{Limit: 2, Languages: []string{"en"}, Rules: legacyRules()})
	if got[0].Query != "crm pricing" || !got[0].Metrics.Commercial {
		t.Errorf("order = %v: a buying word lifts the score, but only the score", got)
	}
	if got[0].Impact >= got[1].Impact {
		t.Error("the boost changes the rank, never the clicks shown")
	}
}

func TestScheduleDays(t *testing.T) {
	wed := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) // Wednesday, ISO week 50
	if Week(wed) != "2026-W50" {
		t.Fatalf("week = %s", Week(wed))
	}
	// Tuesday 8 Dec 06:00 UTC is this week's Tuesday run (already past).
	if got := dueAt(wed, int(time.Tuesday)); !got.Equal(time.Date(2026, 12, 8, 6, 0, 0, 0, time.UTC)) {
		t.Errorf("tuesday due = %v", got)
	}
	// Sunday belongs to the end of the ISO week.
	if got := dueAt(wed, int(time.Sunday)); !got.Equal(time.Date(2026, 12, 13, 6, 0, 0, 0, time.UTC)) {
		t.Errorf("sunday due = %v", got)
	}
	if got := nextRun(wed, int(time.Friday), "", ""); got.Format("2006-01-02") != "2026-12-11" {
		t.Errorf("friday next run = %v", got)
	}
	// Tuesday already passed and the week was skipped on switching on.
	if got := nextRun(wed, int(time.Tuesday), "2026-W50", ""); got.Format("2006-01-02") != "2026-12-15" {
		t.Errorf("skipped tuesday next run = %v", got)
	}
	if got := nextRun(wed, int(time.Friday), "", "2026-W50"); got.Format("2006-01-02") != "2026-12-18" {
		t.Errorf("a run already made this week moves it to next week: %v", got)
	}
	if Week(time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC)) != "2026-W53" {
		t.Error("ISO year edge")
	}
}

func TestBuildStepsComeFromTheData(t *testing.T) {
	c := Candidate{Kind: KindStriking, Query: "red shoes", Page: "/red", Impact: 40,
		Metrics: Metrics{Position: 11.2, TargetPosition: 5}}
	e := &Enrichment{
		Features:  Features{PeopleAlsoAsk: true, FeaturedSnippet: true},
		Questions: []string{"Are red shoes comfortable?"},
		Competitors: []CompetitorPage{
			{Headings: []string{"Sizing guide", "Care"}},
			{Headings: []string{"Sizing Guide!", "Care"}},
			{Headings: []string{"Sizing guide", "Reviews"}},
		},
		OwnHeadings: []string{"Care and cleaning"},
	}
	steps := BuildSteps(c, e)
	if len(steps) != 3 {
		t.Fatalf("steps = %v, want the lead and two data steps", steps)
	}
	if !strings.Contains(steps[0], "position 11.2") || !strings.Contains(steps[0], "position 5") {
		t.Errorf("lead = %q", steps[0])
	}
	if steps[1] != "Add a section on “Sizing guide”: 3 of the top 3 results have it." {
		t.Errorf("heading step = %q (Care is covered by the customer's page)", steps[1])
	}
	if !strings.Contains(steps[2], "People Also Ask") || !strings.Contains(steps[2], "Are red shoes comfortable?") {
		t.Errorf("faq step = %q", steps[2])
	}
	// Without anything bought the card still has its Search Console step.
	if got := BuildSteps(c, nil); len(got) != 1 {
		t.Errorf("no enrichment: %v", got)
	}
	gap := BuildSteps(Candidate{Kind: KindCTRGap, Query: "q", Impact: 3, Metrics: Metrics{Position: 2, CTR: 0.011, ExpectedCTR: 0.08}}, nil)[0]
	if !strings.Contains(gap, "1.1% clicks at position 2.0") || !strings.Contains(gap, "8.0%") {
		t.Errorf("ctr gap step = %q", gap)
	}
	fb := BuildSteps(Candidate{Kind: KindContentGap, Query: "q", Impact: 3, Metrics: Metrics{Position: 40, TargetPosition: 8, FallbackCurve: true}}, nil)[0]
	if !strings.Contains(fb, "typical click rates") {
		t.Errorf("a fallback estimate must say so: %q", fb)
	}
}

func TestParseSerpAndHeadings(t *testing.T) {
	ready := []byte(`{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"items":[
		{"type":"featured_snippet"},{"type":"ai_overview"},
		{"type":"people_also_ask","items":[{"title":"What is it?"},{"title":" "}]},
		{"type":"organic","rank_group":1,"domain":"www.a.com","url":"https://www.a.com/x","title":"A"},
		{"type":"organic","rank_group":2,"domain":"b.com","url":"https://b.com/","title":"B"}]}]}]}`)
	got := parseSerp(ready)
	if got.status != serpReady || len(got.results) != 2 || got.results[0].Domain != "a.com" ||
		!got.features.FeaturedSnippet || !got.features.AIOverview || !got.features.PeopleAlsoAsk || len(got.questions) != 1 {
		t.Errorf("serp = %+v", got)
	}
	if parseSerp([]byte(`{"status_code":20000,"tasks":[{"status_code":40601}]}`)).status != serpPending {
		t.Error("a queued task is pending")
	}
	if a := parseSerp([]byte(`{"status_code":20000,"tasks":[{"status_code":40102}]}`)); a.status != serpReady || len(a.results) != 0 {
		t.Error("No Search Results is an empty SERP, not a failure")
	}
	if a := parseSerp([]byte(`{"status_code":20000,"tasks":[{"status_code":40106,"result":[{"items":[{"type":"organic","rank_group":1,"domain":"a.com","url":"https://a.com/"}]}]}]}`)); a.status != serpReady || len(a.results) != 1 {
		t.Errorf("partial results are a ready SERP: %+v", a)
	}
	if parseSerp([]byte(`{"status_code":20000,"tasks":[{"status_code":40501}]}`)).status != serpFailed || parseSerp([]byte(`nope`)).status != serpFailed {
		t.Error("a failed task or bad body fails")
	}
	page, ok := parseHeadings([]byte(`{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"items":[{"page_content":{
		"main_topic":[{"h_title":"Intro","main_title":"The page"}],"secondary_topic":[{"h_title":"intro"},{"h_title":"Sizing"}]}}]}]}]}`), "https://a.com")
	if !ok || page.Title != "The page" || !slices.Equal(page.Headings, []string{"Intro", "Sizing"}) {
		t.Errorf("headings = %+v %v", page, ok)
	}
	if _, ok := parseHeadings([]byte(`{"status_code":20000,"tasks":[{"status_code":40501}]}`), "u"); ok {
		t.Error("a failed parse has no headings")
	}
}

func TestCleanKeyword(t *testing.T) {
	long := strings.Repeat("a", MaxKeywordRunes+1)
	for q, want := range map[string]string{
		"  red   shoes ": "red shoes",
		"जूते कैसे चुनें": "जूते कैसे चुनें",
		"":                 "",
		"site:example.com": "", // an operator bills five times
		"allintitle: x":    "",
		"bad\x00char":      "",
		long:               "",
	} {
		if got := CleanKeyword(q); got != want {
			t.Errorf("CleanKeyword(%q) = %q, want %q", q, got, want)
		}
	}
}
