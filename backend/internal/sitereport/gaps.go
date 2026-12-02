package sitereport

import "time"

// A source whose data starts part way through the comparison window (for
// example Google Analytics added on 27 Oct) has an earlier number that
// covers only a few days. Compared with a full period it looks like huge
// growth, so the report treats that window as not comparable: it drops the
// earlier numbers of that source and says from which day its data starts.

// markGaps finds, for Search Console and Google Analytics, the first day the
// comparison window has data on. When that day is after the window starts,
// the source's earlier numbers are removed from the snapshot (on copies, as
// the loaded values are shared through the cache) and the day is recorded
// in snap.Gaps.
func markGaps(snap *Snapshot) {
	p := snap.Period
	if q := snap.Search; q != nil && q.HasPrevious {
		if first, ok := firstSearchDay(q.PrevDaily); ok && first.After(p.PrevStart) {
			c := *q
			c.HasPrevious = false
			c.Previous, c.PrevDaily = Totals{}, nil
			c.Gains, c.Losses, c.PageGains, c.PageLosses = nil, nil, nil, nil
			snap.Search = &c
			snap.setGap(SectionSearch, first)
		}
	}
	if t := snap.Site; t != nil {
		if first, ok := firstVisitDay(t.PrevChannelTrend); ok && first.After(p.PrevStart) {
			c := *t
			c.PrevTotals = map[string]*float64{}
			c.PrevAudience, c.PrevChannels, c.PrevChannelTrend, c.PrevLandingPages = nil, nil, nil, nil
			snap.Site = &c
			snap.setGap(SectionTraffic, first)
		}
	}
}

func (s *Snapshot) setGap(section Section, first time.Time) {
	if s.Gaps == nil {
		s.Gaps = map[Section]time.Time{}
	}
	s.Gaps[section] = first
}

// firstSearchDay is the first day with impressions; days are ISO dates.
func firstSearchDay(days []SearchDay) (time.Time, bool) {
	for _, d := range days {
		if d.Impressions > 0 || d.Clicks > 0 {
			t, err := time.Parse(day, d.Date)
			return t, err == nil
		}
	}
	return time.Time{}, false
}

// firstVisitDay is the earliest day with visits in Google Analytics rows,
// whose dates are written 20060102.
func firstVisitDay(rows []map[string]any) (time.Time, bool) {
	var first time.Time
	for _, row := range rows {
		if deref(rowNumber(row, "sessions")) <= 0 {
			continue
		}
		t, err := time.Parse("20060102", rowText(row, "date"))
		if err == nil && (first.IsZero() || t.Before(first)) {
			first = t
		}
	}
	return first, !first.IsZero()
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
