package analyst

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"google.golang.org/adk/v2/tool/toolconfirmation"
	"google.golang.org/genai"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// GrowMy never buys live data on its own. A paid tool asks first (ADK's
// tool confirmation): the answer stops, the turn waits with what it wants
// to buy and at most how many credits, and only the owner's Approve buys
// it. Not now lets GrowMy answer without it.

// TurnWaiting is a turn that waits for the owner to approve a paid lookup.
const TurnWaiting = "waiting"

// approvalTools need the owner's yes before each call: the paid lookups,
// and the one website change GrowMy may make.
var approvalTools = []string{"keyword_metrics", "competitors", "google_results", "change_title"}

// Approval is the paid lookups a turn waits for: the ones the model asked
// for in one step, approved or declined together with one click.
type Approval struct {
	Lookups []Lookup `json:"lookups"`
	// MaxCredits is the most they can cost together.
	MaxCredits int64 `json:"maxCredits"`
}

// Lookup is one paid call waiting for approval.
type Lookup struct {
	// CallID answers ADK's confirmation request.
	CallID string `json:"callId"`
	Tool   string `json:"tool"`
	// Label says in plain words what would be bought.
	Label string `json:"label"`
	// MaxCredits is the most the lookup can cost, from the same estimate
	// the spend guard holds.
	MaxCredits int64 `json:"maxCredits"`
}

// add puts one more lookup on the approval.
func (a *Approval) add(l Lookup) *Approval {
	if a == nil {
		a = &Approval{}
	}
	a.Lookups = append(a.Lookups, l)
	a.MaxCredits += l.MaxCredits
	return a
}

// ErrTurnNotWaiting means the turn was already approved, declined or never
// waited.
var ErrTurnNotWaiting = ValidationError("This question is no longer waiting for you.")

// approvalFor describes a paid call for the owner, priced by the request
// it would send.
func (s *Service) lookupFor(p project, site siteInfo, callID string, call *genai.FunctionCall) Lookup {
	var args struct {
		Keywords    []string `json:"keywords"`
		Domain      string   `json:"domain"`
		Keyword     string   `json:"keyword"`
		Path        string   `json:"path"`
		PageID      string   `json:"page_id"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
	}
	raw, _ := json.Marshal(call.Args)
	_ = json.Unmarshal(raw, &args)
	a := Lookup{CallID: callID, Tool: call.Name}
	if path, body, err := paidRequest(p, site, call.Name, args.Keywords, args.Domain, args.Keyword); err == nil {
		a.MaxCredits = billing.CreditsForUSD(dataforseo.EstimateUSD(path, body))
	}
	switch call.Name {
	case "keyword_metrics":
		a.Label = "Live Google data (volume, difficulty, CPC) for: " + clip(strings.Join(args.Keywords[:min(len(args.Keywords), maxKeywordsAsk)], ", "), 200)
	case "competitors":
		target := cleanDomain(args.Domain)
		if target == "" {
			target = cleanDomain(p.Domain)
		}
		a.Label = "The domains competing with " + target + " on Google"
	case "google_results":
		a.Label = "Google's live top 10 for “" + clip(strings.TrimSpace(args.Keyword), 80) + "”"
	case "change_title":
		page := strings.TrimSpace(args.Path)
		if page == "" {
			page = args.PageID
		}
		var parts []string
		if t := strings.TrimSpace(args.Title); t != "" {
			parts = append(parts, "title to “"+clip(t, 120)+"”")
		}
		if d := strings.TrimSpace(args.Description); d != "" {
			parts = append(parts, "description to “"+clip(d, 200)+"”")
		}
		a.Label = "Change the Google " + strings.Join(parts, " and ") + " on " + clip(page, 120) + " (the old one is kept; you publish in Fix it)"
	}
	return a
}

// Approve answers a waiting turn: yes buys the lookup and lets GrowMy
// finish; no lets it answer without it. A turn is answered once: a second
// click finds it no longer waiting.
func (s *Service) Approve(ctx context.Context, org, projectID, userID, turnID string, yes bool) (Turn, error) {
	if !s.chatReady() {
		return Turn{}, ErrChatUnavailable
	}
	p, err := s.project(ctx, org, projectID)
	if err != nil {
		return Turn{}, err
	}
	var t Turn
	var raw []byte
	var steps int
	err = s.DB.QueryRow(ctx, `WITH old AS (
			SELECT id, approval FROM go_rifza_turns
			WHERE id = $1 AND organization_id = $2 AND project_id = $3 AND status = 'waiting' FOR UPDATE)
		UPDATE go_rifza_turns t SET status = 'running', approval = NULL FROM old WHERE t.id = old.id
		RETURNING t.id, t.question, t.tools, t.credits, t.funded_by, t.created_at, old.approval, t.steps`, turnID, org, projectID).
		Scan(&t.ID, &t.Question, &t.Tools, &t.Credits, &t.FundedBy, &t.CreatedAt, &raw, &steps)
	if errors.Is(err, pgx.ErrNoRows) {
		return Turn{}, ErrTurnNotWaiting
	}
	if err != nil {
		return Turn{}, fmt.Errorf("claim waiting rifza turn: %w", err)
	}
	var pending Approval
	if err := json.Unmarshal(raw, &pending); err != nil || len(pending.Lookups) == 0 {
		return s.failTurn(ctx, t, fmt.Errorf("read rifza approval: %w", err))
	}
	runCtx, cancel := context.WithTimeout(ctx, chatTimeout)
	defer cancel()
	runCtx = spend.WithUserID(spend.WithRifzaMeter(spend.WithCreditMeter(spend.WithIdempotencyKey(runCtx, "rifza:"+t.ID+":"+pending.Lookups[0].CallID))), userID)
	switch {
	case s.unlimited(ctx, org):
		runCtx = spend.WithSponsored(runCtx)
	case t.FundedBy == FundedByRifza:
		runCtx = spend.WithRifzaCredits(runCtx)
	}
	reply := &genai.Content{Role: genai.RoleUser}
	for _, l := range pending.Lookups {
		reply.Parts = append(reply.Parts, &genai.Part{FunctionResponse: &genai.FunctionResponse{
			ID: l.CallID, Name: toolconfirmation.FunctionCallName, Response: map[string]any{"confirmed": yes},
		}})
	}
	result, err := s.runAgent(runCtx, org, userID, p, t.ID, reply, steps)
	return s.finishTurn(ctx, runCtx, t, result, err)
}

// finishTurn stores what a run of the agent produced: the answer, a new
// wait for approval, or the failure.
func (s *Service) finishTurn(ctx, runCtx context.Context, t Turn, result agentResult, runErr error) (Turn, error) {
	for _, name := range result.Tools {
		if !slices.Contains(t.Tools, name) {
			t.Tools = append(t.Tools, name)
		}
	}
	t.Credits += spend.RifzaCreditsCharged(runCtx) + spend.CreditsCharged(runCtx)
	if runErr != nil {
		return s.failTurn(ctx, t, runErr)
	}
	save, done := context.WithTimeout(context.WithoutCancel(ctx), chatChargeWait)
	defer done()
	if result.Pending != nil {
		raw, err := json.Marshal(result.Pending)
		if err != nil {
			return Turn{}, fmt.Errorf("encode rifza approval: %w", err)
		}
		t.Status, t.Approval = TurnWaiting, result.Pending
		if _, err := s.DB.Exec(save, `UPDATE go_rifza_turns SET status = 'waiting', approval = $2, tools = $3, credits = $4, steps = steps + $5 WHERE id = $1`,
			t.ID, raw, t.Tools, t.Credits, result.Steps); err != nil {
			return Turn{}, fmt.Errorf("save waiting rifza turn: %w", err)
		}
		return t, nil
	}
	t.Answer, t.Status = result.Text, "done"
	if _, err := s.DB.Exec(save, `UPDATE go_rifza_turns SET answer = $2, tools = $3, credits = $4, status = 'done', steps = steps + $5, finished_at = now() WHERE id = $1`,
		t.ID, t.Answer, t.Tools, t.Credits, result.Steps); err != nil {
		return Turn{}, fmt.Errorf("save rifza answer: %w", err)
	}
	return t, nil
}
