package analyst

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// GrowMy's chat: the customer asks a question about their website and GrowMy
// answers from the website's own data, calling tools to read it. Free tools
// read Google data and what Uplumo already stored; paid tools buy DataForSEO
// data. Every model step and paid tool is held and charged to the GrowMy
// add-on's credits, or, after the customer says yes, to the plan's credits.
const (
	// DefaultChatModel is DeepSeek V4 Pro's GA release on OpenRouter (owner,
	// 9 Dec 2026). CHAT model is configurable; the hold covers any model at
	// the fallback prices, so a costlier one can never be undercharged.
	DefaultChatModel = "deepseek/deepseek-v4-pro-0813"

	maxQuestionRunes = 2000
	maxHistoryTurns  = 8
	// maxSteps bounds the model calls in one answer; maxPaidTools bounds the
	// DataForSEO calls. Together they bound what one question can cost.
	maxSteps       = 6
	maxPaidTools   = 3
	maxStepTokens  = 1500
	maxToolResult  = 6000
	chatTimeout    = 3 * time.Minute
	chatChargeWait = 15 * time.Second
	maxTurnsListed = 50
	maxKeywordsAsk = 10
	// rifzaMaxPriceIn and rifzaMaxPriceOut cap a provider's price per million
	// tokens, so a request is never routed to an outlier provider.
	rifzaMaxPriceIn  = 1.0
	rifzaMaxPriceOut = 5.0
)

// Funding says whose credits paid for an answer.
const (
	FundedByRifza     = "rifza"
	FundedByWorkspace = "workspace"
)

// ErrChatUnavailable means the server has no model configured.
var ErrChatUnavailable = errors.New("rifza chat is not set up on this server")

// ErrTurnRunning means the same question is still being answered.
var ErrTurnRunning = errors.New("this question is still being answered")

// ChatLLM streams one model step.
type ChatLLM interface {
	Stream(ctx context.Context, req openrouter.Request, h openrouter.Handler) (openrouter.Result, error)
}

// ChatMeter holds a model step's most cost before it is sent.
type ChatMeter interface {
	Hold(ctx context.Context, org string, ceilingUSD float64) (spend.Hold, error)
}

// DataForSEO runs one paid DataForSEO request through the spend guard.
type DataForSEO interface {
	Do(ctx context.Context, organizationID string, feature spend.Feature, method, path string, body []byte, retrySafe bool) (json.RawMessage, error)
}

// Chat is what GrowMy's chat needs; nil fields turn the chat off.
type Chat struct {
	LLM   ChatLLM
	Meter ChatMeter
	DFS   DataForSEO
	Model string
}

// AskInput is one question.
type AskInput struct {
	Question       string `json:"question"`
	IdempotencyKey string `json:"idempotencyKey"`
	// UseWorkspaceCredits is the customer's yes to spending the plan's
	// credits once the GrowMy credits are not enough.
	UseWorkspaceCredits bool `json:"useWorkspaceCredits"`
}

// Turn is one question and GrowMy's answer.
type Turn struct {
	ID        string    `json:"id"`
	Question  string    `json:"question"`
	Answer    string    `json:"answer"`
	Tools     []string  `json:"tools"`
	Credits   int64     `json:"credits"`
	FundedBy  string    `json:"fundedBy"`
	Status    string    `json:"status"`
	Error     string    `json:"error"`
	CreatedAt time.Time `json:"createdAt"`
}

func (s *Service) chatReady() bool {
	return s != nil && s.Chat.LLM != nil && s.Chat.Meter != nil
}

// Turns lists the website's latest questions and answers, oldest first.
func (s *Service) Turns(ctx context.Context, org, projectID string) ([]Turn, error) {
	if _, err := s.project(ctx, org, projectID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(ctx, `SELECT id, question, answer, tools, credits, funded_by, status, error, created_at FROM (
		SELECT * FROM go_rifza_turns WHERE organization_id = $1 AND project_id = $2 ORDER BY created_at DESC LIMIT $3) t
		ORDER BY created_at`, org, projectID, maxTurnsListed)
	if err != nil {
		return nil, fmt.Errorf("list rifza turns: %w", err)
	}
	turns, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Turn, error) {
		var t Turn
		err := row.Scan(&t.ID, &t.Question, &t.Answer, &t.Tools, &t.Credits, &t.FundedBy, &t.Status, &t.Error, &t.CreatedAt)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("read rifza turns: %w", err)
	}
	return turns, nil
}

// ClearTurns deletes the website's conversation.
func (s *Service) ClearTurns(ctx context.Context, org, projectID string) error {
	if _, err := s.project(ctx, org, projectID); err != nil {
		return err
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM go_rifza_turns WHERE organization_id = $1 AND project_id = $2 AND status <> 'running'`, org, projectID); err != nil {
		return fmt.Errorf("clear rifza turns: %w", err)
	}
	return nil
}

// Ask answers one question. The same idempotency key returns the stored
// answer instead of paying again.
func (s *Service) Ask(ctx context.Context, org, projectID, userID string, in AskInput) (Turn, error) {
	if !s.chatReady() {
		return Turn{}, ErrChatUnavailable
	}
	question := strings.TrimSpace(in.Question)
	switch {
	case question == "":
		return Turn{}, ValidationError("Ask GrowMy a question.")
	case utf8.RuneCountInString(question) > maxQuestionRunes || !utf8.ValidString(question):
		return Turn{}, ValidationError("Keep the question under 2,000 characters.")
	case strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128:
		return Turn{}, ValidationError("Refresh the page and ask again.")
	}
	p, err := s.project(ctx, org, projectID)
	if err != nil {
		return Turn{}, err
	}
	allowed, err := s.allowed(ctx, org)
	if err != nil {
		return Turn{}, err
	}
	if !allowed {
		return Turn{}, ErrPlanRequired
	}
	funding := FundedByRifza
	staff := s.unlimited(ctx, org)
	if in.UseWorkspaceCredits || staff {
		funding = FundedByWorkspace
	}
	turn, fresh, err := s.startTurn(ctx, org, projectID, userID, in.IdempotencyKey, question, funding)
	if err != nil || !fresh {
		return turn, err
	}
	history, err := s.history20(ctx, org, projectID, turn.ID)
	if err != nil {
		return s.failTurn(ctx, turn, err)
	}
	runCtx, cancel := context.WithTimeout(ctx, chatTimeout)
	defer cancel()
	runCtx = spend.WithUserID(spend.WithRifzaMeter(spend.WithCreditMeter(spend.WithIdempotencyKey(runCtx, "rifza:"+turn.ID))), userID)
	switch {
	case staff:
		// Staff questions are Uplumo's own testing: Uplumo pays, the daily
		// brake still counts it.
		runCtx = spend.WithSponsored(runCtx)
	case funding == FundedByRifza:
		runCtx = spend.WithRifzaCredits(runCtx)
	}
	answer, tools, err := s.answer(runCtx, org, userID, p, history, question)
	if tools != nil {
		turn.Tools = tools
	}
	turn.Credits = spend.RifzaCreditsCharged(runCtx) + spend.CreditsCharged(runCtx)
	if err != nil {
		return s.failTurn(ctx, turn, err)
	}
	turn.Answer, turn.Status = answer, "done"
	save, done := context.WithTimeout(context.WithoutCancel(ctx), chatChargeWait)
	defer done()
	if _, err := s.DB.Exec(save, `UPDATE go_rifza_turns SET answer = $2, tools = $3, credits = $4, status = 'done', finished_at = now() WHERE id = $1`,
		turn.ID, turn.Answer, turn.Tools, turn.Credits); err != nil {
		return Turn{}, fmt.Errorf("save rifza answer: %w", err)
	}
	return turn, nil
}

func (s *Service) unlimited(ctx context.Context, org string) bool {
	if s.AddOnStatus == nil {
		return false
	}
	a, err := s.AddOnStatus(ctx, org)
	return err == nil && a.Unlimited
}

// startTurn claims the question's row. A replay of a finished question
// returns it; one still running is refused, so it is never paid twice.
func (s *Service) startTurn(ctx context.Context, org, projectID, userID, key, question, funding string) (Turn, bool, error) {
	t := Turn{ID: "rzt_" + rand.Text(), Question: question, FundedBy: funding, Status: "running", Tools: []string{}, CreatedAt: s.now()}
	tag, err := s.DB.Exec(ctx, `INSERT INTO go_rifza_turns (id, organization_id, project_id, idempotency_key, asked_by, question, funded_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) ON CONFLICT (project_id, idempotency_key) DO NOTHING`,
		t.ID, org, projectID, key, userID, question, funding, t.CreatedAt)
	if err != nil {
		return Turn{}, false, fmt.Errorf("start rifza turn: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return t, true, nil
	}
	err = s.DB.QueryRow(ctx, `SELECT id, question, answer, tools, credits, funded_by, status, error, created_at FROM go_rifza_turns
		WHERE organization_id = $1 AND project_id = $2 AND idempotency_key = $3`, org, projectID, key).
		Scan(&t.ID, &t.Question, &t.Answer, &t.Tools, &t.Credits, &t.FundedBy, &t.Status, &t.Error, &t.CreatedAt)
	if err != nil {
		return Turn{}, false, fmt.Errorf("read replayed rifza turn: %w", err)
	}
	if t.Status == "running" {
		return Turn{}, false, ErrTurnRunning
	}
	return t, false, nil
}

// failTurn records why a question was not answered and returns err. A
// refusal for lack of GrowMy credits is returned as is, so the screen can ask
// whether to use the plan's credits.
func (s *Service) failTurn(ctx context.Context, t Turn, cause error) (Turn, error) {
	save, done := context.WithTimeout(context.WithoutCancel(ctx), chatChargeWait)
	defer done()
	message := "GrowMy could not answer. Try again in a minute."
	if m := spend.Message(cause); m != "" {
		message = m
	}
	if _, err := s.DB.Exec(save, `UPDATE go_rifza_turns SET status = 'failed', error = $2, tools = $3, credits = $4, finished_at = now() WHERE id = $1`,
		t.ID, message, t.Tools, t.Credits); err != nil {
		return Turn{}, errors.Join(cause, fmt.Errorf("record failed rifza turn: %w", err))
	}
	return Turn{}, cause
}

// history20 is the website's last answered turns before this one, for the
// model to keep the conversation going.
func (s *Service) history20(ctx context.Context, org, projectID, except string) ([]openrouter.Message, error) {
	rows, err := s.DB.Query(ctx, `SELECT question, answer FROM (
		SELECT question, answer, created_at FROM go_rifza_turns
		WHERE organization_id = $1 AND project_id = $2 AND id <> $3 AND status = 'done'
		ORDER BY created_at DESC LIMIT $4) t ORDER BY created_at`, org, projectID, except, maxHistoryTurns)
	if err != nil {
		return nil, fmt.Errorf("read rifza history: %w", err)
	}
	defer rows.Close()
	var out []openrouter.Message
	for rows.Next() {
		var q, a string
		if err := rows.Scan(&q, &a); err != nil {
			return nil, fmt.Errorf("read rifza history row: %w", err)
		}
		out = append(out, openrouter.Message{Role: "user", Content: q}, openrouter.Message{Role: "assistant", Content: a})
	}
	return out, rows.Err()
}

// answer runs the model with the tools until it answers, at most maxSteps
// model calls and maxPaidTools paid tool calls.
func (s *Service) answer(ctx context.Context, org, userID string, p project, history []openrouter.Message, question string) (string, []string, error) {
	site, err := s.siteSettings(ctx, p.ID)
	if err != nil {
		return "", nil, err
	}
	facts, err := s.facts(ctx, s.DB, org, p.ID)
	if err != nil {
		return "", nil, err
	}
	messages := append([]openrouter.Message{{Role: "system", Content: systemPrompt(p, site, s.now()) + memoryPrompt(facts)}}, history...)
	messages = append(messages, openrouter.Message{Role: "user", Content: question})
	var used []string
	paid, saved := 0, 0
	model := s.Chat.Model
	if model == "" {
		model = DefaultChatModel
	}
	for step := range maxSteps {
		req := openrouter.Request{
			Model: model, Messages: messages, Tools: chatTools(), MaxTokens: maxStepTokens,
			Provider: &openrouter.ProviderPreferences{
				MaxPrice:       &openrouter.MaxPrice{Prompt: rifzaMaxPriceIn, Completion: rifzaMaxPriceOut},
				DataCollection: "deny",
			},
		}
		if step == maxSteps-1 {
			// The last step must answer with what it has.
			req.Tools = nil
		}
		result, err := s.step(ctx, org, req)
		if err != nil {
			return "", used, err
		}
		if len(result.ToolCalls) == 0 {
			text := strings.TrimSpace(result.Text)
			if text == "" || !utf8.ValidString(text) {
				return "", used, errors.New("rifza returned an empty answer")
			}
			return text, used, nil
		}
		messages = append(messages, openrouter.Message{Role: "assistant", Content: result.Text, ToolCalls: result.ToolCalls})
		for _, call := range result.ToolCalls {
			output := s.runTool(ctx, org, userID, p, site, call, &paid, &saved)
			if !slices.Contains(used, call.Function.Name) {
				used = append(used, call.Function.Name)
			}
			messages = append(messages, openrouter.Message{Role: "tool", ToolCallID: call.ID, Content: output})
		}
	}
	return "", used, errors.New("rifza did not finish its answer")
}

// step holds the most one model call can cost, calls it and charges what it
// really cost. A charge that cannot be recorded fails the answer, so a
// billing outage never becomes free AI.
func (s *Service) step(ctx context.Context, org string, req openrouter.Request) (openrouter.Result, error) {
	ceiling, err := openrouter.MaxCostUSD(req)
	if err != nil {
		return openrouter.Result{}, err
	}
	hold, err := s.Chat.Meter.Hold(ctx, org, ceiling)
	if err != nil {
		return openrouter.Result{}, err
	}
	result, callErr := s.Chat.LLM.Stream(ctx, req, openrouter.Handler{})
	cost, _ := result.Usage.BillableUSD(len(result.Text))
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), chatChargeWait)
	defer cancel()
	if err := spend.SettleProviderCost(settleCtx, hold, cost, min(cost, ceiling), "openrouter"); err != nil {
		return openrouter.Result{}, errors.Join(callErr, fmt.Errorf("charge rifza model step: %w", err))
	}
	if callErr != nil {
		return openrouter.Result{}, fmt.Errorf("rifza model step: %w", callErr)
	}
	return result, nil
}

// siteInfo is the website's market, for DataForSEO.
type siteInfo struct {
	Location int
	Language string
}

func (s *Service) siteSettings(ctx context.Context, projectID string) (siteInfo, error) {
	var out siteInfo
	if err := s.DB.QueryRow(ctx, `SELECT location_code, language_code FROM projects WHERE id = $1`, projectID).Scan(&out.Location, &out.Language); err != nil {
		return siteInfo{}, fmt.Errorf("read project market: %w", err)
	}
	return out, nil
}

func systemPrompt(p project, site siteInfo, now time.Time) string {
	return fmt.Sprintf(`You are GrowMy, the SEO and AI-search analyst inside Uplumo, working for the owner of %s (%s).
Today is %s. The website's market is DataForSEO location %d, language %q.

How you work:
- Answer from this website's own data. Call a tool before you state a number; never invent numbers, rankings or competitors.
- Free tools read Google Search Console, Google Analytics, tracked rankings, opportunities and the last site audit. Use them first.
- Paid tools (keyword_metrics, competitors, google_results) buy live data and spend credits. Use one only when the free data cannot answer, and say in your answer that you bought it.
- If a tool says the data is not connected or empty, say so plainly and say how the owner can connect or run it in Uplumo.
- Be short and practical: the answer first, then at most five concrete next steps tied to pages or searches. Plain English unless the owner writes in another language; then answer in theirs.
- You cannot change the website, publish or send email from this chat. Point to Uplumo's Fix it screen for titles and descriptions.
- You are an agent, not only a chat: when a site audit would answer the question better (none yet, or an old one), call propose_site_audit; the owner approves it on the screen. It costs no credits.
- Link Uplumo screens with Markdown links; the screen shows them as buttons. Use only these paths: [Fix it](/p/%[6]s/fix-it), [Site Audit](/p/%[6]s/audit), [Rank tracking](/p/%[6]s/rank-tracking), [Search performance](/p/%[6]s/search-performance), [Next actions](/p/%[6]s/next-actions).
- To show a trend or a comparison, add one fenced block with the language chart and JSON {"title": "...", "kind": "bar" or "line", "points": [{"label": "...", "value": 123}]}, at most 31 points, only numbers from tools.`,
		p.Name, p.Domain, now.Format("2 January 2006"), site.Location, site.Language, p.ID)
}

// chatTools describes the tools to the model.
func chatTools() []openrouter.Tool {
	window := json.RawMessage(`{"type":"object","properties":{"days":{"type":"integer","minimum":7,"maximum":90,"description":"Length of the period ending yesterday, compared with the same length before it. Default 28."}}}`)
	none := json.RawMessage(`{"type":"object","properties":{}}`)
	return []openrouter.Tool{
		{Name: "search_console", Description: "Free. Google Search Console for the website: clicks, impressions, CTR and position now vs before, top searches and pages, and pages losing clicks.", Parameters: window},
		{Name: "analytics", Description: "Free. Google Analytics for the website: sessions, users, key events and top channels now vs before.", Parameters: window},
		{Name: "rankings", Description: "Free. The latest stored rank checks of the tracked keywords, with moves since the previous check and AI Overview citations.", Parameters: none},
		{Name: "opportunities", Description: "Free. This week's SEO opportunities Uplumo found for the website.", Parameters: none},
		{Name: "site_audit", Description: "Free. Issue counts of the website's latest completed site audit, by issue type.", Parameters: none},
		{Name: "remember", Description: "Free. Save one lasting fact the owner told you about the business, so every later answer knows it. The owner sees and can edit or delete it.", Parameters: json.RawMessage(`{"type":"object","properties":{"topic":{"type":"string","enum":["business","audience","competitors","pages","conversion","other"]},"fact":{"type":"string","maxLength":300,"description":"One short sentence in the owner's words."}},"required":["topic","fact"]}`)},
		{Name: "propose_site_audit", Description: "Free. Propose a full site audit of the website for the owner to approve on the screen. Use when there is no audit or it is old and the question needs technical data.", Parameters: json.RawMessage(`{"type":"object","properties":{"reason":{"type":"string","maxLength":300,"description":"One sentence the owner sees: why the audit helps."}}}`)},
		{Name: "keyword_metrics", Description: "Paid (credits). Live Google search volume, keyword difficulty, CPC and intent for up to 10 keywords in the website's market.", Parameters: json.RawMessage(`{"type":"object","properties":{"keywords":{"type":"array","items":{"type":"string"},"minItems":1,"maxItems":10}},"required":["keywords"]}`)},
		{Name: "competitors", Description: "Paid (credits). The domains that rank for the most of the same Google searches as a domain (default: this website), with their shared keywords and traffic.", Parameters: json.RawMessage(`{"type":"object","properties":{"domain":{"type":"string","description":"A domain such as example.com; leave out for this website."}}}`)},
		{Name: "google_results", Description: "Paid (credits). Google's live top 10 results for one search in the website's market, with the AI Overview when shown.", Parameters: json.RawMessage(`{"type":"object","properties":{"keyword":{"type":"string"}},"required":["keyword"]}`)},
	}
}

// runTool runs one tool call and returns what to show the model. A tool
// error becomes text the model can explain; a refusal to spend is returned
// in words too, so the answer says what was not bought.
func (s *Service) runTool(ctx context.Context, org, userID string, p project, site siteInfo, call openrouter.ToolCall, paid, saved *int) string {
	var args struct {
		Days     int      `json:"days"`
		Keywords []string `json:"keywords"`
		Domain   string   `json:"domain"`
		Keyword  string   `json:"keyword"`
		Topic    string   `json:"topic"`
		Fact     string   `json:"fact"`
	}
	_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
	days := args.Days
	if days < 7 || days > 90 {
		days = 28
	}
	w := windowForDays(s.now(), days)
	var data any
	var err error
	switch call.Function.Name {
	case "search_console":
		data, err = s.Reader.Search(ctx, org, p.ID, brandTerms(p), w)
	case "analytics":
		data, err = s.Reader.Site(ctx, p.ID, w)
	case "rankings":
		data, err = s.Reader.Rankings(ctx, p.ID)
	case "opportunities":
		var items []OpportunityItem
		items, _, err = s.Reader.Opportunities(ctx, org, p.ID, s.now())
		data = items
	case "site_audit":
		data, err = s.Reader.Audit(ctx, p.ID)
	case "propose_site_audit":
		var in struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal([]byte(call.Function.Arguments), &in)
		return s.proposeAuditTool(ctx, org, p.ID, in.Reason)
	case "remember":
		return s.remember(ctx, org, p.ID, userID, args.Topic, args.Fact, saved)
	case "keyword_metrics", "competitors", "google_results":
		if s.Chat.DFS == nil {
			return "Live data is not set up on this server."
		}
		if *paid >= maxPaidTools {
			return fmt.Sprintf("Not bought: an answer may buy at most %d live lookups. Answer with what you have.", maxPaidTools)
		}
		*paid++
		data, err = s.paidTool(ctx, org, p, site, call.Function.Name, args.Keywords, args.Domain, args.Keyword)
	default:
		return "Unknown tool."
	}
	if err != nil {
		if m := spend.Message(err); m != "" {
			return "Not bought: " + m
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "This source took too long to answer."
		}
		s.logger().WarnContext(ctx, "rifza tool failed", "tool", call.Function.Name, "err", err)
		return "This source could not be read right now."
	}
	if data == nil || isNilPointer(data) {
		return "No data: this source is not connected or has nothing yet for this website."
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return "This source could not be read right now."
	}
	return clip(string(raw), maxToolResult)
}

func isNilPointer(v any) bool {
	switch d := v.(type) {
	case *SearchData:
		return d == nil
	case *SiteData:
		return d == nil
	case *RankData:
		return d == nil
	case *AuditData:
		return d == nil
	case []OpportunityItem:
		return len(d) == 0
	}
	return false
}

func brandTerms(p project) []string {
	host := strings.TrimPrefix(strings.ToLower(p.Domain), "www.")
	if i := strings.IndexByte(host, '.'); i > 0 {
		host = host[:i]
	}
	return slices.DeleteFunc([]string{strings.ToLower(p.Name), host}, func(s string) bool { return len(s) < 3 })
}

// paidTool buys one DataForSEO answer. The request shapes are fixed and
// bounded here, so the model can never ask for more rows than are paid for.
func (s *Service) paidTool(ctx context.Context, org string, p project, site siteInfo, name string, keywords []string, domain, keyword string) (any, error) {
	var path string
	var task map[string]any
	switch name {
	case "keyword_metrics":
		var clean []string
		for _, k := range keywords {
			if k = strings.TrimSpace(strings.ToLower(k)); k != "" && utf8.RuneCountInString(k) <= 80 && !slices.Contains(clean, k) {
				clean = append(clean, k)
			}
		}
		if len(clean) == 0 {
			return nil, ValidationError("no keywords")
		}
		path = "/v3/dataforseo_labs/google/keyword_overview/live"
		task = map[string]any{"keywords": clean[:min(len(clean), maxKeywordsAsk)], "location_code": site.Location, "language_code": site.Language}
	case "competitors":
		target := cleanDomain(domain)
		if target == "" {
			target = cleanDomain(p.Domain)
		}
		if target == "" {
			return nil, ValidationError("no domain")
		}
		path = "/v3/dataforseo_labs/google/competitors_domain/live"
		task = map[string]any{"target": target, "location_code": site.Location, "language_code": site.Language, "limit": 10}
	case "google_results":
		k := strings.TrimSpace(keyword)
		if k == "" || utf8.RuneCountInString(k) > 80 {
			return nil, ValidationError("no keyword")
		}
		path = "/v3/serp/google/organic/live/advanced"
		task = map[string]any{"keyword": k, "location_code": site.Location, "language_code": site.Language, "depth": 10}
	}
	body, err := json.Marshal([]map[string]any{task})
	if err != nil {
		return nil, fmt.Errorf("encode rifza lookup: %w", err)
	}
	raw, err := s.Chat.DFS.Do(ctx, org, spend.AIAssistant, "POST", path, body, false)
	if err != nil {
		return nil, err
	}
	return summarizeDFS(name, raw), nil
}

func cleanDomain(raw string) string {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(strings.TrimPrefix(d, "https://"), "http://")
	d = strings.TrimPrefix(d, "www.")
	if i := strings.IndexAny(d, "/?#"); i >= 0 {
		d = d[:i]
	}
	if !strings.Contains(d, ".") || strings.ContainsAny(d, " @") || len(d) > 253 {
		return ""
	}
	return d
}

// summarizeDFS keeps the fields the model needs from a DataForSEO answer,
// so a large result does not fill the model's context.
func summarizeDFS(name string, raw json.RawMessage) any {
	var env struct {
		Tasks []struct {
			Result []json.RawMessage `json:"result"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &env); err != nil || len(env.Tasks) == 0 || len(env.Tasks[0].Result) == 0 {
		return []any{}
	}
	var result struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(env.Tasks[0].Result[0], &result)
	keep := map[string][]string{
		"keyword_metrics": {"keyword", "keyword_info", "keyword_properties", "search_intent_info"},
		"competitors":     {"domain", "avg_position", "intersections", "full_domain_metrics"},
		"google_results":  {"type", "rank_absolute", "domain", "title", "url", "description", "items"},
	}[name]
	out := make([]map[string]any, 0, len(result.Items))
	for _, item := range result.Items {
		row := map[string]any{}
		for _, k := range keep {
			if v, ok := item[k]; ok {
				row[k] = v
			}
		}
		out = append(out, row)
	}
	return out
}

// clip cuts s to at most limit bytes on a character boundary.
func clip(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + " (cut)"
}
