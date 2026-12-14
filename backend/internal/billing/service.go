// Package billing runs the paid plans: checkout, the webhooks that keep an
// organization's subscription state current, and the plan the organization
// is on. Customers in India pay through Razorpay in rupees, everyone else
// through Paddle in US dollars.
package billing

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/razorpay"
)

var (
	// ErrAlreadySubscribed means the organization's subscription is live, so
	// a second checkout would bill it twice.
	ErrAlreadySubscribed = errors.New("organization already has a subscription")
	// ErrNoSubscription means the organization has no subscription that
	// could still charge it, so there is nothing to cancel.
	ErrNoSubscription = errors.New("organization has no live subscription")
	// ErrPaymentProvider means Razorpay or Paddle failed or refused the request.
	ErrPaymentProvider = errors.New("payment provider failed")
	// ErrInvalidSignature means the webhook is not signed with the webhook
	// secret.
	ErrInvalidSignature = errors.New("invalid webhook signature")
	// ErrInvalidEvent means a correctly signed webhook could not be read.
	ErrInvalidEvent = errors.New("invalid webhook event")
)

// ErrPaymentUnavailable means checkout, cancellation and webhooks are disabled.
var ErrPaymentUnavailable = errors.New("payment provider is not configured")

// ErrPlanUnavailable means the selected plan has no configured Razorpay plan ID.
var ErrPlanUnavailable = errors.New("selected plan is not configured for checkout")

// ErrUnknownPlan means a provider reported a subscription to a plan or price
// id this server was not given. It is our configuration that is wrong, not
// the event: the customer has paid and their plan is not switched on.
var ErrUnknownPlan = errors.New("provider plan id matches no configured plan")

// Plans.
const (
	PlanFree  = plans.Free
	PlanBasic = plans.Basic
	PlanPro   = plans.Pro
)

// totalCount is how many billing cycles a subscription runs before Razorpay
// completes it: ten years of a monthly plan. Razorpay requires a finite count.
const totalCount = 120

// orgNote is the subscription note that ties a Razorpay subscription to its
// organization.
const orgNote = "organization_id"

// liveStatuses are the states of a subscription that may still charge the
// customer; a new checkout must not replace one.
var liveStatuses = []string{"authenticated", "active", "pending", "halted", "paused"}

// renewalGrace is how long a renewing plan stays paid past its period end
// while the renewal's webhook has not arrived: Razorpay redelivers a failed
// webhook for 24 hours. After it the plan reads as Free, so a missed
// cancellation or expiry never leaves a paid plan running for free.
const renewalGrace = 3 * 24 * time.Hour

// proStatuses are the states that grant the paid plan. "pending" is
// Razorpay retrying a failed charge, a grace period; "halted" is retries
// exhausted.
var proStatuses = []string{"authenticated", "active", "pending"}

// knownStatuses are every Razorpay subscription state.
var knownStatuses = append([]string{"created", "cancelled", "completed", "expired"}, liveStatuses...)

// handledEvents change the stored subscription state; other events are
// acknowledged and ignored.
var handledEvents = []string{
	"subscription.activated",
	"subscription.charged",
	"subscription.cancelled",
	"subscription.halted",
	"subscription.completed",
}

// Status is an organization's plan.
type Status struct {
	Plan string `json:"plan"`
	// Status is the Razorpay subscription state, or "none".
	Status string `json:"status"`
	// Currency is what the subscription is billed in; "" without one.
	Currency         string     `json:"currency"`
	CurrentPeriodEnd *time.Time `json:"currentPeriodEnd"`
	// CancelAtPeriodEnd is true when the customer cancelled: the plan runs
	// until CurrentPeriodEnd and is not charged again.
	CancelAtPeriodEnd bool `json:"cancelAtPeriodEnd"`
	// Unlimited is true for Uplumo's own workspaces: every feature, no
	// limits, nothing to pay.
	Unlimited bool `json:"unlimited"`
}

// LimitUsage compares retained workspace data with the active plan. Existing
// data is never removed after a downgrade.
type LimitUsage struct {
	Used     int  `json:"used"`
	Limit    int  `json:"limit"`
	Exceeded bool `json:"exceeded"`
}

// PlanUsage is the customer-visible state of every count-based plan limit.
type PlanUsage struct {
	Sites           LimitUsage `json:"sites"`
	Members         LimitUsage `json:"members"`
	TrackedKeywords LimitUsage `json:"trackedKeywords"`
}

// Payment providers, stored with each subscription, pack order and payment.
const (
	providerRazorpay = "razorpay"
	providerPaddle   = "paddle"
)

// Checkout is what the browser needs to start paying for a subscription:
// Razorpay Checkout for rupees, Paddle Checkout for US dollars.
type Checkout struct {
	Provider       string `json:"provider"`
	SubscriptionID string `json:"subscriptionId,omitempty"`
	KeyID          string `json:"keyId,omitempty"`
	TransactionID  string `json:"transactionId,omitempty"`
	ClientToken    string `json:"clientToken,omitempty"`
}

// WebhookResult says what a webhook delivery did.
type WebhookResult string

// Webhook results.
const (
	WebhookProcessed WebhookResult = "processed"
	WebhookDuplicate WebhookResult = "duplicate"
	WebhookIgnored   WebhookResult = "ignored"
)

// Service is the billing use cases.
type Service struct {
	repo     repository
	razorpay *razorpay.Client
	// planIDs maps a plan to the Razorpay plan that bills it in rupees.
	planIDs map[string]string
	// paddle sells in US dollars; nil without Paddle configured.
	paddle *paddleBilling
	// sellsUSD is set by EnablePaddle once every Paddle price matched the
	// catalog. Until then Paddle webhooks still apply (a running dollar
	// subscription keeps renewing) but nothing new is sold in dollars.
	sellsUSD      bool
	webhookSecret string
	staffEmails   []string
	Forecast      func(context.Context, string, time.Time) (int64, error)
	// now is the clock that ends a plan at its period end; nil is time.Now.
	now func() time.Time
}

// NewService returns a Service that sells only Pro, as the Razorpay plan
// planID, and verifies webhooks with webhookSecret.
func NewService(db *pgxpool.Pool, rzp *razorpay.Client, planID, webhookSecret string) *Service {
	return NewPlanService(db, rzp, map[string]string{PlanPro: planID}, webhookSecret)
}

// NewPlanService returns a Service that sells each plan in planIDs as the
// Razorpay plan it maps to. A plan with no id cannot be bought.
func NewPlanService(db *pgxpool.Pool, rzp *razorpay.Client, planIDs map[string]string, webhookSecret string) *Service {
	configured := make(map[string]string, len(planIDs))
	for plan, id := range planIDs {
		if id != "" {
			configured[plan] = id
		}
	}
	return &Service{repo: repository{db: db}, razorpay: rzp, planIDs: configured, webhookSecret: webhookSecret}
}

// NewReadOnlyService exposes existing subscription state without enabling payments.
func NewReadOnlyService(db *pgxpool.Pool) *Service {
	return &Service{repo: repository{db: db}}
}

// PaymentsConfigured reports whether this service can accept payment actions.
func (s *Service) PaymentsConfigured() bool {
	return s != nil && s.razorpay != nil && s.webhookSecret != ""
}

// SellsInUSD reports whether customers outside India are billed in US
// dollars.
func (s *Service) SellsInUSD() bool {
	return s != nil && s.sellsUSD
}

// CurrencyFor is the currency a visitor from country is billed in.
func (s *Service) CurrencyFor(country string) string {
	if !s.SellsInUSD() {
		return plans.INR
	}
	return plans.CurrencyFor(country)
}

// AvailablePlans reports plans configured for checkout.
func (s *Service) AvailablePlans() []string {
	if s == nil {
		return nil
	}
	available := make([]string, 0, len(s.planIDs))
	for _, plan := range plans.Paid() {
		if s.planIDs[plan] != "" {
			available = append(available, plan)
		}
	}
	return available
}

// VerifyPlan checks the Razorpay plan that bills plan in rupees without
// creating a subscription or payment: monthly, in rupees, at exactly the
// catalog price. A customer must never be charged other than what the
// pricing page showed.
func (s *Service) VerifyPlan(ctx context.Context, plan string) error {
	if !s.PaymentsConfigured() {
		return ErrPaymentUnavailable
	}
	definition, ok := plans.Get(plan)
	id := s.planIDs[plan]
	if !ok || definition.Price(plans.INR) <= 0 || id == "" {
		return ErrPlanUnavailable
	}
	terms, err := s.razorpay.FetchPlan(ctx, id)
	if err != nil {
		return fmt.Errorf("verify checkout plan: %w: %w", ErrPaymentProvider, err)
	}
	if terms.Period != "monthly" || terms.Interval != 1 || terms.Item.Currency != plans.INR || terms.Item.Amount != int64(definition.Price(plans.INR))*100 {
		return fmt.Errorf("%w: provider plan %s differs from the %s INR catalog price", ErrPlanUnavailable, id, plan)
	}
	return nil
}

// MonthlyGrantFor returns the credits a paid month of plan grants.
func (s *Service) MonthlyGrantFor(plan string) int64 {
	definition, _ := plans.Get(plan)
	return definition.MonthlyCredits
}

// SetStaffEmails names the people whose own workspaces are never limited by
// a plan: a workspace is unlimited when its owner has one of these verified
// addresses. Call it before the service is used.
func (s *Service) SetStaffEmails(emails []string) {
	s.staffEmails = make([]string, 0, len(emails))
	for _, email := range emails {
		if email = strings.ToLower(strings.TrimSpace(email)); email != "" {
			s.staffEmails = append(s.staffEmails, email)
		}
	}
}

// Status returns orgID's plan. Without a subscription it is the free plan.
// A staff workspace reads as Business and unlimited whatever it subscribed to.
func (s *Service) Status(ctx context.Context, orgID string) (Status, error) {
	status, err := s.subscribedStatus(ctx, orgID)
	if err != nil || len(s.staffEmails) == 0 {
		return status, err
	}
	staff, err := s.repo.ownedByAny(ctx, orgID, s.staffEmails)
	if err != nil {
		return Status{}, fmt.Errorf("billing status of organization %s: %w", orgID, err)
	}
	if staff {
		status.Plan, status.Unlimited = plans.Unlimited.ID, true
	}
	return status, nil
}

// subscribedStatus is the plan orgID's subscription pays for.
func (s *Service) subscribedStatus(ctx context.Context, orgID string) (Status, error) {
	sub, found, err := s.repo.subscription(ctx, orgID)
	if err != nil {
		return Status{}, fmt.Errorf("billing status of organization %s: %w", orgID, err)
	}
	if !found {
		return Status{Plan: PlanFree, Status: "none"}, nil
	}
	status := sub.Status
	if s.lapsed(sub) {
		// The provider never told us the plan ended; it ended all the same.
		status = "expired"
	}
	plan := PlanFree
	if _, sold := plans.Get(sub.Plan); sold && slices.Contains(proStatuses, status) {
		// A plan that left the catalog (Agency) reads as Free, as it unlocks.
		plan = sub.Plan
	}
	periodEnd := sub.CurrentPeriodEnd
	if periodEnd != nil {
		utc := periodEnd.UTC()
		periodEnd = &utc
	}
	return Status{
		Plan: plan, Status: status, Currency: sub.Currency, CurrentPeriodEnd: periodEnd,
		CancelAtPeriodEnd: sub.CancelAtPeriodEnd && slices.Contains(liveStatuses, status),
	}, nil
}

// PaidNowSQL is the SQL condition that the go_billing_subscriptions row
// named alias pays for its plan now, the same rule as Status and lapsed, for
// reports that count paying workspaces in SQL.
func PaidNowSQL(alias string) string {
	quoted := make([]string, len(proStatuses))
	for i, status := range proStatuses {
		quoted[i] = "'" + status + "'"
	}
	return fmt.Sprintf(`(%[1]s.status IN (%[2]s) AND (%[1]s.current_period_end IS NULL
		OR now() < %[1]s.current_period_end + CASE WHEN %[1]s.cancel_at_period_end THEN interval '0' ELSE interval '%[3]d seconds' END))`,
		alias, strings.Join(quoted, ","), int(renewalGrace.Seconds()))
}

// lapsed reports whether sub's paid period is over though its stored state
// still grants the plan: a cancelled plan ends at its period end, a renewing
// one renewalGrace later when no renewal arrived.
func (s *Service) lapsed(sub subscription) bool {
	if sub.CurrentPeriodEnd == nil || !slices.Contains(proStatuses, sub.Status) {
		return false
	}
	end := *sub.CurrentPeriodEnd
	if !sub.CancelAtPeriodEnd {
		end = end.Add(renewalGrace)
	}
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	return !now().Before(end)
}

// IsUnlimited reports whether orgID is a staff workspace.
func (s *Service) IsUnlimited(ctx context.Context, orgID string) (bool, error) {
	status, err := s.Status(ctx, orgID)
	return status.Unlimited, err
}

// entitlement is what orgID may use: its plan's features and limits.
func (s *Service) entitlement(ctx context.Context, orgID string) (plans.Definition, error) {
	status, err := s.Status(ctx, orgID)
	if err != nil {
		return plans.Definition{}, err
	}
	if status.Unlimited {
		return plans.Unlimited, nil
	}
	definition, ok := plans.Get(status.Plan)
	if !ok {
		// A plan that left the catalog must not unlock anything.
		definition, _ = plans.Get(PlanFree)
	}
	return definition, nil
}

// Allows reports whether orgID's plan includes feature.
func (s *Service) Allows(ctx context.Context, orgID string, feature plans.Feature) (bool, error) {
	definition, err := s.entitlement(ctx, orgID)
	if err != nil {
		return false, err
	}
	return definition.Allows(feature), nil
}

// UsageAgainstPlan reports retained data against the current plan limits.
func (s *Service) UsageAgainstPlan(ctx context.Context, orgID string) (PlanUsage, error) {
	definition, err := s.entitlement(ctx, orgID)
	if err != nil {
		return PlanUsage{}, err
	}
	usage, err := s.repo.planUsage(ctx, orgID)
	if err != nil {
		return PlanUsage{}, err
	}
	item := func(used, limit int) LimitUsage {
		return LimitUsage{Used: used, Limit: limit, Exceeded: limit > 0 && used > limit}
	}
	sites := item(usage.Sites, definition.Sites)
	// Sites kept from a plan's earlier, larger allowance keep working; only
	// new sites stop at the current one (CreateLimited).
	pauseAbove := max(definition.Sites, definition.PauseAboveSites)
	sites.Exceeded = definition.Sites > 0 && usage.Sites > pauseAbove
	if definition.Allows(plans.SiteAddOn) && definition.Sites > 0 {
		active, peak, err := s.repo.addOnSites(ctx, orgID)
		if err != nil {
			return PlanUsage{}, err
		}
		// New sites need a running add-on; sites added under an add-on that
		// has since run out keep working, so paid work does not pause.
		sites.Limit += active
		sites.Exceeded = usage.Sites > pauseAbove+max(active, peak)
	}
	// Keywords tracked under a plan's earlier, larger allowance keep being
	// checked; only new keywords stop at the current one (KeywordLimit).
	keywords := item(usage.TrackedKeywords, definition.TrackedKeywords)
	keywords.Exceeded = definition.TrackedKeywords > 0 && usage.TrackedKeywords > max(definition.TrackedKeywords, definition.PauseAboveKeywords)
	return PlanUsage{
		Sites:           sites,
		Members:         item(usage.Members, definition.Members),
		TrackedKeywords: keywords,
	}, nil
}

// WithinPlanLimits is false after a downgrade leaves retained data above any
// current limit. Paid provider work stays paused until the user archives or
// removes enough data, while reads and deletion remain available.
func (s *Service) WithinPlanLimits(ctx context.Context, orgID string) (bool, error) {
	status, err := s.Status(ctx, orgID)
	if err != nil || status.Unlimited {
		return status.Unlimited, err
	}
	usage, err := s.UsageAgainstPlan(ctx, orgID)
	if err != nil {
		return false, err
	}
	return !usage.Sites.Exceeded && !usage.Members.Exceeded && !usage.TrackedKeywords.Exceeded, nil
}

// FeatureGate answers one question for one feature: does this organization's
// plan include it.
type FeatureGate struct {
	service *Service
	feature plans.Feature
}

// Gate returns the check for feature, in the shape the feature packages ask
// for.
func (s *Service) Gate(feature plans.Feature) FeatureGate {
	return FeatureGate{service: s, feature: feature}
}

// HasPaidPlan reports whether orgID's plan includes the gate's feature. The
// name is the one the feature packages declared when there was one paid plan.
func (g FeatureGate) HasPaidPlan(ctx context.Context, orgID string) (bool, error) {
	return g.service.Allows(ctx, orgID, g.feature)
}

// SiteLimit returns how many active sites orgID may have, including running
// site add-ons; 0 is no limit.
func (s *Service) SiteLimit(ctx context.Context, orgID string) (int, error) {
	definition, err := s.entitlement(ctx, orgID)
	if err != nil || definition.Sites == 0 || !definition.Allows(plans.SiteAddOn) {
		return definition.Sites, err
	}
	active, _, err := s.repo.addOnSites(ctx, orgID)
	return definition.Sites + active, err
}

// KeywordLimit returns how many keywords orgID may track; 0 is no limit.
// A plan without rank tracking is stopped by its feature gate, not here.
func (s *Service) KeywordLimit(ctx context.Context, orgID string) (int, error) {
	definition, err := s.entitlement(ctx, orgID)
	return definition.TrackedKeywords, err
}

// WeeklyOpportunityLimit returns how many SEO opportunities orgID's plan
// picks per website each week; 0 means the plan has none.
func (s *Service) WeeklyOpportunityLimit(ctx context.Context, orgID string) (int, error) {
	definition, err := s.entitlement(ctx, orgID)
	return definition.WeeklyOpportunities, err
}

// MonthlyCreditLimit returns the recurring provider budget granted by the
// active plan. Staff workspaces return 0, which means unlimited.
func (s *Service) MonthlyCreditLimit(ctx context.Context, orgID string) (int64, error) {
	definition, err := s.entitlement(ctx, orgID)
	return definition.MonthlyCredits, err
}

// WorkspaceDailyLimitUSD is the most orgID may spend at the providers in one
// day. There is none: a customer who paid for credits may spend them in any
// order, and the credits are the limit (each call charges its real cost times
// the 1.28 markup, so spending can never pass what was paid). A third-of-the-
// month day cap stopped paying customers with a refusal that read "used
// today's share". SpendGuard still enforces a limit when one is returned, and
// the global emergency limit still applies. 0 is no limit.
func (s *Service) WorkspaceDailyLimitUSD(context.Context, string) (float64, error) {
	return 0, nil
}

// SerpDepthLimit returns how deep orgID's rank tracking may look; 0 is no
// limit.
func (s *Service) SerpDepthLimit(ctx context.Context, orgID string) (int, error) {
	definition, err := s.entitlement(ctx, orgID)
	return definition.MaxSerpDepth, err
}

// MemberLimit returns how many people orgID's workspace may hold; 0 is no
// limit.
func (s *Service) MemberLimit(ctx context.Context, orgID string) (int, error) {
	definition, err := s.entitlement(ctx, orgID)
	return definition.Members, err
}

// Checkout creates a Razorpay subscription to the pro plan for orgID. The
// caller must have checked that the user may manage the organization's
// billing. It returns ErrAlreadySubscribed when orgID's subscription is live.
func (s *Service) Checkout(ctx context.Context, orgID string) (Checkout, error) {
	return s.CheckoutPlan(ctx, orgID, PlanPro, plans.INR)
}

// CheckoutPlan starts a subscription for a selected configured plan, billed
// in currency: a Razorpay subscription in rupees, a Paddle transaction in US
// dollars (Paddle creates the subscription once it is paid). The caller
// decides the currency from where the request comes from (CurrencyFor),
// never from what the browser asks for.
//
// A workspace has at most one payable checkout at a time, so a second tab or
// a double click can never be charged twice. Checkouts of one workspace are
// serialized; an unpaid checkout of the same plan in the same currency is
// handed out again, and any other unpaid one is cancelled before the new one
// is created. If a Razorpay cancel fails, checkout fails rather than leave
// two payable subscriptions; a Paddle transaction that cannot be cancelled
// is left, and a second subscription paid on it is cancelled and refunded
// by its webhook.
func (s *Service) CheckoutPlan(ctx context.Context, orgID, plan, currency string) (Checkout, error) {
	if !s.PaymentsConfigured() {
		return Checkout{}, ErrPaymentUnavailable
	}
	if s.planIDs[plan] == "" || (currency == plans.USD && !s.sellsUSD) || (currency != plans.INR && currency != plans.USD) {
		return Checkout{}, ErrPlanUnavailable
	}
	q, unlock, err := s.repo.lockBillingOperation(ctx, "checkout:"+orgID)
	if err != nil {
		return Checkout{}, fmt.Errorf("checkout for organization %s: %w", orgID, err)
	}
	defer unlock()
	// The session can have been authorized before a concurrent account erasure
	// won the checkout lock. Never call a provider for the deleted workspace.
	var organizationExists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM organization WHERE id = $1)`, orgID).Scan(&organizationExists); err != nil {
		return Checkout{}, fmt.Errorf("check checkout organization: %w", err)
	}
	if !organizationExists {
		return Checkout{}, ErrPlanUnavailable
	}
	current, found, err := loadSubscription(ctx, q, orgID)
	if err != nil {
		return Checkout{}, fmt.Errorf("checkout for organization %s: %w", orgID, err)
	}
	if found && slices.Contains(liveStatuses, current.Status) {
		if !s.lapsed(current) {
			return Checkout{}, ErrAlreadySubscribed
		}
		if err := s.endLapsed(ctx, orgID, current); err != nil {
			return Checkout{}, fmt.Errorf("checkout for organization %s: %w", orgID, err)
		}
		current.Status = "expired"
	}
	provider := providerRazorpay
	if currency == plans.USD {
		provider = providerPaddle
		err = s.verifyPaddlePlan(ctx, plan)
	} else {
		err = s.VerifyPlan(ctx, plan)
	}
	if err != nil {
		return Checkout{}, err
	}
	if found && current.Status == "created" {
		if current.Plan == plan && current.Currency == currency && current.Provider == provider {
			return s.checkoutFor(current.Provider, current.ID), nil
		}
		if err := s.dropUnpaid(ctx, current); err != nil {
			return Checkout{}, fmt.Errorf("checkout for organization %s: %w", orgID, err)
		}
	}

	var id, status string
	var createdAt time.Time
	if provider == providerPaddle {
		txn, err := s.paddle.client.CreateTransaction(ctx, s.paddle.priceIDs[plan], plans.USD, map[string]string{orgNote: orgID})
		if err != nil {
			return Checkout{}, fmt.Errorf("checkout for organization %s: %w: %w", orgID, ErrPaymentProvider, err)
		}
		id, status, createdAt = txn.ID, "created", txn.CreatedAt
	} else {
		sub, err := s.razorpay.CreateSubscription(ctx, s.planIDs[plan], totalCount, map[string]string{orgNote: orgID})
		if err != nil {
			return Checkout{}, fmt.Errorf("checkout for organization %s: %w: %w", orgID, ErrPaymentProvider, err)
		}
		id, status, createdAt = sub.ID, sub.Status, time.Unix(sub.CreatedAt, 0)
	}
	// A webhook may have made another subscription live since the check
	// above; the new checkout then stays unpaid.
	replaced, err := startSubscription(ctx, q, subscription{OrganizationID: orgID, ID: id, Plan: plan, Currency: currency, Provider: provider, Status: status, EventAt: createdAt}, liveStatuses)
	if err != nil {
		return Checkout{}, fmt.Errorf("checkout for organization %s: %w", orgID, err)
	}
	if !replaced {
		return Checkout{}, ErrAlreadySubscribed
	}
	return s.checkoutFor(provider, id), nil
}

// checkoutFor is what the browser needs to pay checkout id at provider.
func (s *Service) checkoutFor(provider, id string) Checkout {
	if provider == providerPaddle {
		return Checkout{Provider: providerPaddle, TransactionID: id, ClientToken: s.paddle.clientToken}
	}
	return Checkout{Provider: providerRazorpay, SubscriptionID: id, KeyID: s.razorpay.KeyID()}
}

// endLapsed ends a subscription whose paid period is over (see lapsed) before
// a new checkout replaces it. A renewing one is cancelled at its provider
// first, so the old and the new subscription can never both charge; one
// cancelled at period end has already stopped charging.
func (s *Service) endLapsed(ctx context.Context, orgID string, lapsed subscription) error {
	if !lapsed.CancelAtPeriodEnd {
		var stopper subscriptionStopper = razorpayStopper{s.razorpay}
		if lapsed.Provider == providerPaddle {
			if s.paddle == nil {
				return ErrPaymentUnavailable
			}
			stopper = paddleStopper{s.paddle.client}
		}
		if err := stopper.cancelNow(ctx, lapsed.ID); err != nil {
			return fmt.Errorf("end lapsed subscription %s: %w: %w", lapsed.ID, ErrPaymentProvider, err)
		}
	}
	if _, err := s.repo.markCancelled(ctx, orgID, lapsed.ID, "expired", false); err != nil {
		return fmt.Errorf("end lapsed subscription %s: %w", lapsed.ID, err)
	}
	return nil
}

// dropUnpaid cancels an unpaid checkout that a new one replaces.
func (s *Service) dropUnpaid(ctx context.Context, unpaid subscription) error {
	if unpaid.Provider == providerPaddle {
		if s.paddle == nil {
			return nil
		}
		if err := s.paddle.client.CancelTransaction(ctx, unpaid.ID); err != nil {
			slog.WarnContext(ctx, "unpaid Paddle transaction left open", "transaction", unpaid.ID, "err", err)
		}
		return nil
	}
	if _, err := s.razorpay.CancelSubscription(ctx, unpaid.ID, false); err != nil {
		return fmt.Errorf("cancel unpaid subscription %s: %w: %w", unpaid.ID, ErrPaymentProvider, err)
	}
	return nil
}

// Cancel stops orgID's subscription from charging again and returns the
// plan that results. The caller must have checked that the user may manage
// the organization's billing. It returns ErrNoSubscription when there is
// nothing live to cancel.
//
// A subscription with a paid cycle running is cancelled at the end of that
// cycle, so the customer keeps what they paid for. Any other live state
// (the first charge has not happened, or a charge is failing) has no paid
// time left and ends now. Cancelling twice is not an error.
func (s *Service) Cancel(ctx context.Context, orgID string) (Status, error) {
	if !s.PaymentsConfigured() {
		return Status{}, ErrPaymentUnavailable
	}
	current, found, err := s.repo.subscription(ctx, orgID)
	if err != nil {
		return Status{}, fmt.Errorf("cancel for organization %s: %w", orgID, err)
	}
	if !found || !slices.Contains(liveStatuses, current.Status) {
		return Status{}, ErrNoSubscription
	}
	if current.CancelAtPeriodEnd {
		return s.Status(ctx, orgID)
	}

	atPeriodEnd := current.Status == "active"
	var status string
	if current.Provider == providerPaddle {
		status, err = s.cancelPaddle(ctx, current.ID, atPeriodEnd)
	} else {
		var sub razorpay.Subscription
		sub, err = s.razorpay.CancelSubscription(ctx, current.ID, atPeriodEnd)
		status = sub.Status
	}
	if err != nil {
		return Status{}, fmt.Errorf("cancel for organization %s: %w: %w", orgID, ErrPaymentProvider, err)
	}
	if !slices.Contains(knownStatuses, status) {
		return Status{}, fmt.Errorf("cancel for organization %s: %w: subscription has status %q", orgID, ErrPaymentProvider, status)
	}
	// The provider has cancelled it either way. If the row moved on to another
	// subscription meanwhile, that one is not the one cancelled.
	if _, err := s.repo.markCancelled(ctx, orgID, current.ID, status, atPeriodEnd && slices.Contains(liveStatuses, status)); err != nil {
		return Status{}, fmt.Errorf("cancel for organization %s: %w", orgID, err)
	}
	return s.Status(ctx, orgID)
}

// HandleWebhook applies a Razorpay webhook delivery. body is the raw request
// body, signature the X-Razorpay-Signature header and eventID the
// X-Razorpay-Event-Id header, which is the same on every redelivery.
//
// Each subscription event carries the subscription's full state, which
// replaces the stored state unless that is newer, so deliveries may arrive
// in any order. Events for organizations that no longer exist, or without
// the organization note, are ignored.
func (s *Service) HandleWebhook(ctx context.Context, body []byte, signature, eventID string) (WebhookResult, error) {
	if !s.PaymentsConfigured() {
		return "", ErrPaymentUnavailable
	}
	if !razorpay.ValidSignature(body, signature, s.webhookSecret) {
		return "", ErrInvalidSignature
	}
	var event razorpay.Event
	if err := json.Unmarshal(body, &event); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	switch event.Event {
	case "payment.captured":
		return s.applyTopUpPayment(ctx, body)
	case "payment.authorized":
		return s.captureTopUpPayment(ctx, body)
	case "refund.processed":
		return s.applyRefund(ctx, event)
	}
	if !slices.Contains(handledEvents, event.Event) {
		return WebhookIgnored, nil
	}
	if eventID == "" || strings.HasPrefix(eventID, "duplicate-") {
		return "", fmt.Errorf("%w: missing or invalid event id", ErrInvalidEvent)
	}
	if event.Payload.Subscription == nil {
		return "", fmt.Errorf("%w: %s has no subscription", ErrInvalidEvent, event.Event)
	}
	sub := event.Payload.Subscription.Entity
	if sub.ID == "" || !slices.Contains(knownStatuses, sub.Status) {
		return "", fmt.Errorf("%w: subscription %q has status %q", ErrInvalidEvent, sub.ID, sub.Status)
	}
	orgID := sub.Note(orgNote)
	if orgID == "" {
		return WebhookIgnored, nil
	}

	var periodEnd *time.Time
	if sub.CurrentEnd != nil {
		end := time.Unix(*sub.CurrentEnd, 0).UTC()
		periodEnd = &end
	}
	// The plan comes from Razorpay, which knows what was paid for, never
	// from what the browser asked for at checkout.
	plan := planFor(s.planIDs, sub.PlanID)
	if plan == "" {
		return "", fmt.Errorf("%w: subscription %s of organization %s is on plan %q", ErrUnknownPlan, sub.ID, orgID, sub.PlanID)
	}
	grantCredits := s.grantFor(event.Event, sub.Status, plan)
	var grantIdentities []string
	if grantCredits > 0 {
		// The delivery header is not covered by Razorpay's signature. Bind
		// monthly credits to the verified body as well, so replaying it with
		// a different header cannot mint another grant.
		grantIdentities = []string{fmt.Sprintf("signed-plan-grant:%x", sha256.Sum256(body))}
		if payment := event.Payload.Payment; payment != nil && payment.Entity.ID != "" {
			grantIdentities = append(grantIdentities, "razorpay-payment:"+payment.Entity.ID)
		}
	}
	outcome, err := s.repo.applyEvent(ctx, eventID, subscription{
		OrganizationID:   orgID,
		ID:               sub.ID,
		Plan:             plan,
		Currency:         plans.INR,
		Provider:         providerRazorpay,
		Status:           sub.Status,
		CurrentPeriodEnd: periodEnd,
		EventAt:          time.Unix(event.CreatedAt, 0).UTC(),
	}, liveStatuses, grantCredits, grantIdentities)
	if err != nil {
		return "", fmt.Errorf("apply %s event %s: %w", event.Event, eventID, err)
	}
	if outcome != eventSecondLiveSubscription {
		// After the state change, so a recording failure is retried by
		// Razorpay's redelivery; the payment id keeps it counted once.
		if err := s.recordSubscriptionCharge(ctx, orgID, plan, event); err != nil {
			return "", err
		}
	}
	switch outcome {
	case eventDuplicateDelivery:
		return WebhookDuplicate, nil
	case eventSecondLiveSubscription:
		paymentID := ""
		if event.Payload.Payment != nil {
			paymentID = event.Payload.Payment.Entity.ID
		}
		return s.stopSecondSubscription(ctx, orgID, sub.ID, paymentID, eventID, razorpayStopper{s.razorpay})
	}
	return WebhookProcessed, nil
}

// subscriptionStopper ends a second live subscription of a workspace at its
// provider and refunds the payment that started it.
type subscriptionStopper interface {
	// cancelNow ends subscription id now. It succeeds when the subscription
	// has already ended.
	cancelNow(ctx context.Context, id string) error
	refund(ctx context.Context, paymentID string) error
}

type razorpayStopper struct{ client *razorpay.Client }

func (r razorpayStopper) cancelNow(ctx context.Context, id string) error {
	sub, cancelErr := r.client.CancelSubscription(ctx, id, false)
	if cancelErr != nil {
		var err error
		if sub, err = r.client.FetchSubscription(ctx, id); err != nil {
			return cancelErr
		}
	}
	if !slices.Contains([]string{"cancelled", "completed", "expired"}, sub.Status) {
		return fmt.Errorf("second subscription %s has status %q after cancellation", id, sub.Status)
	}
	return nil
}

func (r razorpayStopper) refund(ctx context.Context, paymentID string) error {
	if err := r.client.RefundPayment(ctx, paymentID); err != nil {
		if payment, fetchErr := r.client.FetchPayment(ctx, paymentID); fetchErr != nil || payment.Status != "refunded" {
			return err
		}
	}
	return nil
}

// stopSecondSubscription resumes cancellation and refund independently on redelivery.
func (s *Service) stopSecondSubscription(ctx context.Context, orgID, subID, paymentID, eventID string, stop subscriptionStopper) (WebhookResult, error) {
	q, unlock, err := s.repo.lockBillingOperation(ctx, "duplicate-subscription:"+orgID+":"+subID)
	if err != nil {
		return "", err
	}
	defer unlock()

	seen, err := eventRecorded(ctx, q, eventID)
	if err != nil {
		return "", err
	}
	if seen {
		return WebhookDuplicate, nil
	}

	cancelledKey := "duplicate-cancelled:" + orgID + ":" + subID
	cancelled, err := eventRecorded(ctx, q, cancelledKey)
	if err != nil {
		return "", err
	}
	if !cancelled {
		if err := stop.cancelNow(ctx, subID); err != nil {
			return "", fmt.Errorf("cancel second live subscription %s of organization %s: %w: %w", subID, orgID, ErrPaymentProvider, err)
		}
		if err := recordEvent(ctx, q, cancelledKey); err != nil {
			return "", err
		}
	}

	if paymentID != "" {
		refundedKey := "duplicate-refunded:" + orgID + ":" + paymentID
		refunded, err := eventRecorded(ctx, q, refundedKey)
		if err != nil {
			return "", err
		}
		if !refunded {
			if err := stop.refund(ctx, paymentID); err != nil {
				return "", fmt.Errorf("refund second subscription payment %s: %w: %w", paymentID, ErrPaymentProvider, err)
			}
			if err := recordEvent(ctx, q, refundedKey); err != nil {
				return "", err
			}
		}
	}
	if err := recordEvent(ctx, q, eventID); err != nil {
		return "", err
	}
	return WebhookProcessed, nil
}

// grantFor is the credits a webhook delivery earns: one monthly grant per
// charge of a live subscription.
func (s *Service) grantFor(event, status, plan string) int64 {
	if event != "subscription.charged" || !slices.Contains(liveStatuses, status) {
		return 0
	}
	return s.MonthlyGrantFor(plan)
}

func planFor(ids map[string]string, id string) string {
	for plan, configuredID := range ids {
		if id != "" && id == configuredID {
			return plan
		}
	}
	return ""
}
