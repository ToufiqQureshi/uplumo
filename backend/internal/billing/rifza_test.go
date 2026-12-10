package billing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/paddle"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

func (f *fixture) rifza(t *testing.T) RifzaAccess {
	t.Helper()
	got, err := f.svc.RifzaStatus(t.Context(), f.org)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// buyRifza pays for the GrowMy add-on in rupees through the signed webhook.
func (f *fixture) buyRifza(ctx context.Context, t *testing.T) TopUpCheckout {
	t.Helper()
	order, err := f.svc.CheckoutTopUp(ctx, f.org, plans.RifzaPackID, plans.INR)
	if err != nil {
		t.Fatal(err)
	}
	if order.Amount != 549900 || order.Credits != 0 || order.Sites != 0 {
		t.Fatalf("rifza order = %+v, want ₹5,499.00 granting no workspace credits or sites", order)
	}
	f.capture(ctx, t, order)
	return order
}

func near(t *testing.T, got *time.Time, want time.Time) {
	t.Helper()
	if got == nil || got.Sub(want).Abs() > time.Minute {
		t.Fatalf("active until %v, want about %v", got, want)
	}
}

func TestRifzaAddOnStartsAfterPaymentWithItsOwnCredits(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanBasic)
	if got := f.rifza(t); got.Active || got.ActiveUntil != nil {
		t.Fatalf("before purchase = %+v, want inactive", got)
	}
	if ok, err := f.svc.RifzaGate().HasPaidPlan(ctx, f.org); ok || err != nil {
		t.Fatalf("gate before purchase = %v, %v", ok, err)
	}
	before := f.balance(t)
	order := f.buyRifza(ctx, t)

	got := f.rifza(t)
	if !got.Active || got.CreditsLeft != plans.RifzaAddOnCredits {
		t.Fatalf("after purchase = %+v, want active with %d GrowMy credits", got, plans.RifzaAddOnCredits)
	}
	near(t, got.ActiveUntil, time.Now().AddDate(0, 0, plans.RifzaAddOnDays))
	if after := f.balance(t); after != before {
		t.Fatalf("workspace credits %d -> %d; GrowMy's credits must stay apart", before, after)
	}
	if ok, err := f.svc.RifzaGate().HasPaidPlan(ctx, f.org); !ok || err != nil {
		t.Fatalf("gate after purchase = %v, %v", ok, err)
	}
	// The same payment delivered again grants nothing more.
	paid := paymentEvent("payment.captured", "pay_again_"+rand.Text(), order.OrderID, order.Amount, "INR", "captured", true)
	if got, err := f.svc.HandleWebhook(ctx, paid, sign(paid), "evt-"+rand.Text()); err != nil || got != WebhookDuplicate {
		t.Fatalf("second capture on the same order = %q, %v; want duplicate", got, err)
	}
	if again := f.rifza(t); again.CreditsLeft != plans.RifzaAddOnCredits {
		t.Fatalf("redelivered payment changed GrowMy to %+v", again)
	}
}

func TestRenewingRifzaEarlyKeepsTheDaysLeft(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanPro)
	f.buyRifza(ctx, t)
	if _, err := f.pool.Exec(ctx, `UPDATE go_rifza_access SET credits_left = 400 WHERE organization_id = $1`, f.org); err != nil {
		t.Fatal(err)
	}
	f.buyRifza(ctx, t)
	got := f.rifza(t)
	near(t, got.ActiveUntil, time.Now().AddDate(0, 0, 2*plans.RifzaAddOnDays))
	if got.CreditsLeft != 400+plans.RifzaAddOnCredits {
		t.Fatalf("credits after early renewal = %d, want the 400 left plus %d", got.CreditsLeft, plans.RifzaAddOnCredits)
	}
}

func TestRenewingAnEndedRifzaStartsAFreshPeriod(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanBasic)
	f.buyRifza(ctx, t)
	if _, err := f.pool.Exec(ctx, `UPDATE go_rifza_access SET active_until = now() - interval '3 days', credits_left = 900 WHERE organization_id = $1`, f.org); err != nil {
		t.Fatal(err)
	}
	if got := f.rifza(t); got.Active || got.CreditsLeft != 0 {
		t.Fatalf("ended add-on = %+v, want inactive with no credits shown", got)
	}
	if ok, _ := f.svc.RifzaGate().HasPaidPlan(ctx, f.org); ok {
		t.Fatal("gate open after the add-on ended")
	}
	f.buyRifza(ctx, t)
	got := f.rifza(t)
	near(t, got.ActiveUntil, time.Now().AddDate(0, 0, plans.RifzaAddOnDays))
	if got.CreditsLeft != plans.RifzaAddOnCredits {
		t.Fatalf("credits = %d, want a fresh %d; an ended period's credits do not carry over", got.CreditsLeft, plans.RifzaAddOnCredits)
	}
}

func TestRifzaOfferFollowsThePlan(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.sellTiers()
	free, err := f.svc.RifzaOffer(ctx, f.org)
	if err != nil || free.CanBuy || free.Pack.ID != plans.RifzaPackID || free.Pack.PriceINR != 5499 || free.Pack.PriceUSD != 69 {
		t.Fatalf("free workspace offer = %+v, %v; want the pack shown but not buyable", free, err)
	}
	if _, err := f.svc.CheckoutTopUp(ctx, f.org, plans.RifzaPackID, plans.INR); err == nil {
		t.Fatal("a free workspace bought GrowMy")
	}
	f.onPlan(ctx, t, PlanBasic)
	if paid, err := f.svc.RifzaOffer(ctx, f.org); err != nil || !paid.CanBuy {
		t.Fatalf("paid workspace offer = %+v, %v; want buyable", paid, err)
	}
}

func TestStaffWorkspaceAlwaysHasRifza(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	staff := "Owner+" + rand.Text() + "@Uplumo.test"
	f.svc.SetStaffEmails([]string{staff})
	f.addMember(ctx, t, staff, "owner", true)
	got := f.rifza(t)
	if !got.Active || !got.Unlimited {
		t.Fatalf("staff GrowMy = %+v, want active and unlimited", got)
	}
	if offer, err := f.svc.RifzaOffer(ctx, f.org); err != nil || offer.CanBuy {
		t.Fatalf("staff offer = %+v, %v; staff never pays", offer, err)
	}
}

func TestRifzaRouteShowsTheAddOnToItsWorkspace(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanBasic)
	f.buyRifza(ctx, t)
	mux := http.NewServeMux()
	Mount(mux, Deps{Service: f.svc, Logger: slog.New(slog.DiscardHandler), WithSession: func(h http.Handler) http.Handler { return h }})
	get := func(org string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequestWithContext(auth.WithUser(ctx, auth.User{OrganizationID: org, Role: "member"}), http.MethodGet, "/api/v1/billing/rifza", nil)
		mux.ServeHTTP(rec, r)
		return rec
	}
	var got RifzaOffer
	rec := get(f.org)
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || !got.Active || got.CreditsLeft != plans.RifzaAddOnCredits || !got.CanBuy || got.Pack.PriceINR != 5499 {
		t.Fatalf("GET rifza = %d %s", rec.Code, rec.Body)
	}
	other := newFixture(ctx, t)
	if err := json.Unmarshal(get(other.org).Body.Bytes(), &got); err != nil || got.Active || got.CreditsLeft != 0 {
		t.Fatalf("another workspace sees %+v", got)
	}
}

func TestRifzaInDollarsThroughPaddle(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	fake := f.withPaddle(t, true)
	f.deliverPaddle(t, f.paddleSubscription("subscription.created", "sub_b", "active", "pri_basic", false, t1))
	order, err := f.svc.CheckoutTopUp(ctx, f.org, plans.RifzaPackID, plans.USD)
	if err != nil || order.Provider != providerPaddle || order.Amount != 6900 || fake.transactions[len(fake.transactions)-1] != "pri_rifza" {
		t.Fatalf("rifza order = %+v, %v (transactions %v); want a $69.00 Paddle transaction", order, err, fake.transactions)
	}
	paid := f.paddleTransaction(order.TransactionID, "", "pri_rifza", "api", 6900, true, t2)
	if got, err := f.svc.HandlePaddleWebhook(ctx, paid, paddle.Sign(paid, testPaddleSecret, time.Now())); err != nil || got != WebhookProcessed {
		t.Fatalf("rifza payment = %s, %v", got, err)
	}
	if got := f.rifza(t); !got.Active || got.CreditsLeft != plans.RifzaAddOnCredits {
		t.Fatalf("after Paddle payment = %+v", got)
	}
	if got := f.balance(t); got != 0 {
		t.Fatalf("workspace balance = %d, want 0: the add-on grants GrowMy credits only", got)
	}
}
