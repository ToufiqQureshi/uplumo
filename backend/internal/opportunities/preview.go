package opportunities

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

type Preview struct {
	StartDate string        `json:"startDate"`
	EndDate   string        `json:"endDate"`
	Truncated bool          `json:"truncated"`
	Items     []PreviewItem `json:"items"`
}

type PreviewItem struct {
	Kind       Kind          `json:"kind"`
	Page       string        `json:"page"`
	Query      string        `json:"query"`
	Evidence   []QueryMetric `json:"evidence"`
	PageClicks []float64     `json:"pageClicks,omitempty"`
	OtherPages []string      `json:"otherPages,omitempty"`
	NextStep   string        `json:"nextStep"`
}

// Preview runs the existing candidate selection on filtered Search Console
// data. It makes at most six free Google reads and has no write or paid path.
func (s *Service) Preview(ctx context.Context, org, project string, filters gsc.OpportunityFilters) (Preview, error) {
	if s.Source == nil {
		return Preview{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	limit, err := s.limit(ctx, org)
	if err != nil {
		return Preview{}, fmt.Errorf("read preview plan limit: %w", err)
	}
	if limit <= 0 {
		return Preview{}, ErrPlanRequired
	}
	p, err := s.Store.ProjectInfo(ctx, org, project)
	if err != nil {
		return Preview{}, err
	}
	in, err := s.Source.GetFilteredOpportunityInputs(ctx, org, project, filters)
	if err != nil {
		return Preview{}, err
	}
	if in == nil || !in.Connected {
		return Preview{}, ErrNotConnected
	}
	// When a search filter is active, a page missing from these rows only
	// means its matching searches disappeared. It may still be on Google.
	if strings.TrimSpace(filters.IncludeQueries) != "" || strings.TrimSpace(filters.ExcludeQueries) != "" {
		scoped := *in
		scoped.Decaying = make([]gsc.Decay, 0, len(in.Decaying))
		for _, row := range in.Decaying {
			if row.Impressions > 0 {
				scoped.Decaying = append(scoped.Decaying, row)
			}
		}
		in = &scoped
	}
	candidates := SelectCandidates(in, SelectOptions{Limit: limit, Domain: p.Domain, Languages: LanguagesFor(p.LanguageCode, p.LocationCode), RecentLosses: true})
	return buildPreview(in, candidates, OwnHost(p.Domain)), nil
}

func buildPreview(in *gsc.OpportunityInputs, candidates []Candidate, own string) Preview {
	out := Preview{StartDate: in.StartDate, EndDate: in.EndDate, Truncated: in.Truncated, Items: make([]PreviewItem, 0, len(candidates))}
	byQuery := make(map[string]gsc.OpportunityQuery, len(in.Queries))
	for _, q := range in.Queries {
		byQuery[q.Query] = q
	}
	for _, c := range candidates {
		if c.Kind == KindForeignHosts {
			continue
		}
		item := PreviewItem{Kind: c.Kind, Page: c.Page, Query: c.Query, Evidence: []QueryMetric{}, PageClicks: c.Metrics.ClicksByWindow, OtherPages: c.Metrics.CompetingPages, NextStep: previewStep(c)}
		if c.Kind == KindCannibalization {
			item.OtherPages = slices.DeleteFunc(slices.Clone(item.OtherPages), func(page string) bool { return foreign(page, own) })
			if len(item.OtherPages) == 0 {
				continue
			}
		}
		add := func(query string) {
			for _, page := range byQuery[query].Pages {
				if page.Page == c.Page {
					item.Evidence = append(item.Evidence, QueryMetric{Query: query, Clicks: page.Clicks, Impressions: page.Impressions, Position: page.Position})
					break
				}
			}
		}
		if len(c.Metrics.Queries) == 0 {
			add(c.Query)
		} else {
			for _, evidence := range c.Metrics.Queries {
				add(evidence.Query)
			}
		}
		out.Items = append(out.Items, item)
	}
	return out
}

func previewStep(c Candidate) string {
	switch c.Kind {
	case KindCTRGap:
		return "Review the title and short description people see on Google. Make it clear what they will find on this page when they search for the phrase shown."
	case KindStriking, KindWeakPage:
		return "Find where this page answers the search shown. Put a clear answer near the top, and add or update the section that covers what people are looking for."
	case KindCannibalization:
		return "Pick the page that best answers this search. Make that page the main answer and link to it from the other pages where the link helps readers."
	case KindDecay:
		switch c.Metrics.ChangeReason {
		case gsc.ReasonCTRFell:
			return "Fewer views turned into clicks. Compare the title and description people see on Google with the search shown, and make the page's answer clearer."
		case gsc.ReasonRankFell:
			return "This page appeared lower in Google. Check whether it still answers the search shown, and update the section that answers it."
		case gsc.ReasonFewerSearches:
			return "Google showed this page less often. Check that the page still opens and that Google can show it. Then check whether the drop also affected other pages on the same topic."
		}
		return "Check that the page loads, then review the sections people used to find through Google. Update outdated details and check the click trend after Google picks up the changes."
	case KindDroppedPage:
		return "Check if the page still opens. If it does, ask whoever manages your site to check whether Google can show it again."
	default:
		return "Check whether you already have a page that can answer this search. If you don't, outline a page that answers it directly."
	}
}
