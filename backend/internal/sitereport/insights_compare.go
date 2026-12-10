package sitereport

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// Groups of takeaways in the "What happened" widget.
const (
	groupOverview = "overview"
	groupImproved = "improved"
	groupDeclined = "declined"
	groupNext     = "next"
)

// maxInsightLines keeps each group short enough to read in one glance.
const maxInsightLines = 12

// lineGroup is a titled list of takeaways.
type lineGroup struct {
	Title string
	Lines []Highlight
}

// InsightSet is what the numbers say, sorted for a client: what stayed
// stable, what improved, what declined and what to do next. Every line is
// computed from the snapshot; none is generic advice.
type InsightSet struct {
	Overview, Improved, Declined, Next []Highlight
	// Why answers "why did it fall": what moved between the two windows.
	Why []lineGroup
}

// Insights groups the snapshot's takeaways.
func Insights(s Snapshot) InsightSet {
	var set InsightSet
	add := func(h Highlight) {
		switch h.Group {
		case groupImproved:
			set.Improved = append(set.Improved, h)
		case groupDeclined:
			set.Declined = append(set.Declined, h)
		case groupNext:
			set.Next = append(set.Next, h)
		default:
			set.Overview = append(set.Overview, h)
		}
	}
	for _, h := range highlights(s, true) {
		switch h.Tone {
		case "up":
			h.Group = groupImproved
		case "down", "warn":
			h.Group = groupDeclined
		}
		add(h)
	}
	for _, h := range movementHighlights(s) {
		add(h)
	}
	for _, h := range nextSteps(s) {
		h.Group = groupNext
		add(h)
	}
	set.Why = append(whyClicks(s), whyVisits(s)...)
	set.Overview = firstN(set.Overview, maxInsightLines)
	set.Improved = firstN(set.Improved, maxInsightLines)
	set.Declined = firstN(set.Declined, maxInsightLines)
	set.Next = firstN(set.Next, maxInsightLines)
	return set
}

// groups are the non-empty groups in reading order.
func (i InsightSet) groups() []lineGroup {
	var out []lineGroup
	all := []lineGroup{{"At a glance", i.Overview}, {"Improved", i.Improved}, {"Declined", i.Declined}}
	all = append(all, i.Why...)
	all = append(all, lineGroup{"Next steps", i.Next})
	for _, g := range all {
		if len(g.Lines) > 0 {
			out = append(out, g)
		}
	}
	return out
}

// winGroups is the wins block: everything that improved, nothing else.
func winGroups(s Snapshot) []lineGroup {
	if wins := Insights(s).Improved; len(wins) > 0 {
		return []lineGroup{{Lines: wins}}
	}
	return nil
}

// changeText says how a number moved: "up 40%" when the earlier value is a
// big enough base for a percent, else only the numbers.
func changeText(before, after float64) string {
	if before >= minCompareBase && before != after {
		if after > before {
			return "up " + Percent((after-before)/before*100)
		}
		return "down " + Percent((before-after)/before*100)
	}
	return ""
}

// arrow is "12 → 40".
func arrow(before, after float64) string { return Number(before) + " → " + Number(after) }

func withChange(before, after float64, unit string) string {
	text := strings.TrimSpace(arrow(before, after) + " " + unit)
	if c := changeText(before, after); c != "" {
		text += " (" + c + ")"
	}
	return text
}

func clickMoves(rows []Change, label func(string) string) string {
	parts := make([]string, 0, 3)
	for _, c := range firstN(rows, 3) {
		parts = append(parts, fmt.Sprintf("%s %s", label(c.Key), arrow(c.PrevClicks, c.Clicks)))
	}
	return strings.Join(parts, "; ") + " clicks."
}

func quoted(s string) string { return "“" + s + "”" }

// movementHighlights compares this period with the comparison window: the
// biggest gains and losses of every source that has both sides.
func movementHighlights(s Snapshot) []Highlight {
	var out []Highlight
	add := func(group, tone, title, detail, anchor string) {
		out = append(out, Highlight{Group: group, Tone: tone, Title: title, Detail: detail, Anchor: anchor})
	}
	_, _, clicksWhy := clicksChanged(s)
	clicksFell := clicksWhy && s.Search.Current.Clicks < s.Search.Previous.Clicks
	_, _, visitsWhy := visitsFell(s)
	if q := s.Search; q != nil && q.HasPrevious {
		if len(q.Gains) > 0 {
			add(groupImproved, "up", "Searches that brought the most extra clicks", clickMoves(q.Gains, quoted), "search")
		}
		if len(q.PageGains) > 0 {
			add(groupImproved, "up", "Pages that gained the most clicks", clickMoves(q.PageGains, shortURL), "search")
		}
		// When clicks fell, the losers are listed under "Why clicks fell".
		if len(q.Losses) > 0 && !clicksFell {
			add(groupDeclined, "down", "Searches that lost the most clicks", clickMoves(q.Losses, quoted), "search")
		}
		if len(q.PageLosses) > 0 && !clicksFell {
			add(groupDeclined, "down", "Pages that lost the most clicks", clickMoves(q.PageLosses, shortURL), "search")
		}
		var grew []Change
		for _, c := range q.Countries {
			if c.Prev != nil && c.Clicks-c.Prev.Clicks >= 1 {
				grew = append(grew, Change{Key: countryName(c.Key), Clicks: c.Clicks, PrevClicks: c.Prev.Clicks})
			}
		}
		slices.SortFunc(grew, func(a, b Change) int { return cmp.Compare(b.Clicks-b.PrevClicks, a.Clicks-a.PrevClicks) })
		if len(grew) > 0 {
			add(groupImproved, "up", "Countries sending more clicks", clickMoves(grew, func(k string) string { return k }), "search")
		}
	}
	// Channel and landing page moves need an earlier window with visits;
	// against none every row would look like growth from 0.
	if t := s.Site; t != nil && s.compared(SectionTraffic) && deref(t.PrevTotals["sessions"]) > 0 {
		gain, loss := biggestMoves(t.Channels, t.PrevChannels, "sessionDefaultChannelGroup", "sessions", false)
		if gain.key != "" {
			add(groupImproved, "up", gain.key+" brought the most extra visits", withChange(gain.before, gain.after, "visits"), "traffic")
		}
		if loss.key != "" && !visitsWhy {
			add(groupDeclined, "down", loss.key+" lost the most visits", withChange(loss.before, loss.after, "visits"), "traffic")
		}
		gain, loss = biggestMoves(t.LandingPages, t.PrevLandingPages, "landingPage", "sessions", true)
		if gain.key != "" {
			add(groupImproved, "up", "Landing page that grew most: "+gain.key, withChange(gain.before, gain.after, "visits"), "traffic")
		}
		if loss.key != "" && !visitsWhy {
			add(groupDeclined, "down", "Landing page that dropped most: "+loss.key, withChange(loss.before, loss.after, "visits"), "traffic")
		}
	}
	if a := s.Analytics; a != nil && a.PreviousVisitors > 0 {
		tone, group := "flat", groupOverview
		switch {
		case a.Visitors > a.PreviousVisitors:
			tone, group = "up", groupImproved
		case a.Visitors < a.PreviousVisitors:
			tone, group = "down", groupDeclined
		}
		add(group, tone, "Uplumo Analytics visitors: "+withChange(float64(a.PreviousVisitors), float64(a.Visitors), ""), "Each day's visitors added up, "+s.Period.CompareText()+".", "analytics")
		if a.PreviousLeadVisitors > 0 || a.LeadVisitors > 0 {
			group, tone = groupOverview, "flat"
			switch {
			case a.LeadVisitors > a.PreviousLeadVisitors:
				group, tone = groupImproved, "up"
			case a.LeadVisitors < a.PreviousLeadVisitors:
				group, tone = groupDeclined, "down"
			}
			add(group, tone, "Visitors who took a lead action: "+withChange(float64(a.PreviousLeadVisitors), float64(a.LeadVisitors), ""), "Lead actions you chose in Uplumo Analytics.", "analytics")
		}
	}
	if r := s.Rankings; r != nil {
		entered, left := rankEntries(r)
		if len(entered) > 0 {
			add(groupImproved, "up", fmt.Sprintf("%d %s entered the top 10", len(entered), plural(len(entered), "keyword", "keywords")), strings.Join(firstN(entered, 4), "; ")+". Compared with the previous saved check.", "rankings")
		}
		if len(left) > 0 {
			add(groupDeclined, "down", fmt.Sprintf("%d %s left the top 10", len(left), plural(len(left), "keyword", "keywords")), strings.Join(firstN(left, 4), "; ")+". Compared with the previous saved check.", "rankings")
		}
	}
	if a := s.Audit; a != nil && a.Previous != nil {
		fixed, added := auditChanges(a)
		when := a.Previous.CompletedAt.Format("2 Jan 2006")
		if len(fixed) > 0 {
			add(groupImproved, "up", fmt.Sprintf("%d site %s fixed since the audit on %s", len(fixed), plural(len(fixed), "issue", "issues"), when), strings.Join(firstN(fixed, 4), ", ")+".", "audit")
		}
		if len(added) > 0 {
			add(groupDeclined, "down", fmt.Sprintf("%d new site %s since the audit on %s", len(added), plural(len(added), "issue", "issues"), when), strings.Join(firstN(added, 4), ", ")+".", "audit")
		}
	}
	if b := s.Backlinks; b != nil && b.Previous != nil && b.ReferringDomains != nil && b.Previous.ReferringDomains != nil {
		before, after := float64(*b.Previous.ReferringDomains), float64(*b.ReferringDomains)
		detail := "Since the snapshot of " + b.Previous.CapturedAt.Format("2 Jan 2006") + "."
		switch {
		case after > before:
			add(groupImproved, "up", "Linking websites: "+withChange(before, after, ""), detail, "backlinks")
		case after < before:
			add(groupDeclined, "down", "Linking websites: "+withChange(before, after, ""), detail, "backlinks")
		}
	}
	if a := s.AI; a != nil && a.Previous != nil && a.Previous.Answered > 0 && a.Answered > 0 {
		before, after := float64(a.Previous.Cited)/float64(a.Previous.Answered), float64(a.Cited)/float64(a.Answered)
		title := fmt.Sprintf("Cited in %d of %d AI answers, was %d of %d", a.Cited, a.Answered, a.Previous.Cited, a.Previous.Answered)
		detail := "Compared with the previous check" + onDate(a.Previous.CheckedAt) + "."
		switch {
		case after > before:
			add(groupImproved, "up", title, detail, "ai-visibility")
		case after < before:
			add(groupDeclined, "down", title, detail, "ai-visibility")
		}
	}
	return out
}

type move struct {
	key           string
	before, after float64
}

// biggestMoves returns the row whose number rose most and the one that fell
// most between two windows. A row missing from one side counts as 0 there,
// so both lists must be complete for the keys they share: channels are all
// channels, and earlier landing pages are read for exactly the listed pages.
func biggestMoves(now, before []map[string]any, keyField, metric string, skipUnknown bool) (gain, loss move) {
	was := map[string]float64{}
	for _, row := range before {
		was[rowText(row, keyField)] = deref(rowNumber(row, metric))
	}
	seen := map[string]bool{}
	consider := func(key string, b, a float64) {
		if skipUnknown && unknownValue(key) {
			return
		}
		seen[key] = true
		if d := a - b; d >= 1 && d > gain.after-gain.before {
			gain = move{key, b, a}
		} else if d <= -1 && d < loss.after-loss.before {
			loss = move{key, b, a}
		}
	}
	for _, row := range now {
		key := rowText(row, keyField)
		consider(key, was[key], deref(rowNumber(row, metric)))
	}
	for key, b := range was {
		if !seen[key] {
			consider(key, b, 0)
		}
	}
	return gain, loss
}

// rankEntries lists keywords that entered or left the top 10 since the
// previous saved check, as "keyword #5 → #2" text.
func rankEntries(r *Rankings) (entered, left []string) {
	pos := func(p *int) string {
		if p == nil {
			return "unranked"
		}
		return fmt.Sprintf("#%d", *p)
	}
	for _, row := range r.Rows {
		if !row.PreviousChecked {
			continue // no earlier check: entering the top 10 is not known
		}
		wasTop := row.Previous != nil && *row.Previous <= 10
		isTop := row.Position != nil && *row.Position <= 10
		text := fmt.Sprintf("%s %s → %s", row.Keyword, pos(row.Previous), pos(row.Position))
		switch {
		case isTop && !wasTop:
			entered = append(entered, text)
		case wasTop && !isTop:
			left = append(left, text)
		}
	}
	return entered, left
}

// auditChanges lists the issue types the earlier audit had and this one does
// not (fixed), and the reverse (new), by readable name.
func auditChanges(a *Audit) (fixed, added []string) {
	has := func(issues []Issue, typ string) bool {
		return slices.ContainsFunc(issues, func(i Issue) bool { return i.Type == typ })
	}
	for _, i := range a.Previous.Issues {
		if !has(a.Issues, i.Type) {
			fixed = append(fixed, issueLabel(i.Type))
		}
	}
	for _, i := range a.Issues {
		if !has(a.Previous.Issues, i.Type) {
			added = append(added, issueLabel(i.Type))
		}
	}
	return fixed, added
}

// nextSteps are actions the numbers point to. Each names the page, search or
// channel it is about; with nothing to point at, there is no step.
func nextSteps(s Snapshot) []Highlight {
	var out []Highlight
	if q := s.Search; q != nil {
		if n := len(q.Opportunities); n > 0 {
			top := slices.MaxFunc(q.Opportunities, func(a, b Opportunity) int { return cmp.Compare(a.Impressions, b.Impressions) })
			out = append(out, Highlight{Tone: "flat", Anchor: "opportunities",
				Title:  fmt.Sprintf("%d %s rank %.0f to %.0f with %s impressions: improve %s", n, plural(n, "search", "searches"), gsc.StrikingMinPosition, gsc.StrikingMaxPosition, Number(sumImpressions(q.Opportunities)), shortURL(top.Page)),
				Detail: fmt.Sprintf("%s is at position %s with %s impressions; moving up a few places brings the most new clicks.", quoted(top.Query), Position(top.Position), Number(top.Impressions))})
		}
		if len(q.PageLosses) > 0 {
			c := q.PageLosses[0]
			out = append(out, Highlight{Tone: "flat", Anchor: "search", Title: "Check " + shortURL(c.Key) + ": it lost the most clicks",
				Detail: fmt.Sprintf("%s clicks, down from %s.", Number(c.Clicks), Number(c.PrevClicks))})
		}
	}
	if t := s.Site; t != nil && s.compared(SectionTraffic) && deref(t.PrevTotals["sessions"]) > 0 {
		if _, loss := biggestMoves(t.Channels, t.PrevChannels, "sessionDefaultChannelGroup", "sessions", false); loss.key != "" {
			out = append(out, Highlight{Tone: "flat", Anchor: "traffic", Title: "Find out why " + loss.key + " visits fell",
				Detail: withChange(loss.before, loss.after, "visits") + "."})
		}
	}
	if r := s.Rankings; r != nil {
		if _, left := rankEntries(r); len(left) > 0 {
			out = append(out, Highlight{Tone: "flat", Anchor: "rankings", Title: "Win back the keywords that left the top 10", Detail: strings.Join(firstN(left, 3), "; ") + "."})
		}
	}
	if a := s.Audit; a != nil {
		if i := slices.IndexFunc(a.Issues, func(i Issue) bool { return i.Severity == "critical" }); i >= 0 {
			issue := a.Issues[i]
			out = append(out, Highlight{Tone: "flat", Anchor: "audit", Title: fmt.Sprintf("Fix %s: found on %d %s", strings.ToLower(issueLabel(issue.Type)), issue.Pages, plural(issue.Pages, "page", "pages")),
				Detail: "The most widespread critical issue in the latest audit."})
		}
	}
	return out
}
