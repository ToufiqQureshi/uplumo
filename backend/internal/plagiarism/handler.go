package plagiarism

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// Mount adds the price (free) and the check (paid, once per click: the
// browser's idempotency key makes a double click or a resend charge once).
func Mount(mux *http.ServeMux, svc *Service, logger *slog.Logger, withSession, withProjectAccess func(http.Handler) http.Handler) {
	base := "/api/v1/projects/{projectId}/content/plagiarism"
	mux.Handle("GET "+base+"/price", withSession(withProjectAccess(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, svc.Price())
	}))))
	mux.Handle("POST "+base, withSession(withProjectAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		org, ok := auth.ProjectOrganizationFromContext(r.Context())
		if !ok {
			httpx.WriteError(w, http.StatusNotFound, "project_not_found", "Project not found.")
			return
		}
		var in struct {
			Text           string `json:"text"`
			Credits        int64  `json:"credits"`
			IdempotencyKey string `json:"idempotencyKey"`
		}
		if err := httpx.DecodeJSONLimit(r.Body, 512<<10, &in); err != nil || strings.TrimSpace(in.IdempotencyKey) == "" || len(in.IdempotencyKey) > 128 {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Refresh the page and check again.")
			return
		}
		ctx := spend.WithCreditMeter(spend.WithStableIdempotencyKey(r.Context(), "plagiarism:"+r.PathValue("projectId")+":"+in.IdempotencyKey))
		if user, ok := auth.UserFromContext(ctx); ok {
			ctx = spend.WithUserID(ctx, user.ID)
		}
		result, err := svc.Check(ctx, org, r.PathValue("projectId"), Input{Text: in.Text, Credits: in.Credits})
		var validation ValidationError
		switch {
		case err == nil:
			httpx.WriteJSON(w, http.StatusOK, result)
		case errors.Is(err, ErrPriceChanged):
			httpx.WriteError(w, http.StatusConflict, "price_changed", ErrPriceChanged.Error())
		case errors.As(err, &validation):
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", validation.Error())
		case spend.WriteHTTPError(w, err):
		default:
			logger.ErrorContext(ctx, "plagiarism check failed", "err", err)
			httpx.WriteError(w, http.StatusBadGateway, "check_failed", "The check could not run right now. Nothing was charged; try again in a minute.")
		}
	}))))
}
