package opportunities

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
)

// Drafts is the Content Editor's draft store.
type Drafts interface {
	Get(ctx context.Context, projectID, id string) (contenteditor.Draft, error)
	Save(ctx context.Context, projectID string, input contenteditor.Input) (contenteditor.Draft, error)
	Delete(ctx context.Context, projectID, id string) error
}

// maxOutlineHeadings bounds the headings a new article starts with.
const maxOutlineHeadings = 8

var slugGaps = regexp.MustCompile(`[^\p{L}\p{M}\p{N}]+`)

// NewArticleInput is the first draft of a new article for a card: the keyword
// as target, the People Also Ask questions and the sections most top results
// share as headings. It is only text; no paid call is made to build it.
func NewArticleInput(o Opportunity) contenteditor.Input {
	keyword := strings.Join(strings.Fields(o.Query), " ")
	title := keyword
	if r, size := utf8.DecodeRuneInString(keyword); size > 0 {
		title = strings.ToUpper(string(r)) + keyword[size:]
	}
	var headings []string
	seen := map[string]bool{}
	add := func(text string) {
		text = strings.Join(strings.Fields(text), " ")
		key := strings.ToLower(text)
		if text == "" || seen[key] || len(headings) >= maxOutlineHeadings {
			return
		}
		seen[key] = true
		headings = append(headings, text)
	}
	if o.Enrichment != nil {
		for _, q := range o.Enrichment.Questions {
			add(q)
		}
		type shared struct {
			text  string
			pages int
		}
		counts := map[string]*shared{}
		var order []string
		for _, page := range o.Enrichment.Competitors {
			onPage := map[string]bool{}
			for _, h := range page.Headings {
				h = strings.Join(strings.Fields(h), " ")
				key := strings.ToLower(h)
				if h == "" || onPage[key] {
					continue
				}
				onPage[key] = true
				if counts[key] == nil {
					counts[key] = &shared{text: h}
					order = append(order, key)
				}
				counts[key].pages++
			}
		}
		slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(counts[b].pages, counts[a].pages) })
		for _, key := range order {
			if counts[key].pages >= 2 {
				add(counts[key].text)
			}
		}
	}
	slug := strings.Trim(slugGaps.ReplaceAllString(strings.ToLower(keyword), "-"), "-")
	if r := []rune(slug); len(r) > 80 {
		slug = strings.Trim(string(r[:80]), "-")
	}
	var content strings.Builder
	for _, h := range headings {
		content.WriteString("## " + h + "\n\n")
	}
	return contenteditor.Input{Title: title, TargetKeyword: keyword, Slug: slug, Content: content.String()}
}

// OpenDraft returns the Content Editor draft for a "Write new article" card,
// making it the first time only. Clicks at once on one server share one call
// (singleflight); across servers the draft id is claimed with a compare and
// set, and a draft that lost the race is deleted, so the card ends with one
// draft. A draft the customer deleted is made again.
func (s *Service) OpenDraft(ctx context.Context, org, projectID, id string) (string, error) {
	if s.Drafts == nil {
		return "", ErrUnavailable
	}
	if _, err := s.Store.ProjectInfo(ctx, org, projectID); err != nil {
		return "", err
	}
	draftID, err, _ := s.draftFlights.Do(org+"\x00"+projectID+"\x00"+id, func() (any, error) {
		return s.openDraft(ctx, org, projectID, id)
	})
	if err != nil {
		return "", err
	}
	return draftID.(string), nil
}

func (s *Service) openDraft(ctx context.Context, org, projectID, id string) (string, error) {
	o, err := s.Store.Opportunity(ctx, org, projectID, id)
	if err != nil {
		return "", err
	}
	if o.DraftID != "" {
		if _, err := s.Drafts.Get(ctx, projectID, o.DraftID); err == nil {
			return o.DraftID, nil
		} else if !errors.Is(err, contenteditor.ErrNotFound) {
			return "", fmt.Errorf("read draft: %w", err)
		}
	}
	draft, err := s.Drafts.Save(ctx, projectID, NewArticleInput(o))
	if err != nil {
		return "", err
	}
	won, err := s.Store.ClaimDraft(ctx, org, projectID, id, o.DraftID, draft.ID)
	if err != nil {
		_ = s.Drafts.Delete(ctx, projectID, draft.ID)
		return "", err
	}
	if won {
		return draft.ID, nil
	}
	// Another server made this card's draft first: keep theirs.
	_ = s.Drafts.Delete(ctx, projectID, draft.ID)
	current, err := s.Store.Opportunity(ctx, org, projectID, id)
	if err != nil {
		return "", err
	}
	if current.DraftID == "" {
		return "", errors.New("the card's draft was not saved")
	}
	return current.DraftID, nil
}

// ClaimDraft sets a card's draft id only if it still holds old (the id this
// caller read), and reports whether this caller won.
func (s Store) ClaimDraft(ctx context.Context, org, projectID, id, old, draftID string) (bool, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE go_opportunities SET draft_id = $5
		WHERE id = $1 AND project_id = $2 AND organization_id = $3 AND COALESCE(draft_id, '') = $4`, id, projectID, org, old, draftID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("save draft id: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}
