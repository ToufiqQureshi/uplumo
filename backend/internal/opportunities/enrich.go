package opportunities

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/market"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// DataForSEO endpoints, checked against docs.dataforseo.com in Dec 2026:
// keyword_overview takes up to 700 keywords of up to 80 characters; the
// Standard-queue task_post takes up to 100 tasks of one Google organic SERP;
// content_parsing/live takes exactly one page per request.
const (
	labsOverviewPath = "/v3/dataforseo_labs/google/keyword_overview/live"
	serpPostPath     = "/v3/serp/google/organic/task_post"
	serpGetPath      = "/v3/serp/google/organic/task_get/advanced/"
	parsePath        = "/v3/on_page/content_parsing/live"

	labsMaxKeywordRunes = 80
	// MaxKeywordRunes is the longest search that is enriched.
	MaxKeywordRunes = 120
	taskCreated     = 20100
	// parseConcurrency bounds the page reads sent at once inside one hold.
	parseConcurrency = 5
)

// DefaultPollWaits is the wait before each look at the queued SERPs. Standard
// queue tasks take about five minutes; a task still not ready after the last
// wait is left without a SERP (never re-bought).
var DefaultPollWaits = []time.Duration{3 * time.Minute, 2 * time.Minute, 2 * time.Minute, 2 * time.Minute, 2 * time.Minute, 2 * time.Minute}

// operator matches advanced search operators, which a SERP bills at five
// times the price. They are never sent.
var operator = regexp.MustCompile(`(?i)(allinanchor|allintext|allintitle|allinurl|cache|define|definition|filetype|id|inanchor|info|intext|intitle|inurl|link|site):`)

// Budgeter is the DataForSEO client's budgeted and free reads.
type Budgeter interface {
	DoBudgeted(ctx context.Context, organizationID string, feature spend.Feature, ceilingUSD float64, work func(dataforseo.DoBudgetedRequest) error) error
	DoUnmetered(ctx context.Context, method, path string, body []byte, retrySafe bool) (json.RawMessage, error)
}

// Enricher buys the detail for a run's keywords.
type Enricher struct {
	Client    Budgeter
	Logger    *slog.Logger
	PollWaits []time.Duration
	// Sleep waits between polls; nil uses a timer.
	Sleep func(ctx context.Context, d time.Duration) error
}

// EnrichRequest is one run's keywords, all in one market.
type EnrichRequest struct {
	Org          string
	RunID        string
	Keywords     []string
	LocationCode int
	LanguageCode string
	OwnDomain    string
	// Labs is whether Labs serves the market (see SupportsLabs).
	Labs bool
	// Free makes the run cost the customer nothing; the provider spend is
	// still held and recorded.
	Free bool
}

// SupportsSerp reports whether a SERP may be requested for the market:
// DataForSEO rejects (and still bills) a country or language it does not
// serve, so an unsupported market is never sent.
func SupportsSerp(locationCode int, languageCode string) bool {
	if _, ok := market.Lookup(locationCode); !ok {
		return false
	}
	return market.IsSupportedLanguageCode(languageCode) && market.IsLanguageServedForLocation(locationCode, languageCode)
}

// SupportsLabs reports whether Labs keyword data is served for the market.
func SupportsLabs(locationCode int, languageCode string) bool {
	return market.IsLabsLocationCode(locationCode) && market.IsLanguageServedForLocation(locationCode, languageCode)
}

// CleanKeyword returns the search as it is sent to the provider, or "" when
// it must not be: empty, too long, with control characters or a search
// operator (which bills five times).
func CleanKeyword(q string) string {
	q = strings.Join(strings.Fields(q), " ")
	if q == "" || utf8.RuneCountInString(q) > MaxKeywordRunes || operator.MatchString(q) {
		return ""
	}
	for _, r := range q {
		if unicode.IsControl(r) {
			return ""
		}
	}
	return q
}

// Enrich buys, for the given keywords, one keyword overview (all keywords in
// one task), one queued SERP each and up to three competitor pages each.
// Nothing is retried. Every keyword gets an entry; a part that could not be
// bought says so. The returned error is the first failure, for the log: the
// entries are usable either way.
func (e *Enricher) Enrich(ctx context.Context, req EnrichRequest) (map[string]*Enrichment, error) {
	out := make(map[string]*Enrichment, len(req.Keywords))
	for _, k := range req.Keywords {
		out[strings.ToLower(k)] = &Enrichment{
			FetchedAt: time.Now().UTC(), LabsStatus: PartNotBought, SerpStatus: PartNotBought,
			TopResults: []Result{}, Questions: []string{}, Competitors: []CompetitorPage{},
		}
	}
	if len(req.Keywords) == 0 || e == nil || e.Client == nil {
		return out, nil
	}
	if !SupportsSerp(req.LocationCode, req.LanguageCode) {
		for _, en := range out {
			en.LabsStatus, en.SerpStatus = PartUnsupported, PartUnsupported
		}
		return out, nil
	}
	enrichUSD, parseUSD := billing.OpportunityRunCeilings(len(req.Keywords), req.Labs)
	var firstErr error
	note := func(err error) {
		if err != nil && firstErr == nil {
			firstErr = err
		}
	}

	// Phase one: the keyword overview and the queued SERPs, under one hold.
	taskIDs := map[string]string{} // keyword -> task id
	phaseOne := func(request dataforseo.DoBudgetedRequest) error {
		if req.Labs {
			e.keywordOverview(request, req, out, note)
		} else {
			for _, en := range out {
				en.LabsStatus = PartUnsupported
			}
		}
		e.postSerps(request, req, out, taskIDs, note)
		return nil
	}
	note(e.budgeted(spend.WithStableIdempotencyKey(ctx, "opportunities:"+req.RunID+":a"), req, enrichUSD, phaseOne))
	if len(taskIDs) == 0 {
		return out, firstErr
	}

	// The queued SERPs are free to read once posted.
	note(e.collect(ctx, out, taskIDs))

	// Phase two: competitor headings for the top results, under a second hold.
	targets := e.parseTargets(req, out)
	if len(targets) == 0 {
		return out, firstErr
	}
	phaseTwo := func(request dataforseo.DoBudgetedRequest) error {
		// Page reads go in parallel (bounded) inside the one hold; each lands
		// in its own slot so the order stays that of the SERP.
		pages := make([]*CompetitorPage, len(targets))
		var wg sync.WaitGroup
		sem := make(chan struct{}, parseConcurrency)
		for i, t := range targets {
			wg.Go(func() {
				sem <- struct{}{}
				defer func() { <-sem }()
				if ctx.Err() != nil {
					return
				}
				body, _ := json.Marshal([]map[string]any{{"url": t.url, "enable_javascript": false}})
				payload, err := request(http.MethodPost, parsePath, body, false)
				if err != nil {
					return // one unreadable page loses only that page
				}
				if page, ok := parseHeadings(payload, t.url); ok {
					pages[i] = &page
				}
			})
		}
		wg.Wait()
		for i, page := range pages {
			if page != nil {
				out[targets[i].keyword].Competitors = append(out[targets[i].keyword].Competitors, *page)
			}
		}
		return ctx.Err()
	}
	note(e.budgeted(spend.WithStableIdempotencyKey(ctx, "opportunities:"+req.RunID+":b"), req, parseUSD, phaseTwo))
	return out, firstErr
}

// budgeted runs work under one hold. A free run is sponsored: Uplumo pays, so
// no credits are reserved (a workspace with none still gets it) or charged;
// the provider cost is still recorded.
func (e *Enricher) budgeted(ctx context.Context, req EnrichRequest, ceilingUSD float64, work func(dataforseo.DoBudgetedRequest) error) error {
	if ceilingUSD <= 0 {
		return nil
	}
	if req.Free {
		ctx = spend.WithSponsored(ctx)
	}
	return e.Client.DoBudgeted(ctx, req.Org, spend.KeywordResearch, ceilingUSD, work)
}

func (e *Enricher) keywordOverview(request dataforseo.DoBudgetedRequest, req EnrichRequest, out map[string]*Enrichment, note func(error)) {
	var keywords []string
	for _, k := range req.Keywords {
		if utf8.RuneCountInString(k) <= labsMaxKeywordRunes {
			keywords = append(keywords, k)
		}
	}
	if len(keywords) == 0 {
		return
	}
	body, _ := json.Marshal([]map[string]any{{
		"keywords": keywords, "location_code": req.LocationCode, "language_code": req.LanguageCode,
		"include_clickstream_data": false,
	}})
	payload, err := request(http.MethodPost, labsOverviewPath, body, false)
	if err != nil {
		note(fmt.Errorf("keyword overview: %w", err))
		for _, k := range keywords {
			out[strings.ToLower(k)].LabsStatus = PartUnavailable
		}
		return
	}
	var wire struct {
		Tasks []struct {
			StatusCode int `json:"status_code"`
			Result     []struct {
				Items []struct {
					Keyword string `json:"keyword"`
					Info    struct {
						Volume *int     `json:"search_volume"`
						CPC    *float64 `json:"cpc"`
					} `json:"keyword_info"`
					Properties struct {
						Difficulty *int `json:"keyword_difficulty"`
					} `json:"keyword_properties"`
					Intent struct {
						Main string `json:"main_intent"`
					} `json:"search_intent_info"`
				} `json:"items"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if json.Unmarshal(payload, &wire) != nil || len(wire.Tasks) == 0 || wire.Tasks[0].StatusCode != 20000 {
		note(errors.New("keyword overview returned an unusable answer"))
		for _, k := range keywords {
			out[strings.ToLower(k)].LabsStatus = PartUnavailable
		}
		return
	}
	for _, k := range keywords {
		out[strings.ToLower(k)].LabsStatus = PartOK // a keyword Google has no data for stays null
	}
	for _, result := range wire.Tasks[0].Result {
		for _, item := range result.Items {
			en, ok := out[strings.ToLower(strings.Join(strings.Fields(item.Keyword), " "))]
			if !ok {
				continue
			}
			if item.Info.Volume != nil && *item.Info.Volume >= 0 {
				en.Volume = item.Info.Volume
			}
			if item.Info.CPC != nil && *item.Info.CPC >= 0 {
				en.CPC = item.Info.CPC
			}
			if d := item.Properties.Difficulty; d != nil && *d >= 0 && *d <= 100 {
				en.Difficulty = d
			}
			switch item.Intent.Main {
			case "informational", "commercial", "transactional", "navigational":
				en.Intent = item.Intent.Main
			}
		}
	}
}

func (e *Enricher) postSerps(request dataforseo.DoBudgetedRequest, req EnrichRequest, out map[string]*Enrichment, taskIDs map[string]string, note func(error)) {
	tasks := make([]map[string]any, 0, len(req.Keywords))
	for i, k := range req.Keywords {
		tasks = append(tasks, map[string]any{
			"keyword": dataforseo.EscapeKeyword(k), "location_code": req.LocationCode, "language_code": req.LanguageCode,
			"device": "desktop", "depth": billing.OpportunitySerpDepth, "tag": strconv.Itoa(i),
			// On by default since 21 Dec 2026, and billed as one more SERP page.
			"resolve_poisoned_results": false,
		})
	}
	body, _ := json.Marshal(tasks)
	// Posting twice would bill twice, so it is never retried.
	payload, err := request(http.MethodPost, serpPostPath, body, false)
	if err != nil {
		note(fmt.Errorf("queue SERPs: %w", err))
		for _, en := range out {
			en.SerpStatus = PartUnavailable
		}
		return
	}
	var wire struct {
		Tasks []struct {
			ID         string `json:"id"`
			StatusCode int    `json:"status_code"`
			Data       struct {
				Tag string `json:"tag"`
			} `json:"data"`
		} `json:"tasks"`
	}
	if json.Unmarshal(payload, &wire) != nil {
		note(errors.New("queue SERPs returned an unusable answer"))
		for _, en := range out {
			en.SerpStatus = PartUnavailable
		}
		return
	}
	for _, t := range wire.Tasks {
		i, err := strconv.Atoi(t.Data.Tag)
		if err != nil || i < 0 || i >= len(req.Keywords) {
			continue
		}
		if t.StatusCode == taskCreated && t.ID != "" {
			taskIDs[strings.ToLower(req.Keywords[i])] = t.ID
		}
	}
	for _, k := range req.Keywords {
		if _, ok := taskIDs[strings.ToLower(k)]; !ok {
			out[strings.ToLower(k)].SerpStatus = PartUnavailable
		}
	}
}

// collect reads the queued SERPs until each is ready or the waits run out.
func (e *Enricher) collect(ctx context.Context, out map[string]*Enrichment, taskIDs map[string]string) error {
	pending := map[string]string{}
	for k, id := range taskIDs {
		pending[k] = id
	}
	waits := e.PollWaits
	if waits == nil {
		waits = DefaultPollWaits
	}
	var firstErr error
	for _, wait := range waits {
		if len(pending) == 0 {
			break
		}
		if err := e.sleep(ctx, wait); err != nil {
			return err
		}
		for k, id := range pending {
			payload, err := e.Client.DoUnmetered(ctx, http.MethodGet, serpGetPath+url.PathEscape(id), nil, true)
			if err != nil {
				if firstErr == nil {
					firstErr = fmt.Errorf("read SERP: %w", err)
				}
				continue
			}
			state := parseSerp(payload)
			switch state.status {
			case serpPending:
				continue
			case serpReady:
				en := out[k]
				en.SerpStatus, en.TopResults, en.Features, en.Questions = PartOK, state.results, state.features, state.questions
			default:
				out[k].SerpStatus = PartUnavailable
			}
			delete(pending, k)
		}
	}
	for k := range pending {
		out[k].SerpStatus = PartUnavailable
	}
	return firstErr
}

func (e *Enricher) sleep(ctx context.Context, d time.Duration) error {
	if e.Sleep != nil {
		return e.Sleep(ctx, d)
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

type parseTarget struct{ keyword, url string }

// parseTargets are the top organic results of each keyword, not the
// customer's own site, at most billing.OpportunityCompetitorPages each.
func (e *Enricher) parseTargets(req EnrichRequest, out map[string]*Enrichment) []parseTarget {
	own := HostOf(req.OwnDomain)
	var targets []parseTarget
	for _, k := range req.Keywords {
		key := strings.ToLower(k)
		taken := 0
		seen := map[string]bool{}
		for _, r := range out[key].TopResults {
			host := HostOf(r.URL)
			if host == "" || onHost(host, own) || seen[host] || taken == billing.OpportunityCompetitorPages {
				continue
			}
			seen[host] = true
			taken++
			targets = append(targets, parseTarget{keyword: key, url: r.URL})
		}
	}
	return targets
}

type serpState int

const (
	serpPending serpState = iota
	serpReady
	serpFailed
)

type serpAnswer struct {
	status    serpState
	results   []Result
	features  Features
	questions []string
}

// parseSerp reads one task_get answer. "No Search Results" is a real, empty
// SERP (billed), not a failure.
func parseSerp(payload []byte) serpAnswer {
	var wire struct {
		StatusCode int `json:"status_code"`
		Tasks      []struct {
			StatusCode    int    `json:"status_code"`
			StatusMessage string `json:"status_message"`
			Result        []struct {
				Items []json.RawMessage `json:"items"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if json.Unmarshal(payload, &wire) != nil || wire.StatusCode != 20000 || len(wire.Tasks) == 0 {
		return serpAnswer{status: serpFailed}
	}
	task := wire.Tasks[0]
	switch task.StatusCode {
	case 20100, 40601, 40602:
		return serpAnswer{status: serpPending}
	case 40102:
		return serpAnswer{status: serpReady, results: []Result{}, questions: []string{}}
	case 20000, 40106: // 40106: partial results, billed only for the pages returned
	default:
		return serpAnswer{status: serpFailed}
	}
	ans := serpAnswer{status: serpReady, results: []Result{}, questions: []string{}}
	if len(task.Result) == 0 {
		return ans
	}
	for _, raw := range task.Result[0].Items {
		var item struct {
			Type         string `json:"type"`
			RankAbsolute int    `json:"rank_absolute"`
			RankGroup    int    `json:"rank_group"`
			Domain       string `json:"domain"`
			URL          string `json:"url"`
			Title        string `json:"title"`
			Items        []struct {
				Title string `json:"title"`
			} `json:"items"`
		}
		if json.Unmarshal(raw, &item) != nil {
			continue
		}
		switch item.Type {
		case "organic":
			if len(ans.results) < billing.OpportunitySerpDepth {
				pos := item.RankGroup
				if pos == 0 {
					pos = len(ans.results) + 1
				}
				ans.results = append(ans.results, Result{Position: pos, Domain: strings.TrimPrefix(strings.ToLower(item.Domain), "www."), URL: item.URL, Title: item.Title})
			}
		case "people_also_ask":
			ans.features.PeopleAlsoAsk = true
			for _, q := range item.Items {
				if q := strings.TrimSpace(q.Title); q != "" && len(ans.questions) < 8 {
					ans.questions = append(ans.questions, q)
				}
			}
		case "featured_snippet":
			ans.features.FeaturedSnippet = true
		case "ai_overview":
			ans.features.AIOverview = true
		}
	}
	return ans
}

// parseHeadings reads one content-parsing answer: the page's H2/H3-style
// headings (h_title of its main and secondary topics).
func parseHeadings(payload []byte, link string) (CompetitorPage, bool) {
	var wire struct {
		StatusCode int `json:"status_code"`
		Tasks      []struct {
			StatusCode int `json:"status_code"`
			Result     []struct {
				Items []struct {
					PageContent struct {
						Main      []topic `json:"main_topic"`
						Secondary []topic `json:"secondary_topic"`
					} `json:"page_content"`
				} `json:"items"`
			} `json:"result"`
		} `json:"tasks"`
	}
	if json.Unmarshal(payload, &wire) != nil || wire.StatusCode != 20000 || len(wire.Tasks) != 1 ||
		wire.Tasks[0].StatusCode != 20000 || len(wire.Tasks[0].Result) == 0 || len(wire.Tasks[0].Result[0].Items) == 0 {
		return CompetitorPage{}, false
	}
	content := wire.Tasks[0].Result[0].Items[0].PageContent
	page := CompetitorPage{URL: link, Headings: []string{}}
	seen := map[string]bool{}
	for _, t := range append(content.Main, content.Secondary...) {
		heading := strings.TrimSpace(t.HTitle)
		if page.Title == "" {
			page.Title = strings.TrimSpace(t.MainTitle)
			if page.Title == "" {
				page.Title = heading
			}
		}
		if key := strings.ToLower(heading); heading != "" && utf8.RuneCountInString(heading) <= 200 && !seen[key] && len(page.Headings) < 60 {
			seen[key] = true
			page.Headings = append(page.Headings, heading)
		}
	}
	return page, len(page.Headings) > 0
}

type topic struct {
	HTitle    string `json:"h_title"`
	MainTitle string `json:"main_title"`
}
