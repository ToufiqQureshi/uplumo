package audit

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
)

const (
	// maxActiveSharesPerAudit bounds live links so a leaked session cannot mint
	// them without end.
	maxActiveSharesPerAudit = 25
	minShareDays            = 1
	maxShareDays            = 90
	// maxTokenLength rejects absurd path values before any lookup.
	maxTokenLength = 128
	// Public report reads allowed per IP per window.
	publicReportLimit  = 60
	publicReportWindow = time.Minute
)

// RateLimiter counts requests per key in a fixed window.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (ok bool, retryAfter time.Duration, err error)
}

type shareCreateRequest struct {
	AuditID       string `json:"auditId"`
	Role          Role   `json:"role"`
	ExpiresInDays int    `json:"expiresInDays"`
}

type shareListRequest struct {
	AuditID string `json:"auditId"`
}

type shareRevokeRequest struct {
	AuditID string `json:"auditId"`
	ShareID string `json:"shareId"`
}

type shareCreateResponse struct {
	ID        string `json:"id"`
	URL       string `json:"url"`
	Role      Role   `json:"role"`
	ExpiresAt string `json:"expiresAt"`
}

type shareListItem struct {
	ID        string `json:"id"`
	Role      Role   `json:"role"`
	CreatedAt string `json:"createdAt"`
	ExpiresAt string `json:"expiresAt"`
}

// shareURL builds the public link, from the configured origin or the request host.
func shareURL(base *url.URL, r *http.Request, token string) string {
	if base == nil {
		return "https://" + r.Host + "/r/audit/" + token
	}
	link := *base
	link.Path = strings.TrimRight(link.Path, "/") + "/r/audit/" + token
	link.RawQuery, link.Fragment = "", ""
	return link.String()
}

func validRole(role Role) bool {
	return role == RoleDeveloper || role == RoleSEO || role == RoleContent
}

// shareScope checks the request went through project authorization and that
// the audit belongs to the URL's project. The project itself was already
// authorized against the user's workspace by WithProjectAccess.
func shareScope(d Deps, w http.ResponseWriter, r *http.Request, auditID string) (organizationID, projectID string, status StatusResult, ok bool) {
	if d.Service == nil || d.Shares == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "shares_unavailable", "Audit report sharing is not available.")
		return "", "", StatusResult{}, false
	}
	organizationID, found := auth.ProjectOrganizationFromContext(r.Context())
	if !found {
		d.Logger.ErrorContext(r.Context(), "shares request without project organization")
		httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
		return "", "", StatusResult{}, false
	}
	projectID = r.PathValue("projectId")
	status, err := d.Service.GetStatus(r.Context(), auditID, projectID)
	if err != nil {
		writeError(r.Context(), d.Logger, w, err)
		return "", "", StatusResult{}, false
	}
	return organizationID, projectID, status, true
}

func createShareHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req shareCreateRequest
		if err := decode(w, r, &req); err != nil {
			writeError(r.Context(), d.Logger, w, err)
			return
		}
		if req.ExpiresInDays < minShareDays || req.ExpiresInDays > maxShareDays {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "expiresInDays must be between 1 and 90.")
			return
		}
		if !validRole(req.Role) {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "role must be developer, seo or content.")
			return
		}
		organizationID, projectID, status, ok := shareScope(d, w, r, req.AuditID)
		if !ok {
			return
		}
		auditID := req.AuditID
		if status.Status != "completed" {
			httpx.WriteError(w, http.StatusConflict, "audit_not_complete", "Share the report after the audit finishes.")
			return
		}
		user, _ := auth.UserFromContext(r.Context())
		existing, err := d.Shares.ListSharesForAudit(r.Context(), projectID, auditID)
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "count shares", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		if len(existing) >= maxActiveSharesPerAudit {
			httpx.WriteError(w, http.StatusConflict, "too_many_shares", "This audit has too many active links. Revoke one first.")
			return
		}
		token, record, err := d.Shares.CreateShare(r.Context(), organizationID, projectID, auditID, req.Role, req.ExpiresInDays, user.ID)
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "create share", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, shareCreateResponse{
			ID: record.ID, URL: shareURL(d.PublicURL, r, token), Role: record.Role,
			ExpiresAt: record.ExpiresAt.UTC().Format(time.RFC3339),
		})
	}
}

func listSharesHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req shareListRequest
		if err := decode(w, r, &req); err != nil {
			writeError(r.Context(), d.Logger, w, err)
			return
		}
		_, projectID, _, ok := shareScope(d, w, r, req.AuditID)
		if !ok {
			return
		}
		shares, err := d.Shares.ListSharesForAudit(r.Context(), projectID, req.AuditID)
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "list shares", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		items := make([]shareListItem, len(shares))
		for i, share := range shares {
			items[i] = shareListItem{
				ID: share.ID, Role: share.Role,
				CreatedAt: share.CreatedAt.UTC().Format(time.RFC3339), ExpiresAt: share.ExpiresAt.UTC().Format(time.RFC3339),
			}
		}
		httpx.WriteJSON(w, http.StatusOK, map[string][]shareListItem{"shares": items})
	}
}

func deleteShareHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req shareRevokeRequest
		if err := decode(w, r, &req); err != nil {
			writeError(r.Context(), d.Logger, w, err)
			return
		}
		_, projectID, _, ok := shareScope(d, w, r, req.AuditID)
		if !ok {
			return
		}
		revoked, err := d.Shares.RevokeShare(r.Context(), projectID, req.AuditID, req.ShareID)
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "revoke share", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		if !revoked {
			httpx.WriteError(w, http.StatusNotFound, "share_not_found", "Share link not found.")
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]bool{"success": true})
	}
}

// publicReportNotFound is the one answer for an unknown, expired or revoked
// token, so a caller cannot tell which it was.
func publicReportNotFound(w http.ResponseWriter) {
	httpx.WriteError(w, http.StatusNotFound, "not_found", "This report link has expired or was revoked.")
}

// publicReportHandler serves a role report to anyone holding a live token. The
// token is in the URL, so the response must never be cached, indexed or leaked
// through a Referer header.
func publicReportHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Robots-Tag", "noindex, nofollow")
		h.Set("Referrer-Policy", "no-referrer")

		if d.Service == nil || d.Shares == nil {
			publicReportNotFound(w)
			return
		}
		if d.Limiter != nil && d.ClientIP != nil {
			allowed, retryAfter, err := d.Limiter.Allow(r.Context(), "audit-report:"+d.ClientIP(r), publicReportLimit, publicReportWindow)
			if err != nil {
				d.Logger.WarnContext(r.Context(), "public report rate limiter", "err", err)
			} else if !allowed {
				h.Set("Retry-After", strconv.Itoa(max(1, int(retryAfter.Seconds()))))
				httpx.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Too many requests. Try again shortly.")
				return
			}
		}

		token := r.PathValue("token")
		if token == "" || len(token) > maxTokenLength {
			publicReportNotFound(w)
			return
		}
		share, err := d.Shares.GetShareByToken(r.Context(), SHA256Hex(token))
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "look up share", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		if share == nil {
			publicReportNotFound(w)
			return
		}
		results, err := d.Service.GetResults(r.Context(), share.AuditID, share.ProjectID)
		if errors.Is(err, ErrAuditNotFound) {
			publicReportNotFound(w)
			return
		}
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "load audit for public report", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		// Issues the team ignored stay out of the shared report too.
		ignored, err := d.Service.ListIgnoredIssues(r.Context(), share.ProjectID)
		if err != nil {
			d.Logger.ErrorContext(r.Context(), "load ignored issues for public report", "err", err)
			httpx.WriteError(w, http.StatusInternalServerError, "internal", "Something went wrong.")
			return
		}
		results.Issues = withoutIgnored(results.Issues, ignored)
		httpx.WriteJSON(w, http.StatusOK, BuildRoleReport(results, share.Role))
	}
}
