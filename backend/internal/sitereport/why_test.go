package sitereport

import (
	"strings"
	"testing"
	"time"
)

func whySnapshot(cur, prev Totals) Snapshot {
	snap := fullSnapshot()
	snap.Search = &Search{Current: cur, Previous: prev, HasPrevious: true}
	return snap
}

func whyText(s Snapshot) string {
	var parts []string
	for _, g := range whyClicks(s) {
		parts = append(parts, g.Title+"\n"+joinLines(g.Lines))
	}
	return strings.Join(parts, "\n")
}

func TestWhyClicksFellBecauseTheSiteWasShownLess(t *testing.T) {
	snap := whySnapshot(
		Totals{Clicks: 80, Impressions: 6100, CTR: 0.0131, Position: 14.3},
		Totals{Clicks: 120, Impressions: 9000, CTR: 0.0133, Position: 14.2})
	snap.Search.Losses = []Change{{Key: "ar follow up", Clicks: 8, PrevClicks: 30}}
	snap.Search.PageLosses = []Change{{Key: "https://example.com/old", Clicks: 2, PrevClicks: 30}}
	snap.Search.Countries = []Row{{Key: "usa", Clicks: 50, Prev: &Row{Clicks: 90}}, {Key: "gbr", Clicks: 30, Prev: &Row{Clicks: 30}}}
	got := whyText(snap)
	for _, want := range []string{
		"Why clicks fell",
		"Clicks fell 120 → 80 (down 33%)",
		"Mostly because the site was shown less in Google Search (impressions down 32%).",
		"Impressions fell 9,000 → 6,100 (down 32%)",
		"Click-through rate stayed at 1.3%",
		"Average position stayed near 14.3",
		"“ar follow up” 30 → 8 clicks",
		"/old 30 → 2 clicks",
		"USA 90 → 50 clicks",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "GBR") {
		t.Error("a country whose clicks did not fall")
	}
	// The same losers are not repeated under Declined.
	if declined := joinLines(Insights(snap).Declined); strings.Contains(declined, "lost the most clicks") {
		t.Errorf("losers repeated under Declined:\n%s", declined)
	}
	html := renderOne(t, snap, WidgetSummary, WidgetOptions{}, true)
	if !strings.Contains(html, ">Why clicks fell<") {
		t.Error("the summary lacks the block")
	}
}

func TestWhyClicksFellBecauseOfClickThroughRateAndPosition(t *testing.T) {
	got := whyText(whySnapshot(
		Totals{Clicks: 80, Impressions: 9100, CTR: 0.0088, Position: 18.9},
		Totals{Clicks: 120, Impressions: 9000, CTR: 0.0133, Position: 14.2}))
	for _, want := range []string{
		"Mostly because fewer of the people who saw the site clicked (click-through rate fell from 1.3% to 0.9%).",
		"Impressions stayed about the same: 9,000 → 9,100",
		"Average position moved 14.2 → 18.9",
		"The site ranked lower in Google's results.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestWhyClicksGrew(t *testing.T) {
	snap := whySnapshot(
		Totals{Clicks: 150, Impressions: 12000, CTR: 0.0125, Position: 9},
		Totals{Clicks: 100, Impressions: 8000, CTR: 0.0125, Position: 12})
	snap.Search.Losses = []Change{{Key: "ar follow up", Clicks: 8, PrevClicks: 30}}
	got := whyText(snap)
	for _, want := range []string{"Why clicks grew", "Clicks grew 100 → 150 (up 50%)", "shown more in Google Search (impressions up 50%)", "The site ranked higher"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// A search that lost clicks while the total grew stays under Declined.
	if !strings.Contains(joinLines(Insights(snap).Declined), "lost the most clicks") {
		t.Error("losers of a growing site must stay under Declined")
	}
}

func TestWhyClicksNeedsAnEarlierWindowWithData(t *testing.T) {
	cur := Totals{Clicks: 80, Impressions: 6100, CTR: 0.0131, Position: 14}
	noWindow := whySnapshot(cur, Totals{Clicks: 120, Impressions: 9000})
	noWindow.Search.HasPrevious = false
	tests := []struct {
		name string
		snap Snapshot
	}{
		{"no search data", Snapshot{}},
		{"no earlier window", noWindow},
		{"earlier window has no impressions", whySnapshot(cur, Totals{})},
		{"earlier impressions below the base", whySnapshot(cur, Totals{Clicks: 5, Impressions: minCompareBase - 1})},
		{"clicks did not change", whySnapshot(cur, Totals{Clicks: 80, Impressions: 9000})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := whyClicks(tt.snap); got != nil {
				t.Errorf("block = %+v, want none", got)
			}
		})
	}
}

func TestWhyVisitsFellNamesTheChannelAndLandingPage(t *testing.T) {
	snap := compareSnapshot(CompareMonth)
	snap.Site.Totals["sessions"], snap.Site.PrevTotals["sessions"] = ptr(300.0), ptr(450.0)
	snap.Site.Channels = []map[string]any{{"sessionDefaultChannelGroup": "Direct", "sessions": 100.0}}
	snap.Site.PrevChannels = []map[string]any{{"sessionDefaultChannelGroup": "Direct", "sessions": 250.0}}
	snap.Site.LandingPages = []map[string]any{{"landingPage": "/pricing", "sessions": 20.0}}
	snap.Site.PrevLandingPages = []map[string]any{{"landingPage": "/pricing", "sessions": 90.0}}
	set := Insights(snap)
	var got string
	for _, g := range set.Why {
		if g.Title == "Why visits fell" {
			got = joinLines(g.Lines)
		}
	}
	for _, want := range []string{"Visits fell 450 → 300 (down 33%)", "Direct lost the most visits | 250 → 100 visits (down 60%)", "Landing page that dropped most: /pricing | 90 → 20 visits"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(joinLines(set.Declined), "lost the most visits") {
		t.Error("channel loss repeated under Declined")
	}
	// Growing visits have no such block.
	snap.Site.Totals["sessions"] = ptr(900.0)
	if got := whyVisits(snap); got != nil {
		t.Errorf("block for growing visits: %+v", got)
	}
}

func TestCustomComparisonSentencesNameTheDates(t *testing.T) {
	snap := whySnapshot(
		Totals{Clicks: 1502, Impressions: 88100, CTR: 0.017, Position: 16.1},
		Totals{Clicks: 1840, Impressions: 96400, CTR: 0.0191, Position: 14.2})
	p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-28", Compare: CompareCustom, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, fixedNow.AddDate(0, 1, 0))
	if err != nil {
		t.Fatal(err)
	}
	snap.Period = p
	snap.AI.Previous.CheckedAt = time.Time{} // a check with no date
	set := Insights(snap)
	all := joinLines(set.Overview) + joinLines(set.Improved) + joinLines(set.Declined) + joinLines(set.Next)
	for _, g := range set.Why {
		all += joinLines(g.Lines)
	}
	if !strings.Contains(all, "1 Oct – 31 Oct 2026") {
		t.Errorf("no sentence names the dates:\n%s", all)
	}
	if strings.Contains(all, "the compared dates") || strings.Contains(all, "0001") {
		t.Errorf("unnatural wording or year 0001:\n%s", all)
	}
	// The clicks total and position live in the Why block, not twice.
	if strings.Contains(all, "Search clicks") || strings.Contains(all, "Average position dropped") || strings.Contains(all, "Average position improved") {
		t.Errorf("clicks or position repeated outside the Why block:\n%s", all)
	}
	if strings.Contains(renderOne(t, snap, WidgetAISummary, WidgetOptions{}, true), "0001") {
		t.Error("AI card prints year 0001")
	}
}

func TestMostlyBecauseFollowsTheDirectionOfTheClicks(t *testing.T) {
	tests := []struct {
		name      string
		cur, prev Totals
		want      string // text in the headline detail; empty means no "Mostly because"
		never     string
	}{
		{"shown more but far fewer clicked, clicks fell",
			Totals{Clicks: 80, Impressions: 2000, CTR: 0.04}, Totals{Clicks: 100, Impressions: 1000, CTR: 0.10},
			"fewer of the people who saw the site clicked", "shown more"},
		{"shown less but more clicked, clicks rose",
			Totals{Clicks: 130, Impressions: 500, CTR: 0.26}, Totals{Clicks: 100, Impressions: 1000, CTR: 0.10},
			"more of the people who saw the site clicked", "shown less"},
		{"both fell",
			Totals{Clicks: 60, Impressions: 600, CTR: 0.10}, Totals{Clicks: 100, Impressions: 1000, CTR: 0.10},
			"shown less", "clicked"},
		{"both rose, click-through rate more",
			Totals{Clicks: 200, Impressions: 1100, CTR: 0.1818}, Totals{Clicks: 100, Impressions: 1000, CTR: 0.10},
			"more of the people who saw the site clicked", "shown more"},
		{"clicks rose with impressions while click-through rate fell",
			Totals{Clicks: 330, Impressions: 3000, CTR: 0.11}, Totals{Clicks: 300, Impressions: 1000, CTR: 0.30},
			"shown more in Google Search", "fewer"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			groups := whyClicks(whySnapshot(tt.cur, tt.prev))
			if len(groups) != 1 {
				t.Fatalf("groups = %+v", groups)
			}
			detail := groups[0].Lines[0].Detail
			if tt.want != "" && !strings.Contains(detail, "Mostly because") {
				t.Errorf("detail = %q, want it to say mostly because", detail)
			}
			if tt.want != "" && !strings.Contains(detail, tt.want) {
				t.Errorf("detail = %q, want %q", detail, tt.want)
			}
			if tt.never != "" && strings.Contains(detail, tt.never) {
				t.Errorf("detail = %q must not contain %q", detail, tt.never)
			}
		})
	}
}
