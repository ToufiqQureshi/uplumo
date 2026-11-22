package audit

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

type sampleOffer struct {
	gtin, currency, price string
}

func readSampleOffer(product map[string]any) (sampleOffer, bool) {
	// A global product identifier avoids comparing unrelated products with
	// similar names. A single Offer avoids comparing aggregate price ranges.
	if product["@type"] != "Product" {
		return sampleOffer{}, false
	}
	var gtin string
	for _, field := range []string{"gtin", "gtin14", "gtin13", "gtin12", "gtin8"} {
		if value, ok := product[field].(string); ok {
			switch len(value) {
			case 8, 12, 13, 14:
				sum := 0
				for i, digit := range value {
					if digit < '0' || digit > '9' {
						return sampleOffer{}, false
					}
					weight := 1
					if (len(value)-i)%2 == 0 {
						weight = 3
					}
					sum += int(digit-'0') * weight
				}
				if sum%10 == 0 && strings.Trim(value, "0") != "" {
					gtin = strings.TrimLeft(value, "0")
				}
			}
			break
		}
	}
	offer, ok := product["offers"].(map[string]any)
	if gtin == "" || !ok || offer["@type"] != "Offer" {
		return sampleOffer{}, false
	}
	currency, _ := offer["priceCurrency"].(string)
	if len(currency) != 3 || strings.Trim(currency, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
		return sampleOffer{}, false
	}
	price, err := strconv.ParseFloat(fmt.Sprint(offer["price"]), 64)
	if err != nil || price < 0 || math.IsNaN(price) || math.IsInf(price, 0) {
		return sampleOffer{}, false
	}
	return sampleOffer{gtin, currency, strconv.FormatFloat(price, 'g', -1, 64)}, true
}

func offerConflictChecks(pages []relatedPage) []PageCheck {
	var checks []PageCheck
	type offerKey struct{ gtin, currency string }
	type observed struct{ url, price string }
	seen := make(map[offerKey]observed)
	reported := make(map[offerKey]bool)
	for _, page := range pages {
		for _, offer := range page.analysis.offers {
			key := offerKey{offer.gtin, offer.currency}
			prior, exists := seen[key]
			if !exists {
				seen[key] = observed{page.page.URL, offer.price}
				continue
			}
			if prior.url == page.page.URL || prior.price == offer.price || reported[key] {
				continue
			}
			reported[key] = true
			checks = append(checks, relatedIssue("offer-price-conflict", "Different structured prices for the same product",
				fmt.Sprintf("GTIN %s has declared offers of %s %s at %s and %s %s at %s.", key.gtin, key.currency, prior.price, prior.url, key.currency, offer.price, page.page.URL),
				"Verify whether the prices differ intentionally, then align inaccurate structured data with the visible offer."))
			if len(checks) == relatedPageLimit {
				return checks
			}
		}
	}
	return checks
}
