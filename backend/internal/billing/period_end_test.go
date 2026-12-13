package billing

import (
	"context"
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
