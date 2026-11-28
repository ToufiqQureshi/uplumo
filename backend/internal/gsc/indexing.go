package gsc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	indexingCacheTTL = time.Hour
	// indexingRowLimit is the most one Search Analytics read returns.
	indexingRowLimit = maxReportRowLimit
)

// IndexingURL is one address from the customer's sitemaps and whether Google
// showed it in search results in the window. It is a sitemap-versus-search
// comparison, not Google's Page indexing report (which has no API).
type IndexingURL struct {
	URL         string  `json:"url"`
	Seen        bool    `json:"seenInGoogle"`
	Impressions float64 `json:"impressions"`
	Clicks      float64 `json:"clicks"`
	// Inspection is the cached answer of an earlier "Check with Google".
	Inspection *InspectionSummary `json:"inspection,omitempty"`
}

// IndexingCounts are the numbers for the summary line.
type IndexingCounts struct {
	InSitemap int `json:"inSitemap"`
	Seen      int `json:"seen"`
	NotSeen   int `json:"notSeen"`
}

// IndexingReport answers the Indexing tab.
type IndexingReport struct {
	SiteURL   string `json:"siteUrl"`
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	// SitemapsSubmitted is how many sitemap entries Google lists for the property.
	SitemapsSubmitted int            `json:"sitemapsSubmitted"`
	Sitemaps          []SitemapRead  `json:"sitemaps"`
	Counts            IndexingCounts `json:"counts"`
	URLs              []IndexingURL  `json:"urls"`
	// Truncation flags: the screen says when a number is not the whole story.
	SitemapsTruncated  bool `json:"sitemapsTruncated"`
	URLsTruncated      bool `json:"urlsTruncated"`
	AnalyticsTruncated bool `json:"analyticsTruncated"`
	// Daily "Check with Google" allowance for this property.
	InspectionsLimit     int `json:"inspectionsLimit"`
	InspectionsRemaining int `json:"inspectionsRemaining"`
}

func hashKey(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return hex.EncodeToString(sum[:])
}

func indexingCacheKey(project, site string) string {
	return "gsc:indexing:v1:" + project + ":" + hashKey(site)
}

// GetIndexing lists the sitemap addresses and marks which of them Google showed
// in the last 3 months. Free reads: the sitemap list (1), the customer's own
// sitemap files, and one Search Analytics read (none without a sitemap). The
// whole answer is cached for an hour per project; cached inspection results
// are added on every call without asking Google.
func (s *Service) GetIndexing(ctx context.Context, org, project string) (IndexingReport, error) {
	connection, _, err := s.client(ctx, org, project)
	if err != nil {
		return IndexingReport{}, err
	}
	key := indexingCacheKey(project, connection.SiteURL)
	report, ok := s.cachedIndexing(ctx, key)
	if !ok {
		shared, buildErr, _ := s.indexingFlights.Do(key, func() (any, error) {
			if again, hit := s.cachedIndexing(ctx, key); hit {
				return again, nil
			}
			work, cancel := context.WithTimeout(context.WithoutCancel(ctx), 90*time.Second)
			defer cancel()
			built, err := s.buildIndexing(work, org, project)
			if err != nil {
				return IndexingReport{}, err
			}
			if len(built.URLs) > 0 || len(built.Sitemaps) == 0 {
				s.storeIndexing(ctx, key, built)
			}
			return built, nil
		})
		if buildErr != nil {
			return IndexingReport{}, buildErr
		}
		report = shared.(IndexingReport)
	}
	// The cached copy is shared by every caller; work on our own slice.
	report.URLs = slices.Clone(report.URLs)
	s.attachInspections(ctx, project, &report)
	return report, nil
}

func (s *Service) cachedIndexing(ctx context.Context, key string) (IndexingReport, bool) {
	if s.Cache == nil {
		return IndexingReport{}, false
	}
	raw, ok, err := s.Cache.Get(ctx, key)
	if err != nil || !ok {
		return IndexingReport{}, false
	}
	var report IndexingReport
	if json.Unmarshal(raw, &report) != nil {
		return IndexingReport{}, false
	}
	return report, true
}

func (s *Service) storeIndexing(ctx context.Context, key string, report IndexingReport) {
	if s.Cache == nil {
		return
	}
	raw, err := json.Marshal(report)
	if err != nil {
		return
	}
	// The cache only saves reads; a failed write costs a repeat read later.
	_ = s.Cache.Set(context.WithoutCancel(ctx), key, raw, indexingCacheTTL)
}

func (s *Service) buildIndexing(ctx context.Context, org, project string) (IndexingReport, error) {
	connection, client, err := s.client(ctx, org, project)
	if err != nil {
		return IndexingReport{}, mapProviderError(err)
	}
	lister, ok := client.(sitemapLister)
	if !ok || s.SitemapHTTP == nil {
		return IndexingReport{}, errors.New("search console indexing is unavailable")
	}
	match, ok := newPropertyMatcher(connection.SiteURL)
	if !ok {
		return IndexingReport{}, errors.New("search console property is not a site address")
	}
	listed, _, err := lister.ListSitemaps(ctx, connection.SiteURL)
	if err != nil {
		return IndexingReport{}, fmt.Errorf("read submitted sitemaps: %w", mapProviderError(err))
	}
	report := IndexingReport{SiteURL: connection.SiteURL, SitemapsSubmitted: len(listed), Sitemaps: []SitemapRead{}, URLs: []IndexingURL{}}
	if len(listed) == 0 {
		return report, nil
	}
	roots := make([]string, len(listed))
	for i, item := range listed {
		roots[i] = item.Path
	}
	fetched := sitemapFetcher{http: s.SitemapHTTP, match: match}.fetch(ctx, roots)
	report.Sitemaps = fetched.Read
	report.SitemapsTruncated = fetched.SitemapsTruncated
	report.URLsTruncated = fetched.URLsTruncated
	if len(fetched.URLs) == 0 {
		return report, nil
	}
	// Three months, not the page's own date range: a sitemap page that got no
	// impressions in a shorter window is often just quiet, not unseen.
	request, err := BuildSearchAnalyticsRequest(PerformanceInput{DateRange: last3Months, SearchType: "web"}, []string{"page"}, indexingRowLimit, 0, s.now())
	if err != nil {
		return IndexingReport{}, err
	}
	rows, err := client.QuerySearchAnalytics(ctx, connection.SiteURL, request)
	if err != nil {
		return IndexingReport{}, fmt.Errorf("read pages shown in Google: %w", mapProviderError(err))
	}
	report.StartDate, report.EndDate = request.StartDate, request.EndDate
	report.AnalyticsTruncated = len(rows) >= indexingRowLimit
	shown := make(map[string]SearchRow, len(rows))
	for _, row := range rows {
		if len(row.Keys) == 1 && row.Impressions > 0 {
			shown[joinKey(row.Keys[0])] = row
		}
	}
	for _, address := range fetched.URLs {
		row, seen := shown[joinKey(address)]
		report.URLs = append(report.URLs, IndexingURL{URL: address, Seen: seen, Impressions: row.Impressions, Clicks: row.Clicks})
		report.Counts.InSitemap++
		if seen {
			report.Counts.Seen++
		} else {
			report.Counts.NotSeen++
		}
	}
	// Not seen first (the pages to look at), then the rest by impressions.
	slices.SortStableFunc(report.URLs, func(a, b IndexingURL) int {
		switch {
		case a.Seen != b.Seen:
			if !a.Seen {
				return -1
			}
			return 1
		case a.Impressions != b.Impressions:
			if a.Impressions > b.Impressions {
				return -1
			}
			return 1
		default:
			return strings.Compare(a.URL, b.URL)
		}
	})
	return report, nil
}

// attachInspections adds cached "Check with Google" answers and the day's
// remaining allowance. It never calls Google.
func (s *Service) attachInspections(ctx context.Context, project string, report *IndexingReport) {
	report.InspectionsLimit = dailyInspectionLimit
	report.InspectionsRemaining = dailyInspectionLimit
	if s.Cache == nil {
		return
	}
	if used, err := s.inspectionsUsed(ctx, report.SiteURL); err == nil {
		report.InspectionsRemaining = max(0, dailyInspectionLimit-int(used))
	}
	if len(report.URLs) == 0 {
		return
	}
	keys := make([]string, len(report.URLs))
	for i, item := range report.URLs {
		keys[i] = inspectionCacheKey(project, report.SiteURL, item.URL)
	}
	values, err := s.Cache.MGet(ctx, keys)
	if err != nil || len(values) != len(keys) {
		return
	}
	for i, raw := range values {
		if raw == nil {
			continue
		}
		var summary InspectionSummary
		if json.Unmarshal(raw, &summary) == nil {
			report.URLs[i].Inspection = &summary
		}
	}
}

func (s *Service) inspectionsUsed(ctx context.Context, site string) (int64, error) {
	return s.Cache.Incr(ctx, inspectionQuotaKey(site, s.now()), 0, 48*time.Hour)
}

func inspectionQuotaKey(site string, now time.Time) string {
	return "gsc:inspect-quota:v1:" + hashKey(site) + ":" + now.UTC().Format("2006-01-02")
}
