package sitereport

import "math"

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
func goalRows(goals []Goal, snap Snapshot) []goalRow {
	var out []goalRow
	for _, g := range goals {
		m := goalMetrics[g.Metric]
		row := goalRow{Label: m.Label, Target: Number(g.Target)}
		value, ok := goalValue(g.Metric, snap)
		if !ok {
			row.Missing = sectionSources[m.Section] + " has no data for this period."
			out = append(out, row)
			continue
		}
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
