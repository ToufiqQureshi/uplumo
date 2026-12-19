// Package adkmodel runs Google ADK agents on Uplumo's OpenRouter client. It
// implements ADK's model.LLM by converting ADK's genai requests and replies
// to and from openrouter types. It never calls the network: the caller's
// Step does, so credits are held before a call and settled after it exactly
// as for any other model call.
package adkmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"math"
	"strings"

	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
)

// Step sends one request and returns the assembled result. The caller's Step
// holds credits, calls OpenRouter and settles the real cost.
type Step func(ctx context.Context, req openrouter.Request) (openrouter.Result, error)

// Model is an ADK model.LLM over one OpenRouter model.
type Model struct {
	// ModelName is the OpenRouter model, e.g. "deepseek/deepseek-v4-pro-0813".
	ModelName string
	// Base carries MaxTokens, Provider and ReasoningEffort into every
	// request; Model, Messages and Tools come from the agent's request.
	// An agent's MaxOutputTokens may lower MaxTokens, never raise it, so the
	// credit ceiling the caller planned for holds.
	Base openrouter.Request
	Step Step
}

// Name is the OpenRouter model name.
func (m *Model) Name() string { return m.ModelName }

// Capabilities reports none: an output schema is not sent together with tools.
func (m *Model) Capabilities() model.Capabilities { return model.Capabilities{} }

// GenerateContent makes one Step and yields its whole reply once. stream is
// ignored: the reply is never partial.
func (m *Model) GenerateContent(ctx context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	return func(yield func(*model.LLMResponse, error) bool) {
		orReq, err := m.Request(req)
		if err != nil {
			yield(nil, err)
			return
		}
		result, err := m.Step(ctx, orReq)
		if err != nil {
			yield(nil, err)
			return
		}
		resp, err := Response(result)
		yield(resp, err)
	}
}

// Request converts an ADK request into the OpenRouter request Step gets.
func (m *Model) Request(req *model.LLMRequest) (openrouter.Request, error) {
	if req == nil {
		return openrouter.Request{}, errors.New("adkmodel: nil request")
	}
	out := m.Base
	out.Model = m.ModelName
	out.Messages, out.Tools = nil, nil
	cfg := req.Config
	if cfg != nil {
		if system := text(cfg.SystemInstruction); system != "" {
			out.Messages = append(out.Messages, openrouter.Message{Role: "system", Content: system})
		}
		if cfg.MaxOutputTokens > 0 && (out.MaxTokens == 0 || int(cfg.MaxOutputTokens) < out.MaxTokens) {
			out.MaxTokens = int(cfg.MaxOutputTokens)
		}
		if cfg.ResponseMIMEType == "application/json" {
			out.JSONObject = true
		}
		tools, err := convertTools(cfg.Tools)
		if err != nil {
			return openrouter.Request{}, err
		}
		out.Tools = tools
	}
	for _, c := range req.Contents {
		msgs, err := convertContent(c)
		if err != nil {
			return openrouter.Request{}, err
		}
		out.Messages = append(out.Messages, msgs...)
	}
	if len(out.Messages) == 0 {
		return openrouter.Request{}, errors.New("adkmodel: request has nothing to send")
	}
	return out, nil
}

// text joins a content's text parts, leaving out model thoughts.
func text(c *genai.Content) string {
	if c == nil {
		return ""
	}
	var b strings.Builder
	for _, p := range c.Parts {
		if p != nil && p.Text != "" && !p.Thought {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// convertContent turns one ADK content into chat messages: the model's text
// and function calls become one assistant message; function responses
// (which ADK sends as user content) become one tool message each.
func convertContent(c *genai.Content) ([]openrouter.Message, error) {
	if c == nil {
		return nil, nil
	}
	var calls []openrouter.ToolCall
	var replies []openrouter.Message
	for _, p := range c.Parts {
		switch {
		case p == nil:
		case p.FunctionCall != nil:
			if p.FunctionCall.ID == "" || p.FunctionCall.Name == "" {
				return nil, fmt.Errorf("adkmodel: function call without id or name: %q", p.FunctionCall.Name)
			}
			args, err := json.Marshal(p.FunctionCall.Args)
			if err != nil {
				return nil, fmt.Errorf("adkmodel: encode arguments of %s: %w", p.FunctionCall.Name, err)
			}
			if p.FunctionCall.Args == nil {
				args = []byte("{}")
			}
			calls = append(calls, openrouter.ToolCall{ID: p.FunctionCall.ID, Type: "function",
				Function: openrouter.FunctionCall{Name: p.FunctionCall.Name, Arguments: string(args)}})
		case p.FunctionResponse != nil:
			if p.FunctionResponse.ID == "" {
				return nil, fmt.Errorf("adkmodel: function response without id: %q", p.FunctionResponse.Name)
			}
			body, err := json.Marshal(p.FunctionResponse.Response)
			if err != nil {
				return nil, fmt.Errorf("adkmodel: encode response of %s: %w", p.FunctionResponse.Name, err)
			}
			replies = append(replies, openrouter.Message{Role: "tool", ToolCallID: p.FunctionResponse.ID, Content: string(body)})
		}
	}
	words := text(c)
	var out []openrouter.Message
	if c.Role == genai.RoleModel {
		if words != "" || len(calls) > 0 {
			out = append(out, openrouter.Message{Role: "assistant", Content: words, ToolCalls: calls})
		}
		return append(out, replies...), nil
	}
	out = append(out, replies...)
	if words != "" {
		out = append(out, openrouter.Message{Role: "user", Content: words})
	}
	return out, nil
}

func convertTools(tools []*genai.Tool) ([]openrouter.Tool, error) {
	var out []openrouter.Tool
	for i, t := range tools {
		if t == nil {
			continue
		}
		if len(t.FunctionDeclarations) == 0 {
			return nil, fmt.Errorf("adkmodel: tool %d is not a function tool", i)
		}
		for _, d := range t.FunctionDeclarations {
			if d == nil || d.Name == "" {
				return nil, fmt.Errorf("adkmodel: function declaration %d has no name", i)
			}
			params := json.RawMessage(`{"type":"object","properties":{}}`)
			var schema any
			switch {
			case d.ParametersJsonSchema != nil:
				schema = d.ParametersJsonSchema
			case d.Parameters != nil:
				schema = d.Parameters
			}
			if schema != nil {
				raw, err := json.Marshal(schema)
				if err != nil {
					return nil, fmt.Errorf("adkmodel: encode schema of %s: %w", d.Name, err)
				}
				params = raw
			}
			out = append(out, openrouter.Tool{Name: d.Name, Description: d.Description, Parameters: params})
		}
	}
	return out, nil
}

// ErrOutOfRoom means the model spent its whole output budget, usually on
// thinking, before it wrote an answer or called a tool.
var ErrOutOfRoom = errors.New("adkmodel: the model used its whole output budget before answering")

// Response converts an OpenRouter result into ADK's reply.
func Response(r openrouter.Result) (*model.LLMResponse, error) {
	var parts []*genai.Part
	if r.Text != "" {
		parts = append(parts, genai.NewPartFromText(r.Text))
	}
	for _, call := range r.ToolCalls {
		if call.ID == "" || call.Function.Name == "" {
			return nil, fmt.Errorf("adkmodel: tool call without id or name: %q", call.Function.Name)
		}
		args := map[string]any{}
		if strings.TrimSpace(call.Function.Arguments) != "" {
			if err := json.Unmarshal([]byte(call.Function.Arguments), &args); err != nil {
				return nil, fmt.Errorf("adkmodel: arguments of %s are not a JSON object: %w", call.Function.Name, err)
			}
		}
		parts = append(parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: call.ID, Name: call.Function.Name, Args: args}})
	}
	if len(parts) == 0 {
		if r.FinishReason == "length" {
			return nil, ErrOutOfRoom
		}
		return nil, errors.New("adkmodel: the model returned nothing")
	}
	finish := genai.FinishReasonStop
	if r.FinishReason == "length" {
		finish = genai.FinishReasonMaxTokens
	}
	return &model.LLMResponse{
		Content:      &genai.Content{Role: genai.RoleModel, Parts: parts},
		FinishReason: finish,
		TurnComplete: true,
		UsageMetadata: &genai.GenerateContentResponseUsageMetadata{
			PromptTokenCount:     clamp32(r.Usage.PromptTokens),
			CandidatesTokenCount: clamp32(r.Usage.CompletionTokens),
			TotalTokenCount:      clamp32(r.Usage.PromptTokens + r.Usage.CompletionTokens),
		},
	}, nil
}

func clamp32(n int) int32 { return int32(max(0, min(n, math.MaxInt32))) }
