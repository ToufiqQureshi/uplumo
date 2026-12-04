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
// making it the first time only. The card's row is locked while the draft is
// made, so two clicks at once give one draft; a draft the customer deleted is
// made again.
func (s *Service) OpenDraft(ctx context.Context, org, projectID, id string) (string, error) {
	if s.Drafts == nil {
		return "", ErrUnavailable
	}
	if _, err := s.Store.ProjectInfo(ctx, org, projectID); err != nil {
		return "", err
	}
	tx, err := s.Store.DB.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin open draft: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var existing string
	err = tx.QueryRow(ctx, `SELECT COALESCE(draft_id, '') FROM go_opportunities
		WHERE id = $1 AND project_id = $2 AND organization_id = $3 FOR UPDATE`, id, projectID, org).Scan(&existing)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("lock opportunity: %w", err)
	}
	if existing != "" {
		if _, err := s.Drafts.Get(ctx, projectID, existing); err == nil {
			return existing, nil
		} else if !errors.Is(err, contenteditor.ErrNotFound) {
			return "", fmt.Errorf("read draft: %w", err)
		}
	}
	o, err := s.Store.Opportunity(ctx, org, projectID, id)
	if err != nil {
		return "", err
	}
	draft, err := s.Drafts.Save(ctx, projectID, NewArticleInput(o))
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `UPDATE go_opportunities SET draft_id = $4 WHERE id = $1 AND project_id = $2 AND organization_id = $3`, id, projectID, org, draft.ID); err != nil {
		_ = s.Drafts.Delete(ctx, projectID, draft.ID)
		return "", fmt.Errorf("save draft id: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		_ = s.Drafts.Delete(ctx, projectID, draft.ID)
		return "", fmt.Errorf("commit draft id: %w", err)
	}
	return draft.ID, nil
}
