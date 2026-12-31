package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/toufiqqureshi/uplumo/backend/internal/paddle"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

// ErrPaddleIncomplete means a plan or pack sold in rupees has no matching
// Paddle price, so nothing is sold in dollars.
var ErrPaddleIncomplete = errors.New("not every plan and pack has a Paddle price")

// paddleBilling sells to customers outside India through Paddle, in US
// dollars, with tax added on top of the catalog price.
type paddleBilling struct {
	client *paddle.Client
	// clientToken lets Paddle.js in the browser open a checkout; it is
	// public by design.
	clientToken   string
	webhookSecret string
	// priceIDs maps a plan id or pack id to the Paddle price that bills it.
	priceIDs map[string]string
}

// paddleOrigins are the transactions that pay for a month of a plan: the
// checkout this server created and each renewal.
var paddleOrigins = []string{"api", "web", "subscription_recurring"}

// SetPaddle configures Paddle so its webhooks apply. It does not start
// selling in dollars; EnablePaddle does. priceIDs maps each plan id and pack
// id to its Paddle price. Call it before the service is used.
func (s *Service) SetPaddle(client *paddle.Client, clientToken, webhookSecret string, priceIDs map[string]string) {
	s.paddle = &paddleBilling{client: client, clientToken: clientToken, webhookSecret: webhookSecret, priceIDs: priceIDs}
}

// EnablePaddle starts billing customers outside India in US dollars, after
// checking that every plan sold in rupees and every pack has a Paddle price
// at the catalog price. Selling some items in each currency would show a
// visitor prices in two currencies, so it is all or nothing. On any failure
// nothing changes and everyone keeps paying in rupees. Call it before the
// service is used.
func (s *Service) EnablePaddle(ctx context.Context) error {
	available := s.AvailablePlans()
	if s.paddle == nil || len(available) == 0 {
		return ErrPaddleIncomplete
	}
	for _, plan := range available {
		if err := s.verifyPaddlePlan(ctx, plan); err != nil {
			return err
		}
	}
	for _, pack := range plans.Packs() {
		// An Uplumo Ads tier is sold in dollars once its Paddle price exists;
		// until then it fails at checkout and does not hold back the other
		// dollar prices.
		if pack.IsAds() && s.paddle.priceIDs[pack.ID] == "" {
			continue
		}
		if err := s.verifyPaddlePack(ctx, pack.ID); err != nil {
			return err
		}
	}
	s.sellsUSD = true
	return nil
}

// verifyPaddlePlan checks that plan's Paddle price bills monthly, in US
// dollars, at exactly the catalog price plus tax.
func (s *Service) verifyPaddlePlan(ctx context.Context, plan string) error {
	definition, ok := plans.Get(plan)
	if !ok {
		return ErrPlanUnavailable
	}
	return s.verifyPaddlePrice(ctx, plan, int64(definition.Price(plans.USD)), true)
}

// verifyPaddlePack checks that pack's Paddle price is one payment, in US
// dollars, at exactly the catalog price plus tax.
func (s *Service) verifyPaddlePack(ctx context.Context, packID string) error {
	pack, ok := plans.GetPack(packID)
	if !ok {
		return errTopUpUnavailable
	}
	return s.verifyPaddlePrice(ctx, packID, pack.Price(plans.USD), false)
}

func (s *Service) verifyPaddlePrice(ctx context.Context, item string, dollars int64, monthly bool) error {
	if s.paddle == nil {
		return ErrPlanUnavailable
	}
	id := s.paddle.priceIDs[item]
	if id == "" || dollars <= 0 {
		return fmt.Errorf("%w: %s has none", ErrPaddleIncomplete, item)
	}
	price, err := s.paddle.client.GetPrice(ctx, id)
	if err != nil {
		return fmt.Errorf("verify Paddle price of %s: %w: %w", item, ErrPaymentProvider, err)
	}
	cycleOK := price.BillingCycle == nil
	if monthly {
		cycleOK = price.BillingCycle != nil && price.BillingCycle.Interval == "month" && price.BillingCycle.Frequency == 1
	}
	// "external" adds tax on top, as the pricing page says ("+ tax").
	if price.Status != "active" || price.TaxMode != "external" || price.UnitPrice.CurrencyCode != plans.USD ||
		price.UnitPrice.Amount != fmt.Sprint(dollars*100) || !cycleOK {
		return fmt.Errorf("%w: Paddle price %s differs from the %s USD catalog price", ErrPlanUnavailable, id, item)
	}
	return nil
}

// planOrPackForPrice is the plan or pack a Paddle price bills.
func (p *paddleBilling) planOrPackForPrice(priceID string) (plan, pack string) {
	item := planFor(p.priceIDs, priceID)
	if _, ok := plans.Get(item); ok {
		return item, ""
	}
	if _, ok := plans.GetPack(item); ok {
		return "", item
	}
	return "", ""
}

// paddleStatus is a Paddle subscription status in the Razorpay words the rest
// of billing reads, or "" for one it does not know. past_due is Paddle
// retrying a failed charge, a grace period like Razorpay's pending.
func paddleStatus(status string) string {
	switch status {
	case "active":
		return "active"
	case "trialing":
		return "authenticated"
	case "past_due":
		return "pending"
	case "paused":
		return "paused"
	case "canceled":
		return "cancelled"
	}
	return ""
}

// cancelPaddle cancels Paddle subscription id and returns its status after.
func (s *Service) cancelPaddle(ctx context.Context, id string, atPeriodEnd bool) (string, error) {
	if s.paddle == nil {
		return "", ErrPaymentUnavailable
	}
	sub, err := s.paddle.client.CancelSubscription(ctx, id, atPeriodEnd)
	if err != nil {
		return "", err
	}
	return paddleStatus(sub.Status), nil
}

// PaddleClientToken is the public token Paddle.js needs, or "" when the
// server does not sell in dollars.
func (s *Service) PaddleClientToken() string {
	if !s.SellsInUSD() {
		return ""
	}
	return s.paddle.clientToken
}

// HandlePaddleWebhook applies a Paddle webhook delivery. body is the raw
// request body and signature the Paddle-Signature header.
//
// A paid transaction grants a month of plan credits or a pack, once per
// transaction; subscription events keep the stored state current. Each
// carries a full state with Paddle's time, so deliveries may arrive in any
// order.
func (s *Service) HandlePaddleWebhook(ctx context.Context, body []byte, signature string) (WebhookResult, error) {
	if s == nil || s.paddle == nil || s.paddle.webhookSecret == "" {
		return "", ErrPaymentUnavailable
	}
	if !paddle.ValidSignature(body, signature, s.paddle.webhookSecret, time.Now()) {
		return "", ErrInvalidSignature
	}
	var event paddle.Event
	if err := json.Unmarshal(body, &event); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	if event.EventID == "" || event.OccurredAt.IsZero() {
		return "", fmt.Errorf("%w: missing event id or time", ErrInvalidEvent)
	}
	switch event.EventType {
	case "transaction.completed":
		return s.applyPaddleTransaction(ctx, event)
	case "adjustment.created", "adjustment.updated":
		return s.applyPaddleAdjustment(ctx, event)
	case "subscription.created", "subscription.updated", "subscription.activated", "subscription.canceled",
		"subscription.past_due", "subscription.paused", "subscription.resumed", "subscription.trialing":
		return s.applyPaddleSubscription(ctx, event)
	}
	return WebhookIgnored, nil
}

// paddleOrganization is the workspace a Paddle entity belongs to: the custom
// data set at checkout, or the workspace that stores the subscription.
func (s *Service) paddleOrganization(ctx context.Context, data paddle.CustomData, subscriptionID string) (string, error) {
	if org := data.String(orgNote); org != "" {
		return org, nil
	}
	if subscriptionID == "" {
		return "", nil
	}
	var org string
	err := s.repo.db.QueryRow(ctx, `SELECT organization_id FROM go_billing_subscriptions WHERE provider = 'paddle' AND provider_subscription_id = $1`, subscriptionID).Scan(&org)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find workspace of Paddle subscription %s: %w", subscriptionID, err)
	}
	return org, nil
}

// applyPaddleSubscription stores the state a subscription.* event carries.
func (s *Service) applyPaddleSubscription(ctx context.Context, event paddle.Event) (WebhookResult, error) {
	var sub paddle.Subscription
	if err := json.Unmarshal(event.Data, &sub); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	status := paddleStatus(sub.Status)
	if sub.ID == "" || status == "" || len(sub.Items) == 0 {
		return "", fmt.Errorf("%w: subscription %q has status %q", ErrInvalidEvent, sub.ID, sub.Status)
	}
	org, err := s.paddleOrganization(ctx, sub.CustomData, sub.ID)
	if err != nil || org == "" {
		return WebhookIgnored, err
	}
	// The plan comes from the price Paddle bills, never from the browser.
	plan, _ := s.paddle.planOrPackForPrice(sub.Items[0].Price.ID)
	if plan == "" {
		return "", fmt.Errorf("%w: Paddle subscription %s of organization %s is on price %q", ErrUnknownPlan, sub.ID, org, sub.Items[0].Price.ID)
	}
	var periodEnd *time.Time
	if sub.CurrentBillingPeriod != nil {
		end := sub.CurrentBillingPeriod.EndsAt.UTC()
		periodEnd = &end
	}
	cancelScheduled := sub.CancelScheduled()
	eventKey := "paddle:" + event.EventID
	outcome, err := s.repo.applyEvent(ctx, eventKey, subscription{
		OrganizationID: org, ID: sub.ID, Plan: plan, Currency: plans.USD, Provider: providerPaddle,
		Status: status, CurrentPeriodEnd: periodEnd, CancelScheduled: &cancelScheduled, EventAt: event.OccurredAt.UTC(),
	}, liveStatuses, 0, nil)
	if err != nil {
		return "", fmt.Errorf("apply %s event %s: %w", event.EventType, event.EventID, err)
	}
	switch outcome {
	case eventDuplicateDelivery:
		return WebhookDuplicate, nil
	case eventSecondLiveSubscription:
		return s.stopSecondSubscription(ctx, org, sub.ID, sub.TransactionID, eventKey, paddleStopper{s.paddle.client})
	}
	return WebhookProcessed, nil
}

// applyPaddleTransaction grants what a completed transaction paid for: a
// month of the plan's credits for a subscription charge, or a pack.
func (s *Service) applyPaddleTransaction(ctx context.Context, event paddle.Event) (WebhookResult, error) {
	var txn paddle.Transaction
	if err := json.Unmarshal(event.Data, &txn); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	if txn.ID == "" || txn.Status != "completed" || len(txn.Items) != 1 {
		return "", fmt.Errorf("%w: transaction %q has status %q and %d items", ErrInvalidEvent, txn.ID, txn.Status, len(txn.Items))
	}
	// Tax is Paddle's to collect and pay; the subtotal is what the catalog
	// price paid for.
	amount, err := paddle.Amount(txn.Details.Totals.Subtotal)
	if err != nil {
		return "", fmt.Errorf("%w: transaction %s: %w", ErrInvalidEvent, txn.ID, err)
	}
	plan, pack := s.paddle.planOrPackForPrice(txn.Items[0].Price.ID)
	if pack != "" {
		return s.grantTopUp(ctx, txn.ID, txn.ID, txn.CurrencyCode, amount, sourcePaddle)
	}
	if plan == "" {
		return "", fmt.Errorf("%w: Paddle transaction %s is for price %q", ErrUnknownPlan, txn.ID, txn.Items[0].Price.ID)
	}
	if txn.SubscriptionID == "" || txn.CurrencyCode != plans.USD {
		return "", fmt.Errorf("%w: plan transaction %s has subscription %q in %q", ErrInvalidEvent, txn.ID, txn.SubscriptionID, txn.CurrencyCode)
	}
	if !slices.Contains(paddleOrigins, txn.Origin) {
		// A proration or one-off charge is not a month of the plan.
		slog.WarnContext(ctx, "Paddle plan transaction not granted", "transaction", txn.ID, "origin", txn.Origin)
		return WebhookIgnored, nil
	}
	org, err := s.paddleOrganization(ctx, txn.CustomData, txn.SubscriptionID)
	if err != nil || org == "" {
		return WebhookIgnored, err
	}
	var periodEnd *time.Time
	if txn.BillingPeriod != nil {
		end := txn.BillingPeriod.EndsAt.UTC()
		periodEnd = &end
	}
	eventKey := "paddle:" + event.EventID
	outcome, err := s.repo.applyEvent(ctx, eventKey, subscription{
		OrganizationID: org, ID: txn.SubscriptionID, Plan: plan, Currency: plans.USD, Provider: providerPaddle,
		Status: "active", CurrentPeriodEnd: periodEnd, EventAt: event.OccurredAt.UTC(),
	}, liveStatuses, s.MonthlyGrantFor(plan), []string{"paddle-transaction:" + txn.ID})
	if err != nil {
		return "", fmt.Errorf("apply %s event %s: %w", event.EventType, event.EventID, err)
	}
	if outcome == eventSecondLiveSubscription {
		return s.stopSecondSubscription(ctx, org, txn.SubscriptionID, txn.ID, eventKey, paddleStopper{s.paddle.client})
	}
	paidAt := txn.BilledAt
	if paidAt.IsZero() {
		paidAt = event.OccurredAt
	}
	// After the state change, so a recording failure is retried by Paddle's
	// redelivery; the transaction id keeps it counted once.
	if err := s.repo.recordPayment(ctx, s.repo.db, txn.ID, org, "subscription", plan, amount, txn.CurrencyCode, paidAt, sourcePaddle); err != nil {
		return "", err
	}
	if outcome == eventDuplicateDelivery {
		return WebhookDuplicate, nil
	}
	return WebhookProcessed, nil
}

// paddleRefundSign says which adjustments change what a payment kept: a refund,
// a chargeback or a chargeback warning takes the money back (1), and a dispute
// Paddle won returns it (-1). Credits (0) leave the payment as it is.
// https://developer.paddle.com/build/transactions/create-transaction-adjustments
func paddleRefundSign(action string) int64 {
	switch action {
	case "refund", "chargeback", "chargeback_warning":
		return 1
	case "chargeback_reverse", "chargeback_warning_reverse":
		return -1
	}
	return 0
}

// applyPaddleAdjustment records an approved refund or chargeback, or the
// reversal of a chargeback, against its payment. Each adjustment counts once,
// however often it is delivered.
func (s *Service) applyPaddleAdjustment(ctx context.Context, event paddle.Event) (WebhookResult, error) {
	var adj paddle.Adjustment
	if err := json.Unmarshal(event.Data, &adj); err != nil {
		return "", fmt.Errorf("%w: %w", ErrInvalidEvent, err)
	}
	sign := paddleRefundSign(adj.Action)
	if sign == 0 || adj.Status != "approved" {
		return WebhookIgnored, nil
	}
	amount, err := paddle.Amount(adj.Totals.Subtotal)
	if err != nil || adj.ID == "" || adj.TransactionID == "" {
		return "", fmt.Errorf("%w: adjustment %q: %w", ErrInvalidEvent, adj.ID, err)
	}
	var result WebhookResult
	err = pgdb.InTx(ctx, s.repo.db, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_billing_payments WHERE payment_id = $1 FOR UPDATE)`, adj.TransactionID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			// The payment's own webhook has not arrived yet; failing makes
			// Paddle deliver the refund again later instead of losing it.
			return errRefundBeforePayment
		}
		tag, err := tx.Exec(ctx, `INSERT INTO go_billing_webhook_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, "paddle-adjustment:"+adj.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			result = WebhookDuplicate
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE go_billing_payments SET amount_refunded = GREATEST(0, LEAST(amount, amount_refunded + $2)) WHERE payment_id = $1`, adj.TransactionID, sign*amount); err != nil {
			return err
		}
		result = WebhookProcessed
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("record Paddle refund %s: %w", adj.ID, err)
	}
	return result, nil
}

// errRefundBeforePayment means a refund arrived before the payment it
// refunds was recorded.
var errRefundBeforePayment = errors.New("refund arrived before its payment")

type paddleStopper struct{ client *paddle.Client }

func (p paddleStopper) cancelNow(ctx context.Context, id string) error {
	sub, cancelErr := p.client.CancelSubscription(ctx, id, false)
	if cancelErr != nil {
		// A redelivery finds it already cancelled, which Paddle refuses.
		var err error
		if sub, err = p.client.GetSubscription(ctx, id); err != nil {
			return cancelErr
		}
	}
	if sub.Status != "canceled" {
		return fmt.Errorf("second subscription %s has status %q after cancellation", id, sub.Status)
	}
	return nil
}

func (p paddleStopper) refund(ctx context.Context, transactionID string) error {
	return p.client.RefundTransaction(ctx, transactionID, "A second subscription to the same workspace was cancelled")
}
