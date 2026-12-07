package billing

import (
	"testing"
	"time"
)

func TestSpentSinceFollowsTheBillingMonthOrTheChartsThirtyDays(t *testing.T) {
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		unlimited bool
		end       *time.Time
		want      time.Time
	}{
		{"subscriber: the billing month", false, &end, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)},
		{"no subscription: the calendar month", false, nil, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)},
		{"unlimited workspace: the same 30 days as the usage chart", true, nil, time.Date(2026, 11, 7, 15, 0, 0, 0, time.UTC)},
		{"unlimited ignores any period end", true, &end, time.Date(2026, 11, 7, 15, 0, 0, 0, time.UTC)},
	} {
		if got := spentSince(now, tc.unlimited, tc.end); !got.Equal(tc.want) {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}
