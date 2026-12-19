package analyst

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func baseInputs() Inputs {
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	return Inputs{ProjectID: "p1", ProjectName: "acme.com", Week: Week(now), Window: windowFor(now), Now: now}
}

func TestComposeEmptyBrief(t *testing.T) {
	for _, tc := range []struct {
		name     string
		in       func(Inputs) Inputs
		headline string
	}{
		{"nothing connected asks to connect", func(in Inputs) Inputs { return in }, "Connect Google Search Console"},
		{"connected but rankings without moves", func(in Inputs) Inputs { in.Rankings = &RankData{}; return in }, "Nothing changed enough"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := Compose(tc.in(baseInputs()))
			if !b.Empty || !strings.HasPrefix(b.Headline, tc.headline) {
				t.Fatalf("empty=%v headline=%q", b.Empty, b.Headline)
			}
			if b.Actions == nil || b.Wins == nil || b.Watch == nil || b.Numbers == nil {
				t.Fatal("lists must be empty, not nil, so the JSON is [] for the screen")
			}
		})
	}
}

func TestComposeHeadlineTrend(t *testing.T) {
	for _, tc := range []struct {
		name        string
		now, before float64
		want        string
	}{
		{"up", 1240, 1000, "Clicks from Google are up 24% on the 28 days before (1,240, was 1,000)."},
		{"down", 800, 1000, "Clicks from Google are down 20% on the 28 days before (800, was 1,000)."},
		{"steady", 1050, 1000, "Clicks from Google held steady at 1,050."},
		{"no earlier clicks", 12, 0, "Clicks from Google: 12 in the last 28 days."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := baseInputs()
			in.Search = &SearchData{Now: Totals{Clicks: tc.now}, Before: Totals{Clicks: tc.before}}
			if got := Compose(in).Headline; got != tc.want {
				t.Fatalf("headline = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComposeActionsRankDedupeAndCap(t *testing.T) {
	in := baseInputs()
	in.Search = &SearchData{
		Now: Totals{Clicks: 100}, Before: Totals{Clicks: 100},
		Actions: []SearchAction{
			{Kind: "losing_page", Page: "https://acme.com/pricing", Impact: 40},
			{Kind: "ctr_gap", Page: "https://acme.com/blog/seo", Subject: "seo tips", Impact: 25},
			{Kind: "decaying_page", Page: "https://acme.com/guide", Impact: 10, Clicks: []float64{90, 60, 30}},
			{Kind: "losing_page", Page: "https://acme.com/tiny", Impact: 0.4},
		},
	}
	in.HasOppRun = true
	in.Opportunities = []OpportunityItem{
		// Same page as the losing page: kept only once, the bigger one wins.
		{Kind: "weak_page", Page: "https://acme.com/pricing", Query: "acme price", Impact: 12, Steps: []string{"Add a price table."}},
		{Kind: "striking_distance", Query: "best crm", Impact: 30, Steps: []string{"Add a section."}},
		{Kind: "dropped_page", Page: "https://acme.com/old", Impact: 99},
	}
	b := Compose(in)
	if len(b.Actions) != maxActions {
		t.Fatalf("actions = %d, want %d: %+v", len(b.Actions), maxActions, b.Actions)
	}
	want := []string{"Win back clicks on /pricing", "Move “best crm” onto page one", "Rewrite the Google title and description of /blog/seo"}
	for i, title := range want {
		if b.Actions[i].Title != title {
			t.Fatalf("action %d = %q, want %q", i, b.Actions[i].Title, title)
		}
	}
	// Each action opens the screen that shows it: the Google Search page for
	// a page losing clicks, Fix it for a title to rewrite.
	if !strings.HasPrefix(b.Actions[0].Path, "/p/p1/search-performance?") || b.Actions[1].Path != "/p/p1/search-performance?tab=opportunities" || b.Actions[2].Path != "/p/p1/fix-it" {
		t.Fatalf("paths = %q, %q, %q", b.Actions[0].Path, b.Actions[1].Path, b.Actions[2].Path)
	}
	if !strings.HasSuffix(b.Headline, "Three things are worth doing this week.") {
		t.Fatalf("headline = %q", b.Headline)
	}
	if !b.Sources.SearchConsole || !b.Sources.Opportunities || b.Sources.Analytics {
		t.Fatalf("sources = %+v", b.Sources)
	}
}

// Every Search Console action opens a screen that shows that work, never an
// empty one.
func TestComposeActionScreens(t *testing.T) {
	cases := []struct{ kind, want string }{
		{"losing_page", "/p/p1/search-performance?pageMatch=equals&pageText=https%3A%2F%2Facme.com%2Fpricing&tab=pages"},
		{"decaying_page", "/p/p1/search-performance?pageMatch=equals&pageText=https%3A%2F%2Facme.com%2Fpricing&tab=pages"},
		{"cannibalization", "/p/p1/search-performance?queryMatch=equals&queryText=acme%20price&tab=pages"},
		{"ctr_gap", "/p/p1/fix-it"},
	}
	for _, c := range cases {
		in := Inputs{ProjectID: "p1", Search: &SearchData{Actions: []SearchAction{
			{Kind: c.kind, Page: "https://acme.com/pricing", Subject: "acme price", Impact: 20},
		}}}
		b := Compose(in)
		if len(b.Actions) != 1 || b.Actions[0].Path != c.want {
			t.Fatalf("%s: actions = %+v, want path %q", c.kind, b.Actions, c.want)
		}
	}
}

func TestComposeWinsAndWatch(t *testing.T) {
	in := baseInputs()
	in.Search = &SearchData{
		Now: Totals{Clicks: 50}, Before: Totals{Clicks: 100},
		Gains: []QueryGain{{Query: "चाय मसाला", Clicks: 30, PrevClicks: 10}, {Query: "same", Clicks: 5, PrevClicks: 5}},
	}
	in.Site = &SiteData{KeyEvents: ptr(20.0), PrevKeyEvents: ptr(10.0)}
	in.Rankings = &RankData{
		Tracked:  3,
		Up:       []RankMove{{Keyword: "crm", From: ptr(12), To: ptr(4)}},
		Down:     []RankMove{{Keyword: "erp", From: ptr(3), To: nil}},
		AIMissed: []AIOverviewMiss{{Keyword: "what is crm", Domains: []string{"hubspot.com", "zoho.com"}}},
	}
	in.Audit = &AuditData{Pages: 40, Critical: 2, Issues: []AuditIssue{{Title: "Missing title", Severity: "critical", Pages: 2}}}
	b := Compose(in)
	wins := titles(b.Wins)
	if len(wins) != 3 || wins[0] != "Key events are up 100%" || wins[1] != "20 more clicks from the search “चाय मसाला”" || wins[2] != "Up to #4 on Google for “crm”" {
		t.Fatalf("wins = %q", wins)
	}
	watch := titles(b.Watch)
	if len(watch) != 3 || watch[0] != "Clicks from Google fell 50%" || !strings.Contains(b.Watch[1].Detail, "hubspot.com, zoho.com") || watch[2] != "Down to outside the checked results on Google for “erp”" {
		t.Fatalf("watch = %q", watch)
	}
	labels := []string{}
	for _, n := range b.Numbers {
		labels = append(labels, n.Label)
	}
	if strings.Join(labels, "|") != "Clicks from Google|Times shown on Google|Key events (leads, sign-ups, sales)|Keywords tracked" {
		t.Fatalf("numbers = %q", labels)
	}
}

func TestComposeHidesZeroKeyEvents(t *testing.T) {
	in := baseInputs()
	in.Site = &SiteData{Sessions: ptr(10.0), PrevSessions: ptr(8.0), KeyEvents: ptr(0.0), PrevKeyEvents: ptr(0.0)}
	b := Compose(in)
	if len(b.Numbers) != 1 || b.Numbers[0].Label != "Visits" {
		t.Fatalf("numbers = %+v", b.Numbers)
	}
	if b.Headline != "Visits are up 25% on the 28 days before (10, was 8)." {
		t.Fatalf("headline = %q", b.Headline)
	}
}

func TestComposeTruncatesLongUnicodeQuery(t *testing.T) {
	in := baseInputs()
	long := strings.Repeat("ü", 200)
	in.Search = &SearchData{Actions: []SearchAction{{Kind: "cannibalization", Subject: long, Impact: 5}}}
	b := Compose(in)
	if len(b.Actions) != 1 || !utf8.ValidString(b.Actions[0].Title) || utf8.RuneCountInString(b.Actions[0].Title) > 110 {
		t.Fatalf("actions = %+v", b.Actions)
	}
}

func TestWindowFor(t *testing.T) {
	w := windowFor(time.Date(2026, 12, 7, 23, 0, 0, 0, time.UTC))
	if w != (Window{Start: "2026-11-07", End: "2026-12-04", PrevStart: "2026-10-10", PrevEnd: "2026-11-06"}) {
		t.Fatalf("window = %+v", w)
	}
}

func TestMoved(t *testing.T) {
	for _, tc := range []struct {
		name     string
		from, to *int
		checked  bool
		want     int
	}{
		{"climbed three", ptr(10), ptr(7), true, 1},
		{"climbed two is noise", ptr(10), ptr(8), true, 0},
		{"fell three", ptr(4), ptr(7), true, -1},
		{"entered the results", nil, ptr(9), true, 1},
		{"first check is not news", nil, ptr(9), false, 0},
		{"dropped out", ptr(9), nil, true, -1},
		{"never ranked", nil, nil, true, 0},
	} {
		if got := moved(tc.from, tc.to, tc.checked); got != tc.want {
			t.Errorf("%s: moved = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestNormalizeRecipients(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []string
		want string
		err  bool
	}{
		{"empty", nil, "", false},
		{"trims, lowercases, dedupes", []string{" Ana@Example.test ", "ana@example.test", "b@example.test"}, "ana@example.test,b@example.test", false},
		{"display names rejected", []string{"Ana <ana@example.test>"}, "", true},
		{"no dot in domain", []string{"ana@localhost"}, "", true},
		{"too many", []string{"a@x.io", "b@x.io", "c@x.io", "d@x.io", "e@x.io", "f@x.io"}, "", true},
		{"too long", []string{strings.Repeat("a", 250) + "@x.io"}, "", true},
	} {
		got, err := normalizeRecipients(tc.in)
		if (err != nil) != tc.err || strings.Join(got, ",") != tc.want {
			t.Errorf("%s: got %q, %v", tc.name, got, err)
		}
	}
}

func TestDueAtAndNextSend(t *testing.T) {
	// Wednesday 9 Dec 2026.
	now := time.Date(2026, 12, 9, 7, 0, 0, 0, time.UTC)
	if got := dueAt(now, 1); !got.Equal(time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("monday due = %v", got)
	}
	if got := dueAt(now, 0); !got.Equal(time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("sunday due = %v", got)
	}
	if got := nextSend(now, 3); !got.Equal(time.Date(2026, 12, 9, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("next wednesday = %v", got)
	}
	if got := nextSend(now, 1); !got.Equal(time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC)) {
		t.Fatalf("next monday = %v", got)
	}
}

func titles(items []Item) []string {
	out := []string{}
	for _, i := range items {
		out = append(out, i.Title)
	}
	return out
}

func TestComposeAIVisibility(t *testing.T) {
	gap := []AIGap{{Site: "travelguide.example", Answers: 4}}
	tests := []struct {
		name      string
		ai        *AIData
		wantWin   string
		wantWatch []string
	}{
		{"not tracked says nothing", nil, "", nil},
		{"first check: only the gap", &AIData{Answered: 20, Named: 5, Gaps: gap}, "",
			[]string{"AI cites travelguide.example, not you, in 4 answers"}},
		{"a move under five points is not news", &AIData{Answered: 40, Named: 15, Before: &AICount{Answered: 40, Named: 14}}, "", nil},
		{"share up is a win", &AIData{Answered: 20, Named: 10, Before: &AICount{Answered: 20, Named: 6}},
			"AI names you in 50% of answers, up from 30%", nil},
		{"share down is watched before the gap", &AIData{Answered: 20, Named: 2, Before: &AICount{Answered: 10, Named: 5}, Gaps: []AIGap{{Site: "x.example", Answers: 1}}}, "",
			[]string{"AI names you in 10% of answers, down from 50%", "AI cites x.example, not you, in 1 answer"}},
		{"too few answers is noise", &AIData{Answered: 4, Named: 4, Before: &AICount{Answered: 20, Named: 0}}, "", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := baseInputs()
			in.AI = tt.ai
			b := Compose(in)
			var win string
			for _, w := range b.Wins {
				if w.Kind == KindAINamedUp {
					win = w.Title
				}
			}
			if win != tt.wantWin {
				t.Errorf("win = %q, want %q", win, tt.wantWin)
			}
			watch := titles(b.Watch)
			if strings.Join(watch, "|") != strings.Join(tt.wantWatch, "|") {
				t.Errorf("watch = %q, want %q", watch, tt.wantWatch)
			}
			for _, item := range append(b.Wins, b.Watch...) {
				if item.Path != "/p/p1/ai-visibility" {
					t.Errorf("%s path = %q, want the AI visibility screen", item.Kind, item.Path)
				}
			}
			if b.Sources.AIVisibility != (tt.ai != nil) {
				t.Errorf("sources.aiVisibility = %v", b.Sources.AIVisibility)
			}
		})
	}
}

// Seen live 17 Dec 2026: "It got 1 fewer clicks".
func TestALosingPageCountsClicksInWords(t *testing.T) {
	for _, tc := range []struct {
		impact float64
		want   string
	}{
		{1, "It got 1 fewer click than"},
		{0.6, "It got 1 fewer click than"},
		{5, "It got 5 fewer clicks than"},
	} {
		item, ok := searchAction(SearchAction{Kind: "losing_page", Page: "https://acme.com/pricing", Impact: tc.impact}, paths{project: "p1"})
		if !ok || !strings.HasPrefix(item.Detail, tc.want) {
			t.Fatalf("impact %v: %q", tc.impact, item.Detail)
		}
	}
}

// A page that lost clicks because its Google position fell says so, with
// both positions, so the owner knows why before opening it.
func TestALosingPageSaysItsPositionFell(t *testing.T) {
	item, ok := searchAction(SearchAction{Kind: "losing_page", Page: "https://acme.com/", Impact: 5, Position: 9.6, PrevPosition: 2}, paths{project: "p1"})
	if !ok || !strings.HasPrefix(item.Detail, "Its average Google position fell from 2.0 to 9.6, so it got 5 fewer clicks") {
		t.Fatalf("detail = %q", item.Detail)
	}
	// Under one position of change is not a fall: the plain words.
	item, _ = searchAction(SearchAction{Kind: "losing_page", Page: "https://acme.com/", Impact: 5, Position: 2.5, PrevPosition: 2}, paths{project: "p1"})
	if !strings.HasPrefix(item.Detail, "It got 5 fewer clicks") {
		t.Fatalf("detail = %q", item.Detail)
	}
}

// An action worth under two clicks a month is noise, not a week's work.
func TestTinyActionsAreLeftOut(t *testing.T) {
	in := Inputs{ProjectID: "p1", Search: &SearchData{Actions: []SearchAction{
		{Kind: "losing_page", Page: "https://acme.com/pricing", Impact: 1},
		{Kind: "losing_page", Page: "https://acme.com/", Impact: 5},
	}}}
	b := Compose(in)
	if len(b.Actions) != 1 || b.Actions[0].Title != "Win back clicks on your home page" {
		t.Fatalf("actions = %+v", b.Actions)
	}
}
