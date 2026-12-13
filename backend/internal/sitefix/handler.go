package sitefix

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const (
	maxRequestBody = 8 << 10
	// callTimeout covers one platform read or write; listing pages reads up
	// to five pages of results.
	callTimeout  = 30 * time.Second
	listTimeout  = 60 * time.Second
	routesPrefix = "POST /api/v1/projects/{projectId}/site-fix/"
)

// Deps wires the fix-it routes.
type Deps struct {
	Logger *slog.Logger
	// Service is nil when fix-it is not configured; routes answer 503.
	Service           *Service
	WithSession       func(http.Handler) http.Handler
	WithProjectAccess func(http.Handler) http.Handler
	// AuthorizeProject returns the organization owning a project the user
	// can open; the install callback carries no project in its path.
	AuthorizeProject func(ctx context.Context, userID, projectID string) (string, error)
	// IsStaff lets staff connect a platform still in app review; nil means
	// nobody is staff.
	IsStaff func(context.Context, auth.User) (bool, error)
}

type request struct {
	ctx     context.Context
	r       *http.Request
	svc     *Service
	org     string
	project string
	user    string
	who     auth.User
	isStaff func(context.Context, auth.User) (bool, error)
}

func (q request) staff() (bool, error) {
	if q.isStaff == nil {
		return false, nil
	}
	return q.isStaff(q.ctx, q.who)
}

func (q request) decode(dst any) error {
	if err := httpx.DecodeJSONLimit(q.r.Body, maxRequestBody, dst); err != nil {
		return ValidationError("The request is not valid.")
	}
	return nil
}

// Mount registers the fix-it routes. Every call reaches only the customer's
// own platform account; none spends credits.
func Mount(mux *http.ServeMux, d Deps) {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	route := func(name string, timeout time.Duration, fn func(request) (any, error)) {
		mux.Handle(routesPrefix+name, d.WithSession(d.WithProjectAccess(handle(d, timeout, fn))))
	}
	route("status", callTimeout, func(q request) (any, error) {
		if err := q.decode(&struct{}{}); err != nil {
			return nil, err
		}
		staff, err := q.staff()
		if err != nil {
			return nil, err
		}
		return q.svc.Status(q.ctx, q.org, q.project, staff)
	})
	route("sites", callTimeout, func(q request) (any, error) {
		var in ConnectInput
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		sites, err := q.svc.Sites(q.ctx, q.org, q.project, in.Platform, in.Token)
		return map[string]any{"sites": sites}, err
	})
	route("connect", callTimeout, func(q request) (any, error) {
		var in ConnectInput
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		return q.svc.Connect(q.ctx, q.org, q.project, q.user, in)
	})
	route("disconnect", callTimeout, func(q request) (any, error) {
		if err := q.decode(&struct{}{}); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, q.svc.Disconnect(q.ctx, q.org, q.project)
	})
	route("pages", listTimeout, func(q request) (any, error) {
		if err := q.decode(&struct{}{}); err != nil {
			return nil, err
		}
		pages, err := q.svc.Pages(q.ctx, q.org, q.project)
		return map[string]any{"pages": pages}, err
	})
	route("apply", callTimeout, func(q request) (any, error) {
		var in ApplyInput
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		return q.svc.Apply(q.ctx, q.org, q.project, q.user, in)
	})
	route("undo", callTimeout, func(q request) (any, error) {
		var in struct {
			FixID string `json:"fixId"`
		}
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		return q.svc.Undo(q.ctx, q.org, q.project, in.FixID)
	})
	route("publish", callTimeout, func(q request) (any, error) {
		if err := q.decode(&struct{}{}); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, q.svc.Publish(q.ctx, q.org, q.project)
	})
	route("oauth/start", callTimeout, func(q request) (any, error) {
		var in struct {
			Platform string `json:"platform"`
			Shop     string `json:"shop"`
		}
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		staff, err := q.staff()
		if err != nil {
			return nil, err
		}
		u, err := q.svc.StartOAuth(q.ctx, q.org, q.project, q.user, in.Platform, in.Shop, staff)
		return map[string]string{"url": u}, err
	})
	mux.Handle("GET /api/v1/site-fix/oauth/{platform}/callback", d.WithSession(callback(d)))
	route("history", callTimeout, func(q request) (any, error) {
		if err := q.decode(&struct{}{}); err != nil {
			return nil, err
		}
		fixes, err := q.svc.History(q.ctx, q.org, q.project)
		return map[string]any{"fixes": fixes}, err
	})
}

func handle(d Deps, timeout time.Duration, fn func(request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Service == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "site_fix_unavailable", "Fixing pages is not set up on this server.")
			return
		}
		org, ok := auth.ProjectOrganizationFromContext(r.Context())
		user, userOK := auth.UserFromContext(r.Context())
		if !ok || !userOK {
			d.Logger.ErrorContext(r.Context(), "site fix request without project organization or user")
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout + 10*time.Second))
		result, err := fn(request{ctx: ctx, r: r, svc: d.Service, org: org, project: r.PathValue("projectId"), user: user.ID, who: user, isStaff: d.IsStaff})
		writeResult(d.Logger, w, r, result, err)
	}
}

// callback finishes a platform install and sends the customer back to the
// fix-it screen, with the outcome in the query string.
func callback(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		platform := r.PathValue("platform")
		user, ok := auth.UserFromContext(r.Context())
		if d.Service == nil || !ok || d.AuthorizeProject == nil {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), callTimeout)
		defer cancel()
		project, err := d.Service.FinishOAuth(ctx, user.ID, platform, r.URL.Query(), d.AuthorizeProject)
		if project == "" {
			d.Logger.InfoContext(r.Context(), "site fix install callback rejected", "platform", platform, "err", err)
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		q := url.Values{"connected": {platform}}
		if err != nil {
			q = url.Values{"error": {errorCode(err)}}
			if errors.Is(err, ErrPlatformDown) || errorCode(err) == "internal" {
				d.Logger.WarnContext(r.Context(), "site fix install failed", "platform", platform, "err", err)
			}
		}
		http.Redirect(w, r, "/p/"+url.PathEscape(project)+"/fix-it?"+q.Encode(), http.StatusSeeOther)
	}
}

// errorCode is the short code the screen turns back into a message.
func errorCode(err error) string {
	if _, ok := errors.AsType[ValidationError](err); ok {
		return "install_failed"
	}
	for _, a := range answers {
		if errors.Is(err, a.err) {
			return a.code
		}
	}
	return "internal"
}

// answers maps each error a customer can act on to its HTTP answer.
var answers = []struct {
	err     error
	status  int
	code    string
	message string
}{
	{ErrPlanRequired, http.StatusPaymentRequired, "plan_required", "Upgrade to a paid plan to fix pages from Uplumo."},
	{ErrNotConnected, http.StatusConflict, "not_connected", "Connect your website first."},
	{ErrPlatformMissing, http.StatusServiceUnavailable, "platform_unavailable", "This platform is not set up on Uplumo yet."},
	{ErrComingSoon, http.StatusConflict, "coming_soon", "Connecting this platform is coming soon."},
	{ErrNotFound, http.StatusNotFound, "not_found", "Not found."},
	{ErrBadToken, http.StatusBadRequest, "bad_token", "The platform did not accept this token. Create a new one and connect again."},
	{ErrMissingScope, http.StatusBadRequest, "missing_scope", "The token is missing a permission. Give it read and write access to pages and sites."},
	{ErrRateLimited, http.StatusTooManyRequests, "rate_limited", "The platform asked us to slow down. Try again in a minute."},
	{ErrPageGone, http.StatusNotFound, "page_gone", "This page no longer exists on your website. Reload the list."},
	{ErrChangedSince, http.StatusConflict, "changed_since", "This was changed on your website after Uplumo's fix, so Uplumo will not overwrite it."},
	{ErrNotEditable, http.StatusBadRequest, "not_editable", "This page's title and description come from a template. Change them on the platform."},
	{ErrNoPublish, http.StatusBadRequest, "no_publish", "This platform makes changes live by itself."},
	{ErrPlatformDown, http.StatusBadGateway, "platform_down", "Your website platform did not answer. Try again in a few minutes."},
}

func writeResult(logger *slog.Logger, w http.ResponseWriter, r *http.Request, result any, err error) {
	if err == nil {
		httpx.WriteJSON(w, http.StatusOK, result)
		return
	}
	if invalid, ok := errors.AsType[ValidationError](err); ok {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", invalid.Error())
		return
	}
	for _, a := range answers {
		if errors.Is(err, a.err) {
			if errors.Is(a.err, ErrPlatformDown) {
				logger.WarnContext(r.Context(), "site platform failed", "err", err)
			}
			httpx.WriteError(w, a.status, a.code, a.message)
			return
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		httpx.WriteError(w, http.StatusGatewayTimeout, "timeout", "Your website platform took too long. Try again in a few minutes.")
	case r.Context().Err() != nil:
		logger.InfoContext(r.Context(), "site fix request canceled", "err", err)
	default:
		logger.ErrorContext(r.Context(), "site fix request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
	}
}
