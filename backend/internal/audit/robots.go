package audit

import (
	"net/url"
	"strconv"
	"strings"
)

// RobotsResult is the parsed form of a robots.txt document: an allow predicate
// and the sitemap URLs it declares.
type RobotsResult struct {
	// IsAllowed reports whether the crawler may fetch a URL.
	IsAllowed func(rawURL string) bool
	// SitemapURLs are the absolute sitemap URLs declared by Sitemap directives.
	SitemapURLs []string
}

// robotsRule is one Allow/Disallow line.
type robotsRule struct {
	pattern string
	allow   bool
}

// robotsGroup is a set of rules for one or more user-agent tokens.
type robotsGroup struct {
	agents []string
	rules  []robotsRule
}

// parseRobotsTxt parses a robots.txt body for an origin. A nil text means the
// document was missing or unreachable, so everything is allowed. Mirrors
// parseRobotsTxt (a hand-rolled RFC 9309 matcher replaces the robots-parser
// dependency; see the README's deliberate differences).
func parseRobotsTxt(origin string, text *string) RobotsResult {
	if text == nil {
		return RobotsResult{IsAllowed: func(string) bool { return true }}
	}
	groups, sitemaps := parseRobotsGroups(*text, origin)
	rules := selectRobotsRules(groups, auditUserAgent)
	return RobotsResult{
		IsAllowed:   func(rawURL string) bool { return robotsAllowed(rawURL, rules) },
		SitemapURLs: sitemaps,
	}
}

// parseRobotsGroups splits a robots.txt body into groups and collects the
// document's Sitemap directives.
func parseRobotsGroups(text string, origin string) ([]robotsGroup, []string) {
	groups := []robotsGroup{}
	sitemaps := []string{}
	var current *robotsGroup
	lastKey := ""
	for rawLine := range strings.Lines(strings.TrimPrefix(text, "\uFEFF")) {
		line := rawLine
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.ToLower(strings.TrimSpace(key))
		value = strings.TrimSpace(value)
		switch key {
		case "user-agent":
			if current == nil || lastKey != "user-agent" {
				groups = append(groups, robotsGroup{})
				current = &groups[len(groups)-1]
			}
			current.agents = append(current.agents, robotsAgent(value))
		case "allow", "disallow":
			if current == nil {
				continue
			}
			if key == "disallow" && value == "" {
				// "Disallow:" with an empty value allows everything; it is a
				// no-op rule rather than a match-all deny.
				lastKey = key
				continue
			}
			if value != "" {
				current.rules = append(current.rules, robotsRule{pattern: robotsOctets(value), allow: key == "allow"})
			}
		case "sitemap":
			if absolute, ok := robotsAbsolute(value, origin); ok {
				sitemaps = append(sitemaps, absolute)
			}
			continue
		default:
			continue
		}
		lastKey = key
	}
	return groups, sitemaps
}

// selectRobotsRules picks the rules that apply to userAgent: the most specific
// matching group wins, falling back to the "*" group.
func selectRobotsRules(groups []robotsGroup, userAgent string) []robotsRule {
	agent := robotsAgent(userAgent)
	var rules []robotsRule
	bestSpecificity := -1
	for _, group := range groups {
		specificity := -1
		for _, token := range group.agents {
			switch {
			case token == "*":
				specificity = max(specificity, 0)
			case token != "" && (agent == token || strings.HasPrefix(agent, token+"-")):
				specificity = max(specificity, len(token))
			}
		}
		if specificity < 0 || specificity < bestSpecificity {
			continue
		}
		if specificity > bestSpecificity {
			rules = nil
			bestSpecificity = specificity
		}
		rules = append(rules, group.rules...)
	}
	return rules
}

func robotsAgent(value string) string {
	value = strings.ToLower(value)
	if value == "*" {
		return value
	}
	if index := strings.IndexAny(value, "/* \t"); index >= 0 {
		return value[:index]
	}
	return value
}

// robotsAllowed reports whether rules allow fetching rawURL.
func robotsAllowed(rawURL string, rules []robotsRule) bool {
	if len(rules) == 0 {
		return true
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	path := parsed.EscapedPath()
	if path == "" {
		path = "/"
	}
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}

	path = robotsOctets(path)
	bestMatch := -1
	bestAllow := true
	for _, rule := range rules {
		matched, ok := robotsMatch(rule.pattern, path)
		if !ok {
			continue
		}
		switch {
		case matched > bestMatch:
			bestMatch = matched
			bestAllow = rule.allow
		case matched == bestMatch && rule.allow:
			// A tie goes to Allow.
			bestAllow = true
		}
	}
	if bestMatch < 0 {
		return true
	}
	return bestAllow
}

// robotsMatch returns the pattern length when the path matches. Rule
// precedence depends on the pattern, even when a wildcard consumes a long gap.
func robotsMatch(pattern, path string) (int, bool) {
	specificity := len(pattern)
	anchored := strings.HasSuffix(pattern, "$")
	if anchored {
		pattern = strings.TrimSuffix(pattern, "$")
	}
	prefix, tail, wildcard := strings.Cut(pattern, "*")
	if !strings.HasPrefix(path, prefix) {
		return 0, false
	}
	path = path[len(prefix):]
	if !wildcard {
		return specificity, !anchored || path == ""
	}
	for {
		fragment, rest, more := strings.Cut(tail, "*")
		if !more && anchored {
			return specificity, strings.HasSuffix(path, fragment)
		}
		index := strings.Index(path, fragment)
		if index < 0 {
			return 0, false
		}
		path = path[index+len(fragment):]
		if !more {
			return specificity, true
		}
		tail = rest
	}
}

// robotsOctets normalizes UTF-8 and percent-encoded unreserved octets without
// turning an escaped reserved character into a path separator or wildcard.
func robotsOctets(value string) string {
	const hex = "0123456789ABCDEF"
	var result strings.Builder
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '%' && i+2 < len(value) {
			if octet, err := strconv.ParseUint(value[i+1:i+3], 16, 8); err == nil {
				ch = byte(octet)
				if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune("-._~", rune(ch)) {
					result.WriteByte(ch)
				} else {
					result.WriteByte('%')
					result.WriteByte(hex[ch>>4])
					result.WriteByte(hex[ch&15])
				}
				i += 2
				continue
			}
		}
		if ch >= 128 {
			result.WriteByte('%')
			result.WriteByte(hex[ch>>4])
			result.WriteByte(hex[ch&15])
		} else {
			result.WriteByte(ch)
		}
	}
	return result.String()
}

// robotsAbsolute resolves a Sitemap directive value, tolerating relative values.
func robotsAbsolute(value string, origin string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", false
	}
	if parsed.IsAbs() {
		return parsed.String(), true
	}
	base, err := url.Parse(origin)
	if err != nil {
		return "", false
	}
	return base.ResolveReference(parsed).String(), true
}
