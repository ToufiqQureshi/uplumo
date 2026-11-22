package audit

import (
	"slices"
	"strings"
	"testing"
)

// A WordPress page with an SEO plugin passes the setup checks (title,
// description, canonical, sitemap) but has thin text, no answers and little
// identity. It must not score like a page that does the work.
func TestYoastStylePageScoresWellBelowAWellBuiltPage(t *testing.T) {
	good, _ := checkerFor(t, withLinkedPages(standardSite(goodPage)))
	_, goodSEO, goodAEO := checkBoth(t, good, "http://shop.test/")
	yoast, _ := checkerFor(t, withLinkedPages(standardSite(yoastPage)))
	_, yoastSEO, yoastAEO := checkBoth(t, yoast, "http://shop.test/")

	scores := map[string]int{
		"good SEO":  withoutHTTPSFailure(goodSEO, seoCategories, seoSevereCap),
		"good AEO":  withoutHTTPSFailure(goodAEO, aeoCategories, aeoSevereCap),
		"yoast SEO": withoutHTTPSFailure(yoastSEO, seoCategories, seoSevereCap),
		"yoast AEO": withoutHTTPSFailure(yoastAEO, aeoCategories, aeoSevereCap),
	}
	for _, name := range []string{"good SEO", "good AEO"} {
		if scores[name] < 85 {
			t.Errorf("%s = %d, want at least 85", name, scores[name])
		}
	}
	for _, name := range []string{"yoast SEO", "yoast AEO"} {
		if scores[name] > 79 {
			t.Errorf("%s = %d, want at most 79: plugin setup alone is not a good page", name, scores[name])
		}
	}
	if gap := scores["good SEO"] - scores["yoast SEO"]; gap < 15 {
		t.Errorf("SEO gap = %d (%v), want at least 15", gap, scores)
	}
	if gap := scores["good AEO"] - scores["yoast AEO"]; gap < 25 {
		t.Errorf("AEO gap = %d (%v), want at least 25", gap, scores)
	}
	seo, aeo := statuses(yoastSEO), statuses(yoastAEO)
	if seo["word-count"] != CheckFail {
		t.Errorf("yoast SEO word-count = %q, want fail for 51 words", seo["word-count"])
	}
	for _, id := range []string{"title", "image-size", "social-preview", "internal-links"} {
		if seo[id] != CheckWarn {
			t.Errorf("yoast SEO %s = %q, want warn", id, seo[id])
		}
	}
	for _, id := range []string{"direct-answers", "lead-answer", "facts", "author-date", "identity"} {
		if aeo[id] != CheckWarn {
			t.Errorf("yoast AEO %s = %q, want warn", id, aeo[id])
		}
	}
}

func TestPrioritiesAreAFixPlanWhoseGainsAddUp(t *testing.T) {
	categories := []categoryDef{{ID: "a", Weight: 50}, {ID: "b", Weight: 50}}
	checks := []PageCheck{
		{ID: "low-warn", Category: "a", Status: CheckWarn, Severity: sevLow, Weight: 1},
		{ID: "pass", Category: "a", Status: CheckPass, Severity: sevHigh, Weight: 5},
		{ID: "critical", Category: "b", Status: CheckFail, Severity: sevCritical, Weight: 8},
		{ID: "medium-fail", Category: "b", Status: CheckFail, Severity: sevMedium, Weight: 3},
		{ID: "info", Category: "b", Status: CheckInfo, Severity: sevHigh, Weight: 5},
		{ID: "unscored", Category: "b", Status: CheckWarn, Severity: sevLow, Weight: 0},
	}
	_, score, _ := scoreChecks(checks, categories, 49)
	got := priorities(checks, score, categories, 49)

	// Replaying the plan step by step reproduces every gain, and the gains
	// add up to the score with every issue fixed.
	fixed := slices.Clone(checks)
	var order []string
	running := score
	for _, step := range got {
		order = append(order, step.ID)
		for i := range fixed {
			if fixed[i].ID == step.ID {
				fixed[i].Status = CheckPass
			}
		}
		_, after, _ := scoreChecks(fixed, categories, 49)
		if step.Gain != after-running {
			t.Errorf("%s gain = %d, want %d (%d -> %d)", step.ID, step.Gain, after-running, running, after)
		}
		running = after
	}
	if running != 100 {
		t.Errorf("score after the whole plan = %d, want 100", running)
	}
	// The critical failure lifts the 49 cap, so it comes first. A finding
	// with no weight gains nothing and comes last.
	if want := "critical medium-fail low-warn unscored"; strings.Join(order, " ") != want {
		t.Fatalf("order = %v, want %s", order, want)
	}
	if got[0].Gain <= got[1].Gain || got[len(got)-1].Gain != 0 {
		t.Fatalf("gains = %+v", got)
	}
}

// Under a cap one fix alone moves nothing; the plan must still show what the
// second fix is worth once the first one is done.
func TestPrioritiesShowGainsBehindACap(t *testing.T) {
	categories := []categoryDef{{ID: "a", Weight: 1}}
	checks := []PageCheck{
		{ID: "https", Category: "a", Status: CheckFail, Severity: sevCritical, Weight: 8},
		{ID: "text", Category: "a", Status: CheckFail, Severity: sevCritical, Weight: 8},
		{ID: "title", Category: "a", Status: CheckWarn, Severity: sevHigh, Weight: 5},
		{ID: "ok", Category: "a", Status: CheckPass, Severity: sevHigh, Weight: 40},
	}
	_, score, _ := scoreChecks(checks, categories, 49)
	got := priorities(checks, score, categories, 49)
	if len(got) != 3 || got[0].Gain != 0 || got[1].Gain <= 0 || got[2].Gain <= 0 {
		t.Fatalf("plan = %+v, want the second critical fix to show the cap lift and the title its own gain", got)
	}
}

func TestPrioritiesAreCappedAndHaveNoGainOnAPartialReport(t *testing.T) {
	var checks []PageCheck
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		checks = append(checks, PageCheck{ID: id, Category: "x", Status: CheckWarn, Weight: 3})
	}
	categories := []categoryDef{{ID: "x", Weight: 1}}
	if got := priorities(checks, 35, categories, 49); len(got) != maxPriorities {
		t.Fatalf("%d priorities, want %d", len(got), maxPriorities)
	}
	if got := priorities(nil, 100, categories, 49); len(got) != 0 {
		t.Fatalf("priorities without issues = %+v", got)
	}

	// Robots.txt unreadable: the report has no score, so no fix can claim points.
	snap := PageSnapshot{Reachable: true, URL: "https://example.com/", RobotsStatus: 503}
	snap.Page.URL = snap.URL
	for _, report := range []PageReport{ScoreSEO(snap), ScoreAEO(snap)} {
		if !report.Partial || len(report.Priorities) == 0 {
			t.Fatalf("%s: partial = %v, priorities = %d", report.Kind, report.Partial, len(report.Priorities))
		}
		for _, priority := range report.Priorities {
			if priority.Gain != 0 {
				t.Errorf("%s: %s gain = %d on a partial report", report.Kind, priority.ID, priority.Gain)
			}
		}
	}
}

func TestOnPageChecksScoreWhatTheyFind(t *testing.T) {
	links := func(internal, nofollow int) []PageLink {
		var out []PageLink
		for i := range internal {
			out = append(out, PageLink{TargetURL: "/p" + strings.Repeat("x", i), IsInternal: true, IsNofollow: i < nofollow})
		}
		return append(out, PageLink{TargetURL: "https://other.example/", IsInternal: false})
	}
	broken := func(n int) []PageCheck {
		out := []PageCheck{{ID: "related-coverage"}}
		for range n {
			out = append(out, PageCheck{ID: "broken-link"})
		}
		return out
	}
	cases := map[string]struct {
		got  PageCheck
		want CheckStatus
	}{
		"description missing":   {descriptionCheck(" "), CheckWarn},
		"description short":     {descriptionCheck(strings.Repeat("a", 69)), CheckWarn},
		"description ok":        {descriptionCheck(strings.Repeat("a", 70)), CheckPass},
		"description max":       {descriptionCheck(strings.Repeat("é", 160)), CheckPass},
		"description long":      {descriptionCheck(strings.Repeat("a", 161)), CheckWarn},
		"no h1":                 {h1Check([]string{" "}), CheckWarn},
		"one h1":                {h1Check([]string{"Cakes", ""}), CheckPass},
		"two h1":                {h1Check([]string{"Cakes", "Menu"}), CheckWarn},
		"no internal links":     {internalLinksCheck(links(0, 0)), CheckWarn},
		"nofollow do not count": {internalLinksCheck(links(3, 1)), CheckWarn},
		"enough internal links": {internalLinksCheck(links(3, 0)), CheckPass},
		"no broken links":       {brokenLinksCheck(broken(0)), CheckPass},
		"one broken link":       {brokenLinksCheck(broken(1)), CheckWarn},
		"two broken links":      {brokenLinksCheck(broken(2)), CheckWarn},
		"three broken links":    {brokenLinksCheck(broken(3)), CheckFail},
		"no og tags":            {socialPreviewCheck(CrawledPageResult{}), CheckWarn},
		"og image missing":      {socialPreviewCheck(CrawledPageResult{OgTitle: "a", OgDescription: "b"}), CheckWarn},
		"og complete":           {socialPreviewCheck(CrawledPageResult{OgTitle: "a", OgDescription: "b", OgImage: "/c.png"}), CheckPass},
		"images not measured":   {imageSizeCheck(TechnicalSignals{ImagesWithoutSize: 9}), CheckInfo},
		"few unsized images":    {imageSizeCheck(TechnicalSignals{Measured: true, ImagesWithoutSize: 3}), CheckPass},
		"many unsized images":   {imageSizeCheck(TechnicalSignals{Measured: true, ImagesWithoutSize: 4}), CheckWarn},
		"bare page":             {wordCountCheck(99), CheckFail},
		"thin page":             {wordCountCheck(100), CheckWarn},
		"full page":             {wordCountCheck(300), CheckPass},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if tc.got.Status != tc.want {
				t.Fatalf("%s = %q (%s), want %q", tc.got.ID, tc.got.Status, tc.got.Found, tc.want)
			}
			if tc.got.Status != CheckPass && tc.got.Status != CheckInfo && tc.got.Fix == "" {
				t.Fatalf("%s issue has no fix", tc.got.ID)
			}
		})
	}
	if got := brokenLinksCheck(broken(2)).Found; got != "2 sampled internal links return 404 or 410." {
		t.Errorf("two broken links = %q", got)
	}
}

func TestAnswerAndTrustChecksScoreWhatTheyFind(t *testing.T) {
	byID := func(ai AIPageSignals) map[string]CheckStatus {
		out := map[string]CheckStatus{}
		for _, check := range append(answerChecks(ai), authorDateCheck(ai), identityCheck(ai)) {
			if check.Status != CheckPass && check.Fix == "" {
				t.Errorf("%s issue has no fix", check.ID)
			}
			out[check.ID] = check.Status
		}
		return out
	}
	empty := byID(AIPageSignals{})
	for id, status := range empty {
		if status != CheckWarn {
			t.Errorf("empty page %s = %q, want warn", id, status)
		}
	}
	if len(empty) != 7 {
		t.Fatalf("checks = %v, want 7", empty)
	}
	full := byID(AIPageSignals{QuestionHeadings: 2, AnswerCapsules: 1, LeadWords: 40, Tables: 1, Statistics: 3,
		Author: true, Modified: "2026-01-02", BusinessName: "Demo Bakery", SameAs: 2})
	for id, status := range full {
		if status != CheckPass {
			t.Errorf("full page %s = %q, want pass", id, status)
		}
	}
	cases := map[string]struct {
		ai   AIPageSignals
		id   string
		want CheckStatus
	}{
		"one question":        {AIPageSignals{QuestionHeadings: 1}, "question-headings", CheckWarn},
		"lead too short":      {AIPageSignals{LeadWords: 19}, "lead-answer", CheckWarn},
		"lead at minimum":     {AIPageSignals{LeadWords: 20}, "lead-answer", CheckPass},
		"lead at maximum":     {AIPageSignals{LeadWords: 90}, "lead-answer", CheckPass},
		"lead too long":       {AIPageSignals{LeadWords: 91}, "lead-answer", CheckWarn},
		"author only":         {AIPageSignals{Author: true}, "author-date", CheckWarn},
		"date only":           {AIPageSignals{Published: "2025-05-01"}, "author-date", CheckWarn},
		"business no sameAs":  {AIPageSignals{BusinessName: "Demo"}, "identity", CheckWarn},
		"sameAs without name": {AIPageSignals{SameAs: 3}, "identity", CheckWarn},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if got := byID(tc.ai)[tc.id]; got != tc.want {
				t.Fatalf("%s = %q, want %q", tc.id, got, tc.want)
			}
		})
	}
}

// Blocking one AI search crawler is a high-impact failure: the page cannot be
// quoted by that engine, so the AEO score cannot stay "Good" or better.
func TestBlockedAISearchCrawlerCapsAEO(t *testing.T) {
	routes := withLinkedPages(standardSite(goodPage))
	routes["/robots.txt"] = plainText(oaiBlockedSite)
	checker, _ := checkerFor(t, routes)
	_, seo, aeo := checkBoth(t, checker, "http://shop.test/")
	if got := statuses(aeo)["oai-searchbot"]; got != CheckFail {
		t.Fatalf("oai-searchbot = %q, want fail", got)
	}
	if aeo.Score > capHigh || len(aeo.Caps) == 0 || !strings.Contains(aeo.Caps[0], "ChatGPT search") {
		t.Fatalf("AEO score = %d, caps = %v, want capped at %d naming ChatGPT search", aeo.Score, aeo.Caps, capHigh)
	}
	if aeo.Priorities[0].ID != "oai-searchbot" || aeo.Priorities[0].Gain <= 0 {
		t.Fatalf("first fix = %+v, want the blocked crawler with a gain", aeo.Priorities[0])
	}
	if statuses(seo)["googlebot"] != CheckPass {
		t.Fatalf("SEO googlebot = %q, want pass: the rule names OAI-SearchBot only", statuses(seo)["googlebot"])
	}
}
