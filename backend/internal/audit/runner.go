package audit

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// maxCrawlDepth bounds link-following depth.
const maxCrawlDepth = 6

// Runner executes one audit job end to end: discovery, crawl, cross-page
// checks, Lighthouse, then finalize. It is idempotent: a retry re-derives
// deterministic row ids and upserts, so a partially written audit completes
// instead of duplicating.
type Runner struct {
	repo           Store
	progress       *Progress
	guard          *Guard
	crawler        *Crawler
	lighthouse     LighthouseProvider
	fieldData      FieldDataProvider
	renderer       JavaScriptRenderer
	rendering      RenderingMeter
	externalChecks *ExternalChecks
	logger         *slog.Logger
	now            func() time.Time
	resolver       CrawlerAccessResolver
	// minCheckTime is minLighthouseCheckTime; tests shorten it.
	minCheckTime time.Duration
	// backoffFirst and backoffMax shape the pause after a 429.
	backoffFirst, backoffMax time.Duration
}

// RunnerConfig configures a Runner.
type RunnerConfig struct {
	Repository Store
	Progress   *Progress
	Guard      *Guard
	Crawler    *Crawler
	Lighthouse LighthouseProvider
	// FieldData looks up real-visitor data for each check; nil uses only
	// what PageSpeed Insights embeds.
	FieldData      FieldDataProvider
	Renderer       JavaScriptRenderer
	Rendering      RenderingMeter
	ExternalChecks *ExternalChecks
	Logger         *slog.Logger
	Now            func() time.Time
	Resolver       CrawlerAccessResolver
	// BackoffFirstDelay and BackoffMaxPause shape the pause after a 429;
	// zero uses crawlBackoffFirst and crawlBackoffMax.
	BackoffFirstDelay, BackoffMaxPause time.Duration
}

// NewRunner builds a Runner.
func NewRunner(config RunnerConfig) *Runner {
	logger := config.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := config.Now
	if now == nil {
		now = time.Now
	}
	guard := config.Guard
	if guard == nil {
		guard = NewGuard()
	}
	crawler := config.Crawler
	if crawler == nil {
		crawler = NewCrawler(CrawlerOptions{Guard: guard})
	}
	return &Runner{
		repo: config.Repository, progress: config.Progress, guard: guard, crawler: crawler,
		lighthouse: config.Lighthouse, fieldData: config.FieldData, renderer: config.Renderer,
		rendering: config.Rendering, externalChecks: config.ExternalChecks, logger: logger, now: now,
		minCheckTime: minLighthouseCheckTime,
		resolver:     config.Resolver,
		backoffFirst: cmp.Or(config.BackoffFirstDelay, crawlBackoffFirst),
		backoffMax:   cmp.Or(config.BackoffMaxPause, crawlBackoffMax),
	}
}

const (
	// auditDeadline bounds one audit's crawl and checks.
	auditDeadline = 30 * time.Minute
	// lighthouseBudget bounds the Lighthouse checks that follow, on their own
	// clock: a crawl that used its whole deadline must not leave them none.
	// 20 checks take about 10 minutes; crawl + checks stays inside the job
	// queue's 45-minute timeout.
	lighthouseBudget = 12 * time.Minute
	// minLighthouseCheckTime is the least time worth starting a check with;
	// below it the remaining checks are recorded as skipped.
	minLighthouseCheckTime = 30 * time.Second
	// persistTimeout bounds the writes that save finished work after the
	// phase's own deadline has passed.
	persistTimeout = 30 * time.Second
	// crawlBackoffFirst is the pause after a first 429 that sends no
	// Retry-After; it doubles per consecutive 429 (5 s, 10 s, 20 s).
	crawlBackoffFirst = 5 * time.Second
	// crawlBackoffMax is the longest pause the crawl sleeps through. A site
	// that asks for more ends the crawl with the rate-limit notice, because a
	// silent multi-minute wait looks like a stuck audit.
	crawlBackoffMax = 30 * time.Second
)

// Run executes the audit. A returned error means the audit failed and was
// marked failed; a nil error means it completed (possibly with partial data).
func (r *Runner) Run(ctx context.Context, job JobPayload) error {
	runCtx, cancel := context.WithTimeout(ctx, auditDeadline)
	defer cancel()

	if err := r.setPhase(runCtx, job, "discovery"); err != nil {
		return err
	}
	if err := r.run(runCtx, ctx, job); err != nil {
		r.failAudit(ctx, job, err)
		return err
	}
	return nil
}

// run performs the phases and completes the audit. ctx bounds the crawl;
// jobCtx is the job's own context, which the Lighthouse phase and completion
// run under.
func (r *Runner) run(ctx, jobCtx context.Context, job JobPayload) error {
	maxPages := job.Config.MaxPages
	if maxPages <= 0 {
		maxPages = DefaultAuditPages
	}
	origin := getOrigin(job.StartURL)
	if origin == "" {
		return ErrStartURLInvalid
	}

	phaseStart := r.now()
	access := r.resolveCrawlerAccess(ctx, job, origin)
	discoverer := discoverer{guard: r.guard, client: r.guard.NewClient(0), access: access, now: r.now}
	seedURLs, robotsText := discoverer.DiscoverURLs(ctx, origin, maxPages, access)
	robots := parseRobotsTxt(origin, robotsText)
	aiIssues := aiAccessIssues(origin, robotsText, discoverer.hasLLMsTxt(ctx, origin))
	if err := r.repo.InsertIssues(ctx, job.AuditID, aiIssues); err != nil {
		return err
	}
	r.logger.InfoContext(ctx, "audit discovery complete", "audit_id", job.AuditID, "duration_ms", r.now().Sub(phaseStart).Milliseconds())

	phaseStart = r.now()
	ai := &aiSiteSignals{}
	pagesCrawled, crawlComplete, err := r.crawl(ctx, job, origin, seedURLs, robots, maxPages, ai)
	if err != nil {
		return err
	}
	r.logger.InfoContext(ctx, "audit crawl complete", "audit_id", job.AuditID, "pages_crawled", pagesCrawled, "duration_ms", r.now().Sub(phaseStart).Milliseconds())

	// The crawl may have used its whole deadline. Optional paid rendering and
	// final checks run on the job's clock, so a full crawl is still finalized.
	ctx = jobCtx
	if err := r.setPhase(ctx, job, "finishing"); err != nil {
		return err
	}

	phaseStart = r.now()
	if job.Config.RenderJavaScript && r.renderer != nil {
		if err := r.renderJavaScriptPages(ctx, job, ai); err != nil {
			r.logger.WarnContext(ctx, "render app-shell pages for Site Audit", "audit_id", job.AuditID, "err", err)
		}
	}
	renderDuration := r.now().Sub(phaseStart).Milliseconds()

	phaseStart = r.now()
	if err := r.finalizeChecks(ctx, job); err != nil {
		return err
	}
	finalizeChecksDuration := r.now().Sub(phaseStart).Milliseconds()

	phaseStart = r.now()
	if err := r.repo.InsertIssues(ctx, job.AuditID, ai.issues(job.StartURL)); err != nil {
		return err
	}
	aiIssuesDuration := r.now().Sub(phaseStart).Milliseconds()

	if renderDuration > 0 {
		r.logger.InfoContext(ctx, "audit rendering complete", "audit_id", job.AuditID, "duration_ms", renderDuration)
	}
	r.logger.InfoContext(ctx, "audit finalizeChecks complete", "audit_id", job.AuditID, "duration_ms", finalizeChecksDuration)
	r.logger.InfoContext(ctx, "audit ai.issues complete", "audit_id", job.AuditID, "duration_ms", aiIssuesDuration)

	phaseStart = r.now()
	lighthouseCtx, cancelLighthouse := context.WithTimeout(ctx, lighthouseBudget)
	defer cancelLighthouse()
	if err := r.lighthousePhase(lighthouseCtx, job); err != nil {
		return err
	}
	r.logger.InfoContext(ctx, "audit lighthouse complete", "audit_id", job.AuditID, "duration_ms", r.now().Sub(phaseStart).Milliseconds())

	// Schedule external checks before marking audit complete, so the audit
	// doesn't appear done while checks are still queued.
	phaseStart = r.now()
	if r.externalChecks != nil {
		if err := r.externalChecks.schedule(ctx, job, ai); err != nil {
			r.logger.WarnContext(ctx, "schedule external audit checks", "audit_id", job.AuditID, "err", err)
		}
	}
	r.logger.InfoContext(ctx, "audit externalChecks.schedule complete", "audit_id", job.AuditID, "duration_ms", r.now().Sub(phaseStart).Milliseconds())

	// Mark audit as complete after all checks are scheduled
	if err := r.repo.CompleteAudit(ctx, job.AuditID, job.AuditID, pagesCrawled, crawlComplete); err != nil {
		return err
	}

	if r.progress != nil {
		_ = r.progress.Clear(ctx, job.AuditID)
	}
	if r.rendering != nil && len(job.RenderingLocks) > 0 {
		_ = r.rendering.Settle(ctx, job.OrganizationID, job.AuditID, job.RenderingLocks, RenderUsage{})
	}
	return nil
}

// renderJavaScriptPages sends only pages already flagged as app shells. The
// repository claim is permanent, so a worker restart cannot buy the same URL
// again after an ambiguous provider outcome.
func (r *Runner) renderJavaScriptPages(ctx context.Context, job JobPayload, ai *aiSiteSignals) error {
	shellIDs, err := r.repo.ShellPageIDs(ctx, job.AuditID)
	if err != nil {
		return err
	}
	if len(shellIDs) == 0 {
		return nil
	}
	pages, err := r.repo.ListSlimPages(ctx, job.AuditID)
	if err != nil {
		return err
	}
	byURL := make(map[string]SlimPage, len(pages))
	urls := make([]string, 0, min(len(shellIDs), MaxRenderedPagesPerAudit))
	for _, page := range pages {
		if _, shell := shellIDs[page.ID]; !shell || !isOKHTMLPage(page) {
			continue
		}
		byURL[page.URL] = page
		urls = append(urls, page.URL)
	}
	slices.Sort(urls)
	urls = urls[:min(len(urls), MaxRenderedPagesPerAudit)]
	claimed, err := r.repo.ClaimJavaScriptRenderPages(ctx, job.AuditID, urls)
	if err != nil {
		return err
	}
	if len(claimed) == 0 {
		return nil
	}
	if err := r.setPhase(ctx, job, "javascript_rendering"); err != nil {
		return err
	}
	rendered, renderErr := r.renderer.Render(ctx, job.OrganizationID, job.AuditID, claimed)
	for _, pageURL := range claimed {
		entry, ok := rendered[pageURL]
		if !ok || strings.TrimSpace(entry.HTML) == "" || entry.StatusCode < 200 || entry.StatusCode >= 300 {
			if markErr := r.repo.MarkJavaScriptRenderFailed(ctx, job.AuditID, pageURL); markErr != nil {
				r.logger.WarnContext(ctx, "record failed JavaScript render", "audit_id", job.AuditID, "url", pageURL, "err", markErr)
			}
			continue
		}
		slim := byURL[pageURL]
		analysis := AnalyzeHTML(entry.HTML, pageURL, entry.StatusCode, slim.ResponseTimeMs, "")
		page := CrawledPageResult{
			ID: slim.ID, URL: pageURL, StatusCode: entry.StatusCode, FetchClass: FetchOK,
			XRobotsTag: slim.XRobotsTag, HeaderCanonicalURL: slim.HeaderCanonicalURL,
			ResponseTimeMs: slim.ResponseTimeMs, CrawlDepth: slim.CrawlDepth, InSitemap: slim.InSitemap,
			IsHTML: true, HTMLBytes: len(entry.HTML),
		}
		applyAnalysis(&page, analysis, http.Header{})
		page.XRobotsTag = slim.XRobotsTag
		page.AI.SnippetBlocked = page.AI.SnippetBlocked || blocksSnippet(slim.XRobotsTag)
		page.AI.HSTS = slim.HSTS
		page.HeaderCanonicalURL = slim.HeaderCanonicalURL
		page.IsIndexable = computeIsIndexable(page.RobotsMeta, page.XRobotsTag)
		if err := r.repo.SaveJavaScriptRenderedPage(ctx, job.AuditID, page, entry.CostUSD); err != nil {
			return err
		}
		ai.add(page, page.URL == job.StartURL || isHomePage(page.URL))
	}
	return renderErr
}

// crawlQueueItem is one URL waiting to be fetched.
type crawlQueueItem struct {
	url       string
	depth     int
	inSitemap bool
}

// crawl runs the BFS crawl, persisting each sub-batch as it lands. It reports
// how many pages it saved and whether it visited every page it found (false
// when the page limit or the site's rate limit stopped it first).
func (r *Runner) crawl(ctx context.Context, job JobPayload, _ string, seedURLs []string, robots RobotsResult, maxPages int, ai *aiSiteSignals) (int, bool, error) {
	startNormalized, ok := normalizeURL(job.StartURL, "")
	if !ok {
		return 0, false, ErrStartURLInvalid
	}
	graph := newSiteGraph(startNormalized)
	visited := map[string]struct{}{}
	queued := map[string]struct{}{} // Track URLs already added to queue to avoid duplicates
	seeds := map[string]bool{}
	var blockedSitemap []DetectedIssue
	for _, seed := range seedURLs {
		if normalized, ok := normalizeURL(seed, ""); ok {
			normalized, _ = graph.onSiteHost(normalized)
			seeds[normalized] = true
			if !robots.IsAllowed(normalized) {
				blockedSitemap = append(blockedSitemap, DetectedIssue{IssueType: IssueSitemapBlocked, PageURL: normalized})
			}
		}
	}
	if err := r.repo.InsertIssues(ctx, job.AuditID, blockedSitemap); err != nil {
		return 0, false, err
	}
	queue := []crawlQueueItem{}
	if robots.IsAllowed(startNormalized) {
		queue = append(queue, crawlQueueItem{url: startNormalized, depth: 0, inSitemap: seeds[startNormalized]})
		queued[startNormalized] = struct{}{}
	}
	for _, seed := range seedURLs {
		normalized, ok := normalizeURL(seed, "")
		normalized, _ = graph.onSiteHost(normalized)
		if ok && !isFileURL(normalized) && robots.IsAllowed(normalized) {
			if _, alreadyQueued := queued[normalized]; !alreadyQueued {
				queue = append(queue, crawlQueueItem{url: normalized, inSitemap: true})
				queued[normalized] = struct{}{}
			}
		}
	}

	throttle := NewCrawlThrottle(r.now().Add(auditDeadline), nil, nil)
	throttle.SetBackoff(r.backoffFirst, r.backoffMax)
	window := CrawlWindow.Initial
	pagesCrawled := 0
	// Redirects are saved but do not use the page limit, so a site whose menu
	// still links to old addresses gets its real pages checked. maxFetches
	// bounds the extra requests.
	fetched := 0
	maxFetches := 2 * maxPages
	stoppedEarly := false
	partial := false
	batchNum := 0

	for len(queue) > 0 && pagesCrawled < maxPages && fetched < maxFetches {
		if ctx.Err() != nil {
			return pagesCrawled, false, ctx.Err()
		}
		batchNum++
		batchSize := min(window, len(queue))
		batchSize = min(batchSize, maxPages-pagesCrawled, maxFetches-fetched)
		batch := queue[:batchSize]
		queue = queue[batchSize:]
		queueRemainingAfter := len(queue)

		batchStart := r.now()
		ready, err := throttle.Ready(ctx)
		if err != nil {
			return pagesCrawled, false, err
		}
		throttleWaitMs := r.now().Sub(batchStart).Milliseconds()
		if !ready {
			r.logger.InfoContext(ctx, "crawl batch throttled", "audit_id", job.AuditID, "batch", batchNum, "batch_size", batchSize, "queue_remaining", queueRemainingAfter, "pages_crawled", pagesCrawled)
			stoppedEarly = true
			break
		}

		fetchStart := r.now()
		// The batch is the fetch window: its pages load side by side, so one
		// slow URL delays the batch by its own time, not the sum of them.
		results := make([]CrawlResult, len(batch))
		var fetches sync.WaitGroup
		for i, item := range batch {
			if _, seen := visited[item.url]; seen {
				continue
			}
			visited[item.url] = struct{}{}
			fetches.Add(1)
			go func() {
				defer fetches.Done()
				results[i] = r.fetchWithRetry(ctx, throttle, job, item.url)
			}()
		}
		fetches.Wait()
		fetchMs := r.now().Sub(fetchStart).Milliseconds()

		processStart := r.now()
		pages := make([]CrawledPageResult, 0, len(batch))
		issues := make([]DetectedIssue, 0, len(batch))
		linkTargets := make(map[string][]string, len(batch))
		progressEntries := make([]ProgressEntry, 0, len(batch))
		for i, item := range batch {
			result := results[i]
			if result.URL == "" {
				continue // already visited
			}
			page := result.CrawledPageResult
			page.InSitemap = item.inSitemap
			page.ID = DeterministicAuditRowID(job.AuditID, page.URL)
			depth := item.depth
			if item.depth != 0 || i != 0 {
				page.CrawlDepth = &depth
			}
			page.HTMLBytes = result.HTMLBytesRead
			pages = append(pages, page)
			ai.add(page, page.URL == startNormalized || isHomePage(page.URL))
			issues = append(issues, runPageReporters(page)...)
			linkTargets[page.URL] = graph.addPage(page)
			progressEntries = append(progressEntries, ProgressEntry{
				URL: page.URL, StatusCode: page.StatusCode, Title: page.Title, CrawledAt: r.now().UnixMilli(),
			})
		}
		processMs := r.now().Sub(processStart).Milliseconds()

		if err := r.repo.InsertCrawledBatch(ctx, job.AuditID, pages, issues); err != nil {
			return pagesCrawled, false, err
		}
		fetched += len(pages)
		for _, page := range pages {
			if !isRedirectPage(page) {
				pagesCrawled++
			}
		}
		if r.progress != nil && len(progressEntries) > 0 {
			if err := r.progress.PushCrawledURLs(ctx, job.AuditID, progressEntries); err != nil {
				r.logger.WarnContext(ctx, "push crawl progress", "audit_id", job.AuditID, "err", err)
			}
		}
		crawled := pagesCrawled
		if err := r.repo.UpdateAuditProgress(ctx, job.AuditID, job.AuditID, ProgressUpdate{
			PagesCrawled: &crawled, CurrentPhase: phasePtr("crawling"),
		}); err != nil {
			return pagesCrawled, false, err
		}

		r.logger.InfoContext(ctx, "crawl batch complete", "audit_id", job.AuditID, "batch", batchNum, "batch_size", batchSize, "pages_fetched", len(pages), "pages_total", pagesCrawled, "queue_size", len(queue), "throttle_wait_ms", throttleWaitMs, "fetch_ms", fetchMs, "process_ms", processMs)

		window = AdjustCrawlWindow(window, pages, CrawlWindow)

		// Within the same crawl budget, visit internal canonical and language
		// targets as well as ordinary links so their status can be checked.
		for _, page := range pages {
			if page.CrawlDepth != nil && *page.CrawlDepth >= maxCrawlDepth {
				partial = partial || slices.ContainsFunc(linkTargets[page.URL], func(next string) bool {
					_, seen := visited[next]
					_, inQueue := queued[next]
					return !seen && !inQueue
				})
				continue
			}
			found := linkTargets[page.URL]
			targets := []string{page.CanonicalURL, page.HeaderCanonicalURL}
			if isRedirectPage(page) {
				targets = append(targets, page.RedirectURL)
			}
			for _, alternate := range page.Technical.Hreflangs {
				targets = append(targets, alternate.URL)
			}
			for _, target := range targets {
				if target == "" {
					continue
				}
				normalized, ok := normalizeURL(target, page.URL)
				if ok && isSameOrigin(normalized, job.StartURL) {
					normalized, _ = graph.onSiteHost(normalized)
					found = append(found, normalized)
				}
			}
			for _, next := range found {
				if _, seen := visited[next]; seen {
					continue
				}
				if _, alreadyQueued := queued[next]; alreadyQueued {
					continue // Already queued, skip
				}
				if !isCrawlableURL(next) || isFileURL(next) {
					continue
				}
				if !robots.IsAllowed(next) {
					partial = true
					continue
				}
				depth := 0
				if page.CrawlDepth != nil {
					depth = *page.CrawlDepth + 1
				} else {
					depth = 1
				}
				queue = append(queue, crawlQueueItem{url: next, depth: depth})
				queued[next] = struct{}{}
			}
		}
	}

	// Pages the crawl could not read (timeouts, blocked, robots.txt) or did
	// not expand (the depth cap) hide links: "nothing links here" is unknown.
	partial = partial || graph.unreadPages > 0
	stopped := stoppedEarly || throttle.Stopped()
	if stopped {
		issue := DetectedIssue{IssueType: IssueCrawlRateLimited, PageURL: job.StartURL}
		if err := r.repo.InsertIssues(ctx, job.AuditID, []DetectedIssue{issue}); err != nil {
			return pagesCrawled, false, err
		}
	}
	complete := !stopped && !partial && len(queue) == 0
	hostIssues := probeSiteHosts(ctx, func(ctx context.Context, rawURL string) CrawlResult {
		crawler := *r.crawler
		crawler.access = r.resolveCrawlerAccess(ctx, job, rawURL)
		return crawler.FetchPage(ctx, rawURL)
	}, startNormalized, graph.otherHost, graph.startTitle)
	if err := r.repo.InsertIssues(ctx, job.AuditID, append(hostIssues, graph.issues(complete)...)); err != nil {
		return pagesCrawled, false, err
	}
	return pagesCrawled, complete, nil
}

// isRedirectPage reports a page that answered with a redirect to another URL.
func isRedirectPage(page CrawledPageResult) bool {
	return page.StatusCode >= 300 && page.StatusCode < 400 && page.RedirectURL != ""
}

// fetchWithRetry fetches a URL, retrying a 429 while the throttle allows.
func (r *Runner) fetchWithRetry(ctx context.Context, throttle *CrawlThrottle, job JobPayload, rawURL string) CrawlResult {
	attempt := 0
	for {
		crawler := *r.crawler
		crawler.access = r.resolveCrawlerAccess(ctx, job, rawURL)
		result := crawler.FetchPage(ctx, rawURL)
		if result.FetchClass != FetchRateLimited {
			if result.FetchClass != FetchError {
				_ = throttle.Recovered(ctx)
			}
			result.RateLimited = attempt > 0
			return result
		}
		allowed, err := throttle.Backoff(ctx, attempt, result.RetryAfter)
		if err != nil || !allowed {
			result.RateLimited = true
			return result
		}
		ready, err := throttle.Ready(ctx)
		if err != nil || !ready {
			result.RateLimited = true
			return result
		}
		attempt++
		result.RateLimited = true
	}
}

func (r *Runner) resolveCrawlerAccess(ctx context.Context, job JobPayload, rawURL string) *CrawlerAccess {
	if r.resolver == nil {
		return nil
	}
	host := hostOf(rawURL)
	if host == "" {
		return nil
	}
	access, _, err := r.resolver.Resolve(ctx, job.OrganizationID, job.ProjectID, host)
	if err != nil {
		r.logger.WarnContext(ctx, "resolve crawler access", "host", host, "err", err)
		return nil
	}
	return access
}

// finalizeChecks runs the cross-page checks and persists their issues.
func (r *Runner) finalizeChecks(ctx context.Context, job JobPayload) error {
	issues, _, err := r.repo.RunMultipageChecks(ctx, job.AuditID)
	if err != nil {
		return err
	}
	if len(issues) > 0 {
		if err := r.repo.InsertIssues(ctx, job.AuditID, issues); err != nil {
			return err
		}
	}
	return nil
}

// lighthousePhase runs the sampled Lighthouse checks.
func (r *Runner) lighthousePhase(ctx context.Context, job JobPayload) error {
	if job.Config.LighthouseStrategy == LighthouseNone || r.lighthouse == nil {
		return nil
	}
	if err := r.setPhase(ctx, job, "lighthouse"); err != nil {
		return err
	}
	pages, err := r.repo.ListSlimPages(ctx, job.AuditID)
	if err != nil {
		return err
	}
	samples := make([]LighthouseSamplePage, 0, len(pages))
	for _, page := range pages {
		status := 0
		if page.StatusCode != nil {
			status = *page.StatusCode
		}
		samples = append(samples, LighthouseSamplePage{URL: page.URL, StatusCode: status, FetchClass: page.FetchClass})
	}
	selected := SelectLighthouseSample(samples, job.StartURL, job.Config.LighthouseStrategy)
	results := make([]LighthouseRecord, 0, len(selected)*2)
	completed, failed := 0, 0
	for _, pageURL := range selected {
		pageID := DeterministicAuditRowID(job.AuditID, pageURL)
		for _, strategy := range []string{"mobile", "desktop"} {
			var fetched LighthouseFetchResult
			if deadline, ok := ctx.Deadline(); ctx.Err() != nil || (ok && time.Until(deadline) < r.minCheckTime) {
				fetched = FailedLighthouseFetch(pageURL, pageID, strategy, "Skipped: the audit ran out of time for page speed checks.")
			} else {
				fetched = FetchLighthouseResult(ctx, r.lighthouse, r.fieldData, r.logger, job.OrganizationID, pageURL, pageID, strategy)
			}
			record := LighthouseRecord{
				PageID: pageID, URL: pageURL, Strategy: strategy,
				PerformanceScore:   intFromFloat(fetched.Result.PerformanceScore),
				AccessibilityScore: intFromFloat(fetched.Result.AccessibilityScore),
				BestPracticesScore: intFromFloat(fetched.Result.BestPracticesScore),
				SeoScore:           intFromFloat(fetched.Result.SeoScore),
				LcpMs:              fetched.Result.LcpMs, CLS: fetched.Result.CLS, InpMs: fetched.Result.InpMs, TtfbMs: fetched.Result.TtfbMs,
				ErrorMessage: fetched.Result.ErrorMessage,
			}
			if fetched.PayloadJSON != "" {
				payload := fetched.PayloadJSON
				record.PayloadJSON = &payload
			}
			results = append(results, record)
			if fetched.Result.ErrorMessage == nil {
				completed++
			} else {
				failed++
			}
		}
	}
	// The phase's deadline may have passed by now; the finished checks are
	// saved regardless, on a short clock of their own.
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), persistTimeout)
	defer cancel()
	if err := r.repo.InsertLighthouseResults(persistCtx, job.AuditID, results); err != nil {
		return err
	}

	// Generate issues from CWV metrics
	issues := lighthouseIssuesFromMetrics(results)
	if len(issues) > 0 {
		if err := r.repo.InsertIssues(persistCtx, job.AuditID, issues); err != nil {
			r.logger.LogAttrs(persistCtx, slog.LevelError, "failed to insert lighthouse issues", slog.String("auditID", job.AuditID), slog.String("err", err.Error()))
		}
	}

	return r.repo.UpdateAuditProgress(persistCtx, job.AuditID, job.AuditID, ProgressUpdate{
		LighthouseCompleted: &completed, LighthouseFailed: &failed, CurrentPhase: phasePtr("finalizing"),
	})
}

// lighthouseIssuesFromMetrics converts Lighthouse metrics to DetectedIssue records
// for poor/needs-improvement Core Web Vitals using Google's thresholds.
func lighthouseIssuesFromMetrics(results []LighthouseRecord) []DetectedIssue {
	issues := []DetectedIssue{}

	for _, result := range results {
		// Skip failed checks
		if result.ErrorMessage != nil {
			continue
		}

		// LCP > 2.5s is poor/needs-improvement (Google's threshold)
		if result.LcpMs != nil && *result.LcpMs > 2500 {
			issues = append(issues, DetectedIssue{
				IssueType: IssueLargestContentfulPaint,
				PageURL:   result.URL,
				Details: map[string]any{
					"device": result.Strategy,
					"lcpMs":  *result.LcpMs,
				},
				DedupeKey: result.Strategy, // one per device type
			})
		}

		// CLS > 0.1 is poor/needs-improvement (Google's threshold)
		if result.CLS != nil && *result.CLS > 0.1 {
			issues = append(issues, DetectedIssue{
				IssueType: IssueCumulativeLayoutShift,
				PageURL:   result.URL,
				Details: map[string]any{
					"device": result.Strategy,
					"cls":    *result.CLS,
				},
				DedupeKey: result.Strategy, // one per device type
			})
		}

		// INP (TBT replacement) > 300ms is poor/needs-improvement
		if result.InpMs != nil && *result.InpMs > 300 {
			issues = append(issues, DetectedIssue{
				IssueType: IssueTotalBlockingTime,
				PageURL:   result.URL,
				Details: map[string]any{
					"device": result.Strategy,
					"inpMs":  *result.InpMs,
				},
				DedupeKey: result.Strategy, // one per device type
			})
		}
	}

	return issues
}

// setPhase records the audit's current phase.
func (r *Runner) setPhase(ctx context.Context, job JobPayload, phase string) error {
	return r.repo.UpdateAuditProgress(ctx, job.AuditID, job.AuditID, ProgressUpdate{CurrentPhase: &phase})
}

// failAudit marks the audit failed, classifying the error.
func (r *Runner) failAudit(ctx context.Context, job JobPayload, cause error) {
	failCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	info := ClassifyAuditError(cause)
	if err := r.repo.FailAudit(failCtx, job.AuditID, job.AuditID, info, ""); err != nil {
		r.logger.ErrorContext(failCtx, "mark audit failed", "audit_id", job.AuditID, "err", err)
	}
	if r.rendering != nil && len(job.RenderingLocks) > 0 {
		if err := r.rendering.Release(failCtx, job.RenderingLocks); err != nil {
			r.logger.WarnContext(failCtx, "release rendering locks", "audit_id", job.AuditID, "err", err)
		}
	}
	if r.progress != nil {
		_ = r.progress.Clear(failCtx, job.AuditID)
	}
}

// phasePtr returns a pointer to a phase string.
func phasePtr(phase string) *string { return &phase }

// intFromFloat rounds an optional float score to an optional int.
func intFromFloat(value *float64) *int {
	if value == nil {
		return nil
	}
	result := int(*value + 0.5)
	return &result
}
