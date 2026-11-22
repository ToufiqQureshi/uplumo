package audit

import "strings"

// searchDirectives tracks controls relevant to Google web results and its AI
// features. Bot-specific rules for other search engines do not apply here.
type searchDirectives struct {
	noIndex   bool
	noSnippet bool
}

func (d *searchDirectives) add(value string) {
	d.addValue(value, false)
}

// A header line may start with a user-agent prefix. That scope persists across
// comma-separated directives on the same header line, and resets on a new line.
func (d *searchDirectives) addHeader(value string) {
	d.addValue(value, true)
}

func (d *searchDirectives) addValue(value string, header bool) {
	applies := true
	for item := range strings.SplitSeq(strings.ToLower(value), ",") {
		item = strings.TrimSpace(item)
		if name, argument, hasColon := strings.Cut(item, ":"); hasColon {
			switch name = strings.TrimSpace(name); name {
			case "max-snippet", "max-image-preview", "max-video-preview", "unavailable_after":
			default:
				if header && !strings.ContainsAny(name, " \t") {
					applies = name == "googlebot"
					item = strings.TrimSpace(argument)
				}
			}
		}
		if !applies {
			continue
		}
		name, argument, _ := strings.Cut(item, ":")
		switch strings.TrimSpace(name) {
		case "none", "noindex":
			if name == item {
				d.noIndex = true
			}
		case "nosnippet":
			if name == item {
				d.noSnippet = true
			}
		case "max-snippet":
			d.noSnippet = d.noSnippet || strings.TrimSpace(argument) == "0"
		}
	}
}
