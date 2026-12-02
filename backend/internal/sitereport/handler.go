package sitereport

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

// A layout holds up to 60 widgets with notes of 4,000 characters each.
const maxRequestBody = 512 << 10

// LayoutRepository keeps the workspace's saved report designs.
type LayoutRepository interface {
	List(ctx context.Context, organizationID string) ([]SavedLayout, error)
	Save(ctx context.Context, organizationID, userID string, in SavedLayout) (SavedLayout, error)
	Delete(ctx context.Context, organizationID, id string) error
}

// Deps provides dependencies for the site report handler.
type Deps struct {
	Logger            *slog.Logger
	Service           *Service
	Layouts           LayoutRepository
	Schedules         *Scheduler
	WithSession       func(http.Handler) http.Handler
	WithProjectAccess func(http.Handler) http.Handler
}

// caller is the signed-in member and the project's workspace.
type caller struct {
	userID, name, email, organizationID, projectID string
}

// Mount registers the report builder endpoints. All are project scoped, so
// a member only reaches projects (and the workspace) they belong to.
func Mount(mux *http.ServeMux, d Deps) {
	routes := map[string]func(http.ResponseWriter, *http.Request, caller){
		"generate": d.generate, "preview": d.preview, "options": d.options, "load": d.load,
		"layouts/list": d.listLayouts, "layouts/save": d.saveLayout, "layouts/delete": d.deleteLayout,
		"schedule/get": d.getSchedule, "schedule/save": d.saveSchedule, "schedule/delete": d.deleteSchedule,
	}
	for action, handle := range routes {
		mux.Handle("POST /api/v1/projects/{projectId}/reports/"+action, d.WithSession(d.WithProjectAccess(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c, ok := d.caller(w, r); ok {
				handle(w, r, c)
			}
		}))))
	}
}

func (d Deps) caller(w http.ResponseWriter, r *http.Request) (caller, bool) {
	if d.Service == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "reports_unavailable", "Site reports are not available on this server.")
		return caller{}, false
	}
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return caller{}, false
	}
	orgID, ok := auth.ProjectOrganizationFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
		return caller{}, false
	}
	name := strings.TrimSpace(user.Name)
	if name == "" {
		name = "Workspace member"
	}
	return caller{userID: user.ID, name: name, email: user.Email, organizationID: orgID, projectID: r.PathValue("projectId")}, true
}

func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil || decoder.Decode(new(any)) != io.EOF {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "The request must be a single JSON object with valid fields.")
		return false
	}
	return true
}

func (d Deps) preview(w http.ResponseWriter, r *http.Request, c caller) {
	var in Input
	if !decode(w, r, &in) {
		return
	}
	result, err := d.Service.Preview(r.Context(), c.organizationID, c.projectID, in)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (d Deps) generate(w http.ResponseWriter, r *http.Request, c caller) {
	var in Input
	if !decode(w, r, &in) {
		return
	}
	result, err := d.Service.Generate(r.Context(), c.organizationID, c.projectID, Author{UserID: c.userID, Name: c.name}, in)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, result)
}

// load returns what a saved site report was built from, to edit it.
func (d Deps) load(w http.ResponseWriter, r *http.Request, c caller) {
	var body struct {
		ReportID string `json:"reportId"`
	}
	if !decode(w, r, &body) {
		return
	}
	if strings.TrimSpace(body.ReportID) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "reportId is required.")
		return
	}
	in, err := d.Service.Load(r.Context(), c.projectID, body.ReportID)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, struct {
		Input Input `json:"input"`
	}{in})
}

func (d Deps) options(w http.ResponseWriter, r *http.Request, c caller) {
	var in Input
	if !decode(w, r, &in) {
		return
	}
	result, err := d.Service.Options(r.Context(), c.organizationID, c.projectID, in)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, result)
}

func (d Deps) listLayouts(w http.ResponseWriter, r *http.Request, c caller) {
	if !decode(w, r, &struct{}{}) || !d.hasLayouts(w) {
		return
	}
	layouts, err := d.Layouts.List(r.Context(), c.organizationID)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"layouts": layouts})
}

func (d Deps) saveLayout(w http.ResponseWriter, r *http.Request, c caller) {
	var in SavedLayout
	if !decode(w, r, &in) || !d.hasLayouts(w) {
		return
	}
	in.UpdatedAt = ""
	saved, err := d.Layouts.Save(r.Context(), c.organizationID, c.userID, in)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, saved)
}

func (d Deps) deleteLayout(w http.ResponseWriter, r *http.Request, c caller) {
	var in struct {
		ID string `json:"id"`
	}
	if !decode(w, r, &in) || !d.hasLayouts(w) {
		return
	}
	if err := d.Layouts.Delete(r.Context(), c.organizationID, in.ID); err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"id": in.ID})
}

func (d Deps) hasLayouts(w http.ResponseWriter) bool {
	if d.Layouts == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "reports_unavailable", "Report templates are not available on this server.")
		return false
	}
	return true
}

func (d Deps) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if typed, ok := errors.AsType[*Error](err); ok {
		status := http.StatusBadRequest
		switch typed.Code {
		case "reports_unavailable":
			status = http.StatusServiceUnavailable
		case "layout_not_found":
			status = http.StatusNotFound
		case "not_editable":
			status = http.StatusConflict
		case "plan_required":
			status = http.StatusForbidden
		}
		httpx.WriteError(w, status, typed.Code, typed.Message)
		return
	}
	if typed, ok := errors.AsType[*reports.Error](err); ok {
		status := http.StatusBadRequest
		if typed.Code == "NOT_FOUND" {
			status = http.StatusNotFound
		}
		httpx.WriteError(w, status, strings.ToLower(typed.Code), typed.Message)
		return
	}
	if errors.Is(err, ErrProjectNotFound) {
		httpx.WriteError(w, http.StatusNotFound, "project_not_found", "Project not found.")
		return
	}
	if r.Context().Err() != nil {
		return
	}
	if d.Logger != nil {
		d.Logger.ErrorContext(r.Context(), "generate site report failed", "err", err)
	}
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "Could not create the report. Please try again.")
}

func (d Deps) getSchedule(w http.ResponseWriter, r *http.Request, c caller) {
	if !decode(w, r, &struct{}{}) || !d.hasSchedules(w) {
		return
	}
	state, err := d.Schedules.Get(r.Context(), c.organizationID, c.projectID)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, state)
}

func (d Deps) saveSchedule(w http.ResponseWriter, r *http.Request, c caller) {
	var in ScheduleInput
	if !decode(w, r, &in) || !d.hasSchedules(w) {
		return
	}
	state, err := d.Schedules.Save(r.Context(), c.organizationID, c.projectID, c.userID, c.email, in)
	if err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, state)
}

func (d Deps) deleteSchedule(w http.ResponseWriter, r *http.Request, c caller) {
	if !decode(w, r, &struct{}{}) || !d.hasSchedules(w) {
		return
	}
	if err := d.Schedules.Delete(r.Context(), c.organizationID, c.projectID); err != nil {
		d.writeError(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ScheduleState{})
}

func (d Deps) hasSchedules(w http.ResponseWriter) bool {
	if d.Schedules == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "reports_unavailable", "Monthly report emails are not available on this server.")
		return false
	}
	return true
}
