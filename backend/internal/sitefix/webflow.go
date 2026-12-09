package sitefix

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	webflowAPI = "https://api.webflow.com"
	// webflowPageLimit is Webflow's largest page of pages; maxPages bounds
	// how many one list reads.
	webflowPageLimit = 100
	maxPages         = 500
	// maxErrorBody is how much of a platform's error answer is read; it is
	// never stored or shown.
	maxErrorBody = 4 << 10
	maxBody      = 4 << 20
)

// Webflow talks to the Webflow Data API v2 with a site token the customer
// generated (scopes sites:read, sites:write, pages:read, pages:write).
type Webflow struct {
	HTTP *http.Client
	// BaseURL is empty in production; tests point it at a fake.
	BaseURL string
}

var _ Provider = Webflow{}

type webflowDomain struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type webflowSite struct {
	ID            string          `json:"id"`
	DisplayName   string          `json:"displayName"`
	ShortName     string          `json:"shortName"`
	CustomDomains []webflowDomain `json:"customDomains"`
}

type webflowSEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type webflowPage struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Slug          string     `json:"slug"`
	CollectionID  *string    `json:"collectionId"`
	Archived      bool       `json:"archived"`
	Draft         bool       `json:"draft"`
	PublishedPath string     `json:"publishedPath"`
	SEO           webflowSEO `json:"seo"`
}

// Sites lists the sites the token can reach.
func (w Webflow) Sites(ctx context.Context, secret string) ([]Site, error) {
	var out struct {
		Sites []webflowSite `json:"sites"`
	}
	if err := w.do(ctx, secret, http.MethodGet, "/v2/sites", nil, &out); err != nil {
		return nil, err
	}
	sites := make([]Site, 0, len(out.Sites))
	for _, s := range out.Sites {
		sites = append(sites, Site{ID: s.ID, Name: cmp.Or(s.DisplayName, s.ShortName), URL: webflowSiteURL(s)})
	}
	return sites, nil
}

// webflowSiteURL is the first custom domain, else the webflow.io address.
func webflowSiteURL(s webflowSite) string {
	for _, d := range s.CustomDomains {
		if host := strings.TrimSpace(d.URL); host != "" {
			return "https://" + strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
		}
	}
	if s.ShortName != "" {
		return "https://" + s.ShortName + ".webflow.io"
	}
	return ""
}

func (w Webflow) site(ctx context.Context, c Credentials) (webflowSite, error) {
	var s webflowSite
	err := w.do(ctx, c.Secret, http.MethodGet, "/v2/sites/"+url.PathEscape(c.SiteID), nil, &s)
	return s, err
}

// Pages lists the site's pages, archived ones left out.
func (w Webflow) Pages(ctx context.Context, c Credentials) ([]Page, error) {
	site, err := w.site(ctx, c)
	if err != nil {
		return nil, err
	}
	base := webflowSiteURL(site)
	var pages []Page
	for offset := 0; offset < maxPages; offset += webflowPageLimit {
		var out struct {
			Pages      []webflowPage `json:"pages"`
			Pagination struct {
				Total int `json:"total"`
			} `json:"pagination"`
		}
		path := fmt.Sprintf("/v2/sites/%s/pages?limit=%d&offset=%d", url.PathEscape(c.SiteID), webflowPageLimit, offset)
		if err := w.do(ctx, c.Secret, http.MethodGet, path, nil, &out); err != nil {
			return nil, err
		}
		for _, p := range out.Pages {
			if p.Archived {
				continue
			}
			pages = append(pages, webflowToPage(p, base))
		}
		if len(out.Pages) < webflowPageLimit || offset+len(out.Pages) >= out.Pagination.Total {
			break
		}
	}
	return pages, nil
}

// Page reads one page as it is now.
func (w Webflow) Page(ctx context.Context, c Credentials, pageID string) (Page, error) {
	var p webflowPage
	if err := w.do(ctx, c.Secret, http.MethodGet, "/v2/pages/"+url.PathEscape(pageID), nil, &p); err != nil {
		return Page{}, err
	}
	if p.Archived {
		return Page{}, ErrPageGone
	}
	return webflowToPage(p, ""), nil
}

func webflowToPage(p webflowPage, base string) Page {
	path := p.PublishedPath
	if path == "" {
		path = "/" + p.Slug
	}
	page := Page{
		ID: p.ID, Name: p.Title, Path: path, SEOTitle: p.SEO.Title,
		Title:       cmp.Or(strings.TrimSpace(p.SEO.Title), p.Title),
		Description: p.SEO.Description,
		// A collection template's title comes from each item's fields.
		Editable: p.CollectionID == nil || *p.CollectionID == "",
	}
	if base != "" {
		page.URL = strings.TrimRight(base, "/") + path
	}
	return page
}

// Update sends both SEO fields: what the fix sets, and the stored value of
// the other, so a field the customer did not touch is never cleared.
func (w Webflow) Update(ctx context.Context, c Credentials, page Page, seo SEO) error {
	if !page.Editable {
		return ErrNotEditable
	}
	body := webflowSEO{Title: page.SEOTitle, Description: page.Description}
	if seo.Title != nil {
		body.Title = *seo.Title
	}
	if seo.Description != nil {
		body.Description = *seo.Description
	}
	return w.do(ctx, c.Secret, http.MethodPut, "/v2/pages/"+url.PathEscape(page.ID), map[string]any{"seo": body}, nil)
}

// Publish publishes the whole site to its custom domains and webflow.io
// address. Webflow allows one publish a minute.
func (w Webflow) Publish(ctx context.Context, c Credentials) error {
	site, err := w.site(ctx, c)
	if err != nil {
		return err
	}
	domains := []string{}
	for _, d := range site.CustomDomains {
		domains = append(domains, d.ID)
	}
	return w.do(ctx, c.Secret, http.MethodPost, "/v2/sites/"+url.PathEscape(c.SiteID)+"/publish",
		map[string]any{"customDomains": domains, "publishToWebflowSubdomain": true}, nil)
}

func (w Webflow) do(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encode webflow request: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, cmp.Or(w.BaseURL, webflowAPI)+path, body)
	if err != nil {
		return fmt.Errorf("build webflow request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := w.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrPlatformDown, err)
	}
	defer func() { _ = res.Body.Close() }()
	if err := statusError(res); err != nil {
		return err
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxBody))
		return nil
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(out); err != nil {
		return fmt.Errorf("%w: unreadable answer: %w", ErrPlatformDown, err)
	}
	return nil
}

// statusError maps a platform's HTTP status to an error the customer can act
// on. The body is read only to drain it; it is never stored or shown.
func statusError(res *http.Response) error {
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return nil
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, maxErrorBody))
	switch res.StatusCode {
	case http.StatusUnauthorized:
		return ErrBadToken
	case http.StatusForbidden:
		return ErrMissingScope
	case http.StatusNotFound:
		return ErrPageGone
	case http.StatusTooManyRequests:
		return ErrRateLimited
	case http.StatusBadRequest, http.StatusConflict, http.StatusUnprocessableEntity:
		return ValidationError("The platform did not accept this change.")
	}
	return fmt.Errorf("%w: status %d", ErrPlatformDown, res.StatusCode)
}
