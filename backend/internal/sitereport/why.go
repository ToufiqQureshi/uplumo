package sitereport

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

// whyShift is how far (as a share of the earlier value) a factor must move
// before it is named as a reason. A smaller move is reported as "stayed".
const whyShift = 0.05

// whyPositionShift is the average-position move worth naming, the same
// half a place the "Average position" highlight uses.
const whyPositionShift = 0.5

// clicksChanged returns the Search Console totals of both windows when there
// is an earlier window to explain a change against. A previous window with
// fewer than minCompareBase impressions is too small to explain anything.
func clicksChanged(s Snapshot) (cur, prev Totals, ok bool) {
	q := s.Search
	if q == nil || !q.HasPrevious || q.Previous.Impressions < minCompareBase || math.Abs(q.Current.Clicks-q.Previous.Clicks) < 1 {
		return Totals{}, Totals{}, false
	}
	return q.Current, q.Previous, true
}

// visitsFell returns the website visits of both windows when they fell.
func visitsFell(s Snapshot) (cur, prev float64, ok bool) {
	t := s.Site
	if t == nil {
		return 0, 0, false
	}
	cur, prev = deref(t.Totals["sessions"]), deref(t.PrevTotals["sessions"])
	return cur, prev, prev >= minCompareBase && prev-cur >= 1
}

func moveVerb(rose bool, up, down string) string {
	if rose {
		return up
	}
	return down
}

func moveTone(good bool) string {
	if good {
		return "up"
	}
	return "down"
}

const (
	reasonNone = iota
	reasonImpressions
	reasonCTR
)

// mainReason names the factor that pushed clicks the way they went. Clicks
// are impressions times click-through rate, so each factor contributes the
// log of its ratio. Only a factor moving in the direction of the clicks can
// be the reason; when both moved the other way (or barely) there is none.
func mainReason(cur, prev Totals) int {
	dir := cur.Clicks - prev.Clicks
	contribution := func(now, before float64) float64 {
		if now <= 0 || before <= 0 {
			return 0
		}
		return math.Log(now / before)
	}
	minimum := math.Log1p(whyShift)
	best, size := reasonNone, minimum
	for _, f := range []struct {
		reason      int
		now, before float64
	}{{reasonImpressions, cur.Impressions, prev.Impressions}, {reasonCTR, cur.CTR, prev.CTR}} {
		c := contribution(f.now, f.before)
		if c*dir > 0 && math.Abs(c) >= size {
			best, size = f.reason, math.Abs(c)
		}
	}
	return best
}

// whyClicks explains a change in Google clicks from the Search Console
// totals of both windows: did the site get shown less (impressions), did
// fewer people click (click-through rate) or did it rank lower (position).
// When clicks fell it also lists the searches, pages and countries that lost
// the most. Every line is a number from the snapshot; with no earlier
// numbers there is no block.
func whyClicks(s Snapshot) []lineGroup {
	cur, prev, ok := clicksChanged(s)
	if !ok {
		return nil
	}
	rose := cur.Clicks > prev.Clicks
	title := moveVerb(rose, "Why clicks grew", "Why clicks fell")
	impressions := (cur.Impressions - prev.Impressions) / prev.Impressions
	var ctr float64
	if prev.CTR > 0 {
		ctr = (cur.CTR - prev.CTR) / prev.CTR
	}
	head := Highlight{Tone: moveTone(rose), Anchor: "search",
		Title: "Clicks " + moveVerb(rose, "grew ", "fell ") + withChange(prev.Clicks, cur.Clicks, "")}
	switch mainReason(cur, prev) {
	case reasonImpressions:
		head.Detail = "Mostly because the site was shown " + moveVerb(impressions > 0, "more", "less") + " in Google Search (impressions " + changeText(prev.Impressions, cur.Impressions) + ")."
	case reasonCTR:
		head.Detail = "Mostly because " + moveVerb(ctr > 0, "more", "fewer") + " of the people who saw the site clicked (click-through rate " + moveVerb(ctr > 0, "rose", "fell") + " from " + Percent(prev.CTR*100) + " to " + Percent(cur.CTR*100) + ")."
	}
	lines := []Highlight{head}
	if math.Abs(impressions) >= whyShift {
		lines = append(lines, Highlight{Tone: moveTone(impressions > 0), Anchor: "search",
			Title:  "Impressions " + moveVerb(impressions > 0, "grew ", "fell ") + withChange(prev.Impressions, cur.Impressions, ""),
			Detail: "People saw the site in Google Search " + moveVerb(impressions > 0, "more", "less") + " often."})
	} else {
		lines = append(lines, Highlight{Tone: "flat", Anchor: "search", Title: "Impressions stayed about the same: " + arrow(prev.Impressions, cur.Impressions),
			Detail: "The site was shown in Google Search about as often."})
	}
	if prev.CTR > 0 {
		if math.Abs(ctr) >= whyShift {
			lines = append(lines, Highlight{Tone: moveTone(ctr > 0), Anchor: "search",
				Title:  "Click-through rate " + moveVerb(ctr > 0, "rose", "fell") + " from " + Percent(prev.CTR*100) + " to " + Percent(cur.CTR*100),
				Detail: moveVerb(ctr > 0, "More", "Fewer") + " of the people who saw the site clicked it."})
		} else {
			lines = append(lines, Highlight{Tone: "flat", Anchor: "search", Title: "Click-through rate stayed at " + Percent(cur.CTR*100),
				Detail: "People who saw the site clicked it about as often."})
		}
	}
	if prev.Position > 0 && cur.Position > 0 {
		if diff := cur.Position - prev.Position; math.Abs(diff) >= whyPositionShift {
			lines = append(lines, Highlight{Tone: moveTone(diff < 0), Anchor: "search",
				Title:  "Average position moved " + Position(prev.Position) + " → " + Position(cur.Position),
				Detail: "The site ranked " + moveVerb(diff < 0, "higher", "lower") + " in Google's results."})
		} else {
			lines = append(lines, Highlight{Tone: "flat", Anchor: "search", Title: "Average position stayed near " + Position(cur.Position),
				Detail: "The site ranked about the same in Google's results."})
		}
	}
	if !rose {
		q := s.Search
		if len(q.Losses) > 0 {
			lines = append(lines, Highlight{Tone: "down", Anchor: "search", Title: "Searches that lost the most clicks", Detail: clickMoves(q.Losses, quoted)})
		}
		if len(q.PageLosses) > 0 {
			lines = append(lines, Highlight{Tone: "down", Anchor: "search", Title: "Pages that lost the most clicks", Detail: clickMoves(q.PageLosses, shortURL)})
		}
		var lost []Change
		for _, c := range q.Countries {
			if c.Prev != nil && c.Prev.Clicks-c.Clicks >= 1 {
				lost = append(lost, Change{Key: strings.ToUpper(c.Key), Clicks: c.Clicks, PrevClicks: c.Prev.Clicks})
			}
		}
		slices.SortFunc(lost, func(a, b Change) int {
			return cmp.Compare(a.Clicks-a.PrevClicks, b.Clicks-b.PrevClicks)
		})
		if len(lost) > 0 {
			lines = append(lines, Highlight{Tone: "down", Anchor: "search", Title: "Countries that lost the most clicks", Detail: clickMoves(lost, func(k string) string { return k })})
		}
	}
	return []lineGroup{{Title: title, Lines: lines}}
}

// whyVisits lists where website visits were lost when they fell: the
// channel and the landing page that lost the most.
func whyVisits(s Snapshot) []lineGroup {
	cur, prev, ok := visitsFell(s)
	if !ok {
		return nil
	}
	lines := []Highlight{{Tone: "down", Anchor: "traffic", Title: "Visits fell " + withChange(prev, cur, "")}}
	lines = append(lines, trafficLosses(s.Site)...)
	return []lineGroup{{Title: "Why visits fell", Lines: lines}}
}

// trafficLosses are the channel and the landing page that lost the most visits.
func trafficLosses(t *SiteTraffic) []Highlight {
	var out []Highlight
	_, loss := biggestMoves(t.Channels, t.PrevChannels, "sessionDefaultChannelGroup", "sessions", false)
	if loss.key != "" {
		out = append(out, Highlight{Tone: "down", Anchor: "traffic", Title: loss.key + " lost the most visits", Detail: withChange(loss.before, loss.after, "visits")})
	}
	_, loss = biggestMoves(t.LandingPages, t.PrevLandingPages, "landingPage", "sessions", true)
	if loss.key != "" {
		out = append(out, Highlight{Tone: "down", Anchor: "traffic", Title: "Landing page that dropped most: " + loss.key, Detail: withChange(loss.before, loss.after, "visits")})
	}
	return out
}
