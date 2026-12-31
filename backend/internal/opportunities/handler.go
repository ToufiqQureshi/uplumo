package opportunities

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const maxBody = 4 << 10

// Four 1 KiB regex patterns can expand in JSON when escaped.
const previewMaxBody = 32 << 10

// Deps are the route middleware and the service.
type Deps struct {
	Logger            *slog.Logger
	Service           *Service // nil answers 503
	WithSession       func(http.Handler) http.Handler
	WithProjectAccess func(http.Handler) http.Handler
}

// Mount registers the opportunities routes under a project. Every route is a
// POST with a JSON body. Only run-free can start paid work, and only once per
// website ever; the rest read stored rows, or at most free Search Console
// reads.
func Mount(mux *http.ServeMux, d Deps) {
	protect := func(h http.Handler) http.Handler { return d.WithSession(d.WithProjectAccess(h)) }
	base := "POST /api/v1/projects/{projectId}/opportunities/"
	mux.Handle(base+"overview", protect(handle(d, func(r request) (any, error) {
		return r.svc.Overview(r.ctx, r.org, r.project)
	})))
	mux.Handle(base+"preview", protect(handle(d, func(r request) (any, error) {
		var in gsc.OpportunityFilters
		if err := httpx.DecodeJSONLimit(r.r.Body, previewMaxBody, &in); err != nil {
			return nil, ValidationError("The opportunity filters are not valid.")
		}
		return r.svc.Preview(r.ctx, r.org, r.project, in)
	})))
	mux.Handle(base+"schedule", protect(handle(d, func(r request) (any, error) {
		var in struct {
			Enabled bool `json:"enabled"`
			Weekday int  `json:"weekday"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		return r.svc.SetSchedule(r.ctx, r.org, r.project, in.Enabled, in.Weekday)
	})))
	mux.Handle(base+"run-free", protect(handle(d, func(r request) (any, error) {
		if err := r.decode(&struct{}{}); err != nil {
			return nil, err
		}
		userID := ""
		if user, ok := auth.UserFromContext(r.ctx); ok {
			userID = user.ID
		}
		return r.svc.StartFreeRun(r.ctx, r.org, r.project, userID)
	})))
	mux.Handle(base+"status", protect(handle(d, func(r request) (any, error) {
		var in struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		if in.ID == "" || len(in.ID) > 64 {
			return nil, ValidationError("Choose an opportunity.")
		}
		return r.svc.SetStatus(r.ctx, r.org, r.project, in.ID, in.Status)
	})))
	mux.Handle(base+"draft", protect(handle(d, func(r request) (any, error) {
		var in struct {
			ID string `json:"id"`
		}
		if err := r.decode(&in); err != nil {
			return nil, err
		}
		if in.ID == "" || len(in.ID) > 64 {
			return nil, ValidationError("Choose an opportunity.")
		}
		draftID, err := r.svc.OpenDraft(r.ctx, r.org, r.project, in.ID)
		return map[string]string{"draftId": draftID}, err
	})))
	mux.Handle(base+"proof", protect(handle(d, func(r request) (any, error) {
		proofs, err := r.svc.Proofs(r.ctx, r.org, r.project)
		return map[string]any{"proofs": proofs}, err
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
			httpx.WriteError(w, http.StatusServiceUnavailable, "opportunities_unavailable", "Weekly opportunities are not set up on this server.")
			return
		}
		org, ok := auth.ProjectOrganizationFromContext(r.Context())
		if !ok {
			d.Logger.ErrorContext(r.Context(), "opportunities request without project organization")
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
	case gsc.IsValidationError(err):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrPlanRequired):
		httpx.WriteError(w, http.StatusPaymentRequired, "plan_required", "Upgrade to Basic or above to get weekly SEO opportunities.")
	case errors.Is(err, ErrFreeRunUsed):
		httpx.WriteError(w, http.StatusConflict, "free_run_used", "This website already used its free run. Opportunities now run on the weekly schedule.")
	case errors.Is(err, ErrWeekTaken):
		httpx.WriteError(w, http.StatusConflict, "already_ran_this_week", "This website already had its run this week.")
	case errors.Is(err, ErrNotConnected), gsc.IsNotConnected(err):
		httpx.WriteError(w, http.StatusConflict, "gsc_not_connected", "Connect Google Search Console for this website first.")
	case errors.Is(err, contenteditor.ErrDraftLimit):
		httpx.WriteError(w, http.StatusConflict, "draft_limit", "This project already has the most drafts it can hold. Delete one to start another article.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "opportunities_unavailable", "Weekly opportunities are not set up on this server.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
	case r.Context().Err() != nil:
		logger.InfoContext(r.Context(), "opportunities request canceled", "err", err)
	default:
		logger.ErrorContext(r.Context(), "opportunities request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
}

func (q request) decode(dst any) error {
	if err := httpx.DecodeJSONLimit(q.r.Body, maxBody, dst); err != nil {
		return ValidationError("The request is not valid.")
	}
	return nil
}
