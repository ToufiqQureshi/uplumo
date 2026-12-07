package opportunities

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// maxSteps is the most steps one card shows.
const maxSteps = 3

// BuildSteps writes one to three concrete steps from the candidate's numbers
// and what was bought for it. Every sentence is built from data; with no
// enrichment the card keeps its first step from the Search Console numbers.
// A free card has its own steps and never shows bought detail.
func BuildSteps(c Candidate, e *Enrichment) []string {
	switch c.Kind {
	case KindDroppedPage:
		return droppedSteps(c)
	case KindForeignHosts:
		return foreignSteps(c)
	}
	steps := []string{leadStep(c)}
	if e != nil {
		if s := headingGapStep(e); s != "" {
			steps = append(steps, s)
		}
		if s := questionsStep(e); s != "" {
			steps = append(steps, s)
		}
		if s := snippetStep(e); s != "" {
			steps = append(steps, s)
		}
	}
	return steps[:min(len(steps), maxSteps)]
}

func leadStep(c Candidate) string {
	m := c.Metrics
	more := fmt.Sprintf("about %s more clicks a month", number(c.Impact))
	curveNote := "from your own click rates"
	if m.FallbackCurve {
		curveNote = "from typical click rates, as your site has too few searches at that position to measure its own"
	}
	switch c.Kind {
	case KindStriking:
		subject := fmt.Sprintf("“%s”", c.Query)
		if m.QueryCount > 1 {
			subject = fmt.Sprintf("“%s” and %d related searches", c.Query, m.QueryCount-1)
		}
		return fmt.Sprintf("Strengthen this page for %s: it ranks at position %s. Reaching position %d would bring %s (%s).",
			subject, one(m.Position), int(m.TargetPosition), more, curveNote)
	case KindCTRGap:
		return fmt.Sprintf("Rewrite the title and meta description: “%s” gets %s clicks at position %s, while your own searches there get %s. That is %s.",
			c.Query, percent(m.CTR), one(m.Position), percent(m.ExpectedCTR), more)
	case KindCannibalization:
		others := "another page"
		if len(m.CompetingPages) > 0 {
			others = strings.Join(m.CompetingPages, ", ")
		}
		return fmt.Sprintf("Pick one main page for “%s”: %s and %s both show for it. Merge the weaker page into the main one, or link it there, to gain %s (%s).",
			c.Query, c.Page, others, more, curveNote)
	case KindDecay:
		first, last := 0.0, 0.0
		if n := len(m.ClicksByWindow); n > 0 {
			first, last = m.ClicksByWindow[0], m.ClicksByWindow[n-1]
		}
		return fmt.Sprintf("Refresh this page: its clicks fell from %s to %s over the last two periods. Update the facts, dates and examples, and win back %s.",
			whole(first), whole(last), more)
	case KindWeakPage:
		return fmt.Sprintf("Expand this page to answer “%s”: it ranks at position %s, far down. A page that reaches position %d would bring %s (%s).",
			c.Query, one(m.Position), int(m.TargetPosition), more, curveNote)
	default:
		return fmt.Sprintf("Write a new article for “%s”: none of your pages ranks for it (best position %s). A page that reaches position %d would bring %s (%s).",
			c.Query, one(m.Position), int(m.TargetPosition), more, curveNote)
	}
}

// droppedSteps is what to do about a page Google no longer shows. It is a
// check, not a rewrite: the page may simply be gone.
func droppedSteps(c Candidate) []string {
	m := c.Metrics
	first, last := 0.0, 0.0
	if n := len(m.ClicksByWindow); n > 0 {
		first, last = m.ClicksByWindow[0], m.ClicksByWindow[n-1]
	}
	return []string{
		fmt.Sprintf("This page dropped out of Google: its clicks fell from %s to %s and Google showed it in no search in the last %d days.", whole(first), whole(last), m.WindowDays),
		"Check that the page still loads and can be indexed: open it, then use URL Inspection in Search Console.",
		"If you removed it on purpose, redirect it to the closest page or ignore this card.",
	}
}

// foreignSteps warns about traffic on hosts the website does not use itself.
func foreignSteps(c Candidate) []string {
	hosts := make([]string, len(c.Metrics.Hosts))
	for i, h := range c.Metrics.Hosts {
		hosts[i] = fmt.Sprintf("%s (%s clicks)", h.Host, whole(h.Clicks))
	}
	return []string{
		fmt.Sprintf("Google sent traffic to pages on subdomains you may not run: %s. Check they are yours; unknown subdomains can mean spam or a hacked DNS record.", strings.Join(hosts, ", ")),
		"Open one of the pages. If it is not yours, remove its DNS record at your domain provider, then ask Google to remove the address in Search Console (Removals).",
	}
}

// headingGapStep names the section most of the top results have and the
// customer's page lacks. For a new article it names the most common section.
func headingGapStep(e *Enrichment) string {
	pages := 0
	counts := map[string]int{}
	display := map[string]string{}
	for _, p := range e.Competitors {
		if len(p.Headings) == 0 {
			continue
		}
		pages++
		seen := map[string]bool{}
		for _, h := range p.Headings {
			key := headingKey(h)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			counts[key]++
			if _, ok := display[key]; !ok {
				display[key] = strings.TrimSpace(h)
			}
		}
	}
	if pages == 0 {
		return ""
	}
	need := min(2, pages)
	var own []string
	for _, h := range e.OwnHeadings {
		own = append(own, headingKey(h))
	}
	type candidate struct {
		key   string
		count int
	}
	var missing []candidate
	for key, n := range counts {
		if n < need || slices.ContainsFunc(own, func(o string) bool {
			return o == key || strings.Contains(o, key) || strings.Contains(key, o) && o != ""
		}) {
			continue
		}
		missing = append(missing, candidate{key, n})
	}
	if len(missing) == 0 {
		return ""
	}
	slices.SortFunc(missing, func(a, b candidate) int {
		if a.count != b.count {
			return b.count - a.count
		}
		return strings.Compare(a.key, b.key)
	})
	best := missing[0]
	return fmt.Sprintf("Add a section on “%s”: %d of the top %d results have it.", display[best.key], best.count, pages)
}

func questionsStep(e *Enrichment) string {
	if !e.Features.PeopleAlsoAsk || len(e.Questions) == 0 {
		return ""
	}
	return fmt.Sprintf("Add an FAQ: Google shows People Also Ask for this keyword, for example “%s”.", e.Questions[0])
}

func snippetStep(e *Enrichment) string {
	switch {
	case e.Features.FeaturedSnippet:
		return "Google shows a featured snippet for this keyword: put a short, direct answer right under a clear heading."
	case e.Features.AIOverview:
		return "Google shows an AI Overview for this keyword: state the answer plainly in the first lines of the page."
	}
	return ""
}

// headingKey compares headings loosely: lower case, letters and digits only
// joined by single spaces.
func headingKey(h string) string {
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(h) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r > 127 && !isSpaceOrPunct(r) {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			space = false
			b.WriteRune(r)
		} else {
			space = true
		}
	}
	return b.String()
}

func isSpaceOrPunct(r rune) bool {
	return strings.ContainsRune(" ‘’“”–—…", r)
}

// whole is a click count as a whole number: a page cannot lose "0.0" clicks.
func whole(v float64) string { return fmt.Sprintf("%.0f", math.Max(math.Round(v), 0)) }

func one(v float64) string { return fmt.Sprintf("%.1f", v) }

func percent(v float64) string { return fmt.Sprintf("%.1f%%", v*100) }

// number rounds to a whole number, with one decimal under ten.
func number(v float64) string {
	if v < 10 {
		return fmt.Sprintf("%.1f", math.Max(v, 0))
	}
	return fmt.Sprintf("%.0f", math.Round(v))
}
