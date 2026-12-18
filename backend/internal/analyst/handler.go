package analyst

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// maxBody fits a 2,000-character question in any script.
const maxBody = 16 << 10

// previewTimeout covers the free reads of every source.
const previewTimeout = 90 * time.Second

// Deps are the route middleware and the service.
type Deps struct {
	Logger            *slog.Logger
	Service           *Service // nil answers 503
	WithSession       func(http.Handler) http.Handler
	WithProjectAccess func(http.Handler) http.Handler
}

// Mount registers GrowMy's routes under a project. Every route is a POST with
// a JSON body. Only chat/ask and report/write can start paid work; overview,
// schedule, preview,
// chat/turns, chat/clear, memory/* and tasks/* read and write rows or make free
// reads. report/write pays for one model call per website per week.
func Mount(mux *http.ServeMux, d Deps) {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	protect := func(h http.Handler) http.Handler { return d.WithSession(d.WithProjectAccess(h)) }
	base := "POST /api/v1/projects/{projectId}/analyst/"
	mux.Handle(base+"overview", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		return r.svc.Overview(r.ctx, r.org, r.project)
	})))
	mux.Handle(base+"schedule", protect(handle(d, func(r request) (any, error) {
		var in ScheduleInput
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		user, ok := auth.UserFromContext(r.ctx)
		if !ok {
			return nil, errors.New("analyst schedule request without user")
		}
		return r.svc.Save(r.ctx, r.org, r.project, user.ID, user.Email, in)
	})))
	mux.Handle(base+"preview", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(r.ctx, previewTimeout)
		defer cancel()
		// The reads can take longer than the server's default write
		// deadline; lift it for this request only.
		_ = http.NewResponseController(r.w).SetWriteDeadline(time.Now().Add(previewTimeout + 10*time.Second))
		return r.svc.Preview(ctx, r.org, r.project)
	})))
	mux.Handle(base+"chat/turns", protect(handle(d, func(r request) (any, error) {
		var in struct {
			ChatID string `json:"chatId"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		turns, chatID, err := r.svc.Turns(r.ctx, r.org, r.project, in.ChatID)
		return map[string]any{"turns": turns, "chatId": chatID, "available": r.svc.chatReady()}, err
	})))
	// ask is the one route that spends: model calls and, when GrowMy decides,
	// up to three DataForSEO lookups, held and charged per step.
	mux.Handle(base+"chat/ask", protect(handle(d, func(r request) (any, error) {
		var in AskInput
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		user, ok := auth.UserFromContext(r.ctx)
		if !ok {
			return nil, errors.New("rifza chat request without user")
		}
		_ = http.NewResponseController(r.w).SetWriteDeadline(time.Now().Add(chatTimeout + 15*time.Second))
		return r.svc.Ask(r.ctx, r.org, r.project, user.ID, in)
	})))
	// approve answers a turn waiting for the owner's yes: yes buys the one
	// paid lookup it named, then GrowMy finishes the answer.
	mux.Handle(base+"chat/approve", protect(handle(d, func(r request) (any, error) {
		var in struct {
			TurnID  string `json:"turnId"`
			Approve bool   `json:"approve"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		user, ok := auth.UserFromContext(r.ctx)
		if !ok {
			return nil, errors.New("rifza approve request without user")
		}
		_ = http.NewResponseController(r.w).SetWriteDeadline(time.Now().Add(chatTimeout + 15*time.Second))
		return r.svc.Approve(r.ctx, r.org, r.project, user.ID, in.TurnID, in.Approve)
	})))
	mux.Handle(base+"chat/clear", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		chatID, err := r.svc.NewChat(r.ctx, r.org, r.project)
		return map[string]string{"chatId": chatID}, err
	})))
	mux.Handle(base+"chat/list", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		chats, err := r.svc.Chats(r.ctx, r.org, r.project)
		return map[string]any{"chats": chats}, err
	})))
	// What GrowMy knows about the business: free reads and writes of rows.
	mux.Handle(base+"memory", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		return r.svc.Memory(r.ctx, r.org, r.project)
	})))
	mux.Handle(base+"memory/add", protect(handle(d, func(r request) (any, error) {
		var in FactInput
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		user, ok := auth.UserFromContext(r.ctx)
		if !ok {
			return nil, errors.New("growmy memory request without user")
		}
		return r.svc.AddFact(r.ctx, r.org, r.project, user.ID, in)
	})))
	mux.Handle(base+"memory/update", protect(handle(d, func(r request) (any, error) {
		var in FactInput
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		return r.svc.UpdateFact(r.ctx, r.org, r.project, in)
	})))
	mux.Handle(base+"memory/delete", protect(handle(d, func(r request) (any, error) {
		var in FactInput
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		return r.svc.DeleteFact(r.ctx, r.org, r.project, in.ID)
	})))
	// GrowMy's report: reading is free; write pays for one model call, once
	// per website per week.
	mux.Handle(base+"report", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		return r.svc.Reports(r.ctx, r.org, r.project)
	})))
	mux.Handle(base+"report/write", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		_ = http.NewResponseController(r.w).SetWriteDeadline(time.Now().Add(chatTimeout + 15*time.Second))
		ctx, cancel := context.WithTimeout(r.ctx, chatTimeout)
		defer cancel()
		return r.svc.WriteReport(ctx, r.org, r.project)
	})))
	// GrowMy's work: proposals the owner approves. A site audit costs no
	// credits.
	mux.Handle(base+"tasks", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		tasks, err := r.svc.Tasks(r.ctx, r.org, r.project)
		return map[string]any{"tasks": tasks}, err
	})))
	mux.Handle(base+"tasks/approve", protect(handle(d, func(r request) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		user, ok := auth.UserFromContext(r.ctx)
		if !ok {
			return nil, errors.New("growmy task request without user")
		}
		tasks, err := r.svc.ApproveTask(r.ctx, r.org, r.project, user.ID, in.ID)
		return map[string]any{"tasks": tasks}, err
	})))
	mux.Handle(base+"tasks/dismiss", protect(handle(d, func(r request) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		tasks, err := r.svc.DismissTask(r.ctx, r.org, r.project, in.ID)
		return map[string]any{"tasks": tasks}, err
	})))
}

type request struct {
	svc     *Service
	r       *http.Request
	w       http.ResponseWriter
	ctx     context.Context
	org     string
	project string
}

func handle(d Deps, fn func(request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Service == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "analyst_unavailable", "GrowMy is not set up on this server.")
			return
		}
		org, ok := auth.ProjectOrganizationFromContext(r.Context())
		if !ok {
			d.Logger.ErrorContext(r.Context(), "analyst request without project organization")
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
			return
		}
		result, err := fn(request{svc: d.Service, r: r, w: w, ctx: r.Context(), org: org, project: r.PathValue("projectId")})
		writeResult(d.Logger, w, r, result, err)
	}
}

func writeResult(logger *slog.Logger, w http.ResponseWriter, r *http.Request, result any, err error) {
	invalid, isInvalid := errors.AsType[ValidationError](err)
	switch {
	case err == nil:
		httpx.WriteJSON(w, http.StatusOK, result)
	case isInvalid:
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", invalid.Error())
	case errors.Is(err, ErrPlanRequired):
		httpx.WriteError(w, http.StatusPaymentRequired, "plan_required", "Get the GrowMy add-on to use GrowMy.")
	case spend.WriteHTTPError(w, err):
	case errors.Is(err, ErrChatUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "chat_unavailable", "GrowMy's chat is not set up on this server yet.")
	case errors.Is(err, ErrReportRunning):
		httpx.WriteError(w, http.StatusConflict, "report_running", "GrowMy is still writing this week's report.")
	case errors.Is(err, ErrTurnRunning):
		httpx.WriteError(w, http.StatusConflict, "turn_running", "GrowMy is still answering this question.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "analyst_unavailable", "GrowMy's weekly email is not set up on this server yet.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
	case errors.Is(err, context.DeadlineExceeded):
		httpx.WriteError(w, http.StatusGatewayTimeout, "analyst_timeout", "Reading your data took too long. Please try again in a few minutes.")
	case r.Context().Err() != nil:
		logger.InfoContext(r.Context(), "analyst request canceled", "err", err)
	default:
		logger.ErrorContext(r.Context(), "analyst request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
}

func (q request) decode(dst any) error {
	if err := httpx.DecodeJSONLimit(q.r.Body, maxBody, dst); err != nil {
		return ValidationError("The request is not valid.")
	}
	return nil
}
