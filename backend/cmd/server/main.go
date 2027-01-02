// Command server runs the Uplumo HTTP API.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/toufiqqureshi/uplumo/backend/internal/activation"
	"github.com/toufiqqureshi/uplumo/backend/internal/ads"
	"github.com/toufiqqureshi/uplumo/backend/internal/ahrefs"
	"github.com/toufiqqureshi/uplumo/backend/internal/aisearch"
	"github.com/toufiqqureshi/uplumo/backend/internal/analyst"
	"github.com/toufiqqureshi/uplumo/backend/internal/analytics"
	"github.com/toufiqqureshi/uplumo/backend/internal/analytics/geo"
	"github.com/toufiqqureshi/uplumo/backend/internal/apikeys"
	"github.com/toufiqqureshi/uplumo/backend/internal/audit"
	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/backlinks"
	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/branding"
	"github.com/toufiqqureshi/uplumo/backend/internal/careers"
	"github.com/toufiqqureshi/uplumo/backend/internal/config"
	"github.com/toufiqqureshi/uplumo/backend/internal/contentauthors"
	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
	"github.com/toufiqqureshi/uplumo/backend/internal/crawleraccess"
	"github.com/toufiqqureshi/uplumo/backend/internal/customers"
	"github.com/toufiqqureshi/uplumo/backend/internal/dashboard"
	"github.com/toufiqqureshi/uplumo/backend/internal/dashboardoverview"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/domain"
	"github.com/toufiqqureshi/uplumo/backend/internal/email"
	"github.com/toufiqqureshi/uplumo/backend/internal/emailauth"
	"github.com/toufiqqureshi/uplumo/backend/internal/freeaudit"
	"github.com/toufiqqureshi/uplumo/backend/internal/ga4"
	"github.com/toufiqqureshi/uplumo/backend/internal/google"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
	"github.com/toufiqqureshi/uplumo/backend/internal/httpapi"
	"github.com/toufiqqureshi/uplumo/backend/internal/indexnow"
	"github.com/toufiqqureshi/uplumo/backend/internal/keywords"
	"github.com/toufiqqureshi/uplumo/backend/internal/kv"
	"github.com/toufiqqureshi/uplumo/backend/internal/linksuggest"
	"github.com/toufiqqureshi/uplumo/backend/internal/localvisibility"
	"github.com/toufiqqureshi/uplumo/backend/internal/mcp"
	"github.com/toufiqqureshi/uplumo/backend/internal/onboarding"
	"github.com/toufiqqureshi/uplumo/backend/internal/opportunities"
	"github.com/toufiqqureshi/uplumo/backend/internal/paddle"
	"github.com/toufiqqureshi/uplumo/backend/internal/plagiarism"
	planCatalog "github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/adksession"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/errreport"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/httpx"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/jobs"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
	"github.com/toufiqqureshi/uplumo/backend/internal/projectcontext"
	"github.com/toufiqqureshi/uplumo/backend/internal/projects"
	"github.com/toufiqqureshi/uplumo/backend/internal/ranktracking"
	"github.com/toufiqqureshi/uplumo/backend/internal/razorpay"
	"github.com/toufiqqureshi/uplumo/backend/internal/referrals"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
	"github.com/toufiqqureshi/uplumo/backend/internal/site"
	"github.com/toufiqqureshi/uplumo/backend/internal/sitefix"
	"github.com/toufiqqureshi/uplumo/backend/internal/sitepublish"
	"github.com/toufiqqureshi/uplumo/backend/internal/sitereport"
	"github.com/toufiqqureshi/uplumo/backend/internal/staff"
	"github.com/toufiqqureshi/uplumo/backend/internal/support"
	"github.com/toufiqqureshi/uplumo/backend/internal/team"
)

const (
	startupTimeout = 10 * time.Second
	// The first deploy creates every table, one statement per round trip, and
	// the database can be in another region.
	migrateTimeout  = 5 * time.Minute
	shutdownTimeout = 15 * time.Second
	// How long the last error reports get to leave before the process exits.
	reportFlushTimeout = 2 * time.Second
	// writeTimeout is how long a response may take. A paid lookup can make two
	// provider calls in a row (a summary, then its history), each allowed
	// dataforseo.RequestTimeout, so the answer must still be deliverable after
	// both. A shorter limit closes the connection on a slow provider: the
	// customer sees a generic error after the first call was already paid for.
	writeTimeout = 2*dataforseo.RequestTimeout + 30*time.Second
)

func main() {
	if err := run(slog.New(slog.NewJSONHandler(os.Stdout, nil))); err != nil {
		os.Exit(1)
	}
}

func run(logger *slog.Logger) (err error) {
	var reporter *errreport.Reporter
	// Logged here, not in main, so the reason the server stopped is reported
	// too and is delivered before the process exits.
	defer func() {
		if err != nil {
			logger.Error("server stopped", "err", err)
		}
		reporter.Flush(reportFlushTimeout)
	}()

	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	reporter, err = errreport.New(errreport.Options{DSN: cfg.SentryDSN, Environment: cfg.Environment, Release: cfg.Release})
	if err != nil {
		return err
	}
	logger = slog.New(reporter.Handler(logger.Handler()))

	pages, err := site.New(cfg.PublicURL, siteIntegrations(cfg.SiteFixLivePlatforms), cfg.GoogleAdsEnabled && cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "")
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startupCtx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()
	db, err := pgdb.Open(startupCtx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	migrateCtx, cancelMigrate := context.WithTimeout(ctx, migrateTimeout)
	defer cancelMigrate()
	if err := database.Migrate(migrateCtx, db); err != nil {
		return err
	}

	// Migrations may have used up the first startup deadline.
	redisCtx, cancelRedis := context.WithTimeout(ctx, startupTimeout)
	defer cancelRedis()
	rdb, err := kv.Open(redisCtx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() {
		if err := rdb.Close(); err != nil {
			logger.Error("close redis", "err", err)
		}
	}()
	countryLookup, err := geo.New()
	if err != nil {
		return err
	}
	// country is the visitor's country from their trusted client address
	// (TRUSTED_PROXY_CIDRS), never from a header the browser could set. It
	// decides the currency prices are shown and billed in.
	country := func(r *http.Request) string {
		code, err := countryLookup.Country(httpx.ClientIP(r, cfg.TrustedProxyCIDRs))
		if err != nil {
			logger.WarnContext(r.Context(), "look up visitor country; showing rupee prices", "err", err)
			return ""
		}
		return code
	}

	credits := billing.NewCreditLedgerService(db)
	reconcileCredits := func() {
		if _, err := credits.ExpirePackCreditsOfEndedPlans(ctx); err != nil {
			logger.Error("end pack credits of ended plans", "err", err)
		}
		if expired, err := credits.ExpireCredits(ctx); err != nil {
			logger.Error("expire billing credits", "err", err)
		} else if expired > 0 {
			logger.Info("expired billing credits", "credits", expired)
		}
		if recovered, err := credits.RefundStaleReservations(ctx); err != nil {
			logger.Error("reconcile stale credit reservations", "err", err)
		} else if recovered > 0 {
			logger.Info("reconciled stale credit reservations", "reservations", recovered)
		}
		if released, err := credits.ReleaseStaleRifzaHolds(ctx); err != nil {
			logger.Error("release stale rifza holds", "err", err)
		} else if released > 0 {
			logger.Info("released stale rifza holds", "holds", released)
		}
	}
	go func() {
		reconcileCredits()
		timer := time.NewTicker(time.Hour)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				reconcileCredits()
			}
		}
	}()
	var billingSvc *billing.Service
	billingRoutes := billing.NewReadOnlyService(db)
	if rzp := cfg.Razorpay; rzp != nil {
		billingSvc = billing.NewPlanService(db, razorpay.NewClient(razorpay.BaseURL, rzp.KeyID, rzp.KeySecret), rzp.PlanIDs, rzp.WebhookSecret)
		billingRoutes = billingSvc
		if pdl := cfg.Paddle; pdl != nil {
			// Checked before serving: a dollar price must never show unless
			// checkout can charge exactly that. Paddle being slow or down
			// here leaves everyone on rupees until the next start; webhooks
			// of running dollar subscriptions still apply.
			billingSvc.SetPaddle(paddle.NewClient(paddle.BaseURL, pdl.APIKey), pdl.ClientToken, pdl.WebhookSecret, pdl.PriceIDs)
			usdCtx, cancelUSD := context.WithTimeout(ctx, 20*time.Second)
			if err := billingSvc.EnablePaddle(usdCtx); err != nil {
				logger.Error("Paddle dollar billing stays off; customers outside India pay in rupees", "err", err)
			} else {
				pages.ShowUSD(country)
				logger.Info("Paddle dollar billing on for customers outside India")
			}
			cancelUSD()
		}
		go func() {
			checkCtx, cancel := context.WithTimeout(ctx, time.Minute)
			defer cancel()
			for _, plan := range billingSvc.AvailablePlans() {
				if err := billingSvc.VerifyPlan(checkCtx, plan); err != nil {
					logger.Error("billing plan verification failed", "plan", plan, "err", err)
				} else {
					logger.Info("billing plan verified", "plan", plan)
				}
			}
		}()
	} else {
		logger.Warn("RAZORPAY_* not set; billing status is read-only and checkout is unavailable")
	}
	// The owner's and staff's own workspaces are never limited by a plan,
	// with or without payments configured.
	billingRoutes.SetStaffEmails(cfg.StaffEmails)
	// A live deployment must enforce entitlements even while checkout is
	// unavailable. The read-only service still knows the stored subscription.
	gateSvc := planGateService(cfg.Environment, billingSvc, billingRoutes)
	credits.Unlimited = billingRoutes.IsUnlimited
	// Every paid DataForSEO request and AI call goes through this guard.
	// Without payments (self-hosted) nobody is charged credits, but the daily
	// provider spend limit still applies.
	spendGuard, err := billing.NewSpendGuard(db, credits, cfg.ProviderDailyLimitUSD, gateSvc != nil, logger)
	if err != nil {
		return fmt.Errorf("create spend guard: %w", err)
	}
	spendGuard.WorkspaceDailyLimitUSD = billingRoutes.WorkspaceDailyLimitUSD
	spendGuard.WithinPlanLimits = billingRoutes.WithinPlanLimits

	var aiSearchSvc *aisearch.Service
	var backlinksSvc *backlinks.Service
	var domainSvc *domain.Service
	var locationSvc *keywords.LocationService
	var rankLocationChecker ranktracking.LocationChecker // stays a nil interface without a provider key
	var keywordResearch *keywords.ResearchService
	var dfClient *dataforseo.Client
	// Rank checks run in background jobs and ask DataForSEO to resolve
	// Google's redirect links, which can add 40 s to a SERP; they get their own
	// client with a longer timeout so a paid lookup is not cut off.
	var rankSerpClient *dataforseo.Client
	// Live SERPs a person waits for (keyword research, MCP, GrowMy).
	var liveSerpClient *dataforseo.Client
	if cfg.DataForSEOAPIKey != "" {
		client, err := dataforseo.NewClient(dataforseo.Options{APIKey: cfg.DataForSEOAPIKey, Recorder: dataforseo.NewUsageRecorder(db), Guard: spendGuard})
		if err != nil {
			return fmt.Errorf("create DataForSEO client: %w", err)
		}
		dfClient = client
		rankSerpClient, err = dataforseo.NewClient(dataforseo.Options{APIKey: cfg.DataForSEOAPIKey, Recorder: dataforseo.NewUsageRecorder(db), Guard: spendGuard, Timeout: ranktracking.SerpTimeout})
		if err != nil {
			return fmt.Errorf("create rank tracking DataForSEO client: %w", err)
		}
		liveSerpClient, err = dataforseo.NewClient(dataforseo.Options{APIKey: cfg.DataForSEOAPIKey, Recorder: dataforseo.NewUsageRecorder(db), Guard: spendGuard, Timeout: keywords.SerpTimeout})
		if err != nil {
			return fmt.Errorf("create live SERP DataForSEO client: %w", err)
		}
		aiSearchSvc = aisearch.NewService(client, rdb, logger)
		aiSearchSvc.DB = db
		backlinksSvc = backlinks.NewService(client, rdb, logger)
		backlinksSvc.DB = db // persist the overview so a cache miss does not re-buy
		domainSvc = domain.NewService(client, rdb, logger)
		domainSvc.DB = db // persist the overview so a cache miss does not re-buy
		locationSvc = keywords.NewLocationService(client, rdb, logger)
		rankLocationChecker = ranktracking.RegistryChecker{Registry: locationSvc}
		keywordResearch = keywords.NewResearchService(keywords.DataForSEOProvider{Client: client, Serp: liveSerpClient}, rdb, locationSvc, keywords.SavedRepository{DB: db}, logger)
		keywordResearch.DB = db // persist SERP snapshots so a cache miss does not re-buy
	} else {
		logger.Warn("DATAFORSEO_API_KEY not set; AI search, backlinks and domain endpoints answer 503")
	}
	var googleOAuthSvc *google.OAuthService
	var googleAPIClient *google.APIClient
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		key := cfg.GoogleTokenEncryptionKey
		keyID := "v1"
		if key == "" {
			derived := sha256.Sum256([]byte("uplumo-google-tokens-v1:" + cfg.BetterAuthSecret))
			key = base64.StdEncoding.EncodeToString(derived[:])
			keyID = "derived-v1"
		}
		cipher, err := google.NewTokenCipher(keyID, key)
		if err != nil {
			return fmt.Errorf("configure google token encryption: %w", err)
		}
		if keyID != "derived-v1" {
			derived := sha256.Sum256([]byte("uplumo-google-tokens-v1:" + cfg.BetterAuthSecret))
			if err := cipher.AddDecryptionKey("derived-v1", base64.StdEncoding.EncodeToString(derived[:])); err != nil {
				return err
			}
		}
		legacyCipher, err := google.NewLegacyTokenCipher(cfg.BetterAuthSecret)
		if err != nil {
			return err
		}
		tokenService := &google.TokenService{Pool: db, Cipher: cipher, LegacyCipher: legacyCipher, ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret}
		googleOAuthSvc = &google.OAuthService{
			States:       google.StateStore{Pool: db},
			Tokens:       tokenService,
			Verifier:     &google.IDTokenVerifier{},
			PublicOrigin: cfg.PublicURL.String(),
		}
		googleAPIClient = &google.APIClient{Tokens: tokenService}
	}
	var adsService *ads.Service
	if cfg.GoogleAdsEnabled && googleOAuthSvc != nil {
		adsService = &ads.Service{
			Repo:              ads.Repository{DB: db},
			Providers:         map[string]ads.Provider{ads.ProviderGoogle: ads.Client{}},
			Tokens:            googleOAuthSvc.Tokens,
			ProductionAllowed: cfg.GoogleAdsLiveEnabled,
			Quota:             ads.Quota{DB: db},
			FX:                ads.FX{Redis: rdb},
			Billing:           billingRoutes,
		}
		if billingSvc != nil {
			billingSvc.EnableAds()
		}
	}
	var ga4Svc *ga4.Service
	ga4Setup := &ga4.ConnectionOperations{Store: ga4.SetupRepository{DB: db}, OAuthReady: cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "", Logger: logger}
	if googleOAuthSvc != nil {
		ga4Svc = &ga4.Service{Growth: &ga4.GrowthRepository{DB: db}, Connections: ga4.ConnectionRepository{DB: db}, Google: &google.APIClient{Tokens: googleOAuthSvc.Tokens}}
		if gateSvc != nil {
			ga4Svc.GrowthMonitorAllowed = gateSvc.Gate(planCatalog.GoogleData).HasPaidPlan
		}
		ga4Setup.NewAdmin = func(userID, accountID string) ga4.PropertyAdmin {
			return ga4.GooglePropertyAdmin{API: googleAPIClient, UserID: userID, AccountID: accountID}
		}
	}

	sitePublish, err := buildSitePublish(cfg, db)
	if err != nil {
		return err
	}
	siteFix, err := buildSiteFix(cfg, db)
	if err != nil {
		return err
	}
	if gateSvc != nil {
		siteFix.Plans = gateSvc.Gate(planCatalog.Publishing)
	}
	indexNowService := &indexnow.Service{
		Logger: logger, Store: indexnow.Repository{DB: db}, Limiter: indexnow.RedisLimiter{Client: rdb},
		Sites:     audit.NewGuard().NewClient(15 * time.Second),
		Engines:   &http.Client{Timeout: 15 * time.Second},
		Endpoints: indexnow.Engines,
	}
	if gateSvc != nil {
		indexNowService.Plans = gateSvc.Gate(planCatalog.IndexNow)
	}

	rankChecks, err := buildRankChecks(ctx, logger, db, gateSvc, dfClient, rankSerpClient)
	if err != nil {
		return err
	}
	crawlerAccessSvc := &crawleraccess.Service{DB: db, Secret: cfg.BetterAuthSecret}
	auditSvc, err := buildAuditService(ctx, logger, db, rdb, gateSvc, cfg.PageSpeedAPIKey, cfg.CrUXAPIKey, crawlerAccessSvc, dfClient)
	if err != nil {
		return err
	}
	rankTrackingService := ranktracking.NewService(ranktracking.Store{DB: db}, ranktracking.Store{DB: db}, rankLocationChecker)
	rankTrackingService.Metrics = keywordResearch
	rankTrackingService.Limits, rankTrackingService.Usage = billingRoutes, ranktracking.Store{DB: db}
	if gateSvc != nil {
		rankTrackingService.Plans = gateSvc.Gate(planCatalog.RankTracking)
	}
	aiTracking := &aisearch.Tracking{DB: db, Search: aiSearchSvc}
	if gateSvc != nil {
		aiTracking.Plans = gateSvc.Gate(planCatalog.AIVisibility)
	}
	if err := aiTracking.RunWorkers(ctx, logger); err != nil {
		return err
	}
	localVisibility, err := buildLocalVisibility(ctx, cfg, logger, db, dfClient, spendGuard.AIMeter(spend.LocalVisibility, "openrouter/local_visibility"), gateSvc)
	if err != nil {
		return err
	}
	var opportunitiesSvc *opportunities.Service // built once Search Console is
	billingRoutes.Forecast = func(ctx context.Context, org string, until time.Time) (int64, error) {
		rank, err := (ranktracking.Store{DB: db}).ScheduledCredits(ctx, org, until)
		if err != nil {
			return 0, err
		}
		ai, err := aiTracking.ScheduledCredits(ctx, org, until)
		if err != nil {
			return 0, err
		}
		var weekly int64
		if opportunitiesSvc != nil {
			if weekly, err = opportunitiesSvc.ScheduledCredits(ctx, org, until); err != nil {
				return 0, err
			}
		}
		return rank + ai + weekly, nil
	}
	reportsSvc := &reports.Service{Store: reports.Repository{DB: db}}
	brandingSvc := branding.NewService(db)
	customersSvc := &customers.Service{DB: db, StaffEmails: cfg.StaffEmails}
	supportSvc := &support.Service{DB: db, StaffEmails: cfg.StaffEmails, PublicURL: cfg.BetterAuthURL.String(), Secret: []byte(cfg.BetterAuthSecret)}
	if cfg.LoopsAPIKey != "" && cfg.LoopsSupportReportTemplateID != "" {
		supportSvc.Mailer = email.LoopsClient{APIKey: cfg.LoopsAPIKey}
		supportSvc.TemplateID = cfg.LoopsSupportReportTemplateID
		supportSvc.ReplyTemplateID = cfg.LoopsSupportReplyTemplateID
		go supportSvc.RunNotifications(ctx, logger)
	} else {
		logger.Warn("support notifications not configured; reports remain saved pending LOOPS_TRANSACTIONAL_SUPPORT_REPORT_ID and LOOPS_API_KEY")
	}

	authService := auth.NewService(db, cfg.BetterAuthSecret)
	savedKeywordsSvc := &keywords.SavedService{Store: keywords.SavedRepository{DB: db}}
	gscService := buildGSCService(db, rdb, googleAPIClient)
	opportunitiesSvc = buildOpportunities(ctx, logger, db, gscService, gateSvc, credits, billingRoutes, dfClient)
	if adsService != nil {
		// Free reads that only run when the customer clicks in the Ads wizard.
		if gscService != nil {
			adsService.Search = adsSearch{gscService}
		}
		if ga4Svc != nil {
			adsService.Audience = adsAudience{ga4Svc}
		}
	}
	if ga4Svc != nil && gscService != nil {
		go func() {
			timer := time.NewTicker(time.Minute)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					if err := ga4Svc.CheckGrowthMonitors(ctx, gscService); err != nil {
						logger.Error("search growth monitor failed", "err", err)
					}
				}
			}
		}()
	}
	contentAuthors := &contentauthors.Repository{DB: db}
	linkSuggestSvc := &linksuggest.Service{
		Sources: []linksuggest.Source{linksuggest.GSC{Service: gscService}, linksuggest.AuditSource{DB: db}},
		Redis:   linksuggest.RedisCache{Client: rdb}, Logger: logger,
	}
	projectContextSvc := &projectcontext.Service{Repo: projectcontext.Repository{DB: db}}
	var contentImages contenteditor.ImageStore
	if cfg.SupabaseStorage != nil {
		contentImages, err = contenteditor.NewSupabaseImageStore(cfg.SupabaseStorage)
		if err != nil {
			return fmt.Errorf("configure Supabase content image storage: %w", err)
		}
	} else {
		logger.Warn("SUPABASE_* image storage variables not set; content editor image uploads are unavailable")
	}
	analyticsService := analytics.NewService(db, rdb, countryLookup)
	localReportSource := sitereport.LocalSnapshots{Store: localvisibility.Store{DB: db}}
	if gateSvc != nil {
		localReportSource.Plans = gateSvc.Gate(planCatalog.LocalVisibility)
	}
	siteReports := &sitereport.Service{
		Store: sitereport.Repository{DB: db}, Search: sitereport.GSC{Service: gscService}, Site: sitereport.GA4{Service: ga4Svc},
		Rankings: sitereport.RankTracking{Service: rankTrackingService}, Reports: reportsSvc, Branding: brandingSvc.Get, Logger: logger,
		Analytics: sitereport.UplumoAnalytics{Service: analyticsService}.Read,
		AI:        sitereport.AITracking{Service: aiTracking}.Read,
		Local:     localReportSource.Read,
	}
	reportSchedules := &sitereport.Scheduler{DB: db, Reports: siteReports, PublicURL: cfg.PublicURL.String(), TemplateID: cfg.LoopsMonthlyReportTemplateID}
	if gateSvc != nil {
		reportSchedules.Plans = gateSvc.Gate(planCatalog.GoogleData)
	}
	if cfg.LoopsAPIKey != "" && cfg.LoopsMonthlyReportTemplateID != "" {
		reportSchedules.Mailer = email.LoopsClient{APIKey: cfg.LoopsAPIKey}
		go reportSchedules.Run(ctx, logger)
	} else {
		logger.Warn("monthly client reports not configured; they stay off until LOOPS_TRANSACTIONAL_MONTHLY_REPORT_ID and LOOPS_API_KEY are set")
	}
	analystSvc := buildAnalyst(cfg, logger, db, gscService, ga4Svc, rankTrackingService, aiTracking, gateSvc)
	if strings.TrimSpace(cfg.OpenRouterAPIKey) != "" {
		// GrowMy's chat: DeepSeek on OpenRouter plus DataForSEO lookups, held
		// and charged per step to the GrowMy add-on's credits.
		analystSvc.Chat = analyst.Chat{LLM: &openrouter.Client{APIKey: cfg.OpenRouterAPIKey}, Meter: spendGuard.AIMeter(spend.AIAssistant, "openrouter/rifza"), Model: cfg.RifzaModel}
		if liveSerpClient != nil {
			analystSvc.Chat.DFS = liveSerpClient
		}
	}
	if auditSvc != nil {
		analystSvc.Audits = growmyAudits{svc: auditSvc}
	}
	analystSvc.Site = growmySiteTools(backlinksSvc, localVisibility, siteFix, logger)
	// The job starts once the service is fully wired: it reads the model.
	go analystSvc.Run(ctx)
	// The free audit reads Chrome field data only when a CrUX key is set;
	// without one its Core Web Vitals check reports "not measured".
	freeChecker := audit.NewPageChecker(audit.NewGuard())
	if cfg.CrUXAPIKey != "" {
		freeChecker.WithFieldData(audit.NewCrUXProvider(cfg.CrUXAPIKey, audit.RedisFieldDataCache{Client: rdb}, logger))
	}
	mcpDeps := &mcp.Deps{
		Logger: logger, DB: db, Redis: rdb, Auth: authService, Billing: gateSvc,
		Credits:   credits,
		PublicURL: cfg.PublicURL,
		Audit:     auditSvc, Backlinks: backlinksSvc, Domain: domainSvc, Locations: locationSvc, SavedKeywords: savedKeywordsSvc, KeywordResearch: keywordResearch, ProjectContext: projectContextSvc,
		GA4: ga4Svc, GSC: gscService, Reports: reportsSvc,
		RankTracking: rankTrackingService, RankChecks: rankChecks,
	}
	emailAuthSvc := buildEmailAuth(cfg, logger, db, rdb, authService)
	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: httpapi.NewHandler(httpapi.Deps{
			Logger:              logger,
			DB:                  db,
			Redis:               httpapi.PingFunc(func(ctx context.Context) error { return rdb.Ping(ctx).Err() }),
			Auth:                authService,
			Analytics:           analyticsService,
			TrustedProxyCIDRs:   cfg.TrustedProxyCIDRs,
			Billing:             gateSvc,
			BillingRoutes:       billingRoutes,
			Branding:            brandingSvc,
			OpenAIAppsChallenge: cfg.OpenAIAppsChallenge,
			AITracking:          aiTracking,
			AISentiment:         buildAISentiment(cfg, logger, db, spendGuard.AIMeter(spend.AIVisibility, "openrouter/"+aisearch.SentimentModel), aiTracking.Plans),
			AISearch:            aiSearchSvc,
			Ahrefs:              ahrefs.New(rdb),
			Backlinks:           backlinksSvc,
			Domain:              domainSvc,
			DashboardOverview:   newDashboardOverview(db, backlinksSvc),
			DashboardLayouts:    dashboard.Store{DB: db},
			DashboardActions:    dashboard.Store{DB: db},
			GoogleAccounts:      google.AccountRepository{Pool: db},
			GoogleOAuth:         googleOAuthSvc,
			Ads:                 adsService,
			GA4:                 ga4Svc,
			GA4Setup:            ga4Setup,
			GSC:                 gscService,
			GSCConnections:      buildGSCConnectionOperations(db, googleAPIClient, googleOAuthSvc != nil),
			ProjectMarkets:      domain.ProjectMarketRepository{DB: db},
			Locations:           locationSvc,
			Audit:               auditSvc,
			AuditShares:         audit.NewShareStore(db, nil),
			AuditLimiter:        emailauth.RedisLimiter{Client: rdb},
			RankTracking:        rankTrackingService,
			RankChecks:          rankChecks,
			Projects:            &projects.Service{Store: projects.Repository{DB: db}, Plans: billingRoutes},
			ContentEditor:       &contenteditor.Repository{DB: db},
			Plagiarism:          buildPlagiarism(cfg, db, spendGuard),
			ContentAuthors:      contentAuthors,
			LinkSuggest:         linkSuggestSvc,
			LocalVisibility:     localVisibility,
			SitePublish:         sitePublish,
			SiteFix:             siteFix,
			IndexNow:            indexNowService,
			ContentWriter:       buildContentWriter(cfg, logger, spendGuard.AIMeter(spend.AIWriting, "openrouter/"+contenteditor.WriterModel), billingRoutes.Gate(planCatalog.AIWriting), db),
			ContentBriefs:       buildContentBriefs(db, rankSerpClient),
			Opportunities:       opportunitiesSvc,
			Analyst:             analystSvc,
			ProjectsRepo:        projects.Repository{DB: db},
			ContentImages:       contentImages,
			ContentImageLimiter: contenteditor.RedisImageUploadLimiter{Client: rdb},
			EmailAuth:           emailAuthSvc,
			APIKeys:             &apikeys.Service{DB: db, Auth: authService, Logger: logger},
			Onboarding:          &onboarding.Service{Store: onboarding.Repository{DB: db}},
			Team:                &team.Service{Limits: billingRoutes, DB: db, Redis: rdb, LoopsAPIKey: cfg.LoopsAPIKey, InvitationTemplateID: cfg.LoopsInvitationTemplateID, BaseURL: cfg.BetterAuthURL},
			CrawlerAccess:       crawlerAccessSvc,
			Activation:          &activation.Service{Store: activation.Repository{DB: db}},
			SiteReports:         siteReports,
			ReportLayouts:       sitereport.LayoutStore{DB: db},
			ReportSchedules:     reportSchedules,
			Reports:             reportsSvc,
			Support:             supportSvc,
			Referrals:           &referrals.Service{DB: db},
			Careers:             &careers.Service{DB: db},
			CareersLimiter:      emailauth.RedisLimiter{Client: rdb},
			Customers:           customersSvc,
			Staff: &staff.Deps{
				Staff:   customersSvc,
				Stats:   staff.Stats{DB: db, StaffEmails: cfg.StaffEmails},
				Actions: staff.Actions{DB: db, StaffEmails: cfg.StaffEmails},
				Billing: billingSvc,
			},
			PublicURL:               cfg.PublicURL,
			ContentWriterConfigured: strings.TrimSpace(cfg.OpenRouterAPIKey) != "",
			Credits:                 credits,
			MCP:                     mcpDeps,
			SavedKeywords:           savedKeywordsSvc,
			ProjectContext:          projectContextSvc,
			KeywordResearch:         keywordResearch,
			Site:                    pages,
			FreeAudit:               freeaudit.New(freeChecker, rdb, emailauth.RedisLimiter{Client: rdb}, logger),
			FreeAuditLogo:           site.ReportLogoPNG(),
			Country:                 country,
			StaticDir:               cfg.StaticDir,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", cfg.Addr)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	logger.Info("shutting down")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	if err := <-serveErr; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}

func planGateService(environment string, payments, readOnly *billing.Service) *billing.Service {
	if payments != nil {
		return payments
	}
	if environment == "production" {
		return readOnly
	}
	return nil
}

// buildSitePublish wires publishing to customers' websites. Their passwords
// are encrypted with a key derived from BETTER_AUTH_SECRET: rotating that
// secret means every customer reconnects their website.
func buildSitePublish(cfg config.Config, db *pgxpool.Pool) (*sitepublish.Service, error) {
	derived := sha256.Sum256([]byte("uplumo-site-credentials-v1:" + cfg.BetterAuthSecret))
	cipher, err := google.NewTokenCipher("site-v1", base64.StdEncoding.EncodeToString(derived[:]))
	if err != nil {
		return nil, fmt.Errorf("configure site credential encryption: %w", err)
	}
	return &sitepublish.Service{
		Store:     sitepublish.Repository{DB: db},
		Drafts:    contenteditor.Repository{DB: db},
		Cipher:    cipher,
		WordPress: sitepublish.WordPress{HTTP: audit.NewGuard().NewClient(30 * time.Second)},
		Authors:   &contentauthors.Repository{DB: db},
	}, nil
}

// buildSiteFix wires fixing page titles and descriptions on Webflow, Wix and
// Shopify. Tokens are encrypted like site passwords, under their own derived
// key.
// siteIntegrations lists fix-it's platforms for the landing page, marking
// those customers cannot connect yet as coming soon.
func siteIntegrations(livePlatforms []string) site.Integrations {
	live := map[string]bool{}
	for _, p := range livePlatforms {
		live[p] = true
	}
	var out site.Integrations
	for _, p := range sitefix.Platforms() {
		out = append(out, site.Integration{ID: p, Name: sitefix.PlatformName(p), Soon: !sitefix.OpenToCustomers(p, live)})
	}
	return out
}

func buildSiteFix(cfg config.Config, db *pgxpool.Pool) (*sitefix.Service, error) {
	derived := sha256.Sum256([]byte("uplumo-site-fix-v1:" + cfg.BetterAuthSecret))
	cipher, err := google.NewTokenCipher("site-fix-v1", base64.StdEncoding.EncodeToString(derived[:]))
	if err != nil {
		return nil, fmt.Errorf("configure site fix encryption: %w", err)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	providers := map[string]sitefix.Provider{sitefix.PlatformWebflow: sitefix.Webflow{HTTP: client}}
	if cfg.WixAppID != "" && cfg.WixAppSecret != "" {
		wix := sitefix.NewWix(cfg.WixAppID, cfg.WixAppSecret, client)
		wix.ShareURLID = cfg.WixShareURLID
		providers[sitefix.PlatformWix] = wix
	}
	if cfg.ShopifyClientID != "" && cfg.ShopifyClientSecret != "" {
		providers[sitefix.PlatformShopify] = sitefix.NewShopify(cfg.ShopifyClientID, cfg.ShopifyClientSecret, client)
	}
	stateKey := sha256.Sum256([]byte("uplumo-site-fix-state-v1:" + cfg.BetterAuthSecret))
	public := ""
	if cfg.PublicURL != nil {
		public = cfg.PublicURL.String()
	}
	live := map[string]bool{}
	for _, p := range cfg.SiteFixLivePlatforms {
		live[p] = true
	}
	return &sitefix.Service{
		Repo:      sitefix.Repository{DB: db},
		Cipher:    cipher,
		Providers: providers,
		Live:      live,
		States:    sitefix.States{Key: stateKey[:]},
		PublicURL: public,
	}, nil
}

func buildContentWriter(cfg config.Config, logger *slog.Logger, meter contenteditor.WriterMeter, plans contenteditor.WriterPlanAccess, db *pgxpool.Pool) contenteditor.WriterService {
	if strings.TrimSpace(cfg.OpenRouterAPIKey) == "" {
		return nil
	}
	return &contenteditor.WriterAgent{
		LLM:     &openrouter.Client{APIKey: cfg.OpenRouterAPIKey},
		Meter:   meter,
		Plans:   plans,
		Logger:  logger,
		Reviews: &contenteditor.PostgresAnalysisCache{DB: db, Logger: logger},
	}
}

// localTickInterval is how often due weekly watches start and lost runs finish.
const localTickInterval = 15 * time.Minute

// buildLocalVisibility wires Local Visibility and starts its collect workers
// and weekly-watch ticker. Without a DataForSEO key it is off (nil).
func buildLocalVisibility(ctx context.Context, cfg config.Config, logger *slog.Logger, db *pgxpool.Pool, dfClient *dataforseo.Client, meter localvisibility.Meter, gateSvc *billing.Service) (*localvisibility.Service, error) {
	if dfClient == nil {
		return nil, nil
	}
	queue, err := jobs.New(db)
	if err != nil {
		return nil, fmt.Errorf("create local visibility job queue: %w", err)
	}
	svc := &localvisibility.Service{Store: localvisibility.Store{DB: db}, Client: dfClient, Queue: queue, Logger: logger}
	if strings.TrimSpace(cfg.OpenRouterAPIKey) != "" {
		svc.LLM, svc.Meter = &openrouter.Client{APIKey: cfg.OpenRouterAPIKey}, meter
	}
	var plans localvisibility.PaidPlans
	if gateSvc != nil {
		plans = gateSvc.Gate(planCatalog.LocalVisibility)
	}
	worker := jobs.Worker{Queue: queue, QueueName: localvisibility.QueueName, Handle: svc.JobHandler(), Lease: time.Minute, PollInterval: 2 * time.Second}
	for range 2 {
		go worker.RunSupervised(ctx, logger)
	}
	go func() {
		timer := time.NewTicker(localTickInterval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if err := svc.Tick(ctx, plans); err != nil && ctx.Err() == nil {
					logger.Error("local visibility tick failed", "err", err)
				}
			}
		}
	}()
	return svc, nil
}

// buildAISentiment wires answer sentiment; nil without an OpenRouter key, so
// its route answers 503 instead of failing at click time.
func buildAISentiment(cfg config.Config, logger *slog.Logger, db *pgxpool.Pool, meter billing.AIMeter, plans aisearch.PaidPlans) *aisearch.Sentiment {
	if strings.TrimSpace(cfg.OpenRouterAPIKey) == "" {
		return nil
	}
	return &aisearch.Sentiment{DB: db, LLM: &openrouter.Client{APIKey: cfg.OpenRouterAPIKey}, Meter: meter, Plans: plans, Logger: logger}
}

// buildContentBriefs wires search briefs. Without DataForSEO there is no
// brief service; the route then answers "not available yet". It returns a nil
// interface, never a typed nil, so that check works.
// dfClient is the long-timeout client: the brief's SERP resolves Google's
// redirect links, which can add 40 s, and a call cut off by the default 60 s
// leaves a paid outcome unknown (live, 19 Dec 2026). The brief request's own
// deadline still bounds the wait.
func buildContentBriefs(db *pgxpool.Pool, dfClient *dataforseo.Client) contenteditor.BriefGetter {
	if dfClient == nil {
		return nil
	}
	return contenteditor.BriefService{
		Cache:    contenteditor.PostgresBriefCache{DB: db},
		Provider: contenteditor.DataForSEOBriefProvider{Client: dfClient},
	}
}

// buildOpportunities wires the weekly SEO opportunities and starts their
// scheduler. It needs Search Console (Google sign-in); without a DataForSEO key
// it still finds opportunities from Search Console, at no cost. It returns
// nil, never a typed nil, when it is off.
func buildOpportunities(ctx context.Context, logger *slog.Logger, db *pgxpool.Pool, gscSvc *gsc.Service, gate *billing.Service, credits *billing.CreditLedgerService, readOnly *billing.Service, dfClient *dataforseo.Client) *opportunities.Service {
	if gscSvc == nil {
		return nil
	}
	svc := &opportunities.Service{
		Store: opportunities.Store{DB: db}, Source: gscSvc, Connections: gsc.ConnectionRepository{DB: db},
		// The SSRF guard refuses private and internal addresses at dial time.
		Drafts:  contenteditor.Repository{DB: db},
		Pages:   &contenteditor.PageImporter{Client: audit.NewGuard().NewClient(10 * time.Second), Logger: logger},
		Logger:  logger,
		Context: ctx,
	}
	if gate != nil {
		svc.Plans, svc.Credits, svc.Unlimited = gate, credits, readOnly.IsUnlimited
	}
	if dfClient != nil {
		svc.Enricher = &opportunities.Enricher{Client: dfClient, Logger: logger}
	}
	go (&opportunities.Ticker{Service: svc, Logger: logger}).Run(ctx)
	return svc
}

// buildAnalyst wires GrowMy, the weekly SEO analyst. Briefs are written from
// free reads only. Without the Loops template GrowMy still previews briefs on
// screen and sends nothing.
func buildAnalyst(cfg config.Config, logger *slog.Logger, db *pgxpool.Pool, gscSvc *gsc.Service, ga4Svc *ga4.Service, ranks *ranktracking.Service, aiTracking *aisearch.Tracking, gate *billing.Service) *analyst.Service {
	svc := &analyst.Service{
		DB: db, Logger: logger, PublicURL: cfg.PublicURL.String(),
		// GrowMy's ADK sessions: one per question, kept in Postgres.
		Sessions: adksession.New(db),
		Reader: analyst.Services{GSC: gscSvc, GA4: ga4Svc, Ranks: ranks, Opps: &opportunities.Store{DB: db}, Audits: audit.NewRepository(db),
			AI: func(ctx context.Context, org, projectID string) (*sitereport.AIVisibility, error) {
				return sitereport.AITracking{Service: aiTracking}.Read(ctx, org, projectID, time.Time{}) // the newest check
			}},
	}
	if gate != nil {
		// GrowMy is a paid add-on (owner, 9 Dec 2026), not part of any plan.
		svc.Plans = gate.RifzaGate()
		pack, _ := planCatalog.GetPack(planCatalog.RifzaPackID)
		svc.AddOnStatus = func(ctx context.Context, org string) (analyst.AddOn, error) {
			access, err := gate.RifzaStatus(ctx, org)
			return analyst.AddOn{
				Active: access.Active, ActiveUntil: access.ActiveUntil, CreditsLeft: access.CreditsLeft, Unlimited: access.Unlimited,
				Pack: analyst.AddOnPack{ID: pack.ID, PriceINR: int(pack.PriceINR), PriceUSD: int(pack.PriceUSD), Days: pack.RifzaDays, Credits: pack.RifzaCredits},
			}, err
		}
	}
	if cfg.LoopsAPIKey != "" && cfg.LoopsAnalystTemplateID != "" {
		svc.Mailer, svc.TemplateID = email.LoopsClient{APIKey: cfg.LoopsAPIKey}, cfg.LoopsAnalystTemplateID
		svc.RenewTemplateID = cfg.LoopsRifzaRenewTemplateID
		if svc.RenewTemplateID == "" {
			logger.Warn("GrowMy renewal reminders not configured; set LOOPS_TRANSACTIONAL_RIFZA_RENEW_ID")
		}
	} else {
		logger.Warn("GrowMy weekly emails not configured; they stay off until LOOPS_TRANSACTIONAL_ANALYST_WEEKLY_ID and LOOPS_API_KEY are set")
	}
	return svc
}

// rankTickInterval is how often the rank tracking scheduler looks for due checks.
const rankTickInterval = 5 * time.Minute

// buildEmailAuth wires the email and password routes. They need the public
// URL; email verification and password reset need Loops, and without it those
// two features answer "not enabled".
func buildEmailAuth(cfg config.Config, logger *slog.Logger, db *pgxpool.Pool, rdb *redis.Client, sessions *auth.Service) *emailauth.Service {
	if cfg.BetterAuthURL == nil {
		return nil
	}
	svc := emailauth.Service{
		DB: db, Sessions: emailauth.AuthSessions{Auth: sessions}, Logger: logger,
		Limiter:  emailauth.RedisLimiter{Client: rdb},
		ClientIP: func(r *http.Request) string { return httpx.ClientIP(r, cfg.TrustedProxyCIDRs) },
		Cfg: emailauth.Config{
			Secret: cfg.BetterAuthSecret, BaseURL: cfg.BetterAuthURL,
			BypassEmailVerification: cfg.BypassEmailVerification,
			BlockDisposableEmail:    true,
		},
	}
	if cfg.LoopsAPIKey != "" && cfg.LoopsVerifyEmailTemplateID != "" && cfg.LoopsResetPasswordTemplateID != "" {
		svc.Mailer = emailauth.LoopsMailer{
			Client:           email.LoopsClient{APIKey: cfg.LoopsAPIKey},
			VerifyTemplateID: cfg.LoopsVerifyEmailTemplateID,
			ResetPasswordID:  cfg.LoopsResetPasswordTemplateID,
		}
	}
	if cfg.GoogleClientID != "" && cfg.GoogleClientSecret != "" {
		svc.Google = &emailauth.GoogleProvider{ClientID: cfg.GoogleClientID, ClientSecret: cfg.GoogleClientSecret}
	}
	if cfg.TurnstileSecretKey != "" {
		svc.Captcha = emailauth.Turnstile{Secret: cfg.TurnstileSecretKey}
	}
	return emailauth.New(svc)
}

func buildGSCService(db *pgxpool.Pool, rdb *redis.Client, api *google.APIClient) *gsc.Service {
	if api == nil {
		return nil
	}
	repository := gsc.ConnectionRepository{DB: db}
	service := &gsc.Service{
		Connections: repository,
		Scopes:      repository,
		// Sitemap files live on the customer's server: the guarded client
		// refuses private addresses and never follows redirects by itself.
		SitemapHTTP: audit.NewGuard().NewClient(15 * time.Second),
		NewClient: func(userID, accountID string) gsc.SearchClient {
			return &gsc.Client{API: api, UserID: userID, AccountID: accountID}
		},
	}
	if rdb != nil {
		service.Cache = gsc.RedisCache{Client: rdb}
	}
	return service
}

func buildGSCConnectionOperations(db *pgxpool.Pool, api *google.APIClient, oauthConfigured bool) *gsc.ConnectionOperations {
	repository := gsc.PropertyRepository{DB: db}
	operations := &gsc.ConnectionOperations{
		Connections: repository,
		Grants:      repository,
		Manager:     repository,
		OAuthReady:  oauthConfigured,
	}
	if api != nil {
		operations.NewClient = func(userID, accountID string) gsc.SearchConsoleClient {
			return &gsc.Client{API: api, UserID: userID, AccountID: accountID}
		}
	}
	return operations
}

// buildRankChecks starts the rank check worker and returns the service that
// queues checks. Without a DataForSEO key it returns nil and the check route
// answers 503. Checks run ungated only in self-hosted development.
func buildRankChecks(ctx context.Context, logger *slog.Logger, db *pgxpool.Pool, billingSvc *billing.Service, dfClient, serpClient *dataforseo.Client) (*ranktracking.Checks, error) {
	if dfClient == nil {
		return nil, nil
	}
	queue, err := jobs.New(db)
	if err != nil {
		return nil, fmt.Errorf("create rank check job queue: %w", err)
	}
	store := ranktracking.Store{DB: db}
	var plans ranktracking.PaidPlans
	var depthLimits ranktracking.SerpDepthLimits
	if billingSvc != nil {
		plans = billingSvc.Gate(planCatalog.RankTracking)
		depthLimits = billingSvc
	}
	checks := &ranktracking.Checks{
		Repo: store, Results: store, Runs: store, Serp: ranktracking.DataForSEOSerp{Client: serpClient},
		Queued: ranktracking.DataForSEOSerp{Client: serpClient}, Tasks: store,
		Scheduler: ranktracking.QueueScheduler{Queue: queue}, Plans: plans, DepthLimits: depthLimits, Logger: logger, Now: time.Now,
		Labs: dfClient, Reports: store,
	}
	worker := jobs.Worker{
		Queue: queue, QueueName: ranktracking.QueueName, Handle: checks.JobHandler(),
		Lease: time.Minute, PollInterval: 2 * time.Second,
	}
	go worker.RunSupervised(ctx, logger)
	// Every instance ticks: each due config is claimed with a compare-and-set,
	// so only one of them starts it.
	ticker := &ranktracking.Ticker{
		Store: store, Starter: checks, Plans: plans, Logger: logger,
		Schedule: ranktracking.Scheduler{Now: time.Now, Rand: ranktracking.CryptoRand},
	}
	go func() {
		timer := time.NewTicker(rankTickInterval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				if _, err := ticker.Tick(ctx); err != nil && ctx.Err() == nil {
					logger.Error("rank tracking scheduler tick failed", "err", err)
				}
			}
		}
	}()
	return checks, nil
}

// buildAuditService wires the audit engine: the SSRF-guarded crawler, the
// Lighthouse provider, the Postgres-backed job scheduler and the background
// worker that runs audits.
func buildAuditService(ctx context.Context, logger *slog.Logger, db *pgxpool.Pool, rdb *redis.Client, billingSvc *billing.Service, pageSpeedAPIKey, cruxAPIKey string, crawlerAccess audit.CrawlerAccessResolver, dfClient *dataforseo.Client) (*audit.Service, error) {
	repository := audit.NewRepository(db)
	progress := audit.NewProgress(rdb)
	guard := audit.NewGuard()
	crawler := audit.NewCrawler(audit.CrawlerOptions{Guard: guard})

	var lighthouseProvider audit.LighthouseProvider
	if pageSpeedAPIKey != "" {
		lighthouseProvider = audit.NewPageSpeedProvider(pageSpeedAPIKey, audit.RedisPageSpeedQuota{Client: rdb})
	}
	var fieldData audit.FieldDataProvider
	if cruxAPIKey != "" {
		fieldData = audit.NewCrUXProvider(cruxAPIKey, audit.RedisFieldDataCache{Client: rdb}, logger)
	}
	var renderer audit.JavaScriptRenderer
	if dfClient != nil {
		renderer = audit.DataForSEORenderer{Client: dfClient}
	}

	queue, err := jobs.New(db)
	if err != nil {
		return nil, fmt.Errorf("create audit job queue: %w", err)
	}

	// Live deployments gate audits even when checkout is unavailable; a
	// self-hosted development server without billing runs audits ungated.
	var plans audit.PaidPlans
	if billingSvc != nil {
		plans = billingSvc.Gate(planCatalog.FullAudit)
	}

	service := audit.NewService(audit.ServiceConfig{
		Repository: repository, Progress: progress, Guard: guard, Crawler: crawler,
		Lighthouse: lighthouseProvider, Scheduler: audit.NewQueueScheduler(queue), Plans: plans,
		Resolver: crawlerAccess, Renderer: renderer,
		RendererMaxCredits: billing.ActionMaxCredits(spend.SiteAudit, billing.ActionJavaScriptRender),
		Hosted:             billingSvc != nil, Env: os.Getenv, Logger: logger,
	})

	startAuditWorker(ctx, logger, queue, db, rdb, repository, progress, guard, crawler, lighthouseProvider, fieldData, crawlerAccess, renderer)
	return service, nil
}

// startAuditWorker consumes audits from the jobs queue until ctx ends. The
// worker's jobs are at-least-once, so a crashed worker's audit is retried and
// its deterministic row ids keep the retry idempotent.
func startAuditWorker(ctx context.Context, logger *slog.Logger, queue *jobs.Queue, db *pgxpool.Pool, rdb *redis.Client, repository *audit.Repository, progress *audit.Progress, guard *audit.Guard, crawler *audit.Crawler, lighthouseProvider audit.LighthouseProvider, fieldData audit.FieldDataProvider, crawlerAccess audit.CrawlerAccessResolver, renderer audit.JavaScriptRenderer) {
	externalChecks := audit.NewExternalChecks(queue, db, repository, guard, rdb, logger)
	runner := audit.NewRunner(audit.RunnerConfig{
		Repository: repository, Progress: progress, Guard: guard, Crawler: crawler,
		Lighthouse: lighthouseProvider, FieldData: fieldData, Renderer: renderer, Logger: logger, Resolver: crawlerAccess, ExternalChecks: externalChecks,
	})
	worker := jobs.Worker{
		Queue: queue, QueueName: audit.AuditQueueName, Handle: audit.RunnerHandler(runner),
		Lease: time.Minute, PollInterval: 2 * time.Second,
	}
	go worker.RunSupervised(ctx, logger)
	// Separate workers ensure third-party responses never hold an audit worker.
	for range 4 {
		externalWorker := jobs.Worker{
			Queue: queue, QueueName: audit.ExternalChecksQueue, Handle: externalChecks.Handler(),
			Lease: time.Minute, PollInterval: 2 * time.Second,
		}
		go externalWorker.RunSupervised(ctx, logger)
	}
}

// newDashboardOverview leaves Backlinks as a nil interface when DataForSEO is
// not configured. Assigning the nil *backlinks.Service directly would make the
// interface non-nil and panic on the first refresh.
func newDashboardOverview(db *pgxpool.Pool, backlinksSvc *backlinks.Service) *dashboardoverview.Service {
	svc := &dashboardoverview.Service{Store: dashboardoverview.Repository{DB: db}}
	if backlinksSvc != nil {
		svc.Backlinks = backlinksSvc
	}
	return svc
}

// growmyAudits lets GrowMy start the site audits the owner approves, with
// the same plan limits as the Site Audit screen.
type growmyAudits struct{ svc *audit.Service }

func (a growmyAudits) Start(ctx context.Context, org, projectID, userID, startURL string) (string, error) {
	tier, err := a.svc.ResolveAuditLimitTier(ctx, org)
	if err == nil {
		var res audit.StartAuditResult
		res, err = a.svc.StartAudit(ctx, audit.StartAuditInput{ActorUserID: userID, OrganizationID: org, ProjectID: projectID, StartURL: startURL, LighthouseStrategy: audit.LighthouseAuto, LimitTier: tier})
		if err == nil {
			return res.AuditID, nil
		}
	}
	switch {
	case errors.Is(err, audit.ErrPaymentRequired):
		return "", analyst.ValidationError("Site audits need a paid plan.")
	case errors.Is(err, audit.ErrAuditAlreadyRunning), errors.Is(err, audit.ErrAuditCapacityReached):
		return "", analyst.ValidationError("Another site audit is running. Try again when it finishes.")
	case errors.Is(err, audit.ErrStartURLInvalid), errors.Is(err, audit.ErrCrawlTargetBlocked):
		return "", analyst.ValidationError("The website's address cannot be crawled. Check it in the project settings.")
	}
	return "", err
}

func (a growmyAudits) Status(ctx context.Context, auditID, projectID string) (string, error) {
	st, err := a.svc.GetStatus(ctx, auditID, projectID)
	return st.Status, err
}

// growmySiteTools gives GrowMy the website's other free reads and Fix-it's
// title change. Each is left out when its feature is not set up.
func growmySiteTools(backlinksSvc *backlinks.Service, local *localvisibility.Service, fix *sitefix.Service, logger *slog.Logger) analyst.SiteTools {
	// The page reader shares the content editor's SSRF guard: private and
	// internal addresses are refused at dial time.
	pages := &contenteditor.PageImporter{Client: audit.NewGuard().NewClient(10 * time.Second), Logger: logger}
	tools := analyst.SiteTools{
		ReadPage: func(ctx context.Context, pageURL, domain string) (any, error) {
			return pages.Read(ctx, pageURL, domain)
		},
	}
	if backlinksSvc != nil {
		tools.SavedBacklinks = func(ctx context.Context, org, domain string) (any, bool, error) {
			return backlinksSvc.SavedOverview(ctx, org, domain)
		}
	}
	if local != nil {
		tools.LocalVisibility = func(ctx context.Context, projectID string) (any, error) { return local.Overview(ctx, projectID) }
	}
	if fix != nil {
		tools.FixPages = func(ctx context.Context, org, projectID string) (any, error) { return fix.Pages(ctx, org, projectID) }
		tools.ApplyFix = func(ctx context.Context, org, projectID, userID, pageID, title, description string) (any, error) {
			in := sitefix.ApplyInput{PageID: pageID}
			if title != "" {
				in.Title = &title
			}
			if description != "" {
				in.Description = &description
			}
			return fix.Apply(ctx, org, projectID, userID, in)
		}
	}
	return tools
}

// buildPlagiarism wires the content editor's plagiarism check (Copyscape
// Premium, priced by length). Off without Copyscape credentials.
func buildPlagiarism(cfg config.Config, db *pgxpool.Pool, guard spend.Guard) *plagiarism.Service {
	if cfg.CopyscapeUser == "" || cfg.CopyscapeAPIKey == "" {
		return nil
	}
	return &plagiarism.Service{
		DB:        db,
		Copyscape: &plagiarism.Copyscape{Endpoint: "https://www.copyscape.com/api/", User: cfg.CopyscapeUser, Key: cfg.CopyscapeAPIKey, Client: &http.Client{Timeout: 70 * time.Second}},
		Guard:     guard,
		Credits:   billing.CreditsForUSD,
	}
}
