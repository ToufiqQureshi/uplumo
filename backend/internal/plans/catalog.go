// Package plans is the one list of what each Uplumo plan costs, limits and
// includes. The pricing page, the billing API and every plan check read it,
// so a plan cannot promise one thing and enforce another.
package plans

import (
	"fmt"
	"maps"
	"slices"
)

// Plan ids, as stored on a subscription. They predate the customer-facing
// names and stay as they are: subscriptions and Razorpay variables use them.
const (
	Free     = "free"
	Basic    = "basic"
	Pro      = "pro"
	Business = "business"
)

// RankScheduleWeekly is the default recurring promise on every paid plan.
// Daily checks are an opt-in that must pass the rank-tracking credit preflight.
const RankScheduleWeekly = "weekly"

// Feature is something a plan either includes or does not.
type Feature string

// The features a plan can include. Uplumo Analytics and the limited site
// audit are on every plan, so they are not listed.
const (
	// GoogleData is connecting Google Search Console and Google Analytics.
	GoogleData Feature = "google_data"
	// Keywords is keyword research, SERP analysis and metric refreshes.
	Keywords Feature = "keywords"
	// RankTracking is tracking keyword positions on a schedule.
	RankTracking Feature = "rank_tracking"
	// FullAudit is the site audit without the free plan's page limits.
	FullAudit Feature = "full_audit"
	// Publishing is connecting the customer's website and publishing
	// content-editor articles to it.
	Publishing Feature = "publishing"
	// Backlinks is backlink and referring-domain research.
	Backlinks Feature = "backlinks"
	// DomainResearch is a domain's organic footprint, including competitors.
	DomainResearch Feature = "domain_research"
	// AIVisibility is Brand Lookup and Prompt Explorer.
	AIVisibility Feature = "ai_visibility"
	// AIWriting is the writing assistant in the content editor.
	AIWriting Feature = "ai_writing"
	// WhiteLabel is the workspace's own name, logo and colour on reports.
	WhiteLabel Feature = "white_label"
	// IndexNow is telling Bing and the other IndexNow search engines about
	// new and changed pages, by hand or after a WordPress publish.
	IndexNow Feature = "indexnow"
	// CreditPacks is buying one-time credit packs on top of the monthly grant.
	CreditPacks Feature = "credit_packs"
	// SiteAddOn is buying more websites than the plan includes.
	SiteAddOn Feature = "site_add_on"
	// LocalVisibility is the Google Business Profile checks (owner, 9 Nov
	// 2026: Pro and above).
	LocalVisibility Feature = "local_visibility"
	// RifzaAddOn is buying GrowMy, the AI SEO analyst, 30 days at a time
	// (owner, 9 Dec 2026: an add-on on every paid plan, not part of a plan).
	RifzaAddOn Feature = "rifza_add_on"
	// AdsAddOn is buying Uplumo Ads, the Google Ads dashboard, 30 days at a
	// time (owner, 14 Dec 2026: an add-on on every paid plan, never credits).
	AdsAddOn Feature = "ads_add_on"
)

// Definition is one plan. A limit of zero means the plan has none of that
// thing; Unlimited lifts every limit.
type Definition struct {
	ID       string
	Name     string
	PriceINR int
	// PriceUSD is the monthly price in whole US dollars for customers outside
	// India. It is a price of its own, not a conversion of PriceINR.
	PriceUSD int
	// Summary says who the plan is for, on the pricing page.
	Summary string
	// Sites is how many active websites (projects) a workspace may have
	// before any site add-on.
	Sites int
	// TrackedKeywords is how many keywords rank tracking may follow across
	// the whole workspace.
	TrackedKeywords int
	// Members is how many people a workspace may hold, pending invitations
	// included.
	Members int
	// MonthlyCredits is granted on every paid month. Every paid data lookup
	// and AI call spends credits at provider cost times the markup, so the
	// grant plus bought packs is the most a workspace can cost Uplumo.
	MonthlyCredits int64
	// MaxSerpDepth is the deepest rank tracking may look (top 30, top 40...).
	// Deeper checks cost more per keyword, so it keeps a plan's tracked
	// keywords, checked weekly, inside its monthly credits.
	MaxSerpDepth int
	// RankSchedule is the recurring frequency advertised for the plan.
	RankSchedule string
	// WeeklyOpportunities is how many SEO opportunities Uplumo picks and
	// enriches per website each week; 0 means the plan has none.
	WeeklyOpportunities int
	features            []Feature
}

// Currencies a plan is sold in.
const (
	INR = "INR"
	USD = "USD"
)

// CurrencyFor is the currency a visitor from country (ISO 3166-1 alpha-2)
// pays in: rupees in India, US dollars elsewhere. An unknown country pays in
// rupees, as every customer did before dollar prices existed.
func CurrencyFor(country string) string {
	if country == "" || country == "IN" {
		return INR
	}
	return USD
}

// Price is the monthly price in currency's whole units; 0 when the plan is
// not sold in it.
func (d Definition) Price(currency string) int {
	switch currency {
	case INR:
		return d.PriceINR
	case USD:
		return d.PriceUSD
	}
	return 0
}

// Allows reports whether the plan includes feature.
func (d Definition) Allows(feature Feature) bool {
	return slices.Contains(d.features, feature)
}

// Pack is a one-time purchase on top of a plan: credits or more websites.
type Pack struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	PriceINR int64  `json:"priceInr"`
	// PriceUSD is the price in whole US dollars for customers outside India.
	PriceUSD int64 `json:"priceUsd"`
	// Credits is what a credit pack adds. Pack credits last while the
	// workspace's paid plan does and expire when the plan ends.
	Credits int64 `json:"credits"`
	// Sites is what a site add-on adds, for SiteAddOnDays after payment.
	Sites int `json:"sites"`
	// RifzaDays is how long the GrowMy add-on lasts; RifzaCredits are GrowMy's
	// own credits for that time, kept apart from the workspace's credits.
	RifzaDays    int   `json:"rifzaDays,omitempty"`
	RifzaCredits int64 `json:"rifzaCredits,omitempty"`
	// AdsDays is how long an Uplumo Ads tier lasts. AdSpendINR and
	// AdSpendUSD are the most ad budget (whole units) a workspace may launch
	// per AdsDays; AdAccounts is how many ad accounts it may connect. Ad money
	// goes from the customer's own ad account to the ad platform, never
	// through Uplumo or workspace credits.
	AdsDays    int   `json:"adsDays,omitempty"`
	AdSpendINR int64 `json:"adSpendInr,omitempty"`
	AdSpendUSD int64 `json:"adSpendUsd,omitempty"`
	AdAccounts int   `json:"adAccounts,omitempty"`
	// Feature is what the workspace's plan must include to buy the pack.
	Feature Feature `json:"-"`
}

// SiteAddOnPackID is the one-website add-on every paid plan can buy, as
// many times as it needs websites.
const SiteAddOnPackID = "sites_1"

// SiteAddOnDays is how long a site add-on lasts. It counts from the payment,
// not to the next renewal, so an add-on bought the day before a renewal
// still gives the month that was paid for.
const SiteAddOnDays = 30

// RifzaPackID is GrowMy, the AI SEO analyst, for RifzaAddOnDays. Buying it
// again before it ends adds the days to the time left.
const RifzaPackID = "rifza_30"

const (
	// RifzaAddOnDays is how long one GrowMy purchase lasts, from the payment
	// or from the end of the time already bought, whichever is later.
	RifzaAddOnDays = 30
	// RifzaAddOnCredits are GrowMy's own credits per purchase (owner, 9 Dec
	// 2026). At most about $11.70 of provider cost against ₹5,499 / $69.
	RifzaAddOnCredits = 15000
	// PlagiarismMaxWords is the longest text one plagiarism check takes
	// (Copyscape, priced by length; at most $0.31 at the provider).
	PlagiarismMaxWords = 3000
)

// IsAds reports whether the pack is an Uplumo Ads tier.
func (p Pack) IsAds() bool { return p.AdsDays > 0 }

// AdSpendLimit is the ad budget a tier allows per period in currency's whole
// units; 0 when the tier has no limit in that currency (the caller converts).
func (p Pack) AdSpendLimit(currency string) int64 {
	switch currency {
	case INR:
		return p.AdSpendINR
	case USD:
		return p.AdSpendUSD
	}
	return 0
}

// Uplumo Ads tiers (owner, 14 Dec 2026).
const (
	AdsStarterPackID = "ads_starter_30"
	AdsGrowthPackID  = "ads_growth_30"
	AdsScalePackID   = "ads_scale_30"
	// AdsAddOnDays is how long one Uplumo Ads purchase lasts.
	AdsAddOnDays = 30
	// AdsGoogleDailyOpsPerWorkspace and AdsGoogleDailyOpsTotal cap the Google
	// Ads API operations per UTC day. Explorer access allows 2,880 a day for
	// the whole Google Cloud project of the OAuth client; the total keeps a margin below it.
	AdsGoogleDailyOpsPerWorkspace = 300
	AdsGoogleDailyOpsTotal        = 2700
)

var packs = []Pack{
	{ID: "credits_5000", Name: "5,000 credits", PriceINR: 1499, PriceUSD: 19, Credits: 5000, Feature: CreditPacks},
	{ID: "credits_15000", Name: "15,000 credits", PriceINR: 3999, PriceUSD: 59, Credits: 15000, Feature: CreditPacks},
	{ID: SiteAddOnPackID, Name: "1 more website", PriceINR: 999, PriceUSD: 12, Sites: 1, Feature: SiteAddOn},
	{ID: RifzaPackID, Name: "GrowMy, AI SEO analyst (30 days)", PriceINR: 5499, PriceUSD: 69, RifzaDays: RifzaAddOnDays, RifzaCredits: RifzaAddOnCredits, Feature: RifzaAddOn},
	{ID: AdsStarterPackID, Name: "Uplumo Ads Starter (30 days)", PriceINR: 1499, PriceUSD: 29, AdsDays: AdsAddOnDays, AdSpendINR: 25000, AdSpendUSD: 500, AdAccounts: 1, Feature: AdsAddOn},
	{ID: AdsGrowthPackID, Name: "Uplumo Ads Growth (30 days)", PriceINR: 4999, PriceUSD: 99, AdsDays: AdsAddOnDays, AdSpendINR: 100000, AdSpendUSD: 2000, AdAccounts: 3, Feature: AdsAddOn},
	{ID: AdsScalePackID, Name: "Uplumo Ads Scale (30 days)", PriceINR: 14999, PriceUSD: 299, AdsDays: AdsAddOnDays, AdSpendINR: 500000, AdSpendUSD: 10000, AdAccounts: 10, Feature: AdsAddOn},
}

// AdsPacks lists the Uplumo Ads tiers, smallest first.
func AdsPacks() []Pack {
	return slices.DeleteFunc(Packs(), func(p Pack) bool { return !p.IsAds() })
}

// Packs lists every one-time purchase, credit packs first. The caller owns
// the result.
func Packs() []Pack {
	return slices.Clone(packs)
}

// Price is the pack's price in currency's whole units; 0 when it is not sold
// in it.
func (p Pack) Price(currency string) int64 {
	switch currency {
	case INR:
		return p.PriceINR
	case USD:
		return p.PriceUSD
	}
	return 0
}

// GetPack returns the pack with id.
func GetPack(id string) (Pack, bool) {
	i := slices.IndexFunc(packs, func(p Pack) bool { return p.ID == id })
	if i < 0 {
		return Pack{}, false
	}
	return packs[i], true
}

var (
	basicFeatures    = []Feature{GoogleData, Keywords, RankTracking, FullAudit, Publishing, AIWriting, IndexNow, SiteAddOn, RifzaAddOn, AdsAddOn}
	proFeatures      = append(slices.Clone(basicFeatures), Backlinks, DomainResearch, AIVisibility, LocalVisibility, CreditPacks)
	businessFeatures = append(slices.Clone(proFeatures), WhiteLabel)
)

// FixItHighlight is the pricing line for Fix-it, which the Publishing
// feature gates. It names only the platforms customers can connect today
// (Webflow, and Wix and Shopify in SITE_FIX_LIVE_PLATFORMS since 13 Dec 2026).
const FixItHighlight = "Fix page titles and descriptions on your Webflow, Wix or Shopify site, with undo"

var catalog = []Definition{
	{
		ID: Free, Name: "Free", PriceINR: 0, Sites: 1, Members: 1,
		Summary: "See who visits your site, and which AI assistants send them.",
	},
	{
		ID: Basic, Name: "Basic", PriceINR: 999, PriceUSD: 15, Sites: 1, TrackedKeywords: 50, Members: 1, MonthlyCredits: 4000, MaxSerpDepth: 30, RankSchedule: RankScheduleWeekly, WeeklyOpportunities: 2,
		Summary:  "For one business website that wants to rank on Google.",
		features: basicFeatures,
	},
	{
		ID: Pro, Name: "Pro", PriceINR: 2499, PriceUSD: 39, Sites: 3, TrackedKeywords: 200, Members: 3, MonthlyCredits: 10000, MaxSerpDepth: 40, RankSchedule: RankScheduleWeekly, WeeklyOpportunities: 5,
		Summary:  "For a growing business: beat competitors on Google and in AI answers.",
		features: proFeatures,
	},
	{
		ID: Business, Name: "Business", PriceINR: 4999, PriceUSD: 69, Sites: 10, TrackedKeywords: 400, Members: 5, MonthlyCredits: 15000, MaxSerpDepth: 40, RankSchedule: RankScheduleWeekly, WeeklyOpportunities: 10,
		Summary:  "For several brands, freelancers and agencies, with reports under your own brand.",
		features: businessFeatures,
	},
}

// OpportunitiesHighlight is a plan card's weekly SEO opportunities line,
// written from the same number the plan's WeeklyOpportunities field holds.
func OpportunitiesHighlight(n int) string {
	if n == 1 {
		return "1 weekly SEO opportunity per website"
	}
	return fmt.Sprintf("%d weekly SEO opportunities per website", n)
}

// Unlimited is what Uplumo's own workspaces get: every feature and no limit.
// It is not sold and is not part of Catalog.
var Unlimited = Definition{ID: Business, Name: "Business", WeeklyOpportunities: 10, features: businessFeatures}

// Paid lists the ids of the plans that are sold, cheapest first.
func Paid() []string {
	return []string{Basic, Pro, Business}
}

// Catalog returns every plan, cheapest first. The caller owns the result.
func Catalog() []Definition {
	result := make([]Definition, len(catalog))
	for i, definition := range catalog {
		result[i] = definition.clone()
	}
	return result
}

// Get returns the plan with id.
func Get(id string) (Definition, bool) {
	for _, definition := range catalog {
		if definition.ID == id {
			return definition.clone(), true
		}
	}
	return Definition{}, false
}

func (d Definition) clone() Definition {
	d.features = slices.Clone(d.features)
	return d
}

// Referral program (owner, 21 Dec 2026). A workspace that brings a paying
// customer earns a share of what that customer pays, for ReferralMonths from
// the customer's first payment. Only Pro, Business and GrowMy earn; Basic and
// every other pack earn nothing.
const (
	// ReferralMonths is how long a referred customer's payments earn, from
	// their first payment. Payments after it earn nothing.
	ReferralMonths = 6
	// ReferralPlanPayments is the most plan payments one referred customer
	// earns on: one a month for ReferralMonths, so a renewal charged a few
	// hours early can never pay a seventh month.
	ReferralPlanPayments = ReferralMonths
	// ReferralHoldBusinessDays is how long a commission stays pending before
	// it can be withdrawn, so a refund inside that time cancels it.
	ReferralHoldBusinessDays = 7
	// ReferralLinkDays is how long a click on a referral link counts.
	ReferralLinkDays = 60
	// ReferralPayoutDays is how soon staff pay a withdrawal after the
	// request (owner, 21 Dec 2026), as the terms promise.
	ReferralPayoutDays = 14
)

// referralRates is each item's share in basis points (3000 = 30%).
var referralRates = map[string]int{
	Pro:         3000,
	Business:    3000,
	RifzaPackID: 1500,
}

// ReferralRateBPS is the share of a payment for item (a plan or pack id) that
// its referrer earns, in basis points; 0 when the item earns nothing.
func ReferralRateBPS(item string) int { return referralRates[item] }

// ReferralRates lists every item that earns, with its rate in basis points.
// The caller owns the result.
func ReferralRates() map[string]int {
	return maps.Clone(referralRates)
}

// ReferralMinWithdrawal is the smallest withdrawal in currency's whole units
// (owner, 21 Dec 2026: $50, and ₹4,000 as its own number, not a conversion);
// 0 for a currency Uplumo does not pay out in.
func ReferralMinWithdrawal(currency string) int64 {
	switch currency {
	case INR:
		return 4000
	case USD:
		return 50
	}
	return 0
}

// ItemName is what customers call a plan ("Pro plan") or a pack, by id; the
// id itself when the catalog has no such item.
func ItemName(id string) string {
	if plan, ok := Get(id); ok {
		return plan.Name + " plan"
	}
	if pack, ok := GetPack(id); ok {
		return pack.Name
	}
	return id
}
