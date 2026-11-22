package audit

import (
	"net/http"
	"strings"
	"testing"
)

func TestFreeAuditSamplesRelatedPagesWithoutASitemap(t *testing.T) {
	const body = "Our bakery makes every cake with fresh fruit from local suppliers. Customers can choose between chocolate, lemon and vanilla fillings. Orders placed before noon can usually be collected the following morning. We write custom messages by hand and provide ingredient details for each recipe."
	offer := func(price string) string {
		return `<script type="application/ld+json">{"@type":"Product","gtin13":"4006381333931","offers":{"@type":"Offer","priceCurrency":"USD","price":` + price + `}}</script>`
	}
	redirect := func(path string) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) {
			w.Header().Set("Location", path)
			w.WriteHeader(301)
		}
	}
	checker, requests := checkerFor(t, map[string]func(http.ResponseWriter){
		"/": htmlPage(`<html><head><link rel="canonical" href="/canonical">` + offer("19") + `</head><body><main><p>` + body + `</p>
			<a href="/broken">Cakes</a><a href="/copy">Products</a><a href="/redirect">Old menu</a>
			<a href="http://other.example/off-site">Another site</a><a href="/private">Private</a>
			</main></body></html>`),
		"/robots.txt": plainText("User-agent: *\nDisallow: /private\n"),
		"/private":    func(http.ResponseWriter) { t.Error("fetched a robots-disallowed URL") },
		"/canonical":  htmlPage(`<html><head><meta name="robots" content="noindex"></head><body>Canonical</body></html>`),
		"/copy":       htmlPage(`<html><head>` + offer("25") + `</head><body><main><p>` + body + `</p></main></body></html>`),
		"/redirect":   redirect("/step"),
		"/step":       redirect("/menu"),
		"/menu":       htmlPage(`<html><body><main>Fresh products</main></body></html>`),
	})
	snap, seo, aeo := checkBoth(t, checker, "http://shop.test/")
	if got := requests.Load(); got != 4+relatedPageLimit {
		t.Fatalf("fetched %d URLs, want %d", got, 4+relatedPageLimit)
	}
	for _, id := range []string{"broken-link", "redirect-chain", "canonical-target-noindex", "similar-content", "offer-price-conflict"} {
		if statuses(seo)[id] != CheckWarn {
			t.Errorf("SEO report missing %s", id)
		}
	}
	for _, id := range []string{"similar-content", "offer-price-conflict"} {
		if statuses(aeo)[id] != CheckWarn {
			t.Errorf("AEO report missing %s", id)
		}
	}
	if !strings.Contains(seo.Checks[len(seo.Checks)-1].Found, "4006381333931") {
		t.Fatal("missing structured data evidence")
	}
	for _, report := range []PageReport{seo, aeo} {
		if len(report.SampledPages) != relatedPageLimit {
			t.Fatalf("%s report has %d sampled URLs", report.Kind, len(report.SampledPages))
		}
		for _, child := range report.SampledPages {
			if child.URL == "http://shop.test/broken" && (child.Reachable || child.StatusCode != 404) {
				t.Fatalf("%s report graded a failed fetch", report.Kind)
			}
			if child.URL != "http://shop.test/canonical" {
				continue
			}
			checkID := "indexable"
			if report.Kind == KindAEO {
				checkID = "google-ai"
			}
			if !child.Reachable || statuses(child)[checkID] != CheckFail {
				t.Fatalf("%s omitted the sampled path restriction", report.Kind)
			}
			if report.Kind == KindSEO && child.Score > seoSevereCap {
				t.Fatalf("SEO sampled URL scored %d despite noindex", child.Score)
			}
		}
	}

	snap.related = nil
	if seo.Score != ScoreSEO(snap).Score || aeo.Score != ScoreAEO(snap).Score {
		t.Fatal("sample findings changed the submitted page score")
	}
}
