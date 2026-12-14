// Package site renders Uplumo's public marketing pages, the landing page
// and the pricing page, and serves their static assets.
//
// The pages hold no per-request data, so they are rendered once by New and
// served from memory: a template bug fails at startup instead of on a
// visitor's request, and serving a page costs a memory copy.
package site

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/aisearch"
	"github.com/toufiqqureshi/uplumo/backend/internal/audit"
	planCatalog "github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

// Prices, limits and features come from the plan catalog, the same list the
// billing API and every plan check read.

// AssetsPrefix is the URL path the embedded static files are served under.
const AssetsPrefix = "/site/"

const (
	name       = "Uplumo"
	signUpPath = "/sign-up"
	// SupportEmail is the address the public pages give for every question.
	SupportEmail = "support@uplumo.com"
	// policyUpdated is the date shown on the legal pages. Change it whenever
	// their text changes.
	policyUpdated = "7 December 2026"
	// operatorName and operatorAddress are the legal name and postal address
	// of whoever runs Uplumo, and supportPhone a support number. The legal
	// and contact pages print each only when it is set. The owner asked for
	// no personal name or number on the site; set a registered business name
	// here if a payment gateway or Google's app review asks for one.
	operatorName    = ""
	operatorAddress = ""
	supportPhone    = ""
	contentType     = "text/html; charset=utf-8"
	// Run only same-origin code and Google's analytics loader. No inline
	// executable script is needed; JSON-LD remains a data block. Forms may
	// submit only to this site (the free audit form).
	contentSecurityPolicy = "default-src 'none'; script-src 'self' https://www.googletagmanager.com; " +
		"connect-src 'self' https://*.google-analytics.com https://*.analytics.google.com https://www.googletagmanager.com; " +
		"style-src 'unsafe-inline'; img-src 'self' https://*.google-analytics.com; font-src 'self'; media-src 'self'; " +
		"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"
)

var (
	//go:embed templates/*.html
	templateFS embed.FS
	//go:embed static
	embedded embed.FS
)

// Plan is a price tier as the pages show it.
type Plan struct {
	ID   string
	Name string
	// Amount is the monthly price in the page's currency; Price is it
	// formatted ("₹999", "$15").
	Amount int
	Price  string
	// Period follows the price, e.g. "/month".
	Period     string
	Summary    string
	Highlights []string
	// Stats are the plan's headline limits (websites, team, keywords),
	// shown as tiles on the pricing page.
	Stats []PlanStat
	// Previous names the plan below this one; Adds is what this plan has
	// that Previous lacks (every tool, for the first plan).
	Previous string
	Adds     []Offer
	// AddOns are what a customer on this plan can buy on top.
	AddOns      []string
	Credits     int64
	CreditLabel string
	CTA         string
	// Featured highlights the plan most visitors should pick.
	Featured bool
}

// Offer is one thing a plan includes: a short title and one line on what
// the customer gets from it.
type Offer struct {
	Title, Detail string
}

// PlanStat is one headline limit, e.g. {"3", "websites"}.
type PlanStat struct {
	Value, Label string
}

// QA is one FAQ entry.
type QA struct {
	Question, Answer string
}

// page is the data every template receives.
type page struct {
	Path        string
	Title       string
	Description string
	Canonical   string
	OGImage     string
	SignUp      string
	Support     string
	Updated     string
	Operator    string
	Address     string
	Phone       string
	// Currency is what the page's prices are in: "INR" or "USD".
	Currency string
	Compare  []CompareRow
	Plans    []Plan
	Packs    []PackOffer
	FAQ      []QA
	JSONLD   any
	// Posts is the blog index; Post is the post on a post page.
	Posts []Post
	Post  *Post
	// Related is the further reading under a post.
	Related []Post
	// ProductHunt is Uplumo's Product Hunt profile URL.
	ProductHunt string
	// Integrations are the website platforms fix-it connects to, shown on
	// the landing page.
	Integrations Integrations
}

// Integration is a website platform Uplumo connects to. Soon is true while
// customers cannot connect it yet (its app waits for the platform's review).
type Integration struct {
	// ID is the platform's id (sitefix.Platform*); its logo is
	// static/brands/<ID>.svg.
	ID   string
	Name string
	Soon bool
}

// Wordmark reports whether the platform's logo already spells its name
// (Wix), so the name is kept for screen readers only.
func (i Integration) Wordmark() bool { return i.ID == "wix" }

// Integrations is a list of platforms the landing page names.
type Integrations []Integration

// Open names the platforms customers can connect now, in plain English
// ("Webflow, Wix and Shopify").
func (l Integrations) Open() string { return l.names(false) }

// Soon names the platforms that are coming soon.
func (l Integrations) Soon() string { return l.names(true) }

func (l Integrations) names(soon bool) string {
	var names []string
	for _, i := range l {
		if i.Soon == soon {
			names = append(names, i.Name)
		}
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// productHuntURL is Uplumo's Product Hunt profile, linked in the footer and
// named in the Organization JSON-LD.
const productHuntURL = "https://www.producthunt.com/@uplumo"

// Site serves the pre-rendered pages and the static assets.
type Site struct {
	// landing and pricing hold one page per currency (planCatalog.INR,
	// planCatalog.USD); every other page has no prices.
	landing, pricing map[string]renderedPage
	blog             renderedPage
	// country is set by ShowUSD; nil shows rupee prices to everyone.
	country func(*http.Request) string
	// posts are the rendered blog posts, keyed by slug.
	posts map[string]renderedPage
	// info holds the pages that are plain text (about, contact and the legal
	// pages), keyed by URL path.
	info            map[string]renderedPage
	robots, sitemap []byte
	// llms is llms.txt, a plain-text map of the site for AI assistants,
	// keyed by whether it may show dollar prices.
	llms   map[bool][]byte
	static fs.FS
	// tmpl renders the free audit report fragments on request.
	tmpl *template.Template
	// versions maps each asset name to a hash of its content; asset URLs
	// carry it as ?v=, so a changed file gets a new URL and an unchanged one
	// can be cached forever.
	versions map[string]string
}

type renderedPage struct {
	body []byte
	etag string
}

// New renders the pages with publicURL, the site's absolute origin (e.g.
// https://uplumo.com), as the base of canonical, Open Graph and JSON-LD
// URLs, and integrations, the platforms the landing page says Uplumo works
// with.
func New(publicURL *url.URL, integrations Integrations) (*Site, error) {
	blogFiles, err := fs.Sub(blogFS, "blog")
	if err != nil {
		return nil, fmt.Errorf("open blog posts: %w", err)
	}
	return build(publicURL, blogFiles, integrations)
}

// build is New with the blog posts read from blogFiles.
func build(publicURL *url.URL, blogFiles fs.FS, integrations Integrations) (*Site, error) {
	static, err := fs.Sub(embedded, "static")
	if err != nil {
		return nil, fmt.Errorf("open static assets: %w", err)
	}
	versions, err := hashFiles(static)
	if err != nil {
		return nil, err
	}

	asset := func(file string) (string, error) {
		v, ok := versions[file]
		if !ok {
			return "", fmt.Errorf("unknown asset %q", file)
		}
		return AssetsPrefix + file + "?v=" + v, nil
	}
	// logo inlines a platform's embedded logo, so it takes the text colour
	// of either theme.
	logo := func(id string) (template.HTML, error) {
		b, err := fs.ReadFile(static, "brands/"+id+".svg")
		if err != nil {
			return "", fmt.Errorf("logo %q: %w", id, err)
		}
		return template.HTML(b), nil // #nosec G203 -- our own embedded file
	}
	tmpl, err := template.New("").Funcs(template.FuncMap{"asset": asset, "inr": formatINR, "logo": logo}).
		ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse site templates: %w", err)
	}

	origin := strings.TrimSuffix(publicURL.String(), "/")
	ogImage, err := asset("social-card.png")
	if err != nil {
		return nil, err
	}
	plans := plansFor(planCatalog.INR)
	base := page{
		OGImage: origin + ogImage, SignUp: signUpPath, ProductHunt: productHuntURL, Support: SupportEmail, Updated: policyUpdated,
		Operator: operatorName, Address: operatorAddress, Phone: supportPhone,
		Currency: planCatalog.INR, Plans: plans, Packs: packOffers(planCatalog.INR), Compare: comparison(planCatalog.INR),
	}

	posts, err := loadPosts(blogFiles)
	if err != nil {
		return nil, err
	}
	s := &Site{
		static: static, versions: versions, tmpl: tmpl, info: map[string]renderedPage{}, posts: map[string]renderedPage{},
		landing: map[string]renderedPage{}, pricing: map[string]renderedPage{},
	}
	blog := base
	blog.Path = "/blog"
	blog.Title = "Uplumo blog: SEO and AI search guides"
	blog.Description = "Plain-language guides to ranking on Google and showing up in AI answers, for business owners and agencies."
	blog.Canonical = origin + "/blog"
	blog.Posts = posts
	// Pages served to everyone describe plans in US dollars; the landing and
	// pricing pages carry each visitor's own currency.
	usdPlans := plansFor(planCatalog.USD)
	blog.JSONLD = jsonLD(origin, blog.Description, usdPlans, planCatalog.USD)
	if s.blog, err = render(tmpl, "blog.html", blog); err != nil {
		return nil, err
	}
	related, err := relatedPosts(posts)
	if err != nil {
		return nil, err
	}
	for _, post := range posts {
		data := base
		data.Related = related[post.Slug]
		data.Path = "/blog/" + post.Slug
		data.Title = post.Title + " | Uplumo"
		data.Description = post.Description
		data.Canonical = origin + data.Path
		data.Post = &post
		if post.Image != "" {
			image, err := asset(strings.TrimPrefix(post.Image, AssetsPrefix))
			if err != nil {
				return nil, fmt.Errorf("blog %s image: %w", post.Slug, err)
			}
			data.OGImage = origin + image
		}
		data.JSONLD = postJSONLD(origin, post, data.OGImage)
		if s.posts[post.Slug], err = render(tmpl, "post.html", data); err != nil {
			return nil, err
		}
	}
	for _, p := range infoPages {
		data := base
		data.Path = p.path
		data.Title = p.title
		data.Description = p.description
		data.Canonical = origin + p.path
		data.FAQ = p.faq
		data.JSONLD = jsonLD(origin, p.description, usdPlans, planCatalog.USD,
			breadcrumbLD(origin, p), faqLD(origin+p.path, p.faq))
		if s.info[p.path], err = render(tmpl, p.file, data); err != nil {
			return nil, err
		}
	}
	s.robots = robotsTxt(origin)
	s.llms = map[bool][]byte{false: llmsTxt(origin, posts, false), true: llmsTxt(origin, posts, true)}
	s.sitemap = sitemap(origin, posts)
	for _, currency := range []string{planCatalog.INR, planCatalog.USD} {
		data := base
		data.Currency = currency
		data.Plans = plansFor(currency)
		data.Packs = packOffers(currency)
		data.Compare = comparison(currency)
		basic, pro, business := priceOf(planCatalog.Basic, currency), priceOf(planCatalog.Pro, currency), priceOf(planCatalog.Business, currency)

		landing := data
		landing.Path = "/"
		landing.Title = "AI Visibility Tracking & SEO Tools | Uplumo"
		landing.Description = "Track brand mentions and citations in ChatGPT, Gemini and Perplexity. Measure AI referral traffic, monitor Google rankings and audit your site. Start free."
		landing.Canonical = origin + "/"
		landing.FAQ = landingFAQ()
		landing.Integrations = integrations
		landing.JSONLD = jsonLD(origin, landing.Description, data.Plans, currency, faqLD(landing.Canonical, landing.FAQ))
		if s.landing[currency], err = render(tmpl, "landing.html", landing); err != nil {
			return nil, err
		}

		pricing := data
		pricing.Path = "/pricing"
		pricing.Title = "SEO & AI Visibility Software Pricing | Uplumo"
		pricing.Description = fmt.Sprintf("Compare Uplumo SEO and AI visibility plans. Start free. Basic is %s, Pro is %s and Business is %s per month.", basic, pro, business)
		pricing.Canonical = origin + "/pricing"
		pricing.FAQ = pricingFAQ(currency)
		pricing.JSONLD = jsonLD(origin, pricing.Description, data.Plans, currency, faqLD(pricing.Canonical, pricing.FAQ))
		if s.pricing[currency], err = render(tmpl, "pricing.html", pricing); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// ShowUSD shows dollar prices on the landing and pricing pages to visitors
// whose country (from country, "" when unknown) is outside India. Call it
// before serving, and only once checkout bills in dollars: a page must never
// show a price checkout cannot charge.
func (s *Site) ShowUSD(country func(*http.Request) string) {
	s.country = country
}

// currency is the currency r's visitor sees prices in.
func (s *Site) currency(r *http.Request) string {
	if s.country == nil {
		return planCatalog.INR
	}
	return planCatalog.CurrencyFor(s.country(r))
}

// ServeLanding writes the landing page. It is revalidated on every visit
// because the server answers / with the app for signed-in users.
func (s *Site) ServeLanding(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, s.landing[s.currency(r)], s.priceCacheControl("no-cache, no-transform"))
}

// ServePricing writes the pricing page.
func (s *Site) ServePricing(w http.ResponseWriter, r *http.Request) {
	servePage(w, r, s.pricing[s.currency(r)], s.priceCacheControl("public, max-age=300, no-transform"))
}

// InfoPaths lists the URL paths ServeInfo answers, for the router.
func InfoPaths() []string {
	paths := make([]string, 0, len(infoPages))
	for _, p := range infoPages {
		paths = append(paths, p.path)
	}
	return paths
}

// ServeInfo writes the about, contact or legal page at the request's path.
func (s *Site) ServeInfo(w http.ResponseWriter, r *http.Request) {
	p, ok := s.info[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	servePage(w, r, p, "public, max-age=300, no-transform")
}

// ServeBlog writes the blog index.
func (s *Site) ServeBlog(w http.ResponseWriter, r *http.Request) {
	if len(s.posts) == 0 {
		http.NotFound(w, r)
		return
	}
	servePage(w, r, s.blog, "public, max-age=300, no-transform")
}

// ServeBlogPost writes the post named by the {slug} path value.
func (s *Site) ServeBlogPost(w http.ResponseWriter, r *http.Request) {
	p, ok := s.posts[r.PathValue("slug")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	servePage(w, r, p, "public, max-age=300, no-transform")
}

// crawlerAgents are the search and AI crawlers named in robots.txt so that
// each one sees an explicit Allow. A crawler with its own group ignores the
// "*" group, so all of them share one group that repeats the /api/ rule.
var crawlerAgents = []string{
	"Googlebot", "Google-Extended", "Google-Agent", "Bingbot", "Applebot", "Applebot-Extended",
	"GPTBot", "OAI-SearchBot", "ChatGPT-User",
	"ClaudeBot", "Claude-SearchBot", "Claude-User",
	"PerplexityBot", "Perplexity-User",
	"MistralAI-Index", "MistralAI-Training", "MistralAI-User",
	"meta-externalagent", "meta-webindexer", "meta-externalfetcher", "facebookexternalhit",
	"Amazonbot", "Amzn-SearchBot", "Amzn-User",
	"DuckAssistBot", "YouBot", "CCBot", "AI2Bot",
}

// privatePaths are the signed-in app's routes and one-time auth links. They
// show nothing to a crawler but the app shell, so crawl budget goes to the
// public pages instead. "$" ends a rule at the exact path.
var privatePaths = []string{
	"/api/", "/p/", "/projects", "/settings", "/billing", "/ai$", "/support",
	"/onboarding", "/subscribe", "/oauth-consent", "/staff", "/accept-invitation",
	"/verify-email", "/reset-password", "/forgot-password", "/auth-error",
}

// robotsTxt allows every crawler on every public page and keeps all of them
// out of the API and the signed-in app.
func robotsTxt(origin string) []byte {
	var b strings.Builder
	for _, agent := range crawlerAgents {
		b.WriteString("User-agent: " + agent + "\n")
	}
	b.WriteString("User-agent: *\nAllow: /\n")
	for _, path := range privatePaths {
		b.WriteString("Disallow: " + path + "\n")
	}
	b.WriteString("\nSitemap: " + origin + "/sitemap.xml\n")
	return []byte(b.String())
}

// ServeRobots writes robots.txt: everything public may be crawled, the API
// may not.
func (s *Site) ServeRobots(w http.ResponseWriter, _ *http.Request) {
	serveText(w, "text/plain; charset=utf-8", s.robots)
}

// ServeSitemap writes sitemap.xml, listing every public page.
func (s *Site) ServeSitemap(w http.ResponseWriter, _ *http.Request) {
	serveText(w, "application/xml; charset=utf-8", s.sitemap)
}

func serveText(w http.ResponseWriter, contentType string, body []byte) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "public, max-age=3600")
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(body)
}

// sitemap lists every public page: the landing page, pricing, the info pages,
// the blog (dated by its newest change) and each post with the date it last
// changed and its cover image.
func sitemap(origin string, posts []Post) []byte {
	var b strings.Builder
	b.WriteString(xml.Header + `<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">` + "\n")
	write := func(path, lastmod, image string) {
		b.WriteString("<url><loc>")
		// Paths are constants or validated slugs; escaping keeps the file
		// valid if one ever carries a special character.
		_ = xml.EscapeText(&b, []byte(origin+path))
		b.WriteString("</loc>")
		if lastmod != "" {
			b.WriteString("<lastmod>" + lastmod + "</lastmod>")
		}
		if image != "" {
			b.WriteString("<image:image><image:loc>")
			_ = xml.EscapeText(&b, []byte(origin+image))
			b.WriteString("</image:loc></image:image>")
		}
		b.WriteString("</url>\n")
	}
	for _, path := range append([]string{"/", "/pricing"}, InfoPaths()...) {
		write(path, "", "")
	}
	if len(posts) > 0 {
		newest := posts[0].Updated
		for _, post := range posts {
			if post.Updated.After(newest) {
				newest = post.Updated
			}
		}
		write("/blog", newest.Format(time.DateOnly), "")
	}
	for _, post := range posts {
		write("/blog/"+post.Slug, post.Updated.Format(time.DateOnly), post.Image)
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String())
}

// ServeAsset serves an embedded static file under AssetsPrefix. A request
// for the current version (?v=) may be cached for a year; any other is
// revalidated by ETag, so an outdated URL never pins old content.
func (s *Site) ServeAsset(w http.ResponseWriter, r *http.Request) {
	file := strings.TrimPrefix(r.URL.Path, AssetsPrefix)
	version, ok := s.versions[file]
	if !ok {
		http.NotFound(w, r)
		return
	}
	cacheControl := "no-cache"
	if r.URL.Query().Get("v") == version {
		cacheControl = "public, max-age=31536000, immutable"
	}
	// Go's built-in MIME table lacks woff2, and slim images have no
	// /etc/mime.types to fill the gap.
	if strings.HasSuffix(file, ".woff2") {
		w.Header().Set("Content-Type", "font/woff2")
	}
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", `"`+version+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// #nosec G703 -- file must match a key in the precomputed embedded-assets allowlist.
	http.ServeFileFS(w, r, s.static, file)
}

// priceCacheControl keeps a page whose prices depend on the visitor's
// country out of shared caches, so one visitor's currency is never served to
// another.
func (s *Site) priceCacheControl(cacheControl string) string {
	if s.country == nil {
		return cacheControl
	}
	return "private, " + strings.TrimPrefix(cacheControl, "public, ")
}

// servePage writes a rendered page. Every caller passes no-transform: the
// pages allow no script, so a proxy that rewrites them (Cloudflare swaps each
// email address for a script-decoded placeholder) leaves "[email protected]"
// on screen.
func servePage(w http.ResponseWriter, r *http.Request, p renderedPage, cacheControl string) {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", cacheControl)
	h.Set("ETag", p.etag)
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(p.body))
}

func render(tmpl *template.Template, file string, data page) (renderedPage, error) {
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, file, data); err != nil {
		return renderedPage{}, fmt.Errorf("render %s: %w", file, err)
	}
	return renderedPage{body: buf.Bytes(), etag: `"` + contentHash(buf.Bytes()) + `"`}, nil
}

func hashFiles(fsys fs.FS) (map[string]string, error) {
	versions := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			return err
		}
		versions[path] = contentHash(data)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("hash static assets: %w", err)
	}
	return versions, nil
}

func contentHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// formatINR formats non-negative whole rupees with Indian digit grouping:
// the last three digits, then groups of two (₹1,00,000).
func formatINR(rupees int) string {
	return "₹" + formatNumber(int64(rupees))
}

// formatMoney formats a non-negative whole amount of currency: rupees with
// Indian grouping, dollars with thousands grouping ($1,000).
func formatMoney(amount int64, currency string) string {
	if currency == planCatalog.USD {
		s := strconv.FormatInt(amount, 10)
		for i := len(s) - 3; i > 0; i -= 3 {
			s = s[:i] + "," + s[i:]
		}
		return "$" + s
	}
	return formatINR(int(amount))
}

func formatNumber(number int64) string {
	s := strconv.FormatInt(number, 10)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		for len(head) > 2 {
			head, tail = head[:len(head)-2], head[len(head)-2:]+","+tail
		}
		s = head + "," + tail
	}
	return s
}

// infoPage is one plain-text public page, rendered from one template file.
// A product page describes a feature and carries its own questions, shown on
// the page and repeated as FAQPage structured data.
type infoPage struct {
	path, file, title, description string
	product                        bool
	faq                            []QA
}

// infoPages are the plain-text public pages: company and policy pages, then
// one page per product feature.
var infoPages = []infoPage{
	{path: "/about", file: "about.html", title: "About Uplumo",
		description: "See how online stores, service businesses, software teams, publishers and agencies use Uplumo for SEO and AI search visibility."},
	{path: "/contact", file: "contact.html", title: "Contact Uplumo",
		description: "Get help with your Uplumo account, billing or data. Write to us and a person replies."},
	{path: "/terms", file: "terms.html", title: "Terms of Service | Uplumo",
		description: "The rules for using Uplumo: your account, plans and billing, acceptable use and our responsibilities."},
	{path: "/privacy", file: "privacy.html", title: "Privacy Policy | Uplumo",
		description: "What data Uplumo collects, how it uses Google account data, who processes it and how to delete it."},
	{path: "/refunds", file: "refunds.html", title: "Cancellation and Refund Policy | Uplumo",
		description: "How to cancel a paid Uplumo plan, what happens after you cancel and when we refund a payment."},
	{path: "/shipping", file: "shipping.html", title: "Shipping and Delivery Policy | Uplumo",
		description: "Uplumo is online software: nothing is shipped, and access starts as soon as you sign up or pay."},
	{path: FreeAuditPath, file: "free-audit.html", title: "Free SEO Audit: Check Your Page for Google | Uplumo",
		description: "Free SEO audit of one page: crawling, indexing, titles, headings, speed and structured data, with a fix for every issue. No sign-up.",
		product:     true, faq: freeSEOAuditFAQ()},
	{path: FreeAEOAuditPath, file: "free-audit.html", title: "Free AEO Audit: AI Search Readiness for ChatGPT and AI Overviews | Uplumo",
		description: "Free AEO audit: see how ready your page is for ChatGPT, Perplexity and Google AI Overviews to read, trust and quote it. No sign-up.",
		product:     true, faq: freeAEOAuditFAQ()},
	{path: "/ai-visibility-tracker", file: "ai-visibility.html", title: "AI Visibility Tracker for ChatGPT & AI Search | Uplumo",
		description: "Monitor AI search visibility, brand mentions, and citations in sampled ChatGPT, Gemini, Perplexity, Claude, and Google AI Overview answers.",
		product:     true, faq: aiVisibilityFAQ()},
	{path: "/ai-overview-tracker", file: "ai-overview.html", title: "Google AI Overview Tracker | Uplumo",
		description: "Track whether Google AI Overviews mention your brand or cite your pages for the searches you choose, in the market you sell to.",
		product:     true, faq: aiOverviewFAQ()},
	{path: "/ai-referral-tracking", file: "ai-referrals.html", title: "AI Referral Tracking for Websites | Uplumo",
		description: "Measure identifiable visits from ChatGPT, Perplexity, Gemini and other supported AI sources. See which landing pages receive AI referral traffic.",
		product:     true, faq: aiReferralFAQ()},
	{path: "/seo-audit-tool", file: "seo-audit.html", title: "Website SEO Audit Tool | Uplumo",
		description: "Run a free starter SEO audit to find technical and on-page issues. Review affected URLs and compare plans for full audit coverage.",
		product:     true, faq: seoAuditFAQ()},
	{path: "/keyword-rank-tracker", file: "rank-tracking.html", title: "Google Keyword Rank Tracker & Position Checker | Uplumo",
		description: "Check where your pages rank in Google for each keyword, then track positions weekly with full history. Compare ranking changes with Search Console clicks.",
		product:     true, faq: rankTrackerFAQ()},
	{path: "/keyword-research-tool", file: "keyword-research.html", title: "SEO Keyword Research Tool | Uplumo",
		description: "Find Google keyword ideas, compare estimated search volume and difficulty, and inspect search results before choosing which pages to build.",
		product:     true, faq: keywordResearchFAQ()},
	{path: "/local-seo-tools", file: "local-seo.html", title: "Local SEO Tools for Google Maps & Business Profiles | Uplumo",
		description: "Compare your Google Business Profile with leading Maps competitors. Review ratings, profile details and local search evidence with Uplumo.",
		product:     true, faq: localSEOFAQ()},
	{path: "/white-label-seo-reports", file: "white-label-reports.html", title: "White Label SEO Reports: Branded Client Reports for Agencies | Uplumo",
		description: "Share client SEO reports under your agency's name, logo and colour, built from Search Console, Analytics, rankings, audits and backlinks.",
		product:     true, faq: whiteLabelFAQ()},
}

func plansFor(currency string) []Plan {
	catalog := planCatalog.Catalog()
	result := make([]Plan, 0, len(catalog))
	var previous []Offer
	for i, item := range catalog {
		period, cta := "/month"+taxNote(currency), "Choose "+item.Name
		if item.ID == planCatalog.Free {
			period, cta = "forever", "Start free"
		}
		offers := planOffers(item)
		plan := Plan{
			ID: item.ID, Name: item.Name, Amount: item.Price(currency), Price: formatMoney(int64(item.Price(currency)), currency),
			Period: period, Summary: item.Summary, Highlights: item.HighlightsIn(currency),
			Stats: planStats(item), AddOns: planAddOns(item, currency), Adds: offers,
			Credits: item.MonthlyCredits, CreditLabel: formatNumber(item.MonthlyCredits),
			CTA: cta, Featured: item.ID == planCatalog.Pro,
		}
		if i > 0 {
			plan.Previous = catalog[i-1].Name
			plan.Adds = slices.DeleteFunc(slices.Clone(offers), func(o Offer) bool { return slices.Contains(previous, o) })
		}
		previous = offers
		result = append(result, plan)
	}
	return result
}

func planStats(plan planCatalog.Definition) []PlanStat {
	stats := []PlanStat{
		{strconv.Itoa(plan.Sites), plural(plan.Sites, "website", "websites")},
		{strconv.Itoa(plan.Members), plural(plan.Members, "team member", "team members")},
	}
	if plan.TrackedKeywords > 0 {
		stats = append(stats, PlanStat{formatNumber(int64(plan.TrackedKeywords)), "tracked keywords"})
	}
	return stats
}

func planAddOns(plan planCatalog.Definition, currency string) []string {
	var addOns []string
	if plan.Allows(planCatalog.SiteAddOn) {
		for _, pack := range planCatalog.Packs() {
			if pack.Feature == planCatalog.SiteAddOn {
				addOns = append(addOns, fmt.Sprintf("Add more websites for %s a month each", formatMoney(pack.Price(currency), currency)))
			}
		}
	}
	if plan.Allows(planCatalog.RifzaAddOn) {
		if pack, ok := planCatalog.GetPack(planCatalog.RifzaPackID); ok {
			addOns = append(addOns, fmt.Sprintf("Add GrowMy, your AI SEO analyst, for %s%s per %d days", formatMoney(pack.Price(currency), currency), taxNote(currency), pack.RifzaDays))
		}
	}
	if plan.Allows(planCatalog.CreditPacks) {
		addOns = append(addOns, "Extra credit packs")
	}
	return addOns
}

func plural(n int, singular, plural string) string {
	if n == 1 {
		return singular
	}
	return plural
}

// planOffers is every tool and capability the plan includes, in the order
// the pricing page lists them. A detail carrying the plan's own numbers
// (rank tracking, opportunities) differs per plan, so a higher plan lists
// its bigger numbers as new.
func planOffers(plan planCatalog.Definition) []Offer {
	offers := []Offer{
		{"Uplumo Analytics with AI traffic detection", "Visitors, leads and the visits ChatGPT, Perplexity and other AI assistants send you."},
		{"Content editor with SEO and AI-answer scores", "Score each draft for Google and for AI answers while you write."},
	}
	if plan.Allows(planCatalog.FullAudit) {
		offers = append(offers, Offer{"Full site audit", fmt.Sprintf("Up to %s pages per audit: broken links, duplicate titles, redirects and missing alt text, with what to fix first.", formatNumber(audit.PaidMaxAuditPages))})
	} else {
		offers = append(offers, Offer{"Starter site audit", fmt.Sprintf("Up to %d pages, with what to fix first.", audit.FreeMaxAuditPages)})
	}
	for _, item := range []struct {
		feature planCatalog.Feature
		offer   Offer
	}{
		{planCatalog.GoogleData, Offer{"Google Search Console and Google Analytics", "Clicks, impressions and positions for every keyword and page, and what changed since the last period."}},
		{planCatalog.Keywords, Offer{"Keyword research and SERP analysis", "Search volume, difficulty and keyword ideas for any country, with Google's top 20 results."}},
		{planCatalog.Keywords, Offer{"Search briefs for every article", "The headings, topics and questions Google's top pages cover, before you write."}},
	} {
		if plan.Allows(item.feature) {
			offers = append(offers, item.offer)
		}
	}
	if plan.Allows(planCatalog.RankTracking) {
		offers = append(offers, Offer{
			fmt.Sprintf("Rank tracking for %s keywords", formatNumber(int64(plan.TrackedKeywords))),
			fmt.Sprintf("Checked %s down to the top %d. See your position, who ranks above you, the competitor sites that beat you most, and AI Overview citations.", plan.RankSchedule, plan.MaxSerpDepth),
		})
	}
	if plan.WeeklyOpportunities > 0 {
		offers = append(offers, Offer{
			planCatalog.OpportunitiesHighlight(plan.WeeklyOpportunities),
			"Picked from your Search Console data: pages close to page one, titles nobody clicks, pages losing clicks.",
		})
	}
	for _, item := range []struct {
		feature planCatalog.Feature
		offer   Offer
	}{
		{planCatalog.Publishing, Offer{planCatalog.FixItHighlight, "Connect your site once; every change keeps the old text so you can undo it."}},
		{planCatalog.Publishing, Offer{"Publish articles to WordPress", "Send a finished draft from the editor straight to your WordPress site."}},
		{planCatalog.IndexNow, Offer{"IndexNow submissions", "Tell Bing and other IndexNow engines about new or changed pages at once (not Google)."}},
		{planCatalog.AIWriting, Offer{"AI writing assistant", "Outlines, section drafts, FAQ answers, titles and tone or language changes, inside the editor."}},
		{planCatalog.AIVisibility, Offer{"AI Visibility", fmt.Sprintf("Track up to %d questions and %d competitors in ChatGPT, Gemini, Perplexity, Google AI Overviews, AI Mode and Claude: who AI recommends and which sources it cites.", aisearch.MaxTrackedPrompts, aisearch.MaxCompetitors)}},
		{planCatalog.Backlinks, Offer{"Backlink research", "Referring domains, new and lost links, top pages and spam score, for your site or any competitor's."}},
		{planCatalog.DomainResearch, Offer{"Competitor and domain research", "For any domain: the keywords it ranks for, its estimated traffic over 12 months and its competitors."}},
		{planCatalog.LocalVisibility, Offer{"Local Visibility on Google Maps", "Your Business Profile against the top 3: map rank grid, reviews, and a weekly watch on competitors."}},
		{planCatalog.WhiteLabel, Offer{"White-label reports", "Client reports under your own name, logo and colours."}},
	} {
		if plan.Allows(item.feature) {
			offers = append(offers, item.offer)
		}
	}
	return offers
}

// taxNote follows a dollar price: Paddle adds the sales tax or VAT of the
// customer's country at checkout. A rupee price is what is paid.
func taxNote(currency string) string {
	if currency == planCatalog.USD {
		return " + tax"
	}
	return ""
}

// priceOf is the formatted monthly price of the plan with id in currency.
func priceOf(id, currency string) string {
	plan, _ := planCatalog.Get(id)
	return formatMoney(int64(plan.Price(currency)), currency)
}

// CompareRow is one line of the plan comparison: a label and one cell per
// plan, in catalog order.
type CompareRow struct {
	Label string
	Cells []string
}

// comparison builds the comparison table from the catalog, so the page can
// only show what a plan check enforces.
func comparison(currency string) []CompareRow {
	catalog := planCatalog.Catalog()
	row := func(label string, cell func(planCatalog.Definition) string) CompareRow {
		cells := make([]string, len(catalog))
		for i, plan := range catalog {
			cells[i] = cell(plan)
		}
		return CompareRow{Label: label, Cells: cells}
	}
	included := func(feature planCatalog.Feature) func(planCatalog.Definition) string {
		return func(plan planCatalog.Definition) string {
			if plan.Allows(feature) {
				return "Included"
			}
			return "—"
		}
	}
	return []CompareRow{
		row("Websites", func(plan planCatalog.Definition) string { return strconv.Itoa(plan.Sites) }),
		row("Team members", func(plan planCatalog.Definition) string { return strconv.Itoa(plan.Members) }),
		row("Monthly credits", func(plan planCatalog.Definition) string { return formatNumber(plan.MonthlyCredits) }),
		row("Uplumo Analytics with AI traffic detection", func(planCatalog.Definition) string { return "Included" }),
		row("Site audit", func(plan planCatalog.Definition) string {
			if plan.Allows(planCatalog.FullAudit) {
				return "Full"
			}
			return "Starter"
		}),
		row("Google Search Console and Google Analytics", included(planCatalog.GoogleData)),
		row("Keyword research and SERP analysis", included(planCatalog.Keywords)),
		row("Rank tracking", func(plan planCatalog.Definition) string {
			if !plan.Allows(planCatalog.RankTracking) {
				return "—"
			}
			return fmt.Sprintf("%s keywords, %s checks", strings.TrimPrefix(formatINR(plan.TrackedKeywords), "₹"), plan.RankSchedule)
		}),
		row("Weekly SEO opportunities per website", func(plan planCatalog.Definition) string {
			if plan.WeeklyOpportunities == 0 {
				return "—"
			}
			return strconv.Itoa(plan.WeeklyOpportunities)
		}),
		row("Rank check depth", func(plan planCatalog.Definition) string {
			if plan.MaxSerpDepth == 0 {
				return "—"
			}
			return fmt.Sprintf("Top %d", plan.MaxSerpDepth)
		}),
		row("Backlink and competitor research", included(planCatalog.Backlinks)),
		row("AI Visibility", included(planCatalog.AIVisibility)),
		row("Local Visibility on Google Maps", included(planCatalog.LocalVisibility)),
		row(planCatalog.FixItHighlight, included(planCatalog.Publishing)),
		row("Publish articles to your WordPress site", included(planCatalog.Publishing)),
		row("IndexNow: tell Bing and other engines about new pages (not Google)", included(planCatalog.IndexNow)),
		row("AI writing assistant", included(planCatalog.AIWriting)),
		row("White-label reports", included(planCatalog.WhiteLabel)),
		row("Buy extra credits", included(planCatalog.CreditPacks)),
		row("Add more websites", included(planCatalog.SiteAddOn)),
		row("Monthly price", func(plan planCatalog.Definition) string {
			if plan.Price(currency) == 0 {
				return "Free"
			}
			return formatMoney(int64(plan.Price(currency)), currency)
		}),
	}
}

func landingFAQ() []QA {
	return []QA{
		{"What is Uplumo?", "An SEO and AI search platform. It tracks your Google rankings, audits your site, " +
			"shows where AI assistants mention your brand and measures the visitors they send you."},
		{"How is it different from other SEO platforms?", "Uplumo combines site analytics, Google search data, SEO research and AI visibility. Choose a tier by the number of websites and tools you need."},
		{"What is AI traffic detection?", "Uplumo Analytics recognises supported AI referrers and campaign tags, " +
			"then shows their visits and landing pages. Without an identifying referrer or tag, a visit stays unknown or Direct. " +
			"It cannot recover every untagged AI visit or connect an individual visit to a particular AI answer."},
		{"Does AI Visibility cover every answer?", "No. Brand Lookup uses provider datasets with engine and market limits. " +
			"Prompt Explorer compares selected prompts across supported models; API answers may differ from consumer apps. " +
			"Saved tracking measures your chosen questions, not every private AI conversation."},
		{"Will Uplumo guarantee rankings or sales?", "No. Uplumo provides research, measurement and suggested improvements. " +
			"Search engines and AI platforms decide what appears; content scores and observed traffic do not guarantee customers or revenue."},
		{"Does the tracker need a cookie banner?", "The tracker sets no cookies and stores no IP addresses. " +
			"Default visitor-day counts use a daily-changing hash. Optional new/returning recognition uses first-party browser storage; enable it only after obtaining any required consent and updating your privacy notice."},
		{"Do I need technical skills?", "No. Every finding is explained in plain language, with what to do next. " +
			"Adding analytics means pasting one script tag into your site."},
	}
}

func pricingFAQ(currency string) []QA {
	basic, _ := planCatalog.Get(planCatalog.Basic)
	pro, _ := planCatalog.Get(planCatalog.Pro)
	business, _ := planCatalog.Get(planCatalog.Business)
	sites, _ := planCatalog.GetPack(planCatalog.SiteAddOnPackID)
	return []QA{
		{"Is the Free plan really free?", "Yes. It costs " + formatMoney(0, currency) +
			" and needs no card. Paid plans start at " + formatMoney(int64(basic.Price(currency)), currency) + " a month."},
		{"What is the difference between Basic and Pro?", "Basic is for ranking one site: keyword research, rank tracking and your Google data. " +
			"Pro adds what you need to beat competitors: backlink and competitor research, AI Visibility, " +
			strconv.Itoa(pro.Sites) + " websites, " + strconv.Itoa(pro.TrackedKeywords) + " tracked keywords and " + strconv.Itoa(pro.Members) + " team members."},
		{"Who is Business for?", "Several brands, freelancers and agencies. It includes everything in Pro, plus white-label reports with your own name, logo and colour, " +
			strconv.Itoa(business.Sites) + " websites, " + strconv.Itoa(business.Members) + " team members and " + formatNumber(business.MonthlyCredits) + " credits a month."},
		{"How do site limits work?", fmt.Sprintf("Free and Basic include one active website, Pro includes %d and Business %d. "+
			"On any paid plan you can add more websites from Billing for %s a website, each valid for %d days from payment. "+
			"Archiving a site frees a slot; your data stays in the workspace.", pro.Sites, business.Sites, formatMoney(sites.Price(currency), currency), planCatalog.SiteAddOnDays)},
		{"What happens when my credits run out?", "Paid data and AI actions stop until you have credits again: wait for the next month's credits, " +
			"or, on Pro and Business, buy a credit pack from Billing. Pack credits are used after your monthly credits, " +
			"last while your paid plan is active and expire when the plan ends. Packs are not refundable."},
		{"How do I cancel a paid plan?", "In one click from Billing. You keep the plan until the end of the month you paid for, " +
			"and you are never charged again. Credit packs expire when the plan ends."},
		{"How do I change plan?", "Write to us from your account's email address and we move you. Changing plan from Billing is not built yet."},
		{"Will the price change without notice?", "No. If prices ever change, we tell you before your next bill " +
			"and you can cancel in one click."},
		payment(currency),
	}
}

func payment(currency string) QA {
	if currency == planCatalog.USD {
		return QA{"How do I pay?", "Outside India, you pay in US dollars through Paddle. Paddle adds any applicable sales tax or VAT at checkout."}
	}
	return QA{"How do I pay?", "Through Razorpay with UPI, cards or netbanking. Prices are in Indian rupees. Customers outside India pay in US dollars."}
}

// PackOffer is one credit pack or add-on as the pricing page shows it.
type PackOffer struct {
	Name, Price, Detail, Who string
}

// packOffers describes every one-time purchase from the catalog.
func packOffers(currency string) []PackOffer {
	var offers []PackOffer
	for _, pack := range planCatalog.Packs() {
		var who []string
		for _, plan := range planCatalog.Catalog() {
			if plan.Allows(pack.Feature) {
				who = append(who, plan.Name)
			}
		}
		detail := "Used after your monthly credits. Lasts while your paid plan is active and expires when it ends."
		switch {
		case pack.Sites > 0:
			detail = fmt.Sprintf("Raises your website limit by %d for %d days from payment. Buy one for each extra website.", pack.Sites, planCatalog.SiteAddOnDays)
		case pack.RifzaDays > 0:
			detail = fmt.Sprintf("GrowMy, your AI SEO analyst, for %d days from payment, with %s GrowMy credits of its own; your plan's credits are not used without asking. Renewing early adds the days. One payment, not a subscription.",
				pack.RifzaDays, formatNumber(pack.RifzaCredits))
		}
		offers = append(offers, PackOffer{
			Name: pack.Name, Price: formatMoney(pack.Price(currency), currency) + taxNote(currency), Detail: detail,
			Who: "On " + joinNames(who),
		})
	}
	return offers
}

// joinNames lists plan names as "A", "A and B" or "A, B and C".
func joinNames(names []string) string {
	if len(names) < 3 {
		return strings.Join(names, " and ")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// jsonLD describes the organization, the website and the product, with each
// plan as an offer, for search engines and AI assistants. extra nodes (a
// breadcrumb, a FAQ) join the graph; nil ones are skipped.
func jsonLD(origin, description string, plans []Plan, currency string, extra ...map[string]any) map[string]any {
	offers := make([]map[string]any, 0, len(plans))
	for _, p := range plans {
		offers = append(offers, map[string]any{
			"@type":         "Offer",
			"name":          p.Name,
			"price":         strconv.Itoa(p.Amount),
			"priceCurrency": currency,
			"url":           origin + "/pricing",
		})
	}
	orgID := origin + "/#organization"
	graph := []map[string]any{
		{
			"@type":       "Organization",
			"@id":         orgID,
			"name":        name,
			"url":         origin + "/",
			"logo":        origin + AssetsPrefix + "logo.svg",
			"description": organizationDescription,
			"sameAs":      []string{productHuntURL},
		},
		{
			"@type":      "WebSite",
			"@id":        origin + "/#website",
			"name":       name,
			"url":        origin + "/",
			"inLanguage": "en",
			"publisher":  map[string]string{"@id": orgID},
		},
		{
			"@type":               "SoftwareApplication",
			"name":                name,
			"url":                 origin + "/",
			"description":         description,
			"applicationCategory": "BusinessApplication",
			"operatingSystem":     "Web",
			"publisher":           map[string]string{"@id": orgID},
			"offers":              offers,
		},
	}
	for _, node := range extra {
		if node != nil {
			graph = append(graph, node)
		}
	}
	return map[string]any{"@context": "https://schema.org", "@graph": graph}
}
