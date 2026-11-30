package sitereport

import (
	"errors"
	"testing"
	"time"
)

func TestComparisonWindows(t *testing.T) {
	now := time.Date(2028, 6, 20, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name, start, end, mode string
		prevStart, prevEnd     string
		text, column           string
	}{
		{"previous keeps the equal length window", "2026-10-01", "2026-10-31", "", "2026-08-31", "2026-09-30", "compared with 31 Aug 2026 – 30 Sep 2026 (previous period)", "Before"},
		{"October against whole September", "2026-10-01", "2026-10-31", CompareMonth, "2026-09-01", "2026-09-30", "compared with Sep 2026 (month on month)", "Last month"},
		{"March against February", "2027-03-01", "2027-03-31", CompareMonth, "2027-02-01", "2027-02-28", "compared with Feb 2027 (month on month)", "Last month"},
		{"January against December of the year before", "2027-01-01", "2027-01-31", CompareMonth, "2026-12-01", "2026-12-31", "compared with Dec 2026 (month on month)", "Last month"},
		{"two whole months are compared with the two before", "2027-02-01", "2027-03-31", CompareMonth, "2026-12-01", "2027-01-31", "compared with Dec 2026 – Jan 2027 (month on month)", "Last month"},
		{"partial month shifts both ends", "2026-10-10", "2026-10-25", CompareMonth, "2026-09-10", "2026-09-25", "compared with 10–25 Sep 2026 (month on month)", "Last month"},
		{"31 March clamps to 28 February", "2027-03-25", "2027-03-31", CompareMonth, "2027-02-25", "2027-02-28", "compared with 25–28 Feb 2027 (month on month)", "Last month"},
		{"31 March clamps to 29 February in a leap year", "2028-03-25", "2028-03-31", CompareMonth, "2028-02-25", "2028-02-29", "", "Last month"},
		{"same dates a year earlier", "2027-03-01", "2027-03-31", CompareYear, "2026-03-01", "2026-03-31", "compared with Mar 2026 (year on year)", "Last year"},
		{"29 February maps to 28 February", "2028-02-20", "2028-02-29", CompareYear, "2027-02-20", "2027-02-28", "", "Last year"},
		{"year on year across new year", "2026-12-20", "2027-01-05", CompareYear, "2025-12-20", "2026-01-05", "compared with 20 Dec 2025 – 5 Jan 2026 (year on year)", "Last year"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := resolvePeriod(Input{StartDate: tt.start, EndDate: tt.end, Compare: tt.mode}, now)
			if err != nil {
				t.Fatal(err)
			}
			if got := p.PrevStart.Format(day) + " " + p.PrevEnd.Format(day); got != tt.prevStart+" "+tt.prevEnd {
				t.Errorf("base = %s, want %s %s", got, tt.prevStart, tt.prevEnd)
			}
			if tt.text != "" && p.CompareText() != tt.text {
				t.Errorf("text = %q, want %q", p.CompareText(), tt.text)
			}
			if p.ColumnLabel() != tt.column {
				t.Errorf("column = %q, want %q", p.ColumnLabel(), tt.column)
			}
		})
	}
}

func TestComparisonRejectsBadInput(t *testing.T) {
	now := time.Date(2027, 4, 20, 9, 0, 0, 0, time.UTC)
	for _, in := range []Input{
		{PeriodDays: 28, Compare: "week"},
		// 31 days shifted one month still overlaps the period, which would
		// compare the site with itself.
		{StartDate: "2027-02-20", EndDate: "2027-03-31", Compare: CompareMonth},
		{PeriodDays: 90, Compare: CompareMonth},
	} {
		_, err := resolvePeriod(in, now)
		var validation *Error
		if !errors.As(err, &validation) {
			t.Errorf("%+v: err = %v, want a validation error", in, err)
		}
	}
	// Presets work in every mode.
	for _, mode := range []string{"", ComparePrevious, CompareYear} {
		if _, err := resolvePeriod(Input{PeriodDays: 90, Compare: mode}, now); err != nil {
			t.Errorf("preset with %q: %v", mode, err)
		}
	}
}

func TestCacheKeySeparatesComparisonModes(t *testing.T) {
	now := time.Date(2027, 4, 20, 9, 0, 0, 0, time.UTC)
	keys := map[string]string{}
	for _, mode := range []string{ComparePrevious, CompareMonth, CompareYear} {
		p, err := resolvePeriod(Input{StartDate: "2027-03-01", EndDate: "2027-03-31", Compare: mode}, now)
		if err != nil {
			t.Fatal(err)
		}
		key := cacheKey("org", "project", "search", p)
		if other, ok := keys[key]; ok {
			t.Fatalf("%s and %s share cache key %q", mode, other, key)
		}
		keys[key] = mode
	}
}

func TestSavedChecksFollowThePeriodEnd(t *testing.T) {
	now := time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)
	s := &Service{Now: func() time.Time { return now }}
	past, err := resolvePeriod(Input{StartDate: "2026-10-01", EndDate: "2026-10-31", Compare: CompareMonth}, now)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.checksAsOf(past); !got.Equal(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("past period checks as of %v", got)
	}
	// A period ending on the latest day with search data keeps the newest check.
	if got := s.checksAsOf(periodFor(now, 28)); !got.IsZero() {
		t.Errorf("current period checks as of %v", got)
	}
}
