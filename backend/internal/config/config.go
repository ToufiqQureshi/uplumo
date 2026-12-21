// Package config loads the server configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strconv"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// Config is the validated server configuration.
type Config struct {
	// Addr is the TCP address the HTTP server listens on, e.g. ":8080".
	Addr string
	// DatabaseURL is the Postgres connection string.
	DatabaseURL string
	// RedisURL is the Redis connection string, e.g. "redis://localhost:6379/0".
	RedisURL string
	// BetterAuthSecret is the legacy app's BETTER_AUTH_SECRET, which signs the
	// session cookie.
	BetterAuthSecret string
	// GoogleClientID and GoogleClientSecret configure incremental GSC/GA4 consent.
	GoogleClientID string
	// GoogleAdsEnabled turns Uplumo Ads on (GOOGLE_ADS_ENABLED=true). Google's
	// access level belongs to the Cloud project of the OAuth client; there is
	// no developer token any more.
	GoogleAdsEnabled bool
	// CopyscapeUser and CopyscapeAPIKey turn the content editor's
	// plagiarism check on (Copyscape Premium); without both it is off.
	CopyscapeUser        string
	CopyscapeAPIKey      string
	GoogleAdsLiveEnabled bool
	GoogleClientSecret   string
	// GoogleTokenEncryptionKey is an optional base64 AES-256 key. When empty,
	// the server derives a domain-separated key from BETTER_AUTH_SECRET.
	GoogleTokenEncryptionKey string
	// StaticDir is the built React app (Vite output) the server serves for
	// every page it does not render itself. Default: dist.
	StaticDir string
	// PublicURL is the site's public origin, e.g. https://uplumo.com. The
	// landing and pricing pages build canonical and Open Graph URLs from it.
	PublicURL *url.URL
	// BetterAuthURL is the hosted app origin used for invitation links.
	BetterAuthURL *url.URL
	// Razorpay is the payment configuration, nil when billing is off.
	Razorpay *Razorpay
	// Paddle sells in US dollars outside India; nil when everyone pays in
	// rupees.
	Paddle *Paddle
	// DataForSEOAPIKey is the base64 "login:password" of the DataForSEO
	// account behind AI search. Empty turns those endpoints off.
	DataForSEOAPIKey string
	// PageSpeedAPIKey is the Google Cloud API key for PageSpeed Insights, which
	// runs the site audit's Lighthouse checks for free. Empty skips them.
	PageSpeedAPIKey string
	// CrUXAPIKey is the Google Cloud API key for the Chrome UX Report API,
	// the source of real-visitor data on audits. Empty falls back to what
	// PageSpeed Insights still embeds. It may be the same key as
	// PageSpeedAPIKey if both APIs are enabled on it.
	CrUXAPIKey string
	// OpenRouterAPIKey is Uplumo's own model key for AI writing and other AI features.
	OpenRouterAPIKey string
	// StaffEmails are the people whose own workspaces are never limited by a
	// plan, lower case.
	StaffEmails []string
	// ProviderDailyLimitUSD stops every paid DataForSEO and AI request, for
	// all workspaces, once today's (UTC) provider spend reaches it.
	ProviderDailyLimitUSD float64
	// Loops configures hosted teammate invitation email.
	LoopsAPIKey                  string
	LoopsInvitationTemplateID    string
	LoopsSupportReportTemplateID string
	// LoopsSupportReplyTemplateID carries a staff reply to the customer.
	LoopsSupportReplyTemplateID  string
	LoopsMonthlyReportTemplateID string
	// LoopsAnalystTemplateID is GrowMy's weekly brief email; without it GrowMy
	// still previews briefs on screen but sends nothing.
	LoopsAnalystTemplateID string
	// LoopsRifzaRenewTemplateID reminds owners to renew the GrowMy add-on.
	LoopsRifzaRenewTemplateID string
	// RifzaModel overrides the OpenRouter model of GrowMy's chat.
	RifzaModel string
	// Fix-it apps: each platform connects only when its app's credentials
	// are set.
	WixAppID            string
	WixAppSecret        string
	WixShareURLID       string
	ShopifyClientID     string
	ShopifyClientSecret string
	// SiteFixLivePlatforms are the app-install platforms (wix, shopify)
	// whose app is approved and listed, so customers may connect them.
	// Until then the screen shows them as coming soon; staff can still
	// install, to test.
	SiteFixLivePlatforms []string
	// Loops templates for the sign-up verification and password reset emails.
	LoopsVerifyEmailTemplateID   string
	LoopsResetPasswordTemplateID string
	// TurnstileSecretKey turns on the sign-up captcha when set.
	TurnstileSecretKey string
	// OpenAIAppsChallenge is the public verification token served at
	// /.well-known/openai-apps-challenge; unset means the path is a 404.
	OpenAIAppsChallenge string
	// BypassEmailVerification skips email verification (development only).
	BypassEmailVerification bool
	// SentryDSN turns on error reporting to Sentry when set.
	SentryDSN string
	// Environment names where the server runs in error reports: production
	// on a live site, development anywhere else.
	Environment string
	// Release is the deployed commit, which Railway provides.
	Release string
	// TrustedProxyCIDRs are peers allowed to supply client IP headers.
	TrustedProxyCIDRs []netip.Prefix
	// SupabaseStorage configures the optional public media bucket used by
	// editor uploads. The service role key stays on the server.
	SupabaseStorage *SupabaseStorage
}

// SupabaseStorage contains the project API URL, server-only service key and
// public bucket used for editorial images.
type SupabaseStorage struct {
	URL                *url.URL
	ServiceRoleKey     string
	ContentImageBucket string
}

// Razorpay holds the Razorpay credentials and the plans sold in rupees, to
// customers in India.
type Razorpay struct {
	KeyID         string
	KeySecret     string
	WebhookSecret string
	// PlanIDs maps a plan ("basic", "pro", "business") to the Razorpay plan
	// that bills it. A plan without an id cannot be bought.
	PlanIDs map[string]string
}

// Paddle holds the Paddle credentials and prices, for customers outside
// India, who pay in US dollars.
type Paddle struct {
	APIKey string
	// ClientToken is the public token Paddle.js in the browser uses.
	ClientToken   string
	WebhookSecret string
	// PriceIDs maps each plan id and pack id to the Paddle price that bills
	// it.
	PriceIDs map[string]string
}

const (
	defaultPort = 8080
	// minSecretLength matches the legacy app's own check on BETTER_AUTH_SECRET.
	minSecretLength = 32
)

// Load builds a Config from getenv, which is os.Getenv in production and a
// map lookup in tests.
func Load(getenv func(string) string) (Config, error) {
	databaseURL := getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	redisURL := getenv("REDIS_URL")
	if redisURL == "" {
		return Config{}, errors.New("REDIS_URL is required")
	}

	secret := getenv("BETTER_AUTH_SECRET")
	if len(secret) < minSecretLength {
		return Config{}, fmt.Errorf("BETTER_AUTH_SECRET must be at least %d characters", minSecretLength)
	}

	staticDir := strings.TrimSpace(getenv("STATIC_DIR"))
	if staticDir == "" {
		staticDir = "dist"
	}

	public, err := url.Parse(getenv("PUBLIC_URL"))
	if err != nil || (public.Scheme != "http" && public.Scheme != "https") || public.Host == "" ||
		(public.Path != "" && public.Path != "/") || public.RawQuery != "" || public.Fragment != "" || public.User != nil {
		return Config{}, errors.New("PUBLIC_URL must be an http or https origin such as https://uplumo.com, without a path")
	}
	public.Path = ""
	betterAuthURL := public
	if raw := strings.TrimSpace(getenv("BETTER_AUTH_URL")); raw != "" {
		parsed, err := url.Parse(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.Fragment != "" {
			return Config{}, errors.New("BETTER_AUTH_URL must be an absolute http or https origin")
		}
		parsed.Path = ""
		betterAuthURL = parsed
	}

	pdl, err := loadPaddle(getenv)
	if err != nil {
		return Config{}, err
	}
	rzp, err := loadRazorpay(getenv)
	if err != nil {
		return Config{}, err
	}
	var trusted []netip.Prefix
	if raw := strings.TrimSpace(getenv("TRUSTED_PROXY_CIDRS")); raw != "" {
		for part := range strings.SplitSeq(raw, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(part))
			if err != nil {
				return Config{}, fmt.Errorf("TRUSTED_PROXY_CIDRS contains invalid CIDR %q: %w", part, err)
			}
			if prefix.Bits() == 0 {
				return Config{}, errors.New("TRUSTED_PROXY_CIDRS cannot trust every address")
			}
			trusted = append(trusted, prefix.Masked())
		}
	}

	port := defaultPort
	if raw := getenv("PORT"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 65535 {
			return Config{}, fmt.Errorf("PORT must be a number from 1 to 65535, got %q", raw)
		}
		port = parsed
	}

	var siteFixLive []string
	for p := range strings.SplitSeq(getenv("SITE_FIX_LIVE_PLATFORMS"), ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			siteFixLive = append(siteFixLive, p)
		}
	}

	var staffEmails []string
	for email := range strings.SplitSeq(getenv("STAFF_EMAILS"), ",") {
		if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
			staffEmails = append(staffEmails, email)
		}
	}

	dailyLimit := 100.0
	if raw := getenv("PROVIDER_DAILY_LIMIT_USD"); raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil || !(parsed >= 1 && parsed <= 10000) {
			return Config{}, fmt.Errorf("PROVIDER_DAILY_LIMIT_USD must be a number from 1 to 10000, got %q", raw)
		}
		dailyLimit = parsed
	}

	dataForSEOKey := strings.TrimSpace(getenv("DATAFORSEO_API_KEY"))
	openRouterKey := strings.TrimSpace(getenv("OPENROUTER_API_KEY"))
	supabaseStorage, err := loadSupabaseStorage(getenv)
	if err != nil {
		return Config{}, err
	}
	bypassVerification := strings.TrimSpace(getenv("BYPASS_EMAIL_VERIFICATION")) == "true"
	environment := "development"
	if isLive(public) {
		environment = "production"
		if bypassVerification {
			return Config{}, errors.New("BYPASS_EMAIL_VERIFICATION is for local development and cannot be set on a live site")
		}
		// Without billing nothing limits usage, so every lookup would be
		// charged to our provider accounts with no plan behind it.
		if rzp == nil && (dataForSEOKey != "" || openRouterKey != "") {
			return Config{}, errors.New("a live site with DATAFORSEO_API_KEY or OPENROUTER_API_KEY also needs the RAZORPAY_* variables")
		}
	}

	return Config{
		StaffEmails:                  staffEmails,
		ProviderDailyLimitUSD:        dailyLimit,
		Addr:                         fmt.Sprintf(":%d", port),
		DatabaseURL:                  databaseURL,
		RedisURL:                     redisURL,
		BetterAuthSecret:             secret,
		GoogleClientID:               strings.TrimSpace(getenv("GOOGLE_CLIENT_ID")),
		GoogleAdsEnabled:             strings.EqualFold(strings.TrimSpace(getenv("GOOGLE_ADS_ENABLED")), "true"),
		GoogleAdsLiveEnabled:         strings.EqualFold(strings.TrimSpace(getenv("GOOGLE_ADS_LIVE_ENABLED")), "true"),
		CopyscapeUser:                strings.TrimSpace(getenv("COPYSCAPE_USERNAME")),
		CopyscapeAPIKey:              strings.TrimSpace(getenv("COPYSCAPE_API_KEY")),
		GoogleClientSecret:           strings.TrimSpace(getenv("GOOGLE_CLIENT_SECRET")),
		GoogleTokenEncryptionKey:     strings.TrimSpace(getenv("GOOGLE_TOKEN_ENCRYPTION_KEY")),
		StaticDir:                    staticDir,
		PublicURL:                    public,
		BetterAuthURL:                betterAuthURL,
		Razorpay:                     rzp,
		Paddle:                       pdl,
		DataForSEOAPIKey:             dataForSEOKey,
		PageSpeedAPIKey:              strings.TrimSpace(getenv("PAGESPEED_API_KEY")),
		CrUXAPIKey:                   strings.TrimSpace(getenv("CRUX_API_KEY")),
		OpenRouterAPIKey:             openRouterKey,
		LoopsAPIKey:                  strings.TrimSpace(getenv("LOOPS_API_KEY")),
		LoopsSupportReportTemplateID: strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_SUPPORT_REPORT_ID")),
		LoopsSupportReplyTemplateID:  strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_SUPPORT_REPLY_ID")),
		LoopsMonthlyReportTemplateID: strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_MONTHLY_REPORT_ID")),
		LoopsAnalystTemplateID:       strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_ANALYST_WEEKLY_ID")),
		LoopsRifzaRenewTemplateID:    strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_RIFZA_RENEW_ID")),
		RifzaModel:                   strings.TrimSpace(getenv("RIFZA_MODEL")),
		LoopsInvitationTemplateID:    strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_INVITATION_ID")),
		WixAppID:                     strings.TrimSpace(getenv("WIX_APP_ID")),
		WixAppSecret:                 strings.TrimSpace(getenv("WIX_APP_SECRET")),
		WixShareURLID:                strings.TrimSpace(getenv("WIX_SHARE_URL_ID")),
		ShopifyClientID:              strings.TrimSpace(getenv("SHOPIFY_CLIENT_ID")),
		ShopifyClientSecret:          strings.TrimSpace(getenv("SHOPIFY_CLIENT_SECRET")),
		SiteFixLivePlatforms:         siteFixLive,
		LoopsVerifyEmailTemplateID:   strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_VERIFY_EMAIL_ID")),
		LoopsResetPasswordTemplateID: strings.TrimSpace(getenv("LOOPS_TRANSACTIONAL_RESET_PASSWORD_ID")),
		TurnstileSecretKey:           strings.TrimSpace(getenv("TURNSTILE_SECRET_KEY")),
		OpenAIAppsChallenge:          strings.TrimSpace(getenv("OPENAI_APPS_CHALLENGE")),
		BypassEmailVerification:      bypassVerification,
		SentryDSN:                    strings.TrimSpace(getenv("SENTRY_DSN")),
		Environment:                  environment,
		Release:                      strings.TrimSpace(getenv("RAILWAY_GIT_COMMIT_SHA")),
		TrustedProxyCIDRs:            trusted,
		SupabaseStorage:              supabaseStorage,
	}, nil
}

func loadSupabaseStorage(getenv func(string) string) (*SupabaseStorage, error) {
	rawURL := strings.TrimSpace(getenv("SUPABASE_URL"))
	serviceRoleKey := strings.TrimSpace(getenv("SUPABASE_SERVICE_ROLE_KEY"))
	bucket := strings.TrimSpace(getenv("SUPABASE_CONTENT_IMAGE_BUCKET"))
	configured := rawURL != "" || serviceRoleKey != "" || bucket != ""
	if !configured {
		return nil, nil
	}
	if rawURL == "" || serviceRoleKey == "" || bucket == "" {
		return nil, errors.New("SUPABASE_URL, SUPABASE_SERVICE_ROLE_KEY, and SUPABASE_CONTENT_IMAGE_BUCKET must be set together")
	}
	parsedURL, err := url.Parse(rawURL)
	if err != nil || parsedURL.Scheme != "https" || parsedURL.Host == "" || parsedURL.User != nil || parsedURL.RawQuery != "" || parsedURL.Fragment != "" || (parsedURL.Path != "" && parsedURL.Path != "/") {
		return nil, errors.New("SUPABASE_URL must be an https project origin without credentials, path, query, or fragment")
	}
	if strings.Trim(bucket, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-") != "" || strings.ContainsAny(serviceRoleKey, "\r\n") {
		return nil, errors.New("SUPABASE_CONTENT_IMAGE_BUCKET or SUPABASE_SERVICE_ROLE_KEY is invalid")
	}
	parsedURL.Path = ""
	return &SupabaseStorage{URL: parsedURL, ServiceRoleKey: serviceRoleKey, ContentImageBucket: bucket}, nil
}

// isLive reports whether the site is served to the public: over https, on a
// host that is not this machine.
func isLive(public *url.URL) bool {
	host := public.Hostname()
	return public.Scheme == "https" && host != "localhost" && !strings.HasSuffix(host, ".localhost") &&
		host != "127.0.0.1" && host != "::1"
}

// loadRazorpay returns nil when no RAZORPAY_* variable is set, so the server
// runs without billing, and an error when only some are: a half-configured
// payment setup would fail at checkout or drop webhooks.
func loadRazorpay(getenv func(string) string) (*Razorpay, error) {
	names := []string{"RAZORPAY_KEY_ID", "RAZORPAY_KEY_SECRET", "RAZORPAY_WEBHOOK_SECRET"}
	values := make([]string, len(names))
	var missing []string
	for i, name := range names {
		values[i] = getenv(name)
		if values[i] == "" {
			missing = append(missing, name)
		}
	}
	planIDs := map[string]string{}
	for _, plan := range []string{"basic", "pro", "business"} {
		name := "RAZORPAY_PLAN_ID_" + strings.ToUpper(plan)
		if err := readDistinctID(getenv, planIDs, plan, name, "Razorpay plan"); err != nil {
			return nil, err
		}
	}
	switch {
	case len(missing) == len(names) && len(planIDs) == 0:
		return nil, nil
	case len(missing) > 0:
		return nil, fmt.Errorf("set RAZORPAY_KEY_ID, RAZORPAY_KEY_SECRET, RAZORPAY_WEBHOOK_SECRET and a plan id, or none; missing %s", strings.Join(missing, ", "))
	case len(planIDs) == 0:
		return nil, errors.New("set at least one of RAZORPAY_PLAN_ID_BASIC, RAZORPAY_PLAN_ID_PRO, RAZORPAY_PLAN_ID_BUSINESS: without a plan nothing can be bought")
	}
	return &Razorpay{KeyID: values[0], KeySecret: values[1], WebhookSecret: values[2], PlanIDs: planIDs}, nil
}

// readDistinctID reads the provider id in variable name into ids[item]. A
// webhook names only the provider's id, so one id must never stand for two
// items.
func readDistinctID(getenv func(string) string, ids map[string]string, item, name, kind string) error {
	id := strings.TrimSpace(getenv(name))
	if id == "" {
		return nil
	}
	for other, taken := range ids {
		if taken == id {
			return fmt.Errorf("%s is the same %s id as %s's; each needs its own", name, kind, other)
		}
	}
	ids[item] = id
	return nil
}

// paddleItems are the plans and packs sold in dollars: each needs a Paddle
// price in PADDLE_PRICE_ID_<ID>, such as PADDLE_PRICE_ID_PRO, before
// anything is sold in dollars. The server checks each price against the
// catalog at start.
func paddleItems() []string {
	items := plans.Paid()
	for _, pack := range plans.Packs() {
		items = append(items, pack.ID)
	}
	return items
}

// loadPaddle returns nil when no PADDLE_* variable is set, so everyone pays
// in rupees, and an error when the key, token or webhook secret is missing
// while another is set: a half-configured Paddle would take payments whose
// webhooks it cannot read.
func loadPaddle(getenv func(string) string) (*Paddle, error) {
	names := []string{"PADDLE_API_KEY", "PADDLE_CLIENT_TOKEN", "PADDLE_WEBHOOK_SECRET"}
	values := make([]string, len(names))
	var missing []string
	for i, name := range names {
		values[i] = strings.TrimSpace(getenv(name))
		if values[i] == "" {
			missing = append(missing, name)
		}
	}
	priceIDs := map[string]string{}
	for _, item := range paddleItems() {
		if err := readDistinctID(getenv, priceIDs, item, "PADDLE_PRICE_ID_"+strings.ToUpper(item), "Paddle price"); err != nil {
			return nil, err
		}
	}
	switch {
	case len(missing) == len(names) && len(priceIDs) == 0:
		return nil, nil
	case len(missing) > 0:
		return nil, fmt.Errorf("set PADDLE_API_KEY, PADDLE_CLIENT_TOKEN and PADDLE_WEBHOOK_SECRET, or none; missing %s", strings.Join(missing, ", "))
	}
	return &Paddle{APIKey: values[0], ClientToken: values[1], WebhookSecret: values[2], PriceIDs: priceIDs}, nil
}
