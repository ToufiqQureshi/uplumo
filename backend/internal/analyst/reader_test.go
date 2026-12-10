package analyst

import (
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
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
