package analyst

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/jsonschema-go/jsonschema"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/platform"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/adk/v2/tool/toolconfirmation"
	"google.golang.org/genai"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/adkmodel"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
)

// GrowMy runs on Google's Agent Development Kit (ADK): an llmagent with the
// website's tools, one ADK session per question. The session starts with the
// chat's earlier questions and answers as text only, never their tool
// output, so a long chat does not resend (and pay for) every lookup again. Money stays where it was: every
// model step goes through s.step (credits held at the ceiling, settled at
// the real cost) and every tool through runTool (paid lookups capped per
// answer).

// adkApp names GrowMy's sessions in the session store; the user is the
// website, the session is one question (its turn ID).
const adkApp = "growmy"

// agentResult is what one run of the agent produced: the answer, or the
// paid lookup it waits to be approved before buying.
type agentResult struct {
	Text    string
	Tools   []string
	Steps   int
	Pending *Approval
}

// answer runs a new question through the agent. At most maxSteps model
// calls; the last one has no tools, so it must answer.
func (s *Service) answer(ctx context.Context, org, userID string, p project, sessionID string, history []openrouter.Message, question string) (agentResult, error) {
	if err := s.openSession(ctx, s.sessions(), p.ID, sessionID, history); err != nil {
		return agentResult{}, err
	}
	return s.runAgent(ctx, org, userID, p, sessionID, genai.NewContentFromText(question, genai.RoleUser), 0)
}

// runAgent runs the agent on one message in the question's session.
// stepsUsed counts the model calls the question already made (before it
// waited for approval), so the answer's limit holds across the wait.
func (s *Service) runAgent(ctx context.Context, org, userID string, p project, sessionID string, msg *genai.Content, stepsUsed int) (agentResult, error) {
	site, err := s.siteSettings(ctx, p.ID)
	if err != nil {
		return agentResult{}, err
	}
	facts, err := s.knownFacts(ctx, org, p.ID)
	if err != nil {
		return agentResult{}, err
	}
	run := &agentRun{start: stepsUsed, steps: stepsUsed}
	tools, err := s.agentTools(org, userID, p, site, run) //nolint:contextcheck // each tool runs on the context ADK hands it, which carries this answer's spend meters
	if err != nil {
		return agentResult{}, err
	}
	modelName := s.Chat.Model
	if modelName == "" {
		modelName = DefaultChatModel
	}
	llm := &adkmodel.Model{
		ModelName: modelName,
		Base: openrouter.Request{
			MaxTokens: maxStepTokens,
			Provider: &openrouter.ProviderPreferences{
				MaxPrice:       &openrouter.MaxPrice{Prompt: rifzaMaxPriceIn, Completion: rifzaMaxPriceOut},
				DataCollection: "deny",
			},
		},
		Step: func(ctx context.Context, req openrouter.Request) (openrouter.Result, error) {
			return s.step(ctx, org, req)
		},
	}
	instruction := systemPrompt(p, site, s.now()) + memoryPrompt(facts)
	growmy, err := llmagent.New(llmagent.Config{
		Name:        "growmy",
		Description: "GrowMy, the SEO and AI-search analyst for one website.",
		Model:       llm,
		// A provider, not Instruction: the prompt holds JSON braces that
		// Instruction would read as state placeholders.
		InstructionProvider: func(agent.ReadonlyContext) (string, error) { return instruction, nil },
		Tools:               tools,
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{
			func(_ agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
				if run.step() >= maxSteps && req.Config != nil {
					// The last step answers with what it has.
					req.Config.Tools = nil
					req.Tools = nil
				}
				return nil, nil
			},
		},
	})
	if err != nil {
		return agentResult{}, fmt.Errorf("build growmy agent: %w", err)
	}
	r, err := runner.New(runner.Config{AppName: adkApp, Agent: growmy, SessionService: s.sessions()})
	if err != nil {
		return agentResult{}, fmt.Errorf("build growmy runner: %w", err)
	}
	// One tool after another, in the model's order: the caps on paid
	// lookups and saved facts then keep the first calls, every time.
	ctx = platform.WithTaskRunner(ctx, func(ctx context.Context, tasks []func(context.Context)) {
		for _, task := range tasks {
			task(ctx)
		}
	})
	out := agentResult{}
	var text string
	cut := false // the final answer stopped at the output budget
	for event, err := range r.Run(ctx, p.ID, sessionID, msg, agent.RunConfig{MaxLLMCalls: max(1, maxSteps-stepsUsed)}) {
		if err != nil {
			out.Tools, out.Steps = run.usedTools(), run.stepsMade()
			return out, fmt.Errorf("growmy agent: %w", err)
		}
		if event == nil || event.Content == nil {
			continue
		}
		for _, part := range event.Content.Parts {
			if part == nil || part.FunctionCall == nil || part.FunctionCall.Name != toolconfirmation.FunctionCallName {
				continue
			}
			original, err := toolconfirmation.OriginalCallFrom(part.FunctionCall)
			if err != nil {
				return out, fmt.Errorf("read growmy approval request: %w", err)
			}
			out.Pending = out.Pending.add(s.lookupFor(p, site, part.FunctionCall.ID, original))
		}
		if !event.IsFinalResponse() {
			continue
		}
		for _, part := range event.Content.Parts {
			if part != nil && part.Text != "" && !part.Thought {
				text += part.Text
			}
		}
		cut = event.FinishReason == genai.FinishReasonMaxTokens
	}
	out.Tools, out.Steps = run.usedTools(), run.stepsMade()
	if out.Pending != nil {
		return out, nil
	}
	out.Text = strings.TrimSpace(text)
	if out.Text == "" || !utf8.ValidString(out.Text) {
		return out, errors.New("rifza returned an empty answer")
	}
	if cut {
		out.Text += "\n\n" + cutNote
	}
	return out, nil
}

// cutNote ends an answer that stopped at the output budget, so the owner
// knows it is not complete and how to get the rest.
const cutNote = "_This answer was cut short. Ask \"continue\" for the rest._"

// sessions is the ADK session store: Postgres in production; otherwise one
// in-memory store for this service, so an answer that waits for approval
// can carry on in the same session.
func (s *Service) sessions() session.Service {
	if s.Sessions != nil {
		return s.Sessions
	}
	s.memSessions.Do(func() { s.memStore = session.InMemoryService() })
	return s.memStore
}

// openSession makes sure the question has its ADK session, starting with
// the chat's earlier questions and answers, so the conversation carries on.
func (s *Service) openSession(ctx context.Context, sessions session.Service, projectID, sessionID string, history []openrouter.Message) error {
	got, err := sessions.Get(ctx, &session.GetRequest{AppName: adkApp, UserID: projectID, SessionID: sessionID, NumRecentEvents: 1})
	if err == nil && got.Session.Events().Len() > 0 {
		return nil
	}
	var current session.Session
	switch {
	case err == nil:
		current = got.Session
	case errors.Is(err, session.ErrNotFound):
		created, err := sessions.Create(ctx, &session.CreateRequest{AppName: adkApp, UserID: projectID, SessionID: sessionID})
		if err != nil {
			return fmt.Errorf("create growmy session: %w", err)
		}
		current = created.Session
	default:
		return fmt.Errorf("read growmy session: %w", err)
	}
	for _, m := range history {
		role, author := genai.RoleUser, "user"
		if m.Role == "assistant" {
			role, author = genai.RoleModel, "growmy"
		}
		ev := session.NewEvent(ctx, "history")
		ev.Author = author
		ev.Content = genai.NewContentFromText(m.Content, genai.Role(role))
		if err := sessions.AppendEvent(ctx, current, ev); err != nil {
			return fmt.Errorf("carry growmy history: %w", err)
		}
	}
	return nil
}

// agentRun counts one answer's model steps and the tools it used. Tools
// may be called from more than one goroutine.
type agentRun struct {
	mu          sync.Mutex
	start       int // steps made before this run (an approval's wait)
	steps       int
	used        []string
	paid, saved int
}

func (r *agentRun) step() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.steps++
	return r.steps
}

// stepsMade is the model calls this run made, not counting earlier ones.
func (r *agentRun) stepsMade() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.steps - r.start
}

func (r *agentRun) usedTools() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.used)
}

// agentTools wraps GrowMy's tools for ADK. Each one runs runTool with the
// answer's counters, so the paid-lookup cap and the remember cap hold
// across the whole answer.
func (s *Service) agentTools(org, userID string, p project, site siteInfo, run *agentRun) ([]tool.Tool, error) {
	var out []tool.Tool
	for _, def := range chatTools() {
		var schema jsonschema.Schema
		if err := json.Unmarshal(def.Parameters, &schema); err != nil {
			return nil, fmt.Errorf("read schema of growmy tool %s: %w", def.Name, err)
		}
		// ADK refuses arguments over a schema limit, which costs a model
		// step to fix. The tools enforce their own limits (the first ten
		// keywords, a fact's length), so the call goes through instead.
		loosen(&schema)
		name := def.Name
		// A paid lookup waits for the owner's yes, every time.
		cfg := functiontool.Config{Name: name, Description: def.Description, InputSchema: &schema, RequireConfirmation: slices.Contains(approvalTools, name)}
		t, err := functiontool.New(cfg,
			func(ctx agent.Context, args map[string]any) (map[string]any, error) {
				raw, err := json.Marshal(args)
				if err != nil {
					return nil, fmt.Errorf("encode growmy tool args: %w", err)
				}
				run.mu.Lock()
				if !slices.Contains(run.used, name) {
					run.used = append(run.used, name)
				}
				run.mu.Unlock()
				call := openrouter.ToolCall{Type: "function", Function: openrouter.FunctionCall{Name: name, Arguments: string(raw)}}
				return map[string]any{"result": s.runAgentTool(ctx, org, userID, p, site, call, run)}, nil
			})
		if err != nil {
			return nil, fmt.Errorf("build growmy tool %s: %w", name, err)
		}
		out = append(out, t)
	}
	return out, nil
}

// runAgentTool runs one tool with the answer's shared counters.
func (s *Service) runAgentTool(ctx context.Context, org, userID string, p project, site siteInfo, call openrouter.ToolCall, run *agentRun) string {
	run.mu.Lock()
	defer run.mu.Unlock()
	return s.runTool(ctx, org, userID, p, site, call, &run.paid, &run.saved)
}

// loosen drops length and count limits from a tool schema, at every level.
func loosen(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.MaxItems, s.MaxLength = nil, nil
	loosen(s.Items)
	for _, p := range s.Properties {
		loosen(p)
	}
}
