package gsc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

const (
	// maxInspectURLs is how many addresses one click may check.
	maxInspectURLs = 10
	// dailyInspectionLimit is Uplumo's own stop per property and UTC day.
	// Google allows 2,000 URL Inspection calls a day per property; the gap
	// leaves room for the MCP tool and for Search Console's own use.
	dailyInspectionLimit = 1800
	inspectionCacheTTL   = 24 * time.Hour
	inspectionCallLimit  = 30 * time.Second
)

var errInspectionQuota = reportError{status: http.StatusTooManyRequests, code: "gsc_inspection_quota", message: "You have used today's 1,800 Google checks for this property. They reset at midnight UTC."}

// InspectionSummary is the part of Google's URL Inspection answer the screen
// uses. The words are Google's own; Uplumo does not rename them.
type InspectionSummary struct {
	Verdict              string `json:"verdict"`
	CoverageState        string `json:"coverageState"`
	LastCrawlTime        string `json:"lastCrawlTime"`
	GoogleCanonical      string `json:"googleCanonical"`
	UserCanonical        string `json:"userCanonical"`
	RobotsTxtState       string `json:"robotsTxtState"`
	IndexingState        string `json:"indexingState"`
	PageFetchState       string `json:"pageFetchState"`
	MobileUsability      string `json:"mobileUsability"`
	RichResults          string `json:"richResults"`
	InspectionResultLink string `json:"inspectionResultLink"`
	// InspectedAt is when Uplumo asked Google (the result is kept 24 hours).
	InspectedAt string `json:"inspectedAt"`
}

// InspectedURL is one address's check: a fresh or cached result, or why not.
type InspectedURL struct {
	URL        string             `json:"url"`
	Cached     bool               `json:"cached"`
	Inspection *InspectionSummary `json:"inspection,omitempty"`
	Error      string             `json:"error,omitempty"`
}

// InspectOutput is the answer of one "Check with Google" click.
type InspectOutput struct {
	SiteURL              string         `json:"siteUrl"`
	Results              []InspectedURL `json:"results"`
	InspectionsLimit     int            `json:"inspectionsLimit"`
	InspectionsRemaining int            `json:"inspectionsRemaining"`
}

func inspectionCacheKey(project, site, address string) string {
	return "gsc:inspect:v1:" + project + ":" + hashKey(site, address)
}

func summarizeInspection(raw map[string]any, now time.Time) (InspectionSummary, error) {
	encoded, err := json.Marshal(raw)
	if err != nil {
		return InspectionSummary{}, fmt.Errorf("encode inspection result: %w", err)
	}
	var parsed struct {
		InspectionResultLink string `json:"inspectionResultLink"`
		IndexStatusResult    struct {
			Verdict         string `json:"verdict"`
			CoverageState   string `json:"coverageState"`
			RobotsTxtState  string `json:"robotsTxtState"`
			IndexingState   string `json:"indexingState"`
			LastCrawlTime   string `json:"lastCrawlTime"`
			PageFetchState  string `json:"pageFetchState"`
			GoogleCanonical string `json:"googleCanonical"`
			UserCanonical   string `json:"userCanonical"`
		} `json:"indexStatusResult"`
		MobileUsabilityResult struct {
			Verdict string `json:"verdict"`
		} `json:"mobileUsabilityResult"`
		RichResultsResult struct {
			Verdict string `json:"verdict"`
		} `json:"richResultsResult"`
	}
	if err := json.Unmarshal(encoded, &parsed); err != nil {
		return InspectionSummary{}, fmt.Errorf("read inspection result: %w", err)
	}
	status := parsed.IndexStatusResult
	return InspectionSummary{
		Verdict: status.Verdict, CoverageState: status.CoverageState, LastCrawlTime: status.LastCrawlTime,
		GoogleCanonical: status.GoogleCanonical, UserCanonical: status.UserCanonical,
		RobotsTxtState: status.RobotsTxtState, IndexingState: status.IndexingState, PageFetchState: status.PageFetchState,
		MobileUsability: parsed.MobileUsabilityResult.Verdict, RichResults: parsed.RichResultsResult.Verdict,
		InspectionResultLink: parsed.InspectionResultLink, InspectedAt: now.UTC().Format(time.RFC3339),
	}, nil
}

// InspectIndexing asks Google about up to 10 addresses, only when the user
// clicks. Each address not checked in the last 24 hours costs exactly one URL
// Inspection call (free, but Google allows 2,000 a day per property, so
// Uplumo stops at 1,800). Cached addresses cost nothing, and identical
// concurrent requests share one call per address.
func (s *Service) InspectIndexing(ctx context.Context, org, project string, urls []string) (InspectOutput, error) {
	if len(urls) < 1 || len(urls) > maxInspectURLs {
		return InspectOutput{}, validationError("Choose 1 to 10 pages to check.")
	}
	unique := make([]string, 0, len(urls))
	for _, address := range urls {
		if _, ok := parseHTTP(address); !ok {
			return InspectOutput{}, validationError("Each page must be an absolute http or https address.")
		}
		if !slices.Contains(unique, address) {
			unique = append(unique, address)
		}
	}
	if s.Cache == nil {
		return InspectOutput{}, reportError{status: http.StatusServiceUnavailable, code: "gsc_unavailable", message: "Search Console checks are not set up on this server."}
	}
	connection, client, err := s.client(ctx, org, project)
	if err != nil {
		return InspectOutput{}, err
	}
	inspector, ok := client.(urlInspector)
	if !ok {
		return InspectOutput{}, errors.New("search console inspection is not configured")
	}
	match, ok := newPropertyMatcher(connection.SiteURL)
	if !ok {
		return InspectOutput{}, errors.New("search console property is not a site address")
	}
	for _, address := range unique {
		if !match.Covers(address) {
			return InspectOutput{}, validationError("Every page must belong to the connected Search Console property.")
		}
	}

	results := make([]InspectedURL, len(unique))
	failures := make([]error, len(unique))
	var wg sync.WaitGroup
	for i, address := range unique {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], failures[i] = s.inspectOne(ctx, project, connection.SiteURL, address, inspector)
		}()
	}
	wg.Wait()

	refused, answered := false, false
	for i, failure := range failures {
		switch {
		case failure == nil:
			answered = true
		case errors.Is(failure, google.ErrTemporarilyUnavailable):
			return InspectOutput{}, mapProviderError(failure)
		case isGrantFailure(failure):
			return InspectOutput{}, mapProviderError(failure)
		case errors.Is(failure, errInspectionQuota):
			refused = true
			results[i].Error = errInspectionQuota.message
		default:
			results[i].Error = "Google could not check this page. Try again later."
			if _, message, ok := PublicError(mapProviderError(failure)); ok {
				results[i].Error = message
			}
		}
	}
	if refused && !answered {
		return InspectOutput{}, errInspectionQuota
	}
	out := InspectOutput{SiteURL: connection.SiteURL, Results: results, InspectionsLimit: dailyInspectionLimit, InspectionsRemaining: dailyInspectionLimit}
	if used, err := s.inspectionsUsed(ctx, connection.SiteURL); err == nil {
		out.InspectionsRemaining = max(0, dailyInspectionLimit-int(used))
	}
	return out, nil
}

type inspectFlight struct {
	summary InspectionSummary
	cached  bool
}

func (s *Service) inspectOne(ctx context.Context, project, site, address string, inspector urlInspector) (InspectedURL, error) {
	key := inspectionCacheKey(project, site, address)
	if summary, ok := s.cachedInspection(ctx, key); ok {
		return InspectedURL{URL: address, Cached: true, Inspection: &summary}, nil
	}
	value, err, _ := s.inspectFlights.Do(key, func() (any, error) {
		// Another request may have finished this address while we queued.
		if summary, ok := s.cachedInspection(ctx, key); ok {
			return inspectFlight{summary: summary, cached: true}, nil
		}
		quotaKey := inspectionQuotaKey(site, s.now())
		used, err := s.Cache.Incr(ctx, quotaKey, 1, 48*time.Hour)
		if err != nil {
			return nil, err
		}
		if used > dailyInspectionLimit {
			_, _ = s.Cache.Incr(context.WithoutCancel(ctx), quotaKey, -1, 48*time.Hour)
			return nil, errInspectionQuota
		}
		// The call is already counted, so it finishes even if this browser leaves.
		work, cancel := context.WithTimeout(context.WithoutCancel(ctx), inspectionCallLimit)
		defer cancel()
		raw, err := inspector.InspectURL(work, site, address, "")
		if err != nil {
			// An open breaker sent nothing to Google, so it must not use up the day's allowance.
			if errors.Is(err, google.ErrTemporarilyUnavailable) {
				_, _ = s.Cache.Incr(context.WithoutCancel(ctx), quotaKey, -1, 48*time.Hour)
			}
			return nil, err
		}
		summary, err := summarizeInspection(raw, s.now())
		if err != nil {
			return nil, err
		}
		if encoded, err := json.Marshal(summary); err == nil {
			_ = s.Cache.Set(context.WithoutCancel(ctx), key, encoded, inspectionCacheTTL)
		}
		return inspectFlight{summary: summary}, nil
	})
	if err != nil {
		return InspectedURL{URL: address}, err
	}
	flight := value.(inspectFlight)
	summary := flight.summary
	return InspectedURL{URL: address, Cached: flight.cached, Inspection: &summary}, nil
}

func (s *Service) cachedInspection(ctx context.Context, key string) (InspectionSummary, bool) {
	raw, ok, err := s.Cache.Get(ctx, key)
	if err != nil || !ok {
		return InspectionSummary{}, false
	}
	var summary InspectionSummary
	if json.Unmarshal(raw, &summary) != nil {
		return InspectionSummary{}, false
	}
	return summary, true
}
