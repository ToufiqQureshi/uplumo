package analyst

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/toufiqqureshi/uplumo/backend/internal/projectcontext"
)

func TestContextFactsAnswerGrowMysQuestions(t *testing.T) {
	name := "Acme Rooms"
	long := strings.Repeat("दिल्ली होटल ", 60)
	pc := projectcontext.ProjectContext{
		Sections: []projectcontext.ContextSection{
			{Key: "business_overview", Content: "  Boutique hotel\nin Jaipur  "},
			{Key: "current_goal", Content: long},
			{Key: "positioning", Content: "   "},
			{Key: "writing_preferences", Content: "Short sentences."},
		},
		Competitors: []projectcontext.ContextCompetitor{
			{Domain: "acmerooms.example", Name: &name},
			{Domain: "rival.example"},
		},
		KeyPages: []projectcontext.ContextKeyPage{{URL: "https://hotel.example/book", Role: "money"}},
	}
	facts := contextFacts(pc)

	got := map[string]string{}
	for _, f := range facts {
		if f.Source != FactFromContext || !strings.HasPrefix(f.ID, "ctx_") {
			t.Errorf("fact %+v: want source context and a ctx_ id", f)
		}
		if utf8.RuneCountInString(f.Fact) > maxFactRunes {
			t.Errorf("fact %q is longer than %d characters", f.Fact, maxFactRunes)
		}
		got[f.ID] = f.Topic + "|" + f.Fact
	}
	if len(facts) != 4 {
		t.Fatalf("facts = %v, want business, goal, competitors, key pages (no blank positioning, no writing preferences)", got)
	}
	if got["ctx_business_overview"] != "business|Boutique hotel in Jaipur" {
		t.Errorf("business = %q", got["ctx_business_overview"])
	}
	if got["ctx_competitors"] != "competitors|Competitors: Acme Rooms (acmerooms.example), rival.example" {
		t.Errorf("competitors = %q", got["ctx_competitors"])
	}
	if got["ctx_key_pages"] != "pages|Key pages: https://hotel.example/book (money)" {
		t.Errorf("key pages = %q", got["ctx_key_pages"])
	}
	if !strings.HasPrefix(got["ctx_current_goal"], "other|Current goal: ") || !strings.HasSuffix(got["ctx_current_goal"], "…") {
		t.Errorf("goal = %q, want it labelled and cut", got["ctx_current_goal"])
	}

	// What the Context page answers, GrowMy does not ask.
	for _, q := range openQuestions(facts) {
		if q.Topic == TopicBusiness || q.Topic == TopicCompetitors || q.Topic == TopicPages {
			t.Errorf("GrowMy still asks %q", q.Question)
		}
	}
	if prompt := memoryPrompt(facts); !strings.Contains(prompt, "[business, from the Context page] Boutique hotel in Jaipur") {
		t.Errorf("prompt does not say where the fact came from:\n%s", prompt)
	}

	if len(contextFacts(projectcontext.ProjectContext{})) != 0 {
		t.Error("an empty Context page should add no facts")
	}
}
