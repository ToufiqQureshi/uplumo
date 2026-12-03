package sitereport

import (
	"cmp"
	"fmt"
	"html/template"
	"math"
	"slices"
	"strings"
	"time"
)

// chartView is one trend chart with its heading: what it measures, the
// total, the total in the comparison window and the change.
type chartView struct {
	Label, Total, Was string
	Badge             Delta
	SVG               template.HTML
}

// legendItem names one line or bar colour. Dashed marks the comparison line.
type legendItem struct {
	Class, Label, Value, Was string
	Badge                    Delta
	Dashed                   bool
}

// chartOpts describes one line chart. Prev is the comparison window's daily
// values, drawn as a lighter dashed line aligned by day number.
type chartOpts struct {
	Values, Prev     []float64
	Dates, PrevDates []string
	Unit, BaseLabel  string
	// Alt draws the line in the second series colour.
	Alt bool
	// Notes are drawn as numbered pins on their days.
	Notes []markedNote
}

// lineChart draws an area chart as inline SVG. Each day is a hover target
// with a native tooltip, so the chart is readable without scripts.
func lineChart(id string, values []float64, dates []string, unit string) template.HTML {
	return lineChartOpts(id, chartOpts{Values: values, Dates: dates, Unit: unit})
}

// notedLineChart is lineChart with the report's chart notes on it.
func notedLineChart(id string, values []float64, dates []string, unit string, notes []markedNote) template.HTML {
	return lineChartOpts(id, chartOpts{Values: values, Dates: dates, Unit: unit, Notes: notes})
}

func lineChartOpts(id string, o chartOpts) template.HTML {
	values, dates := o.Values, o.Dates
	if len(values) < 2 {
		return ""
	}
	const w, h, left, right, top, bottom = 720.0, 220.0, 48.0, 12.0, 12.0, 28.0
	maxV := slices.Max(values)
	prev := o.Prev[:min(len(o.Prev), len(values))]
	if len(prev) > 0 {
		maxV = math.Max(maxV, slices.Max(prev))
	}
	// Four gridlines at a whole, round step: these are counts, so a label
	// never rounds 2.5 to "3" or prints "2" twice.
	maxV = 4 * niceStep(maxV/4)
	x := func(i int) float64 { return left + float64(i)*(w-left-right)/float64(len(values)-1) }
	y := func(v float64) float64 { return top + (h-top-bottom)*(1-v/maxV) }
	path := func(vs []float64) string {
		var line strings.Builder
		for i, v := range vs {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&line, "%s%.1f %.1f ", cmd, x(i), y(v))
		}
		return line.String()
	}
	label := func(dates []string, i int, layout string) string {
		if i >= len(dates) {
			return ""
		}
		if t, err := time.Parse(day, dates[i]); err == nil {
			return t.Format(layout)
		}
		return dates[i]
	}
	class := "chart"
	if o.Alt {
		class += " alt"
	}
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="%s" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s per day">`, class, w, h, template.HTMLEscapeString(o.Unit))
	fmt.Fprintf(&b, `<defs><linearGradient id="g-%s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="s0"/><stop offset="1" class="s1"/></linearGradient></defs>`, id)
	for i := 0; i <= 4; i++ {
		v := maxV * float64(i) / 4
		fmt.Fprintf(&b, `<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="axis" x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left, w-right, y(v), y(v), left-8, y(v)+4, Compact(v))
	}
	line := path(values)
	fmt.Fprintf(&b, `<path d="%sL%.1f %.1f L%.1f %.1f Z" fill="url(#g-%s)"/>`, line, x(len(values)-1), y(0), x(0), y(0), id)
	if len(prev) > 1 {
		fmt.Fprintf(&b, `<path class="line prev" d="%s"/>`, path(prev))
	}
	fmt.Fprintf(&b, `<path class="line" d="%s"/>`, line)
	b.WriteString(noteMarks(o.Notes, dates, x, top, h-bottom))
	step := (w - left - right) / float64(len(values)-1)
	for i, v := range values {
		tip := fmt.Sprintf("%s: %s %s", label(dates, i, "Mon 2 Jan"), Number(v), o.Unit)
		if i < len(prev) {
			tip += fmt.Sprintf(" (%s %s on %s)", cmp.Or(o.BaseLabel, "before"), Number(prev[i]), label(o.PrevDates, i, "Mon 2 Jan"))
		}
		fmt.Fprintf(&b, `<g class="pt"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"/><line class="cursor" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><circle cx="%.1f" cy="%.1f" r="4"/><title>%s</title></g>`,
			x(i)-step/2, top, step, h-top-bottom, x(i), x(i), top, h-bottom, x(i), y(v), template.HTMLEscapeString(tip))
	}
	last := len(values) - 1
	ticks := []int{0, last}
	if last >= 8 {
		ticks = []int{0, last / 4, last / 2, 3 * last / 4, last}
	} else if last >= 2 {
		ticks = []int{0, last / 2, last}
	}
	for _, i := range slices.Compact(ticks) {
		anchor := "middle"
		switch i {
		case 0:
			anchor = "start"
		case last:
			anchor = "end"
		}
		fmt.Fprintf(&b, `<text class="axis" x="%.1f" y="%.1f" text-anchor="%s">%s</text>`, x(i), h-8, anchor, template.HTMLEscapeString(label(dates, i, "2 Jan")))
	}
	b.WriteString(`</svg>`)
	// #nosec G203 -- built from numbers and escaped date labels only.
	return template.HTML(b.String())
}

// sparkline draws a small trend under a headline number, with the comparison
// window as a faint dashed line when there is one. It needs two days and one
// non-zero day, or it says nothing.
func sparkline(values []float64, prev []float64) template.HTML {
	if len(values) < 2 || slices.Max(values) <= 0 {
		return ""
	}
	const w, h = 160.0, 40.0
	prev = prev[:min(len(prev), len(values))]
	top := slices.Max(values)
	if len(prev) > 0 {
		top = math.Max(top, slices.Max(prev))
	}
	path := func(vs []float64) string {
		var line strings.Builder
		for i, v := range vs {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&line, "%s%.1f %.1f ", cmd, float64(i)*w/float64(len(values)-1), h-2-(h-4)*v/top)
		}
		return line.String()
	}
	line := path(values)
	var before string
	if len(prev) > 1 {
		before = fmt.Sprintf(`<path class="line prev" d="%s"/>`, path(prev))
	}
	// #nosec G203 -- built from numbers only.
	return template.HTML(fmt.Sprintf(`<svg class="spark" viewBox="0 0 %.0f %.0f" preserveAspectRatio="none" aria-hidden="true"><path class="area" d="%sL%.0f %.0f L0 %.0f Z"/>%s<path class="line" d="%s"/></svg>`,
		w, h, line, w, h, h, before, line))
}

// legendLabel names the comparison window in legends and tooltips.
func (p Period) legendLabel() string {
	if p.Compare == ComparePrevious {
		return "Previous period"
	}
	return p.baseText()
}

// legendPair is the two-line legend of a trend: this period and the
// comparison window.
func legendPair(p Period, withPrevious bool) []legendItem {
	items := []legendItem{{Class: "now", Label: "This period"}}
	if withPrevious {
		items = append(items, legendItem{Class: "was", Label: p.legendLabel(), Dashed: true})
	}
	return items
}

// searchTrendCharts draws clicks and impressions as separate charts, each
// with its total, the total in the comparison window and the change.
func searchTrendCharts(id string, s *Search, p Period, metrics []string, changes bool, notes []markedNote, edit chartContent) ([]chartView, []legendItem) {
	var out []chartView
	withPrev := changes && s.HasPrevious && len(s.PrevDaily) > 0
	for _, metric := range metrics {
		impressions := metric == "impressions"
		now, before := searchSeries(s.Daily, impressions), searchSeries(s.PrevDaily, impressions)
		if slices.Max(append([]float64{0}, now.Values...)) <= 0 {
			continue
		}
		o := chartOpts{Values: now.Values, Dates: now.Dates, Unit: metric, BaseLabel: p.legendLabel(), Alt: impressions, Notes: notes}
		total, prevTotal := s.Current.Clicks, s.Previous.Clicks
		label := "Clicks"
		if impressions {
			total, prevTotal, label = s.Current.Impressions, s.Previous.Impressions, "Impressions"
		}
		view := chartView{Label: label + " in total", Total: Number(total)}
		if withPrev {
			o.Prev, o.PrevDates = before.Values, before.Dates
		}
		total += edit.series(metric, label, o.Values, o.Dates)
		prevTotal += edit.series(metric+"-previous", label+" (comparison)", o.Prev, o.PrevDates)
		view.Total = Number(total)
		if withPrev {
			view.Was, view.Badge = p.legendLabel()+": "+Number(prevTotal), countChange(total, prevTotal)
		}
		if view.SVG = lineChartOpts(id+"-"+metric, o); view.SVG != "" {
			out = append(out, view)
		}
	}
	return out, legendPair(p, withPrev && len(out) > 0)
}

type chartContent struct {
	editor       *contentEditor
	page, widget string
}

func (c chartContent) series(key, label string, values []float64, dates []string) float64 {
	if c.editor == nil || len(values) < 2 {
		return 0
	}
	difference := 0.0
	for i, date := range dates[:min(len(values), len(dates))] {
		value := c.number(key+"/"+date, label+" · "+date, values[i])
		difference += value - values[i]
		values[i] = value
	}
	return difference
}

func (c chartContent) number(key, label string, value float64) float64 {
	return c.editor.number(c.page, c.widget, key, label, value)
}

// stackView is visits per day stacked by channel, with the legend (totals
// and change per channel) above it and the comparison window's daily total
// as a dashed line over the bars.
type stackView struct {
	Days   []stackDay
	Legend []legendItem
	Peak   string
	// Ticks are the value labels of the y axis, highest first.
	Ticks    []string
	PrevLine template.HTML
}

type stackDay struct {
	Label, Title string
	Segments     []stackSegment
	// Pins are the numbers of the chart notes dated on this day.
	Pins []int
}

type stackSegment struct {
	Class  string
	Height float64
}

// channelStack draws visits per day stacked by channel: the four biggest
// channels and Other, so a spike shows where it came from.
func channelStack(t *SiteTraffic, p Period, changes bool, notes []markedNote, edit chartContent) *stackView {
	totals := channelSessions(t.ChannelTrend)
	names := make([]string, 0, len(totals))
	for name, v := range totals {
		if v > 0 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(cmp.Compare(totals[b], totals[a]), strings.Compare(a, b)) })
	top := firstN(names, 4)
	legendNames := slices.Clone(top)
	if len(names) > len(top) {
		legendNames = append(legendNames, "Other")
	}
	byDay := map[string][]float64{}
	for _, row := range t.ChannelTrend {
		date := rowText(row, "date")
		if byDay[date] == nil {
			byDay[date] = make([]float64, len(legendNames))
		}
		i := slices.Index(top, rowText(row, "sessionDefaultChannelGroup"))
		if i < 0 {
			i = len(legendNames) - 1
		}
		byDay[date][i] += deref(rowNumber(row, "sessions"))
	}
	var days []string
	start, end := t.Range.Current.StartDate, t.Range.Current.EndDate
	for d, err := parseDay(start); err == nil && d.Format(day) <= end; d = d.AddDate(0, 0, 1) {
		days = append(days, d.Format("20060102"))
	}
	peak := 0.0
	dayTotal := make([]float64, len(days))
	editedTotals := make(map[string]float64, len(legendNames))
	hasSourceValues := false
	for i, date := range days {
		values := byDay[date]
		if values == nil && edit.editor != nil {
			values = make([]float64, len(legendNames))
			byDay[date] = values
		}
		for j, v := range values {
			hasSourceValues = hasSourceValues || v > 0
			name := legendNames[j]
			day := date[:4] + "-" + date[4:6] + "-" + date[6:]
			value := edit.number("channel/"+date+"/"+name, name+" visits · "+day, v)
			values[j] = value
			editedTotals[name] += value - v
			dayTotal[i] += value
		}
		peak = math.Max(peak, dayTotal[i])
	}
	if peak == 0 && !hasSourceValues {
		return nil
	}
	highestDay := peak
	var prevDays []float64
	withPrev := changes && len(t.PrevChannelTrend) > 0
	if withPrev {
		prevDaily := map[string]float64{}
		for _, row := range t.PrevChannelTrend {
			prevDaily[rowText(row, "date")] += deref(rowNumber(row, "sessions"))
		}
		prevStart, err := parseDay(t.Range.Previous.StartDate)
		for d := prevStart; err == nil && d.Format(day) <= t.Range.Previous.EndDate && len(prevDays) < len(days); d = d.AddDate(0, 0, 1) {
			date := d.Format(day)
			prevDays = append(prevDays, edit.number("comparison-visits/"+date, "Visits (comparison) · "+date, prevDaily[d.Format("20060102")]))
		}
		for _, v := range prevDays {
			peak = math.Max(peak, v)
		}
	}
	peak = 4 * niceStep(peak/4)
	out := &stackView{Peak: Number(highestDay)}
	for i := 4; i >= 0; i-- {
		out.Ticks = append(out.Ticks, Compact(peak*float64(i)/4))
	}
	prevTotals := map[string]float64{}
	if withPrev {
		for _, row := range t.PrevChannelTrend {
			name := rowText(row, "sessionDefaultChannelGroup")
			if !slices.Contains(top, name) {
				name = "Other"
			}
			prevTotals[name] += deref(rowNumber(row, "sessions"))
		}
	}
	for i, name := range legendNames {
		now := totals[name]
		if name == "Other" && len(legendNames) > len(top) {
			now = 0
			for _, n := range names[len(top):] {
				now += totals[n]
			}
		}
		now += editedTotals[name]
		item := legendItem{Class: fmt.Sprintf("c%d", i), Label: name, Value: Number(now)}
		if withPrev {
			item.Was, item.Badge = Number(prevTotals[name]), countChange(now, prevTotals[name])
		}
		out.Legend = append(out.Legend, item)
	}
	if withPrev {
		out.Legend = append(out.Legend, legendItem{Class: "was", Label: p.legendLabel() + ", all visits per day", Dashed: true})
		var d strings.Builder
		for i, v := range prevDays {
			cmd := "L"
			if i == 0 {
				cmd = "M"
			}
			fmt.Fprintf(&d, "%s%.2f %.2f ", cmd, (float64(i)+0.5)/float64(len(days))*100, 100-v/peak*100)
		}
		// #nosec G203 -- built from numbers only.
		out.PrevLine = template.HTML(fmt.Sprintf(`<svg class="prevline" viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true"><path d="%s"/></svg>`, d.String()))
	}
	for i, date := range days {
		values := byDay[date]
		parts := []string{}
		sd := stackDay{Label: date[6:8] + "/" + date[4:6]}
		if d, err := parseDay(date[:4] + "-" + date[4:6] + "-" + date[6:]); err == nil {
			sd.Label = d.Format("2 Jan")
			sd.Pins = stackPins(notes, d.Format(day))
		}
		for j, name := range legendNames {
			v := 0.0
			if values != nil {
				v = values[j]
			}
			if v > 0 {
				parts = append(parts, fmt.Sprintf("%s %s", name, Number(v)))
				sd.Segments = append(sd.Segments, stackSegment{Class: fmt.Sprintf("c%d", j), Height: v / peak * 100})
			}
		}
		sd.Title = fmt.Sprintf("%s: %s visits", sd.Label, Number(dayTotal[i]))
		if len(parts) > 0 {
			sd.Title += " (" + strings.Join(parts, ", ") + ")"
		}
		if i < len(prevDays) {
			sd.Title += fmt.Sprintf(" · %s %s", p.legendLabel(), Number(prevDays[i]))
		}
		out.Days = append(out.Days, sd)
	}
	return out
}

// channelSessions adds up visits per channel from daily or channel rows.
func channelSessions(rows []map[string]any) map[string]float64 {
	out := map[string]float64{}
	for _, row := range rows {
		out[rowText(row, "sessionDefaultChannelGroup")] += deref(rowNumber(row, "sessions"))
	}
	return out
}
