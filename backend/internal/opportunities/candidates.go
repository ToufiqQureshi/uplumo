package opportunities

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// Rules are the cut-offs the opportunity finder uses. They sit in one place;
// every one is a position, a count or a multiple, never a price.
type Rules struct {
	// StrikingMin and StrikingMax bound "almost on page one".
	StrikingMin, StrikingMax float64
	// StrikingTarget is the position an improved page is assumed to reach.
	StrikingTarget int
	// ContentGapBeyond is the position past which a question or long search
	// has no page that ranks for it.
	ContentGapBeyond float64
	// ContentGapTarget is the position a new article is assumed to reach.
	ContentGapTarget int
	// ContentGapFloorShare is the share of the normal impressions floor that
	// a question or long search needs: they are rare searches, so the floor is
	// lower than for the rest.
	ContentGapFloorShare float64
	// CommercialBoost multiplies the score of a buying or comparing search.
	CommercialBoost float64
	// DaysPerMonth turns the analysis window into a month.
	DaysPerMonth float64
}

// DefaultRules returns the production rules.
func DefaultRules() Rules {
	return Rules{
		StrikingMin: 8, StrikingMax: 20, StrikingTarget: 5,
		ContentGapBeyond: 20, ContentGapTarget: 8, ContentGapFloorShare: 0.5,
		CommercialBoost: 1.2, DaysPerMonth: 30.4,
	}
}

// fallbackCTR is the typical click rate at positions 1-10, used only when the
// site has too few searches at a position to measure its own. It is a rounded
// reading of public click-through studies, not a figure from this site, so a
// card that used it says "typical click rates".
var fallbackCTR = [11]float64{0, 0.28, 0.15, 0.11, 0.08, 0.065, 0.05, 0.04, 0.03, 0.025, 0.02}

// curve answers "what share of searches click at this position" from the
// site's own measured curve, falling back to typical rates per position.
type curve map[int]float64

func (c curve) at(position int) (ctr float64, fallback bool) {
	position = min(max(position, 1), 10)
	if v, ok := c[position]; ok && v > 0 {
		return v, false
	}
	return fallbackCTR[position], true
}

// SelectOptions are what one pick needs besides the Search Console data.
type SelectOptions struct {
	// Limit is how many opportunities the plan allows; it is the hard upper
	// bound of what is enriched and billed.
	Limit int
	// Languages choose the word lists (see LanguagesFor).
	Languages []string
	// Settled are dedupe keys of opportunities marked done or ignored recently.
	Settled map[string]bool
	Rules   Rules
}

// SelectCandidates finds every opportunity in the site's data, ranks them by
// the extra clicks a month they could bring, and keeps the top Limit. One
// search appears once, as its best opportunity.
func SelectCandidates(in *gsc.OpportunityInputs, opt SelectOptions) []Candidate {
	if in == nil || !in.Connected || opt.Limit <= 0 {
		return nil
	}
	rules := opt.Rules
	if rules == (Rules{}) {
		rules = DefaultRules()
	}
	classify := NewClassifier(opt.Languages)
	months := float64(in.WindowDays) / rules.DaysPerMonth
	if months <= 0 {
		months = 1
	}
	ctr := curve(in.CTRCurve)
	var all []Candidate
	add := func(c Candidate) {
		if c.Impact <= 0 || math.IsNaN(c.Impact) {
			return
		}
		c.Metrics.WindowDays = in.WindowDays
		c.Metrics.Question = classify.IsQuestion(c.Query)
		c.Metrics.LongQuery = IsLong(c.Query)
		c.Metrics.Commercial = classify.IsCommercial(c.Query)
		c.Score = c.Impact
		if c.Metrics.Commercial {
			c.Score *= rules.CommercialBoost
		}
		if c.Kind == KindDecay {
			c.DedupeKey = "p:" + c.Page
		} else {
			c.DedupeKey = "q:" + strings.ToLower(strings.Join(strings.Fields(c.Query), " "))
		}
		all = append(all, c)
	}
	topQuery := map[string]string{} // page -> the search that brings it most clicks
	topClicks := map[string]float64{}
	for _, q := range in.Queries {
		top := topPage(q)
		for _, p := range q.Pages {
			if p.Clicks > topClicks[p.Page] {
				topClicks[p.Page], topQuery[p.Page] = p.Clicks, q.Query
			}
		}
		if q.Impressions < in.MinImpressions {
			// A question or long search is a rare one: a lower floor.
			isRare := classify.IsQuestion(q.Query) || IsLong(q.Query)
			if !isRare || q.Impressions < in.MinImpressions*rules.ContentGapFloorShare {
				continue
			}
		}
		qCTR := ratio(q.Clicks, q.Impressions)
		switch {
		case q.Position > rules.ContentGapBeyond && (classify.IsQuestion(q.Query) || IsLong(q.Query)):
			target, fb := ctr.at(rules.ContentGapTarget)
			add(Candidate{Kind: KindContentGap, Query: q.Query, Page: top.Page,
				Impact:  (q.Impressions*target - q.Clicks) / months,
				Metrics: Metrics{Position: q.Position, TargetPosition: float64(rules.ContentGapTarget), Clicks: q.Clicks, Impressions: q.Impressions, CTR: qCTR, ExpectedCTR: target, FallbackCurve: fb}})
		case q.Position >= rules.StrikingMin && q.Position <= rules.StrikingMax && q.Impressions >= in.MinImpressions:
			target, fb := ctr.at(rules.StrikingTarget)
			add(Candidate{Kind: KindStriking, Query: q.Query, Page: top.Page,
				Impact:  (q.Impressions*target - q.Clicks) / months,
				Metrics: Metrics{Position: q.Position, TargetPosition: float64(rules.StrikingTarget), Clicks: q.Clicks, Impressions: q.Impressions, CTR: qCTR, ExpectedCTR: target, FallbackCurve: fb}})
		}
	}
	for _, g := range in.CTRGaps {
		add(Candidate{Kind: KindCTRGap, Query: g.Query, Page: g.Page, Impact: g.PossibleClicks / months,
			Metrics: Metrics{Position: g.Position, TargetPosition: g.Position, Clicks: g.Clicks, Impressions: g.Impressions, CTR: g.CTR, ExpectedCTR: g.ExpectedCTR}})
	}
	for _, c := range in.Cannibalization {
		best, others := math.MaxFloat64, []string{}
		for _, p := range c.Pages {
			best = math.Min(best, p.Position)
			if p.Page != c.Leader {
				others = append(others, p.Page)
			}
		}
		targetPos := max(int(math.Round(best))-1, 1)
		target, fb := ctr.at(targetPos)
		add(Candidate{Kind: KindCannibalization, Query: c.Query, Page: c.Leader,
			Impact:  (c.Impressions*target - c.Clicks) / months,
			Metrics: Metrics{Position: best, TargetPosition: float64(targetPos), Clicks: c.Clicks, Impressions: c.Impressions, CTR: ratio(c.Clicks, c.Impressions), ExpectedCTR: target, FallbackCurve: fb, CompetingPages: others}})
	}
	if in.DecayAvailable {
		for _, d := range in.Decaying {
			// The lost clicks span two windows of the analysis length.
			add(Candidate{Kind: KindDecay, Query: topQuery[d.Page], Page: d.Page, Impact: d.LostClicks / (2 * months),
				Metrics: Metrics{Clicks: d.Clicks[2], ClicksByWindow: d.Clicks[:]}})
		}
	}

	slices.SortFunc(all, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.DedupeKey, b.DedupeKey), cmp.Compare(string(a.Kind), string(b.Kind)))
	})
	seen := map[string]bool{}
	var out []Candidate
	for _, c := range all {
		if opt.Settled[c.DedupeKey] || seen[c.DedupeKey] {
			continue
		}
		// A decaying page and a search on it are different cards, but one
		// search is only ever one card.
		seen[c.DedupeKey] = true
		out = append(out, c)
		if len(out) == opt.Limit {
			break
		}
	}
	return out
}

func topPage(q gsc.OpportunityQuery) gsc.OpportunityPage {
	if len(q.Pages) == 0 {
		return gsc.OpportunityPage{}
	}
	return slices.MaxFunc(q.Pages, func(a, b gsc.OpportunityPage) int {
		return cmp.Or(cmp.Compare(a.Impressions, b.Impressions), cmp.Compare(b.Page, a.Page))
	})
}

func ratio(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}
