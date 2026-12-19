package adkmodel

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
	"google.golang.org/genai"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
)

// fakeStep answers with the queued results and records what it was sent.
type fakeStep struct {
	mu      sync.Mutex
	replies []openrouter.Result
	err     error
	sent    []openrouter.Request
}

func (f *fakeStep) step(_ context.Context, req openrouter.Request) (openrouter.Result, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, req)
	if f.err != nil {
		return openrouter.Result{}, f.err
	}
	if len(f.replies) == 0 {
		return openrouter.Result{}, errors.New("no reply queued")
	}
	r := f.replies[0]
	f.replies = f.replies[1:]
	return r, nil
}

type weatherArgs struct {
	City string `json:"city"`
}

// The whole path through a real ADK agent and runner: the instruction
// reaches the model as the system message, the tool runs once, its answer
// goes back as a tool message with the call's id, and the final text is the
// model's.
func TestAnAgentRunsAToolThroughOpenRouterTypes(t *testing.T) {
	fake := &fakeStep{replies: []openrouter.Result{
		{ToolCalls: []openrouter.ToolCall{{ID: "call_1", Type: "function", Function: openrouter.FunctionCall{Name: "weather", Arguments: `{"city":"Zürich"}`}}}, Usage: openrouter.Usage{PromptTokens: 10, CompletionTokens: 2}},
		{Text: "It is sunny in Zürich.", FinishReason: "stop"},
	}}
	ran := 0
	weather, err := functiontool.New(functiontool.Config{Name: "weather", Description: "Weather for a city."},
		func(_ agent.Context, args weatherArgs) (map[string]any, error) {
			ran++
			return map[string]any{"sky": "sunny in " + args.City}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	llm := &Model{ModelName: "test/model", Base: openrouter.Request{MaxTokens: 500}, Step: fake.step}
	a, err := llmagent.New(llmagent.Config{
		Name: "helper", Model: llm, Tools: []tool.Tool{weather},
		InstructionProvider: func(agent.ReadonlyContext) (string, error) { return `Answer in JSON {"a":1}.`, nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	r, err := runner.NewInMemory("app", a)
	if err != nil {
		t.Fatal(err)
	}
	var final string
	for ev, err := range r.Run(t.Context(), "u1", "", genai.NewContentFromText("Weather in Zürich?", genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			t.Fatal(err)
		}
		if ev.IsFinalResponse() && ev.Content != nil {
			final += text(ev.Content)
		}
	}
	if final != "It is sunny in Zürich." || ran != 1 {
		t.Fatalf("final %q, tool ran %d times", final, ran)
	}
	if len(fake.sent) != 2 {
		t.Fatalf("model calls = %d, want 2", len(fake.sent))
	}
	first, second := fake.sent[0], fake.sent[1]
	if first.Model != "test/model" || first.MaxTokens != 500 || first.Messages[0].Role != "system" || !strings.Contains(first.Messages[0].Content, `{"a":1}`) {
		t.Fatalf("first request = %+v", first)
	}
	if len(first.Tools) != 1 || first.Tools[0].Name != "weather" || !strings.Contains(string(first.Tools[0].Parameters), `"city"`) {
		t.Fatalf("tools = %+v", first.Tools)
	}
	var sawCall, sawReply bool
	for _, m := range second.Messages {
		if m.Role == "assistant" && len(m.ToolCalls) == 1 && m.ToolCalls[0].ID == "call_1" && strings.Contains(m.ToolCalls[0].Function.Arguments, "Zürich") {
			sawCall = true
		}
		if m.Role == "tool" && m.ToolCallID == "call_1" && strings.Contains(m.Content, "sunny in Zürich") {
			sawReply = true
		}
	}
	if !sawCall || !sawReply {
		t.Fatalf("second request lost the tool round trip: %+v", second.Messages)
	}
}

func TestRequestSettings(t *testing.T) {
	user := []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}
	cases := []struct {
		name    string
		cfg     *genai.GenerateContentConfig
		max     int
		json    bool
		wantErr bool
	}{
		{"base max", &genai.GenerateContentConfig{}, 500, false, false},
		{"agent may lower max", &genai.GenerateContentConfig{MaxOutputTokens: 100}, 100, false, false},
		{"agent may not raise max", &genai.GenerateContentConfig{MaxOutputTokens: 9000}, 500, false, false},
		{"json mode", &genai.GenerateContentConfig{ResponseMIMEType: "application/json"}, 500, true, false},
		{"non-function tool", &genai.GenerateContentConfig{Tools: []*genai.Tool{{GoogleSearch: &genai.GoogleSearch{}}}}, 0, false, true},
		{"no config", nil, 500, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := &Model{ModelName: "m", Base: openrouter.Request{MaxTokens: 500}}
			got, err := m.Request(&model.LLMRequest{Contents: user, Config: tc.cfg})
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err == nil && (got.MaxTokens != tc.max || got.JSONObject != tc.json) {
				t.Fatalf("got max %d json %v", got.MaxTokens, got.JSONObject)
			}
		})
	}
	if _, err := (&Model{}).Request(&model.LLMRequest{}); err == nil {
		t.Fatal("an empty request was accepted")
	}
}

func TestResponses(t *testing.T) {
	cases := []struct {
		name    string
		in      openrouter.Result
		wantErr bool
		finish  genai.FinishReason
	}{
		{"text", openrouter.Result{Text: "ok"}, false, genai.FinishReasonStop},
		{"cut off", openrouter.Result{Text: "ok", FinishReason: "length"}, false, genai.FinishReasonMaxTokens},
		{"call without args", openrouter.Result{ToolCalls: []openrouter.ToolCall{{ID: "c", Function: openrouter.FunctionCall{Name: "t"}}}}, false, genai.FinishReasonStop},
		{"bad args", openrouter.Result{ToolCalls: []openrouter.ToolCall{{ID: "c", Function: openrouter.FunctionCall{Name: "t", Arguments: "{nope"}}}}, true, ""},
		{"args not an object", openrouter.Result{ToolCalls: []openrouter.ToolCall{{ID: "c", Function: openrouter.FunctionCall{Name: "t", Arguments: "[1]"}}}}, true, ""},
		{"call without id", openrouter.Result{ToolCalls: []openrouter.ToolCall{{Function: openrouter.FunctionCall{Name: "t"}}}}, true, ""},
		{"nothing", openrouter.Result{}, true, ""},
		{"thought until the budget ran out", openrouter.Result{FinishReason: "length"}, true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Response(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v", err)
			}
			if err == nil && got.FinishReason != tc.finish {
				t.Fatalf("finish = %v", got.FinishReason)
			}
		})
	}
}

func TestOutOfRoomIsItsOwnError(t *testing.T) {
	if _, err := Response(openrouter.Result{FinishReason: "length"}); !errors.Is(err, ErrOutOfRoom) {
		t.Fatalf("err = %v, want ErrOutOfRoom", err)
	}
	if _, err := Response(openrouter.Result{}); errors.Is(err, ErrOutOfRoom) {
		t.Fatalf("an empty reply that did not hit the budget is not out of room: %v", err)
	}
}

func TestAStepErrorReachesTheAgent(t *testing.T) {
	boom := errors.New("out of credits")
	m := &Model{ModelName: "m", Base: openrouter.Request{MaxTokens: 10}, Step: (&fakeStep{err: boom}).step}
	for _, err := range m.GenerateContent(t.Context(), &model.LLMRequest{Contents: []*genai.Content{genai.NewContentFromText("hi", genai.RoleUser)}}, false) {
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
	}
}
