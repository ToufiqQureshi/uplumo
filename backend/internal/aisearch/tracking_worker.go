package aisearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/jobs"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/market"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

func trackingEndpoint(engine string) string {
	switch engine {
	case "google_ai_overview":
		return "/v3/serp/google/organic"
	case "google_ai_mode":
		return "/v3/serp/google/ai_mode"
	}
	return "/v3/ai_optimization/" + engine + "/llm_scraper"
}

// googleAnswer reports engines whose answer is an ai_overview block in a
// Google SERP result, with its references.
func googleAnswer(engine string) bool {
	return engine == "google_ai_overview" || engine == "google_ai_mode"
}

// aiModeLanguages are the language codes Google AI Mode accepts
// (DataForSEO /v3/serp/google/ai_mode/languages), keyed by our code.
var aiModeLanguages = map[string]string{
	"ar": "ar", "bn": "bn", "bg": "bg", "zh-CN": "zh-CN", "zh-TW": "zh-TW", "hr": "hr", "cs": "cs", "da": "da",
	"nl": "nl", "en": "en", "fa": "fa", "fi": "fi", "fr": "fr", "de": "de", "el": "el", "he": "he", "iw": "he",
	"hi": "hi", "hu": "hu", "id": "id", "it": "it", "ja": "ja", "kn": "kn", "ko": "ko", "lt": "lt", "ms": "ms",
	"ml": "ml", "mr": "mr", "no": "no", "nb": "no", "pl": "pl", "pt": "pt-BR", "pt-BR": "pt-BR", "ro": "ro",
	"ru": "ru", "sr": "sr", "sk": "sk", "es": "es", "sv": "sv", "ta": "ta", "te": "te", "th": "th", "tr": "tr",
	"uk": "uk", "ur": "ur", "vi": "vi",
}

// aiModeLanguage is AI Mode's code for ours, or "" when it has none.
func aiModeLanguage(code string) string { return aiModeLanguages[code] }

// Execute resumes free task collection after a crash. An uncertain paid POST is
// never replayed: submitting/pending observations on a retry become failed.
func (s *Tracking) Execute(ctx context.Context, job jobs.Job) error {
	var payload struct {
		RunID string `json:"runId"`
	}
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return err
	}
	var org, project, status string
	var raw []byte
	err := s.DB.QueryRow(ctx, `SELECT organization_id,project_id,status,configuration FROM go_ai_tracking_runs WHERE id=$1`, payload.RunID).Scan(&org, &project, &status, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if status != "queued" && status != "running" {
		return nil
	}
	var c TrackingConfig
	if err = json.Unmarshal(raw, &c); err != nil {
		return err
	}
	if err = s.allowed(ctx, org); err != nil {
		if errors.Is(err, errTrackingPlan) {
			return s.failRun(ctx, payload.RunID, "plan_required")
		}
		return err
	}
	var active bool
	if err = s.DB.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects WHERE id=$1 AND organization_id=$2 AND archived_at IS NULL)`, project, org).Scan(&active); err != nil {
		return err
	}
	if !active {
		return s.failRun(ctx, payload.RunID, "project_archived")
	}
	if s.Search == nil {
		return s.failRun(ctx, payload.RunID, "provider_unavailable")
	}
	tag, err := s.DB.Exec(ctx, `UPDATE go_ai_tracking_runs SET status='running' WHERE id=$1 AND status IN ('queued','running')`, payload.RunID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if job.Attempts > 1 {
		if _, err = s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='failed',error_code='interrupted' WHERE run_id=$1 AND status IN ('pending','submitting')`, payload.RunID); err != nil {
			return err
		}
	} else {
		answers, e := s.Answers(ctx, org, project, payload.RunID)
		if e != nil {
			return e
		}
		credits := c.estimate().Credits
		budgetCtx := spend.WithIdempotencyKey(ctx, "ai-tracking:"+payload.RunID)
		err = s.Search.provider.client.DoBudgeted(budgetCtx, org, spend.AIVisibility, float64(credits)/billing.CreditsPerProviderUSD, func(request dataforseo.DoBudgetedRequest) error {
			return s.submit(ctxWithBudget(budgetCtx, request), org, payload.RunID, c, answers, request)
		})
		if err != nil {
			s.Search.logger.ErrorContext(ctx, "AI tracking collection failed", "run", payload.RunID, "err", err)
			code := "provider_error"
			if spend.Refused(err) {
				code = "credit_limit"
			}
			if e := s.failUnsubmitted(ctx, payload.RunID, code); e != nil {
				return e
			}
		}
	}
	for {
		answers, e := s.Answers(ctx, org, project, payload.RunID)
		if e != nil {
			return e
		}
		pending := false
		for _, a := range answers {
			if a.Status != "submitted" {
				continue
			}
			done, answer, e := s.collect(ctx, a)
			if errors.Is(e, errAnswerFailed) {
				continue
			}
			if e != nil {
				pending = true
				s.Search.logger.WarnContext(ctx, "AI tracking task read failed", "run", payload.RunID, "err", e)
				continue
			}
			if !done {
				pending = true
				continue
			}
			if e = s.finishAnswer(ctx, a.ID, c, answer, ""); e != nil {
				return e
			}
		}
		if !pending {
			break
		}
		timer := time.NewTimer(15 * time.Second)
		select {
		case <-ctx.Done():
			timer.Stop()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				return s.failRun(end, payload.RunID, "collection_timeout")
			}
			return ctx.Err()
		case <-timer.C:
		}
	}
	_, err = s.DB.Exec(ctx, `UPDATE go_ai_tracking_runs r SET status=CASE
 WHEN NOT EXISTS(SELECT 1 FROM go_ai_tracking_answers WHERE run_id=r.id AND status='completed') THEN 'failed'
 WHEN EXISTS(SELECT 1 FROM go_ai_tracking_answers WHERE run_id=r.id AND status='failed') THEN 'partial' ELSE 'completed' END,finished_at=now()
 WHERE id=$1`, payload.RunID)
	if err != nil {
		return err
	}
	return s.refundUndelivered(ctx, org, payload.RunID)
}

// refundUndelivered returns the credits of answers the provider accepted
// (and billed) but never delivered: failed after a task id was saved. It
// runs once per finished run; the run row marks it in the same commit, so a
// retry or a second worker refunds nothing. Rounded down, so the refund
// never exceeds what was charged.
func (s *Tracking) refundUndelivered(ctx context.Context, org, runID string) error {
	return pgdb.InTx(ctx, s.DB, func(tx pgx.Tx) error {
		// Lock the run first: two workers finishing it at once refund once.
		var open bool
		err := tx.QueryRow(ctx, `SELECT refunded_credits IS NULL AND status IN ('completed','partial','failed') FROM go_ai_tracking_runs WHERE id=$1 AND organization_id=$2 FOR UPDATE`, runID, org).Scan(&open)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !open) {
			return nil
		}
		if err != nil {
			return err
		}
		var failed int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM go_ai_tracking_answers WHERE run_id=$1 AND status='failed' AND task_id<>''
 AND engine IN ('chat_gpt','gemini','google_ai_overview','google_ai_mode')`, runID).Scan(&failed); err != nil {
			return err
		}
		credits := int64(math.Floor(float64(failed) * queuedAnswerUSD * billing.CreditsPerProviderUSD))
		if _, err = tx.Exec(ctx, `UPDATE go_ai_tracking_runs SET refunded_credits=$2 WHERE id=$1`, runID, credits); err != nil {
			return err
		}
		return billing.RefundCreditsTx(ctx, tx, org, credits, fmt.Sprintf("AI visibility: %d answers not delivered", failed))
	})
}
func (s *Tracking) failUnsubmitted(ctx context.Context, id, code string) error {
	_, err := s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='failed',error_code=$2 WHERE run_id=$1 AND status IN ('pending','submitting')`, id, code)
	return err
}
func (s *Tracking) failRun(ctx context.Context, id, code string) error {
	_, err := s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='failed',error_code=$2 WHERE run_id=$1 AND status NOT IN ('completed','failed')`, id, code)
	if err != nil {
		return err
	}
	var org string
	err = s.DB.QueryRow(ctx, `UPDATE go_ai_tracking_runs SET status=CASE WHEN EXISTS(SELECT 1 FROM go_ai_tracking_answers WHERE run_id=$1 AND status='completed') THEN 'partial' ELSE 'failed' END,error_code=$2,finished_at=now() WHERE id=$1 RETURNING organization_id`, id, code).Scan(&org)
	if err != nil {
		return err
	}
	return s.refundUndelivered(ctx, org, id)
}
func (s *Tracking) submit(ctx context.Context, org, run string, c TrackingConfig, answers []TrackingAnswer, request dataforseo.DoBudgetedRequest) error {
	for _, engine := range c.Engines {
		group := []TrackingAnswer{}
		for _, a := range answers {
			if a.Engine == engine && a.Status == "pending" {
				group = append(group, a)
			}
		}
		if len(group) == 0 {
			continue
		}
		ids := make([]string, len(group))
		for i, a := range group {
			ids[i] = a.ID
		}
		tag, err := s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='submitting' WHERE run_id=$1 AND id=ANY($2) AND status='pending'`, run, ids)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != int64(len(group)) {
			return errors.New("AI answer was already claimed")
		}
		if engine == "claude" || engine == "perplexity" {
			model := s.Search.provider.models.tracker(ctx, org, engine)
			for _, a := range group {
				raw, e := s.Search.provider.llmResponse(ctx, responseRequest{organizationID: org, model: engine, modelName: model, prompt: a.Prompt, webSearch: true, countryCode: strings.ToUpper(market.ISOCode(c.LocationCode)), maxTokens: promptMaxOutputTokens})
				if e != nil {
					return e
				}
				if e = s.finishAnswer(ctx, a.ID, c, trackedAnswer{Text: extractText(raw), Citations: extractCitations(raw), Details: responseDetails(raw)}, ""); e != nil {
					return e
				}
			}
			continue
		}
		tasks := make([]map[string]any, len(group))
		lang := c.LanguageCode
		if engine == "google_ai_mode" {
			lang = aiModeLanguage(lang)
		} else if engine != "google_ai_overview" {
			switch lang {
			case "nb":
				lang = "no"
			case "tl":
				lang = "fil"
			case "pt":
				if engine == "gemini" {
					lang = "pt-BR"
				}
			}
		}
		for i, a := range group {
			tasks[i] = map[string]any{"keyword": dataforseo.EscapeKeyword(a.Prompt), "location_code": c.LocationCode, "language_code": lang, "tag": a.ID}
			if engine == "google_ai_overview" {
				tasks[i]["depth"] = 10
				tasks[i]["load_async_ai_overview"] = true
				// On by default since 21 Dec 2026, and billed as one more SERP page.
				tasks[i]["resolve_poisoned_results"] = false
			}
		}
		body, err := json.Marshal(tasks)
		if err != nil {
			return err
		}
		response, err := request(http.MethodPost, trackingEndpoint(engine)+"/task_post", body, false)
		if err != nil {
			return err
		}
		var envelope struct {
			StatusCode int `json:"status_code"`
			Tasks      []struct {
				ID         string `json:"id"`
				StatusCode int    `json:"status_code"`
				Data       struct {
					Tag string `json:"tag"`
				} `json:"data"`
			} `json:"tasks"`
		}
		if err = json.Unmarshal(response, &envelope); err != nil {
			return err
		}
		if envelope.StatusCode != 20000 {
			return errors.New("AI queue submission failed")
		}
		for _, task := range envelope.Tasks {
			if task.StatusCode != 20100 || task.ID == "" || !slices.Contains(ids, task.Data.Tag) {
				continue
			}
			if _, err = s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET task_id=$2,status='submitted' WHERE id=$1 AND run_id=$3 AND status='submitting'`, task.Data.Tag, task.ID, run); err != nil {
				return err
			}
		}
		if _, err = s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='failed',error_code='provider_rejected' WHERE id=ANY($1) AND status='submitting'`, ids); err != nil {
			return err
		}
	}
	return nil
}
func (s *Tracking) collect(ctx context.Context, a TrackingAnswer) (bool, trackedAnswer, error) {
	raw, err := s.Search.provider.client.DoUnmetered(ctx, http.MethodGet, trackingEndpoint(a.Engine)+"/task_get/advanced/"+url.PathEscape(a.TaskID), nil, true)
	if err != nil {
		return false, trackedAnswer{}, err
	}
	var env struct {
		StatusCode int `json:"status_code"`
		Tasks      []struct {
			StatusCode int               `json:"status_code"`
			Result     []json.RawMessage `json:"result"`
		} `json:"tasks"`
	}
	if err = json.Unmarshal(raw, &env); err != nil {
		return false, trackedAnswer{}, err
	}
	if env.StatusCode != 20000 || len(env.Tasks) != 1 {
		return false, trackedAnswer{}, errors.New("invalid task response")
	}
	code := env.Tasks[0].StatusCode
	if slices.Contains([]int{20100, 40601, 40602}, code) {
		return false, trackedAnswer{}, nil
	}
	if !dataforseo.Delivered(code) && code != 40102 {
		return false, trackedAnswer{}, s.failAnswer(ctx, a.ID, "provider_failed")
	}
	if len(env.Tasks[0].Result) == 0 {
		return true, trackedAnswer{Citations: []Citation{}, Details: emptyDetails()}, nil
	}
	answer, err := parseTrackingAnswer(env.Tasks[0].Result[0], a.Engine)
	if err != nil {
		// A finished result that cannot be read will not change on the next
		// poll; fail it now instead of polling until the run times out.
		s.Search.logger.ErrorContext(ctx, "AI tracking result unreadable", "answer", a.ID, "engine", a.Engine, "err", err)
		return false, trackedAnswer{}, s.failAnswer(ctx, a.ID, "unreadable_result")
	}
	return true, answer, nil
}

// errAnswerFailed reports an answer collect marked failed: it is finished,
// so the run must not keep polling for it.
var errAnswerFailed = errors.New("AI tracking answer failed")

func (s *Tracking) failAnswer(ctx context.Context, id, code string) error {
	if _, err := s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='failed',error_code=$2 WHERE id=$1 AND status='submitted'`, id, code); err != nil {
		return err
	}
	return errAnswerFailed
}

type trackingSource struct {
	URL             string  `json:"url"`
	Domain          string  `json:"domain"`
	Title           *string `json:"title"`
	Source          string  `json:"source"`
	SourceName      *string `json:"source_name"`
	PublicationDate *string `json:"publication_date"`
	Text            string  `json:"text"`
}

type trackingBrandEntity struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	URLs     []struct {
		URL string `json:"url"`
	} `json:"urls"`
}

// trackedAnswer is what one finished answer yields.
type trackedAnswer struct {
	Text        string
	Citations   []Citation
	Recommended []RecommendedBrand
	Details     AnswerDetails
}

const maxRecommendedBrands = 20

func parseTrackingAnswer(raw []byte, engine string) (trackedAnswer, error) {
	var r struct {
		Markdown      string                `json:"markdown"`
		Sources       []trackingSource      `json:"sources"`
		FanOutQueries []string              `json:"fan_out_queries"`
		SearchResults []rawPage             `json:"search_results"`
		BrandEntities []trackingBrandEntity `json:"brand_entities"`
		Items         []struct {
			scraperItem
			Markdown      string                `json:"markdown"`
			References    []trackingSource      `json:"references"`
			BrandEntities []trackingBrandEntity `json:"brand_entities"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return trackedAnswer{}, err
	}
	text, sources := r.Markdown, r.Sources
	details := emptyDetails()
	details.SearchQueries = searchQueries(r.FanOutQueries)
	details.SearchResults = foundPages(r.SearchResults, maxDetailPages)
	var entities []trackingBrandEntity
	var organic []rawPage
	for _, i := range r.Items {
		// An AI Overview result also lists organic results; only the
		// overview's own brands were named by the AI.
		if !googleAnswer(engine) || i.Type == "ai_overview" {
			entities = append(entities, i.BrandEntities...)
		}
		if engine == "google_ai_overview" && i.Type == "organic" {
			organic = append(organic, rawPage{URL: i.URL, Title: i.Title, RankGroup: i.RankGroup})
		}
		if engine == "chat_gpt" {
			addCards(&details, i.scraperItem)
		}
	}
	details.GoogleResults = foundPages(organic, maxDetailCards)
	// The answer-level entities carry each brand's own site.
	sites := map[string]string{}
	for _, e := range append(r.BrandEntities, entities...) {
		key := strings.ToLower(strings.TrimSpace(e.Title))
		for _, u := range e.URLs {
			if link, _ := detailLink(u.URL); link != "" && sites[key] == "" {
				sites[key] = link
			}
		}
	}
	if googleAnswer(engine) {
		text = ""
		sources = nil
		for _, i := range r.Items {
			if i.Type == "ai_overview" {
				text = i.Markdown
				sources = append(sources, i.References...)
				for _, raw := range i.Items {
					var child struct {
						References []trackingSource `json:"references"`
					}
					if json.Unmarshal(raw, &child) == nil {
						sources = append(sources, child.References...)
					}
				}
				break
			}
		}
	}
	citations := []Citation{}
	seen := map[string]bool{}
	for _, source := range sources {
		safe, ok := safeHTTPURL(source.URL)
		if !ok || seen[safe] {
			continue
		}
		seen[safe] = true
		publisher := strings.TrimSpace(source.Source)
		if publisher == "" && source.SourceName != nil {
			publisher = strings.TrimSpace(*source.SourceName)
		}
		var sourceName *string
		if publisher != "" {
			sourceName = truncatedPtr(&publisher, maxTitleLength)
		}
		var snippet *string
		if strings.TrimSpace(source.Text) != "" {
			snippet = truncatedPtr(&source.Text, 2000)
		}
		citations = append(citations, Citation{URL: safe, Domain: safeHostname(safe), Title: source.Title,
			Source: sourceName, PublishedAt: truncatedPtr(source.PublicationDate, 40), Text: snippet})
		if len(citations) >= maxCitations {
			break
		}
	}
	recommended := recommendedBrands(entities)
	for i := range recommended {
		recommended[i].URL = sites[strings.ToLower(recommended[i].Name)]
	}
	return trackedAnswer{Text: truncate(text, 64000), Citations: citations, Recommended: recommended, Details: details}, nil
}

// recommendedBrands keeps the distinct brands the AI named, first mention first.
func recommendedBrands(entities []trackingBrandEntity) []RecommendedBrand {
	brands := []RecommendedBrand{}
	seen := map[string]bool{}
	for _, e := range entities {
		name := strings.TrimSpace(e.Title)
		key := strings.ToLower(name)
		if name == "" || seen[key] {
			continue
		}
		seen[key] = true
		brands = append(brands, RecommendedBrand{Name: truncate(name, maxBrandEntityLength), Category: truncate(e.Category, 60), Position: len(brands) + 1})
		if len(brands) == maxRecommendedBrands {
			break
		}
	}
	return brands
}

var trackingURLs = regexp.MustCompile(`https?://[^\s)\]>]+|www\.[^\s)\]>]+`)

func (s *Tracking) finishAnswer(ctx context.Context, id string, c TrackingConfig, answer trackedAnswer, code string) error {
	text, citations, recommended := answer.Text, answer.Citations, answer.Recommended
	brands := []TrackedBrand{{c.Brand, c.Domain}}
	brands = append(brands, c.Competitors...)
	observed := make([]storedBrand, 0, len(brands)+len(recommended))
	prose := trackingProse(text)
	for i, b := range brands {
		cited := false
		for j, citation := range citations {
			if citation.Domain != nil && (*citation.Domain == b.Domain || strings.HasSuffix(*citation.Domain, "."+b.Domain)) {
				cited = true
				// The customer's own pages are marked so the screen can open them.
				citations[j].MatchedBrand = citations[j].MatchedBrand || i == 0
			}
		}
		observed = append(observed, storedBrand{BrandObservation: BrandObservation{b.Name, b.Domain, mentionsBrand(prose, b.Name), cited}})
	}
	// Tracked brands stay first: rate queries read brands->0 as the target.
	for _, r := range recommended {
		observed = append(observed, storedBrand{BrandObservation: BrandObservation{Name: r.Name}, Recommended: true, Category: r.Category, Position: r.Position, URL: r.URL})
	}
	if citations == nil {
		citations = []Citation{}
	}
	raw, e := json.Marshal(citations)
	if e != nil {
		return e
	}
	br, e := json.Marshal(observed)
	if e != nil {
		return e
	}
	details, e := json.Marshal(answer.Details.orEmpty())
	if e != nil {
		return e
	}
	_, e = s.DB.Exec(ctx, `UPDATE go_ai_tracking_answers SET status='completed',answer=$2,citations=$3,brands=$4,details=$5,collected_at=now(),error_code=$6 WHERE id=$1 AND status IN ('submitted','submitting')`, id, truncate(text, 64000), raw, br, details, code)
	return e
}

// RunWorkers uses the existing durable queue. Scheduling itself makes no paid call.
func (s *Tracking) RunWorkers(ctx context.Context, logger interface{ Error(string, ...any) }) error {
	queue, err := jobs.New(s.DB)
	if err != nil {
		return err
	}
	worker := jobs.Worker{Queue: queue, QueueName: trackingQueue, Handle: s.Execute, Lease: time.Minute, PollInterval: 2 * time.Second}
	for range 2 {
		go worker.RunSupervised(ctx, logger)
	}
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				tick, cancel := context.WithTimeout(ctx, time.Minute)
				err := s.Tick(tick)
				cancel()
				if err != nil && ctx.Err() == nil {
					logger.Error("AI tracking schedule failed", "err", fmt.Errorf("tick: %w", err))
				}
			}
		}
	}()
	return nil
}

var trackingLinks = regexp.MustCompile(`\[([^]\n]*)\]\((https?://[^)\s]+)\)`)

func trackingProse(markdown string) string {
	clean := trackingLinks.ReplaceAllStringFunc(markdown, func(link string) string {
		parts := trackingLinks.FindStringSubmatch(link)
		u, e := url.Parse(parts[2])
		if e != nil {
			return ""
		}
		label := strings.TrimSpace(parts[1])
		if strings.EqualFold(strings.TrimPrefix(label, "www."), strings.TrimPrefix(u.Hostname(), "www.")) {
			return ""
		}
		return label
	})
	return trackingURLs.ReplaceAllString(clean, "")
}
