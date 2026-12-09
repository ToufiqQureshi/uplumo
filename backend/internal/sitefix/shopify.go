package sitefix

import (
	"bytes"
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	shopifyAPIVersion = "2026-10"
	// shopifyScopes: products carry their own SEO fields; pages keep theirs
	// in metafields.
	shopifyScopes   = "read_products,write_products,read_content,write_content"
	shopifyPageSize = 100
	// shopifyRefreshEarly renews a token this long before it lapses.
	shopifyRefreshEarly = 5 * time.Minute
)

var shopDomain = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*\.myshopify\.com$`)

// Shopify talks to a store's GraphQL Admin API through Uplumo's Shopify app
// (authorization code grant with expiring offline tokens, required for new
// apps since 1 December 2026).
type Shopify struct {
	ClientID     string
	ClientSecret string
	HTTP         *http.Client
	// Scheme is "https" in production; tests use "http" with Host.
	Scheme string
	// Host, when set, replaces every shop's host (tests).
	Host string
	Now  func() time.Time

	// mu serializes token rotation in this process, and latest keeps each
	// shop's newest pair: a refresh token works once, so requests that read
	// the old one from the database reuse the rotated pair.
	mu     *sync.Mutex
	latest map[string]shopifySecret
	// unsaved holds a rotated pair the database has not taken yet; each
	// request tries again, so a brief database error cannot strand a store
	// on a spent refresh token.
	unsaved map[string]string
}

// NewShopify is a Shopify provider for the app's client ID and secret.
func NewShopify(clientID, clientSecret string, client *http.Client) *Shopify {
	return &Shopify{ClientID: clientID, ClientSecret: clientSecret, HTTP: client, Scheme: "https", mu: &sync.Mutex{}, latest: map[string]shopifySecret{}, unsaved: map[string]string{}}
}

var _ OAuthProvider = (*Shopify)(nil)

// shopifySecret is what is stored, encrypted, for a store.
type shopifySecret struct {
	Access  string `json:"a"`
	Refresh string `json:"r"`
	Expires int64  `json:"e"`
}

func (s *Shopify) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Shopify) base(shop string) string {
	return cmp.Or(s.Scheme, "https") + "://" + cmp.Or(s.Host, shop)
}

// CleanShop turns what a customer typed into "name.myshopify.com".
func CleanShop(raw string) (string, error) {
	shop := strings.ToLower(strings.TrimSpace(raw))
	shop = strings.TrimPrefix(strings.TrimPrefix(shop, "https://"), "http://")
	shop, _, _ = strings.Cut(shop, "/")
	if !strings.Contains(shop, ".") {
		shop += ".myshopify.com"
	}
	if !shopDomain.MatchString(shop) {
		return "", ValidationError("Enter your store's myshopify.com address, for example acme.myshopify.com.")
	}
	return shop, nil
}

// AuthorizeURL is the store's app install screen.
func (s *Shopify) AuthorizeURL(state, redirectURI, shop string) (string, error) {
	shop, err := CleanShop(shop)
	if err != nil {
		return "", err
	}
	q := url.Values{"client_id": {s.ClientID}, "scope": {shopifyScopes}, "redirect_uri": {redirectURI}, "state": {state}}
	return s.base(shop) + "/admin/oauth/authorize?" + q.Encode(), nil
}

// validHMAC checks Shopify signed the callback: the hex HMAC-SHA256 of the
// other parameters, sorted, with the app secret.
func (s *Shopify) validHMAC(q url.Values) bool {
	keys := make([]string, 0, len(q))
	for k := range q {
		if k != "hmac" && k != "signature" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+strings.Join(q[k], ","))
	}
	mac := hmac.New(sha256.New, []byte(s.ClientSecret))
	mac.Write([]byte(strings.Join(parts, "&")))
	got, err := hex.DecodeString(q.Get("hmac"))
	return err == nil && hmac.Equal(got, mac.Sum(nil))
}

// Exchange checks the callback and swaps its code for an expiring offline
// token.
func (s *Shopify) Exchange(ctx context.Context, q url.Values, _ string) (string, Site, error) {
	shop, err := CleanShop(q.Get("shop"))
	if err != nil || q.Get("shop") != shop || !s.validHMAC(q) || q.Get("code") == "" {
		return "", Site{}, ValidationError("Shopify's answer could not be verified. Start the install again.")
	}
	secret, err := s.token(ctx, shop, url.Values{"code": {q.Get("code")}, "expiring": {"1"}})
	if err != nil {
		return "", Site{}, err
	}
	var info struct {
		Shop struct {
			Name          string `json:"name"`
			PrimaryDomain struct {
				URL string `json:"url"`
			} `json:"primaryDomain"`
		} `json:"shop"`
	}
	if err := s.graphql(ctx, shop, secret.Access, `{ shop { name primaryDomain { url } } }`, nil, &info); err != nil {
		return "", Site{}, err
	}
	raw, err := json.Marshal(secret)
	if err != nil {
		return "", Site{}, fmt.Errorf("encode shopify token: %w", err)
	}
	return string(raw), Site{ID: shop, Name: cmp.Or(info.Shop.Name, shop), URL: cmp.Or(info.Shop.PrimaryDomain.URL, "https://"+shop)}, nil
}

func (s *Shopify) token(ctx context.Context, shop string, form url.Values) (shopifySecret, error) {
	form.Set("client_id", s.ClientID)
	form.Set("client_secret", s.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base(shop)+"/admin/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return shopifySecret{}, fmt.Errorf("build shopify token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var out struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
	}
	if err := send(s.HTTP, req, &out); err != nil {
		return shopifySecret{}, err
	}
	if out.AccessToken == "" {
		return shopifySecret{}, ErrBadToken
	}
	return shopifySecret{Access: out.AccessToken, Refresh: out.RefreshToken, Expires: s.now().Unix() + out.ExpiresIn}, nil
}

// access returns a live access token, rotating it first when it is about to
// lapse and storing the new pair.
func (s *Shopify) access(ctx context.Context, c Credentials) (string, error) {
	var secret shopifySecret
	if err := json.Unmarshal([]byte(c.Secret), &secret); err != nil || secret.Access == "" {
		return "", ErrBadToken
	}
	if secret.Expires == 0 || s.now().Add(shopifyRefreshEarly).Unix() < secret.Expires {
		return secret.Access, nil
	}
	if secret.Refresh == "" {
		return "", ErrBadToken
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if l, ok := s.latest[c.SiteID]; ok && s.now().Add(shopifyRefreshEarly).Unix() < l.Expires {
		return l.Access, s.persist(ctx, c)
	}
	next, err := s.token(ctx, c.SiteID, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {secret.Refresh}})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return "", fmt.Errorf("encode shopify token: %w", err)
	}
	s.latest[c.SiteID] = next
	s.unsaved[c.SiteID] = string(raw)
	return next.Access, s.persist(ctx, c)
}

// persist stores a rotated pair that is not in the database yet. The old
// refresh token no longer works, so storing the new one matters more than
// this request. Callers hold s.mu.
func (s *Shopify) persist(ctx context.Context, c Credentials) error {
	raw, ok := s.unsaved[c.SiteID]
	if !ok || c.Save == nil {
		return nil
	}
	if err := c.Save(context.WithoutCancel(ctx), raw); err != nil {
		return err
	}
	delete(s.unsaved, c.SiteID)
	return nil
}

// Sites is not used: Shopify connects by installing the app.
func (s *Shopify) Sites(context.Context, string) ([]Site, error) {
	return nil, ValidationError("Connect Shopify with the install button.")
}

type shopifySEO struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

type shopifyNode struct {
	ID          string                  `json:"id"`
	Title       string                  `json:"title"`
	Handle      string                  `json:"handle"`
	SEO         *shopifySEO             `json:"seo"`
	TitleTag    *struct{ Value string } `json:"titleTag"`
	DescTag     *struct{ Value string } `json:"descriptionTag"`
	OnlineStore string                  `json:"onlineStoreUrl"`
}

const (
	shopifyProduct = "product"
	shopifyPage    = "page"
)

const shopifyListQuery = `query($first: Int!, $after: String) {
  products(first: $first, after: $after) { pageInfo { hasNextPage endCursor } nodes { id title handle onlineStoreUrl seo { title description } } }
}`

const shopifyPagesQuery = `query($first: Int!, $after: String) {
  pages(first: $first, after: $after) { pageInfo { hasNextPage endCursor } nodes { id title handle
    titleTag: metafield(namespace: "global", key: "title_tag") { value }
    descriptionTag: metafield(namespace: "global", key: "description_tag") { value } } }
}`

func (n shopifyNode) page(kind, base string) Page {
	p := Page{ID: kind + ":" + n.ID, Name: n.Title, Editable: true}
	switch kind {
	case shopifyProduct:
		p.Path = "/products/" + n.Handle
		if n.SEO != nil {
			p.SEOTitle, p.Description = n.SEO.Title, n.SEO.Description
		}
	case shopifyPage:
		p.Path = "/pages/" + n.Handle
		if n.TitleTag != nil {
			p.SEOTitle = n.TitleTag.Value
		}
		if n.DescTag != nil {
			p.Description = n.DescTag.Value
		}
	}
	p.Title = cmp.Or(strings.TrimSpace(p.SEOTitle), n.Title)
	p.URL = strings.TrimRight(base, "/") + p.Path
	return p
}

// Pages lists the store's products and pages, up to maxPages in all.
func (s *Shopify) Pages(ctx context.Context, c Credentials) ([]Page, error) {
	token, err := s.access(ctx, c)
	if err != nil {
		return nil, err
	}
	base := "https://" + c.SiteID
	var out []Page
	for _, list := range []struct{ kind, query, field string }{
		{shopifyPage, shopifyPagesQuery, "pages"},
		{shopifyProduct, shopifyListQuery, "products"},
	} {
		var after *string
		for len(out) < maxPages {
			var res map[string]struct {
				PageInfo struct {
					HasNextPage bool   `json:"hasNextPage"`
					EndCursor   string `json:"endCursor"`
				} `json:"pageInfo"`
				Nodes []shopifyNode `json:"nodes"`
			}
			if err := s.graphql(ctx, c.SiteID, token, list.query, map[string]any{"first": shopifyPageSize, "after": after}, &res); err != nil {
				return nil, err
			}
			conn := res[list.field]
			for _, n := range conn.Nodes {
				out = append(out, n.page(list.kind, base))
			}
			if !conn.PageInfo.HasNextPage {
				break
			}
			after = &conn.PageInfo.EndCursor
		}
	}
	return out[:min(len(out), maxPages)], nil
}

func splitID(pageID string) (string, string, error) {
	kind, gid, ok := strings.Cut(pageID, ":")
	if !ok || (kind != shopifyProduct && kind != shopifyPage) || !strings.HasPrefix(gid, "gid://shopify/") {
		return "", "", ErrPageGone
	}
	return kind, gid, nil
}

// Page reads one product or page as it is now.
func (s *Shopify) Page(ctx context.Context, c Credentials, pageID string) (Page, error) {
	kind, gid, err := splitID(pageID)
	if err != nil {
		return Page{}, err
	}
	token, err := s.access(ctx, c)
	if err != nil {
		return Page{}, err
	}
	query := `query($id: ID!) { node(id: $id) { ... on Product { id title handle seo { title description } } } }`
	if kind == shopifyPage {
		query = `query($id: ID!) { node(id: $id) { ... on Page { id title handle
      titleTag: metafield(namespace: "global", key: "title_tag") { value }
      descriptionTag: metafield(namespace: "global", key: "description_tag") { value } } } }`
	}
	var res struct {
		Node *shopifyNode `json:"node"`
	}
	if err := s.graphql(ctx, c.SiteID, token, query, map[string]any{"id": gid}, &res); err != nil {
		return Page{}, err
	}
	if res.Node == nil || res.Node.ID == "" {
		return Page{}, ErrPageGone
	}
	return res.Node.page(kind, "https://"+c.SiteID), nil
}

// Update writes a product's SEO fields, or a page's title and description
// metafields. An empty value removes a page's metafield, so the page falls
// back to Shopify's default again.
func (s *Shopify) Update(ctx context.Context, c Credentials, page Page, seo SEO) error {
	kind, gid, err := splitID(page.ID)
	if err != nil {
		return err
	}
	token, err := s.access(ctx, c)
	if err != nil {
		return err
	}
	var result mutationResult
	if kind == shopifyProduct {
		in := map[string]any{}
		if seo.Title != nil {
			in["title"] = *seo.Title
		}
		if seo.Description != nil {
			in["description"] = *seo.Description
		}
		err = s.graphql(ctx, c.SiteID, token, `mutation($p: ProductUpdateInput!) { productUpdate(product: $p) { userErrors { message } } }`,
			map[string]any{"p": map[string]any{"id": gid, "seo": in}}, &result)
		return checkUserErrors(err, result)
	}
	var set, remove []map[string]any
	for _, f := range []struct {
		value *string
		key   string
	}{{seo.Title, "title_tag"}, {seo.Description, "description_tag"}} {
		switch {
		case f.value == nil:
		case *f.value == "":
			remove = append(remove, map[string]any{"ownerId": gid, "namespace": "global", "key": f.key})
		default:
			set = append(set, map[string]any{"ownerId": gid, "namespace": "global", "key": f.key, "type": "single_line_text_field", "value": *f.value})
		}
	}
	if len(set) > 0 {
		err = s.graphql(ctx, c.SiteID, token, `mutation($m: [MetafieldsSetInput!]!) { metafieldsSet(metafields: $m) { userErrors { message } } }`,
			map[string]any{"m": set}, &result)
		if err := checkUserErrors(err, result); err != nil {
			return err
		}
	}
	if len(remove) > 0 {
		err = s.graphql(ctx, c.SiteID, token, `mutation($m: [MetafieldIdentifierInput!]!) { metafieldsDelete(metafields: $m) { userErrors { message } } }`,
			map[string]any{"m": remove}, &result)
		return checkUserErrors(err, result)
	}
	return nil
}

// mutationResult is a mutation's payload keyed by its name.
type mutationResult map[string]struct {
	UserErrors []struct {
		Message string `json:"message"`
	} `json:"userErrors"`
}

func checkUserErrors(err error, data mutationResult) error {
	if err != nil {
		return err
	}
	for _, d := range data {
		if len(d.UserErrors) > 0 {
			return ValidationError("Shopify did not accept this change.")
		}
	}
	return nil
}

// Publish is not needed: Shopify changes are live at once.
func (s *Shopify) Publish(context.Context, Credentials) error { return ErrNoPublish }

func (s *Shopify) graphql(ctx context.Context, shop, token, query string, vars map[string]any, out any) error {
	body, err := json.Marshal(map[string]any{"query": query, "variables": vars})
	if err != nil {
		return fmt.Errorf("encode shopify query: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.base(shop)+"/admin/api/"+shopifyAPIVersion+"/graphql.json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("build shopify request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Shopify-Access-Token", token)
	var res struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Extensions struct {
				Code string `json:"code"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	if err := send(s.HTTP, req, &res); err != nil {
		return err
	}
	for _, e := range res.Errors {
		switch e.Extensions.Code {
		case "THROTTLED":
			return ErrRateLimited
		case "ACCESS_DENIED":
			return ErrMissingScope
		}
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("%w: %d graphql errors", ErrPlatformDown, len(res.Errors))
	}
	if err := json.Unmarshal(res.Data, out); err != nil {
		return fmt.Errorf("%w: unreadable answer: %w", ErrPlatformDown, err)
	}
	return nil
}

// send does one request and decodes a JSON answer, mapping HTTP failures.
func send(client *http.Client, req *http.Request, out any) error {
	res, err := client.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			return req.Context().Err()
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
