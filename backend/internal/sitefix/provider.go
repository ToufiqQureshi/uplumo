package sitefix

import "context"

// Provider is one website platform's API. Every call is a request to the
// customer's own platform account: none of them is billed to Uplumo or
// charges the customer credits.
type Provider interface {
	// Sites lists the websites a token can reach (used to connect).
	Sites(ctx context.Context, secret string) ([]Site, error)
	// Pages lists the website's pages with their live title and description.
	Pages(ctx context.Context, c Credentials) ([]Page, error)
	// Page reads one page as it is now.
	Page(ctx context.Context, c Credentials, pageID string) (Page, error)
	// Update writes the fields set in seo and leaves the others as they are.
	Update(ctx context.Context, c Credentials, page Page, seo SEO) error
	// Publish makes saved changes live, or returns ErrNoPublish when the
	// platform does that by itself.
	Publish(ctx context.Context, c Credentials) error
}
