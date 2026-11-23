package sitereport

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"
)

// sparkline draws a small trend under a headline number. It needs two
// days and one non-zero day, or it says nothing.
func sparkline(values []float64) template.HTML {
	if len(values) < 2 || slices.Max(values) <= 0 {
		return ""
	}
	const w, h = 160.0, 40.0
	top := slices.Max(values)
	var line strings.Builder
	for i, v := range values {
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&line, "%s%.1f %.1f ", cmd, float64(i)*w/float64(len(values)-1), h-2-(h-4)*v/top)
	}
	// #nosec G203 -- built from numbers only.
	return template.HTML(fmt.Sprintf(`<svg class="spark" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" aria-hidden="true"><path class="area" d="%sL%.0f %.0f L0 %.0f Z"/><path class="line" d="%s"/></svg>`,
		w, h, line.String(), w, h, h, line.String()))
}

// shareRing draws "n of total" as a ring with the percent in the middle.
func shareRing(n, total int) template.HTML {
	if total <= 0 {
		return ""
	}
	share := float64(n) / float64(total)
	const r = 34.0
	circ := 2 * math.Pi * r
	// #nosec G203 -- built from integers only.
	return template.HTML(fmt.Sprintf(`<svg class="share" viewBox="0 0 80 80" role="img" aria-label="%d of %d"><circle class="track" cx="40" cy="40" r="%.0f"/><circle class="value" cx="40" cy="40" r="%.0f" stroke-dasharray="%.2f %.2f" transform="rotate(-90 40 40)"/><text x="40" y="46" text-anchor="middle">%s</text></svg>`,
		n, total, r, r, circ*share, circ, Percent(share*100)))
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
	Total  string
	Slices []donutSlice
}

type donutSlice struct {
	Label, Value, Share, Class string
	Dash, Offset               float64
}

// donutCircumference is 2πr for the donut's r=60 ring.
const donutCircumference = 2 * math.Pi * 60

// channelDonut splits visits by channel: the five biggest and Other.
func channelDonut(t *SiteTraffic) *donutView {
	type part struct {
		name   string
		visits float64
	}
	var parts []part
	total := 0.0
	for _, row := range t.Channels {
		if v := deref(rowNumber(row, "sessions")); v > 0 {
			parts = append(parts, part{rowText(row, "sessionDefaultChannelGroup"), v})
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
		}
		parts = append(parts[:5], other)
	}
	out := &donutView{Total: Number(total)}
	offset := 0.0
	for i, p := range parts {
		dash := donutCircumference * p.visits / total
		out.Slices = append(out.Slices, donutSlice{Label: p.name, Value: Number(p.visits), Share: Percent(p.visits / total * 100),
			Class: fmt.Sprintf("d%d", i), Dash: dash, Offset: -offset})
		offset += dash
	}
	return out
}

type splitView struct {
	Label, Share, Class string
	Width               float64
}

// audienceSplit is the new vs returning share as one bar.
func audienceSplit(t *SiteTraffic) []splitView {
	users := map[string]float64{}
	for _, row := range t.Audience {
		users[rowText(row, "newVsReturning")] += deref(rowNumber(row, "activeUsers"))
	}
	total := users["new"] + users["returning"]
	if total == 0 {
		return nil
	}
	return []splitView{
		{Label: "New", Share: Percent(users["new"] / total * 100), Class: "d0", Width: users["new"] / total * 100},
		{Label: "Returning", Share: Percent(users["returning"] / total * 100), Class: "d3", Width: users["returning"] / total * 100},
	}
}

// siteDailyVisits is visits per day over the report's dates, for the
// headline trend.
func siteDailyVisits(t *SiteTraffic) []float64 {
	byDay := map[string]float64{}
	for _, row := range t.ChannelTrend {
		byDay[rowText(row, "date")] += deref(rowNumber(row, "sessions"))
	}
	var out []float64
	for d, err := parseDay(t.Range.Current.StartDate); err == nil && d.Format(day) <= t.Range.Current.EndDate; d = d.AddDate(0, 0, 1) {
		out = append(out, byDay[d.Format("20060102")])
	}
	return out
}
