package ads

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

var localeTag = regexp.MustCompile(`^[a-z]{2}$`)

// localeFrom is the primary language tag of an Accept-Language header when it
// is two lowercase letters, and "en" otherwise.
func localeFrom(header string) string {
	first, _, _ := strings.Cut(header, ",")
	first, _, _ = strings.Cut(first, ";")
	tag, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(first)), "-")
	if localeTag.MatchString(tag) {
		return tag
	}
	return "en"
}

// Target identifies a location or language selectable in Google Ads.
type Target struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Locations suggests enabled Google Ads locations for the entered name.
func (c Client) Locations(ctx context.Context, token, text, locale string) ([]Target, error) {
	var out struct {
		Suggestions []struct {
			Geo struct {
				ID     string `json:"id"`
				Name   string `json:"canonicalName"`
				Status string `json:"status"`
			} `json:"geoTargetConstant"`
		} `json:"geoTargetConstantSuggestions"`
	}
	if err := c.call(ctx, token, http.MethodPost, "/geoTargetConstants:suggest", 1, operation{
		"locale": locale, "locationNames": operation{"names": []string{text}},
	}, &out); err != nil {
		return nil, err
	}
	items := make([]Target, 0, len(out.Suggestions))
	for _, hit := range out.Suggestions {
		geo := hit.Geo
		if geo.Status == "ENABLED" && criterionID.MatchString(geo.ID) {
			items = append(items, Target{geo.ID, geo.Name})
		}
	}
	return items, nil
}

// Languages lists the languages Google Ads can target.
func (c Client) Languages(ctx context.Context, token, customer string) ([]Target, error) {
	var out struct {
		Results []struct {
			Language Target `json:"languageConstant"`
		} `json:"results"`
	}
	const query = "SELECT language_constant.id, language_constant.name FROM language_constant WHERE language_constant.targetable = TRUE ORDER BY language_constant.name"
	if err := c.search(ctx, token, customer, query, &out); err != nil {
		return nil, err
	}
	items := make([]Target, 0, len(out.Results))
	for _, row := range out.Results {
		if criterionID.MatchString(row.Language.ID) && strings.TrimSpace(row.Language.Name) != "" {
			items = append(items, row.Language)
		}
	}
	return items, nil
}
