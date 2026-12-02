package sitereport

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

// Highlight is one data-backed takeaway shown at the top of the report. Every
// highlight comes from a number in the snapshot; none is generic advice.
type Highlight struct {
	Tone   string // "up", "down", "flat" or "warn" (a problem, not a drop)
	Title  string
	Detail string
	Anchor string
	// Group is where the Summary lists it: overview, improved, declined or next.
	Group string
}

// Highlights lists the period's main movements, strongest signals first.
func Highlights(s Snapshot) []Highlight { return highlights(s, false) }

// highlights lists the takeaways. With inWhy, the clicks total and position
// are left out when the Why clicks block carries them.
func highlights(s Snapshot, inWhy bool) []Highlight {
	var out []Highlight
	period := s.Period.BaseWas()
	if a := s.Analytics; a != nil && len(a.LeadActions) > 0 {
		action := a.LeadActions[0]
		out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("%s recorded %d times", action.Name, action.Count), Detail: "Configured lead action in Uplumo Analytics.", Anchor: "analytics"})
	}
	out = append(out, siteHighlights(s.Site, period, s.Gaps[SectionTraffic])...)
	// When clicks changed, "Why clicks fell/grew" carries the clicks total and position.
	_, _, explained := clicksChanged(s)
	explained = explained && inWhy
	if q := s.Search; q != nil {
		if !explained && q.HasPrevious && q.Previous.Clicks > 0 {
			out = append(out, changeHighlight("Search clicks", q.Current.Clicks, q.Previous.Clicks, period, "search"))
		} else if !explained && q.Current.Clicks > 0 {
			out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("%s clicks from Google Search", Number(q.Current.Clicks)), Detail: fmt.Sprintf("From %s impressions.", Number(q.Current.Impressions)), Anchor: "search"})
		}
		if !explained && q.HasPrevious && q.Previous.Position > 0 && q.Current.Position > 0 && math.Abs(q.Current.Position-q.Previous.Position) >= 0.5 {
			tone, verb := "up", "improved"
			if q.Current.Position > q.Previous.Position {
				tone, verb = "down", "dropped"
			}
			out = append(out, Highlight{Tone: tone, Title: "Average position " + verb, Detail: fmt.Sprintf("From %s to %s in Google Search.", Position(q.Previous.Position), Position(q.Current.Position)), Anchor: "search"})
		}
	}
	if a := s.AI; a != nil {
		h := Highlight{Tone: "flat", Title: fmt.Sprintf("Cited in %d of %d tracked AI answers", a.Cited, a.Answered), Detail: "Latest saved AI visibility check.", Anchor: "ai-visibility"}
		if rivals := aiRivals(a, 1); len(rivals.Rows) > 0 {
			h.Detail = fmt.Sprintf("AI cites %s most often instead (%s answers).", rivals.Rows[0].Cells[0].Text, rivals.Rows[0].Cells[1].Text)
		}
		out = append(out, h)
	}
	if l := s.Local; l != nil && l.Check != nil && l.Check.MapsAvailable() && l.Check.YourRank > 0 {
		out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("Google Maps position %d", l.Check.YourRank), Detail: l.Check.SearchTerm, Anchor: "local-visibility"})
	}
	if r := s.Rankings; r != nil {
		out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("%d of %d keywords in the top 10", r.Top10, r.Total), Detail: fmt.Sprintf("%d in the top 3.", r.Top3), Anchor: "rankings"})
		if r.Improved+r.Declined > 0 {
			tone := "flat"
			if r.Improved > r.Declined {
				tone = "up"
			} else if r.Declined > r.Improved {
				tone = "down"
			}
			out = append(out, Highlight{Tone: tone, Title: fmt.Sprintf("%d %s moved up, %d moved down", r.Improved, plural(r.Improved, "keyword", "keywords"), r.Declined), Anchor: "rankings"})
		}
	}
	if a := s.Audit; a != nil {
		critical := 0
		for _, issue := range a.Issues {
			if issue.Severity == "critical" {
				critical++
			}
		}
		if critical > 0 {
			out = append(out, Highlight{Tone: "warn", Title: fmt.Sprintf("%d critical %s to fix", critical, plural(critical, "issue", "issues")), Detail: fmt.Sprintf("Found on %s of %s crawled pages.", Number(float64(a.Critical)), Number(float64(a.PagesCrawled))), Anchor: "audit"})
		} else {
			out = append(out, Highlight{Tone: "up", Title: "No critical site issues", Detail: fmt.Sprintf("Across %s crawled pages.", Number(float64(a.PagesCrawled))), Anchor: "audit"})
		}
	}
	if b := s.Backlinks; b != nil && b.NewReferringDomains != nil && b.LostReferringDomains != nil && *b.NewReferringDomains+*b.LostReferringDomains > 0 {
		tone := "flat"
		switch {
		case *b.NewReferringDomains > *b.LostReferringDomains:
			tone = "up"
		case *b.NewReferringDomains < *b.LostReferringDomains:
			tone = "down"
		}
		out = append(out, Highlight{Tone: tone, Title: fmt.Sprintf("%d new linking %s", *b.NewReferringDomains, plural(int(*b.NewReferringDomains), "site", "sites")), Detail: fmt.Sprintf("%d lost.", *b.LostReferringDomains), Anchor: "backlinks"})
	}
	return out
}

func changeHighlight(label string, current, previous float64, period, anchor string) Highlight {
	h := Highlight{Tone: "flat", Title: label + " held steady", Anchor: anchor,
		Detail: fmt.Sprintf("%s vs %s in %s.", Number(current), Number(previous), period)}
	if previous < minCompareBase {
		// A percent from a handful would mislead: say the numbers.
		switch {
		case current > previous:
			h.Tone, h.Title = "up", fmt.Sprintf("%s: %s", label, arrow(previous, current))
		case current < previous:
			h.Tone, h.Title = "down", fmt.Sprintf("%s: %s", label, arrow(previous, current))
		}
		h.Detail = fmt.Sprintf("Compared with %s. The earlier number is small, so no percentage is shown.", period)
		return h
	}
	change := (current - previous) / previous * 100
	switch {
	case change >= 1:
		h.Tone, h.Title = "up", fmt.Sprintf("%s up %s", label, Percent(change))
	case change <= -1:
		h.Tone, h.Title = "down", fmt.Sprintf("%s down %s", label, Percent(-change))
	}
	return h
}

// summary is the report list's preview text: the first note the author
// wrote, else the top highlights.
func summary(s Snapshot, l Layout) string {
	for _, page := range l.Pages {
		for _, w := range page.Widgets {
			if w.Type == WidgetText {
				return truncate(w.Options.Text, 2_000)
			}
		}
	}
	lines := []string{}
	for _, h := range firstN(Highlights(s), 4) {
		lines = append(lines, strings.TrimSpace(h.Title+". "+h.Detail))
	}
	if len(lines) == 0 {
		where := s.Project.Domain
		if where == "" {
			where = s.Project.Name
		}
		return "Site report for " + where + "."
	}
	return strings.Join(lines, "\n")
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return strings.TrimSpace(string(r[:n-1])) + "…"
}

func sumImpressions(rows []Opportunity) float64 {
	total := 0.0
	for _, r := range rows {
		total += r.Impressions
	}
	return total
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Number formats a count with thousands separators: 12,345.
func Number(v float64) string {
	n := int64(math.Round(v))
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return sign + s
}

// Compact formats large counts for tiles: 12.3K, 4.5M.
func Compact(v float64) string {
	abs := math.Abs(v)
	switch {
	case abs >= 1_000_000:
		return trimZero(fmt.Sprintf("%.1f", v/1_000_000)) + "M"
	case abs >= 10_000:
		return trimZero(fmt.Sprintf("%.1f", v/1_000)) + "K"
	}
	return Number(v)
}

// Percent formats a percentage with one decimal under 10: 4.5%, 23%.
func Percent(v float64) string {
	if math.Abs(v) < 10 {
		return trimZero(fmt.Sprintf("%.1f", v)) + "%"
	}
	return Number(v) + "%"
}

// Position formats an average ranking position: 12.3.
func Position(v float64) string { return trimZero(fmt.Sprintf("%.1f", v)) }

func trimZero(s string) string { return strings.TrimSuffix(s, ".0") }

// siteHighlights reads Google Analytics for the whole site: visitor change,
// low-quality growth and an unusual busiest day with the channel behind it.
// dataFrom is the first day of a comparison window whose data starts late
// (see markGaps), else zero.
func siteHighlights(t *SiteTraffic, period string, dataFrom time.Time) []Highlight {
	if t == nil {
		return nil
	}
	var out []Highlight
	users, prevUsers := deref(t.Totals["totalUsers"]), deref(t.PrevTotals["totalUsers"])
	if prevUsers > 0 {
		out = append(out, changeHighlight("Website visitors", users, prevUsers, period, "traffic"))
	} else if users > 0 {
		detail := "No visits were recorded in the comparison window."
		if !dataFrom.IsZero() {
			detail = "Google Analytics data in the comparison dates starts on " + dataFrom.Format("2 Jan 2006") + ", so visitors are not compared."
		}
		out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("%s website visitors", Number(users)), Detail: detail, Anchor: "traffic"})
	}
	visits, prevVisits := deref(t.Totals["sessions"]), deref(t.PrevTotals["sessions"])
	length, prevLength := deref(t.Totals["averageSessionDuration"]), deref(t.PrevTotals["averageSessionDuration"])
	if prevVisits >= minCompareBase && visits >= prevVisits*1.5 && prevLength > 0 && length <= prevLength/2 {
		out = append(out, Highlight{Tone: "warn", Title: "Visits grew, but each visit got much shorter",
			Detail: fmt.Sprintf("Average visit fell from %s to %s: much of the new traffic is likely bots or people who did not find what they wanted.", duration(prevLength), duration(length)), Anchor: "traffic"})
	}
	if h, ok := spikeHighlight(t); ok {
		out = append(out, h)
	}
	if events := deref(t.Totals["keyEvents"]); events > 0 {
		out = append(out, Highlight{Tone: "flat", Title: fmt.Sprintf("%s key events", Number(events)), Detail: "Sign-ups, leads or sales marked in Google Analytics.", Anchor: "traffic"})
	}
	return out
}

// spikeHighlight names a day with 20+ visits and three times a usual day,
// and the channel that brought most of them. When 80% of that channel's
// visits left at once, it says they look like bots.
func spikeHighlight(t *SiteTraffic) (Highlight, bool) {
	type dayTotal struct {
		date     string
		sessions float64
	}
	byDay := map[string]float64{}
	for _, row := range t.ChannelTrend {
		byDay[rowText(row, "date")] += deref(rowNumber(row, "sessions"))
	}
	var days []dayTotal
	for d, err := parseDay(t.Range.Current.StartDate); err == nil && d.Format(day) <= t.Range.Current.EndDate; d = d.AddDate(0, 0, 1) {
		key := d.Format("20060102")
		days = append(days, dayTotal{key, byDay[key]})
	}
	if len(days) < 7 {
		return Highlight{}, false
	}
	values := make([]float64, len(days))
	peak := days[0]
	for i, d := range days {
		values[i] = d.sessions
		if d.sessions > peak.sessions {
			peak = d
		}
	}
	slices.Sort(values)
	usual := values[len(values)/2]
	if len(values)%2 == 0 {
		usual = (values[len(values)/2-1] + values[len(values)/2]) / 2
	}
	if peak.sessions < minCompareBase || peak.sessions < 3*math.Max(usual, 1) {
		return Highlight{}, false
	}
	var top map[string]any
	for _, row := range t.ChannelTrend {
		if rowText(row, "date") == peak.date && (top == nil || deref(rowNumber(row, "sessions")) > deref(rowNumber(top, "sessions"))) {
			top = row
		}
	}
	date, _ := time.Parse("20060102", peak.date)
	h := Highlight{Tone: "flat", Anchor: "traffic",
		Title: fmt.Sprintf("%s had %s visits, about %.0f× a usual day", date.Format("2 Jan"), Number(peak.sessions), peak.sessions/math.Max(usual, 1))}
	if visits := deref(rowNumber(top, "sessions")); visits > 0 {
		channel := rowText(top, "sessionDefaultChannelGroup")
		bounce := 1 - deref(rowNumber(top, "engagedSessions"))/visits
		h.Detail = fmt.Sprintf("%s of them came from %s.", Number(visits), channel)
		if bounce >= 0.8 {
			h.Tone = "warn"
			h.Detail = fmt.Sprintf("%s of them came from %s and %s left at once: they look like bots, not real visitors.", Number(visits), channel, Percent(bounce*100))
		}
	}
	return h, true
}
