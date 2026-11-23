package sitereport

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/analytics"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

//go:embed layout.html.tmpl
var layoutTemplateText string

//go:embed evidence.html.tmpl
var evidenceTemplateText string

// defaultAccent is Uplumo's brand green, used when neither the report nor
// the workspace sets a colour.
const defaultAccent = "#65a30d"

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{
	"num":     Number,
	"compact": Compact,
	"date":    func(t time.Time) string { return t.Format("2 Jan 2006") },
	"short":   shortURL,
	"href":    safeHref,
	"label":   issueLabel,
	"width":   widthStyle,
	"height": func(p float64) template.CSS {
		return template.CSS(fmt.Sprintf("height:%.2f%%", math.Max(0, math.Min(100, p))))
	}, // #nosec G203 -- a formatted number.
	"ring":          scoreRing,
	"deref":         func(v *int) int { return *v },
	"deref64":       func(v *int64) int64 { return *v },
	"lineChart":     lineChart,
	"trafficSeries": trafficSeries,
	"analyticsBars": analyticsBars,
	"count":         func(n int64) string { return Number(float64(n)) },
	"siteSeries":    analyticsSeries,
	"rating": func(value *float64) string {
		if value == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f", *value)
	},
	"sub":    func(a, b int) int { return a - b },
	"pageno": func(i int) string { return fmt.Sprintf("%02d", i+1) },
	"ms":     func(v float64) string { return trimZero(fmt.Sprintf("%.1f", v/1000)) + " s" },
	"cls":    func(v float64) string { return fmt.Sprintf("%.2f", v) },
	"inp":    func(v float64) string { return Number(v) + " ms" },
	"inum":   func(n int) string { return Number(float64(n)) },
	"float":  func(n int64) float64 { return float64(n) },
	"str":    func(u template.URL) string { return string(u) },
	"dict":   dict,
}).Parse(layoutTemplateText + evidenceTemplateText))

// dict passes named values to a nested template.
func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, fmt.Errorf("dict needs key and value pairs")
	}
	out := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict key %v is not a string", pairs[i])
		}
		out[key] = pairs[i+1]
	}
	return out, nil
}

type docView struct {
	Title, Where string
	Period       Period
	ShowPeriod   bool
	GeneratedAt  time.Time
	AccentCSS    template.CSS
	FontCSS      template.CSS
	Cover        string
	Pages        []pageView
}

type pageView struct {
	ID, Title string
	Widgets   []widgetView
}

// Render turns a layout and its data into one self-contained HTML document.
// It has no scripts and loads nothing, so it renders the same inside the
// report sandbox, on the public share link and in print. It also lists the
// widgets that had no data.
func Render(title string, layout Layout, snap Snapshot) (string, []SkippedPart, error) {
	accent := defaultAccent
	switch {
	case hexColor.MatchString(layout.Theme.Accent):
		accent = layout.Theme.Accent
	case hexColor.MatchString(snap.Accent):
		accent = snap.Accent
	}
	where := snap.Project.Domain
	if where == "" {
		where = snap.Project.Name
	}
	v := docView{Title: title, Where: where, Period: snap.Period, GeneratedAt: snap.GeneratedAt, Cover: layout.Theme.Cover,
		// #nosec G203 -- accent is a validated hex colour and fonts come from a fixed list.
		AccentCSS: template.CSS(accent), FontCSS: template.CSS(themeFonts[layout.Theme.Font])}
	if v.Title == "" {
		v.Title = "Report for " + where
	}
	if v.FontCSS == "" {
		// #nosec G203 -- a fixed font stack from themeFonts.
		v.FontCSS = template.CSS(themeFonts["sans"])
	}
	skipped := []SkippedPart{}
	for _, page := range layout.Pages {
		pv := pageView{ID: page.ID, Title: page.Title}
		for _, w := range page.Widgets {
			wv := buildWidget(w, snap, layout.Theme)
			if wv.Kind == "empty" {
				skipped = append(skipped, SkippedPart{WidgetID: w.ID, Section: widgetSources[w.Type], Reason: wv.Empty})
			}
			if section := widgetSources[w.Type]; wv.Kind != "empty" && (section == SectionSearch || section == SectionTraffic || section == SectionAnalytics) {
				v.ShowPeriod = true
			}
			pv.Widgets = append(pv.Widgets, wv)
		}
		v.Pages = append(v.Pages, pv)
	}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, v); err != nil {
		return "", nil, fmt.Errorf("render site report: %w", err)
	}
	if buf.Len() > reports.MaxHTMLBytes {
		return "", nil, invalid("This report is too large. Remove some widgets or show fewer rows and try again.")
	}
	return buf.String(), skipped, nil
}

type barRow struct {
	Key, Label        string
	Value             float64
	Width             float64
	Comparison        string
	Other, OtherWidth float64
}

func analyticsBars(rows []analytics.AcquisitionCount) []barRow {
	var bars []barRow
	for _, row := range rows {
		bars = append(bars, barRow{Key: row.Channel, Label: row.Channel, Value: float64(row.Sessions)})
	}
	return scaleBars(bars)
}

func scaleBars(rows []barRow) []barRow {
	peak := 1.0
	for _, row := range rows {
		peak = max(peak, row.Value, row.Other)
	}
	for i := range rows {
		rows[i].Width, rows[i].OtherWidth = rows[i].Value/peak*100, rows[i].Other/peak*100
	}
	return rows
}

func analyticsSeries(a *AnalyticsSnapshot) []TrafficDay {
	out := make([]TrafficDay, 0, len(a.Series))
	for _, row := range a.Series {
		out = append(out, TrafficDay{Date: row.Date, Sessions: float64(row.Pageviews)})
	}
	return out
}

// Delta is a change badge: its text and whether the change is good.
type Delta struct{ Text, Tone string }

func delta(current, previous float64) Delta {
	if previous == 0 {
		return Delta{}
	}
	change := (current - previous) / previous * 100
	return toned(change, Percent(math.Abs(change)), false)
}

func positionDelta(current, previous float64) Delta {
	if current == 0 || previous == 0 {
		return Delta{}
	}
	diff := current - previous
	return toned(diff, Position(math.Abs(diff)), true)
}

func pointDelta(current, previous float64) Delta {
	diff := (current - previous) * 100
	return toned(diff, trimZero(fmt.Sprintf("%.1f", math.Abs(diff)))+" pts", false)
}

// toned marks a change up or down; lowerIsBetter flips the tone for
// positions, where a smaller number is a better ranking.
func toned(change float64, magnitude string, lowerIsBetter bool) Delta {
	if math.Abs(change) < 0.05 {
		return Delta{Text: "No change", Tone: "flat"}
	}
	good := change > 0
	if lowerIsBetter {
		good = !good
	}
	arrow := "▲ "
	if change < 0 {
		arrow = "▼ "
	}
	tone := "down"
	if good {
		tone = "up"
	}
	return Delta{Text: arrow + magnitude, Tone: tone}
}

func rankMove(r RankRow) Delta {
	switch {
	case r.Position == nil && r.Previous != nil:
		return Delta{Text: "Lost", Tone: "down"}
	case r.Position != nil && r.Previous == nil:
		return Delta{Text: "New", Tone: "up"}
	}
	change := r.Change()
	if change == 0 {
		return Delta{Text: "—", Tone: "flat"}
	}
	return toned(float64(change), fmt.Sprintf("%d", abs(change)), false)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// shortURL shows a page as its path, which is what a reader recognizes.
func shortURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	path := u.EscapedPath()
	if path == "" {
		path = "/"
	}
	if u.RawQuery != "" {
		path += "?" + u.RawQuery
	}
	return path
}

// safeHref keeps only http(s) links; anything else renders as plain text.
func safeHref(raw string) template.URL {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	// #nosec G203 -- scheme and host are validated above.
	return template.URL(u.String())
}

// issueLabel turns an audit issue code into words: "missing-h1" -> "Missing h1".
func issueLabel(code string) string {
	words := strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(code))
	if len(words) == 0 {
		return code
	}
	for i, w := range words {
		switch strings.ToLower(w) {
		case "h1", "html", "http", "https", "hsts", "url", "urls", "js", "css":
			words[i] = strings.ToUpper(w)
		}
	}
	first := []rune(words[0])
	if len(first) > 0 && first[0] >= 'a' && first[0] <= 'z' {
		first[0] -= 'a' - 'A'
	}
	words[0] = string(first)
	return strings.Join(words, " ")
}

func widthStyle(percent float64) template.CSS {
	percent = math.Max(0, math.Min(100, percent))
	// #nosec G203 -- a formatted number, not user input.
	return template.CSS(fmt.Sprintf("width:%.2f%%", percent))
}

func paragraphs(text string) []string {
	out := []string{}
	for _, part := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

type series struct {
	Values []float64
	Dates  []string
}

func searchSeries(days []SearchDay, impressions bool) series {
	out := series{}
	for _, d := range days {
		v := d.Clicks
		if impressions {
			v = d.Impressions
		}
		out.Values = append(out.Values, v)
		out.Dates = append(out.Dates, d.Date)
	}
	return out
}

func trafficSeries(days []TrafficDay) series {
	out := series{}
	for _, d := range days {
		out.Values = append(out.Values, d.Sessions)
		out.Dates = append(out.Dates, d.Date)
	}
	return out
}

// lineChart draws an area chart as inline SVG. Each day is a hover target
// with a native tooltip, so the chart is readable without scripts.
func lineChart(id string, values []float64, dates []string, unit string) template.HTML {
	if len(values) < 2 {
		return ""
	}
	const w, h, left, right, top, bottom = 720.0, 220.0, 48.0, 12.0, 12.0, 28.0
	maxV := 0.0
	for _, v := range values {
		maxV = math.Max(maxV, v)
	}
	// Four gridlines at a whole, round step: these are counts, so a label
	// never rounds 2.5 to "3" or prints "2" twice.
	maxV = 4 * niceStep(maxV/4)
	x := func(i int) float64 { return left + float64(i)*(w-left-right)/float64(len(values)-1) }
	y := func(v float64) float64 { return top + (h-top-bottom)*(1-v/maxV) }
	var b strings.Builder
	fmt.Fprintf(&b, `<svg class="chart" viewBox="0 0 %.0f %.0f" role="img" aria-label="%s per day">`, w, h, template.HTMLEscapeString(unit))
	fmt.Fprintf(&b, `<defs><linearGradient id="g-%s" x1="0" y1="0" x2="0" y2="1"><stop offset="0" class="s0"/><stop offset="1" class="s1"/></linearGradient></defs>`, id)
	for i := 0; i <= 4; i++ {
		v := maxV * float64(i) / 4
		fmt.Fprintf(&b, `<line class="grid" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><text class="axis" x="%.1f" y="%.1f" text-anchor="end">%s</text>`, left, w-right, y(v), y(v), left-8, y(v)+4, Compact(v))
	}
	var line strings.Builder
	for i, v := range values {
		cmd := "L"
		if i == 0 {
			cmd = "M"
		}
		fmt.Fprintf(&line, "%s%.1f %.1f ", cmd, x(i), y(v))
	}
	fmt.Fprintf(&b, `<path d="%sL%.1f %.1f L%.1f %.1f Z" fill="url(#g-%s)"/>`, line.String(), x(len(values)-1), y(0), x(0), y(0), id)
	fmt.Fprintf(&b, `<path class="line" d="%s"/>`, line.String())
	step := (w - left - right) / float64(len(values)-1)
	for i, v := range values {
		label := dates[i]
		if t, err := time.Parse(day, label); err == nil {
			label = t.Format("Mon 2 Jan")
		}
		fmt.Fprintf(&b, `<g class="pt"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"/><line class="cursor" x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><circle cx="%.1f" cy="%.1f" r="4"/><title>%s: %s %s</title></g>`,
			x(i)-step/2, top, step, h-top-bottom, x(i), x(i), top, h-bottom, x(i), y(v), template.HTMLEscapeString(label), Number(v), template.HTMLEscapeString(unit))
	}
	for _, i := range []int{0, len(values) / 2, len(values) - 1} {
		label := dates[i]
		if t, err := time.Parse(day, label); err == nil {
			label = t.Format("2 Jan")
		}
		anchor := "middle"
		if i == 0 {
			anchor = "start"
		} else if i == len(values)-1 {
			anchor = "end"
		}
		fmt.Fprintf(&b, `<text class="axis" x="%.1f" y="%.1f" text-anchor="%s">%s</text>`, x(i), h-8, anchor, template.HTMLEscapeString(label))
	}
	b.WriteString(`</svg>`)
	// #nosec G203 -- built from numbers and escaped date labels only.
	return template.HTML(b.String())
}

// niceStep rounds a gridline step up to 1, 2 or 5 times a power of ten,
// and to at least 1.
func niceStep(v float64) float64 {
	if v <= 1 {
		return 1
	}
	exp := math.Pow(10, math.Floor(math.Log10(v)))
	for _, m := range []float64{1, 2, 5} {
		if v <= m*exp {
			return m * exp
		}
	}
	return 10 * exp
}

// scoreRing draws a Lighthouse score dial. Colors follow Lighthouse's own
// bands: 90+ good, 50-89 needs work, under 50 poor.
func scoreRing(score *int) template.HTML {
	if score == nil {
		return `<div class="ring na">–</div>`
	}
	s := max(0, min(100, *score))
	band := "poor"
	switch {
	case s >= 90:
		band = "good"
	case s >= 50:
		band = "fair"
	}
	const r = 34.0
	circ := 2 * math.Pi * r
	// #nosec G203 -- built from a bounded integer only.
	return template.HTML(fmt.Sprintf(`<svg class="ring %s" viewBox="0 0 80 80" role="img" aria-label="Score %d of 100"><circle class="track" cx="40" cy="40" r="%.0f"/><circle class="value" cx="40" cy="40" r="%.0f" stroke-dasharray="%.2f %.2f" transform="rotate(-90 40 40)"/><text x="40" y="46" text-anchor="middle">%d</text></svg>`,
		band, s, r, r, circ*float64(s)/100, circ, s))
}
