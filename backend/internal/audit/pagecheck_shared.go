package audit

import "strings"

// Helpers both free-audit engines use. The checks themselves live in
// seoengine.go and aeoengine.go.

// newCheck starts a check. Its weight comes from its severity.
func newCheck(id, category, severity, title, why string) PageCheck {
	return PageCheck{ID: id, Category: category, Severity: severity, Weight: severityWeights[severity],
		Title: title, Why: why, Status: CheckPass}
}

// set records the outcome of a check.
func (c *PageCheck) set(status CheckStatus, found, fix string) {
	c.Status, c.Found, c.Fix = status, found, fix
}

// firstNonEmpty returns the first non-empty value.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// pageDate is the date the page states as its freshest: modified, else
// published. "" when the page states neither.
func pageDate(ai AIPageSignals) string {
	return firstNonEmpty(ai.Modified, ai.Published)
}

// isGenericAnchor reports whether a link text says nothing about its target.
func isGenericAnchor(text string) bool {
	switch strings.ToLower(strings.Join(strings.Fields(text), " ")) {
	case "click here", "here", "read more", "learn more", "more", "this", "link", "more info", "find out more":
		return true
	}
	return false
}
