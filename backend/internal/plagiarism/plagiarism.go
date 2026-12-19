// Package plagiarism checks whether a draft's text already appears on other
// websites, through Copyscape Premium (a search of the whole public web).
//
// The price follows Copyscape's: a base for the first 200 words and a step
// for each further 100 words, converted to credits, shown before the click
// and charged only when Copyscape answered. The same text on the same
// website is answered from the saved result for a week, free.
package plagiarism

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

const (
	// minWords is the shortest text worth checking.
	minWords = 60
	// reuseFor is how long a saved result answers the same text, free.
	reuseFor = 7 * 24 * time.Hour
)

// ValidationError is a message for the customer.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

// ErrPriceChanged means the price shown before the click is not the price
// of the text sent, so nothing was bought.
var ErrPriceChanged = ValidationError("The price changed with your last edit. Check the new price and click again.")

// Service checks drafts. Credits converts provider dollars to credits the
// way the spend guard charges them (billing.CreditsForUSD).
type Service struct {
	DB        *pgxpool.Pool
	Copyscape *Copyscape
	Guard     spend.Guard
	Credits   func(usd float64) int64
	Now       func() time.Time
}

// Input is one check: the draft's plain text and the credits the screen
// showed for it.
type Input struct {
	Text    string `json:"text"`
	Credits int64  `json:"credits"`
}

// Source is a page that carries text from the draft.
type Source struct {
	URL     string `json:"url"`
	Domain  string `json:"domain"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
	// Words is how many of the draft's words the page carries, at least.
	Words int `json:"words"`
}

// Result is what the screen shows.
type Result struct {
	Words int `json:"words"`
	// Largest is the most words of the draft any one page carries.
	Largest   int       `json:"largest"`
	Sources   []Source  `json:"sources"`
	Credits   int64     `json:"credits"`
	Reused    bool      `json:"reused"`
	CheckedAt time.Time `json:"checkedAt"`
}

// Price is the credit table the screen shows before the click.
type Price struct {
	MinWords  int     `json:"minWords"`
	MaxWords  int     `json:"maxWords"`
	BaseWords int     `json:"baseWords"`
	StepWords int     `json:"stepWords"`
	Credits   []int64 `json:"credits"`
}

// Price lists the credits for every length up to plans.PlagiarismMaxWords:
// Credits[0] covers the first BaseWords words, each next entry one more
// StepWords.
func (s *Service) Price() Price {
	steps := (plans.PlagiarismMaxWords - copyscapeBaseWords + copyscapeStepWords - 1) / copyscapeStepWords
	out := Price{MinWords: minWords, MaxWords: plans.PlagiarismMaxWords, BaseWords: copyscapeBaseWords, StepWords: copyscapeStepWords, Credits: make([]int64, steps+1)}
	for i := range out.Credits {
		out.Credits[i] = s.Credits(copyscapeUSD(copyscapeBaseWords + i*copyscapeStepWords))
	}
	return out
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Check runs one check, or answers it from a saved result.
func (s *Service) Check(ctx context.Context, org, projectID string, in Input) (Result, error) {
	text := strings.Join(strings.Fields(in.Text), " ")
	if !utf8.ValidString(text) {
		return Result{}, ValidationError("The text could not be read.")
	}
	words := len(strings.Fields(text))
	if words < minWords {
		return Result{}, ValidationError(fmt.Sprintf("Write at least %d words before checking for copied text.", minWords))
	}
	if words > plans.PlagiarismMaxWords {
		return Result{}, ValidationError(fmt.Sprintf("Check at most %d words at a time.", plans.PlagiarismMaxWords))
	}
	site, err := s.site(ctx, org, projectID)
	if err != nil {
		return Result{}, err
	}
	sum := sha256.Sum256([]byte("copyscape:" + strings.ToLower(text)))
	hash := hex.EncodeToString(sum[:])
	if saved, ok, err := s.saved(ctx, projectID, hash); err != nil || ok {
		return saved, err
	}
	usd := copyscapeUSD(words)
	credits := s.Credits(usd)
	if in.Credits != credits {
		return Result{}, ErrPriceChanged
	}
	hold, err := s.Guard.Hold(ctx, spend.Request{OrganizationID: org, Feature: spend.AIWriting, Endpoint: "copyscape/csearch", IdempotencyKey: spend.ScopedKey(ctx, []byte(hash)), EstimateUSD: usd})
	if err != nil {
		return Result{}, err
	}
	found, searchErr := s.Copyscape.Search(ctx, text, site, usd)
	customerUSD := 0.0
	if searchErr == nil {
		customerUSD = usd
	}
	settle, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if err := spend.SettleProviderCost(settle, hold, found.CostUSD, customerUSD, "copyscape/csearch"); err != nil {
		return Result{}, errors.Join(searchErr, fmt.Errorf("record plagiarism check cost: %w", err))
	}
	if searchErr != nil {
		return Result{}, searchErr
	}
	out := Result{Words: words, Sources: []Source{}, Credits: credits, CheckedAt: s.now().UTC()}
	for _, r := range found.Results {
		host := bareHost(r.URL)
		if host == "" || (site != "" && (host == site || strings.HasSuffix(host, "."+site))) {
			continue
		}
		out.Sources = append(out.Sources, Source{URL: r.URL, Domain: host, Title: r.Title, Snippet: r.Snippet, Words: r.MinWordsMatched})
		out.Largest = max(out.Largest, min(r.MinWordsMatched, words))
	}
	slices.SortStableFunc(out.Sources, func(a, b Source) int { return b.Words - a.Words })
	if err := s.save(ctx, org, projectID, hash, out); err != nil {
		return Result{}, err
	}
	return out, nil
}

func (s *Service) site(ctx context.Context, org, projectID string) (string, error) {
	var domain string
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(domain, '') FROM projects
		WHERE id = $1 AND organization_id = $2 AND archived_at IS NULL`, projectID, org).Scan(&domain)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ValidationError("Project not found.")
	}
	if err != nil {
		return "", fmt.Errorf("read project for plagiarism check: %w", err)
	}
	return bareHost(domain), nil
}

func (s *Service) saved(ctx context.Context, projectID, hash string) (Result, bool, error) {
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT result FROM go_plagiarism_checks WHERE project_id = $1 AND text_hash = $2 AND created_at > $3`,
		projectID, hash, s.now().Add(-reuseFor)).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, false, nil
	}
	if err != nil {
		return Result{}, false, fmt.Errorf("read saved plagiarism check: %w", err)
	}
	var out Result
	if err := json.Unmarshal(raw, &out); err != nil {
		return Result{}, false, fmt.Errorf("decode saved plagiarism check: %w", err)
	}
	out.Credits, out.Reused = 0, true
	return out, true, nil
}

func (s *Service) save(ctx context.Context, org, projectID, hash string, r Result) error {
	raw, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("encode plagiarism check: %w", err)
	}
	save, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.DB.Exec(save, `INSERT INTO go_plagiarism_checks (organization_id, project_id, text_hash, result, created_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (project_id, text_hash) DO UPDATE SET result = EXCLUDED.result, created_at = EXCLUDED.created_at`,
		org, projectID, hash, raw, s.now()); err != nil {
		return fmt.Errorf("save plagiarism check: %w", err)
	}
	return nil
}

func bareHost(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Hostname(), "www.")
}
