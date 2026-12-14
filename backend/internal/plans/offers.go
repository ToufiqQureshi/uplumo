package plans

import (
	"fmt"
	"slices"
	"strconv"
)

// Limits every plan shares, stated on the plan cards. The features enforce
// these same values (audit.FreeMaxAuditPages, aisearch.MaxTrackedPrompts...),
// so a card never promises more than the product allows.
const (
	FreeAuditPages          = 50
	PaidAuditPages          = 10_000
	AIVisibilityQuestions   = 30
	AIVisibilityCompetitors = 5
)

// ClientReportsOffer is the title of the monthly client report line, on every
// plan that reads Google data (the report builds from it).
const ClientReportsOffer = "Client reports"

// Offer is one thing a plan includes: a short title and one line on what the
// customer gets from it.
type Offer struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
}

// Offers is every tool and capability the plan includes, in the order the
// plan cards list them. A detail carrying the plan's own numbers (rank
// tracking, opportunities) differs per plan, so a higher plan lists its
// bigger numbers as new.
func (d Definition) Offers() []Offer {
	offers := []Offer{
		{"Uplumo Analytics with AI traffic detection", "Visitors, leads and the visits ChatGPT, Perplexity and other AI assistants send you."},
		{"Content editor with SEO and AI-answer scores", "Score each draft for Google and for AI answers while you write."},
	}
	if d.Allows(FullAudit) {
		offers = append(offers, Offer{"Full site audit", fmt.Sprintf("Up to %s pages per audit: broken links, duplicate titles, redirects and missing alt text, with what to fix first.", groupThousands(PaidAuditPages))})
	} else {
		offers = append(offers, Offer{"Starter site audit", fmt.Sprintf("Up to %d pages, with what to fix first.", FreeAuditPages)})
	}
	add := func(items []featureOffer) {
		for _, item := range items {
			if d.Allows(item.feature) {
				offers = append(offers, item.offer)
			}
		}
	}
	add([]featureOffer{
		{GoogleData, Offer{"Google Search Console and Google Analytics", "Clicks, impressions and positions for every keyword and page, and what changed since the last period."}},
		{Keywords, Offer{"Keyword research and SERP analysis", "Search volume, difficulty and keyword ideas for any country, with Google's top 20 results."}},
		{Keywords, Offer{"Search briefs for every article", "The headings, topics and questions Google's top pages cover, before you write."}},
	})
	if d.Allows(RankTracking) {
		offers = append(offers, Offer{
			fmt.Sprintf("Rank tracking for %s keywords", groupThousands(d.TrackedKeywords)),
			fmt.Sprintf("Checked %s down to the top %d. See your position, who ranks above you, the competitor sites that beat you most, and AI Overview citations.", d.RankSchedule, d.MaxSerpDepth),
		})
	}
	if d.Allows(GoogleData) {
		offers = append(offers, Offer{ClientReportsOffer, "Compare month on month or year on year, and email each client their report every month."})
	}
	if d.WeeklyOpportunities > 0 {
		offers = append(offers, Offer{
			OpportunitiesHighlight(d.WeeklyOpportunities),
			"Picked from your Search Console data: pages close to page one, titles nobody clicks, pages losing clicks.",
		})
	}
	add([]featureOffer{
		{Publishing, Offer{FixItHighlight, "Connect your site once; every change keeps the old text so you can undo it."}},
		{Publishing, Offer{"Publish articles to WordPress", "Send a finished draft from the editor straight to your WordPress site."}},
		{IndexNow, Offer{"IndexNow submissions", "Tell Bing and other IndexNow engines about new or changed pages at once (not Google)."}},
		{AIWriting, Offer{"AI writing assistant", "Outlines, section drafts, FAQ answers, titles and tone or language changes, inside the editor."}},
		{AIVisibility, Offer{"AI Visibility", fmt.Sprintf("Track up to %d questions and %d competitors in ChatGPT, Gemini, Perplexity, Google AI Overviews, AI Mode and Claude: who AI recommends and which sources it cites.", AIVisibilityQuestions, AIVisibilityCompetitors)}},
		{Backlinks, Offer{"Backlink research", "Referring domains, new and lost links, top pages and spam score, for your site or any competitor's."}},
		{DomainResearch, Offer{"Competitor and domain research", "For any domain: the keywords it ranks for, its estimated traffic over 12 months and its competitors."}},
		{LocalVisibility, Offer{"Local Visibility on Google Maps", "Your Business Profile against the top 3: map rank grid, reviews, and a weekly watch on competitors."}},
		{WhiteLabel, Offer{"White-label reports", "Client reports under your own name, logo and colours."}},
	})
	return offers
}

type featureOffer struct {
	feature Feature
	offer   Offer
}

// Card is what a plan card lists: the plan below it (empty for the first)
// and only what this plan adds to that one.
type Card struct {
	Previous string
	Adds     []Offer
}

// Cards returns one Card per plan in catalog, in the same order.
func Cards(catalog []Definition) []Card {
	cards := make([]Card, len(catalog))
	var previous []Offer
	for i, plan := range catalog {
		offers := plan.Offers()
		cards[i].Adds = offers
		if i > 0 {
			cards[i].Previous = catalog[i-1].Name
			cards[i].Adds = slices.DeleteFunc(slices.Clone(offers), func(o Offer) bool { return slices.Contains(previous, o) })
		}
		previous = offers
	}
	return cards
}

// groupThousands writes n with comma thousands separators (10000 -> "10,000").
func groupThousands(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
