package audit

import (
	"net/http"
	"strings"
	"testing"
)

// oaiBlockedSite blocks OpenAI's search crawler and nothing else.
const oaiBlockedSite = "User-agent: OAI-SearchBot\nDisallow: /\n"

func TestJavaScriptShellCapsAEOOnly(t *testing.T) {
	shell := `<html><head><title>App</title></head><body><div id="root"></div><script src="/app.js"></script></body></html>`
	checker, _ := checkerFor(t, map[string]func(http.ResponseWriter){
		"/":           htmlPage(shell),
		"/robots.txt": plainText("User-agent: *\nAllow: /\n"),
	})
	_, seo, aeo := checkBoth(t, checker, "http://shop.test/")
	if got := statuses(aeo)["no-javascript"]; got != CheckFail {
		t.Fatalf("no-javascript = %q, want fail on an app shell", got)
	}
	if aeo.Score > 39 {
		t.Fatalf("AEO score = %d, want at most 39 for a JavaScript shell", aeo.Score)
	}
	for _, cap := range seo.Caps {
		if strings.Contains(cap, "JavaScript") {
			t.Fatalf("SEO cap %q mentions JavaScript; the rule belongs to AEO", cap)
		}
	}
}

func TestAnswerCapsulesAreTheParagraphAfterAQuestionHeading(t *testing.T) {
	answer := strings.Repeat("Demo Bakery bakes eggless cakes in Pune for same-day delivery at Rs 499. ", 4) // 4 sentences, ~ 48 words
	short := "Demo Bakery bakes cakes."
	long := strings.Repeat("Word ", 90)
	cases := map[string]struct {
		html string
		want int
	}{
		"one answer under a question":  {"<h2>How much does a cake cost?</h2><p>" + answer + "</p>", 1},
		"two questions":                {"<h2>How much?</h2><p>" + answer + "</p><h3>Do you deliver?</h3><p>" + answer + "</p>", 2},
		"question in h3":               {"<h3>Is it eggless?</h3><p>" + answer + "</p>", 1},
		"heading is a statement":       {"<h2>Our cakes</h2><p>" + answer + "</p>", 0},
		"paragraph too short":          {"<h2>How much?</h2><p>" + short + "</p>", 0},
		"paragraph too long":           {"<h2>How much?</h2><p>" + long + "</p>", 0},
		"second paragraph not counted": {"<h2>How much?</h2><p>Hi there.</p><p>" + answer + "</p>", 0},
		"question in h1 ignored":       {"<h1>How much?</h1><p>" + answer + "</p>", 0},
		"starts with a question":       {"<h2>How much?</h2><p>How much does it cost? " + strings.Repeat("Rs 499 ", 20) + "</p>", 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ai := AnalyzeHTML("<html><body>"+tc.html+"</body></html>", "http://shop.test/", 200, 0, "").AI
			if ai.AnswerCapsules != tc.want {
				t.Fatalf("answer capsules = %d, want %d", ai.AnswerCapsules, tc.want)
			}
		})
	}
}

func TestQuotesCountBlockquoteAndQ(t *testing.T) {
	cases := map[string]struct {
		html string
		want int
	}{
		"blockquote": {`<blockquote>We bake daily.</blockquote>`, 1},
		"inline q":   {`<p>Our baker said <q>we bake daily</q>.</p>`, 1},
		"none":       {`<p>We bake daily.</p>`, 0},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ai := AnalyzeHTML("<html><body><main>"+tc.html+"</main></body></html>", "http://shop.test/", 200, 0, "").AI
			if ai.Quotes != tc.want {
				t.Fatalf("quotes = %d, want %d", ai.Quotes, tc.want)
			}
		})
	}
}

func TestAnalyzerRecordsBusinessFieldsAndName(t *testing.T) {
	page := `<html><head><script type="application/ld+json">{"@type":"Organization","name":"Demo Bakery","url":"http://shop.test/","sameAs":["https://a.test","https://b.test"]}</script></head><body><p>x</p></body></html>`
	analysis := AnalyzeHTML(page, "http://shop.test/", 200, 10, "")
	if got := strings.Join(analysis.AI.BusinessFields, ","); got != "name,url" {
		t.Fatalf("business fields = %q, want name,url", got)
	}
	if analysis.AI.SameAs != 2 {
		t.Fatalf("sameAs = %d, want 2", analysis.AI.SameAs)
	}
	if analysis.AI.BusinessName != "Demo Bakery" {
		t.Fatalf("business name = %q, want Demo Bakery", analysis.AI.BusinessName)
	}
}

func TestAEOEngineScoresOnlyItsOwnCategories(t *testing.T) {
	checker, _ := checkerFor(t, standardSite(goodPage))
	_, _, aeo := checkBoth(t, checker, "http://shop.test/")
	ids := map[string]bool{}
	for _, category := range aeo.Categories {
		ids[category.ID] = true
	}
	for _, id := range []string{aeoAccess, aeoEvidence} {
		if !ids[id] {
			t.Errorf("AEO categories = %v, missing %s", ids, id)
		}
	}
	for _, check := range aeo.Checks {
		if !ids[check.Category] {
			t.Errorf("AEO check %s in unknown category %q", check.ID, check.Category)
		}
	}
	if aeo.Kind != KindAEO {
		t.Fatalf("kind = %q", aeo.Kind)
	}
}
