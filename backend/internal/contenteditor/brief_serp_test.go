package contenteditor

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
)

// serpWithExtras is a SERP as DataForSEO documents it: an AI Overview whose
// references sit on the element and on an expanded component, a featured
// snippet table, related searches, and People also ask with expanded answers.
func serpWithExtras(t *testing.T) []byte {
	t.Helper()
	items := []any{
		map[string]any{"type": "ai_overview", "markdown": "", "items": []any{
			map[string]any{"type": "ai_overview_element", "markdown": "Crawl budget is how many pages Googlebot crawls. See [Google docs](https://developers.google.com/crawl). Server speed and duplicate pages change crawl budget; server speed matters most.",
				"references": []any{
					map[string]any{"type": "ai_overview_reference", "url": "https://www.site1.test/page/#:~:text=crawl", "domain": "site1.test", "title": "Crawl guide", "text": "Googlebot crawls fewer pages on slow servers."},
					map[string]any{"type": "ai_overview_reference", "url": "https://own.example/blog", "domain": "own.example", "source": "Own blog", "text": "Our take."},
				}},
			map[string]any{"type": "ai_overview_expanded_element", "components": []any{
				map[string]any{"type": "ai_overview_expanded_component", "markdown": "Duplicate pages waste crawl budget.", "references": []any{
					map[string]any{"url": "https://site1.test/page", "title": "Duplicate of the first reference"},
					map[string]any{"url": "javascript:alert(1)", "title": "Not a web page"},
					map[string]any{"url": "https://www.google.com/goto?url=CAESbA", "domain": "google.com", "title": "Unresolved redirect"},
				}},
			}},
		}},
		map[string]any{"type": "featured_snippet", "url": "https://site2.test/page", "featured_title": "Crawl budget factors", "description": "", "table": map[string]any{"table_header": []any{"Factor", "Effect"}, "table_content": []any{[]any{"Speed", "High"}}}},
		map[string]any{"type": "related_searches", "items": []any{"crawl budget  tool", "crawl budget tool", "", "what is crawl rate"}},
		map[string]any{"type": "people_also_ask", "items": []any{
			map[string]any{"type": "people_also_ask_element", "title": "What is crawl budget?", "expanded_element": []any{
				map[string]any{"type": "people_also_ask_expanded_element", "title": "Crawl Budget - Example Docs", "url": "https://docs.example/crawl"},
			}},
		}},
	}
	for i := range 10 {
		items = append(items, map[string]any{"type": "organic", "url": fmt.Sprintf("https://site%d.test/page", i), "title": fmt.Sprintf("Google title %d", i)})
	}
	serp, err := json.Marshal(map[string]any{"status_code": 20000, "tasks": []any{map[string]any{"status_code": 20000, "result": []any{map[string]any{
		"item_types": []any{"ai_overview", "featured_snippet", "organic", "people_also_ask", "related_searches", "video", "made_up_type"},
		"items":      items,
	}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return serp
}

func TestDataForSEOBriefProviderReadsAIOverviewSnippetAndRelatedSearches(t *testing.T) {
	client := &fakeBudgetClient{serp: serpWithExtras(t), pages: map[string][]byte{}}
	for i := range briefParses {
		client.pages[fmt.Sprintf("https://site%d.test/page", i)] = parsedPage("Crawl budget basics", "Crawl budget matters for large sites.")
	}
	brief, err := (DataForSEOBriefProvider{Client: client}).Fetch(context.Background(), "org", BriefInput{Keyword: "crawl budget", LocationCode: 2840, LanguageCode: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if client.requestCount != 2+briefParses || client.ceiling != billing.ContentBriefMaxUSD() {
		t.Fatalf("requests = %d, ceiling = %v: the extras must come from the one paid SERP", client.requestCount, client.ceiling)
	}
	if !brief.SERPRead {
		t.Fatal("SERPRead = false, want true for a brief that read the SERP extras")
	}
	o := brief.AIOverview
	if o == nil {
		t.Fatal("AI Overview missing")
	}
	if strings.Contains(o.Text, "http") || !strings.Contains(o.Text, "See Google docs.") || !strings.Contains(o.Text, "Duplicate pages waste crawl budget.") {
		t.Fatalf("overview text = %q, want element and component text with link targets dropped", o.Text)
	}
	if len(o.References) != 2 || o.References[0].Domain != "site1.test" || o.References[0].Text == "" || o.References[1].Title != "Own blog" {
		t.Fatalf("references = %+v, want 2 web references deduped, source used as title", o.References)
	}
	if !slices.Contains(o.Terms, "server speed") || slices.Contains(o.Terms, "crawl budget") || slices.Contains(o.Terms, "crawl") {
		t.Fatalf("terms = %v, want the overview's own phrases without the topic's words", o.Terms)
	}
	if !brief.Competitors[1].CitedByAI || brief.Competitors[0].CitedByAI || brief.Competitors[2].CitedByAI {
		t.Fatalf("cited flags = %v %v %v, want only site1 (www, slash and #:~:text ignored)", brief.Competitors[0].CitedByAI, brief.Competitors[1].CitedByAI, brief.Competitors[2].CitedByAI)
	}
	if s := brief.FeaturedSnippet; s == nil || s.Format != "table" || s.Domain != "site2.test" || s.Title != "Crawl budget factors" {
		t.Fatalf("featured snippet = %+v, want site2's table", brief.FeaturedSnippet)
	}
	if !slices.Equal(brief.RelatedSearches, []string{"crawl budget tool", "what is crawl rate"}) {
		t.Fatalf("related searches = %q", brief.RelatedSearches)
	}
	if !slices.Equal(brief.SERPFeatures, []string{"ai_overview", "featured_snippet", "people_also_ask", "video"}) {
		t.Fatalf("SERP features = %v, want only known types", brief.SERPFeatures)
	}
	if !slices.Equal(brief.Questions, []string{"What is crawl budget?"}) {
		t.Fatalf("questions = %q, want the PAA question only, never its source page's title", brief.Questions)
	}
	if brief.Competitors[0].Title != "Google title 0" {
		t.Fatalf("competitor title = %q, want the title Google shows", brief.Competitors[0].Title)
	}
	if err := validateBriefResult(brief); err != nil {
		t.Fatalf("a real brief must pass the cache validation: %v", err)
	}
}

func TestDataForSEOBriefProviderWithoutAIOverview(t *testing.T) {
	client := &fakeBudgetClient{serp: serpWithOrganic(10), pages: map[string][]byte{}}
	for i := range briefParses {
		client.pages[fmt.Sprintf("https://site%d.test/page", i)] = parsedPage("Heading", "Readable text.")
	}
	brief, err := (DataForSEOBriefProvider{Client: client}).Fetch(context.Background(), "org", BriefInput{Keyword: "seo", LocationCode: 2840, LanguageCode: "en"})
	if err != nil {
		t.Fatal(err)
	}
	if !brief.SERPRead || brief.AIOverview != nil || brief.FeaturedSnippet != nil || len(brief.RelatedSearches) != 0 {
		t.Fatalf("brief = %+v, want SERPRead with no overview, snippet or related searches", brief)
	}
}

func TestReadSERPExtrasEdgeCases(t *testing.T) {
	asyncOnly := json.RawMessage(`{"items":[{"type":"ai_overview","asynchronous_ai_overview":true,"items":null}]}`)
	if extras := readSERPExtras(asyncOnly, "seo"); extras.overview != nil {
		t.Fatalf("an overview with no text = %+v, want nil", extras.overview)
	}
	if extras := readSERPExtras(json.RawMessage(`{"items":"nope"}`), "seo"); extras.overview != nil || extras.related != nil {
		t.Fatal("a malformed SERP must give no extras, not an error")
	}
	long := strings.Repeat("दक्षिण भारत ", 2_000) // Unicode, over the cap.
	body, _ := json.Marshal(map[string]any{"items": []any{
		map[string]any{"type": "ai_overview", "markdown": long, "references": []any{map[string]any{"url": "https://a.test/", "text": strings.Repeat("é", 900)}}},
		map[string]any{"type": "featured_snippet", "url": "https://b.test/x", "description": "Step one\nStep two\n\nStep three"},
	}})
	extras := readSERPExtras(body, "seo")
	if extras.overview == nil || len([]rune(extras.overview.Text)) != briefMaxOverviewRunes || len([]rune(extras.overview.References[0].Text)) != briefMaxReferenceRunes {
		t.Fatalf("overview not capped by runes: %d", len([]rune(extras.overview.Text)))
	}
	if extras.snippet == nil || extras.snippet.Format != "list" {
		t.Fatalf("snippet = %+v, want a list from three lines", extras.snippet)
	}
	var many []any
	for i := range 40 {
		many = append(many, fmt.Sprintf("search %d", i))
	}
	body, _ = json.Marshal(map[string]any{"items": []any{map[string]any{"type": "related_searches", "items": many}}})
	if got := readSERPExtras(body, "seo").related; len(got) != briefMaxRelated {
		t.Fatalf("related = %d, want capped at %d", len(got), briefMaxRelated)
	}
}

func TestBriefServiceMarksOwnSiteCitedPerWorkspaceWithoutChangingTheCache(t *testing.T) {
	shared := &BriefAIOverview{Text: "Crawl budget.", References: []BriefReference{{URL: "https://blog.own.example/post", Domain: "blog.own.example"}}}
	cache := &briefCacheFake{brief: ContentBrief{FetchedAt: time.Now(), SERPRead: true, AIOverview: shared}}
	service := BriefService{Cache: cache, Provider: &briefProviderFake{}}
	mine, err := service.Get(context.Background(), "org-a", BriefInput{Keyword: "crawl budget", LocationCode: 2840, LanguageCode: "en", OwnDomain: "own.example"}, false)
	if err != nil {
		t.Fatal(err)
	}
	theirs, err := service.Get(context.Background(), "org-b", BriefInput{Keyword: "crawl budget", LocationCode: 2840, LanguageCode: "en", OwnDomain: "other.example"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !mine.AIOverview.CitesYou || theirs.AIOverview.CitesYou || shared.CitesYou {
		t.Fatalf("citesYou: mine %v, theirs %v, cached %v; want only the cited workspace", mine.AIOverview.CitesYou, theirs.AIOverview.CitesYou, shared.CitesYou)
	}
}

func TestValidateBriefResultRejectsOversizedSERPExtras(t *testing.T) {
	for name, brief := range map[string]ContentBrief{
		"empty overview":     {AIOverview: &BriefAIOverview{}},
		"bad reference":      {AIOverview: &BriefAIOverview{Text: "x", References: []BriefReference{{URL: "ftp://x.test"}}}},
		"too many terms":     {AIOverview: &BriefAIOverview{Text: "x", Terms: make([]string, briefMaxOverviewTerms+1)}},
		"bad snippet format": {FeaturedSnippet: &BriefSnippet{URL: "https://x.test", Format: "carousel"}},
		"blank related":      {RelatedSearches: []string{" "}},
		"unknown feature":    {SERPFeatures: []string{"made_up_type"}},
	} {
		if validateBriefResult(brief) == nil {
			t.Errorf("%s: accepted, want rejected", name)
		}
	}
}

func TestContentBriefCeilingIncludesAIOverview(t *testing.T) {
	if extra := dataforseo.SerpAIOverviewCostUSD(billing.ContentBriefSERPDepth, false) - dataforseo.SerpCostUSD(billing.ContentBriefSERPDepth, false); extra < 0.002-1e-9 {
		t.Fatalf("AI Overview adds $%v, want DataForSEO's $0.002", extra)
	}
	// The quote shown before the click is the hold: overview SERP + every
	// parse attempt + the keyword lookup, nothing left out.
	keywords := dataforseo.EstimateUSD("/v3/dataforseo_labs/google/keyword_suggestions/live", []byte(fmt.Sprintf(`[{"limit":%d}]`, billing.ContentBriefKeywordLimit+1)))
	want := dataforseo.SerpAIOverviewCostUSD(billing.ContentBriefSERPDepth, false) + dataforseo.ContentParsingCostUSD(billing.ContentBriefParseAttempts) + keywords
	if got := billing.ContentBriefMaxUSD(); got < want-1e-9 {
		t.Fatalf("brief ceiling = $%v, want at least $%v", got, want)
	}
}
