package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/razorpay"
	"github.com/toufiqqureshi/uplumo/backend/internal/referrals"
)

// Payment sources stored in go_billing_payments.source.
const (
	sourceWebhook = "webhook"
	sourceSync    = "razorpay_sync"
	// sourcePaddle is a payment Paddle took as the merchant of record.
	sourcePaddle = "paddle"
)

// execer is a pool or a transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// ledgerWriter is a pool or a transaction.
type ledgerWriter interface {
	execer
	referrals.Beginner
}

// recordPayment adds one captured payment to the revenue ledger. The payment
// id is the key, so webhook redeliveries and repeated syncs never count a
// payment twice. Amounts are in the currency's subunits.
func (r repository) recordPayment(ctx context.Context, q ledgerWriter, paymentID, orgID, kind, item string, amount int64, currency string, paidAt time.Time, source string) error {
	if paymentID == "" || amount <= 0 {
		return nil
	}
	if currency != plans.INR && currency != plans.USD {
		return fmt.Errorf("record payment %s: unsupported currency %q", paymentID, currency)
	}
	// A Paddle payment has Paddle's invoice and takes no Uplumo receipt number.
	_, err := q.Exec(ctx, `INSERT INTO go_billing_payments(payment_id,organization_id,kind,item,amount,currency,paid_at,source,receipt_no)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,CASE WHEN $8='paddle' THEN NULL ELSE nextval('go_billing_receipt_no_seq') END) ON CONFLICT (payment_id) DO NOTHING`,
		paymentID, orgID, kind, item, amount, currency, paidAt.UTC(), source)
	if err != nil {
		return fmt.Errorf("record payment %s: %w", paymentID, err)
	}
	// Also on a redelivery: if the commission failed last time, the
	// provider's retry records it, and the payment id keeps it once.
	return referrals.RecordCommission(ctx, q, paymentID, item, paidAt)
}

// recordSubscriptionCharge stores the payment a subscription.charged event carries.
func (s *Service) recordSubscriptionCharge(ctx context.Context, orgID, plan string, event razorpay.Event) error {
	if event.Event != "subscription.charged" || event.Payload.Payment == nil {
		return nil
	}
	p := event.Payload.Payment.Entity
	paidAt := time.Unix(p.CreatedAt, 0)
	if p.CreatedAt == 0 {
		paidAt = time.Unix(event.CreatedAt, 0)
	}
	return s.repo.recordPayment(ctx, s.repo.db, p.ID, orgID, "subscription", plan, p.Amount, p.Currency, paidAt, sourceWebhook)
}

// adjustPayment adds refund and dispute to what a ledger payment gave back,
// once per key however often it is delivered. dispute is negative when a won
// dispute returns the money. The sums are kept apart from the capped total, so
// a reversal that arrives before its chargeback still cancels it. found is
// false when the ledger has no such payment.
func (r repository) adjustPayment(ctx context.Context, key, paymentID string, refund, dispute int64) (found, applied bool, err error) {
	err = pgdb.InTx(ctx, r.db, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM go_billing_payments WHERE payment_id = $1 FOR UPDATE)`, paymentID).Scan(&found); err != nil || !found {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO go_billing_webhook_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, key)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		applied = true
		_, err = tx.Exec(ctx, `UPDATE go_billing_payments SET refunds = refunds + $2, disputes = disputes + $3,
			amount_refunded = LEAST(amount, GREATEST(0, refunds + $2 + disputes + $3)) WHERE payment_id = $1`, paymentID, refund, dispute)
		return err
	})
	if err != nil {
		return false, false, fmt.Errorf("adjust payment %s: %w", paymentID, err)
	}
	return found, applied, nil
}

// applyLostDispute takes the money of a lost Razorpay dispute off its payment,
// which also takes back its referral commission. amount_deducted is apart from
// the payment's refunded total.
// https://razorpay.com/docs/webhooks/payloads/disputes
func (s *Service) applyLostDispute(ctx context.Context, event razorpay.Event) (WebhookResult, error) {
	if event.Payload.Dispute == nil {
		return "", fmt.Errorf("%w: %s has no dispute", ErrInvalidEvent, event.Event)
	}
	d := event.Payload.Dispute.Entity
	if d.ID == "" || d.PaymentID == "" || d.AmountDeducted < 0 {
		return "", fmt.Errorf("%w: dispute %q of payment %q", ErrInvalidEvent, d.ID, d.PaymentID)
	}
	if d.AmountDeducted == 0 {
		return WebhookIgnored, nil
	}
	found, applied, err := s.repo.adjustPayment(ctx, "razorpay-dispute:"+d.ID, d.PaymentID, 0, d.AmountDeducted)
	switch {
	case err != nil:
		return "", err
	case !found:
		// Another business on this Razorpay account, or a charge whose webhook
		// never came. Failing would make Razorpay disable the webhook, so
		// say it loudly instead: the second kind needs the sync and a hand fix.
		slog.ErrorContext(ctx, "lost dispute for a payment not in the ledger", "dispute", d.ID, "payment", d.PaymentID, "deducted", d.AmountDeducted)
		return WebhookIgnored, nil
	case !applied:
		return WebhookDuplicate, nil
	}
	return WebhookProcessed, nil
}

// raiseRefunded sets a ledger payment's refunds to refunded (capped
// at the payment) unless they are already higher. found is false when the
// ledger has no such payment; raised is true when the amount went up.
func (r repository) raiseRefunded(ctx context.Context, paymentID string, refunded int64) (found, raised bool, err error) {
	var before, after int64
	err = r.db.QueryRow(ctx, `WITH old AS (SELECT amount_refunded FROM go_billing_payments WHERE payment_id=$1 FOR UPDATE)
		UPDATE go_billing_payments p SET refunds=GREATEST(p.refunds, LEAST($2, p.amount)),
			amount_refunded=LEAST(p.amount, GREATEST(0, GREATEST(p.refunds, LEAST($2, p.amount)) + p.disputes))
		FROM old WHERE p.payment_id=$1 RETURNING old.amount_refunded, p.amount_refunded`, paymentID, refunded).Scan(&before, &after)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, fmt.Errorf("record refund of payment %s: %w", paymentID, err)
	}
	return true, after > before, nil
}

// applyRefund records a refund.processed event. Its payment carries the
// payment's running refunded total, which only grows, so redeliveries and
// out-of-order deliveries never lower it.
func (s *Service) applyRefund(ctx context.Context, event razorpay.Event) (WebhookResult, error) {
	if event.Payload.Payment == nil || event.Payload.Payment.Entity.ID == "" {
		return WebhookIgnored, nil
	}
	p := event.Payload.Payment.Entity
	found, _, err := s.repo.raiseRefunded(ctx, p.ID, p.AmountRefunded)
	if err != nil {
		return "", err
	}
	if !found {
		return WebhookIgnored, nil
	}
	return WebhookProcessed, nil
}

// SyncResult reports one Razorpay sync.
type SyncResult struct {
	Subscriptions int `json:"subscriptions"`
	Added         int `json:"added"`
	Failed        int `json:"failed"`
	// RefundsUpdated counts ledger payments whose refunded amount went up.
	RefundsUpdated int `json:"refundsUpdated"`
}

// SyncSubscriptionPayments copies the paid invoices of every stored Razorpay
// subscription into the ledger, for charges made before webhooks recorded
// them, then brings every ledger payment's refunded amount up to Razorpay's.
// It only reads from Razorpay and is safe to run again.
func (s *Service) SyncSubscriptionPayments(ctx context.Context) (SyncResult, error) {
	var result SyncResult
	if !s.PaymentsConfigured() {
		return result, ErrPaymentUnavailable
	}
	rows, err := s.repo.db.Query(ctx, `SELECT organization_id, provider_subscription_id, plan FROM go_billing_subscriptions WHERE provider = 'razorpay'`)
	if err != nil {
		return result, fmt.Errorf("list subscriptions to sync: %w", err)
	}
	type sub struct{ org, id, plan string }
	var subs []sub
	for rows.Next() {
		var v sub
		if err := rows.Scan(&v.org, &v.id, &v.plan); err != nil {
			rows.Close()
			return result, fmt.Errorf("scan subscription to sync: %w", err)
		}
		subs = append(subs, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return result, fmt.Errorf("list subscriptions to sync: %w", err)
	}
	for _, v := range subs {
		result.Subscriptions++
		invoices, err := s.razorpay.ListSubscriptionInvoices(ctx, v.id)
		if err != nil {
			result.Failed++
			slog.WarnContext(ctx, "razorpay payment sync failed for subscription", "subscription", v.id, "err", err)
			continue
		}
		for _, inv := range invoices {
			if inv.Status != "paid" || inv.PaymentID == "" || inv.AmountPaid <= 0 || inv.PaidAt == nil {
				continue
			}
			tag, err := s.repo.db.Exec(ctx, `INSERT INTO go_billing_payments(payment_id,organization_id,kind,item,amount,currency,paid_at,source)
				VALUES($1,$2,'subscription',$3,$4,$5,$6,$7) ON CONFLICT (payment_id) DO NOTHING`,
				inv.PaymentID, v.org, v.plan, inv.AmountPaid, inv.Currency, time.Unix(*inv.PaidAt, 0).UTC(), sourceSync)
			if err != nil {
				return result, fmt.Errorf("record invoice %s: %w", inv.ID, err)
			}
			result.Added += int(tag.RowsAffected())
			// Also for an invoice already stored: a charge whose webhook
			// never came earns its referral commission here, once, at the
			// item and time the ledger holds.
			var item string
			var paidAt time.Time
			if err := s.repo.db.QueryRow(ctx, `SELECT item, paid_at FROM go_billing_payments WHERE payment_id=$1`, inv.PaymentID).Scan(&item, &paidAt); err != nil {
				return result, fmt.Errorf("read invoice %s payment: %w", inv.ID, err)
			}
			if err := referrals.RecordCommission(ctx, s.repo.db, inv.PaymentID, item, paidAt); err != nil {
				return result, err
			}
		}
	}
	updated, err := s.syncRefunds(ctx)
	result.RefundsUpdated = updated
	if err != nil {
		return result, err
	}
	return result, nil
}

// syncRefunds sums the processed refunds of every ledger payment since the
// first one and raises the ledger to match, for refunds whose webhook never
// arrived. It returns how many payments changed.
func (s *Service) syncRefunds(ctx context.Context) (int, error) {
	var first *time.Time
	if err := s.repo.db.QueryRow(ctx, `SELECT min(paid_at) FROM go_billing_payments`).Scan(&first); err != nil {
		return 0, fmt.Errorf("find first payment: %w", err)
	}
	if first == nil {
		return 0, nil
	}
	refunds, truncated, err := s.razorpay.ListRefunds(ctx, *first, time.Now())
	if err != nil {
		return 0, fmt.Errorf("sync refunds: %w: %w", ErrPaymentProvider, err)
	}
	if truncated {
		slog.WarnContext(ctx, "razorpay refund sync read only the first 1,000 refunds")
	}
	refunded := map[string]int64{}
	for _, r := range refunds {
		if r.Status == "processed" && r.PaymentID != "" && r.Amount > 0 {
			refunded[r.PaymentID] += r.Amount
		}
	}
	updated := 0
	for paymentID, amount := range refunded {
		_, raised, err := s.repo.raiseRefunded(ctx, paymentID, amount)
		if err != nil {
			return updated, err
		}
		if raised {
			updated++
		}
	}
	return updated, nil
}

// failedPaymentsWindow is how far back the staff console lists failed payments.
const failedPaymentsWindow = 30 * 24 * time.Hour

// FailedPayment is one payment attempt that did not go through.
type FailedPayment struct {
	ID       string    `json:"id"`
	Email    string    `json:"email"`
	Method   string    `json:"method"`
	Amount   int64     `json:"amount"`
	Currency string    `json:"currency"`
	Reason   string    `json:"reason"`
	Code     string    `json:"code"`
	At       time.Time `json:"at"`
	// PaidLater is true when the same order, or the same email, has a
	// captured payment after this attempt: the customer is not lost.
	PaidLater bool `json:"paidLater"`
}

// FailedPayments lists failed payments of the last 30 days, newest first.
type FailedPayments struct {
	Since     time.Time       `json:"since"`
	Payments  []FailedPayment `json:"payments"`
	Truncated bool            `json:"truncated"`
}

// ListFailedPayments reads failed payment attempts from Razorpay so the owner
// can follow up with customers who tried to pay and could not. It only reads.
func (s *Service) ListFailedPayments(ctx context.Context, now time.Time) (FailedPayments, error) {
	if !s.PaymentsConfigured() {
		return FailedPayments{}, ErrPaymentUnavailable
	}
	since := now.Add(-failedPaymentsWindow)
	all, truncated, err := s.razorpay.ListPayments(ctx, since, now)
	if err != nil {
		return FailedPayments{}, fmt.Errorf("list failed payments: %w: %w", ErrPaymentProvider, err)
	}
	out := FailedPayments{Since: since, Payments: []FailedPayment{}, Truncated: truncated}
	for _, p := range all {
		if p.Status != "failed" {
			continue
		}
		out.Payments = append(out.Payments, FailedPayment{
			ID:        p.ID,
			Email:     p.Email,
			Method:    p.Method,
			Amount:    p.Amount,
			Currency:  p.Currency,
			Reason:    p.ErrorDescription,
			Code:      p.ErrorReason,
			At:        time.Unix(p.CreatedAt, 0).UTC(),
			PaidLater: paidLater(p, all),
		})
	}
	return out, nil
}

// paidLater reports whether failed has a captured payment after it on the
// same order or from the same email.
func paidLater(failed razorpay.PaymentAttempt, all []razorpay.PaymentAttempt) bool {
	for _, p := range all {
		if p.Status != "captured" && p.Status != "refunded" || p.CreatedAt < failed.CreatedAt {
			continue
		}
		if (failed.OrderID != "" && p.OrderID == failed.OrderID) || (failed.Email != "" && strings.EqualFold(p.Email, failed.Email)) {
			return true
		}
	}
	return false
}
