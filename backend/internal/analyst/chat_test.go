package analyst

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/adkmodel"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/adksession"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// scriptLLM answers each model step from steps, in order, and records the
// requests it got.
type scriptLLM struct {
	mu    sync.Mutex
	steps []openrouter.Result
	reqs  []openrouter.Request
}

func (l *scriptLLM) Stream(_ context.Context, req openrouter.Request, _ openrouter.Handler) (openrouter.Result, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reqs = append(l.reqs, req)
	if len(l.steps) == 0 {
		return openrouter.Result{Text: "Done.", Usage: openrouter.Usage{CostUSD: 0.001}}, nil
	}
	r := l.steps[0]
	l.steps = l.steps[1:]
	return r, nil
}

func (l *scriptLLM) calls() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.reqs)
}

func toolCall(name, args string) openrouter.ToolCall {
	return openrouter.ToolCall{ID: "call_" + rand.Text(), Type: "function", Function: openrouter.FunctionCall{Name: name, Arguments: args}}
}

func askTools(calls ...openrouter.ToolCall) openrouter.Result {
	return openrouter.Result{ToolCalls: calls, Usage: openrouter.Usage{CostUSD: 0.002}}
}

// fakeMeter records each hold: its ceiling, whether it was on GrowMy's
// credits, and the cost it settled.
type fakeMeter struct {
	mu      sync.Mutex
	holds   []meterHold
	refuse  error
	settled []float64
}

type meterHold struct {
	ceiling   float64
	rifza     bool
	sponsored bool
}

func (m *fakeMeter) Hold(ctx context.Context, _ string, ceiling float64) (spend.Hold, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.refuse != nil && spend.RifzaCredits(ctx) {
		return nil, m.refuse
	}
	m.holds = append(m.holds, meterHold{ceiling: ceiling, rifza: spend.RifzaCredits(ctx), sponsored: spend.Sponsored(ctx)})
	return holdFunc(func(ctx context.Context, cost float64) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.settled = append(m.settled, cost)
		spend.RecordRifzaCredits(ctx, int64(cost*1280+0.999))
		return nil
	}), nil
}

type holdFunc func(context.Context, float64) error

func (f holdFunc) Settle(ctx context.Context, cost float64) error { return f(ctx, cost) }

type fakeDFS struct {
	mu     sync.Mutex
	paths  []string
	bodies []string
	rifza  []bool
	answer string // overrides the answer of every lookup
}

func (d *fakeDFS) Do(ctx context.Context, _ string, _ spend.Feature, _, path string, body []byte, _ bool) (json.RawMessage, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.paths = append(d.paths, path)
	d.bodies = append(d.bodies, string(body))
	d.rifza = append(d.rifza, spend.RifzaCredits(ctx))
	if d.answer != "" {
		return json.RawMessage(d.answer), nil
	}
	return json.RawMessage(`{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"items":[{"keyword":"mug","keyword_info":{"search_volume":900},"secret":"dropped"}]}]}]}`), nil
}

type chatEnv struct {
	*env
	llm   *scriptLLM
	meter *fakeMeter
	dfs   *fakeDFS
}

func newChatEnv(t *testing.T, steps ...openrouter.Result) *chatEnv {
	t.Helper()
	e := testEnv(t)
	c := &chatEnv{env: e, llm: &scriptLLM{steps: steps}, meter: &fakeMeter{}, dfs: &fakeDFS{}}
	e.svc.Chat = Chat{LLM: c.llm, Meter: c.meter, DFS: c.dfs}
	return c
}

func (c *chatEnv) ask(t *testing.T, key, question string, workspace bool) (Turn, error) {
	t.Helper()
	return c.svc.Ask(t.Context(), c.org, c.project, c.user, AskInput{Question: question, IdempotencyKey: key, UseWorkspaceCredits: workspace})
}

func TestRifzaAnswersFromTheWebsitesDataOnRifzaCredits(t *testing.T) {
	c := newChatEnv(t,
		askTools(toolCall("search_console", `{"days":28}`)),
		openrouter.Result{Text: "Clicks rose 20%. Fix the pricing page first.", Usage: openrouter.Usage{CostUSD: 0.003}},
	)
	turn, err := c.ask(t, "k1", "How is my site doing?", false)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Status != "done" || !strings.Contains(turn.Answer, "pricing page") || len(turn.Tools) != 1 || turn.Tools[0] != "search_console" || turn.FundedBy != FundedByRifza {
		t.Fatalf("turn = %+v", turn)
	}
	if turn.Credits != 3+4 {
		t.Fatalf("credits = %d, want the two steps' 3 + 4 GrowMy credits", turn.Credits)
	}
	if len(c.meter.holds) != 2 || !c.meter.holds[0].rifza || !c.meter.holds[1].rifza {
		t.Fatalf("holds = %+v, want two model steps on GrowMy credits", c.meter.holds)
	}
	tool := c.llm.reqs[1].Messages[len(c.llm.reqs[1].Messages)-1]
	if tool.Role != "tool" || !strings.Contains(tool.Content, "pricing") {
		t.Fatalf("the model did not get the Search Console data: %+v", tool)
	}
	if !strings.Contains(c.llm.reqs[0].Messages[0].Content, "Acme") || c.llm.reqs[0].Model != DefaultChatModel || c.llm.reqs[0].Provider.DataCollection != "deny" {
		t.Fatalf("first request = %+v", c.llm.reqs[0])
	}
	turns, _, err := c.svc.Turns(t.Context(), c.org, c.project, "")
	if err != nil || len(turns) != 1 || turns[0].Answer != turn.Answer {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	// Asked again with the same key: the stored answer, no new model call.
	again, err := c.ask(t, "k1", "How is my site doing?", false)
	if err != nil || again.ID != turn.ID || c.llm.calls() != 2 {
		t.Fatalf("replay = %+v, %v with %d model calls", again, err, c.llm.calls())
	}
	// The next question carries the conversation.
	if _, err := c.ask(t, "k2", "And last week?", false); err != nil {
		t.Fatal(err)
	}
	last := c.llm.reqs[len(c.llm.reqs)-1].Messages
	if len(last) != 4 || last[1].Content != "How is my site doing?" || last[2].Role != "assistant" {
		t.Fatalf("history = %+v", last)
	}
}

func TestAnAnswerBuysAtMostThreeLookupsWithBoundedRequests(t *testing.T) {
	many := `{"keywords":["a","b","c","d","e","f","g","h","i","j","k","l","A"]}`
	c := newChatEnv(t,
		askTools(
			toolCall("keyword_metrics", many),
			toolCall("competitors", `{}`),
			toolCall("google_results", `{"keyword":"best mugs"}`),
			toolCall("google_results", `{"keyword":"cheap mugs"}`),
		),
		openrouter.Result{Text: "Here is what I found.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	// Nothing paid is bought before the owner says yes (owner, 17 Dec 2026).
	waiting, err := c.ask(t, "k1", "Research my market", false)
	if err != nil {
		t.Fatal(err)
	}
	if waiting.Status != TurnWaiting || waiting.Approval == nil || len(waiting.Approval.Lookups) != 4 || len(c.dfs.paths) != 0 {
		t.Fatalf("turn = %+v, lookups bought %v", waiting, c.dfs.paths)
	}
	if l := waiting.Approval.Lookups[0]; l.Tool != "keyword_metrics" || l.MaxCredits <= 0 || !strings.Contains(l.Label, "a, b, c") || strings.Contains(l.Label, "k, l") {
		t.Fatalf("first lookup = %+v", l)
	}
	if waiting.Approval.MaxCredits < waiting.Approval.Lookups[0].MaxCredits {
		t.Fatalf("total = %d", waiting.Approval.MaxCredits)
	}
	turns, _, _ := c.svc.Turns(t.Context(), c.org, c.project, "")
	if len(turns) != 1 || turns[0].Status != TurnWaiting || turns[0].Approval == nil {
		t.Fatalf("stored turn = %+v", turns)
	}
	turn, err := c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, true)
	if err != nil || turn.Status != "done" || turn.Answer != "Here is what I found." {
		t.Fatalf("approved = %+v, %v", turn, err)
	}
	if len(c.dfs.paths) != 3 {
		t.Fatalf("lookups = %v, want 3", c.dfs.paths)
	}
	for i, rifza := range c.dfs.rifza {
		if !rifza {
			t.Errorf("lookup %d was not on GrowMy credits", i)
		}
	}
	var kw []map[string]any
	_ = json.Unmarshal([]byte(c.dfs.bodies[0]), &kw)
	if keywords, _ := kw[0]["keywords"].([]any); len(keywords) != 10 {
		t.Fatalf("keyword lookup sent %d keywords, want at most 10: %s", len(keywords), c.dfs.bodies[0])
	}
	if !strings.Contains(c.dfs.bodies[1], `"target":"acme.com"`) || !strings.Contains(c.dfs.bodies[1], `"limit":10`) {
		t.Fatalf("competitors body = %s", c.dfs.bodies[1])
	}
	var refused bool
	for _, m := range c.llm.reqs[len(c.llm.reqs)-1].Messages {
		if m.Role == "tool" && strings.Contains(m.Content, "Not bought") {
			refused = true
		}
		if strings.Contains(m.Content, "secret") {
			t.Fatal("unneeded provider fields reached the model")
		}
	}
	if !refused || len(turn.Tools) != 3 {
		t.Fatalf("fourth lookup not refused, tools = %v", turn.Tools)
	}
	// A second click finds nothing waiting and buys nothing more.
	if _, err := c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, true); !errors.Is(err, ErrTurnNotWaiting) || len(c.dfs.paths) != 3 {
		t.Fatalf("second approve = %v, lookups %d", err, len(c.dfs.paths))
	}
}

// A failed lookup must not read as "there is no data"; an empty SERP must.
func TestAFailedLookupIsNotReportedAsNoData(t *testing.T) {
	for _, tc := range []struct{ name, answer, want string }{
		{"failed task", `{"status_code":20000,"tasks":[{"status_code":50000,"status_message":"Internal Error."}]}`, "This source could not be read right now."},
		{"no search results", `{"status_code":20000,"tasks":[{"status_code":40102,"status_message":"No Search Results."}]}`, "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newChatEnv(t,
				askTools(toolCall("google_results", `{"keyword":"c++ mugs"}`)),
				openrouter.Result{Text: "Done.", Usage: openrouter.Usage{CostUSD: 0.001}},
			)
			c.dfs.answer = tc.answer
			waiting, err := c.ask(t, "k1", "Who ranks?", false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, true); err != nil {
				t.Fatal(err)
			}
			messages := c.llm.reqs[len(c.llm.reqs)-1].Messages
			if got := messages[len(messages)-1]; got.Role != "tool" || !strings.Contains(got.Content, tc.want) {
				t.Fatalf("the model read %+v, want %q", got, tc.want)
			}
			for _, want := range []string{`"keyword":"c%2B%2B mugs"`, `"resolve_goto_urls":true`, `"resolve_poisoned_results":false`} {
				if !strings.Contains(c.dfs.bodies[0], want) {
					t.Errorf("request %s lacks %s", c.dfs.bodies[0], want)
				}
			}
		})
	}
}

func TestNotNowAnswersWithoutBuying(t *testing.T) {
	c := newChatEnv(t,
		askTools(toolCall("google_results", `{"keyword":"best mugs"}`)),
		openrouter.Result{Text: "Without live data: start with your pricing page.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	waiting, err := c.ask(t, "k1", "Who ranks for best mugs?", false)
	if err != nil || waiting.Status != TurnWaiting {
		t.Fatalf("turn = %+v, %v", waiting, err)
	}
	turn, err := c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, false)
	if err != nil || turn.Status != "done" || len(c.dfs.paths) != 0 {
		t.Fatalf("declined = %+v, %v, lookups %v", turn, err, c.dfs.paths)
	}
	// Another website's turn is not this one's to approve.
	if _, err := c.svc.Approve(t.Context(), c.org, "someone-else", c.user, waiting.ID, true); err == nil {
		t.Fatal("approved a turn through another website")
	}
}

func TestOutOfRifzaCreditsAsksBeforeUsingThePlans(t *testing.T) {
	c := newChatEnv(t)
	c.meter.refuse = spend.ErrNoRifzaCredits
	if _, err := c.ask(t, "k1", "Anything new?", false); !errors.Is(err, spend.ErrNoRifzaCredits) {
		t.Fatalf("err = %v, want ErrNoRifzaCredits", err)
	}
	if c.llm.calls() != 0 {
		t.Fatal("the model was called without credits")
	}
	turns, _, _ := c.svc.Turns(t.Context(), c.org, c.project, "")
	if len(turns) != 1 || turns[0].Status != "failed" || !strings.Contains(turns[0].Error, "GrowMy credits") {
		t.Fatalf("failed turn = %+v", turns)
	}
	turn, err := c.ask(t, "k2", "Anything new?", true)
	if err != nil || turn.FundedBy != FundedByWorkspace || c.meter.holds[0].rifza {
		t.Fatalf("with the plan's credits = %+v, %v, holds %+v", turn, err, c.meter.holds)
	}
}

func TestAskNeedsTheAddOnAndAValidQuestion(t *testing.T) {
	c := newChatEnv(t)
	c.plans.paid.Store(false)
	if _, err := c.ask(t, "k1", "hi", false); !errors.Is(err, ErrPlanRequired) || c.llm.calls() != 0 {
		t.Fatalf("without the add-on = %v", err)
	}
	c.plans.paid.Store(true)
	for name, in := range map[string]AskInput{
		"empty":    {Question: "  ", IdempotencyKey: "k"},
		"too long": {Question: strings.Repeat("क", maxQuestionRunes+1), IdempotencyKey: "k"},
		"no key":   {Question: "hi"},
	} {
		if _, err := c.svc.Ask(t.Context(), c.org, c.project, c.user, in); !matchesValidation(err) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := c.svc.Ask(t.Context(), c.org, "another-project", c.user, AskInput{Question: "hi", IdempotencyKey: "k"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other project = %v", err)
	}
	c.svc.Chat = Chat{}
	if _, err := c.ask(t, "k9", "hi", false); !errors.Is(err, ErrChatUnavailable) {
		t.Fatalf("no model = %v", err)
	}
}

func matchesValidation(err error) bool {
	_, ok := errors.AsType[ValidationError](err)
	return ok
}

// Staff questions are Uplumo's own testing: Uplumo pays, no credits are taken.
func TestStaffQuestionsAreFree(t *testing.T) {
	c := newChatEnv(t)
	c.svc.AddOnStatus = func(context.Context, string) (AddOn, error) { return AddOn{Active: true, Unlimited: true}, nil }
	turn, err := c.ask(t, "k1", "hi", false)
	if err != nil || turn.FundedBy != FundedByWorkspace || c.meter.holds[0].rifza || !c.meter.holds[0].sponsored {
		t.Fatalf("staff turn = %+v, %v", turn, err)
	}
	c.svc.AddOnStatus = func(context.Context, string) (AddOn, error) { return AddOn{Active: true}, nil }
	if _, err := c.ask(t, "k2", "hi", true); err != nil || c.meter.holds[len(c.meter.holds)-1].sponsored {
		t.Fatalf("a customer's question must never be sponsored: %v", err)
	}
}

func TestTheLastStepMustAnswer(t *testing.T) {
	steps := make([]openrouter.Result, maxSteps)
	for i := range steps {
		steps[i] = askTools(toolCall("rankings", `{}`))
	}
	steps[maxSteps-1] = openrouter.Result{Text: "Final answer.", Usage: openrouter.Usage{CostUSD: 0.001}}
	c := newChatEnv(t, steps...)
	turn, err := c.ask(t, "k1", "Keep digging", false)
	if err != nil || turn.Answer != "Final answer." {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
	if c.llm.calls() != maxSteps || len(c.llm.reqs[maxSteps-1].Tools) != 0 || len(c.llm.reqs[0].Tools) == 0 {
		t.Fatalf("steps = %d; the last step must have no tools", c.llm.calls())
	}
}

// DeepSeek thinks before it answers. A step that spent its whole budget on
// thinking fails the answer with words the owner can act on, and a final
// answer that stopped at the budget says it was cut short.
func TestAnAnswerOutOfRoomSaysSo(t *testing.T) {
	c := newChatEnv(t, openrouter.Result{FinishReason: "length", Usage: openrouter.Usage{CostUSD: 0.002}})
	_, err := c.ask(t, "k1", "Explain everything about my site", false)
	if !errors.Is(err, adkmodel.ErrOutOfRoom) {
		t.Fatalf("err = %v, want ErrOutOfRoom", err)
	}
	turns, _, err := c.svc.Turns(t.Context(), c.org, c.project, "")
	if err != nil || len(turns) != 1 || turns[0].Status != "failed" || turns[0].Error != outOfRoomMessage {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	if c.llm.calls() != 1 {
		t.Fatalf("model calls = %d, want 1: a paid step is never retried", c.llm.calls())
	}

	cut := newChatEnv(t, openrouter.Result{Text: "Your clicks rose because", FinishReason: "length", Usage: openrouter.Usage{CostUSD: 0.002}})
	turn, err := cut.ask(t, "k1", "Why did clicks rise?", false)
	if err != nil || turn.Status != "done" || !strings.HasPrefix(turn.Answer, "Your clicks rose because") || !strings.HasSuffix(turn.Answer, cutNote) {
		t.Fatalf("turn = %+v, %v", turn, err)
	}
}

func TestEveryStepHasRoomToThinkAndAnswer(t *testing.T) {
	c := newChatEnv(t, openrouter.Result{Text: "Done.", Usage: openrouter.Usage{CostUSD: 0.001}})
	if _, err := c.ask(t, "k1", "How is my site?", false); err != nil {
		t.Fatal(err)
	}
	if got := c.llm.reqs[0].MaxTokens; got < 4000 {
		t.Fatalf("max tokens = %d, want room for thinking and the answer", got)
	}
}

func TestChatRoutes(t *testing.T) {
	c := newChatEnv(t, openrouter.Result{Text: "Hello from GrowMy.", Usage: openrouter.Usage{CostUSD: 0.001}})
	mux := http.NewServeMux()
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(auth.WithProjectOrganization(r.Context(), c.org), auth.User{ID: c.user})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	Mount(mux, Deps{Service: c.svc, WithSession: withUser, WithProjectAccess: func(h http.Handler) http.Handler { return h }, Logger: slog.New(slog.DiscardHandler)})
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+c.project+"/analyst/"+path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := post("chat/ask", `{"question":"hi","idempotencyKey":"r1"}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Hello from GrowMy") {
		t.Fatalf("ask = %d %s", rec.Code, rec.Body)
	}
	if rec := post("chat/turns", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"available":true`) {
		t.Fatalf("turns = %d %s", rec.Code, rec.Body)
	}
	// The chat's title is its first question; the same instant would tie.
	later := c.clock.Load().Add(time.Minute)
	c.clock.Store(&later)
	c.meter.refuse = spend.ErrNoRifzaCredits
	if rec := post("chat/ask", `{"question":"more","idempotencyKey":"r2"}`); rec.Code != http.StatusPaymentRequired || !strings.Contains(rec.Body.String(), "rifza_credits") {
		t.Fatalf("out of GrowMy credits = %d %s", rec.Code, rec.Body)
	}
	first, _, _ := c.svc.Turns(t.Context(), c.org, c.project, "")
	if rec := post("chat/clear", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"chatId":"cht_`) {
		t.Fatalf("new chat = %d %s", rec.Code, rec.Body)
	}
	if turns, _, _ := c.svc.Turns(t.Context(), c.org, c.project, ""); len(turns) != 0 {
		t.Fatalf("turns in the new chat = %+v", turns)
	}
	// The earlier chat is kept, never deleted (owner, 17 Dec 2026).
	rec := post("chat/list", `{}`)
	if rec.Code != http.StatusOK || strings.Count(rec.Body.String(), `"id":"cht_`) != 2 || !strings.Contains(rec.Body.String(), `"title":"hi"`) {
		t.Fatalf("chats = %d %s", rec.Code, rec.Body)
	}
	chats, err := c.svc.Chats(t.Context(), c.org, c.project)
	if err != nil {
		t.Fatal(err)
	}
	old, _, err := c.svc.Turns(t.Context(), c.org, c.project, chats[1].ID)
	if err != nil || len(old) != len(first) || len(old) == 0 {
		t.Fatalf("earlier chat = %+v, %v", old, err)
	}
	// An unused new chat is reused, so clicks do not pile up empty chats.
	if rec := post("chat/clear", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("second new chat = %d", rec.Code)
	}
	if again, _ := c.svc.Chats(t.Context(), c.org, c.project); len(again) != 2 {
		t.Fatalf("chats after a second click = %d", len(again))
	}
	// Another website's chat is refused.
	if _, _, err := c.svc.Turns(t.Context(), c.org, c.project, "cht_not_mine"); !errors.Is(err, ErrChatNotFound) {
		t.Fatalf("foreign chat = %v", err)
	}
	_ = time.Second
}

// With the Postgres session store, each question keeps its full ADK trace
// (question, tool call, tool result, answer) under its own session, and the
// next question starts from the chat's earlier questions and answers only.
func TestEachAnswerKeepsItsADKSessionInPostgres(t *testing.T) {
	c := newChatEnv(t,
		askTools(toolCall("search_console", `{"days":28}`)),
		openrouter.Result{Text: "Clicks rose.", Usage: openrouter.Usage{CostUSD: 0.001}},
		openrouter.Result{Text: "Last week was flat.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	c.svc.Sessions = adksession.New(c.db)
	first, err := c.ask(t, "k1", "How is my site doing?", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ask(t, "k2", "And last week?", false); err != nil {
		t.Fatal(err)
	}
	var events int
	if err := c.db.QueryRow(t.Context(), `SELECT count(*) FROM go_adk_events WHERE app_name = $1 AND user_id = $2 AND session_id = $3`,
		adkApp, c.project, first.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	if events != 4 {
		t.Fatalf("first answer's session holds %d events, want question, tool call, tool result, answer", events)
	}
	last := c.llm.reqs[len(c.llm.reqs)-1].Messages
	if len(last) != 4 || last[1].Content != "How is my site doing?" || last[2].Content != "Clicks rose." {
		t.Fatalf("second question's history = %+v", last)
	}
	for _, m := range last {
		if m.Role == "tool" {
			t.Fatal("an earlier answer's tool output was sent again")
		}
	}
}

// Two tabs clicking Approve at once buy the lookup once.
func TestConcurrentApprovalsBuyOnce(t *testing.T) {
	c := newChatEnv(t,
		askTools(toolCall("google_results", `{"keyword":"best mugs"}`)),
		openrouter.Result{Text: "Done.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	waiting, err := c.ask(t, "k1", "Who ranks for best mugs?", false)
	if err != nil || waiting.Status != TurnWaiting {
		t.Fatalf("turn = %+v, %v", waiting, err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Go(func() { _, errs[i] = c.svc.Approve(t.Context(), c.org, c.project, c.user, waiting.ID, true) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrTurnNotWaiting):
			t.Fatal(err)
		}
	}
	if ok != 1 || len(c.dfs.paths) != 1 {
		t.Fatalf("approvals that ran = %d, lookups bought = %d", ok, len(c.dfs.paths))
	}
}
