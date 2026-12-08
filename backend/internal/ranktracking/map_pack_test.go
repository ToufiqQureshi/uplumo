package ranktracking

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestParseSerpMapPack(t *testing.T) {
	pack := func(rank int, title, domain, rating string) string {
		d := ""
		if domain != "" {
			d = `"domain":"` + domain + `","url":"https://` + domain + `/",`
		}
		return fmt.Sprintf(`{"type":"local_pack","rank_group":%d,"rank_absolute":%d,"title":%q,%s%s}`, rank, rank, title, d, rating)
	}
	rated := `"rating":{"rating_type":"Max5","value":4.1,"votes_count":3100,"rating_max":5}`
	many := ""
	for i := 1; i <= 8; i++ {
		many += pack(i, fmt.Sprintf("Biz %d", i), fmt.Sprintf("b%d.com", i), `"cid":"x"`) + ","
	}
	tests := []struct {
		name      string
		items     string
		wantPack  bool
		wantPos   int // -1 = nil
		wantTitle string
		wantStars float64 // 0 = nil
		wantVotes int     // 0 = nil
		wantLen   int
	}{
		{"target at 2", `[` + pack(1, "A", "a.com", `"cid":"x"`) + `,` + pack(2, "The Shalimar Hotel", "www.example.com", rated) + `]`, true, 2, "The Shalimar Hotel", 4.1, 3100, 2},
		{"pack without target", `[` + pack(1, "A", "a.com", rated) + `,` + pack(2, "B", "notexample.com", `"cid":"x"`) + `]`, true, -1, "", 0, 0, 2},
		{"no pack", `[{"type":"organic","rank_group":1,"domain":"example.com","url":"u"}]`, false, -1, "", 0, 0, 0},
		{"entries without a domain never match", `[` + pack(1, "No site", "", rated) + `,` + pack(2, "B", "example.com", `"cid":"x"`) + `]`, true, 2, "B", 0, 0, 2},
		{"missing and null ratings", `[{"type":"local_pack","rank_group":1,"title":"X","rating":null,"domain":"example.com"}]`, true, 1, "X", 0, 0, 1},
		{"unicode title", `[` + pack(3, "Café Zürich 東京", "example.com", rated) + `]`, true, 3, "Café Zürich 東京", 4.1, 3100, 1},
		{"entries are capped", `[` + many + pack(9, "Me", "example.com", `"cid":"x"`) + `]`, true, 9, "Me", 0, 0, maxMapPackEntries},
		{"rank_absolute fallback", `[{"type":"local_pack","rank_absolute":4,"title":"Z","domain":"example.com"}]`, true, 4, "Z", 0, 0, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSerp([]json.RawMessage{json.RawMessage(`{"items":` + tt.items + `}`)}, "example.com")
			if err != nil {
				t.Fatal(err)
			}
			if (got.MapPack != nil) != tt.wantPack {
				t.Fatalf("MapPack = %+v, want present=%v", got.MapPack, tt.wantPack)
			}
			if got.MapPack == nil {
				return
			}
			m := got.MapPack
			if pos(m.Position) != tt.wantPos || m.Title != tt.wantTitle || len(m.Entries) != tt.wantLen || m.Entries == nil {
				t.Fatalf("MapPack = %+v, want pos %d title %q %d entries", m, tt.wantPos, tt.wantTitle, tt.wantLen)
			}
			if tt.wantStars == 0 && m.Rating != nil || tt.wantStars != 0 && (m.Rating == nil || *m.Rating != tt.wantStars) {
				t.Errorf("rating = %v, want %v", m.Rating, tt.wantStars)
			}
			if tt.wantVotes == 0 && m.Reviews != nil || tt.wantVotes != 0 && (m.Reviews == nil || *m.Reviews != tt.wantVotes) {
				t.Errorf("reviews = %v, want %v", m.Reviews, tt.wantVotes)
			}
		})
	}
}
