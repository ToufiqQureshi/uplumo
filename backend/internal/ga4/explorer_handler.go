package ga4

import (
	"context"
	"net/http"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

// explorerRoute decodes one strict JSON body, runs the call for the project
// in the path and writes its answer or a user-safe error.
func explorerRoute[In, Out any](d Deps, run func(*Service, context.Context, string, In) (Out, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d.Service == nil {
			httpx.WriteError(w, http.StatusServiceUnavailable, "ga4_unavailable", "Google Analytics reporting is not set up on this server.")
			return
		}
		if _, ok := auth.UserFromContext(r.Context()); !ok {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
			return
		}
		var input In
		if err := decodeRequest(w, r, &input); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "The request must be a single JSON object with valid non-null fields.")
			return
		}
		result, err := run(d.Service, r.Context(), r.PathValue("projectId"), input)
		if err != nil {
			writeError(d.Logger, w, r, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, result)
	})
}

func mountExplorer(mux *http.ServeMux, d Deps, protect func(http.Handler) http.Handler) {
	base := "POST /api/v1/projects/{projectId}/ga4/explorer/"
	mux.Handle(base+"overview", protect(explorerRoute(d, (*Service).GetExplorerOverview)))
	mux.Handle(base+"report", protect(explorerRoute(d, (*Service).RunExplorerReport)))
	mux.Handle(base+"compatibility", protect(explorerRoute(d, (*Service).CheckExplorerCompatibility)))
	mux.Handle(base+"search-pages", protect(http.HandlerFunc(d.searchPages)))
	mux.Handle(base+"metadata", protect(explorerRoute(d, func(s *Service, ctx context.Context, projectID string, _ struct{}) (ExplorerMetadata, error) {
		return s.GetExplorerMetadata(ctx, projectID)
	})))
}
