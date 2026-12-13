package sitereport

import (
	"context"
	"slices"
	"testing"
	"time"
)

// A report for a past month must read the AI and local checks saved by the
// end of that month, never a later one.
func TestPastPeriodReadsAIAndLocalChecksAsOfItsEnd(t *testing.T) {
	cases := []struct {
		name      string
		in        Input
		wantAI    time.Time
		wantLocal time.Time
	}{
		{"past month", Input{StartDate: "2026-09-01", EndDate: "2026-09-30"}, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)},
		{"latest days", Input{PeriodDays: 28}, time.Time{}, fixedNow.UTC()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotAI, gotLocal time.Time
			svc := newService(&fakeSearch{data: fullSearch()}, &fakeSaver{})
			svc.AI = func(_ context.Context, _, _ string, asOf time.Time) (*AIVisibility, error) {
				gotAI = asOf
				return fullAI(), nil
			}
			svc.Local = func(_ context.Context, _, _ string, before time.Time) (*LocalVisibility, error) {
				gotLocal = before
				return nil, nil
			}
			in := tc.in
			in.Title = "Report"
			in.Layout = Layout{Pages: []LayoutPage{{ID: "p", Title: "AI", Widgets: []Widget{
				widget("ai", WidgetAISummary, WidgetOptions{}), widget("local", WidgetLocal, WidgetOptions{}),
			}}}}
			if _, err := svc.Preview(t.Context(), "org", "proj", in); err != nil {
				t.Fatal(err)
			}
			if !gotAI.Equal(tc.wantAI) || !gotLocal.Equal(tc.wantLocal) {
				t.Fatalf("AI as of %v, local before %v; want %v and %v", gotAI, gotLocal, tc.wantAI, tc.wantLocal)
			}
		})
	}
}

func TestAICheckedBy(t *testing.T) {
	end := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		at   time.Time
		asOf time.Time
		want bool
	}{
		{end.Add(-time.Hour), end, true},
		{end, end, false},
		{end.Add(time.Hour), end, false},
		{end.Add(time.Hour), time.Time{}, true},
	}
	for _, tc := range cases {
		if got := checkedBy(tc.at, tc.asOf); got != tc.want {
			t.Errorf("checkedBy(%v, %v) = %v, want %v", tc.at, tc.asOf, got, tc.want)
		}
	}
}

// Connecting a source or running a first check must show in the builder
// within minutes, not after the 30-minute data cache.
func TestEmptyReasonsExpireSoonerThanData(t *testing.T) {
	now := fixedNow
	svc := &Service{Now: func() time.Time { return now }}
	loads := 0
	empty := func() (any, string) { loads++; return nil, "not connected" }
	svc.cached("k", empty)
	now = now.Add(emptyCacheTTL + time.Second)
	svc.cached("k", empty)
	if loads != 2 {
		t.Fatalf("empty reason was reused after %v: loads=%d", emptyCacheTTL, loads)
	}
	data := func() (any, string) { loads++; return fullAI(), "" }
	svc.cached("d", data)
	now = now.Add(emptyCacheTTL + time.Second)
	svc.cached("d", data)
	if loads != 3 {
		t.Fatalf("data must stay cached for %v: loads=%d", dataCacheTTL, loads)
	}
}

func TestRankMoversKeepsNewAndLostKeywords(t *testing.T) {
	r := &Rankings{Rows: []RankRow{
		{Keyword: "small", Position: ptr(5), Previous: ptr(6), PreviousChecked: true},
		{Keyword: "entered", Position: ptr(3), PreviousChecked: true},
		{Keyword: "dropped", Previous: ptr(2), PreviousChecked: true},
		{Keyword: "medium", Position: ptr(10), Previous: ptr(20), PreviousChecked: true},
	}}
	got := rankMovers(r, 3)
	var names []string
	for _, row := range got.Rows {
		names = append(names, row.Cells[0].Text)
	}
	if len(names) != 3 || names[0] != "entered" && names[0] != "dropped" || slices.Contains(names, "small") {
		t.Fatalf("movers = %v; new and lost keywords are the biggest moves", names)
	}
}

func TestRankCompetitorsCountsWWWAndBareDomainOnce(t *testing.T) {
	r := &Rankings{Rows: []RankRow{
		{Keyword: "a", Position: ptr(4), Competitors: []CompetitorRank{{Domain: "www.rival.com", Rank: 1}}},
		{Keyword: "b", Position: ptr(4), Competitors: []CompetitorRank{{Domain: "rival.com", Rank: 2}}},
	}}
	got := rankCompetitors(r, WidgetOptions{})
	if len(got.Head) != 4 {
		t.Fatalf("columns = %+v; rival.com must be one column", got.Head)
	}
}

func TestRankCompetitorsColoursWhoWins(t *testing.T) {
	r := &Rankings{Rows: []RankRow{{Keyword: "a", Position: ptr(4), Competitors: []CompetitorRank{{Domain: "x.com", Rank: 1}, {Domain: "y.com", Rank: 9}}}}}
	got := rankCompetitors(r, WidgetOptions{Items: []string{"x.com", "y.com"}, Limit: 10})
	cells := got.Rows[0].Cells
	if cells[2].Tone != "top" || cells[3].Tone != "ahead" || cells[4].Tone != "behind" {
		t.Fatalf("tones you=%q x=%q y=%q", cells[2].Tone, cells[3].Tone, cells[4].Tone)
	}
}
