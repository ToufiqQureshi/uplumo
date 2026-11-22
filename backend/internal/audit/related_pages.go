package audit

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	relatedPageLimit   = 6
	relatedPageTimeout = 5 * time.Second
)

type relatedPage struct {
	page     CrawledPageResult
	analysis *PageAnalysis
}

type relatedTarget struct {
	address, source, anchor string
	fromLink                bool
}

func (c *PageChecker) relatedChecks(ctx context.Context, snap PageSnapshot) ([]PageCheck, []PageSnapshot) {
	if !snap.robotsKnown() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, relatedPageTimeout)
	defer cancel()
	rules := parseRobotsTxt(snap.Origin, snap.Robots)

	source := relatedPage{snap.Page, &snap.Analysis}
	targets := make([]relatedTarget, 0, relatedPageLimit)
	queued := make(map[string]int)
	enqueue := func(raw string, target relatedTarget) {
		address, ok := normalizeURL(raw, target.source)
		if !ok || address == snap.URL || len(address) > 2048 {
			return
		}
		parsed, err := url.Parse(address)
		if err != nil || parsed.User != nil || parsed.RawQuery != "" ||
			parsed.Scheme+"://"+parsed.Host != snap.Origin || !rules.IsAllowed(address) {
			return
		}
		if existing, ok := queued[address]; ok {
			if target.fromLink && !targets[existing].fromLink {
				target.address = address
				targets[existing] = target
			}
			return
		}
		if len(targets) >= relatedPageLimit {
			return
		}
		queued[address] = len(targets)
		target.address = address
		targets = append(targets, target)
	}

	pages := map[string]relatedPage{snap.URL: source}
	ordered := []relatedPage{source}
	var findings []PageCheck
	var sampled []PageSnapshot
	attempted := 0
	// Reserve the first request for the submitted page's declared canonical.
	if canonical := declaredCanonical(source); canonical != "" {
		enqueue(canonical, relatedTarget{source: snap.URL})
	}
	addLinks := func(page relatedPage) {
		links := make(map[string]PageLink, len(page.page.Links))
		for _, link := range page.page.Links {
			if link.IsInternal && !link.IsNofollow {
				links[link.TargetURL] = link
			}
		}
		add := func(link PageLink) {
			enqueue(link.TargetURL, relatedTarget{source: page.page.URL, anchor: link.Anchor, fromLink: true})
		}
		// Prefer links in the page content, then use navigation for sites
		// that expose their destinations mainly through menus.
		for _, address := range page.page.AI.TopicLinks {
			if len(targets) >= relatedPageLimit-2 {
				return
			}
			if link, ok := links[address]; ok {
				add(link)
			}
		}
		for _, link := range page.page.Links {
			if len(targets) >= relatedPageLimit-2 {
				break
			}
			if _, ok := links[link.TargetURL]; ok {
				add(link)
			}
		}
	}
	addLinks(source)

	for i := 0; i < len(targets) && ctx.Err() == nil; i++ {
		target := targets[i]
		validated, err := c.guard.NormalizeAndValidateStartURL(ctx, target.address)
		if err != nil || validated != target.address {
			continue
		}
		attempted++
		result, analysis := c.crawler.fetchAnalyzed(ctx, target.address)
		pages[target.address] = relatedPage{result.CrawledPageResult, analysis}
		pageSnap := PageSnapshot{
			URL: target.address, CheckedAt: snap.CheckedAt, StatusCode: result.StatusCode,
			ResponseMs: result.ResponseTimeMs, Origin: snap.Origin,
			Robots: snap.Robots, RobotsStatus: snap.RobotsStatus,
			Page: result.CrawledPageResult, HTMLBytes: result.HTMLBytesRead,
			Problem: unreachable(result), sampledPage: true,
		}
		if result.StatusCode == http.StatusOK && result.FetchClass == FetchOK && analysis != nil {
			pageSnap.Reachable = true
			pageSnap.Analysis = *analysis
			pageSnap.Problem = ""
		} else if pageSnap.Problem == "" {
			pageSnap.Problem = "The checker did not receive a successful HTML response for this URL."
		}
		sampled = append(sampled, pageSnap)
		if result.StatusCode >= 300 && result.StatusCode < 400 && result.RedirectURL != "" {
			target.source = result.URL
			target.fromLink = false
			enqueue(result.RedirectURL, target)
		}
		if result.StatusCode == http.StatusOK && result.FetchClass == FetchOK && analysis != nil {
			page := pages[target.address]
			ordered = append(ordered, page)
			if canonical := declaredCanonical(page); canonical != "" {
				enqueue(canonical, relatedTarget{source: target.address})
			}
			addLinks(page)
		}
	}

	coverage := newCheck("related-coverage", seoCrawl, sevLow, "Related page sample", "The audit uses a bounded sample of same-origin links and canonical targets.")
	coverage.set(CheckInfo, fmt.Sprintf("Requested %d related URLs and retrieved %d comparable HTML pages alongside the submitted URL.", attempted, len(ordered)-1), "")
	findings = append(findings, coverage)
	for _, page := range ordered {
		from := page.page.URL
		if page.page.JavaScriptShell {
			check := newCheck("related-app-shell", seoCrawl, sevLow, "Initial HTML resembles an app shell", "Content loaded by JavaScript may be absent in the initial response.")
			check.set(CheckInfo, fmt.Sprintf("%s returned an app container and scripts with %d words in the initial HTML. Rendered content was not measured.", from, page.page.WordCount), "")
			findings = append(findings, check)
		}
		to := declaredCanonical(page)
		if target, ok := pages[to]; ok && to != from {
			switch {
			case target.page.StatusCode == 404 || target.page.StatusCode == 410:
				findings = append(findings, relatedIssue("canonical-target-error", "Canonical target unavailable", fmt.Sprintf("%s declares %s, which returned HTTP %d.", from, to, target.page.StatusCode), "Point the canonical to an accessible preferred page."))
			case target.page.StatusCode == 200 && target.analysis != nil && target.analysis.googleDirectives.noIndex:
				findings = append(findings, relatedIssue("canonical-target-noindex", "Canonical target sends noindex", from+" declares "+to+", which sends noindex to Googlebot.", "Align the canonical with the URL you want indexed."))
			case from < to && target.page.StatusCode == 200 && declaredCanonical(target) == from:
				findings = append(findings, relatedIssue("canonical-cycle", "Reciprocal canonicals", from+" and "+to+" declare each other canonical.", "Choose one preferred URL and point both declarations to it."))
			}
		}
	}
	for _, target := range targets {
		if !target.fromLink {
			continue
		}
		first := pages[target.address].page
		if first.StatusCode == http.StatusNotFound || first.StatusCode == http.StatusGone {
			findings = append(findings, relatedIssue("broken-link", "Broken internal link",
				fmt.Sprintf("%s links to %s (%q), which returned HTTP %d.", target.source, target.address, target.anchor, first.StatusCode),
				"Update the link to the correct destination or remove it."))
		}
		second := pages[normalizedCanonical(first.RedirectURL, target.address)].page
		if first.StatusCode >= 300 && first.StatusCode < 400 && first.RedirectURL != "" &&
			second.StatusCode >= 300 && second.StatusCode < 400 && second.RedirectURL != "" {
			findings = append(findings, relatedIssue("redirect-chain", "Internal link starts a redirect chain",
				fmt.Sprintf("%s links to %s, which redirects to %s, then to %s.", target.source, target.address, second.URL, second.RedirectURL),
				"Verify the final destination and update the source link to point directly to it."))
		}
	}
	findings = append(findings, duplicateContentChecks(ordered)...)
	return append(findings, offerConflictChecks(ordered)...), sampled
}

func declaredCanonical(page relatedPage) string {
	html := normalizedCanonical(page.page.CanonicalURL, page.page.URL)
	header := normalizedCanonical(page.page.HeaderCanonicalURL, page.page.URL)
	if html != "" && header != "" && html != header {
		return ""
	}
	return firstNonEmpty(html, header)
}

func relatedIssue(id, title, evidence, fix string) PageCheck {
	check := newCheck(id, seoCrawl, sevLow, title, "This finding comes from URLs in the audit sample.")
	check.set(CheckWarn, evidence, fix)
	// Multiple verified sample findings must not swamp the submitted URL's score.
	check.Weight = 0
	return check
}

func duplicateContentChecks(pages []relatedPage) []PageCheck {
	var checks []PageCheck
	type content struct {
		shingles                map[string]bool
		url, canonical, excerpt string
		normalized              string
	}
	var sampled []content
	for _, page := range pages {
		if page.analysis == nil || page.analysis.googleDirectives.noIndex {
			continue
		}
		words := strings.FieldsFunc(strings.ToLower(page.analysis.mainText), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r)
		})
		if len(words) < 40 {
			continue
		}
		shingles := make(map[string]bool)
		for i := 0; i+4 <= len(words); i++ {
			shingles[strings.Join(words[i:i+4], " ")] = true
		}
		if len(shingles) < 20 {
			continue
		}
		canonical := firstNonEmpty(declaredCanonical(page), page.page.URL)
		excerpt := truncateChars(page.analysis.mainText, 120)
		normalized := strings.Join(words, " ")
		for _, other := range sampled {
			if canonical == other.canonical {
				continue
			}
			overlap := 0
			for key := range shingles {
				if other.shingles[key] {
					overlap++
				}
			}
			percent := 100 * overlap / (len(shingles) + len(other.shingles) - overlap)
			if percent >= 85 {
				title := "Similar primary text"
				evidence := fmt.Sprintf("%s and %s share %d%% of their unique four-word phrases. Extracts: %q and %q.", other.url, page.page.URL, percent, other.excerpt, excerpt)
				if normalized == other.normalized {
					title = "Duplicate primary text"
					evidence = fmt.Sprintf("%s and %s have identical normalized text in the sampled content. Shared extract %q.", other.url, page.page.URL, excerpt)
				}
				checks = append(checks, relatedIssue("similar-content", title, evidence,
					"If these pages serve the same purpose, choose a preferred URL. If they serve different purposes, make the main content distinct."))
				break
			}
		}
		sampled = append(sampled, content{shingles, page.page.URL, canonical, excerpt, normalized})
	}
	return checks
}
