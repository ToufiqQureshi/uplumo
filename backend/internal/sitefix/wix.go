package sitefix

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	wixAPI       = "https://www.wixapis.com"
	wixInstaller = "https://www.wix.com/app-installer"
	wixPageSize  = 100
	wixItemType  = "STATIC_PAGE"
	// wixTokenEarly renews an app token this long before it lapses.
	wixTokenEarly = 5 * time.Minute
	// wixDraftOnly is Wix's answer when the tags were saved but the site has
	// never been published, so there is nothing live to update yet.
	wixDraftOnly = "DRAFT_SAVED_NOT_PUBLISHED"
)

// Wix edits a site's static pages through the Item SEO Tags API, as Uplumo's
// Wix app. What is stored for a site is its app instance ID; each call gets a
// short-lived token for it with the app's own credentials.
type Wix struct {
	AppID     string
	AppSecret string
	// ShareURLID lets the install link work while the app is unlisted on
	// the Wix App Market (from the app's share install link).
	ShareURLID string
	HTTP       *http.Client
	// BaseURL and Installer replace Wix's hosts in tests.
	BaseURL   string
	Installer string
	Now       func() time.Time

	mu     *sync.Mutex
	tokens map[string]wixToken
}

type wixToken struct {
	value   string
	expires time.Time
}

// NewWix is a Wix provider for the app's ID and secret.
func NewWix(appID, appSecret string, client *http.Client) *Wix {
	return &Wix{AppID: appID, AppSecret: appSecret, HTTP: client, mu: &sync.Mutex{}, tokens: map[string]wixToken{}}
}

var _ OAuthProvider = (*Wix)(nil)

func (w *Wix) now() time.Time {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now()
}

func (w *Wix) api() string { return cmp.Or(w.BaseURL, wixAPI) }

// AuthorizeURL is Wix's external install flow: Wix installs the app, then
// sends the customer to postInstallationUrl with our state still on it.
func (w *Wix) AuthorizeURL(state, redirectURI, _ string) (string, error) {
	back, err := url.Parse(redirectURI)
	if err != nil {
		return "", fmt.Errorf("parse wix callback url: %w", err)
	}
	bq := back.Query()
	bq.Set("state", state)
	back.RawQuery = bq.Encode()
	q := url.Values{"appId": {w.AppID}, "postInstallationUrl": {back.String()}}
	if w.ShareURLID != "" {
		q.Set("shareUrlId", w.ShareURLID)
	}
	return cmp.Or(w.Installer, wixInstaller) + "?" + q.Encode(), nil
}

var errWixUnverified = ValidationError("Wix's answer could not be verified. Start the install again.")

// verifySignedInstance checks Wix's signedInstance (base64url HMAC-SHA256 of
// the data part, keyed by the app secret) and returns its instance ID. A
// signature older than an install round trip is refused, so a leaked
// callback URL cannot bind that site to another project later.
func (w *Wix) verifySignedInstance(signed string) (string, error) {
	sigPart, dataPart, ok := strings.Cut(signed, ".")
	if !ok || w.AppSecret == "" {
		return "", errWixUnverified
	}
	dec := func(s string) ([]byte, error) { return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "=")) }
	sig, err1 := dec(sigPart)
	raw, err2 := dec(dataPart)
	if err1 != nil || err2 != nil {
		return "", errWixUnverified
	}
	mac := hmac.New(sha256.New, []byte(w.AppSecret))
	mac.Write([]byte(dataPart))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return "", errWixUnverified
	}
	var data struct {
		InstanceID string    `json:"instanceId"`
		SignDate   time.Time `json:"signDate"`
	}
	if err := json.Unmarshal(raw, &data); err != nil || data.InstanceID == "" {
		return "", errWixUnverified
	}
	if age := w.now().Sub(data.SignDate); data.SignDate.IsZero() || age > stateLifetime || age < -time.Minute {
		return "", errWixUnverified
	}
	return data.InstanceID, nil
}

// Exchange verifies the instance Wix signed, then reads the site it belongs
// to with an app token for that instance. Only the signed instance ID is
// stored.
func (w *Wix) Exchange(ctx context.Context, q url.Values, _ string) (string, Site, error) {
	if q.Get("instanceId") == "" || q.Get("signedInstance") == "" {
		return "", Site{}, ValidationError("Wix did not finish the install. Start it again.")
	}
	id, err := w.verifySignedInstance(q.Get("signedInstance"))
	if err != nil {
		return "", Site{}, err
	}
	if id != q.Get("instanceId") {
		return "", Site{}, errWixUnverified
	}
	token, err := w.token(ctx, Credentials{Secret: id})
	if err != nil {
		return "", Site{}, err
	}
	var inst struct {
		Site struct {
			SiteID      string `json:"siteId"`
			DisplayName string `json:"siteDisplayName"`
			URL         string `json:"url"`
		} `json:"site"`
	}
	if err := w.call(ctx, http.MethodGet, "/apps/v1/instance", token, nil, &inst); err != nil {
		return "", Site{}, err
	}
	return id, Site{ID: cmp.Or(inst.Site.SiteID, id), Name: cmp.Or(inst.Site.DisplayName, "Wix site"), URL: inst.Site.URL}, nil
}

// token returns an app token for the site, reusing one until it nears
// expiry.
func (w *Wix) token(ctx context.Context, c Credentials) (string, error) {
	if c.Secret == "" {
		return "", ErrBadToken
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if t, ok := w.tokens[c.Secret]; ok && w.now().Add(wixTokenEarly).Before(t.expires) {
		return t.value, nil
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	err := w.call(ctx, http.MethodPost, "/oauth2/token", "", map[string]string{
		"grant_type": "client_credentials", "client_id": w.AppID, "client_secret": w.AppSecret, "instance_id": c.Secret,
	}, &out)
	if err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", ErrBadToken
	}
	w.tokens[c.Secret] = wixToken{value: out.AccessToken, expires: w.now().Add(time.Duration(out.ExpiresIn) * time.Second)}
	return out.AccessToken, nil
}

// Sites is not used: Wix connects by installing the app.
func (w *Wix) Sites(context.Context, string) ([]Site, error) {
	return nil, ValidationError("Connect Wix with the install button.")
}

type wixTag struct {
	Type     string            `json:"type"`
	Children string            `json:"children,omitempty"`
	Props    map[string]string `json:"props,omitempty"`
	Custom   bool              `json:"custom,omitempty"`
	Disabled bool              `json:"disabled,omitempty"`
}

func (t wixTag) isTitle() bool { return t.Type == "title" }
func (t wixTag) isDescription() bool {
	return t.Type == "meta" && strings.EqualFold(t.Props["name"], "description")
}

type wixItem struct {
	ItemID       string   `json:"itemId"`
	Tags         []wixTag `json:"tags"`
	ResolvedTags []struct {
		Tag wixTag `json:"tag"`
	} `json:"resolvedTags"`
}

func (it wixItem) page() Page {
	p := Page{ID: it.ItemID, Editable: true}
	for _, t := range it.Tags {
		switch {
		case t.isTitle():
			p.SEOTitle = t.Children
		case t.isDescription():
			p.Description = t.Props["content"]
		}
	}
	for _, r := range it.ResolvedTags {
		switch {
		case r.Tag.isTitle():
			p.Name = r.Tag.Children
		case r.Tag.Type == "link" && r.Tag.Props["rel"] == "canonical":
			p.URL = r.Tag.Props["href"]
		}
	}
	p.Name = cmp.Or(p.Name, it.ItemID)
	p.Title = cmp.Or(strings.TrimSpace(p.SEOTitle), p.Name)
	if u, err := url.Parse(p.URL); err == nil && p.URL != "" {
		p.Path = cmp.Or(u.Path, "/")
	}
	return p
}

// Pages lists the site's static pages, up to maxPages.
func (w *Wix) Pages(ctx context.Context, c Credentials) ([]Page, error) {
	token, err := w.token(ctx, c)
	if err != nil {
		return nil, err
	}
	var out []Page
	cursor := ""
	for len(out) < maxPages {
		q := url.Values{"paging.limit": {fmt.Sprint(wixPageSize)}}
		if cursor != "" {
			q.Set("paging.cursor", cursor)
		}
		var res struct {
			Items  []wixItem `json:"itemSeoTags"`
			Paging struct {
				HasNext bool `json:"hasNext"`
				Cursors struct {
					Next string `json:"next"`
				} `json:"cursors"`
			} `json:"pagingMetadata"`
		}
		if err := w.call(ctx, http.MethodGet, "/promote/seo/v1/item-seo-tags/"+wixItemType+"?"+q.Encode(), token, nil, &res); err != nil {
			return nil, err
		}
		for _, it := range res.Items {
			out = append(out, it.page())
		}
		if !res.Paging.HasNext || res.Paging.Cursors.Next == "" {
			break
		}
		cursor = res.Paging.Cursors.Next
	}
	return out[:min(len(out), maxPages)], nil
}

func (w *Wix) item(ctx context.Context, token, pageID string) (wixItem, error) {
	var res struct {
		Item wixItem `json:"itemSeoTags"`
	}
	if err := w.call(ctx, http.MethodGet, "/promote/seo/v1/item-seo-tags/"+wixItemType+"/"+url.PathEscape(pageID), token, nil, &res); err != nil {
		return wixItem{}, err
	}
	if res.Item.ItemID == "" {
		return wixItem{}, ErrPageGone
	}
	return res.Item, nil
}

// Page reads one static page as it is now.
func (w *Wix) Page(ctx context.Context, c Credentials, pageID string) (Page, error) {
	token, err := w.token(ctx, c)
	if err != nil {
		return Page{}, err
	}
	it, err := w.item(ctx, token, pageID)
	if err != nil {
		return Page{}, err
	}
	return it.page(), nil
}

// mergeTags swaps the title and description into the page's own tags and
// keeps every other tag as it is: a Wix write replaces the whole list. An
// empty value removes the page's own tag, so Wix's default shows again.
func mergeTags(tags []wixTag, seo SEO) []wixTag {
	out := make([]wixTag, 0, len(tags)+2)
	for _, t := range tags {
		if (seo.Title != nil && t.isTitle()) || (seo.Description != nil && t.isDescription()) {
			continue
		}
		out = append(out, t)
	}
	if seo.Title != nil && *seo.Title != "" {
		out = append(out, wixTag{Type: "title", Children: *seo.Title})
	}
	if seo.Description != nil && *seo.Description != "" {
		out = append(out, wixTag{Type: "meta", Props: map[string]string{"name": "description", "content": *seo.Description}})
	}
	return out
}

// Update reads the page's own tags again, merges the change in and publishes
// it. Wix publishes only this page's tags, not the rest of the site.
func (w *Wix) Update(ctx context.Context, c Credentials, page Page, seo SEO) error {
	token, err := w.token(ctx, c)
	if err != nil {
		return err
	}
	it, err := w.item(ctx, token, page.ID)
	if err != nil {
		return err
	}
	body := map[string]any{
		"itemSeoTags": map[string]any{"tags": mergeTags(it.Tags, seo)},
		"fieldMask":   "tags",
		"publish":     true,
	}
	return w.call(ctx, http.MethodPatch, "/promote/seo/v1/item-seo-tags/"+wixItemType+"/"+url.PathEscape(page.ID), token, body, nil)
}

// Publish is not needed: each change is published with the page.
func (w *Wix) Publish(context.Context, Credentials) error { return ErrNoPublish }

func (w *Wix) call(ctx context.Context, method, path, token string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("encode wix request: %w", err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, w.api()+path, body)
	if err != nil {
		return fmt.Errorf("build wix request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", token)
	}
	res, err := w.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %w", ErrPlatformDown, err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusPreconditionRequired {
		// 428 means the site is not in a state Wix serves SEO tags for. A
		// write to a never-published site is still saved: a success.
		raw, _ := io.ReadAll(io.LimitReader(res.Body, maxErrorBody))
		if method == http.MethodPatch && bytes.Contains(raw, []byte(wixDraftOnly)) {
			return nil
		}
		return errWixNotReady
	}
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

var errWixNotReady = ValidationError("Wix cannot show this site's SEO settings yet. Publish the site once in Wix, then reload this page.")
