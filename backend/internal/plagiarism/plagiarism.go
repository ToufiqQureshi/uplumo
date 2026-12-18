// Package plagiarism checks whether a draft's text already appears on other
// websites. It samples the draft's most distinctive sentences, searches
// each on Google as an exact phrase (DataForSEO live results, one budgeted
// operation) and reports the pages that carry them.
//
// The customer pays the flat price in plans.PlagiarismCheckCredits, shown
// before the click, and only when at least one search answered. The same
// text on the same website is answered from the saved result for a week,
// free.
package plagiarism

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

const (
	// maxSentences is how many sentences one check searches.
	maxSentences = 6
	// minWords is the shortest text worth checking.
	minWords = 60
	// maxTextRunes bounds the text a check reads.
	maxTextRunes = 100_000
	// phraseWords bounds one searched phrase. Google matches a quoted phrase
	// of about 15 words reliably; a whole long sentence comes back with
	// loosely related pages only (live, 18 Dec 2026).
	phraseWords = 14
	// reuseFor is how long a saved result answers the same text, free.
	reuseFor = 7 * 24 * time.Hour
	serpPath = "/v3/serp/google/organic/live/advanced"
)

// ValidationError is a message for the customer.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

// ErrTooShort means the text is too short to check.
var ErrTooShort = ValidationError(fmt.Sprintf("Write at least %d words before checking for copied text.", minWords))

// Searcher runs one budgeted DataForSEO operation: one hold for the whole
// check, the customer charged what work returns.
type Searcher interface {
	DoBudgetedWithDelivery(ctx context.Context, organizationID string, feature spend.Feature, ceilingUSD float64, work func(dataforseo.DoBudgetedRequest) (float64, error)) error
}

// Service checks drafts. PriceUSD is the flat price in provider dollars
// (plans.PlagiarismCheckCredits converted by billing), held and charged once.
type Service struct {
	DB       *pgxpool.Pool
	DFS      Searcher
	PriceUSD float64
	Now      func() time.Time
}

// Input is one check: the text and the website it belongs to.
type Input struct {
	Text string `json:"text"`
}

// Source is a page that carries at least one of the checked sentences.
type Source struct {
	URL       string `json:"url"`
	Domain    string `json:"domain"`
	Title     string `json:"title"`
	Sentences int    `json:"sentences"`
}

// Sentence is one checked sentence and where it was found.
type Sentence struct {
	Text  string   `json:"text"`
	Found []string `json:"found"`
	// Searched is false when its search failed: it does not count.
	Searched bool `json:"searched"`
}

// Result is what the screen shows.
type Result struct {
	Checked int `json:"checked"`
	Found   int `json:"found"`
	// Original is the share of searched sentences found nowhere else, 0-100.
	Original  int        `json:"original"`
	Sentences []Sentence `json:"sentences"`
	Sources   []Source   `json:"sources"`
	Credits   int64      `json:"credits"`
	Reused    bool       `json:"reused"`
	CheckedAt time.Time  `json:"checkedAt"`
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Check runs one check, or answers it from a saved result.
func (s *Service) Check(ctx context.Context, org, projectID string, in Input) (Result, error) {
	text := strings.TrimSpace(in.Text)
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > maxTextRunes {
		return Result{}, ValidationError("Check a text under 100,000 characters.")
	}
	if len(strings.Fields(text)) < minWords {
		return Result{}, ErrTooShort
	}
	site, err := s.site(ctx, org, projectID)
	if err != nil {
		return Result{}, err
	}
	// "v3": checks saved before loose Google matches were filtered out and
	// phrases were cut to Google's length are
	// not reused.
	sum := sha256.Sum256([]byte("v3:" + strings.Join(strings.Fields(strings.ToLower(text)), " ")))
	hash := hex.EncodeToString(sum[:])
	if saved, ok, err := s.saved(ctx, projectID, hash); err != nil || ok {
		return saved, err
	}
	phrases := pickSentences(text, maxSentences)
	if len(phrases) == 0 {
		return Result{}, ValidationError("No full sentences to check: write the text in sentences of at least eight words.")
	}
	out := Result{Sentences: make([]Sentence, len(phrases))}
	sourceRows := map[string]*Source{}
	var mu sync.Mutex
	err = s.DFS.DoBudgetedWithDelivery(ctx, org, spend.AIWriting, s.PriceUSD, func(request dataforseo.DoBudgetedRequest) (float64, error) {
		var wg sync.WaitGroup
		for i, phrase := range phrases {
			out.Sentences[i] = Sentence{Text: phrase, Found: []string{}}
			body, err := json.Marshal([]map[string]any{{"keyword": `"` + phrase + `"`, "location_code": site.location, "language_code": site.language, "depth": 10}})
			if err != nil {
				return 0, fmt.Errorf("encode plagiarism search: %w", err)
			}
			wg.Go(func() {
				raw, err := request("POST", serpPath, body, false)
				if err != nil {
					return
				}
				pages := otherSites(raw, phrase, site.domain)
				mu.Lock()
				defer mu.Unlock()
				out.Sentences[i].Searched = true
				for _, p := range pages {
					out.Sentences[i].Found = append(out.Sentences[i].Found, p.URL)
					row, ok := sourceRows[p.URL+"|"+p.Title]
					if !ok {
						row = &Source{URL: p.URL, Domain: p.Domain, Title: p.Title}
						sourceRows[p.URL+"|"+p.Title] = row
					}
					row.Sentences++
				}
			})
		}
		wg.Wait()
		for _, sentence := range out.Sentences {
			if sentence.Searched {
				// One search answered: the check is delivered, at its price.
				return s.PriceUSD, nil
			}
		}
		return 0, fmt.Errorf("%w: no plagiarism search answered", dataforseo.ErrNothingDelivered)
	})
	if err != nil {
		return Result{}, err
	}
	for _, sentence := range out.Sentences {
		if !sentence.Searched {
			continue
		}
		out.Checked++
		if len(sentence.Found) > 0 {
			out.Found++
		}
	}
	if out.Checked > 0 {
		out.Original = 100 * (out.Checked - out.Found) / out.Checked
	}
	for _, row := range sourceRows {
		out.Sources = append(out.Sources, *row)
	}
	slices.SortFunc(out.Sources, func(a, b Source) int {
		if a.Sentences != b.Sentences {
			return b.Sentences - a.Sentences
		}
		return strings.Compare(a.URL, b.URL)
	})
	out.Sources = out.Sources[:min(len(out.Sources), 20)]
	if out.Sources == nil {
		out.Sources = []Source{}
	}
	out.Credits = spend.CreditsCharged(ctx) + spend.RifzaCreditsCharged(ctx)
	out.CheckedAt = s.now().UTC()
	if err := s.save(ctx, org, projectID, hash, out); err != nil {
		return Result{}, err
	}
	return out, nil
}

type siteInfo struct {
	domain   string
	location int
	language string
}

func (s *Service) site(ctx context.Context, org, projectID string) (siteInfo, error) {
	var out siteInfo
	err := s.DB.QueryRow(ctx, `SELECT COALESCE(domain, ''), location_code, language_code FROM projects
		WHERE id = $1 AND organization_id = $2 AND archived_at IS NULL`, projectID, org).Scan(&out.domain, &out.location, &out.language)
	if errors.Is(err, pgx.ErrNoRows) {
		return siteInfo{}, ValidationError("Project not found.")
	}
	if err != nil {
		return siteInfo{}, fmt.Errorf("read project for plagiarism check: %w", err)
	}
	out.domain = bareHost(out.domain)
	return out, nil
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

var sentenceEnd = regexp.MustCompile(`[.!?।。]+["”')\]]*\s+|\n+`)

// pickSentences chooses up to n distinctive sentences spread through the
// text: whole sentences of 8 or more words, without links, longest first
// within each part, so a copied passage anywhere is likely to be sampled.
func pickSentences(text string, n int) []string {
	var candidates []string
	seen := map[string]bool{}
	for _, raw := range sentenceEnd.Split(text, -1) {
		raw = strings.TrimRight(strings.TrimSpace(raw), ".!?।。\"”')]")
		words := strings.Fields(raw)
		if len(words) < 8 || strings.Contains(raw, "http") || strings.Contains(raw, `"`) {
			continue
		}
		letters := 0
		for _, r := range raw {
			if unicode.IsLetter(r) {
				letters++
			}
		}
		if letters < 30 {
			continue
		}
		phrase := strings.Join(words[:min(len(words), phraseWords)], " ")
		key := strings.ToLower(phrase)
		if seen[key] {
			continue
		}
		seen[key] = true
		candidates = append(candidates, phrase)
	}
	if len(candidates) <= n {
		return candidates
	}
	// One pick from each of n equal parts: the longest sentence there.
	out := make([]string, 0, n)
	for part := range n {
		lo, hi := part*len(candidates)/n, (part+1)*len(candidates)/n
		best := candidates[lo]
		for _, c := range candidates[lo:hi] {
			if len(c) > len(best) {
				best = c
			}
		}
		out = append(out, best)
	}
	return out
}

type page struct{ URL, Domain, Title string }

// matchWords is how many consecutive words of a phrase a result's snippet
// must show to count as a copy. Google answers a quoted phrase it cannot
// find with loosely related pages, so a result counts only when its own
// text carries the phrase.
const matchWords = 6

// otherSites reads the organic results of one search for phrase: the pages
// on other websites whose title or snippet carries the phrase. Google often
// returns its own redirect link; the real page's address is then read from
// the breadcrumb.
func otherSites(raw json.RawMessage, phrase, own string) []page {
	var env struct {
		Tasks []struct {
			Result []struct {
				Items []struct {
					Type        string   `json:"type"`
					URL         string   `json:"url"`
					Domain      string   `json:"domain"`
					Title       string   `json:"title"`
					Breadcrumb  string   `json:"breadcrumb"`
					Description string   `json:"description"`
					Highlighted []string `json:"highlighted"`
				} `json:"items"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Tasks) == 0 || len(env.Tasks[0].Result) == 0 {
		return nil
	}
	runs := wordRuns(phrase, matchWords)
	var out []page
	for _, item := range env.Tasks[0].Result[0].Items {
		link := item.URL
		if u, err := url.Parse(link); err == nil && bareHost(u.Host) == "google.com" && u.Path == "/goto" {
			link, _, _ = strings.Cut(item.Breadcrumb, " ")
		}
		host := bareHost(link)
		if item.Type != "organic" || !strings.HasPrefix(link, "http") || host == "" || host == "google.com" || (own != "" && (host == own || strings.HasSuffix(host, "."+own))) {
			continue
		}
		text := " " + strings.Join(normalWords(item.Title+" "+item.Description+" "+strings.Join(item.Highlighted, " ")), " ") + " "
		if !slices.ContainsFunc(runs, func(run string) bool { return strings.Contains(text, run) }) {
			continue
		}
		out = append(out, page{URL: link, Domain: host, Title: item.Title})
	}
	return out
}

// wordRuns lists every run of n consecutive words of s, padded with spaces
// so a match never starts or ends inside a word.
func wordRuns(s string, n int) []string {
	words := normalWords(s)
	if len(words) < n {
		return nil
	}
	runs := make([]string, 0, len(words)-n+1)
	for i := 0; i+n <= len(words); i++ {
		runs = append(runs, " "+strings.Join(words[i:i+n], " ")+" ")
	}
	return runs
}

// normalWords lowercases s and splits it into words of letters and digits.
func normalWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r)
	})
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
