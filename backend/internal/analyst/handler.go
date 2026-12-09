package analyst

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const maxBody = 4 << 10

// previewTimeout covers the free reads of every source.
const previewTimeout = 90 * time.Second

// Deps are the route middleware and the service.
type Deps struct {
	Logger            *slog.Logger
	Service           *Service // nil answers 503
	WithSession       func(http.Handler) http.Handler
	WithProjectAccess func(http.Handler) http.Handler
}

// Mount registers Rifza's routes under a project. Every route is a POST with
// a JSON body. None of them can start paid provider work: overview and save
// read and write rows, and preview makes only free reads.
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
			httpx.WriteError(w, http.StatusServiceUnavailable, "analyst_unavailable", "Rifza is not set up on this server.")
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
		httpx.WriteError(w, http.StatusPaymentRequired, "plan_required", "Upgrade to a paid plan to get Rifza's weekly brief.")
	case errors.Is(err, ErrUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "analyst_unavailable", "Rifza's weekly email is not set up on this server yet.")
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
