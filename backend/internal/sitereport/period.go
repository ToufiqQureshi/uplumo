package sitereport

import (
	"fmt"
	"time"
)

// Comparison modes: which earlier window every number is compared with.
const (
	// ComparePrevious is the window of the same length just before the period.
	ComparePrevious = "previous"
	// CompareMonth is the previous calendar month (or months), or the same
	// dates one month earlier when the period is not whole months.
	CompareMonth = "month"
	// CompareYear is the same dates one year earlier.
	CompareYear = "year"
	// CompareCustom is a window the user picked on the calendar.
	CompareCustom = "custom"
)

const compareChoices = "Choose how to compare: previous period, previous month, last year or custom dates."

// shiftMonths moves a date by whole months and keeps it inside the target
// month: 31 Mar minus one month is 28 (or 29) Feb, not 3 Mar.
func shiftMonths(t time.Time, months int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
	return time.Date(first.Year(), first.Month(), min(t.Day(), last), 0, 0, 0, 0, time.UTC)
}

// wholeMonths returns how many calendar months the window spans when it
// starts on the 1st and ends on the last day of a month, else 0.
func wholeMonths(start, end time.Time) int {
	if start.Day() != 1 || end.AddDate(0, 0, 1).Day() != 1 {
		return 0
	}
	return (end.Year()*12 + int(end.Month())) - (start.Year()*12 + int(start.Month())) + 1
}

// makePeriod fixes the window and the earlier window it is compared with.
// This is the only place that decides the comparison window; every source
// receives these exact dates.
// For CompareCustom, prevStart and prevEnd are the user's dates (the two
// windows may differ in length); every other mode ignores them.
func makePeriod(start, end time.Time, custom bool, mode string, prevStart, prevEnd time.Time) (Period, error) {
	days := int(end.Sub(start)/(24*time.Hour)) + 1
	p := Period{Days: days, Custom: custom, Start: start, End: end, Compare: mode}
	switch mode {
	case ComparePrevious:
		p.PrevEnd = start.AddDate(0, 0, -1)
		p.PrevStart = p.PrevEnd.AddDate(0, 0, -(days - 1))
	case CompareMonth:
		if months := wholeMonths(start, end); months > 0 {
			p.PrevStart, p.PrevEnd = shiftMonths(start, -months), start.AddDate(0, 0, -1)
		} else {
			p.PrevStart, p.PrevEnd = shiftMonths(start, -1), shiftMonths(end, -1)
		}
		if !p.PrevEnd.Before(start) {
			return Period{}, invalid("This range is longer than a month, so it cannot be compared with the month before. Choose a shorter range or compare with the previous period.")
		}
	case CompareYear:
		p.PrevStart, p.PrevEnd = shiftMonths(start, -12), shiftMonths(end, -12)
	case CompareCustom:
		p.PrevStart, p.PrevEnd = prevStart, prevEnd
	default:
		return Period{}, invalid(compareChoices)
	}
	return p, nil
}

// modeText names the comparison in the cover line and the tables.
func (p Period) modeText() string {
	switch p.Compare {
	case CompareMonth:
		return "month on month"
	case CompareYear:
		return "year on year"
	case CompareCustom:
		return "custom dates"
	}
	return "previous period"
}

// ColumnLabel heads the "before" column of a table.
func (p Period) ColumnLabel() string {
	switch p.Compare {
	case CompareMonth:
		return "Last month"
	case CompareYear:
		return "Last year"
	case CompareCustom:
		return "Compared"
	}
	return "Before"
}

// baseText writes the earlier window the way a person would: "Sep 2026" for
// whole months, "1–31 Oct 2025" inside one month, else both dates.
func (p Period) baseText() string {
	s, e := p.PrevStart, p.PrevEnd
	switch {
	case wholeMonths(s, e) == 1:
		return s.Format("Jan 2006")
	case wholeMonths(s, e) > 1:
		return s.Format("Jan 2006") + " – " + e.Format("Jan 2006")
	case s.Year() == e.Year() && s.Month() == e.Month():
		return fmt.Sprintf("%d–%s", s.Day(), e.Format("2 Jan 2006"))
	}
	return s.Format("2 Jan 2006") + " – " + e.Format("2 Jan 2006")
}

// rangeText writes a window as "1 Nov – 30 Nov 2026".
func rangeText(s, e time.Time) string {
	if s.Year() == e.Year() {
		return s.Format("2 Jan") + " – " + e.Format("2 Jan 2006")
	}
	return s.Format("2 Jan 2006") + " – " + e.Format("2 Jan 2006")
}

// onDate is " on 2 Jan 2006" for a saved check, or nothing when the check
// has no date, so a report never prints year 0001.
func onDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return " on " + t.Format("2 Jan 2006")
}

// CompareText is the cover line's second half.
func (p Period) CompareText() string {
	return "compared with " + p.baseText() + " (" + p.modeText() + ")"
}

// BaseDays is the length of the earlier window.
func (p Period) BaseDays() int { return int(p.PrevEnd.Sub(p.PrevStart)/(24*time.Hour)) + 1 }

// BaseWas names the earlier window inside a sentence: "last month".
func (p Period) BaseWas() string {
	switch p.Compare {
	case CompareMonth:
		return "the month before"
	case CompareYear:
		return "the same dates last year"
	case CompareCustom:
		return rangeText(p.PrevStart, p.PrevEnd)
	}
	return fmt.Sprintf("the previous %d days", p.BaseDays())
}
