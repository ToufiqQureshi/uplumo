package sitereport

import "time"

// A source whose data starts part way through the comparison window (for
// example Google Analytics added on 27 Oct) has an earlier number that
// covers only a few days. Compared with a full period it looks like huge
// growth, so the report treats that window as not comparable: it drops the
// earlier numbers of that source and says from which day its data starts.

// minGapDays is the shortest run of empty days at the start of the
// comparison window that can mean the data was not collected yet. A day or
// two without impressions or visits is ordinary for a small site.
const minGapDays = 3

// markGaps finds, for Search Console and Google Analytics, whether the
// comparison window starts with a run of empty days that the site does not
// otherwise have: at least minGapDays, and longer than any empty run in the
// report period. Then the data started late, so the source's earlier
// numbers are removed from the snapshot (on copies, as the loaded values are
// shared through the cache) and the first day with data is recorded in
// snap.Gaps.
func markGaps(snap *Snapshot) {
	p := snap.Period
	if q := snap.Search; q != nil && q.HasPrevious {
		before := searchActivity(q.PrevDaily, p.PrevStart, p.PrevEnd)
		now := searchActivity(q.Daily, p.Start, p.End)
		if lead := leadingEmpty(before); startedLate(lead, before, now) {
			c := *q
			c.HasPrevious = false
			c.Previous, c.PrevDaily = Totals{}, nil
			c.Gains, c.Losses, c.PageGains, c.PageLosses = nil, nil, nil, nil
			snap.Search = &c
			snap.setGap(SectionSearch, p.PrevStart.AddDate(0, 0, lead))
		}
	}
	if t := snap.Site; t != nil {
		before := siteDailyVisits(t.PrevChannelTrend, p.PrevStart.Format(day), p.PrevEnd.Format(day))
		now := siteDailyVisits(t.ChannelTrend, p.Start.Format(day), p.End.Format(day))
		if lead := leadingEmpty(before); startedLate(lead, before, now) {
			c := *t
			c.PrevTotals = map[string]*float64{}
			c.PrevAudience, c.PrevChannels, c.PrevChannelTrend, c.PrevLandingPages = nil, nil, nil, nil
			snap.Site = &c
			snap.setGap(SectionTraffic, p.PrevStart.AddDate(0, 0, lead))
		}
	}
	if a := snap.Analytics; a != nil && a.PreviousVisitors > 0 && !a.PreviousFirstDay.IsZero() {
		// Uplumo Analytics reads the earlier window's first event, not its
		// days; every day before it is empty.
		lead := int(a.PreviousFirstDay.Sub(p.PrevStart) / (24 * time.Hour))
		before := make([]float64, int(p.PrevEnd.Sub(p.PrevStart)/(24*time.Hour))+1)
		for i := max(lead, 0); i < len(before); i++ {
			before[i] = 1
		}
		var now []float64
		for _, d := range a.Series {
			now = append(now, float64(d.Visitors))
		}
		if startedLate(lead, before, now) {
			c := *a
			c.PreviousVisitors, c.PreviousPageviews, c.PreviousLeadVisitors = 0, 0, 0
			snap.Analytics = &c
			snap.setGap(SectionAnalytics, a.PreviousFirstDay)
		}
	}
}

// startedLate is true when the window has data, but only after a leading
// run of empty days longer than the site's usual quiet spells.
func startedLate(lead int, before, now []float64) bool {
	return lead >= minGapDays && lead < len(before) && lead > longestEmpty(now)
}

func (s *Snapshot) setGap(section Section, first time.Time) {
	if s.Gaps == nil {
		s.Gaps = map[Section]time.Time{}
	}
	s.Gaps[section] = first
}

// compared is false when the section's comparison window was dropped.
func (s Snapshot) compared(section Section) bool {
	_, gap := s.Gaps[section]
	return !gap
}

// searchActivity is impressions plus clicks for every day from start to end;
// a day Google left out counts as empty.
func searchActivity(days []SearchDay, start, end time.Time) []float64 {
	byDay := map[string]float64{}
	for _, d := range days {
		byDay[d.Date] += d.Impressions + d.Clicks
	}
	var out []float64
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		out = append(out, byDay[d.Format(day)])
	}
	return out
}

func leadingEmpty(values []float64) int {
	for i, v := range values {
		if v > 0 {
			return i
		}
	}
	return len(values)
}

func longestEmpty(values []float64) int {
	longest, run := 0, 0
	for _, v := range values {
		if v > 0 {
			run = 0
			continue
		}
		run++
		longest = max(longest, run)
	}
	return longest
}

// gapText is the caption of a card whose earlier number was dropped.
func gapText(first time.Time) string {
	return "Data only from " + first.Format("2 Jan")
}

// gapNote explains under a widget why its source is not compared.
func gapNote(snap Snapshot, section Section) string {
	first, ok := snap.Gaps[section]
	if !ok {
		return ""
	}
	return sectionSources[section] + " has data only from " + first.Format("2 Jan 2006") + " in " +
		rangeText(snap.Period.PrevStart, snap.Period.PrevEnd) + ", so these numbers are not compared with that period."
}
