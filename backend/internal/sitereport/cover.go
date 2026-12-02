package sitereport

import (
	"fmt"
	"strings"
)

// maxScorecard is how many headline numbers the cover shows.
const maxScorecard = 4

// countTile is a headline count with its value in the comparison window.
func countTile(label string, now, before float64, hasBefore, changes bool) kpiView {
	k := kpiView{Label: label, Value: Number(now)}
	if changes && hasBefore {
		k.Before = Number(before)
		k.Badge = countDelta(now, before)
	}
	return k
}

// tile is one headline number with its value in the comparison window.
type tile struct {
	Label       string
	Now, Before float64
	HasBefore   bool
	// Gap names the day the source's data starts when the comparison
	// window is only partly covered (see markGaps).
	Gap string
}

// tiles are the headline numbers the report has data for: Google clicks,
// website visitors, lead actions and keywords in the top 10. A number whose
// source has no data is left out.
func tiles(s Snapshot) []tile {
	var out []tile
	if q := s.Search; q != nil {
		out = append(out, tile{"Clicks from Google", q.Current.Clicks, q.Previous.Clicks, q.HasPrevious, gapCaption(s, SectionSearch)})
	}
	if t := s.Site; t != nil && t.Totals["totalUsers"] != nil {
		before := deref(t.PrevTotals["totalUsers"])
		out = append(out, tile{"Website visitors", deref(t.Totals["totalUsers"]), before, before > 0, gapCaption(s, SectionTraffic)})
	}
	switch a, t := s.Analytics, s.Site; {
	case a != nil && a.LeadsConfigured:
		out = append(out, tile{"Visitors who took a lead action", float64(a.LeadVisitors), float64(a.PreviousLeadVisitors), a.PreviousVisitors > 0, gapCaption(s, SectionAnalytics)})
	case t != nil && t.Totals["keyEvents"] != nil && (deref(t.Totals["keyEvents"]) > 0 || deref(t.PrevTotals["keyEvents"]) > 0):
		before := deref(t.PrevTotals["keyEvents"])
		out = append(out, tile{"Key events", deref(t.Totals["keyEvents"]), before, deref(t.PrevTotals["sessions"]) > 0, gapCaption(s, SectionTraffic)})
	}
	if r := s.Rankings; r != nil && r.Total > 0 {
		before, hasEarlier := 0, false
		for _, row := range r.Rows {
			if row.Previous != nil {
				hasEarlier = true
				if *row.Previous <= 10 {
					before++
				}
			}
		}
		out = append(out, tile{"Keywords in the top 10", float64(r.Top10), float64(before), hasEarlier, ""})
	}
	return firstN(out, maxScorecard)
}

// scorecard is the cover's headline numbers.
func scorecard(s Snapshot, changes bool) []kpiView {
	var out []kpiView
	for _, t := range tiles(s) {
		k := countTile(t.Label, t.Now, t.Before, t.HasBefore, changes)
		if changes {
			k.Gap = t.Gap
		}
		out = append(out, k)
	}
	return out
}

// sentence writes a tile for an email: "Website visitors: 372, up 765% from
// 43". A percent only with a base big enough to mean something.
func (t tile) sentence() string {
	text := t.Label + ": " + Number(t.Now)
	if !t.HasBefore {
		return text
	}
	was := Number(t.Before)
	switch {
	case t.Now == t.Before:
		return text + ", the same as before"
	case t.Before >= minCompareBase && t.Now > t.Before:
		return text + ", up " + Percent((t.Now-t.Before)/t.Before*100) + " from " + was
	case t.Before >= minCompareBase:
		return text + ", down " + Percent((t.Before-t.Now)/t.Before*100) + " from " + was
	case t.Now > t.Before:
		return text + ", up from " + was
	}
	return text + ", down from " + was
}

// headlines are the cover's first three numbers as plain sentences.
func headlines(s Snapshot) []string {
	var out []string
	for _, t := range firstN(tiles(s), 3) {
		out = append(out, t.sentence())
	}
	return out
}

// moveWord says how a number moved in a sentence: a percent only when the
// earlier number is a big enough base.
func moveWord(before, after float64) string {
	switch {
	case before >= minCompareBase && after > before:
		return "rose " + Percent((after-before)/before*100)
	case before >= minCompareBase && after < before:
		return "fell " + Percent((before-after)/before*100)
	case before >= minCompareBase:
		return "held steady"
	case after == before:
		return "stayed at " + Number(after)
	}
	return "went from " + Number(before) + " to " + Number(after)
}

// takeaway is the one sentence under a page's title: the first of its
// widgets' sources with something true to say. It is empty when nothing is.
func takeaway(page LayoutPage, s Snapshot, changes bool) string {
	var seen []Section
	for _, w := range page.Widgets {
		section := widgetSources[w.Type]
		if section == "" {
			continue
		}
		dup := false
		for _, x := range seen {
			dup = dup || x == section
		}
		if dup {
			continue
		}
		seen = append(seen, section)
		if text := sectionTakeaway(section, s, changes); text != "" {
			return text
		}
	}
	return ""
}

func sectionTakeaway(section Section, s Snapshot, changes bool) string {
	switch section {
	case SectionSearch:
		q := s.Search
		if q == nil || q.Current.Clicks == 0 && q.Previous.Clicks == 0 {
			return ""
		}
		if !changes || !q.HasPrevious {
			return fmt.Sprintf("Google Search sent %s clicks.", Number(q.Current.Clicks))
		}
		text := "Clicks from Google " + moveWord(q.Previous.Clicks, q.Current.Clicks)
		switch {
		case q.Current.Clicks > q.Previous.Clicks && len(q.PageGains) > 0:
			text += ", most from " + shortURL(q.PageGains[0].Key)
		case q.Current.Clicks < q.Previous.Clicks && len(q.PageLosses) > 0:
			text += ", mostly on " + shortURL(q.PageLosses[0].Key)
		}
		return text + "."
	case SectionTraffic:
		t := s.Site
		if t == nil || t.Totals["totalUsers"] == nil {
			return ""
		}
		now, before := deref(t.Totals["totalUsers"]), deref(t.PrevTotals["totalUsers"])
		if !changes || before == 0 {
			return fmt.Sprintf("%s people visited the website.", Number(now))
		}
		text := "Website visitors " + moveWord(before, now)
		if gain, loss := biggestMoves(t.Channels, t.PrevChannels, "sessionDefaultChannelGroup", "sessions", false); now > before && gain.key != "" {
			text += ", most of the growth from " + gain.key
		} else if now < before && loss.key != "" {
			text += ", most of the drop from " + loss.key
		}
		return text + "."
	case SectionAnalytics:
		a := s.Analytics
		if a == nil {
			return ""
		}
		if !changes || a.PreviousVisitors == 0 {
			return fmt.Sprintf("Uplumo Analytics counted %s visitors.", Number(float64(a.Visitors)))
		}
		return "Uplumo Analytics visitors " + moveWord(float64(a.PreviousVisitors), float64(a.Visitors)) + "."
	case SectionRankings, SectionCompetitors:
		r := s.Rankings
		if r == nil || r.Total == 0 {
			return ""
		}
		text := fmt.Sprintf("%d of %d tracked keywords are in the top 10", r.Top10, r.Total)
		if changes && r.Improved+r.Declined > 0 {
			text += fmt.Sprintf("; %d moved up and %d moved down since the previous check", r.Improved, r.Declined)
		}
		return text + "."
	case SectionAI:
		a := s.AI
		if a == nil || a.Answered == 0 {
			return ""
		}
		text := fmt.Sprintf("AI answers cited the website in %d of %d checks", a.Cited, a.Answered)
		if p := a.Previous; changes && p != nil && p.Answered > 0 {
			text += fmt.Sprintf(", was %d of %d at the previous check", p.Cited, p.Answered)
		}
		return text + "."
	case SectionAudit:
		a := s.Audit
		if a == nil {
			return ""
		}
		if a.Previous != nil && changes {
			fixed, added := auditChanges(a)
			return fmt.Sprintf("%d site %s fixed and %d new since the audit on %s.", len(fixed), plural(len(fixed), "issue", "issues"), len(added), a.Previous.CompletedAt.Format("2 Jan 2006"))
		}
		if a.Critical > 0 {
			return fmt.Sprintf("%s pages have critical issues.", Number(float64(a.Critical)))
		}
		return ""
	case SectionBacklinks:
		b := s.Backlinks
		if b == nil || b.ReferringDomains == nil {
			return ""
		}
		text := fmt.Sprintf("%s websites link to the site", Number(float64(*b.ReferringDomains)))
		if p := b.Previous; changes && p != nil && p.ReferringDomains != nil {
			text += fmt.Sprintf(", was %s on %s", Number(float64(*p.ReferringDomains)), p.CapturedAt.Format("2 Jan 2006"))
		}
		return strings.TrimSpace(text) + "."
	}
	return ""
}

// gapCaption is a tile's caption when its source's comparison window is only
// partly covered, else empty.
func gapCaption(s Snapshot, section Section) string {
	if first, ok := s.Gaps[section]; ok {
		return gapText(first)
	}
	return ""
}
