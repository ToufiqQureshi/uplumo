package gsc

import (
	"net/url"
	"strings"
)

// propertyMatcher answers "does this URL belong to the Search Console
// property?" for both property kinds: `sc-domain:example.com` covers every
// subdomain and both schemes, a URL-prefix property covers one scheme, one
// host and the path below its prefix.
type propertyMatcher struct {
	domain string // sc-domain property: the registrable domain
	prefix string // URL-prefix property, e.g. https://example.com/blog/
	host   string // URL-prefix property host
}

func newPropertyMatcher(site string) (propertyMatcher, bool) {
	if domain, ok := strings.CutPrefix(site, "sc-domain:"); ok {
		domain = strings.ToLower(strings.Trim(domain, "."))
		return propertyMatcher{domain: domain}, domain != ""
	}
	parsed, err := url.Parse(site)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return propertyMatcher{}, false
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	return propertyMatcher{prefix: strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host) + path, host: strings.ToLower(parsed.Hostname())}, true
}

// hostOK reports whether a host is the property's own.
func (m propertyMatcher) hostOK(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if m.domain != "" {
		return host == m.domain || strings.HasSuffix(host, "."+m.domain)
	}
	return host == m.host
}

// parseHTTP returns a clean absolute http(s) URL without credentials.
func parseHTTP(raw string) (*url.URL, bool) {
	if raw == "" || len(raw) > 2048 {
		return nil, false
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil {
		return nil, false
	}
	return parsed, true
}

// OnHost is true for a URL whose host is the property's own. It is the test
// for a sitemap file, which may sit anywhere on the site.
func (m propertyMatcher) OnHost(raw string) bool {
	parsed, ok := parseHTTP(raw)
	return ok && m.hostOK(parsed.Hostname())
}

// Covers is true for a URL Search Console can report on or inspect for this
// property: on its host and, for a URL-prefix property, under its prefix.
func (m propertyMatcher) Covers(raw string) bool {
	parsed, ok := parseHTTP(raw)
	if !ok || !m.hostOK(parsed.Hostname()) {
		return false
	}
	if m.domain != "" {
		return true
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	return strings.HasPrefix(strings.ToLower(parsed.Scheme)+"://"+strings.ToLower(parsed.Host)+path, m.prefix)
}

// joinKey makes a sitemap URL and a Search Console page key comparable:
// scheme, case of the host, a trailing slash and the fragment are ignored.
func joinKey(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	path := parsed.EscapedPath()
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	key := strings.ToLower(parsed.Host) + path
	if parsed.RawQuery != "" {
		key += "?" + parsed.RawQuery
	}
	return key
}
