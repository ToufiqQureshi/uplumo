// Package websites decides whether two hosts are the same website, so a plan's
// website allowance cannot be stretched by tracking other sites inside one.
package websites

import (
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Site is the registrable domain of a host or URL-like value: "blog.example.co.uk"
// and "https://www.example.co.uk/x" are both "example.co.uk". It is "" when the
// value has no registrable domain.
func Site(value string) string {
	host := strings.ToLower(strings.TrimSpace(value))
	host = strings.TrimPrefix(strings.TrimPrefix(host, "https://"), "http://")
	if i := strings.IndexAny(host, "/?#:"); i >= 0 {
		host = host[:i]
	}
	host = strings.TrimSuffix(host, ".")
	site, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return ""
	}
	return site
}

// SameSite reports whether a and b belong to one registrable domain.
func SameSite(a, b string) bool {
	sa := Site(a)
	return sa != "" && sa == Site(b)
}
