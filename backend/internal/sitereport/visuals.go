package sitereport

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"
)

// shareRing draws "n of total" as a ring with the percent in the middle.
func shareRing(n, total int) template.HTML {
	if total <= 0 {
		return ""
	}
	share := float64(n) / float64(total)
	const r = 34.0
	circ := 2 * math.Pi * r
	// #nosec G203 -- built from integers only.
	return template.HTML(fmt.Sprintf(`<svg class="share" viewBox="0 0 80 80" role="img" aria-label="%d of %d"><circle class="track" cx="40" cy="40" r="%.0f"/><circle class="value" cx="40" cy="40" r="%.0f" stroke-dasharray="%.2f %.2f" transform="rotate(-90 40 40)"/></svg>`,
		n, total, r, r, circ*share, circ))
}

// positionTone colours a Google position: page one, close to it, or
// further back.
func positionTone(position float64) string {
	switch {
	case position <= 0:
		return ""
	case position <= 10:
		return "top"
	case position <= 20:
		return "near"
	}
	return "far"
}

type donutView struct {
	Total, Was string
	Badge      Delta
	Slices     []donutSlice
}

type donutSlice struct {
	Label, Value, Share, Class, Was string
	Badge                           Delta
	Dash, Offset                    float64
}

// donutCircumference is 2πr for the donut's r=60 ring.
const donutCircumference = 2 * math.Pi * 60

func channelDonut(t *SiteTraffic, changes bool, edit chartContent) *donutView {
	type part struct {
		name           string
		visits, before float64
	}
	before := channelSessions(t.PrevChannels)
	prevTotal := 0.0
	for _, v := range before {
		prevTotal += v
	}
	var parts []part
	total := 0.0
	for _, row := range t.Channels {
		if v := deref(rowNumber(row, "sessions")); v > 0 {
			name := rowText(row, "sessionDefaultChannelGroup")
			parts = append(parts, part{name, v, before[name]})
			total += v
		}
	}
	if total == 0 {
		return nil
	}
	slices.SortFunc(parts, func(a, b part) int { return cmp.Or(cmp.Compare(b.visits, a.visits), strings.Compare(a.name, b.name)) })
	if len(parts) > 6 {
		other := part{name: "Other"}
		for _, p := range parts[5:] {
			other.visits += p.visits
			other.before += p.before
		}
		parts = append(parts[:5], other)
	}
	comparing := changes && prevTotal > 0
	for i := range parts {
		p := &parts[i]
		now := edit.number("donut/"+p.name, p.name+" visits", p.visits)
		total += now - p.visits
		p.visits = now
		if comparing {
			earlier := edit.number("donut-before/"+p.name, p.name+" visits (comparison)", p.before)
			prevTotal += earlier - p.before
			p.before = earlier
		}
	}
	out := &donutView{Total: Number(total)}
	if comparing {
		out.Was, out.Badge = "was "+Number(prevTotal), countChange(total, prevTotal)
	}
	offset := 0.0
	for i, p := range parts {
		share := 0.0
		if total > 0 {
			share = p.visits / total
		}
		dash := donutCircumference * share
		s := donutSlice{Label: p.name, Value: Number(p.visits), Share: Percent(share * 100), Class: fmt.Sprintf("d%d", i), Dash: dash, Offset: -offset}
		if comparing {
			s.Was, s.Badge = Number(p.before), countChange(p.visits, p.before)
		}
		out.Slices = append(out.Slices, s)
		offset += dash
	}
	return out
}

type splitView struct {
	Label, Share, Class, Was string
	Width                    float64
}

func audienceSplit(t *SiteTraffic, changes bool, edit chartContent) []splitView {
	share := func(rows []map[string]any, key, period string) (newShare, returningShare float64, ok bool) {
		users := map[string]float64{}
		for _, row := range rows {
			users[rowText(row, "newVsReturning")] += deref(rowNumber(row, "activeUsers"))
		}
		total := users["new"] + users["returning"]
		if total == 0 {
			return 0, 0, false
		}
		n := edit.number(key+"/new", "New visitors · "+period, users["new"])
		r := edit.number(key+"/returning", "Returning visitors · "+period, users["returning"])
		if n+r == 0 {
			return 0, 0, true
		}
		return n / (n + r) * 100, r / (n + r) * 100, true
	}
	newNow, returningNow, ok := share(t.Audience, "audience", "This period")
	if !ok {
		return nil
	}
	out := []splitView{
		{Label: "New", Share: Percent(newNow), Class: "d0", Width: newNow},
		{Label: "Returning", Share: Percent(returningNow), Class: "d3", Width: returningNow},
	}
	if changes {
		if newBefore, returningBefore, ok := share(t.PrevAudience, "audience-before", "Comparison"); ok {
			out[0].Was, out[1].Was = Percent(newBefore), Percent(returningBefore)
		}
	}
	return out
}

func siteDailyVisits(rows []map[string]any, start, end string) []float64 {
	byDay := map[string]float64{}
	for _, row := range rows {
		byDay[rowText(row, "date")] += deref(rowNumber(row, "sessions"))
	}
	var out []float64
	for d, err := parseDay(start); err == nil && d.Format(day) <= end; d = d.AddDate(0, 0, 1) {
		out = append(out, byDay[d.Format("20060102")])
	}
	return out
}
