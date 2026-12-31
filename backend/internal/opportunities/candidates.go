package opportunities

import (
	"cmp"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// Rules are the cut-offs the opportunity finder uses. They sit in one place;
// every one is a position, a count or a multiple, never a price.
type Rules struct {
	// StrikingMin and StrikingMax bound "almost on page one". They are the
	// same positions the Google Search screens use (gsc.StrikingMinPosition).
	StrikingMin, StrikingMax float64
	// StrikingTarget is the position an improved page is assumed to reach.
	StrikingTarget int
	// ContentGapBeyond is the position past which a question or long search
	// has no page that ranks well for it.
	ContentGapBeyond float64
	// ContentGapTarget is the position a new or expanded page is assumed to reach.
	ContentGapTarget int
	// ContentGapFloorShare is the share of the normal impressions floor that
	// a question or long search needs: they are rare searches, so the floor is
	// lower than for the rest.
	ContentGapFloorShare float64
	// CommercialBoost multiplies the score of a buying or comparing search.
	CommercialBoost float64
	// DaysPerMonth turns the analysis window into a month.
	DaysPerMonth float64
	// FloorPercentile and FloorMin set the impressions a search needs to be
	// judged: the site's own FloorPercentile (0 to 1) of impressions per search,
	// never below FloorMin. A small site has small numbers, so a fixed floor
	// of 20 would hide every search it has; a larger site's floor rises with it.
	FloorPercentile float64
	FloorMin        float64
	// FloorMax keeps the floor from growing past the free analysis' own 20, so
	// a few huge searches on a small list never hide the rest.
	FloorMax float64
	// MinImpactClicks is the least extra clicks a month a card must be worth.
	// Below it the card is never shown and nothing is bought for it.
	MinImpactClicks float64
	// TopQueries is how many related searches a grouped card lists.
	TopQueries int
	// MaxDropped is how many "page dropped out of Google" cards one run shows.
	MaxDropped int
	// MaxHosts is how many foreign hosts the warning card names.
	MaxHosts int
}

// DefaultRules returns the production rules.
func DefaultRules() Rules {
	return Rules{
		StrikingMin: gsc.StrikingMinPosition, StrikingMax: gsc.StrikingMaxPosition, StrikingTarget: 5,
		ContentGapBeyond: gsc.StrikingMaxPosition, ContentGapTarget: 8, ContentGapFloorShare: 0.5,
		CommercialBoost: 1.2, DaysPerMonth: 30.4,
		FloorPercentile: 0.5, FloorMin: 3, FloorMax: 20, MinImpactClicks: 1,
		TopQueries: 5, MaxDropped: 3, MaxHosts: 10,
	}
}

// impressionsFloor is how many impressions a search needs to be judged on
// this site: the site's own percentile of impressions per search, never
// below FloorMin.
func (r Rules) impressionsFloor(queries []gsc.OpportunityQuery) float64 {
	if len(queries) == 0 {
		return r.FloorMin
	}
	impressions := make([]float64, len(queries))
	for i, q := range queries {
		impressions[i] = q.Impressions
	}
	slices.Sort(impressions)
	at := int(math.Floor(float64(len(impressions)-1) * min(max(r.FloorPercentile, 0), 1)))
	return math.Min(math.Max(r.FloorMin, impressions[at]), math.Max(r.FloorMax, r.FloorMin))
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
	// bound of what is enriched and billed. Free cards (Kind.Free) cost
	// nothing and are not counted in it.
	Limit int
	// Languages choose the word lists (see LanguagesFor).
	Languages []string
	// Settled are dedupe keys of opportunities marked done or ignored recently.
	Settled map[string]bool
	Rules   Rules
	// Domain is the website's own address. Only pages on it (and its www.)
	// become normal opportunities; pages on other hosts of the Search Console
	// property are left out and reported once. Empty means "cannot tell".
	Domain string
	// RecentLosses adds a two-period comparison when the caller shows the
	// latest measured losses alongside the longer-running declines.
	RecentLosses bool
}

// OwnHost is the website's host without a scheme, path, port or www.
func OwnHost(domain string) string {
	domain = strings.ToLower(strings.TrimSpace(domain))
	if domain == "" {
		return ""
	}
	if !strings.Contains(domain, "://") {
		domain = "https://" + domain
	}
	u, err := url.Parse(domain)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSuffix(u.Hostname(), "."), "www.")
}

// pageHost reports the host a page URL is on, www. removed. A path without a
// host (a relative page) has none.
func pageHost(page string) string {
	u, err := url.Parse(strings.TrimSpace(page))
	if err != nil || u.Host == "" {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSuffix(strings.ToLower(u.Hostname()), "."), "www.")
}

// foreign says whether a page sits on a host other than the website's own.
func foreign(page, own string) bool {
	if own == "" || page == "" {
		return false
	}
	host := pageHost(page)
	return host != "" && host != own
}

type strikeMember struct {
	q      gsc.OpportunityQuery
	impact float64
}

// SelectCandidates finds every opportunity in the site's data, ranks the paid
// ones by the extra clicks a month they could bring, and keeps the top Limit.
// One search appears once, as its best opportunity. Searches that rank
// almost on page one on the same page are one card carrying all of them. A
// card worth less than Rules.MinImpactClicks is never kept. Free cards (the
// subdomain warning, pages that dropped out of Google) come on top of Limit.
func SelectCandidates(in *gsc.OpportunityInputs, opt SelectOptions) []Candidate {
	if in == nil || !in.Connected || opt.Limit <= 0 {
		return nil
	}
	rules := opt.Rules
	if rules == (Rules{}) {
		rules = DefaultRules()
	}
	own := OwnHost(opt.Domain)
	classify := NewClassifier(opt.Languages)
	months := float64(in.WindowDays) / rules.DaysPerMonth
	if months <= 0 {
		months = 1
	}
	floor := rules.impressionsFloor(in.Queries)
	ctr := curve(in.CTRCurve)
	viable := func(impact float64) bool { return impact >= rules.MinImpactClicks && !math.IsNaN(impact) }
	var all []Candidate
	add := func(c Candidate) {
		if !viable(c.Impact) {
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
			c.DedupeKey = queryKey(c.Query)
		}
		all = append(all, c)
	}

	topQuery := map[string]string{} // page -> the search that brings it most clicks
	topClicks := map[string]float64{}
	pageClicks := map[string]float64{} // every page's clicks in the window, for the warning
	var order []string                 // pages in first-seen order, so groups come out the same every run
	groups := map[string][]strikeMember{}
	for _, q := range in.Queries {
		page, anyPage := topOwnPage(q, own)
		for _, p := range q.Pages {
			pageClicks[p.Page] += p.Clicks
			if p.Clicks > topClicks[p.Page] {
				topClicks[p.Page], topQuery[p.Page] = p.Clicks, q.Query
			}
		}
		if anyPage && page == "" {
			continue // every page this search showed is on a host that is not the website's
		}
		rare := classify.IsQuestion(q.Query) || IsLong(q.Query)
		if q.Impressions < floor && (!rare || q.Impressions < floor*rules.ContentGapFloorShare) {
			continue // a question or long search is a rare one: a lower floor
		}
		qCTR := ratio(q.Clicks, q.Impressions)
		switch {
		case q.Position > rules.ContentGapBeyond && rare:
			target, fb := ctr.at(rules.ContentGapTarget)
			kind := KindContentGap // no page of the site ranks for it
			if page != "" {
				kind = KindWeakPage // a page ranks, far down: improve it, do not write another
			}
			add(Candidate{Kind: kind, Query: q.Query, Page: page,
				Impact:  (q.Impressions*target - q.Clicks) / months,
				Metrics: Metrics{Position: q.Position, TargetPosition: float64(rules.ContentGapTarget), Clicks: q.Clicks, Impressions: q.Impressions, CTR: qCTR, ExpectedCTR: target, FallbackCurve: fb}})
		case q.Position >= rules.StrikingMin && q.Position <= rules.StrikingMax && q.Impressions >= floor && page != "":
			target, _ := ctr.at(rules.StrikingTarget)
			impact := (q.Impressions*target - q.Clicks) / months
			if impact <= 0 {
				continue
			}
			if _, ok := groups[page]; !ok {
				order = append(order, page)
			}
			groups[page] = append(groups[page], strikeMember{q: q, impact: impact})
		}
	}
	covered := map[string]bool{} // searches a grouped card already carries
	for _, page := range order {
		c, ok := strikingCard(page, groups[page], ctr, rules)
		if !ok || !viable(c.Impact) {
			continue
		}
		for _, m := range groups[page] {
			covered[queryKey(m.q.Query)] = true
		}
		add(c)
	}

	for _, g := range in.CTRGaps {
		if foreign(g.Page, own) || covered[queryKey(g.Query)] {
			continue
		}
		add(Candidate{Kind: KindCTRGap, Query: g.Query, Page: g.Page, Impact: g.PossibleClicks / months,
			Metrics: Metrics{Position: g.Position, TargetPosition: g.Position, Clicks: g.Clicks, Impressions: g.Impressions, CTR: g.CTR, ExpectedCTR: g.ExpectedCTR}})
	}
	for _, c := range in.Cannibalization {
		if foreign(c.Leader, own) || covered[queryKey(c.Query)] {
			continue
		}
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

	var dropped []Candidate
	hostClicks := map[string]float64{} // foreign host -> clicks seen on it
	hostPage := map[string]string{}    // foreign host -> its page with most clicks
	hostBest := map[string]float64{}
	seeForeign := func(page string, clicks float64) {
		if clicks <= 0 {
			return
		}
		host := pageHost(page)
		hostClicks[host] += clicks
		if clicks > hostBest[host] {
			hostBest[host], hostPage[host] = clicks, page
		}
	}
	if in.DecayAvailable {
		for _, d := range in.Decaying {
			if foreign(d.Page, own) {
				// A page on someone else's host is not ours to refresh. Its
				// earlier clicks still count toward the warning below.
				seen := slices.Max(d.Clicks[:])
				if seen > pageClicks[d.Page] {
					pageClicks[d.Page] = seen
				}
				continue
			}
			impact := d.LostClicks / (2 * months) // the lost clicks span two windows
			metrics := Metrics{Clicks: d.Clicks[2], ClicksByWindow: d.Clicks[:]}
			if d.Impressions <= 0 {
				// Gone from Google: not a page to refresh but one to check.
				if viable(impact) {
					c := Candidate{Kind: KindDroppedPage, Page: d.Page, Impact: impact, Score: impact, Metrics: metrics, DedupeKey: "p:" + d.Page}
					c.Metrics.WindowDays = in.WindowDays
					dropped = append(dropped, c)
				}
				continue
			}
			add(Candidate{Kind: KindDecay, Query: topQuery[d.Page], Page: d.Page, Impact: impact, Metrics: metrics})
		}
	}
	if opt.RecentLosses {
		for _, change := range in.LosingPages {
			if change.Severity == gsc.SeverityMinor || foreign(change.Page, own) {
				continue
			}
			add(Candidate{Kind: KindDecay, Page: change.Page, Query: topQuery[change.Page], Impact: (change.PrevClicks - change.Clicks) / months,
				Metrics: Metrics{Clicks: change.Clicks, ClicksByWindow: []float64{change.PrevClicks, change.Clicks}, ChangeReason: change.Reason}})
		}
	}
	foreignPages := make([]string, 0)
	for page := range pageClicks {
		if foreign(page, own) {
			foreignPages = append(foreignPages, page)
		}
	}
	slices.Sort(foreignPages) // the same page wins a tie on every run
	for _, page := range foreignPages {
		seeForeign(page, pageClicks[page])
	}

	slices.SortFunc(all, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(a.DedupeKey, b.DedupeKey), cmp.Compare(string(a.Kind), string(b.Kind)))
	})
	seen := map[string]bool{}
	var out []Candidate
	paid := 0
	for _, c := range all {
		if opt.Settled[c.DedupeKey] || seen[c.DedupeKey] {
			continue
		}
		// A decaying page and a search on it are different cards, but one
		// search is only ever one card.
		seen[c.DedupeKey] = true
		out = append(out, c)
		if paid++; paid == opt.Limit {
			break
		}
	}

	slices.SortFunc(dropped, func(a, b Candidate) int {
		return cmp.Or(cmp.Compare(b.Impact, a.Impact), cmp.Compare(a.Page, b.Page))
	})
	for _, c := range dropped {
		if !opt.Settled[c.DedupeKey] && !seen[c.DedupeKey] && countKind(out, KindDroppedPage) < rules.MaxDropped {
			seen[c.DedupeKey] = true
			out = append(out, c)
		}
	}
	if warning, ok := foreignCard(hostClicks, hostPage, rules.MaxHosts); ok && !opt.Settled[warning.DedupeKey] {
		warning.Metrics.WindowDays = in.WindowDays
		out = append([]Candidate{warning}, out...)
	}
	return out
}

func countKind(cs []Candidate, k Kind) int {
	n := 0
	for _, c := range cs {
		if c.Kind == k {
			n++
		}
	}
	return n
}

// queryKey is the dedupe key of a search: the same words in any case or spacing.
func queryKey(query string) string {
	return "q:" + strings.ToLower(strings.Join(strings.Fields(query), " "))
}

// topOwnPage is the website's page a search showed on most. anyPage says the
// search had pages at all; with it true and an empty page, every one of them
// was on another host.
func topOwnPage(q gsc.OpportunityQuery, own string) (page string, anyPage bool) {
	var best gsc.OpportunityPage
	for _, p := range q.Pages {
		anyPage = true
		if foreign(p.Page, own) {
			continue
		}
		if best.Page == "" || cmp.Or(cmp.Compare(p.Impressions, best.Impressions), cmp.Compare(best.Page, p.Page)) > 0 {
			best = p
		}
	}
	return best.Page, anyPage
}

// strikingCard turns the searches that rank almost on page one on one page
// into one card: their clicks, impressions and impact are added up, the
// strongest search is the card's keyword, and the strongest few are listed.
func strikingCard(page string, members []strikeMember, ctr curve, rules Rules) (Candidate, bool) {
	if len(members) == 0 {
		return Candidate{}, false
	}
	slices.SortFunc(members, func(a, b strikeMember) int {
		return cmp.Or(cmp.Compare(b.impact, a.impact), cmp.Compare(b.q.Impressions, a.q.Impressions), cmp.Compare(a.q.Query, b.q.Query))
	})
	target, fallback := ctr.at(rules.StrikingTarget)
	var impact, clicks, impressions, weighted float64
	for _, m := range members {
		impact += m.impact
		clicks += m.q.Clicks
		impressions += m.q.Impressions
		weighted += m.q.Position * m.q.Impressions
	}
	byImpressions := slices.Clone(members)
	slices.SortFunc(byImpressions, func(a, b strikeMember) int {
		return cmp.Or(cmp.Compare(b.q.Impressions, a.q.Impressions), cmp.Compare(a.q.Query, b.q.Query))
	})
	var top []QueryMetric
	for _, m := range byImpressions[:min(len(byImpressions), max(rules.TopQueries, 1))] {
		top = append(top, QueryMetric{Query: m.q.Query, Impressions: m.q.Impressions, Clicks: m.q.Clicks, Position: m.q.Position})
	}
	return Candidate{Kind: KindStriking, Query: members[0].q.Query, Page: page, Impact: impact,
		Metrics: Metrics{Position: weighted / impressions, TargetPosition: float64(rules.StrikingTarget), Clicks: clicks, Impressions: impressions,
			CTR: ratio(clicks, impressions), ExpectedCTR: target, FallbackCurve: fallback, QueryCount: len(members), Queries: top}}, true
}

// foreignCard is the one free warning about hosts of the Search Console
// property that are not the website's own. The hosts come from the data.
func foreignCard(clicks map[string]float64, pages map[string]string, limit int) (Candidate, bool) {
	if len(clicks) == 0 {
		return Candidate{}, false
	}
	hosts := make([]HostTraffic, 0, len(clicks))
	for host, n := range clicks {
		hosts = append(hosts, HostTraffic{Host: host, Clicks: n, Page: pages[host]})
	}
	slices.SortFunc(hosts, func(a, b HostTraffic) int {
		return cmp.Or(cmp.Compare(b.Clicks, a.Clicks), cmp.Compare(a.Host, b.Host))
	})
	hosts = hosts[:min(len(hosts), max(limit, 1))]
	names := make([]string, len(hosts))
	for i, h := range hosts {
		names[i] = h.Host
	}
	slices.Sort(names)
	return Candidate{Kind: KindForeignHosts, Page: hosts[0].Page, DedupeKey: "h:" + strings.Join(names, ","),
		Metrics: Metrics{Hosts: hosts}}, true
}

func ratio(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}
