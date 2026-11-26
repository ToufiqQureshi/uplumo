package aisearch

import (
	"encoding/json"
	"strings"
)

// AnswerDetails is everything else a paid answer carried besides its text,
// citations and named brands: what the AI searched for, the pages it found,
// ads, businesses and products it showed, and Google's own results next to
// an AI Overview. It costs nothing extra, so it is kept, not dropped.
type AnswerDetails struct {
	// SearchQueries are the web searches the AI ran to write the answer.
	SearchQueries []string `json:"searchQueries"`
	// SearchResults are pages the AI found while searching, cited or not.
	SearchResults []FoundPage      `json:"searchResults"`
	Ads           []AnswerAd       `json:"ads"`
	Businesses    []AnswerBusiness `json:"businesses"`
	Products      []AnswerProduct  `json:"products"`
	// GoogleResults are Google's organic results on the AI Overview page.
	GoogleResults []FoundPage `json:"googleResults"`
}

// FoundPage is one page in a result list; Rank is set for Google's results.
type FoundPage struct {
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Title  string `json:"title"`
	Rank   int    `json:"rank,omitempty"`
}

// AnswerAd is an ad shown inside the AI answer.
type AnswerAd struct {
	Title      string `json:"title"`
	URL        string `json:"url"`
	Domain     string `json:"domain"`
	Advertiser string `json:"advertiser"`
}

// AnswerBusiness is a business card shown inside the AI answer.
type AnswerBusiness struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Domain  string   `json:"domain"`
	Rating  *float64 `json:"rating"`
	Reviews *int     `json:"reviews"`
}

// AnswerProduct is a product with a price shown inside the AI answer.
type AnswerProduct struct {
	Title    string   `json:"title"`
	Price    *float64 `json:"price"`
	Currency string   `json:"currency"`
	URL      string   `json:"url"`
	Domain   string   `json:"domain"`
	Merchant string   `json:"merchant"`
}

const (
	maxDetailPages       = 30
	maxDetailQueries     = 10
	maxDetailQueryLength = 200
	maxDetailCards       = 10
)

// orEmpty replaces missing lists with empty ones, so the JSON always has them.
func (d AnswerDetails) orEmpty() AnswerDetails {
	e := emptyDetails()
	if d.SearchQueries != nil {
		e.SearchQueries = d.SearchQueries
	}
	if d.SearchResults != nil {
		e.SearchResults = d.SearchResults
	}
	if d.Ads != nil {
		e.Ads = d.Ads
	}
	if d.Businesses != nil {
		e.Businesses = d.Businesses
	}
	if d.Products != nil {
		e.Products = d.Products
	}
	if d.GoogleResults != nil {
		e.GoogleResults = d.GoogleResults
	}
	return e
}

func emptyDetails() AnswerDetails {
	return AnswerDetails{SearchQueries: []string{}, SearchResults: []FoundPage{}, Ads: []AnswerAd{},
		Businesses: []AnswerBusiness{}, Products: []AnswerProduct{}, GoogleResults: []FoundPage{}}
}

// detailLink is a URL safe to show as a link, and its host; both empty when
// the provider sent none or an unsafe one.
func detailLink(raw string) (string, string) {
	safe, ok := safeHTTPURL(strings.TrimSpace(raw))
	if !ok {
		return "", ""
	}
	return safe, derefOr(safeHostname(safe), "")
}

func searchQueries(raw []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, q := range raw {
		q = truncate(strings.TrimSpace(q), maxDetailQueryLength)
		if q == "" || seen[strings.ToLower(q)] {
			continue
		}
		seen[strings.ToLower(q)] = true
		out = append(out, q)
		if len(out) == maxDetailQueries {
			break
		}
	}
	return out
}

type rawPage struct {
	URL       string `json:"url"`
	Title     string `json:"title"`
	RankGroup int    `json:"rank_group"`
}

func foundPages(raw []rawPage, limit int) []FoundPage {
	out := []FoundPage{}
	seen := map[string]bool{}
	for _, p := range raw {
		link, host := detailLink(p.URL)
		if link == "" || seen[link] {
			continue
		}
		seen[link] = true
		out = append(out, FoundPage{URL: link, Domain: host, Title: truncate(strings.TrimSpace(p.Title), maxTitleLength), Rank: p.RankGroup})
		if len(out) == limit {
			break
		}
	}
	return out
}

// ratingValue reads a rating sent either as a number or as {"value": n}.
func ratingValue(raw json.RawMessage) *float64 {
	var n float64
	if json.Unmarshal(raw, &n) == nil && n > 0 {
		return &n
	}
	var o struct {
		Value *float64 `json:"value"`
	}
	if json.Unmarshal(raw, &o) == nil && o.Value != nil && *o.Value > 0 {
		return o.Value
	}
	return nil
}

// scraperItem is one block of a ChatGPT scraper answer, read for the cards
// it shows. Nested items stay raw: their shape depends on the block type.
type scraperItem struct {
	Type       string `json:"type"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	RankGroup  int    `json:"rank_group"`
	Advertiser struct {
		Name string `json:"name"`
	} `json:"advertiser"`
	Items []json.RawMessage `json:"items"`
}

func addCards(d *AnswerDetails, item scraperItem) {
	switch item.Type {
	case "chat_gpt_ad":
		if link, host := detailLink(item.URL); link != "" && len(d.Ads) < maxDetailCards {
			d.Ads = append(d.Ads, AnswerAd{Title: truncate(strings.TrimSpace(item.Title), maxTitleLength), URL: link, Domain: host,
				Advertiser: truncate(strings.TrimSpace(item.Advertiser.Name), maxBrandEntityLength)})
		}
	case "chat_gpt_local_businesses":
		for _, raw := range item.Items {
			var b struct {
				Title        string          `json:"title"`
				URL          string          `json:"url"`
				Rating       json.RawMessage `json:"rating"`
				ReviewsCount *int            `json:"reviews_count"`
			}
			if json.Unmarshal(raw, &b) != nil || strings.TrimSpace(b.Title) == "" || len(d.Businesses) == maxDetailCards {
				continue
			}
			link, host := detailLink(b.URL)
			d.Businesses = append(d.Businesses, AnswerBusiness{Name: truncate(strings.TrimSpace(b.Title), maxBrandEntityLength),
				URL: link, Domain: host, Rating: ratingValue(b.Rating), Reviews: b.ReviewsCount})
		}
	case "chat_gpt_products":
		for _, raw := range item.Items {
			var p struct {
				Title     string   `json:"title"`
				Price     *float64 `json:"price"`
				Currency  string   `json:"currency"`
				URL       string   `json:"url"`
				Merchants []struct {
					Name string `json:"name"`
				} `json:"merchants"`
			}
			if json.Unmarshal(raw, &p) != nil || strings.TrimSpace(p.Title) == "" || len(d.Products) == maxDetailCards {
				continue
			}
			link, host := detailLink(p.URL)
			merchant := ""
			if len(p.Merchants) > 0 {
				merchant = truncate(strings.TrimSpace(p.Merchants[0].Name), maxBrandEntityLength)
			}
			d.Products = append(d.Products, AnswerProduct{Title: truncate(strings.TrimSpace(p.Title), maxTitleLength), Price: p.Price,
				Currency: truncate(strings.TrimSpace(p.Currency), 8), URL: link, Domain: host, Merchant: merchant})
		}
	}
}

// responseDetails keeps the searches a model API answer reports.
func responseDetails(r llmResponse) AnswerDetails {
	d := emptyDetails()
	d.SearchQueries = searchQueries(r.FanOutQueries)
	d.SearchResults = foundPages(r.SearchResults, maxDetailPages)
	return d
}
