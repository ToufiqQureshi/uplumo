package careers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const (
	// submitLimit applications per network per submitWindow are enough for a
	// candidate who fixes a mistake, and stop a script filling the table.
	submitLimit  = 10
	submitWindow = time.Hour
	// maxRequestBytes is the CV plus room for the text fields.
	maxRequestBytes = MaxCVBytes + 64<<10
	// formMemory keeps small forms in memory; a CV spills to a temp file.
	formMemory = 1 << 20
	// honeypotField is hidden from people; only bots fill it.
	honeypotField = "website"
)

// Limiter counts requests per key in a fixed window.
type Limiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error)
}

// Deps wires the careers routes.
type Deps struct {
	Service     *Service
	Logger      *slog.Logger
	WithSession func(http.Handler) http.Handler
	// IsStaff gates the staff routes; nil hides them.
	IsStaff  func(context.Context, auth.User) (bool, error)
	Limiter  Limiter
	ClientIP func(*http.Request) string
}

// Mount registers the public apply route and the staff routes.
func Mount(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("POST /api/v1/careers/applications", d.submit)
	mux.Handle("GET /api/v1/staff/careers", d.WithSession(d.staff(d.list)))
	mux.Handle("GET /api/v1/staff/careers/{id}/cv", d.WithSession(d.staff(d.cv)))
	mux.Handle("POST /api/v1/staff/careers/{id}/status", d.WithSession(d.staff(d.status)))
	mux.Handle("DELETE /api/v1/staff/careers/{id}", d.WithSession(d.staff(d.remove)))
}

func (d Deps) submit(w http.ResponseWriter, r *http.Request) {
	ok, _, err := d.Limiter.Allow(r.Context(), "careers-apply:"+d.ClientIP(r), submitLimit, submitWindow)
	if err != nil {
		// Fail open: a Redis outage must not turn candidates away.
		d.Logger.WarnContext(r.Context(), "careers rate limit unavailable", "err", err)
	} else if !ok {
		httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many applications from your network. Try again in an hour.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBytes)
	if err := r.ParseMultipartForm(formMemory); err != nil { // #nosec G120 -- r.Body is capped by http.MaxBytesReader above
		if _, tooBig := errors.AsType[*http.MaxBytesError](err); tooBig {
			writeField(w, http.StatusRequestEntityTooLarge, FieldError{"cv", "Your CV must be 5 MB or smaller."})
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid_form", "Send the application form.")
		return
	}
	defer d.removeUpload(r.Context(), r.MultipartForm)
	if r.FormValue(honeypotField) != "" {
		// Answer like a success so a bot learns nothing.
		w.WriteHeader(http.StatusCreated)
		return
	}
	experience, err := strconv.Atoi(r.FormValue("experience"))
	if err != nil {
		writeField(w, http.StatusBadRequest, FieldError{"experience", "Enter your years of experience, from 0 to 50."})
		return
	}
	cv, err := readCV(r)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	_, err = d.Service.Submit(r.Context(), Application{
		Role: r.FormValue("role"), Name: r.FormValue("name"), Email: r.FormValue("email"),
		Phone: r.FormValue("phone"), City: r.FormValue("city"), Experience: experience,
		Links: r.FormValue("links"), Note: r.FormValue("note"),
	}, cv)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusCreated)
}

// removeUpload deletes any temp file the CV spilled to.
func (d Deps) removeUpload(ctx context.Context, form *multipart.Form) {
	if err := form.RemoveAll(); err != nil {
		d.Logger.WarnContext(ctx, "remove application upload", "err", err)
	}
}

// readCV returns the uploaded file, or nil when none was sent.
func readCV(r *http.Request) ([]byte, error) {
	file, _, err := r.FormFile("cv")
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("open uploaded cv: %w", err)
	}
	defer func(f multipart.File) { _ = f.Close() }(file)
	data, err := io.ReadAll(io.LimitReader(file, MaxCVBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read uploaded cv: %w", err)
	}
	return data, nil
}

// staff answers 404 to everyone but verified staff, like the rest of the
// staff console.
func (d Deps) staff(next func(http.ResponseWriter, *http.Request, auth.User)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, ok := auth.UserFromContext(r.Context())
		if !ok || u.ID == "" || d.IsStaff == nil {
			httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		staff, err := d.IsStaff(r.Context(), u)
		if err != nil {
			d.fail(w, r, err)
			return
		}
		if !staff {
			httpx.WriteError(w, http.StatusNotFound, "not_found", "Not found.")
			return
		}
		next(w, r, u)
	})
}

func (d Deps) list(w http.ResponseWriter, r *http.Request, _ auth.User) {
	apps, err := d.Service.Recent(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"applications": apps, "statuses": Statuses})
}

var unsafeFilename = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (d Deps) cv(w http.ResponseWriter, r *http.Request, _ auth.User) {
	data, name, err := d.Service.CV(r.Context(), r.PathValue("id"))
	if err != nil {
		d.fail(w, r, err)
		return
	}
	filename := unsafeFilename.ReplaceAllString(name, "-")
	if filename == "" || filename == "-" {
		filename = "candidate"
	}
	h := w.Header()
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", `attachment; filename="`+filename+`-cv.pdf"`)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, no-store")
	_, _ = w.Write(data)
}

func (d Deps) status(w http.ResponseWriter, r *http.Request, u auth.User) {
	var body struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_json", "Send a status.")
		return
	}
	if err := d.Service.SetStatus(r.Context(), r.PathValue("id"), body.Status, u.Email); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d Deps) remove(w http.ResponseWriter, r *http.Request, _ auth.User) {
	if err := d.Service.Delete(r.Context(), r.PathValue("id")); err != nil {
		d.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeField(w http.ResponseWriter, status int, fe FieldError) {
	httpx.WriteError(w, status, "invalid_"+fe.Field, fe.Message)
}

func (d Deps) fail(w http.ResponseWriter, r *http.Request, err error) {
	if fe, ok := errors.AsType[FieldError](err); ok {
		writeField(w, http.StatusBadRequest, fe)
		return
	}
	switch {
	case errors.Is(err, ErrDuplicate):
		httpx.WriteError(w, http.StatusConflict, "already_applied", "You have already applied for this role with this email.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Application not found.")
	default:
		d.Logger.ErrorContext(r.Context(), "careers request failed", "err", err)
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Try again.")
	}
}
