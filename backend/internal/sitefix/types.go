// Package sitefix lets a customer fix a page's Google title and description
// on their own website from Uplumo, without a plugin: Uplumo calls the
// website platform's own API with a token the customer gave it. Every change
// keeps the value it replaced, so it can be undone.
package sitefix

import (
	"context"
	"errors"
	"time"
)

// Platforms a website can be connected on.
const (
	PlatformWebflow = "webflow"
	PlatformWix     = "wix"
	PlatformShopify = "shopify"
)

// Platforms returns the platforms fix-it supports, in the order screens
// show them.
func Platforms() []string { return []string{PlatformWebflow, PlatformWix, PlatformShopify} }

// PlatformName is the platform's name as customers write it.
func PlatformName(platform string) string {
	switch platform {
	case PlatformWebflow:
		return "Webflow"
	case PlatformWix:
		return "Wix"
	case PlatformShopify:
		return "Shopify"
	}
	return platform
}

// OpenToCustomers reports whether any customer may connect the platform:
// Webflow needs no app review; an app platform once its app is approved and
// listed in live (SITE_FIX_LIVE_PLATFORMS).
func OpenToCustomers(platform string, live map[string]bool) bool {
	return platform == PlatformWebflow || live[platform]
}

// Fields a fix can change.
const (
	FieldTitle       = "title"
	FieldDescription = "description"
)

// Fix statuses.
const (
	StatusApplied = "applied"
	StatusUndone  = "undone"
)

// Errors the handler turns into answers a customer can act on.
var (
	ErrNotConnected    = errors.New("no website platform is connected to this project")
	ErrNotFound        = errors.New("not found")
	ErrPlanRequired    = errors.New("plan does not include fixing pages")
	ErrUnavailable     = errors.New("site fixing is not set up on this server")
	ErrBadToken        = errors.New("the platform refused the access token")
	ErrMissingScope    = errors.New("the access token is missing a permission")
	ErrRateLimited     = errors.New("the platform asked us to slow down")
	ErrPlatformDown    = errors.New("the platform did not answer")
	ErrPageGone        = errors.New("the page no longer exists on the website")
	ErrChangedSince    = errors.New("the page was changed on the website after this fix")
	ErrNoPublish       = errors.New("this platform publishes changes by itself")
	ErrNotEditable     = errors.New("this page's title and description come from a template")
	ErrPlatformMissing = errors.New("this platform is not set up on this server")
	ErrComingSoon      = errors.New("this platform's app is not open to customers yet")
)

// ValidationError is input the customer must correct.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

// Credentials are what a provider needs to reach one website. Secret is the
// stored token in plain text; it never leaves the server.
type Credentials struct {
	SiteID string
	Secret string
	// Save stores a new secret when the platform rotates its token; nil
	// when nothing can be stored (tests, connect).
	Save func(ctx context.Context, secret string) error
}

// Site is one website a token can reach.
type Site struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Page is one page on the website with its live Google title and
// description. Title is the title Google is shown: the SEO title when set,
// else what the platform falls back to.
type Page struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// SEOTitle is the stored SEO title; empty means the platform falls back
	// to Name.
	SEOTitle string `json:"seoTitle"`
	// Editable is false for pages whose title comes from a template.
	Editable bool `json:"editable"`
}

// SEO is what a fix writes. A nil field is left as it is.
type SEO struct {
	Title       *string
	Description *string
}

// Connection is a project's connected website, with the secret still
// encrypted.
type Connection struct {
	ProjectID        string
	OrganizationID   string
	Platform         string
	SiteID           string
	SiteName         string
	SiteURL          string
	SecretCiphertext string
	ConnectedBy      string
	CreatedAt        time.Time
}

// Fix is one field changed on one page.
type Fix struct {
	ID        string     `json:"id"`
	Platform  string     `json:"platform"`
	PageID    string     `json:"pageId"`
	PagePath  string     `json:"pagePath"`
	Field     string     `json:"field"`
	OldValue  string     `json:"oldValue"`
	NewValue  string     `json:"newValue"`
	Status    string     `json:"status"`
	AppliedAt time.Time  `json:"appliedAt"`
	UndoneAt  *time.Time `json:"undoneAt"`
}
