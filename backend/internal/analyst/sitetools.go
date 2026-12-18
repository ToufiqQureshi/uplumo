package analyst

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// SiteTools are more of the website GrowMy can read for free, and the one change it may
// propose. main wires each to its feature; a nil one tells the model the
// source is not set up.
type SiteTools struct {
	// LocalVisibility reads the saved Local Visibility checks.
	LocalVisibility func(ctx context.Context, projectID string) (any, error)
	// SavedBacklinks reads the newest saved backlink overview; it never buys.
	SavedBacklinks func(ctx context.Context, org, domain string) (any, bool, error)
	// ReadPage fetches one page of the website (title, description,
	// headings, the start of its text) through the SSRF-guarded client.
	ReadPage func(ctx context.Context, pageURL, domain string) (any, error)
	// FixPages lists the pages of the website's connected platform (Fix-it)
	// with their titles, descriptions and issues.
	FixPages func(ctx context.Context, org, projectID string) (any, error)
	// ApplyFix changes one page's title or description through Fix-it,
	// keeping the old value for undo. Publishing stays the owner's click.
	ApplyFix func(ctx context.Context, org, projectID, userID, pageID, title, description string) (any, error)
}

// siteToolDefs describes the extra tools to the model.
func siteToolDefs() []toolDef {
	none := `{"type":"object","properties":{}}`
	return []toolDef{
		{"ai_visibility", "Free. The latest saved AI visibility check: how often ChatGPT and other AI answers name and cite the brand, the check before, and the sites AI cites instead.", none},
		{"local_visibility", "Free. The saved Local Visibility (Google Maps) checks for the business: its listing, ranks and competitors nearby.", none},
		{"backlinks", "Free. The newest saved backlink overview of the website (rank, backlinks, referring domains, new and lost), when one was refreshed in Uplumo.", none},
		{"read_page", "Free. Read one page of this website: its title, meta description, H1, headings, word count and the start of its text. Only this website's pages.",
			`{"type":"object","properties":{"url":{"type":"string","description":"A full URL or a path on this website, e.g. /pricing"}},"required":["url"]}`},
		{"site_pages", "Free. The pages of the website's connected platform in Fix-it (Webflow, Wix or Shopify), with page_id, path, title, description and their issues.", none},
		{"change_title", "Needs the owner's approval. Change one page's Google title and/or meta description on the website through Fix-it (the old value is kept for undo; the owner publishes in Fix-it). Take page_id from site_pages. Titles about 50-60 characters, descriptions about 140-155.",
			`{"type":"object","properties":{"page_id":{"type":"string"},"path":{"type":"string","description":"The page's path, for the owner to see."},"title":{"type":"string"},"description":{"type":"string"}},"required":["page_id"]}`},
	}
}

// toolDef is a tool's name, description and JSON schema.
type toolDef struct{ name, description, schema string }

// runSiteTool runs one of the extra tools; handled is false for other names.
func (s *Service) runSiteTool(ctx context.Context, org, userID string, p project, name, rawArgs string) (data any, handled bool, err error) {
	var args struct {
		URL         string `json:"url"`
		PageID      string `json:"page_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	_ = json.Unmarshal([]byte(rawArgs), &args)
	switch name {
	case "ai_visibility":
		data, err = s.Reader.AIVisibility(ctx, org, p.ID)
		return data, true, err
	case "local_visibility":
		if s.Site.LocalVisibility == nil {
			return nil, true, nil
		}
		data, err = s.Site.LocalVisibility(ctx, p.ID)
		return data, true, err
	case "backlinks":
		if s.Site.SavedBacklinks == nil || cleanDomain(p.Domain) == "" {
			return nil, true, nil
		}
		saved, ok, err := s.Site.SavedBacklinks(ctx, org, cleanDomain(p.Domain))
		if !ok {
			return nil, true, err
		}
		return saved, true, err
	case "read_page":
		domain := cleanDomain(p.Domain)
		if s.Site.ReadPage == nil || domain == "" {
			return nil, true, nil
		}
		return readPage(ctx, s.Site.ReadPage, args.URL, domain)
	case "site_pages":
		if s.Site.FixPages == nil {
			return nil, true, nil
		}
		data, err = s.Site.FixPages(ctx, org, p.ID)
		return data, true, err
	case "change_title":
		if s.Site.ApplyFix == nil {
			return nil, true, ValidationError("Fix-it is not set up on this server.")
		}
		if strings.TrimSpace(args.Title) == "" && strings.TrimSpace(args.Description) == "" {
			return nil, true, ValidationError("Write a new title or description.")
		}
		data, err = s.Site.ApplyFix(ctx, org, p.ID, userID, args.PageID, args.Title, args.Description)
		return data, true, err
	}
	return nil, false, nil
}

// readPage turns a path into a URL on the website and reads it.
func readPage(ctx context.Context, read func(context.Context, string, string) (any, error), raw, domain string) (any, bool, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || utf8.RuneCountInString(raw) > 2000 {
		return nil, true, ValidationError("Give one page of this website.")
	}
	if strings.HasPrefix(raw, "/") {
		raw = "https://" + domain + raw
	}
	data, err := read(ctx, raw, domain)
	if err != nil {
		return nil, true, fmt.Errorf("read page: %w", err)
	}
	return data, true, nil
}
