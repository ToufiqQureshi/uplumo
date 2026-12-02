package sitereport

import (
	"fmt"
	"html/template"
	"strings"
	"time"
)

// markedNote is a chart note with its number, the same on every chart.
type markedNote struct {
	Number int
	Date   time.Time
	Text   string
}

// markNotes numbers the layout's notes in date order (they are sorted when
// the layout is checked).
func markNotes(notes []ChartNote) []markedNote {
	var out []markedNote
	for i, n := range notes {
		if d, err := time.Parse(day, n.Date); err == nil {
			out = append(out, markedNote{Number: i + 1, Date: d, Text: n.Text})
		}
	}
	return out
}

// notesBetween are the notes dated from start to end, inclusive.
func notesBetween(notes []markedNote, start, end time.Time) []markedNote {
	var out []markedNote
	for _, n := range notes {
		if !n.Date.Before(start) && !n.Date.After(end) {
			out = append(out, n)
		}
	}
	return out
}

// notesByDay maps an ISO day to the notes dated on it.
func notesByDay(notes []markedNote) map[string][]markedNote {
	out := map[string][]markedNote{}
	for _, n := range notes {
		key := n.Date.Format(day)
		out[key] = append(out[key], n)
	}
	return out
}

// noteMarks draws a dashed line and a numbered pin for each note on a line
// chart whose x positions come from x and whose days are dates.
func noteMarks(notes []markedNote, dates []string, x func(int) float64, top, bottom float64) string {
	byDay := notesByDay(notes)
	var b strings.Builder
	for i, d := range dates {
		for k, n := range byDay[d] {
			cx := x(i)
			cy := top + 9 + float64(k)*20
			fmt.Fprintf(&b, `<g class="note-mark"><line x1="%.1f" x2="%.1f" y1="%.1f" y2="%.1f"/><circle cx="%.1f" cy="%.1f" r="9"/><text x="%.1f" y="%.1f" text-anchor="middle">%d</text><title>%s</title></g>`,
				cx, cx, top, bottom, cx, cy, cx, cy+4, n.Number, template.HTMLEscapeString(n.Date.Format("2 Jan")+": "+n.Text))
		}
	}
	return b.String()
}

// stackPins are the note numbers on each day of the stacked chart.
func stackPins(notes []markedNote, iso string) []int {
	var out []int
	for _, n := range notesByDay(notes)[iso] {
		out = append(out, n.Number)
	}
	return out
}
