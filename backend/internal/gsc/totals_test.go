package gsc

import (
	"slices"
	"testing"
)

func TestGetTotalsSumsDailyRowsInOneFinalWebRead(t *testing.T) {
	client := &performanceClientStub{rows: []SearchRow{
		{Keys: []string{"2026-11-01"}, Clicks: 10, Impressions: 100, Position: 4},
		{Keys: []string{"2026-11-02"}, Clicks: 30, Impressions: 300, Position: 8},
	}}
	service := &Service{Connections: performanceConnectionStub{connection: Connection{SiteURL: "https://example.test/"}}, NewClient: func(string, string) SearchClient { return client }}
	got, err := service.GetTotals(t.Context(), "org", "project", "2026-11-01", "2026-11-28")
	if err != nil {
		t.Fatal(err)
	}
	if got.Clicks != 40 || got.Impressions != 400 || got.CTR != 0.1 || got.Position != 7 {
		t.Fatalf("totals = %+v", got)
	}
	requests := client.requestSnapshot()
	if len(requests) != 1 || requests[0].DataState != "final" || requests[0].Type != "web" || !slices.Equal(requests[0].Dimensions, []string{"date"}) || requests[0].RowLimit != totalsDayLimit {
		t.Fatalf("requests = %+v", requests)
	}
	for _, bad := range [][2]string{{"2026-11-28", "2026-11-01"}, {"nope", "2026-11-01"}} {
		if _, err := service.GetTotals(t.Context(), "org", "project", bad[0], bad[1]); err == nil {
			t.Fatalf("dates %v accepted", bad)
		}
	}
	if len(client.requestSnapshot()) != 1 {
		t.Fatal("invalid dates reached Google")
	}
	client.rows = nil
	if empty, err := service.GetTotals(t.Context(), "org", "project", "2026-11-01", "2026-11-28"); err != nil || empty.Clicks != 0 || empty.Impressions != 0 || empty.CTR != 0 || empty.Position != 0 {
		t.Fatalf("no data = %+v %v", empty, err)
	}
}
