package ads

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

// Handler serves project-scoped Ads API requests.
type Handler struct {
	Service    *Service
	OAuth      *google.OAuthService
	Logger     *slog.Logger
	Origin     string
	MainOrigin string
	// Currency is what the visitor's prices are in (INR or USD).
	Currency func(*http.Request) string
}

type adsRequest struct {
	Context context.Context
	Scope   Scope
	Request *http.Request
}

func (q adsRequest) decode(value any) error {
	if err := httpx.DecodeJSONLimit(q.Request.Body, 32<<10, value); err != nil {
		return InputError("Check the submitted data.")
	}
	return nil
}

// Mount registers project Ads routes and their browser preflights.
func (h Handler) Mount(mux *http.ServeMux, withSession, withProject func(http.Handler) http.Handler) {
	add := func(method, path string, manage bool, run func(adsRequest) (any, error)) {
		pattern := "/api/v1/projects/{projectId}/ads" + path
		mux.Handle(method+" "+pattern, h.crossOrigin(withSession(withProject(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := auth.UserFromContext(r.Context())
			org, authorized := auth.ProjectOrganizationFromContext(r.Context())
			if !ok || !authorized || org != user.OrganizationID {
				httpx.WriteError(w, http.StatusForbidden, "workspace_required", "Open the project's workspace first.")
				return
			}
			if manage && !isManager(user.Role) {
				httpx.WriteError(w, http.StatusForbidden, "ads_permission", "An owner or admin can manage Google Ads.")
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
			defer cancel()
			data, err := run(adsRequest{ctx, Scope{org, r.PathValue("projectId"), user.ID}, r})
			if err != nil {
				h.fail(w, r, err)
				return
			}
			httpx.WriteJSON(w, http.StatusOK, data)
		})))))
		mux.Handle("OPTIONS "+pattern, h.crossOrigin(http.NotFoundHandler()))
	}
	add("GET", "", false, func(q adsRequest) (any, error) {
		out := view{Configured: h.Service != nil && h.OAuth != nil, Campaigns: []Campaign{}, Grants: []string{}}
		if !out.Configured {
			return out, nil
		}
		user, _ := auth.UserFromContext(q.Context)
		if err := h.Service.Repo.DB.QueryRow(q.Context, `SELECT name FROM projects WHERE id=$1 AND organization_id=$2`, q.Scope.Project, q.Scope.Organization).Scan(&out.Project); err != nil {
			return nil, err
		}
		connection, err := h.Service.Repo.Connection(q.Context, q.Scope, ProviderGoogle)
		if err == nil {
			out.Account = &connection
		}
		if err != nil && !errors.Is(err, ErrMissing) {
			return nil, err
		}
		out.CanConnect = isManager(user.Role)
		out.CanManage = out.CanConnect && (out.Account == nil || out.Account.Owner == q.Scope.User)
		cursor := q.Request.URL.Query().Get("after")
		if cursor != "" && (len(cursor) > 64 || !localCampaignID.MatchString(cursor)) {
			return nil, InputError("Invalid campaign page.")
		}
		out.Campaigns, out.Next, err = h.Service.Repo.Campaigns(q.Context, q.Scope, cursor)
		if err != nil {
			return nil, err
		}
		if out.CanConnect {
			if out.Grants, err = h.Service.Repo.Grants(q.Context, q.Scope.User); err != nil {
				return nil, err
			}
		}
		out.Addon, err = h.addon(q, out.Account)
		return out, err
	})
	write := func(path string, run func(adsRequest) (any, error)) {
		add("POST", path, true, func(q adsRequest) (any, error) {
			if h.Service == nil || h.OAuth == nil {
				return nil, errUnavailable
			}
			return run(q)
		})
	}
	write("/oauth", func(q adsRequest) (any, error) {
		if _, err := h.Service.requireAddon(q.Context, q.Scope.Organization); err != nil {
			return nil, err
		}
		path := "/ads/" + url.PathEscape(q.Scope.Project)
		link, err := h.OAuth.Start(q.Context, q.Scope.User, "ads", path)
		return map[string]string{"url": link}, err
	})
	write("/accounts", func(q adsRequest) (any, error) {
		var in struct {
			Provider string `json:"provider"`
			Grant    string `json:"grant"`
		}
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		accounts, err := h.Service.Accounts(q.Context, q.Scope, platform(in.Provider), in.Grant)
		return map[string][]Account{"accounts": accounts}, err
	})
	write("/connect", func(q adsRequest) (any, error) {
		var in struct {
			Provider string `json:"provider"`
			Grant    string `json:"grant"`
			Customer string `json:"customer"`
			Manager  string `json:"manager,omitempty"`
		}
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		if !customerID.MatchString(in.Customer) || (in.Manager != "" && !customerID.MatchString(in.Manager)) {
			return nil, InputError("Enter the 10-digit Google Ads customer ID.")
		}
		return h.Service.Connect(q.Context, q.Scope, platform(in.Provider), in.Grant, in.Customer, in.Manager)
	})
	write("/goals", func(q adsRequest) (any, error) {
		goals, err := h.Service.Goals(q.Context, q.Scope, ProviderGoogle)
		return map[string][]ConversionAction{"goals": goals}, err
	})
	write("/targeting", func(q adsRequest) (any, error) {
		var input struct {
			Location string `json:"location"`
		}
		if err := q.decode(&input); err != nil {
			return nil, err
		}
		input.Location = strings.TrimSpace(input.Location)
		if len(input.Location) < 2 || len(input.Location) > 100 {
			return nil, InputError("Enter a city, region or country.")
		}
		locations, languages, err := h.Service.Targets(q.Context, q.Scope, ProviderGoogle, input.Location, localeFrom(q.Request.Header.Get("Accept-Language")))
		return map[string][]Target{"locations": locations, "languages": languages}, err
	})
	write("/campaigns", func(q adsRequest) (any, error) {
		var draft Draft
		if err := q.decode(&draft); err != nil {
			return nil, err
		}
		return h.Service.draft(q.Context, q.Scope, ProviderGoogle, "", draft)
	})
	write("/campaigns/{campaignId}/draft", func(q adsRequest) (any, error) {
		var draft Draft
		if err := q.decode(&draft); err != nil {
			return nil, err
		}
		return h.Service.draft(q.Context, q.Scope, ProviderGoogle, q.Request.PathValue("campaignId"), draft)
	})
	write("/campaigns/{campaignId}/submit", func(q adsRequest) (any, error) {
		return okResult(), h.Service.Submit(q.Context, q.Scope, q.Request.PathValue("campaignId"))
	})
	write("/campaigns/{campaignId}/launch", func(q adsRequest) (any, error) {
		var approval Approval
		if err := q.decode(&approval); err != nil {
			return nil, err
		}
		return okResult(), h.Service.SetEnabled(q.Context, q.Scope, q.Request.PathValue("campaignId"), true, approval)
	})
	write("/campaigns/{campaignId}/reconcile", func(q adsRequest) (any, error) {
		return okResult(), h.Service.Reconcile(q.Context, q.Scope, q.Request.PathValue("campaignId"))
	})
	write("/campaigns/{campaignId}/pause", func(q adsRequest) (any, error) {
		return okResult(), h.Service.SetEnabled(q.Context, q.Scope, q.Request.PathValue("campaignId"), false, Approval{})
	})
	write("/campaigns/{campaignId}/sales", func(q adsRequest) (any, error) {
		var sale Sale
		if err := q.decode(&sale); err != nil {
			return nil, err
		}
		return okResult(), h.Service.Repo.SaveSale(q.Context, q.Scope, q.Request.PathValue("campaignId"), sale)
	})
	write("/campaigns/{campaignId}/sync", func(q adsRequest) (any, error) {
		return h.Service.SyncSummary(q.Context, q.Scope, q.Request.PathValue("campaignId"))
	})
	write("/keywords/insights", func(q adsRequest) (any, error) {
		var in struct {
			Keywords []string `json:"keywords"`
		}
		if err := q.decode(&in); err != nil {
			return nil, err
		}
		return h.Service.KeywordInsights(q.Context, q.Scope, in.Keywords)
	})
	write("/audience/suggestions", func(q adsRequest) (any, error) {
		return h.Service.AudienceSuggestions(q.Context, q.Scope)
	})
	add("GET", "/landing-check", false, func(q adsRequest) (any, error) {
		if h.Service == nil {
			return nil, errUnavailable
		}
		return h.Service.Repo.LandingCheck(q.Context, q.Scope, q.Request.URL.Query().Get("url"))
	})
	add("GET", "/campaigns/{campaignId}/summary", false, func(q adsRequest) (any, error) {
		if h.Service == nil {
			return nil, errUnavailable
		}
		return h.Service.Repo.Summary(q.Context, q.Scope, q.Request.PathValue("campaignId"))
	})
}

type view struct {
	Configured bool        `json:"configured"`
	Account    *Connection `json:"account"`
	Next       string      `json:"next,omitempty"`
	Campaigns  []Campaign  `json:"campaigns"`
	Grants     []string    `json:"grants"`
	CanConnect bool        `json:"canConnect"`
	CanManage  bool        `json:"canManage"`
	Addon      *addonView  `json:"addon,omitempty"`
	Project    string      `json:"projectName"`
}

// platform is the ad platform a request names; Google when it names none.
func platform(name string) string {
	if name == "" {
		return ProviderGoogle
	}
	return name
}

// addonView is the Uplumo Ads add-on as the dashboard shows it. Reading it
// calls no ad platform.
type addonView struct {
	Active      bool         `json:"active"`
	Unlimited   bool         `json:"unlimited"`
	PackID      string       `json:"packId,omitempty"`
	Name        string       `json:"name,omitempty"`
	PeriodStart *time.Time   `json:"periodStart"`
	ActiveUntil *time.Time   `json:"activeUntil"`
	Tiers       []plans.Pack `json:"tiers"`
	CanBuy      bool         `json:"canBuy"`
	Currency    string       `json:"currency"`
	// Spend is the ad budget counted this period in the connected account's
	// currency; nil without an account or when it cannot be converted.
	Spend          *SpendUse `json:"spend"`
	AccountsUsed   int       `json:"accountsUsed"`
	AccountsLimit  int       `json:"accountsLimit"`
	OpsLeftToday   int       `json:"opsLeftToday"`
	OpsLimitPerDay int       `json:"opsLimitPerDay"`
}

func (h Handler) addon(q adsRequest, account *Connection) (*addonView, error) {
	s := h.Service
	access, err := s.Access(q.Context, q.Scope.Organization)
	if err != nil {
		return nil, err
	}
	canBuy, err := s.Billing.AdsCanBuy(q.Context, q.Scope.Organization)
	if err != nil {
		return nil, err
	}
	out := &addonView{Active: access.Active, Unlimited: access.Unlimited, Tiers: plans.AdsPacks(), CanBuy: canBuy, Currency: plans.INR}
	if h.Currency != nil {
		out.Currency = h.Currency(q.Request)
	}
	if access.Pack.ID != "" {
		start, until := access.PeriodStart, access.ActiveUntil
		out.PackID, out.Name, out.PeriodStart, out.ActiveUntil = access.Pack.ID, access.Pack.Name, &start, &until
		out.AccountsLimit = access.Pack.AdAccounts
	}
	if err := s.Repo.DB.QueryRow(q.Context, `SELECT count(DISTINCT (provider, customer_id)) FROM go_ads_connections WHERE organization_id=$1`, q.Scope.Organization).Scan(&out.AccountsUsed); err != nil {
		return nil, err
	}
	if account != nil {
		if out.Spend, err = s.spendUse(q.Context, q.Scope.Organization, access, account.Currency); err != nil {
			return nil, err
		}
	}
	out.OpsLeftToday, out.OpsLimitPerDay, err = s.Quota.Left(q.Context, q.Scope.Organization, ProviderGoogle)
	return out, err
}

func okResult() map[string]bool { return map[string]bool{"ok": true} }

func isManager(role string) bool {
	return slices.ContainsFunc(strings.Split(role, ","), func(r string) bool { return strings.TrimSpace(r) == "owner" || strings.TrimSpace(r) == "admin" })
}

var errUnavailable = errors.New("ads setup is unavailable")

func (h Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid InputError
	var provider *ProviderError
	var quota QuotaError
	var limit LimitError
	switch {
	case errors.As(err, &invalid):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_ads_input", invalid.Error())
	case errors.Is(err, ErrMissing):
		httpx.WriteError(w, http.StatusNotFound, "ads_record_missing", "This Ads record was not found.")
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "ads_permission", ErrForbidden.Error())
	case errors.Is(err, ErrBusy):
		httpx.WriteError(w, http.StatusConflict, "ads_operation_pending", "Check the campaign in Google Ads before trying again.")
	case errors.Is(err, google.ErrGrantUnavailable):
		httpx.WriteError(w, http.StatusConflict, "ads_grant_unavailable", "Connect your Google Ads access again.")
	case errors.Is(err, ErrAddonRequired):
		httpx.WriteError(w, http.StatusPaymentRequired, "ads_addon_required", "Uplumo Ads is an add-on. Buy a tier to connect, create and launch campaigns.")
	case errors.As(err, &quota):
		httpx.WriteError(w, http.StatusTooManyRequests, "ads_quota", quota.Error())
	case errors.As(err, &limit):
		httpx.WriteError(w, http.StatusConflict, "ads_limit", limit.Error())
	case errors.Is(err, ErrRatesUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "ads_rates", "Uplumo cannot check your spend limit right now. Try again later.")
	case errors.Is(err, errUnavailable):
		httpx.WriteError(w, http.StatusServiceUnavailable, "ads_unavailable", "Google Ads setup is unavailable.")
	case errors.As(err, &provider) && provider.NotApproved:
		h.Logger.WarnContext(r.Context(), "Google Ads access not approved for live accounts", "request_id", provider.RequestID)
		httpx.WriteError(w, http.StatusForbidden, "ads_pending_access", "Uplumo's Google Ads access is pending for live accounts. Try a Google Ads test account for now.")
	case errors.As(err, &provider):
		h.Logger.WarnContext(r.Context(), "Google Ads request failed", "status", provider.Status, "request_id", provider.RequestID)
		httpx.WriteError(w, http.StatusBadGateway, "ads_provider", "Google Ads did not accept the request. Check account access, campaign details and billing in Google Ads.")
	default:
		h.Logger.ErrorContext(r.Context(), "ads request failed", "error", err)
		httpx.WriteError(w, http.StatusInternalServerError, "ads_error", "We could not finish the Ads request. Check the campaign status before continuing.")
	}
}

func (h Handler) crossOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin == h.Origin && h.Origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", h.Origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
		}
		if (origin != "" && origin != h.MainOrigin && origin != h.Origin) || (r.Method == http.MethodPost && origin == "") {
			httpx.WriteError(w, http.StatusForbidden, "invalid_origin", "Open Uplumo to continue.")
			return
		}
		next.ServeHTTP(w, r)
	})
}
