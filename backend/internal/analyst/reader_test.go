package analyst

import (
	"context"
	"errors"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/sitereport"
)

func TestTopPagesKeepsThePagesWithTheMostClicks(t *testing.T) {
	row := func(page string, clicks float64) gsc.SearchRow {
		return gsc.SearchRow{Keys: []string{page}, Clicks: clicks, Impressions: clicks * 10, Position: 4}
	}
	tests := []struct {
		name string
		rows []gsc.SearchRow
		n    int
		want []string
	}{
		{"empty", nil, 10, []string{}},
		{"most clicks first", []gsc.SearchRow{row("/a", 2), row("/b", 9), row("/c", 5)}, 10, []string{"/b", "/c", "/a"}},
		{"bounded", []gsc.SearchRow{row("/a", 1), row("/b", 3), row("/c", 2)}, 2, []string{"/b", "/c"}},
		{"no clicks or no key left out", []gsc.SearchRow{row("/a", 0), {Clicks: 4}, row("/ü", 1)}, 10, []string{"/ü"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := topPages(tt.rows, tt.n)
			pages := make([]string, 0, len(got))
			for _, p := range got {
				pages = append(pages, p.Page)
			}
			if len(pages) != len(tt.want) {
				t.Fatalf("pages = %v, want %v", pages, tt.want)
			}
			for i := range pages {
				if pages[i] != tt.want[i] {
					t.Fatalf("pages = %v, want %v", pages, tt.want)
				}
			}
		})
	}
}

func TestAIVisibilityCountsSitesInAnswersThatLeaveTheBrandOut(t *testing.T) {
	src := func(domain string, owned bool) sitereport.AISource {
		return sitereport.AISource{Domain: domain, Owned: owned}
	}
	saved := &sitereport.AIVisibility{
		Answered: 4, Mentioned: 1,
		Previous: &sitereport.AIRun{Answered: 3, Mentioned: 2},
		Evidence: []sitereport.AIAnswer{
			{Mentioned: true, Sources: []sitereport.AISource{src("aaa.example", false)}},
			{Sources: []sitereport.AISource{src("blog.guide.co.uk", false), src("guide.co.uk", false), src("acme.com", true)}},
			{Sources: []sitereport.AISource{src("www.blog.guide.co.uk", false), src("दिल्ली.भारत", false), src("", false)}},
			{Sources: []sitereport.AISource{src("a.example", false), src("b.example", false)}},
		},
	}
	got, err := Services{AI: func(context.Context, string, string) (*sitereport.AIVisibility, error) { return saved, nil }}.
		AIVisibility(context.Background(), "org", "p")
	if err != nil {
		t.Fatal(err)
	}
	if got.Answered != 4 || got.Named != 1 || got.Before == nil || *got.Before != (AICount{Answered: 3, Named: 2}) {
		t.Fatalf("counts = %+v before %+v", got, got.Before)
	}
	want := []AIGap{{"guide.co.uk", 2}, {"a.example", 1}, {"b.example", 1}}
	if len(got.Gaps) != len(want) {
		t.Fatalf("gaps = %+v, want %+v", got.Gaps, want)
	}
	for i := range want {
		if got.Gaps[i] != want[i] {
			t.Fatalf("gaps = %+v, want %+v", got.Gaps, want)
		}
	}
}

func TestAIVisibilityWithoutTrackingOrOnError(t *testing.T) {
	if got, err := (Services{}).AIVisibility(context.Background(), "org", "p"); got != nil || err != nil {
		t.Errorf("no reader = %+v, %v; want nil, nil", got, err)
	}
	fail := errors.New("db down")
	got, err := Services{AI: func(context.Context, string, string) (*sitereport.AIVisibility, error) { return nil, fail }}.
		AIVisibility(context.Background(), "org", "p")
	if got != nil || !errors.Is(err, fail) {
		t.Errorf("failed read = %+v, %v; want nil and the error", got, err)
	}
	got, err = Services{AI: func(context.Context, string, string) (*sitereport.AIVisibility, error) { return nil, nil }}.
		AIVisibility(context.Background(), "org", "p")
	if got != nil || err != nil {
		t.Errorf("no check yet = %+v, %v; want nil, nil", got, err)
	}
}
