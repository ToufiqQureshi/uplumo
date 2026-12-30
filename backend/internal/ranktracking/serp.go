package ranktracking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// CheckRequest is one live SERP lookup: where a domain ranks for a keyword.
type CheckRequest struct {
	Keyword      string
	Device       string // desktop or mobile
	LocationCode int
	LanguageCode string
	LocationName *string // a city; wins over LocationCode when set
	TargetDomain string
	Depth        int
}

// CompetitorResult is one organic result in the SERP, kept so the customer can
// see who ranks above them, not just their own position.
type CompetitorResult struct {
	Rank   int    `json:"rank"`
	URL    string `json:"url"`
	Domain string `json:"domain"`
	Title  string `json:"title"`
}

// AIOverview is Google's AI Overview on the SERP and whether it cites the
// target. It comes in the same paid response, so keeping it costs nothing.
// Overviews Google loads asynchronously are not requested (that is an extra
// charge per call), so a SERP can still show one here only from the provider's
// cache.
type AIOverview struct {
	Cited    bool   `json:"cited"`
	CitedURL string `json:"citedUrl,omitempty"`
	// CitedListing is a citation of the target's Google Maps listing (a
	// Maps card named like the target's entry in the Maps pack), not of a
	// page on its site.
	CitedListing bool               `json:"citedListing,omitempty"`
	Sources      []AIOverviewSource `json:"sources"`
}

// AIOverviewSource is one page the AI Overview cites.
type AIOverviewSource struct {
	Domain string `json:"domain"`
	URL    string `json:"url"`
	Title  string `json:"title"`
}

// maxAIOverviewSources bounds what one snapshot stores.
const maxAIOverviewSources = 10

// MapPack is Google's Maps (local) pack on the SERP. It comes in the same paid
// response, so keeping it costs nothing. Position is nil when the pack exists
// but the target is not in it.
type MapPack struct {
	Position *int           `json:"position"`
	Title    string         `json:"title,omitempty"`
	Rating   *float64       `json:"rating,omitempty"`
	Reviews  *int           `json:"reviews,omitempty"`
	Entries  []MapPackEntry `json:"entries"`
}

// MapPackEntry is one business in the Maps pack.
type MapPackEntry struct {
	Rank    int      `json:"rank"`
	Title   string   `json:"title"`
	Domain  string   `json:"domain,omitempty"`
	Rating  *float64 `json:"rating,omitempty"`
	Reviews *int     `json:"reviews,omitempty"`
}

// maxMapPackEntries bounds what one snapshot stores.
const maxMapPackEntries = 5

// CheckResult is the organic position of the target, nil when it is not in the depth.
type CheckResult struct {
	Position     *int
	URL          *string
	SerpFeatures []string
	// Competitors are the top organic results (including the target) the crawl
	// returned, so a rank check keeps the whole SERP it already paid for.
	Competitors []CompetitorResult
	// AIOverview is nil when the SERP had no AI Overview.
	AIOverview *AIOverview
	// MapPack is nil when the SERP had no Maps pack.
	MapPack *MapPack
}

// SerpProvider runs live SERP lookups for an organization.
type SerpProvider interface {
	CheckLive(ctx context.Context, organizationID string, req CheckRequest) (CheckResult, error)
}

// SerpTimeout bounds one rank-check SERP call. With redirects resolved and
// asynchronous AI Overviews loaded, DataForSEO answers within its own 260 s
// limit; waiting longer than that (the client's 5 min maximum) means a paid
// call is never cut off before its answer, which would leave its charge
// unknown. Checks run in background jobs, so no browser request waits.
const SerpTimeout = 5 * time.Minute

const (
	serpLivePath = "/v3/serp/google/organic/live/advanced"
	// noResultsStatus is "No Search Results" (40102): a billed, valid empty SERP,
	// common for new or obscure keywords. It means "not ranking", not a failure.
	// 40501 is "Invalid Field" (our own bad request) and must not be treated as
	// an empty result.
	noResultsStatus = 40102
)

// DataForSEOSerp implements SerpProvider on the shared DataForSEO client, which
// also records each call's cost against the organization.
type DataForSEOSerp struct{ Client *dataforseo.Client }

// CheckLive asks Google for the keyword at the config's depth. DataForSEO
// rejects stop_crawl_on_match for Google (40501, since Dec 2026), so the whole
// depth is crawled, which is what EstimateCheck already charges.
func (p DataForSEOSerp) CheckLive(ctx context.Context, organizationID string, req CheckRequest) (CheckResult, error) {
	if req.Depth < 10 || req.Depth > 100 || req.Depth%10 != 0 {
		return CheckResult{}, fmt.Errorf("rank check depth %d is not a provider depth", req.Depth)
	}
	task := map[string]any{
		"keyword":       dataforseo.EscapeKeyword(req.Keyword),
		"language_code": req.LanguageCode,
		"device":        req.Device,
		"os":            map[string]string{"desktop": "windows", "mobile": "android"}[req.Device],
		"depth":         req.Depth,
		// Without it an overview Google loads after the page has no
		// sources; the extra is refunded when it was not asynchronous.
		"load_async_ai_overview": true,
		// Google serves many results and AI Overview sources as
		// google.com/goto redirects; resolving them names the real site.
		// No extra charge; up to 40 s slower.
		"resolve_goto_urls": true,
		// DataForSEO turns this on by default since 21 Dec 2026 and bills one
		// more SERP page for it. Off, so the check costs what was shown.
		"resolve_poisoned_results": false,
	}
	if req.LocationName != nil && *req.LocationName != "" {
		task["location_name"] = *req.LocationName
	} else {
		task["location_code"] = req.LocationCode
	}
	body, err := json.Marshal([]map[string]any{task})
	if err != nil {
		return CheckResult{}, fmt.Errorf("encode rank check request: %w", err)
	}
	// Not retry-safe: a repeated billed call would be charged twice.
	response, err := p.Client.Do(ctx, organizationID, spend.RankTracking, http.MethodPost, serpLivePath, body, false)
	if err != nil {
		return CheckResult{}, fmt.Errorf("DataForSEO %s: %w", serpLivePath, err)
	}
	results, err := dataforseo.Results(response)
	if taskErr, ok := errors.AsType[*dataforseo.TaskError](err); ok && taskErr.StatusCode == noResultsStatus {
		return CheckResult{SerpFeatures: []string{}}, nil
	}
	if err != nil {
		return CheckResult{}, fmt.Errorf("DataForSEO %s: %w", serpLivePath, err)
	}
	return parseSerp(results, req.TargetDomain)
}

func derefStr(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func parseSerp(results []json.RawMessage, targetDomain string) (CheckResult, error) {
	out := CheckResult{SerpFeatures: []string{}}
	if len(results) == 0 {
		return out, nil
	}
	var result struct {
		Items []struct {
			Type         string     `json:"type"`
			RankGroup    *int       `json:"rank_group"`
			RankAbsolute *int       `json:"rank_absolute"`
			Domain       *string    `json:"domain"`
			URL          *string    `json:"url"`
			Title        *string    `json:"title"`
			Rating       *mapRating `json:"rating"`
			Breadcrumb   *string    `json:"breadcrumb"`
			// Async marks an AI Overview Google loads after the page; without
			// load_async_ai_overview (an extra charge) it has no content.
			Async bool `json:"asynchronous_ai_overview"`
			// References sit on the AI Overview itself and on its elements.
			// Other features nest strings or other shapes under "items", so
			// this is decoded only for the AI Overview.
			References []aiReference   `json:"references"`
			Items      json.RawMessage `json:"items"`
		} `json:"items"`
	}
	if err := json.Unmarshal(results[0], &result); err != nil {
		return CheckResult{}, fmt.Errorf("decode SERP result: %w", err)
	}
	target := strings.ToLower(targetDomain)
	seen, matched := map[string]bool{}, false
	// The overview is read after the loop: a Maps card it cites is matched
	// against the Maps pack, which can come later in the items.
	var overviewRefs []aiReference
	overviewSeen := false
	for _, item := range result.Items {
		if item.Type != "" && !seen[item.Type] {
			seen[item.Type] = true
			out.SerpFeatures = append(out.SerpFeatures, item.Type)
		}
		domain, resultURL := resultSite(derefStr(item.Domain), derefStr(item.URL), derefStr(item.Breadcrumb))
		// Keep the top organic results (including the target) so the paid crawl
		// is not thrown away; capped at 20.
		if item.Type == "organic" && len(out.Competitors) < 20 {
			rank := 0
			if item.RankGroup != nil {
				rank = *item.RankGroup
			} else if item.RankAbsolute != nil {
				rank = *item.RankAbsolute
			}
			out.Competitors = append(out.Competitors, CompetitorResult{
				Rank: rank, URL: resultURL, Domain: domain, Title: derefStr(item.Title),
			})
		}
		if item.Type == "local_pack" {
			addMapPackItem(&out, target, item.RankGroup, item.RankAbsolute, domain, derefStr(item.Title), item.Rating)
			continue
		}
		if item.Type == "ai_overview" {
			refs := aiReferences(item.References, item.Items)
			// An unloaded async overview says nothing about citations: leave it
			// unknown rather than report "not cited".
			if !overviewSeen && (!item.Async || len(refs) > 0) {
				overviewSeen, overviewRefs = true, refs
			}
			continue
		}
		if matched || item.Type != "organic" || domain == "" || !isTarget(domain, target) {
			continue
		}
		// rank_group counts organic results only, which is what people mean by
		// "my ranking"; rank_absolute also counts local packs, PAA and AI boxes.
		matched = true
		out.Position = item.RankGroup
		if resultURL != "" {
			out.URL = &resultURL
		}
		if out.Position == nil {
			out.Position = item.RankAbsolute
		}
	}
	if overviewSeen {
		listing := "" // MapPack.Title is set only when the target is in the pack
		if out.MapPack != nil {
			listing = out.MapPack.Title
		}
		out.AIOverview = aiOverviewOf(overviewRefs, target, listing)
	}
	return out, nil
}

type mapRating struct {
	Value      *float64 `json:"value"`
	VotesCount *int     `json:"votes_count"`
}

// addMapPackItem records one local_pack item. The pack exists as soon as one
// item is seen; the target's position is the rank of the first item whose
// domain is the target (businesses without a website never match).
func addMapPackItem(out *CheckResult, target string, rankGroup, rankAbsolute *int, domain, title string, rating *mapRating) {
	if out.MapPack == nil {
		out.MapPack = &MapPack{Entries: []MapPackEntry{}}
	}
	rank := 0
	if rankGroup != nil {
		rank = *rankGroup
	} else if rankAbsolute != nil {
		rank = *rankAbsolute
	}
	var value *float64
	var votes *int
	if rating != nil {
		value, votes = rating.Value, rating.VotesCount
	}
	if out.MapPack.Position == nil && domain != "" && isTarget(domain, target) {
		out.MapPack.Position, out.MapPack.Title = &rank, title
		out.MapPack.Rating, out.MapPack.Reviews = value, votes
	}
	if len(out.MapPack.Entries) < maxMapPackEntries {
		out.MapPack.Entries = append(out.MapPack.Entries, MapPackEntry{Rank: rank, Title: title, Domain: domain, Rating: value, Reviews: votes})
	}
}

// resultSite returns the site a result belongs to. Google sometimes serves
// results (mostly mobile) as google.com/goto redirects; the provider then
// reports google.com as the domain, and the real site is only in the
// breadcrumb Google shows. Checks ask DataForSEO to resolve the redirects
// (resolve_goto_urls), so this is the fallback for any left unresolved. A
// breadcrumb that is not a site ("16.6K+ followers" on Instagram) is ignored.
func resultSite(domain, rawURL, breadcrumb string) (string, string) {
	if !isGoogleRedirect(rawURL) {
		return domain, rawURL
	}
	// "https://www.example.com › blog › post": the first part is the site.
	first, _, _ := strings.Cut(strings.TrimSpace(breadcrumb), " ")
	if !looksLikeSite(first) {
		return domain, rawURL
	}
	if first != "" && !strings.Contains(first, "://") {
		first = "https://" + first
	}
	u, err := url.Parse(first)
	if err != nil || u.Hostname() == "" || !strings.Contains(u.Hostname(), ".") {
		return domain, rawURL
	}
	return strings.ToLower(u.Hostname()), first
}

// looksLikeSite accepts "https://host…" or a bare "host.tld", where the host
// is letters, digits, dots and hyphens and the last label is letters only or
// a punycode TLD ("xn--p1ai").
func looksLikeSite(s string) bool {
	host := strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if label == "" {
			return false
		}
		for _, r := range label {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' {
				return false
			}
		}
	}
	tld := strings.ToLower(labels[len(labels)-1])
	if strings.HasPrefix(tld, "xn--") && len(tld) > 4 {
		return true
	}
	for _, r := range tld {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func isGoogleRedirect(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return strings.HasPrefix(host, "google.") && u.Path == "/goto"
}

type aiReference struct {
	Domain *string `json:"domain"`
	URL    *string `json:"url"`
	Title  *string `json:"title"`
	Source *string `json:"source"`
}

// aiReferences joins the overview's own references with its elements' and,
// for expanded elements, their components'. An element list in an unexpected
// shape is skipped, not a failed rank check.
func aiReferences(own []aiReference, elements json.RawMessage) []aiReference {
	var items []struct {
		References []aiReference `json:"references"`
		Components []struct {
			References []aiReference `json:"references"`
		} `json:"components"`
	}
	if len(elements) > 0 && json.Unmarshal(elements, &items) == nil {
		for _, element := range items {
			own = append(own, element.References...)
			for _, component := range element.Components {
				own = append(own, component.References...)
			}
		}
	}
	return own
}

// aiOverviewOf keeps the distinct cited pages, in Google's order, and whether
// any of them is the target. The target counts as cited even past the stored
// sources cap.
//
// Google often hands sources over as its own links: google.com/goto
// redirects (the real site is hidden) and Google Maps cards. A redirect left
// unresolved cannot say who is cited; when the target is not among the
// readable sources and one was, the citation is unknown (nil), never "not
// cited". A Maps card named like the target's Maps pack entry (listing) is a
// citation of its listing; other Maps cards name businesses, not sites, and
// are left out.
func aiOverviewOf(refs []aiReference, target, listing string) *AIOverview {
	out := &AIOverview{Sources: []AIOverviewSource{}}
	seen := map[string]bool{}
	unresolved := false
	for _, ref := range refs {
		url, domain := derefStr(ref.URL), derefStr(ref.Domain)
		if url == "" || seen[url] {
			continue
		}
		seen[url] = true
		title := derefStr(ref.Title)
		if title == "" {
			title = derefStr(ref.Source)
		}
		if isGoogleRedirect(url) {
			unresolved = true
			continue
		}
		if isGoogleHosted(url) {
			if !out.Cited && listing != "" && strings.EqualFold(strings.TrimSpace(title), strings.TrimSpace(listing)) {
				out.Cited, out.CitedURL, out.CitedListing = true, url, true
			}
			continue
		}
		if !out.Cited && isTarget(domain, target) {
			out.Cited, out.CitedURL = true, url
		}
		if len(out.Sources) < maxAIOverviewSources {
			out.Sources = append(out.Sources, AIOverviewSource{Domain: domain, URL: url, Title: title})
		}
	}
	if !out.Cited && unresolved {
		return nil
	}
	return out
}

// isGoogleHosted reports a link on a Google host (a redirect or a Maps card),
// which names no site.
func isGoogleHosted(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	return strings.HasPrefix(host, "google.")
}

// isTarget says whether a result's domain is the tracked domain or one of its
// subdomains. target must already be lower case.
func isTarget(domain, target string) bool {
	domain = strings.ToLower(domain)
	return domain == target || strings.HasSuffix(domain, "."+target)
}
