package sitereport

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/aisearch"
	"github.com/toufiqqureshi/uplumo/backend/internal/analytics"
	"github.com/toufiqqureshi/uplumo/backend/internal/localvisibility"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

type evidenceRankSource struct {
	result *Rankings
	// Rankings and competitors load in parallel.
	reads atomic.Int32
}

func (s *evidenceRankSource) Rankings(context.Context, string, string, Period, time.Time) (*Rankings, error) {
	s.reads.Add(1)
	return s.result, nil
}

func TestGenerateIncludesDashboardEvidenceInSharedReport(t *testing.T) {
	saver := &fakeSaver{}
	service := newService(&fakeSearch{data: fullSearch(), pages: fullSnapshot().SearchPages}, saver)
	rankings := fullSnapshot().Rankings
	rankings.Rows[0].Volume = new(12345)
	rankings.Rows[0].Competitors = []CompetitorRank{{Rank: 2, Domain: "rival.example", URL: "https://rival.example/ranking-page"}}
	ranks := &evidenceRankSource{result: rankings}
	service.Rankings = ranks

	site := fullSite()
	site.Channels = append(site.Channels, map[string]any{"sessionDefaultChannelGroup": "Paid Search", "sessions": 12.0, "bounceRate": 0.5})
	service.Site = &fakeSite{data: site}
	service.Analytics = func(context.Context, string, Period) (*AnalyticsSnapshot, error) {
		return &AnalyticsSnapshot{
			Visitors: 120, PreviousVisitors: 99,
			LeadActions: []analytics.EventCount{{Name: "call_button_click", Count: 4}},
			AILandings:  []analytics.AILanding{{Source: "ChatGPT", Path: "/comparison", Visitors: 8}},
		}, nil
	}
	service.AI = func(context.Context, string, string, time.Time) (*AIVisibility, error) {
		return testCitations(), nil
	}
	service.Local = func(context.Context, string, string, time.Time) (*LocalVisibility, error) {
		return &LocalVisibility{
			Business: &localvisibility.Business{Title: "Example Hotel", Address: "1 Market Street"},
			CheckAt:  fixedNow, GridAt: fixedNow, ReviewsAt: fixedNow, PreviousReviewsAt: fixedNow.AddDate(0, -1, 0),
			Check: &localvisibility.CheckResult{SearchTerm: "hotel near the station", YourRank: 2,
				Rivals: []localvisibility.Contender{{Place: localvisibility.Place{Title: "Other Hotel", Rank: 1, Rating: new(4.6)}}}},
			Grid:            &localvisibility.GridResult{Size: 3, SearchTerm: "hotel near the station", Points: []localvisibility.GridPoint{{Rank: 2}, {Missing: true}, {}}},
			Reviews:         &localvisibility.ReviewsResult{Total: 35, Rating: new(4.7)},
			PreviousReviews: &localvisibility.ReviewsResult{Total: 31, Rating: new(4.5)},
		}, nil
	}
	input := validInput()
	var widgets []Widget
	for t := range widgetSources {
		o := WidgetOptions{}
		switch t {
		case WidgetText, WidgetHeading:
			o.Text = "Updated the comparison page <script>"
		case WidgetGSCChosenPages, WidgetGA4ChosenPages:
			o.Items = []string{"/pricing"}
		case WidgetGoals:
			o.Goals = []Goal{{Metric: "clicks", Target: 2000}}
		}
		widgets = append(widgets, widget(string(t), t, o))
	}
	input.Layout = Layout{Pages: []LayoutPage{{ID: "all", Title: "Everything", Widgets: widgets}}}
	result, err := service.Generate(t.Context(), "org", "proj", Author{UserID: "u1", Name: "Editor"}, input)
	if err != nil {
		t.Fatal(err)
	}
	// Rankings and competitors read the same stored checks: once each.
	if len(result.Skipped) != 0 || ranks.reads.Load() != 2 ||
		len(saver.saved) != 1 || !slices.Equal(saver.shared, []string{result.ReportID}) {
		t.Fatalf("result = %+v, rank reads = %d, saved = %d, shared = %v", result, ranks.reads.Load(), len(saver.saved), saver.shared)
	}
	html := saver.saved[0].HTML
	for _, want := range []string{
		"What happened", "Updated the comparison page &lt;script&gt;", "Paid Search", "/pricing",
		"call_button_click", "Visits referred by AI assistants", "12,345", "rival.example",
		"ChatGPT", "Where should I stay?", "Cited", "Not mentioned",
		"Your position #2", "Maps rank grid", "Other Hotel", ">4.6<", "4.7 average rating", "31 reviews",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("generated report is missing %q", want)
		}
	}
	for _, banned := range []string{"<script", `href="javascript:`, "%!f", "ZgotmplZ", "credits", "billing usage"} {
		if strings.Contains(html, banned) {
			t.Errorf("generated report contains %q", banned)
		}
	}
	if len(html) > reports.MaxHTMLBytes {
		t.Errorf("generated report is %d bytes", len(html))
	}
}

func testCitations() *AIVisibility {
	run := aisearch.TrackingRun{CreatedAt: fixedNow, Answered: 2, Cited: 1, Configuration: aisearch.TrackingConfig{
		Brand: "Example Hotel", Domain: "example.com", Competitors: []aisearch.TrackedBrand{{Name: "Other Hotel", Domain: "rival.example"}},
	}}
	return citationEvidence(run, []aisearch.TrackingAnswer{
		{Status: "completed", Engine: "chat_gpt", Prompt: "Where should I stay?", Answer: "Compare the hotels near the station.",
			Citations: []aisearch.Citation{{URL: "https://rival.example/cited"}, {URL: "javascript:alert(1)"}, {URL: "https://example.com/cited"}}},
		{Status: "completed", Engine: "gemini", Prompt: "Which is closest?", Answer: "The other hotel is close.", Citations: []aisearch.Citation{{URL: "https://rival.example/cited"}}},
		{Status: "failed", Engine: "gemini", Prompt: "A failed check", Answer: "A provider error."},
	})
}

func TestCitationEvidencePreservesSourceOrderAndRejectsUnsafeLinks(t *testing.T) {
	data := testCitations()
	if len(data.Evidence) != 2 {
		t.Fatalf("unexpected answer evidence: %+v", data.Evidence)
	}
	sources := data.Evidence[0].Sources
	if len(sources) != 2 || sources[0].Position != 1 || sources[0].Brand != "Other Hotel" ||
		sources[1].Position != 3 || !sources[1].Owned || sources[1].Brand != "Example Hotel" {
		t.Fatalf("unexpected citation attribution: %+v", sources)
	}
	if matchesDomain("fake-example.com", "example.com") || !matchesDomain("blog.example.com", "www.example.com") {
		t.Fatal("citation ownership must match a complete domain suffix")
	}
	first, second := data.Evidence[0], data.Evidence[1]
	if !first.Cited || second.Cited || citedInstead(second) != "cites rival.example" {
		t.Fatalf("citation flags = %+v / %+v", first, second)
	}
}

func TestLargeRankReportStaysWithinSharedHTMLLimit(t *testing.T) {
	rankings := &Rankings{Domain: "example.com", Device: "desktop", Total: 200}
	for range rankings.Total {
		row := RankRow{Keyword: "example search", Position: new(9), URL: "https://example.com/" + strings.Repeat("a", 500)}
		for i := range 5 {
			row.Competitors = append(row.Competitors, CompetitorRank{Rank: i + 1, Domain: "rival.example", URL: "https://rival.example/" + strings.Repeat("b", 500)})
		}
		rankings.Rows = append(rankings.Rows, row)
	}
	var widgets []Widget
	for i, t := range []WidgetType{WidgetRankCompetitors, WidgetRankKeywords, WidgetRankMovers, WidgetRankGroups} {
		widgets = append(widgets, widget(fmt.Sprint(i), t, WidgetOptions{Limit: maxWidgetLimit}))
	}
	layout, err := normalizeLayout(Layout{Pages: []LayoutPage{{ID: "r", Title: "Rankings", Widgets: widgets}}})
	if err != nil {
		t.Fatal(err)
	}
	html, _, err := Render("Ranks", layout, Snapshot{Project: Project{Name: "Example Hotel"}, Rankings: rankings, Competitors: rankings})
	if err != nil {
		t.Fatal(err)
	}
	if len(html) > reports.MaxHTMLBytes || strings.Count(html, "<tr>") > 3*maxWidgetLimit+10 {
		t.Fatalf("rank report must stay bounded, got %d bytes", len(html))
	}
}
