package sitereport

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"net/url"
	"slices"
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
	"ring":      scoreRing,
	"deref":     func(v *int) int { return *v },
	"deref64":   func(v *int64) int64 { return *v },
	"lineChart": lineChart,
	"count":     func(n int64) string { return Number(float64(n)) },
	"rating": func(value *float64) string {
		if value == nil {
			return "—"
		}
		return fmt.Sprintf("%.1f", *value)
	},
	"sub":        func(a, b int) int { return a - b },
	"pageno":     func(i int) string { return fmt.Sprintf("%02d", i+1) },
	"ms":         func(v float64) string { return trimZero(fmt.Sprintf("%.1f", v/1000)) + " s" },
	"cls":        func(v float64) string { return fmt.Sprintf("%.2f", v) },
	"inp":        func(v float64) string { return Number(v) + " ms" },
	"inum":       func(n int) string { return Number(float64(n)) },
	"float":      func(n int64) float64 { return float64(n) },
	"str":        func(u template.URL) string { return string(u) },
	"dict":       dict,
	"widgetRows": widgetRows,
	"auditFixed": auditFixed, "auditNew": auditNew, "backlinkCompare": backlinkCompare,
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
	// ShowCompare is true when the cover names the comparison window.
	ShowCompare bool
	Scorecard   kpiBlock
	GeneratedAt time.Time
	AccentCSS   template.CSS
	FontCSS     template.CSS
	Cover       string
	Pages       []pageView
	ManualEdits bool
}

type pageView struct {
	ID, Title string
	// Takeaway is one sentence from the page's own numbers, or empty.
	Takeaway string
	Widgets  []widgetView
}

// In print, keep short pairs together and let longer widgets flow through
// the page independently so a tall table can continue below its heading.
type widgetRow struct {
	Widgets     []widgetView
	PairInPrint bool
}

func widgetRows(widgets []widgetView) []widgetRow {
	var rows []widgetRow
	for i := 0; i < len(widgets); i++ {
		if widgets[i].Kind == "hidden" {
			continue
		}
		end := i + 1
		pair := end < len(widgets) && widgets[i].Width == "half" && widgets[end].Width == "half" && widgets[end].Kind != "hidden"
		if pair {
			end++
		}
		rows = append(rows, widgetRow{Widgets: widgets[i:end],
			PairInPrint: pair && shortPrintWidget(widgets[i]) && shortPrintWidget(widgets[i+1])})
		i = end - 1
	}
	return rows
}

func shortPrintWidget(w widgetView) bool {
	switch w.Kind {
	case "table":
		return len(w.Table.Rows) <= 12
	case "lines":
		lines := 0
		for _, group := range w.Groups {
			lines += len(group.Lines)
		}
		return lines <= 5
	default:
		return false
	}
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
		ManualEdits: snap.content != nil && len(snap.content.edits) > 0,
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
	snap.WinsShown = winsShown(layout, snap)
	snap.Notes = markNotes(layout.Notes)
	for _, page := range layout.Pages {
		snap.contentPage = page.ID
		pv := pageView{ID: page.ID, Title: page.Title, Takeaway: takeaway(page, snap, layout.Theme.ShowChanges)}
		if page.Intro != nil {
			pv.Takeaway = *page.Intro // the author's words; empty hides the line
		}
		noted := map[Section]bool{}
		for _, w := range page.Widgets {
			wv := buildWidget(w, snap, layout.Theme)
			// Why a source is not compared is said once per page, on its
			// first widget.
			if section := widgetSources[w.Type]; layout.Theme.ShowChanges && wv.Kind != "empty" && wv.Kind != "hidden" && !noted[section] {
				if note := gapNote(snap, section); note != "" {
					wv.Note, noted[section] = joinNotes(wv.Note, note), true
				}
			}
			if wv.Kind == "empty" {
				skipped = append(skipped, SkippedPart{WidgetID: w.ID, Section: widgetSources[w.Type], Reason: wv.Empty})
				if snap.ForClient && !strings.HasSuffix(wv.Empty, retryLater) {
					continue
				}
			}
			if wv.Kind != "empty" && slices.ContainsFunc(append(goalSections(w.Options.Goals), widgetSources[w.Type]), periodSection) {
				v.ShowPeriod = true
			}
			pv.Widgets = append(pv.Widgets, wv)
		}
		if len(pv.Widgets) > 0 {
			v.Pages = append(v.Pages, pv)
		}
	}
	v.ShowCompare = layout.Theme.ShowChanges
	v.Scorecard = newKPIBlock(scorecard(snap, layout.Theme.ShowChanges), snap.Period, true)
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, v); err != nil {
		return "", nil, fmt.Errorf("render site report: %w", err)
	}
	if buf.Len() > reports.MaxHTMLBytes {
		return "", nil, reportSizeError()
	}
	doc := buf.String()
	if snap.content != nil {
		var err error
		doc, err = snap.content.editDocument(doc, skipped)
		if err != nil {
			return "", nil, err
		}
	}
	if len(doc) > reports.MaxHTMLBytes {
		return "", nil, reportSizeError()
	}
	return doc, skipped, nil
}

func reportSizeError() error {
	return invalid("This report is too large. Remove some widgets or show fewer rows and try again.")
}

type barRow struct {
	Key, Label        string
	Value             float64
	Width             float64
	Comparison        string
	Other, OtherWidth float64
}

func analyticsBars(rows []analytics.AcquisitionCount, edit chartContent) []barRow {
	var bars []barRow
	for _, row := range rows {
		value := edit.number("acquisition/"+row.Channel, row.Channel+" sessions", float64(row.Sessions))
		bars = append(bars, barRow{Key: row.Channel, Label: row.Channel, Value: value})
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
	// A smaller position is a higher place in Google, so the arrow points
	// the way the site moved, not the way the number moved.
	d := toned(previous-current, Position(math.Abs(current-previous)), false)
	switch d.Tone {
	case "up":
		d.Text += " higher"
	case "down":
		d.Text += " lower"
	}
	return d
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
	case !r.PreviousChecked:
		return Delta{Text: "—", Tone: "flat"} // no earlier check to compare with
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

// autoText is the wording the report would write for this layout, ignoring
// the author's edits.
func autoText(layout Layout, snap Snapshot) AutoText {
	out := AutoText{Widgets: map[string][]EditedGroup{}, Pages: map[string]string{}}
	snap.WinsShown = winsShown(layout, snap)
	for _, page := range layout.Pages {
		out.Pages[page.ID] = takeaway(page, snap, layout.Theme.ShowChanges)
		for _, w := range page.Widgets {
			if w.Type != WidgetSummary && w.Type != WidgetWins {
				continue
			}
			groups := []EditedGroup{}
			for _, g := range autoLines(w.Type, snap) {
				eg := EditedGroup{Title: g.Title, Lines: []EditedLine{}}
				for _, l := range g.Lines {
					eg.Lines = append(eg.Lines, EditedLine{Tone: l.Tone, Title: l.Title, Detail: l.Detail})
				}
				groups = append(groups, eg)
			}
			out.Widgets[w.ID] = groups
		}
	}
	return out
}

// winsShown is true when the layout's wins block will show lines, so the
// summary does not repeat them under Improved.
func winsShown(layout Layout, snap Snapshot) bool {
	for _, page := range layout.Pages {
		for _, w := range page.Widgets {
			if w.Type != WidgetWins {
				continue
			}
			if w.Options.Edited {
				if len(w.Options.Lines) > 0 {
					return true
				}
			} else if len(winGroups(snap)) > 0 {
				return true
			}
		}
	}
	return false
}

// periodSection is true for sources whose numbers cover the report dates;
// the others are a saved check with its own date.
func periodSection(s Section) bool {
	return s == SectionSearch || s == SectionTraffic || s == SectionAnalytics
}
