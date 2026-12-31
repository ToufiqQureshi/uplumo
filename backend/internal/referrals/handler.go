package referrals

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

// CookieName holds the code from a referral link until the visitor is signed
// in to a workspace. It holds no secret, so the app can see that it is there.
const CookieName = "uplumo_ref"

// cookieAge is how long a referral link counts after the click.
const cookieAge = plans.ReferralLinkDays * 24 * time.Hour

// Capture remembers the code of a referral link (any page with ?ref=CODE) in
// a cookie and redirects to the same page without it, so every page can be
// shared and search engines see one address per page.
func Capture(secure bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, has := r.URL.Query()["ref"]
		if !has || (r.Method != http.MethodGet && r.Method != http.MethodHead) || strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		if code, ok := NormalizeCode(raw[0]); ok {
			//nolint:gosec // G124: not HttpOnly on purpose; it holds a public code the app must see.
			http.SetCookie(w, &http.Cookie{
				Name: CookieName, Value: code, Path: "/", MaxAge: int(cookieAge.Seconds()),
				Secure: secure, SameSite: http.SameSiteLaxMode,
			})
		}
		query := r.URL.Query()
		query.Del("ref")
		// One leading slash: browsers read "//host" as another site, so a path
		// that starts with two would send the visitor there.
		target := url.URL{Path: "/" + strings.TrimLeft(r.URL.Path, "/"), RawQuery: query.Encode()}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, target.String(), http.StatusFound)
	})
}

// Deps wires the referral routes.
type Deps struct {
	Service     *Service
	Logger      *slog.Logger
	WithSession func(http.Handler) http.Handler
	// IsStaff gates the staff routes; nil hides them.
	IsStaff func(context.Context, auth.User) (bool, error)
	// Secure marks the cleared cookie Secure, as Capture set it.
	Secure bool
}

// Mount registers the referral page, claim, withdrawal and staff routes.
func Mount(mux *http.ServeMux, d Deps) {
	if d.Service == nil {
		return
	}
	mux.Handle("GET /api/v1/referrals", d.WithSession(http.HandlerFunc(d.overview)))
	mux.Handle("POST /api/v1/referrals/claim", d.WithSession(http.HandlerFunc(d.claim)))
	mux.Handle("POST /api/v1/referrals/withdrawals", d.WithSession(http.HandlerFunc(d.withdraw)))
	mux.Handle("GET /api/v1/staff/referrals/withdrawals", d.WithSession(http.HandlerFunc(d.staffList)))
	mux.Handle("POST /api/v1/staff/referrals/withdrawals/{id}", d.WithSession(http.HandlerFunc(d.staffDecide)))
}

func (d Deps) user(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.ID == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthenticated", "Sign in to continue.")
		return u, false
	}
	if u.OrganizationID == "" {
		httpx.WriteError(w, http.StatusForbidden, "no_organization", "Open a workspace first.")
		return u, false
	}
	return u, true
}

func (d Deps) overview(w http.ResponseWriter, r *http.Request) {
	u, ok := d.user(w, r)
	if !ok {
		return
	}
	o, err := d.Service.Overview(r.Context(), u.OrganizationID)
	if err != nil {
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, o)
}

// claim links the signed-in workspace to the code in the referral cookie and
// then clears the cookie, whatever the answer, so it is tried once.
func (d Deps) claim(w http.ResponseWriter, r *http.Request) {
	u, ok := d.user(w, r)
	if !ok {
		return
	}
	result := Ignored
	if cookie, err := r.Cookie(CookieName); err == nil {
		if result, err = d.Service.Claim(r.Context(), u.OrganizationID, u.ID, cookie.Value); err != nil {
			// Kept for the next try.
			d.fail(w, r, err)
			return
		}
	}
	//nolint:gosec // G124: clears the cookie Capture set, with the same attributes.
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/", MaxAge: -1, Secure: d.Secure, SameSite: http.SameSiteLaxMode})
	httpx.WriteJSON(w, http.StatusOK, map[string]ClaimResult{"result": result})
}

func (d Deps) withdraw(w http.ResponseWriter, r *http.Request) {
	u, ok := d.user(w, r)
	if !ok {
		return
	}
	var in struct {
		Currency      string `json:"currency"`
		PayoutDetails string `json:"payoutDetails"`
	}
	if err := httpx.DecodeJSONLimit(r.Body, 4<<10, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Choose a wallet and say where to send the money.")
		return
	}
	wd, err := d.Service.RequestWithdrawal(r.Context(), u.OrganizationID, u.ID, u.Role, in.Currency, in.PayoutDetails)
	switch {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Say where to send the money in 3 to 500 characters.")
	case errors.Is(err, ErrNotOwner):
		httpx.WriteError(w, http.StatusForbidden, "owner_only", "Only the workspace owner can withdraw.")
	case errors.Is(err, ErrOpenRequest):
		httpx.WriteError(w, http.StatusConflict, "withdrawal_open", "A withdrawal from this wallet is already on its way.")
	case errors.Is(err, ErrBelowMinimum):
		httpx.WriteError(w, http.StatusConflict, "below_minimum", "This wallet has less than the minimum withdrawal.")
	case err != nil:
		d.fail(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusCreated, wd)
	}
}

// staff answers 404 to everyone but verified staff, like the staff console.
func (d Deps) staff(w http.ResponseWriter, r *http.Request) (auth.User, bool) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok || u.ID == "" || d.IsStaff == nil {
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

func (d Deps) staffList(w http.ResponseWriter, r *http.Request) {
	if _, ok := d.staff(w, r); !ok {
		return
	}
	list, err := d.Service.StaffWithdrawals(r.Context())
	if err != nil {
		d.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"withdrawals": list})
}

func (d Deps) staffDecide(w http.ResponseWriter, r *http.Request) {
	u, ok := d.staff(w, r)
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if err := httpx.DecodeJSONLimit(r.Body, 4<<10, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Status must be paid or rejected.")
		return
	}
	switch err := d.Service.Decide(r.Context(), u.ID, r.PathValue("id"), in.Status, in.Note); {
	case errors.Is(err, ErrInvalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "Status must be paid or rejected, with a note of up to 500 characters.")
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Withdrawal not found.")
	case errors.Is(err, ErrAlreadyDecided):
		httpx.WriteError(w, http.StatusConflict, "already_decided", "This withdrawal was already decided.")
	case err != nil:
		d.fail(w, r, err)
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": in.Status})
	}
}

func (d Deps) fail(w http.ResponseWriter, r *http.Request, err error) {
	if d.Logger != nil {
		d.Logger.ErrorContext(r.Context(), "referrals request", "path", r.URL.Path, "err", err)
	}
	httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong. Please try again.")
}
