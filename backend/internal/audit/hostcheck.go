package audit

import (
	"context"
	"net/url"
	"strings"
	"sync"
)

// probeSiteHosts asks the two copies of the home page a site should redirect:
// the other host (www or not) and, for an HTTPS site, plain HTTP. When either
// answers with the page itself instead of a redirect, search engines see two
// sites with the same pages, and every page of one looks like a duplicate of
// the other. This is reported once, as the cause, instead of as dozens of
// duplicate titles and pages. Two free requests per audit; a host that does
// not exist or does not answer is not a problem.
func probeSiteHosts(ctx context.Context, fetch func(context.Context, string) CrawlResult, startURL string) []DetectedIssue {
	start, err := url.Parse(startURL)
	if err != nil || start.Hostname() == "" || isIPHost(start.Hostname()) {
		return nil
	}
	graph := newSiteGraph(startURL)
	other := *start
	other.Host = strings.Replace(start.Host, start.Hostname(), graph.otherHost, 1)
	other.Path, other.RawQuery = "/", ""

	type probe struct {
		issueType IssueType
		url       string
	}
	probes := []probe{{IssueHostNotRedirected, other.String()}}
	if start.Scheme == "https" && start.Port() == "" {
		plain := *start
		plain.Scheme = "http"
		plain.Path, plain.RawQuery = "/", ""
		probes = append(probes, probe{IssueHTTPNotRedirected, plain.String()})
	}

	results := make([]CrawlResult, len(probes))
	var wait sync.WaitGroup
	for i, item := range probes {
		wait.Go(func() { results[i] = fetch(ctx, item.url) })
	}
	wait.Wait()

	issues := []DetectedIssue{}
	for i, item := range probes {
		result := results[i]
		if result.FetchClass != FetchOK || result.StatusCode < 200 || result.StatusCode >= 300 || !result.IsHTML {
			continue
		}
		issues = append(issues, DetectedIssue{IssueType: item.issueType, PageURL: startURL, Details: map[string]any{
			"siteWide": true, "url": item.url, "statusCode": result.StatusCode, "shouldRedirectTo": startURL,
		}})
	}
	return issues
}

func isIPHost(host string) bool {
	return strings.Trim(host, "0123456789.") == "" || strings.Contains(host, ":")
}
