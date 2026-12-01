package sitereport

import (
	"errors"
	"strings"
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
		{"last month cut at the latest final day compares with the same days of October", "2026-11-01", "2026-11-28", CompareMonth, "2026-10-01", "2026-10-28", "", "Last month"},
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

func TestCustomComparisonResolvesTheChosenDates(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC) // latest Search Console day: 7 Dec
	p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareCustom, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, now)
	if err != nil {
		t.Fatal(err)
	}
	// October has 31 days and November 30: the windows keep their own length.
	if got := p.PrevStart.Format(day) + " " + p.PrevEnd.Format(day); got != "2026-10-01 2026-10-31" {
		t.Errorf("comparison window = %s", got)
	}
	if p.Days != 30 || p.BaseDays() != 31 || p.Compare != CompareCustom {
		t.Errorf("days = %d, base days = %d, mode = %q", p.Days, p.BaseDays(), p.Compare)
	}
	if p.CompareText() != "compared with Oct 2026 (custom dates)" || p.ColumnLabel() != "Compared" || p.BaseWas() != "1 Oct – 31 Oct 2026" {
		t.Errorf("wording = %q / %q / %q", p.CompareText(), p.ColumnLabel(), p.BaseWas())
	}
	// A preset period can be compared with chosen dates too.
	preset, err := resolvePeriod(Input{PeriodDays: 7, Compare: CompareCustom, CompareStartDate: "2026-11-24", CompareEndDate: "2026-11-30"}, now)
	if err != nil || preset.PrevStart.Format(day) != "2026-11-24" || preset.PrevEnd.Format(day) != "2026-11-30" {
		t.Errorf("preset with custom comparison = %+v, %v", preset, err)
	}
}

func TestCustomComparisonRejectsBadDates(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	custom := func(start, end string) Input {
		return Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareCustom, CompareStartDate: start, CompareEndDate: end}
	}
	tests := []struct {
		name string
		in   Input
		want string
	}{
		{"both dates missing", custom("", ""), "valid comparison"},
		{"end missing", custom("2026-10-01", ""), "valid comparison"},
		{"start missing", custom("", "2026-10-31"), "valid comparison"},
		{"bad format", custom("1 Oct 2026", "2026-10-31"), "valid comparison"},
		{"impossible date", custom("2026-02-30", "2026-03-01"), "valid comparison"},
		{"not padded", custom("2026-10-1", "2026-10-31"), "valid comparison"},
		{"out of order", custom("2026-10-31", "2026-10-01"), "valid comparison"},
		{"overlaps the period", custom("2026-10-15", "2026-11-05"), "must end before the report period starts"},
		{"ends on the first day of the period", custom("2026-10-15", "2026-11-01"), "must end before the report period starts"},
		{"after the period", custom("2026-12-01", "2026-12-05"), "must end before the report period starts"},
		{"longer than 90 days", custom("2026-07-01", "2026-10-01"), "up to 90 days"},
		{"dates sent without custom mode", Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareMonth, CompareStartDate: "2026-10-01", CompareEndDate: "2026-10-31"}, "only be used"},
		{"dates sent with the default mode", Input{PeriodDays: 28, CompareStartDate: "2026-10-01"}, "only be used"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolvePeriod(tt.in, now)
			var validation *Error
			if !errors.As(err, &validation) || !strings.Contains(validation.Message, tt.want) {
				t.Errorf("err = %v, want a validation error containing %q", err, tt.want)
			}
		})
	}
	// A comparison ending the day before the period is fine.
	same := Input{StartDate: "2026-12-07", EndDate: "2026-12-07", Compare: CompareCustom, CompareStartDate: "2026-12-06", CompareEndDate: "2026-12-06"}
	if _, err := resolvePeriod(same, now); err != nil {
		t.Errorf("a comparison ending the day before the period: %v", err)
	}
}

func TestCacheKeySeparatesCustomComparisonWindows(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	keys := map[string]string{}
	for _, w := range [][2]string{{"2026-10-01", "2026-10-31"}, {"2026-10-01", "2026-10-30"}, {"2026-09-01", "2026-09-30"}} {
		p, err := resolvePeriod(Input{StartDate: "2026-11-01", EndDate: "2026-11-30", Compare: CompareCustom, CompareStartDate: w[0], CompareEndDate: w[1]}, now)
		if err != nil {
			t.Fatal(err)
		}
		key := cacheKey("org", "project", "search", p)
		if other, ok := keys[key]; ok {
			t.Fatalf("%v and %s share cache key %q", w, other, key)
		}
		keys[key] = w[0] + "/" + w[1]
	}
}

// The Search Console reader refuses a comparison more than three days longer
// than the period, so the same rule is checked here.
func TestCustomComparisonLengthFollowsTheSearchConsoleRule(t *testing.T) {
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name                         string
		start, end, cmpStart, cmpEnd string
		ok                           bool
	}{
		{"31 days for a 30 day period", "2026-11-01", "2026-11-30", "2026-10-01", "2026-10-31", true},
		{"31 days for a 28 day period", "2026-11-01", "2026-11-28", "2026-10-01", "2026-10-31", true},
		{"32 days for a 28 day period", "2026-11-01", "2026-11-28", "2026-09-30", "2026-10-31", false},
		{"31 days for a 7 day period", "2026-11-22", "2026-11-28", "2026-10-01", "2026-10-31", false},
		{"shorter comparison is fine", "2026-11-01", "2026-11-30", "2026-10-25", "2026-10-31", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resolvePeriod(Input{StartDate: tt.start, EndDate: tt.end, Compare: CompareCustom, CompareStartDate: tt.cmpStart, CompareEndDate: tt.cmpEnd}, now)
			if tt.ok != (err == nil) || (err != nil && !strings.Contains(err.Error(), "at most 3 days longer")) {
				t.Errorf("err = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}
