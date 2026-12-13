package billing

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"
)

// A plan whose provider never reported its end must still end: a missed
// cancellation or expiry webhook would otherwise give the paid plan away.
func TestPaidPlanEndsAtItsPeriodEndWithoutAWebhook(t *testing.T) {
	periodEnd := t0.Add(30 * 24 * time.Hour)
	tests := []struct {
		name      string
		cancelled bool
		at        time.Time
		want      Status
	}{
		{"renewing, before period end", false, periodEnd.Add(-time.Minute),
			Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd}},
		{"renewing, inside renewal grace", false, periodEnd.Add(renewalGrace - time.Minute),
			Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd}},
		{"renewing, grace over", false, periodEnd.Add(renewalGrace),
			Status{Plan: PlanFree, Status: "expired", CurrentPeriodEnd: &periodEnd}},
		{"cancelled, before period end", true, periodEnd.Add(-time.Minute),
			Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &periodEnd, CancelAtPeriodEnd: true}},
		{"cancelled, at period end", true, periodEnd,
			Status{Plan: PlanFree, Status: "expired", CurrentPeriodEnd: &periodEnd}},
		{"cancelled, weeks later", true, periodEnd.Add(25 * 24 * time.Hour),
			Status{Plan: PlanFree, Status: "expired", CurrentPeriodEnd: &periodEnd}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(ctx, t)
			f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", t1, &periodEnd))
			if tt.cancelled {
				if _, err := f.svc.Cancel(ctx, f.org); err != nil {
					t.Fatalf("Cancel() error = %v", err)
				}
			}
			f.clock = tt.at
			f.assertStatus(ctx, t, tt.want)
		})
	}
}

func TestRenewalAfterThePeriodEndRestoresThePlan(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", t1, &periodEnd))
	f.clock = periodEnd.Add(renewalGrace + time.Hour)
	f.assertStatus(ctx, t, Status{Plan: PlanFree, Status: "expired", CurrentPeriodEnd: &periodEnd})

	next := periodEnd.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_1", "active", f.clock, &next))
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: &next})
}

func TestPlanWithoutAPeriodEndIsNotLapsed(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	f.deliver(ctx, t, f.event("subscription.activated", "sub_1", "authenticated", t1))
	f.clock = t0.Add(365 * 24 * time.Hour)
	f.assertStatus(ctx, t, Status{Plan: PlanPro, Status: "authenticated"})
}

// A workspace whose plan lapsed can subscribe again. A renewing subscription
// is cancelled at Razorpay first, so the old and the new one never both
// charge; one cancelled at period end is not asked again.
func TestCheckoutReplacesALapsedSubscription(t *testing.T) {
	periodEnd := t0.Add(30 * 24 * time.Hour)
	tests := []struct {
		name        string
		cancelled   bool
		wantCancels []cancelCall
	}{
		{"renewing", false, []cancelCall{{Path: "/subscriptions/sub_old/cancel", AtCycleEnd: false}}},
		{"cancelled at period end", true, []cancelCall{{Path: "/subscriptions/sub_old/cancel", AtCycleEnd: true}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			f := newFixture(ctx, t)
			f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_old", "active", t1, &periodEnd))
			if tt.cancelled {
				if _, err := f.svc.Cancel(ctx, f.org); err != nil {
					t.Fatalf("Cancel() error = %v", err)
				}
			}

			// Still paid: a second checkout is refused and Razorpay is not asked.
			if _, err := f.svc.Checkout(ctx, f.org); !errors.Is(err, ErrAlreadySubscribed) {
				t.Fatalf("Checkout() before lapse error = %v, want ErrAlreadySubscribed", err)
			}

			f.clock = periodEnd.Add(renewalGrace)
			checkout, err := f.svc.Checkout(ctx, f.org)
			if err != nil || checkout.SubscriptionID != "sub_1" {
				t.Fatalf("Checkout() after lapse = %+v, %v", checkout, err)
			}
			if !slices.Equal(f.cancels, tt.wantCancels) {
				t.Fatalf("Razorpay cancellations = %+v, want %+v", f.cancels, tt.wantCancels)
			}
			if got := f.storedSubscriptionID(ctx, t); got != "sub_1" {
				t.Fatalf("stored subscription = %q, want sub_1", got)
			}
		})
	}
}

// When Razorpay cannot cancel the lapsed subscription, no new one is made.
func TestCheckoutKeepsALapsedSubscriptionRazorpayWillNotCancel(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	periodEnd := t0.Add(30 * 24 * time.Hour)
	f.deliver(ctx, t, f.eventWithEnd("subscription.charged", "sub_old", "active", t1, &periodEnd))
	f.clock = periodEnd.Add(renewalGrace)
	f.failWith = http.StatusBadRequest
	calls := f.calls.Load()

	if _, err := f.svc.Checkout(ctx, f.org); !errors.Is(err, ErrPaymentProvider) {
		t.Fatalf("Checkout() error = %v, want ErrPaymentProvider", err)
	}
	if f.calls.Load() != calls {
		t.Fatal("Checkout() created a subscription while the lapsed one may still charge")
	}
	if got := f.storedSubscriptionID(ctx, t); got != "sub_old" {
		t.Fatalf("stored subscription = %q, want sub_old", got)
	}
}
