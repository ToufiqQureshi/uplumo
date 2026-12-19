package plagiarism

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Copyscape Premium's price (copyscape.com/api-guide.php, Dec 2026): 3
// cents for the first 200 words and 1 cent for each further 100 words or
// part of them.
const (
	copyscapeBaseWords = 200
	copyscapeStepWords = 100
	copyscapeBaseUSD   = 0.03
	copyscapeStepUSD   = 0.01
)

// copyscapeUSD is what Copyscape charges for a text of words words.
func copyscapeUSD(words int) float64 {
	steps := 0
	if words > copyscapeBaseWords {
		steps = (words - copyscapeBaseWords + copyscapeStepWords - 1) / copyscapeStepWords
	}
	return math.Round((copyscapeBaseUSD+float64(steps)*copyscapeStepUSD)*100) / 100
}

// Copyscape searches the public web for a text. One Search is one paid
// call; it is never retried.
type Copyscape struct {
	Endpoint string // https://www.copyscape.com/api/
	User     string
	Key      string
	Client   *http.Client
}

// CopyscapeResult is one page that carries the text.
type CopyscapeResult struct {
	URL             string `json:"url"`
	Title           string `json:"title"`
	Snippet         string `json:"textsnippet"`
	MinWordsMatched int    `json:"minwordsmatched"`
}

// CopyscapeAnswer is one search's answer and what Copyscape charged.
type CopyscapeAnswer struct {
	Results []CopyscapeResult
	CostUSD float64
}

// ErrCopyscape means Copyscape refused or failed the search.
var ErrCopyscape = errors.New("copyscape search failed")

// Search checks text, leaving out the customer's own site, and never
// spends more than limitUSD (Copyscape refuses a search above it).
func (c *Copyscape) Search(ctx context.Context, text, ownSite string, limitUSD float64) (CopyscapeAnswer, error) {
	form := url.Values{
		"u": {c.User}, "k": {c.Key}, "o": {"csearch"}, "e": {"UTF-8"}, "f": {"json"},
		"t": {text}, "l": {strconv.FormatFloat(limitUSD, 'f', 2, 64)},
	}
	if ownSite != "" {
		form.Set("i", ownSite)
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return CopyscapeAnswer{}, fmt.Errorf("build copyscape request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.Client.Do(req)
	if err != nil {
		return CopyscapeAnswer{}, fmt.Errorf("%w: %w", ErrCopyscape, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return CopyscapeAnswer{}, fmt.Errorf("%w: read answer: %w", ErrCopyscape, err)
	}
	var answer struct {
		Error  string            `json:"error"`
		Cost   json.Number       `json:"cost"`
		Result []CopyscapeResult `json:"result"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &answer) != nil {
		return CopyscapeAnswer{}, fmt.Errorf("%w: status %d", ErrCopyscape, resp.StatusCode)
	}
	cost, _ := answer.Cost.Float64()
	if answer.Error != "" {
		return CopyscapeAnswer{CostUSD: cost}, fmt.Errorf("%w: %s", ErrCopyscape, answer.Error)
	}
	return CopyscapeAnswer{Results: answer.Result, CostUSD: cost}, nil
}
