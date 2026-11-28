package gsc

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

const (
	// maxSitemapSubmitsPerHour stops a loop or a held-down button; a person
	// does not submit more than a handful of sitemaps in an hour.
	maxSitemapSubmitsPerHour = 10
	submitCallLimit          = 30 * time.Second
)

var errWriteScopeRequired = reportError{status: http.StatusForbidden, code: "gsc_write_scope_required", message: "Reconnect Google to allow sitemap submission."}

// errWriteScopeOwnerOnly: submission runs on the grant of whoever connected
// Search Console, so another teammate's consent would not help.
var errWriteScopeOwnerOnly = reportError{status: http.StatusForbidden, code: "gsc_write_scope_owner", message: "Only the teammate who connected Search Console to this project can allow sitemap submission."}

func writeScopeError(userID string, connection Connection) error {
	if userID != connection.ConnectedByUserID {
		return errWriteScopeOwnerOnly
	}
	return errWriteScopeRequired
}

// ScopeReader reads the scope a Google grant was saved with.
type ScopeReader interface {
	GrantScope(ctx context.Context, userID, accountID string) (string, error)
}

type sitemapSubmitter interface {
	SubmitSitemap(ctx context.Context, site, sitemapURL string) error
}

// SubmitSitemap tells Google about a sitemap (the same as Search Console's Add
// a new sitemap button). It is a PUT; Uplumo has no call that removes a sitemap.
func (c *Client) SubmitSitemap(ctx context.Context, site, sitemapURL string) error {
	endpoint := c.baseURL() + "/sites/" + url.PathEscape(site) + "/sitemaps/" + url.PathEscape(sitemapURL)
	return c.API.DoJSON(ctx, google.APIRequest{UserID: c.UserID, Provider: google.ProviderGSC, AccountID: c.AccountID, Method: http.MethodPut, URL: endpoint})
}

// hasWriteScope reports whether a saved scope string lets us submit. An empty
// string means the scope is unknown, so Google decides.
func hasWriteScope(saved string) bool {
	if strings.TrimSpace(saved) == "" {
		return true
	}
	for _, scope := range strings.FieldsFunc(saved, func(r rune) bool { return r == ',' || r == ' ' }) {
		if scope == google.GSCWriteScope {
			return true
		}
	}
	return false
}

// SubmitResult confirms that Google accepted the sitemap address. Accepted is
// not indexed: Google reads the file later.
type SubmitResult struct {
	SiteURL    string `json:"siteUrl"`
	SitemapURL string `json:"sitemapUrl"`
	Submitted  bool   `json:"submitted"`
}

// SubmitSitemap sends one sitemap address to Google: 1 free Search Console
// write, at most 10 per project per hour, only on the property's own website,
// and never without the write scope.
func (s *Service) SubmitSitemap(ctx context.Context, org, project, userID, sitemapURL string) (SubmitResult, error) {
	if _, ok := parseHTTP(sitemapURL); !ok {
		return SubmitResult{}, validationError("Enter the full sitemap address, starting with https://.")
	}
	connection, client, err := s.client(ctx, org, project)
	if err != nil {
		return SubmitResult{}, err
	}
	match, ok := newPropertyMatcher(connection.SiteURL)
	if !ok || !match.Covers(sitemapURL) {
		return SubmitResult{}, validationError("The sitemap must be on the website of the connected Search Console property.")
	}
	submitter, ok := client.(sitemapSubmitter)
	if !ok || s.Cache == nil {
		return SubmitResult{}, reportError{status: http.StatusServiceUnavailable, code: "gsc_unavailable", message: "Sitemap submission is not set up on this server."}
	}
	if s.Scopes != nil {
		accountID := ""
		if connection.GSCAccountID != nil {
			accountID = *connection.GSCAccountID
		}
		saved, err := s.Scopes.GrantScope(ctx, connection.ConnectedByUserID, accountID)
		if err != nil {
			return SubmitResult{}, err
		}
		if !hasWriteScope(saved) {
			return SubmitResult{}, writeScopeError(userID, connection)
		}
	}
	used, err := s.Cache.Incr(ctx, "gsc:submit-rate:v1:"+project+":"+s.now().UTC().Format("2006-01-02T15"), 1, 2*time.Hour)
	if err != nil {
		return SubmitResult{}, err
	}
	if used > maxSitemapSubmitsPerHour {
		return SubmitResult{}, reportError{status: http.StatusTooManyRequests, code: "gsc_submit_rate_limited", message: "You have submitted sitemaps 10 times this hour. Try again in a while."}
	}
	work, cancel := context.WithTimeout(ctx, submitCallLimit)
	defer cancel()
	if err := submitter.SubmitSitemap(work, connection.SiteURL, sitemapURL); err != nil {
		if errors.Is(mapSubmitError(err), errWriteScopeRequired) {
			return SubmitResult{}, writeScopeError(userID, connection)
		}
		return SubmitResult{}, mapSubmitError(err)
	}
	// The sitemap list changed, so the cached indexing answer is stale.
	_ = s.Cache.Del(context.WithoutCancel(ctx), indexingCacheKey(project, connection.SiteURL))
	return SubmitResult{SiteURL: connection.SiteURL, SitemapURL: sitemapURL, Submitted: true}, nil
}

func mapSubmitError(err error) error {
	var apiError google.APIError
	if errors.As(err, &apiError) {
		switch {
		case apiError.Reason == google.ReasonScopeInsufficient:
			return errWriteScopeRequired
		case apiError.Status == http.StatusForbidden:
			return reportError{status: http.StatusForbidden, code: "gsc_submit_forbidden", message: "Your Google account may not submit sitemaps for this property in Search Console."}
		case apiError.Status == http.StatusBadRequest || apiError.Status == http.StatusNotFound:
			return reportError{status: http.StatusBadRequest, code: "gsc_sitemap_rejected", message: "Google could not accept that sitemap address."}
		}
	}
	return mapProviderError(err)
}
