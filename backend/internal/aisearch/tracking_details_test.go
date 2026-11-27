package aisearch

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
)

// Everything below arrives in the one paid ChatGPT scraper answer. Dropping
// it meant paying for data the customer never saw.
func TestTrackingKeepsEverythingTheChatGPTAnswerCarries(t *testing.T) {
	raw := `{"markdown":"Try **Pizzeria Łódź**.",
		"fan_out_queries":["szkolenie pizza neapolitańska","kurs pizzaiolo cena"],
		"search_results":[
			{"url":"https://www.pizza-school.pl/kursy","domain":"www.pizza-school.pl","title":"Kursy"},
			{"url":"javascript:alert(1)","domain":"x","title":"bad"},
			{"url":"https://www.pizza-school.pl/kursy","domain":"www.pizza-school.pl","title":"Kursy again"},
			{"url":"https://caliwmace.pl/o-nas","domain":"caliwmace.pl","title":"O nas"}],
		"brand_entities":[{"title":"Pizzeria Łódź","category":"local_business","urls":[{"url":"https://pizzeria-lodz.example/","domain":"pizzeria-lodz.example"}]}],
		"items":[
			{"type":"chat_gpt_text","markdown":"x","brand_entities":[{"title":"Pizzeria Łódź","category":"local_business"}]},
			{"type":"chat_gpt_ad","title":"Moretti LAB courses","url":"https://moretti.example/ad","domain":"moretti.example","advertiser":{"name":"Moretti LAB","url":"https://moretti.example"}},
			{"type":"chat_gpt_local_businesses","items":[
				{"title":"Pizzeria Łódź","url":"https://pizzeria-lodz.example/","domain":"pizzeria-lodz.example","rating":{"value":4.8,"votes_count":230},"reviews_count":230,"address":"ul. Piotrkowska 1"},
				{"title":"No Site Pizza","rating":4.1}]},
			{"type":"chat_gpt_products","items":[
				{"title":"Kurs pizzaiolo 3 dni","price":1490.5,"currency":"PLN","url":"https://pizza-school.pl/kurs","domain":"pizza-school.pl","merchants":[{"name":"Pizza School"}]}]}]}`
	got, err := parseTrackingAnswer([]byte(raw), "chat_gpt")
	if err != nil {
		t.Fatal(err)
	}
	d := got.Details
	if strings.Join(d.SearchQueries, "|") != "szkolenie pizza neapolitańska|kurs pizzaiolo cena" {
		t.Errorf("search queries = %q", d.SearchQueries)
	}
	if len(d.SearchResults) != 2 || d.SearchResults[0].URL != "https://www.pizza-school.pl/kursy" || d.SearchResults[1].Domain != "caliwmace.pl" {
		t.Errorf("search results = %+v, want two safe, distinct pages in order", d.SearchResults)
	}
	if len(d.Ads) != 1 || d.Ads[0].Advertiser != "Moretti LAB" || d.Ads[0].Domain != "moretti.example" {
		t.Errorf("ads = %+v", d.Ads)
	}
	if len(d.Businesses) != 2 || d.Businesses[0].Name != "Pizzeria Łódź" || d.Businesses[0].Rating == nil || *d.Businesses[0].Rating != 4.8 || d.Businesses[0].Reviews == nil || *d.Businesses[0].Reviews != 230 {
		t.Errorf("businesses = %+v, want the rating and review count kept", d.Businesses)
	}
	if d.Businesses[1].URL != "" || d.Businesses[1].Rating == nil || *d.Businesses[1].Rating != 4.1 {
		t.Errorf("a business without a site or with a bare rating = %+v", d.Businesses[1])
	}
	if len(d.Products) != 1 || d.Products[0].Price == nil || *d.Products[0].Price != 1490.5 || d.Products[0].Currency != "PLN" || d.Products[0].Merchant != "Pizza School" {
		t.Errorf("products = %+v", d.Products)
	}
	if len(got.Recommended) != 1 || got.Recommended[0].URL != "https://pizzeria-lodz.example/" {
		t.Errorf("recommended = %+v, want the brand's own site from the answer", got.Recommended)
	}
}

func TestTrackingKeepsGooglesTopResultsWithTheAIOverview(t *testing.T) {
	raw := `{"items":[
		{"type":"ai_overview","markdown":"Acme leads."},
		{"type":"organic","rank_group":1,"url":"https://rival.example/a","domain":"rival.example","title":"Rival"},
		{"type":"related_searches","items":["acme pricing"]},
		{"type":"organic","rank_group":2,"url":"https://www.acme.example/b","domain":"www.acme.example","title":"Acme"}]}`
	got, err := parseTrackingAnswer([]byte(raw), "google_ai_overview")
	if err != nil {
		t.Fatal(err)
	}
	g := got.Details.GoogleResults
	if len(g) != 2 || g[0].Rank != 1 || g[1].Rank != 2 || g[1].Domain != "acme.example" {
		t.Fatalf("google results = %+v, want both organic results with their rank", g)
	}
	// Other engines have no organic results to keep.
	got, _ = parseTrackingAnswer([]byte(`{"markdown":"x","items":[{"type":"organic","rank_group":1,"url":"https://a.example"}]}`), "gemini")
	if len(got.Details.GoogleResults) != 0 {
		t.Fatalf("gemini google results = %+v", got.Details.GoogleResults)
	}
}

func TestTrackingDetailsAreBounded(t *testing.T) {
	var results, queries []string
	for i := range 200 {
		results = append(results, fmt.Sprintf(`{"url":"https://s%d.example/","title":%q}`, i, strings.Repeat("t", 5000)))
		queries = append(queries, fmt.Sprintf("%q", fmt.Sprint(i)+strings.Repeat("q", 900)))
	}
	raw := `{"markdown":"x","search_results":[` + strings.Join(results, ",") + `],"fan_out_queries":[` + strings.Join(queries, ",") + `]}`
	got, err := parseTrackingAnswer([]byte(raw), "chat_gpt")
	if err != nil {
		t.Fatal(err)
	}
	d := got.Details
	if len(d.SearchResults) != maxDetailPages || len(d.SearchQueries) != maxDetailQueries {
		t.Fatalf("kept %d pages and %d queries, want the caps", len(d.SearchResults), len(d.SearchQueries))
	}
	if len(d.SearchResults[0].Title) > maxTitleLength || len(d.SearchQueries[0]) > maxDetailQueryLength {
		t.Fatal("long strings were not cut")
	}
	encoded, _ := json.Marshal(d)
	if len(encoded) > 64_000 {
		t.Fatalf("details are %d bytes", len(encoded))
	}
}

func TestTrackingDetailsOfAnEmptyAnswerAreEmptyLists(t *testing.T) {
	got, err := parseTrackingAnswer([]byte(`{"markdown":"x"}`), "gemini")
	if err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(got.Details)
	if string(encoded) != `{"searchQueries":[],"searchResults":[],"ads":[],"businesses":[],"products":[],"googleResults":[]}` {
		t.Fatalf("empty details = %s", encoded)
	}
}

func TestResponseDetailsKeepTheModelsSearches(t *testing.T) {
	var r llmResponse
	if err := json.Unmarshal([]byte(`{"fan_out_queries":["best crm"],"search_results":[{"url":"https://a.example/x","title":"A"},{"url":"ftp://bad"}]}`), &r); err != nil {
		t.Fatal(err)
	}
	d := responseDetails(r)
	if len(d.SearchQueries) != 1 || len(d.SearchResults) != 1 || d.SearchResults[0].Domain != "a.example" {
		t.Fatalf("details = %+v", d)
	}
}

func TestTrackingAcceptsAIModeOnlyInItsLanguages(t *testing.T) {
	for _, tc := range []struct {
		lang string
		ok   bool
		sent string
	}{
		{"en", true, "en"},
		{"pl", true, "pl"},
		{"pt", true, "pt-BR"},
		{"nb", true, "no"},
		{"pt-PT", false, ""},
		{"sw", false, ""},
	} {
		c := validTracking()
		c.Engines = []string{"google_ai_mode"}
		c.LanguageCode = tc.lang
		if err := c.validate(); (err == nil) != tc.ok {
			t.Errorf("%s: validate err = %v, want ok=%v", tc.lang, err, tc.ok)
		}
		if got := aiModeLanguage(tc.lang); got != tc.sent {
			t.Errorf("%s: sent as %q, want %q", tc.lang, got, tc.sent)
		}
	}
	if got := trackingEndpoint("google_ai_mode"); got != "/v3/serp/google/ai_mode" {
		t.Fatalf("endpoint = %q", got)
	}
}

func TestTrackingReadsAnAIModeAnswer(t *testing.T) {
	raw := `{"items":[{"type":"ai_overview","markdown":"Try **Acme**.","references":[{"url":"https://acme.example/a","domain":"acme.example","title":"Acme","source":"Acme"}],
		"items":[{"type":"ai_overview_element","references":[{"url":"https://rival.example/b","domain":"rival.example","title":"Rival"}]}]}]}`
	got, err := parseTrackingAnswer([]byte(raw), "google_ai_mode")
	if err != nil {
		t.Fatal(err)
	}
	if got.Text != "Try **Acme**." || len(got.Citations) != 2 {
		t.Fatalf("AI Mode answer = %q citations %+v", got.Text, got.Citations)
	}
	c := validTracking()
	c.Engines = []string{"google_ai_mode"}
	if c.estimate().Credits != billing.CreditsForUSD(queuedAnswerUSD) {
		t.Fatal("AI Mode is not estimated at the queued answer price")
	}
}
