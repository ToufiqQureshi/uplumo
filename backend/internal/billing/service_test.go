package billing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/razorpay"
)

const (
	testKeyID         = "rzp_test_key"
	testWebhookSecret = "webhook-secret"
	testPlanID        = "plan_pro"
)

var (
	t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	t1 = t0.Add(time.Minute)
	t2 = t0.Add(2 * time.Minute)
)

func TestReadOnlyServiceRejectsPaymentActions(t *testing.T) {
	svc := NewReadOnlyService(nil)
	if svc.PaymentsConfigured() {
		t.Fatal("read-only billing unexpectedly enables payments")
	}
	if _, err := svc.Checkout(context.Background(), "org"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("Checkout() error = %v, want ErrPaymentUnavailable", err)
	}
	if _, err := svc.Cancel(context.Background(), "org"); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("Cancel() error = %v, want ErrPaymentUnavailable", err)
	}
	if _, err := svc.HandleWebhook(context.Background(), nil, "", ""); !errors.Is(err, ErrPaymentUnavailable) {
		t.Fatalf("HandleWebhook() error = %v, want ErrPaymentUnavailable", err)
	}
}

func TestCheckoutCreatesASubscription(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)

	checkout, err := f.svc.Checkout(ctx, f.org)
	if err != nil {
		t.Fatalf("Checkout() error = %v", err)
	}
	if checkout != (Checkout{Provider: providerRazorpay, SubscriptionID: "sub_1", KeyID: testKeyID}) {
		t.Fatalf("Checkout() = %+v", checkout)
	}
	if got := f.lastNotes.Load(); got == nil || (*got)["organization_id"] != f.org {
		t.Fatalf("subscription notes = %v, want the organization id", got)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "created"})

	// The same plan again hands out the same unpaid subscription, so two
	// tabs pay one subscription and can never be charged twice.
	checkout, err = f.svc.Checkout(ctx, f.org)
	if err != nil || checkout.SubscriptionID != "sub_1" || f.calls.Load() != 1 {
		t.Fatalf("second Checkout() = %+v, %v after %d creations; want sub_1 again", checkout, err, f.calls.Load())
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "created"})
}

func TestCheckoutOfAnotherPlanCancelsTheUnpaidOneFirst(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.sellTiers()
	if _, err := f.svc.CheckoutPlan(ctx, f.org, PlanBasic, plans.INR); err != nil {
		t.Fatal(err)
	}
	checkout, err := f.svc.CheckoutPlan(ctx, f.org, PlanPro, plans.INR)
	if err != nil || checkout.SubscriptionID != "sub_2" {
		t.Fatalf("CheckoutPlan(pro) = %+v, %v; want the new sub_2", checkout, err)
	}
	if len(f.cancels) != 1 || !strings.Contains(f.cancels[0].Path, "sub_1") || f.cancels[0].AtCycleEnd {
		t.Fatalf("cancels = %+v, want the unpaid sub_1 cancelled now", f.cancels)
	}
	if got := f.storedSubscriptionID(ctx, t); got != "sub_2" {
		t.Fatalf("stored subscription = %q, want sub_2", got)
	}
}

func TestCheckoutOfAnotherPlanFailsWhenTheUnpaidOneCannotBeCancelled(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.sellTiers()
	if _, err := f.svc.CheckoutPlan(ctx, f.org, PlanBasic, plans.INR); err != nil {
		t.Fatal(err)
	}
	f.failWith = http.StatusBadGateway
	if _, err := f.svc.CheckoutPlan(ctx, f.org, PlanPro, plans.INR); !errors.Is(err, ErrPaymentProvider) {
		t.Fatalf("CheckoutPlan(pro) error = %v, want ErrPaymentProvider", err)
	}
	if f.calls.Load() != 1 {
		t.Fatalf("%d subscriptions created; none may be created while the unpaid one is still payable", f.calls.Load())
	}
}

func TestCheckoutRefusesALiveSubscription(t *testing.T) {
	ctx := context.Background()
	for _, status := range liveStatuses {
		t.Run(status, func(t *testing.T) {
			f := newFixture(ctx, t)
			f.deliver(ctx, t, f.event("subscription.charged", "sub_paid", status, t1))
			calls := f.calls.Load()

			if _, err := f.svc.Checkout(ctx, f.org); !errors.Is(err, ErrAlreadySubscribed) {
				t.Fatalf("Checkout() error = %v, want ErrAlreadySubscribed", err)
			}
			if f.calls.Load() != calls {
				t.Fatal("Checkout() called Razorpay for an organization that already pays")
			}
		})
	}
}

// After a subscription ends, the organization can subscribe again.
func TestCheckoutAfterTheSubscriptionEnded(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.cancelled", "sub_old", "cancelled", t1))

	checkout, err := f.svc.Checkout(ctx, f.org)
	if err != nil || checkout.SubscriptionID != "sub_1" {
		t.Fatalf("Checkout() = %+v, %v", checkout, err)
	}
	// A late event for the old subscription does not displace the new one.
	f.deliver(ctx, t, f.event("subscription.completed", "sub_old", "completed", t0.Add(30*time.Second)))
	if got := f.storedSubscriptionID(ctx, t); got != "sub_1" {
		t.Fatalf("stored subscription = %q, want sub_1", got)
	}
}

// A subscription that becomes live while checkout talks to Razorpay wins;
// the new one is left unpaid.
func TestCheckoutLosesARaceToAWebhook(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.duringCreate = func() {
		f.deliver(ctx, t, f.event("subscription.activated", "sub_other_tab", "active", t1))
	}

	if _, err := f.svc.Checkout(ctx, f.org); !errors.Is(err, ErrAlreadySubscribed) {
		t.Fatalf("Checkout() error = %v, want ErrAlreadySubscribed", err)
	}
	if got := f.storedSubscriptionID(ctx, t); got != "sub_other_tab" {
		t.Fatalf("stored subscription = %q, want the live sub_other_tab", got)
	}
}

func TestCheckoutReportsRazorpayFailures(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.failWith = http.StatusBadRequest

	_, err := f.svc.Checkout(ctx, f.org)
	apiErr, isAPIErr := errors.AsType[*razorpay.APIError](err)
	if !errors.Is(err, ErrPaymentProvider) || !isAPIErr || apiErr.StatusCode != http.StatusBadRequest {
		t.Fatalf("Checkout() error = %v, want ErrPaymentProvider wrapping the 400", err)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "none"})
}

func TestCancelKeepsThePlanUntilThePaidCycleEnds(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", t1, &periodEnd))

	got, err := f.svc.Cancel(ctx, f.org)
	if err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	want := Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd, CancelAtPeriodEnd: true}
	if got.Plan != want.Plan || got.Status != want.Status || !got.CancelAtPeriodEnd || !got.CurrentPeriodEnd.Equal(periodEnd) {
		t.Fatalf("Cancel() = %+v, want %+v", got, want)
	}
	f.assertStatus(ctx, t, want)
	if want := []cancelCall{{Path: "/subscriptions/sub_1/cancel", AtCycleEnd: true}}; !slices.Equal(f.cancels, want) {
		t.Fatalf("Razorpay cancellations = %+v, want %+v", f.cancels, want)
	}

	// A second click must not ask Razorpay again: it would refuse.
	if _, err := f.svc.Cancel(ctx, f.org); err != nil {
		t.Fatalf("second Cancel() error = %v", err)
	}
	if len(f.cancels) != 1 {
		t.Fatalf("Razorpay got %d cancellations, want 1", len(f.cancels))
	}

	// When the cycle ends Razorpay says so, and the plan is gone.
	f.deliver(ctx, t, f.eventWithEnd("subscription.cancelled", "sub_1", "cancelled", t2, &periodEnd))
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "cancelled", CurrentPeriodEnd: &periodEnd})
}

func TestCancelEndsASubscriptionWithNoPaidCycleNow(t *testing.T) {
	for _, status := range []string{"authenticated", "pending", "halted", "paused"} {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(ctx, t)
			f.deliver(ctx, t, f.event("subscription.activated", "sub_1", status, t1))

			got, err := f.svc.Cancel(ctx, f.org)
			if err != nil {
				t.Fatalf("Cancel() error = %v", err)
			}
			if got.Plan != PlanFree || got.Status != "cancelled" || got.CancelAtPeriodEnd {
				t.Fatalf("Cancel() = %+v, want the free plan, cancelled", got)
			}
			if want := []cancelCall{{Path: "/subscriptions/sub_1/cancel", AtCycleEnd: false}}; !slices.Equal(f.cancels, want) {
				t.Fatalf("Razorpay cancellations = %+v, want %+v", f.cancels, want)
			}
		})
	}
}

func TestCancelWithNothingToCancel(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)

	if _, err := f.svc.Cancel(ctx, f.org); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("Cancel() without a subscription: error = %v, want ErrNoSubscription", err)
	}
	// Created but never paid: Razorpay expires it, there is nothing to stop.
	if _, err := f.svc.Checkout(ctx, f.org); err != nil {
		t.Fatalf("Checkout() error = %v", err)
	}
	if _, err := f.svc.Cancel(ctx, f.org); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("Cancel() of an unpaid subscription: error = %v, want ErrNoSubscription", err)
	}
	f.deliver(ctx, t, f.event("subscription.cancelled", "sub_1", "cancelled", t1))
	if _, err := f.svc.Cancel(ctx, f.org); !errors.Is(err, ErrNoSubscription) {
		t.Fatalf("Cancel() of a cancelled subscription: error = %v, want ErrNoSubscription", err)
	}
	if len(f.cancels) != 0 {
		t.Fatalf("Razorpay got %d cancellations, want none", len(f.cancels))
	}
}

func TestCancelReportsRazorpayFailuresAndChangesNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", t1, &periodEnd))
	f.failWith = http.StatusBadGateway

	if _, err := f.svc.Cancel(ctx, f.org); !errors.Is(err, ErrPaymentProvider) {
		t.Fatalf("Cancel() error = %v, want ErrPaymentProvider", err)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd})
}

func TestCheckoutAfterCancelStartsClean(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_old", "active", t1, &periodEnd))
	if _, err := f.svc.Cancel(ctx, f.org); err != nil {
		t.Fatalf("Cancel() error = %v", err)
	}
	f.deliver(ctx, t, f.eventWithEnd("subscription.cancelled", "sub_old", "cancelled", t2, &periodEnd))

	if _, err := f.svc.Checkout(ctx, f.org); err != nil {
		t.Fatalf("Checkout() error = %v", err)
	}
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", t2.Add(time.Minute), &periodEnd))
	// The new subscription was never cancelled.
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd})
}

func TestHandleWebhookSignature(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	body := f.event("subscription.activated", "sub_1", "active", t1)
	tests := []struct {
		name      string
		signature string
		wantErr   error
	}{
		{name: "valid", signature: sign(body)},
		{name: "missing", signature: "", wantErr: ErrInvalidSignature},
		{name: "invalid", signature: sign(append(body, ' ')), wantErr: ErrInvalidSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := f.svc.HandleWebhook(ctx, body, tt.signature, "evt_"+rand.Text())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("HandleWebhook() error = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestHandleWebhookRejectsAForgedEventBeforeReadingIt(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	if _, err := f.svc.HandleWebhook(ctx, f.event("subscription.activated", "sub_1", "active", t1), sign([]byte("other")), "evt_1"); !errors.Is(err, ErrInvalidSignature) {
		t.Fatalf("HandleWebhook() error = %v, want ErrInvalidSignature", err)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "none"})
}

func TestHandleWebhookAppliesSubscriptionState(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)

	f.deliver(ctx, t, f.eventWithEnd("subscription.activated", "sub_1", "active", t1, &periodEnd))
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd})

	f.deliver(ctx, t, f.eventWithEnd("subscription.halted", "sub_1", "halted", t2, &periodEnd))
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "halted", CurrentPeriodEnd: &periodEnd})
}

func TestHandleWebhookIsIdempotent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	activated := f.event("subscription.activated", "sub_1", "active", t1)
	cancelled := f.event("subscription.cancelled", "sub_1", "cancelled", t2)

	if got := f.deliverAs(ctx, t, "evt_activated-"+f.org, activated); got != WebhookProcessed {
		t.Fatalf("first delivery = %q, want processed", got)
	}
	if got := f.deliverAs(ctx, t, "evt_cancelled-"+f.org, cancelled); got != WebhookProcessed {
		t.Fatalf("cancel = %q, want processed", got)
	}
	// A redelivered event changes nothing, even with a newer timestamp.
	replay := f.event("subscription.activated", "sub_1", "active", t2.Add(time.Hour))
	if got := f.deliverAs(ctx, t, "evt_activated-"+f.org, replay); got != WebhookDuplicate {
		t.Fatalf("replay = %q, want duplicate", got)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "cancelled"})
}

func TestHandleWebhookConcurrentRedeliveriesApplyOnce(t *testing.T) {
	for _, changedHeader := range []bool{false, true} {
		t.Run(fmt.Sprintf("changed_header_%t", changedHeader), func(t *testing.T) {
			testConcurrentChargedRedeliveries(t, changedHeader)
		})
	}
}

func testConcurrentChargedRedeliveries(t *testing.T, changedHeader bool) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	body := f.event("subscription.charged", "sub_1", "active", t1)

	results := make(chan WebhookResult, 8)
	for range cap(results) {
		go func() {
			eventID := "evt_concurrent-" + f.org
			if changedHeader {
				eventID += rand.Text()
			}
			result, err := f.svc.HandleWebhook(ctx, body, sign(body), eventID)
			if err != nil {
				t.Errorf("HandleWebhook() error = %v", err)
			}
			results <- result
		}()
	}
	processed := 0
	for range cap(results) {
		if <-results == WebhookProcessed {
			processed++
		}
	}
	if processed != 1 {
		t.Fatalf("%d deliveries processed, want exactly 1", processed)
	}
	if got, err := NewCreditLedgerService(f.pool).GetBalance(ctx, f.org); err != nil || got != f.svc.MonthlyGrantFor(PlanPro) {
		t.Fatalf("balance = %d, %v; want one monthly grant", got, err)
	}
}

func TestChargedBodyReplayCannotRefillSpentCredits(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	body := f.event("subscription.charged", "sub_1", "active", t1)
	f.deliver(ctx, t, body)
	ledger := NewCreditLedgerService(f.pool)
	amount := f.svc.MonthlyGrantFor(PlanPro)
	reservation, err := ledger.Reserve(ctx, f.org, amount, "spend-"+rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	if err := ledger.Settle(ctx, reservation.ID, amount); err != nil {
		t.Fatal(err)
	}
	if got := f.deliverAs(ctx, t, "evt_new_header-"+f.org, body); got != WebhookDuplicate {
		t.Fatalf("replayed signed body = %s, want duplicate", got)
	}
	if got, err := ledger.GetBalance(ctx, f.org); err != nil || got != 0 {
		t.Fatalf("balance = %d, %v; replay must not refill spent credits", got, err)
	}
}

// Unused plan credits do not roll over: every paid month starts at exactly
// the plan's monthly credits, and a replay of that month's charge cannot
// reset the balance again after spending.
func TestEachPaidMonthResetsPlanCredits(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	ledger := NewCreditLedgerService(f.pool)
	amount := f.svc.MonthlyGrantFor(PlanPro)
	balance := func(want int64, why string) {
		t.Helper()
		if got, err := ledger.GetBalance(ctx, f.org); err != nil || got != want {
			t.Fatalf("balance = %d, %v; want %d: %s", got, err, want, why)
		}
	}
	spend := func(credits int64) {
		t.Helper()
		reservation, err := ledger.Reserve(ctx, f.org, credits, "spend-"+rand.Text())
		if err != nil {
			t.Fatal(err)
		}
		if err := ledger.Settle(ctx, reservation.ID, credits); err != nil {
			t.Fatal(err)
		}
	}

	f.deliver(ctx, t, f.event("subscription.charged", "sub_1", "active", t1))
	spend(3416)
	body := f.event("subscription.charged", "sub_1", "active", t1.Add(time.Second))
	f.deliver(ctx, t, body)
	balance(amount, "the 6,584 left of last month must not roll over")
	f.deliver(ctx, t, f.event("subscription.charged", "sub_1", "active", t1.Add(2*time.Second)))
	balance(amount, "an unspent month must not stack on the next")

	spend(amount)
	if got := f.deliverAs(ctx, t, "evt_replayed_charge-"+f.org, body); got != WebhookDuplicate {
		t.Fatalf("replayed charge = %s, want duplicate", got)
	}
	balance(0, "a replayed charge must not reset spent credits")
}

// Credits held when the month resets belong to the old month: releasing
// them afterwards must not add them on top of the new month's credits.
func TestHeldCreditsReleasedAfterResetDoNotRollOver(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	ledger := NewCreditLedgerService(f.pool)
	amount := f.svc.MonthlyGrantFor(PlanPro)
	f.deliver(ctx, t, f.event("subscription.charged", "sub_1", "active", t1))
	held, err := ledger.Reserve(ctx, f.org, 2000, "held-"+rand.Text())
	if err != nil {
		t.Fatal(err)
	}
	f.deliver(ctx, t, f.event("subscription.charged", "sub_1", "active", t1.Add(time.Second)))
	if err := ledger.Refund(ctx, held.ID, "job failed"); err != nil {
		t.Fatal(err)
	}
	if got, err := ledger.GetBalance(ctx, f.org); err != nil || got != amount {
		t.Fatalf("balance = %d, %v; want only the new month's %d credits", got, err, amount)
	}
	spend, err := ledger.Reserve(ctx, f.org, amount, "spend-"+rand.Text())
	if err != nil {
		t.Fatalf("the full balance must be spendable: %v", err)
	}
	if err := ledger.Settle(ctx, spend.ID, amount); err != nil {
		t.Fatal(err)
	}
}

func TestHandleWebhookIgnoresStaleEvents(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.cancelled", "sub_1", "cancelled", t2))
	if got := f.deliverAs(ctx, t, "evt_late-"+f.org, f.event("subscription.charged", "sub_1", "active", t1)); got != WebhookProcessed {
		t.Fatalf("late delivery = %q, want processed (and ignored)", got)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "cancelled"})
}

// Another subscription of the organization may not displace a live one.
func TestHandleWebhookKeepsTheLiveSubscription(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.activated", "sub_live", "active", t1))
	f.deliver(ctx, t, f.event("subscription.cancelled", "sub_other", "cancelled", t2))
	if got := f.storedSubscriptionID(ctx, t); got != "sub_live" {
		t.Fatalf("stored subscription = %q, want sub_live", got)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active"})
}

func TestHandleWebhookIgnoresEventsItDoesNotHandle(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	tests := []struct {
		name string
		body []byte
	}{
		{name: "unknown event", body: f.event("subscription.paused", "sub_1", "paused", t1)},
		{name: "payment event", body: []byte(`{"event":"payment.captured","payload":{"payment":{"entity":{"id":"pay_1"}}},"created_at":1}`)},
		{name: "subscription without notes", body: fmt.Appendf(nil,
			`{"event":"subscription.activated","payload":{"subscription":{"entity":{"id":"sub_1","status":"active","notes":[]}}},"created_at":%d}`, t1.Unix())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := f.deliverAs(ctx, t, "evt_"+rand.Text(), tt.body); got != WebhookIgnored {
				t.Fatalf("HandleWebhook() = %q, want ignored", got)
			}
			f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "none"})
		})
	}
}

// An organization deleted after subscribing gets no row and the delivery
// succeeds, so Razorpay does not retry it forever.
func TestHandleWebhookForADeletedOrganization(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	gone := "org-deleted-" + rand.Text()
	body := eventFor(gone, "subscription.activated", "sub_1", "active", t1, nil)
	if got := f.deliverAs(ctx, t, "evt_"+rand.Text(), body); got != WebhookProcessed {
		t.Fatalf("HandleWebhook() = %q, want processed", got)
	}
	var n int
	if err := f.pool.QueryRow(ctx, `SELECT count(*) FROM go_billing_subscriptions WHERE organization_id = $1`, gone).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows for the deleted organization = %d, %v", n, err)
	}
}

func TestHandleWebhookRejectsMalformedEvents(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	tests := []struct {
		name    string
		body    []byte
		eventID string
	}{
		{name: "not JSON", body: []byte("event=subscription.activated"), eventID: "evt_1-" + f.org},
		{name: "no event id", body: f.event("subscription.activated", "sub_1", "active", t1)},
		{name: "no subscription", body: []byte(`{"event":"subscription.activated","payload":{},"created_at":1}`), eventID: "evt_1-" + f.org},
		{name: "unknown status", body: f.event("subscription.activated", "sub_1", "trialing", t1), eventID: "evt_1-" + f.org},
		{name: "no subscription id", body: f.event("subscription.activated", "", "active", t1), eventID: "evt_1-" + f.org},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := f.svc.HandleWebhook(ctx, tt.body, sign(tt.body), tt.eventID); !errors.Is(err, ErrInvalidEvent) {
				t.Fatalf("HandleWebhook() error = %v, want ErrInvalidEvent", err)
			}
		})
	}
	// A rejected event is not recorded, so a corrected redelivery applies.
	if got := f.deliverAs(ctx, t, "evt_1-"+f.org, f.event("subscription.activated", "sub_1", "active", t1)); got != WebhookProcessed {
		t.Fatalf("delivery after rejections = %q, want processed", got)
	}
}

func TestServiceReportsDatabaseErrors(t *testing.T) {
	f := newFixture(context.Background(), t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	body := f.event("subscription.activated", "sub_1", "active", t1)

	if _, err := f.svc.Status(ctx, f.org); err == nil {
		t.Error("Status() succeeded on a canceled context")
	}
	if _, err := f.svc.Checkout(ctx, f.org); err == nil || errors.Is(err, ErrPaymentProvider) {
		t.Errorf("Checkout() error = %v, want a database error", err)
	}
	if _, err := f.svc.HandleWebhook(ctx, body, sign(body), "evt_1"); err == nil || errors.Is(err, ErrInvalidEvent) {
		t.Errorf("HandleWebhook() error = %v, want a database error", err)
	}
}

type fixture struct {
	svc  *Service
	pool *pgxpool.Pool
	org  string
	// calls counts subscription creations at the fake Razorpay.
	calls      atomic.Int32
	lastNotes  atomic.Pointer[map[string]string]
	lastPlanID atomic.Value
	// failWith makes the fake Razorpay answer with this status.
	failWith int
	// duringCreate runs while the fake Razorpay handles a creation.
	duringCreate func()
	// clock is the service's now; it starts at t2.
	clock        time.Time
	planOverride func(*razorpay.Plan)
	// invoices answers the fake Razorpay's invoice listing, by subscription id.
	invoices map[string][]razorpay.Invoice
	// refunds answers the fake Razorpay's refund listing.
	refunds []razorpay.Refund
	// cancels are the cancellations the fake Razorpay received, in order.
	cancels []cancelCall
	// payments are the capture and refund requests the fake Razorpay
	// received, as "capture pay_x 149900 INR" or "refund pay_x".
	payments []string
	// orders counts top-up orders created at the fake Razorpay.
	orders atomic.Int32
	// captureAnswer, when set, is the fake Razorpay's capture answer.
	captureAnswer func(w http.ResponseWriter)
}

// cancelCall is one cancellation request as Razorpay saw it.
type cancelCall struct {
	Path       string
	AtCycleEnd bool
}

// newFixture migrates the test database, creates an organization (deleting
// it at the end cascades to its subscription) and a fake Razorpay that
// numbers the subscriptions it creates sub_1, sub_2, ...
func newFixture(ctx context.Context, t *testing.T) *fixture {
	t.Helper()
	pool, err := pgdb.Open(ctx, testDatabaseURL(t))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	schema, err := os.ReadFile("../database/testdata/legacy_schema.sql")
	if err != nil {
		t.Fatalf("read legacy schema: %v", err)
	}
	if _, err := pool.Exec(ctx, string(schema)); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	f := &fixture{pool: pool, org: "org-" + rand.Text()}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if f.failWith != 0 {
			w.WriteHeader(f.failWith)
			_, _ = io.WriteString(w, `{"error":{"code":"BAD_REQUEST_ERROR","description":"plan not found"}}`)
			return
		}
		if id, ok := strings.CutPrefix(r.URL.Path, "/plans/"); ok {
			got := razorpay.Plan{ID: id, Period: "monthly", Interval: 1}
			got.Item.Currency = plans.INR
			for plan, configured := range f.svc.planIDs {
				if configured == id {
					definition, _ := plans.Get(plan)
					got.Item.Amount = int64(definition.Price(plans.INR)) * 100
				}
			}
			if f.planOverride != nil {
				f.planOverride(&got)
			}
			if err := json.NewEncoder(w).Encode(got); err != nil {
				t.Error(err)
			}
			return
		}
		if r.URL.Path == "/refunds" {
			items := f.refunds
			if r.URL.Query().Get("skip") != "0" {
				items = nil
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"items": items}); err != nil {
				t.Errorf("encode refunds: %v", err)
			}
			return
		}
		if r.URL.Path == "/invoices" {
			items := f.invoices[r.URL.Query().Get("subscription_id")]
			if r.URL.Query().Get("skip") != "0" {
				items = nil
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"items": items}); err != nil {
				t.Errorf("encode invoices: %v", err)
			}
			return
		}
		if r.URL.Path == "/orders" {
			var req razorpay.Order
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode order: %v", err)
			}
			req.ID = fmt.Sprintf("order_%d_%s", f.orders.Add(1), f.org)
			if err := json.NewEncoder(w).Encode(req); err != nil {
				t.Errorf("encode order: %v", err)
			}
			return
		}
		if id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/payments/"), "/capture"); ok && strings.HasPrefix(r.URL.Path, "/payments/") {
			var req struct {
				Amount   int64  `json:"amount"`
				Currency string `json:"currency"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || (req.Currency != plans.INR && req.Currency != plans.USD) {
				t.Errorf("capture request %+v, %v", req, err)
			}
			f.payments = append(f.payments, fmt.Sprintf("capture %s %d %s", id, req.Amount, req.Currency))
			if f.captureAnswer != nil {
				f.captureAnswer(w)
				return
			}
			if err := json.NewEncoder(w).Encode(razorpay.Payment{ID: id, Amount: req.Amount, Currency: req.Currency, Status: "captured", Captured: true}); err != nil {
				t.Errorf("encode capture: %v", err)
			}
			return
		}
		if id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/payments/"), "/refund"); ok && strings.HasPrefix(r.URL.Path, "/payments/") {
			f.payments = append(f.payments, "refund "+id)
			if err := json.NewEncoder(w).Encode(map[string]string{"id": "rfnd_" + id, "payment_id": id}); err != nil {
				t.Errorf("encode refund: %v", err)
			}
			return
		}
		if id, ok := strings.CutSuffix(strings.TrimPrefix(r.URL.Path, "/subscriptions/"), "/cancel"); ok {
			var req struct {
				AtCycleEnd bool `json:"cancel_at_cycle_end"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode cancel request: %v", err)
			}
			f.cancels = append(f.cancels, cancelCall{Path: r.URL.Path, AtCycleEnd: req.AtCycleEnd})
			// Razorpay keeps a subscription active until its cycle ends.
			status := "cancelled"
			if req.AtCycleEnd {
				status = "active"
			}
			if err := json.NewEncoder(w).Encode(map[string]any{"id": id, "status": status, "current_end": nil, "created_at": t0.Unix()}); err != nil {
				t.Errorf("encode cancel answer: %v", err)
			}
			return
		}
		var req struct {
			PlanID string            `json:"plan_id"`
			Notes  map[string]string `json:"notes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
		}
		f.lastNotes.Store(&req.Notes)
		f.lastPlanID.Store(req.PlanID)
		n := f.calls.Add(1)
		if f.duringCreate != nil {
			f.duringCreate()
		}
		_, _ = fmt.Fprintf(w, `{"id":"sub_%d","status":"created","current_end":null,"created_at":%d}`, n, t0.Unix())
	}))
	t.Cleanup(srv.Close)
	f.svc = NewService(pool, razorpay.NewClient(srv.URL, testKeyID, "key-secret"), testPlanID, testWebhookSecret)
	f.clock = t2
	f.svc.now = func() time.Time { return f.clock }

	if _, err := pool.Exec(ctx, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, 'Acme', $1, now())`, f.org); err != nil {
		t.Fatalf("create organization: %v", err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.WithoutCancel(ctx), `DELETE FROM organization WHERE id = $1`, f.org); err != nil {
			t.Errorf("delete organization: %v", err)
		}
	})
	return f
}

func TestCheckoutNeverCreatesAMismatchedPlan(t *testing.T) {
	for name, change := range map[string]func(*razorpay.Plan){
		"wrong amount":   func(p *razorpay.Plan) { p.Item.Amount-- },
		"wrong currency": func(p *razorpay.Plan) { p.Item.Currency = "USD" },
		"wrong period":   func(p *razorpay.Plan) { p.Period = "weekly" },
		"wrong interval": func(p *razorpay.Plan) { p.Interval = 2 },
		"wrong identity": func(p *razorpay.Plan) { p.ID = "another_plan" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t.Context(), t)
			f.planOverride = change
			if _, err := f.svc.Checkout(t.Context(), f.org); err == nil {
				t.Fatal("checkout offered a plan that differs from the advertised terms")
			}
			if f.calls.Load() != 0 {
				t.Fatal("mismatched plan created a payable subscription")
			}
		})
	}
}

func TestDifferentSignedEventsForOnePaymentGrantCreditsOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	ledger := NewCreditLedgerService(f.pool)
	var event map[string]any
	if err := json.Unmarshal(f.event("subscription.charged", "sub_1", "active", t1), &event); err != nil {
		t.Fatal(err)
	}
	event["payload"].(map[string]any)["payment"] = map[string]any{"entity": map[string]any{"id": "pay_" + f.org}}
	encode := func() []byte {
		t.Helper()
		body, err := json.Marshal(event)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	f.deliver(t.Context(), t, encode())
	hold, err := ledger.Reserve(t.Context(), f.org, 500, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := ledger.Settle(t.Context(), hold.ID, 500); err != nil {
		t.Fatal(err)
	}
	event["created_at"] = t2.Unix()
	if got := f.deliverAs(t.Context(), t, "evt_other_"+f.org, encode()); got != WebhookDuplicate {
		t.Fatalf("same payment with another signed body = %s, want duplicate", got)
	}
	if got, err := ledger.GetBalance(t.Context(), f.org); err != nil || got != 9500 {
		t.Fatalf("one payment refilled spent credits: balance=%d, err=%v", got, err)
	}
}

func TestCheckoutPlanUsesSelectedRazorpayPlan(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.sellTiers()

	for i, plan := range []string{PlanBasic, PlanPro, plans.Business} {
		if i > 0 {
			// Razorpay's created state has not charged the customer, so retrying replaces it.
			if _, err := f.pool.Exec(ctx, `DELETE FROM go_billing_subscriptions WHERE organization_id = $1`, f.org); err != nil {
				t.Fatalf("clear prior created subscription: %v", err)
			}
		}
		if _, err := f.svc.CheckoutPlan(ctx, f.org, plan, plans.INR); err != nil {
			t.Fatalf("CheckoutPlan(%s) error = %v", plan, err)
		}
		if got := f.lastPlanID.Load(); got != tierPlanIDs[plan] {
			t.Fatalf("Razorpay plan_id = %v, want %s", got, tierPlanIDs[plan])
		}
	}
}

func (f *fixture) event(name, subID, status string, at time.Time) []byte {
	return eventFor(f.org, name, subID, status, at, nil)
}

func (f *fixture) eventWithEnd(name, subID, status string, at time.Time, periodEnd *time.Time) []byte {
	return eventFor(f.org, name, subID, status, at, periodEnd)
}

// eventFor builds a webhook body shaped like Razorpay's.
func eventFor(org, name, subID, status string, at time.Time, periodEnd *time.Time) []byte {
	var end any
	if periodEnd != nil {
		end = periodEnd.Unix()
	}
	body, err := json.Marshal(map[string]any{
		"entity":     "event",
		"account_id": "acc_test",
		"event":      name,
		"contains":   []string{"subscription"},
		"payload": map[string]any{"subscription": map[string]any{"entity": map[string]any{
			"id": subID, "entity": "subscription", "plan_id": testPlanID, "status": status,
			"current_end": end, "created_at": t0.Unix(), "notes": map[string]string{"organization_id": org},
		}}},
		"created_at": at.Unix(),
	})
	if err != nil {
		panic(err) // a map of plain values always encodes
	}
	return body
}

// deliver applies body as a fresh, correctly signed event and fails the
// test unless it was processed.
func (f *fixture) deliver(ctx context.Context, t *testing.T, body []byte) {
	t.Helper()
	if got := f.deliverAs(ctx, t, "evt_"+rand.Text(), body); got != WebhookProcessed {
		t.Fatalf("HandleWebhook() = %q, want processed", got)
	}
}

func (f *fixture) deliverAs(ctx context.Context, t *testing.T, eventID string, body []byte) WebhookResult {
	t.Helper()
	result, err := f.svc.HandleWebhook(ctx, body, sign(body), eventID)
	if err != nil {
		t.Fatalf("HandleWebhook() error = %v", err)
	}
	return result
}

func (f *fixture) assertStatus(ctx context.Context, t *testing.T, want Status) {
	t.Helper()
	got, err := f.svc.Status(ctx, f.org)
	if err != nil {
		t.Fatalf("Status() error = %v", err)
	}
	if got.Plan != want.Plan || got.Status != want.Status || got.CancelAtPeriodEnd != want.CancelAtPeriodEnd ||
		(got.CurrentPeriodEnd == nil) != (want.CurrentPeriodEnd == nil) ||
		(want.CurrentPeriodEnd != nil && !got.CurrentPeriodEnd.Equal(*want.CurrentPeriodEnd)) {
		t.Fatalf("Status() = %+v (period end %v), want %+v (period end %v)", got, got.CurrentPeriodEnd, want, want.CurrentPeriodEnd)
	}
}

func (f *fixture) storedSubscriptionID(ctx context.Context, t *testing.T) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(ctx, `SELECT provider_subscription_id FROM go_billing_subscriptions WHERE organization_id = $1`, f.org).Scan(&id); err != nil {
		t.Fatalf("load stored subscription: %v", err)
	}
	return id
}

func sign(body []byte) string {
	mac := hmac.New(sha256.New, []byte(testWebhookSecret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// testDatabaseURL returns TEST_DATABASE_URL. CI always sets it, so a
// missing value there fails instead of silently skipping.
func testDatabaseURL(t *testing.T) string {
	t.Helper()
	if v := os.Getenv("TEST_DATABASE_URL"); v != "" {
		return v
	}
	if os.Getenv("CI") != "" {
		t.Fatal("TEST_DATABASE_URL must be set in CI")
	}
	t.Skip("TEST_DATABASE_URL not set; skipping Postgres integration test")
	return ""
}

// Reproduction: a second checkout (another tab, a double click) made a second
// payable subscription while the first was still unpaid.
func TestRegressionRepeatedCheckoutReusesTheUnpaidSubscription(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	first, err := f.svc.Checkout(ctx, f.org)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.svc.Checkout(ctx, f.org)
	if err != nil {
		t.Fatal(err)
	}
	if second.SubscriptionID != first.SubscriptionID || f.calls.Load() != 1 {
		t.Fatalf("checkouts returned %s and %s after %d creations; want one payable subscription", first.SubscriptionID, second.SubscriptionID, f.calls.Load())
	}
}

func TestRegressionConcurrentCheckoutsCreateOneSubscription(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	var wg sync.WaitGroup
	ids := make([]string, 5)
	for i := range ids {
		wg.Go(func() {
			checkout, err := f.svc.Checkout(ctx, f.org)
			if err != nil {
				t.Error(err)
				return
			}
			ids[i] = checkout.SubscriptionID
		})
	}
	wg.Wait()
	if f.calls.Load() != 1 {
		t.Fatalf("%d subscriptions created by 5 concurrent checkouts (%v), want 1", f.calls.Load(), ids)
	}
}

// Reproduction: a second subscription that got paid anyway (before this fix,
// or by any other path) was granted credits and left charging every month.
func TestRegressionAChargedDuplicateSubscriptionIsCancelledNotCredited(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.charged", "sub_kept", "active", t1))
	before := balanceOf(ctx, t, NewCreditLedgerService(f.pool), f.org)

	f.deliver(ctx, t, f.event("subscription.charged", "sub_duplicate", "active", t1.Add(time.Minute)))

	if after := balanceOf(ctx, t, NewCreditLedgerService(f.pool), f.org); after != before {
		t.Fatalf("balance %d -> %d: a duplicate subscription's charge must not grant credits", before, after)
	}
	if len(f.cancels) != 1 || !strings.Contains(f.cancels[0].Path, "sub_duplicate") || f.cancels[0].AtCycleEnd {
		t.Fatalf("cancels = %+v, want sub_duplicate cancelled now so it never charges again", f.cancels)
	}
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active"})
}

func TestASecondLiveSubscriptionIsRetriedUntilItIsCancelled(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.charged", "sub_kept", "active", t1))
	body := f.event("subscription.activated", "sub_duplicate", "active", t1.Add(time.Minute))
	eventID := "evt_" + rand.Text()

	f.failWith = http.StatusBadGateway
	if _, err := f.svc.HandleWebhook(ctx, body, sign(body), eventID); !errors.Is(err, ErrPaymentProvider) {
		t.Fatalf("HandleWebhook() error = %v, want ErrPaymentProvider so Razorpay redelivers", err)
	}
	f.failWith = 0
	if got := f.deliverAs(ctx, t, eventID, body); got != WebhookProcessed {
		t.Fatalf("redelivery = %q, want processed once the cancel went through", got)
	}
	if got := f.deliverAs(ctx, t, eventID, body); got != WebhookDuplicate {
		t.Fatalf("third delivery = %q, want duplicate", got)
	}
	if got := f.storedSubscriptionID(ctx, t); got != "sub_kept" {
		t.Fatalf("stored subscription = %q, want sub_kept", got)
	}
}

// A customer charged by a second live subscription gets that payment back
// without anyone at Uplumo noticing it first, and keeps one plan's credits.
func TestASecondLiveSubscriptionsPaymentIsRefunded(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.charged", "sub_kept", "active", t1))
	var event map[string]any
	if err := json.Unmarshal(f.event("subscription.charged", "sub_duplicate", "active", t1.Add(time.Minute)), &event); err != nil {
		t.Fatal(err)
	}
	event["payload"].(map[string]any)["payment"] = map[string]any{"entity": map[string]any{"id": "pay_duplicate"}}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	f.deliver(ctx, t, body)
	if want := []string{"refund pay_duplicate"}; !slices.Equal(f.payments, want) {
		t.Fatalf("payment calls = %v, want %v", f.payments, want)
	}
	if len(f.cancels) != 1 || f.cancels[0].Path != "/subscriptions/sub_duplicate/cancel" {
		t.Fatalf("cancels = %+v, want sub_duplicate cancelled now", f.cancels)
	}
	if got, err := NewCreditLedgerService(f.pool).GetBalance(ctx, f.org); err != nil || got != 10000 {
		t.Fatalf("balance = %d, %v; want one Pro grant", got, err)
	}
}

func TestDuplicateSubscriptionRefundResumesWithoutCancellingAgain(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.charged", "sub_kept", "active", t1))
	var refunds, cancellations atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/refund"):
			if refunds.Add(1) == 1 {
				http.Error(w, "simulated refund failure", http.StatusBadGateway)
				return
			}
			_, _ = fmt.Fprint(w, `{"id":"refund_recovered"}`)
		case strings.HasSuffix(r.URL.Path, "/cancel"):
			cancellations.Add(1)
			_, _ = fmt.Fprint(w, `{"id":"sub_duplicate","status":"cancelled"}`)
		default:
			_, _ = fmt.Fprint(w, `{"id":"pay_duplicate","status":"captured"}`)
		}
	}))
	defer server.Close()
	f.svc.razorpay = razorpay.NewClient(server.URL, "local-test", "local-test")
	var event map[string]any
	if err := json.Unmarshal(f.event("subscription.charged", "sub_duplicate", "active", t1.Add(time.Minute)), &event); err != nil {
		t.Fatal(err)
	}
	event["payload"].(map[string]any)["payment"] = map[string]any{"entity": map[string]any{"id": "pay_duplicate"}}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	eventID := "evt_" + rand.Text()
	first, firstErr := f.svc.HandleWebhook(ctx, body, sign(body), eventID)
	if first != "" || !errors.Is(firstErr, ErrPaymentProvider) {
		t.Fatalf("first delivery = %q %v, want provider error", first, firstErr)
	}
	f.deliver(ctx, t, f.event("subscription.completed", "sub_kept", "completed", t1.Add(2*time.Minute)))
	if got := f.deliverAs(ctx, t, eventID, body); got != WebhookProcessed {
		t.Fatalf("recovery = %q, want processed", got)
	}
	if got := f.deliverAs(ctx, t, eventID, body); got != WebhookDuplicate {
		t.Fatalf("third delivery = %q, want duplicate", got)
	}
	if cancellations.Load() != 1 || refunds.Load() != 2 {
		t.Fatalf("cancellations = %d, refunds = %d", cancellations.Load(), refunds.Load())
	}
	if got := f.storedSubscriptionID(ctx, t); got != "sub_kept" {
		t.Fatalf("rejected subscription replaced %q", got)
	}
}
