package sitereport

import (
	"fmt"
	"math"
	"strings"
)

// Roles of a table column, so a bars view can show the earlier value and the
// change next to each bar.
const (
	roleBefore = "before"
	roleChange = "change"
)

// beforeCell is one row's value in the comparison window and the change.
type beforeCell struct {
	Text   string
	Change Delta
}

// newRow marks a row the comparison window did not have.
var newRow = beforeCell{Text: "—", Change: Delta{Text: "New", Tone: "up"}}

// addBefore appends the comparison window's value and a change cell to a
// table, one pair per row. cells has one entry per row.
func (t *tableView) addBefore(p Period, metric string, cells []beforeCell) {
	t.Head = append(t.Head,
		colView{Label: metric + " " + strings.ToLower(p.ColumnLabel()), Num: true, Role: roleBefore},
		colView{Label: "Change", Num: true, Role: roleChange})
	for i := range t.Rows {
		c := newRow
		if i < len(cells) {
			c = cells[i]
		}
		t.Rows[i].Cells = append(t.Rows[i].Cells, cellView{Text: c.Text, Num: true}, cellView{Badge: c.Change, Num: true})
	}
}

// countChange is the change of a count between two windows. With a base of
// at least minCompareBase it is a percent; with a smaller base a percent
// would mislead ("+4300%"), so it is the plain difference.
func countChange(now, before float64) Delta {
	if before >= minCompareBase {
		return delta(now, before)
	}
	diff := now - before
	if diff == 0 {
		return Delta{Text: "No change", Tone: "flat"}
	}
	return toned(diff, Number(math.Abs(diff)), false)
}

// searchDelta compares one Search Console metric of a row with its earlier
// value; small counts show the plain difference.
func searchDelta(metric string, now, before Row) Delta {
	switch metric {
	case "clicks":
		return countChange(now.Clicks, before.Clicks)
	case "impressions":
		return countChange(now.Impressions, before.Impressions)
	case "ctr":
		return pointDelta(now.CTR, before.CTR)
	}
	return positionDelta(now.Position, before.Position)
}

// searchBefore is the comparison cell of a Search Console row.
func searchBefore(r Row, metric string) beforeCell {
	if r.Prev == nil {
		return newRow
	}
	return beforeCell{Text: searchValue(*r.Prev, metric), Change: searchDelta(metric, r, *r.Prev)}
}

// byKey indexes Google Analytics rows by one dimension.
func byKey(rows []map[string]any, field string) map[string]map[string]any {
	out := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		out[rowText(row, field)] = row
	}
	return out
}

// siteBefore is the comparison cell of a Google Analytics row's metric.
func siteBefore(metric string, now, before map[string]any) beforeCell {
	if before == nil {
		return newRow
	}
	n, b := rowNumber(now, metric), rowNumber(before, metric)
	c := beforeCell{Text: siteValue(metric, b)}
	switch {
	case n == nil || b == nil:
	case metric == "bounceRate" || metric == "engagementRate":
		c.Change = pointDelta(*n, *b)
		if metric == "bounceRate" {
			c.Change = toned((*n-*b)*100, trimZero(fmt.Sprintf("%.1f", math.Abs(*n-*b)*100))+" pts", true)
		}
	case metric == "averageSessionDuration":
		c.Change = delta(*n, *b)
	default:
		c.Change = countChange(*n, *b)
	}
	return c
}

// backlinkWas is a backlink number in the earlier snapshot and the change.
type backlinkWas struct {
	Was   string
	Badge Delta
}

// backlinkCompare compares one backlink number with the earlier snapshot;
// nil when there is no earlier snapshot or it lacks the number.
func backlinkCompare(b *Backlinks, field string) *backlinkWas {
	if b == nil || b.Previous == nil {
		return nil
	}
	pick := func(x *Backlinks) *int64 {
		switch field {
		case "domains":
			return x.ReferringDomains
		case "backlinks":
			return x.Backlinks
		}
		return x.Rank
	}
	now, before := pick(b), pick(b.Previous)
	if now == nil || before == nil {
		return nil
	}
	return &backlinkWas{
		Was:   fmt.Sprintf("was %s on %s", Number(float64(*before)), b.Previous.CapturedAt.Format("2 Jan 2006")),
		Badge: countChange(float64(*now), float64(*before)),
	}
}

func auditFixed(a *Audit) []string {
	fixed, _ := auditChanges(a)
	return fixed
}

func auditNew(a *Audit) []string {
	_, added := auditChanges(a)
	return added
}
