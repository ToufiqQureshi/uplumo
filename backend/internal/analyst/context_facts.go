package analyst

import (
	"context"
	"fmt"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/projectcontext"
)

// FactFromContext marks a fact read from the project's Context page, which
// the owner and connected AI agents write. It is edited there, not here.
const FactFromContext = "context"

// knownFacts is everything GrowMy knows about the business: the facts saved
// here, then what the project's Context page says. One business has one
// memory, so GrowMy never asks what the Context page already answers.
func (s *Service) knownFacts(ctx context.Context, org, projectID string) ([]Fact, error) {
	facts, err := s.facts(ctx, s.DB, org, projectID)
	if err != nil {
		return nil, err
	}
	pc, err := projectcontext.Load(ctx, s.DB, projectID)
	if err != nil {
		return nil, fmt.Errorf("read project context: %w", err)
	}
	return append(facts, contextFacts(pc)...), nil
}

// contextFacts turns the Context page into at most five facts of at most
// maxFactRunes each, so it adds a bounded amount to every answer's prompt.
// Writing preferences and research notes are left out: they are not facts
// about the business.
func contextFacts(pc projectcontext.ProjectContext) []Fact {
	var out []Fact
	add := func(id, topic, text string) {
		text = truncate(strings.Join(strings.Fields(text), " "), maxFactRunes)
		if text != "" {
			out = append(out, Fact{ID: "ctx_" + id, Topic: topic, Fact: text, Source: FactFromContext})
		}
	}
	for _, sec := range pc.Sections {
		switch sec.Key {
		case "business_overview":
			add(sec.Key, TopicBusiness, sec.Content)
		case "current_goal":
			add(sec.Key, TopicOther, prefixed("Current goal: ", sec.Content))
		case "positioning":
			add(sec.Key, TopicOther, prefixed("Positioning: ", sec.Content))
		}
	}
	var rivals []string
	for _, c := range pc.Competitors {
		if c.Name != nil && strings.TrimSpace(*c.Name) != "" {
			rivals = append(rivals, fmt.Sprintf("%s (%s)", strings.TrimSpace(*c.Name), c.Domain))
		} else {
			rivals = append(rivals, c.Domain)
		}
	}
	if len(rivals) > 0 {
		add("competitors", TopicCompetitors, "Competitors: "+strings.Join(rivals, ", "))
	}
	var pages []string
	for _, p := range pc.KeyPages {
		pages = append(pages, fmt.Sprintf("%s (%s)", p.URL, p.Role))
	}
	if len(pages) > 0 {
		add("key_pages", TopicPages, "Key pages: "+strings.Join(pages, ", "))
	}
	return out
}

func prefixed(label, text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return label + text
}
