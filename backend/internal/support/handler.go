package support

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

// Deps wires the support routes to the service and session middleware.
type Deps struct {
	Service     *Service
	Logger      *slog.Logger
	WithSession func(http.Handler) http.Handler
	// IsStaff gates the staff list; nil hides it.
	IsStaff func(context.Context, auth.User) (bool, error)
}

// Mount registers the report submission and screenshot routes.
func Mount(mux *http.ServeMux, d Deps) {
	mux.Handle("POST /api/v1/support/reports", d.WithSession(http.HandlerFunc(d.create)))
	mux.Handle("GET /api/v1/support/reports/{ticketID}/screenshot", d.WithSession(http.HandlerFunc(d.screenshot)))
	// A signed link needs no session: email clients load it as an image.
	mux.HandleFunc("GET /api/v1/support/screenshots/{ticketID}", d.signedScreenshot)
	mux.Handle("GET /api/v1/staff/support", d.WithSession(http.HandlerFunc(d.staffList)))
	mux.Handle("POST /api/v1/staff/support/{ticketID}/replies", d.WithSession(http.HandlerFunc(d.staffReply)))
	mux.Handle("POST /api/v1/staff/support/{ticketID}/status", d.WithSession(http.HandlerFunc(d.staffStatus)))
}

// staff answers 404 to everyone but verified staff, like the rest of the
// staff console, and returns the staff user.
func (d Deps) staff(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.ID == "" || d.IsStaff == nil || d.Service == nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
		return u, false
	}
	staff, err := d.IsStaff(r.Context(), u)
	if err != nil {
		d.fail(w, r, err)
		return u, false
	}
	if !staff {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
		return u, false
	}
	return u, true
}

func (d Deps) staffReply(w http.ResponseWriter, r *http.Request) {
	u, ok := d.staff(w, r)
	if !ok {
		return
	}
	var in ReplyInput
	if err := httpx.DecodeJSONLimit(r.Body, 64<<10, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Write a reply of up to 10,000 characters.")
		return
	}
	reply, err := d.Service.AddReply(r.Context(), u, r.PathValue("ticketID"), in)
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Write a reply of up to 10,000 characters.")
	case errors.Is(err, ErrClosed):
		httpx.WriteError(w, http.StatusConflict, "closed", "This report is closed. Reopen it to reply.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, http.StatusConflict, "conflict", "This reply was already sent with different text. Start a new reply.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Report not found.")
	case err != nil:
		d.fail(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusCreated, reply)
	}
}

func (d Deps) staffStatus(w http.ResponseWriter, r *http.Request) {
	u, ok := d.staff(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if httpx.DecodeJSONLimit(r.Body, 1<<10, &in) != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Status must be open or closed.")
		return
	}
	switch err := d.Service.SetStatus(r.Context(), u, r.PathValue("ticketID"), in.Status); {
	case err == nil:
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Status must be open or closed.")
		return
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Report not found.")
		return
	default:
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": in.Status})
}

// staffList answers 404 to everyone but verified staff, like the rest of the
// staff console.
func (d Deps) staffList(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.staff(w, r); !ok {
		return
	}
	reports, err := d.Service.Recent(r.Context(), time.Now())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"reports": reports})
}

func (d Deps) signedScreenshot(w http.ResponseWriter, r *http.Request) {
	if d.Service == nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Screenshot not found.")
		return
	}
	q := r.URL.Query()
	data, mime, err := d.Service.SignedScreenshot(r.Context(), r.PathValue("ticketID"), q.Get("exp"), q.Get("sig"), time.Now())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", `inline; filename="screenshot"`)
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = w.Write(data)
}
func (d Deps) user(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.ID == "" {
		httpx.WriteError(w, 401, "unauthenticated", "Sign in to report a problem.")
		return u, false
	}
	if u.OrganizationID == "" {
		httpx.WriteError(w, 403, "no_organization", "Open a workspace first.")
		return u, false
	}
	if d.Service == nil {
		httpx.WriteError(w, 503, "unavailable", "Support reports are temporarily unavailable. Email support@uplumo.com.")
		return u, false
	}
	return u, true
}
func (d Deps) create(w http.ResponseWriter, r *http.Request) {
	u, ok := d.user(w, r)
	if !ok {
		return
	}
	var in Input
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&in); err != nil {
		d.fail(w, r, ErrInvalid)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		d.fail(w, r, ErrInvalid)
		return
	}
	id, err := d.Service.Create(r.Context(), u, in)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"ticketId": id})
}
func (d Deps) screenshot(w http.ResponseWriter, r *http.Request) {
	u, ok := d.user(w, r)
	if !ok {
		return
	}
	data, mime, err := d.Service.Screenshot(r.Context(), u, r.PathValue("ticketID"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", `attachment; filename="screenshot"`)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(data)
}
func (d Deps) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, 400, "invalid_request", "Choose a report type, describe the problem in 10 to 5,000 characters, and attach only a PNG or JPEG up to 1 MB.")
	case errors.Is(err, ErrConflict):
		httpx.WriteError(w, 409, "conflict", "This report was already submitted with different details. Start a new report.")
	case errors.Is(err, ErrRateLimit):
		w.Header().Set("Retry-After", "3600")
		httpx.WriteError(w, 429, "rate_limited", "You can send up to five reports an hour. Try again later or email support@uplumo.com.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, 404, "not_found", "Screenshot not found.")
	default:
		if d.Logger != nil {
			d.Logger.ErrorContext(r.Context(), "support report failed", "err", err)
		}
		httpx.WriteError(w, 500, "internal", "Could not save your report. Try again with the same details or email support@uplumo.com.")
	}
}
