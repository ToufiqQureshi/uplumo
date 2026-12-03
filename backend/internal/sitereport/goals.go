package sitereport

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// goalRow is one goal as the report draws it.
type goalRow struct {
	Label, Value, Target, Percent string
	// Width is the bar's fill, 0 to 100.
	Width   float64
	Reached bool
	// Missing says why the goal has no number, else empty.
	Missing string
}

// goalRows measures each goal against the report period's numbers.
func goalRows(goals []Goal, snap Snapshot, edit chartContent) []goalRow {
	var out []goalRow
	for _, g := range goals {
		m := goalMetrics[g.Metric]
		row := goalRow{Label: m.Label, Target: Number(g.Target)}
		value, ok := goalValue(g.Metric, snap)
		if !ok {
			// The source's own reason, such as a failed load, else no data.
			row.Missing = cmp.Or(snap.Reasons[m.Section], sectionSources[m.Section]+" has no data for this period.")
			out = append(out, row)
			continue
		}
		value = edit.number("goal/"+g.Metric, m.Label+" · Actual value", value)
		share := value / g.Target * 100
		row.Value, row.Width, row.Reached = Number(value), math.Min(share, 100), value >= g.Target
		row.Percent = Percent(math.Floor(share)) + " of the goal"
		out = append(out, row)
	}
	return out
}

// goalValue is the metric's number in the report period.
func goalValue(metric string, s Snapshot) (float64, bool) {
	switch metric {
	case "clicks", "impressions":
		if s.Search == nil {
			return 0, false
		}
		if metric == "clicks" {
			return s.Search.Current.Clicks, true
		}
		return s.Search.Current.Impressions, true
	case "visitors", "sessions", "keyEvents":
		if s.Site == nil {
			return 0, false
		}
		key := map[string]string{"visitors": "totalUsers", "sessions": "sessions", "keyEvents": "keyEvents"}[metric]
		if v := s.Site.Totals[key]; v != nil {
			return *v, true
		}
		return 0, false
	case "leads":
		if s.Analytics == nil || !s.Analytics.LeadsConfigured {
			return 0, false
		}
		return float64(s.Analytics.LeadVisitors), true
	case "top10":
		if s.Rankings == nil || s.Rankings.Total == 0 {
			return 0, false
		}
		return float64(s.Rankings.Top10), true
	}
	return 0, false
}

// goalsEmpty is why a goals widget has nothing to show. When a source failed
// to load, its retry reason comes first, so a client report keeps the
// widget and says so instead of dropping the client's targets.
func goalsEmpty(rows []goalRow) string {
	for _, r := range rows {
		if strings.HasSuffix(r.Missing, retryLater) {
			return r.Missing
		}
	}
	return "None of these goals has data for this period yet."
}

// goalSections are the sources a goals widget reads.
func goalSections(goals []Goal) []Section {
	var out []Section
	for _, g := range goals {
		if s := goalMetrics[g.Metric].Section; !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
}
