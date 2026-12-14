package billing

import (
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

func (f *fixture) buyAds(t *testing.T, packID string) {
	t.Helper()
	f.svc.EnableAds()
	order, err := f.svc.CheckoutTopUp(t.Context(), f.org, packID, plans.INR)
	if err != nil {
		t.Fatal(err)
	}
	pack, _ := plans.GetPack(packID)
	if order.Amount != pack.PriceINR*100 || order.Credits != 0 || order.Sites != 0 {
		t.Fatalf("ads order = %+v, want %d rupees granting no credits or sites", order, pack.PriceINR)
	}
	f.capture(t.Context(), t, order)
}

func (f *fixture) ads(t *testing.T) AdsAccess {
	t.Helper()
	got, err := f.svc.AdsStatus(t.Context(), f.org)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAdsTiersAreNotSoldWhileAdsIsOff(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.sellTiers()
	f.onPlan(ctx, t, PlanPro)
	if offer, err := f.svc.AdsOffer(ctx, f.org); err != nil || offer.CanBuy {
		t.Fatalf("offer with Ads off = %+v, %v; want not buyable", offer, err)
	}
	for _, pack := range plans.AdsPacks() {
		if _, err := f.svc.CheckoutTopUp(ctx, f.org, pack.ID, plans.INR); err == nil {
			t.Fatalf("bought %s while Uplumo Ads is off", pack.ID)
		}
	}
}

func TestFreeWorkspaceCannotBuyAds(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.svc.EnableAds()
	f.sellTiers()
	offer, err := f.svc.AdsOffer(ctx, f.org)
	if err != nil || offer.CanBuy || len(offer.Tiers) != 3 {
		t.Fatalf("free offer = %+v, %v; want three tiers shown, none buyable", offer, err)
	}
	for _, pack := range plans.AdsPacks() {
		if _, err := f.svc.CheckoutTopUp(ctx, f.org, pack.ID, plans.INR); err == nil {
			t.Fatalf("a free workspace bought %s", pack.ID)
		}
	}
	f.onPlan(ctx, t, PlanBasic)
	if paid, err := f.svc.AdsOffer(ctx, f.org); err != nil || !paid.CanBuy {
		t.Fatalf("paid offer = %+v, %v; want buyable", paid, err)
	}
}

func TestAdsTierAfterPaymentTakesNoWorkspaceCredits(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanPro)
	before := f.balance(t)
	f.buyAds(t, plans.AdsGrowthPackID)
	got := f.ads(t)
	if !got.Active || got.PackID != plans.AdsGrowthPackID || got.Periods != 1 {
		t.Fatalf("after purchase = %+v", got)
	}
	near(t, got.ActiveUntil, time.Now().AddDate(0, 0, plans.AdsAddOnDays))
	if after := f.balance(t); after != before {
		t.Fatalf("workspace credits %d -> %d; Ads never uses credits", before, after)
	}
}

func TestSameAdsTierExtendsAndAnotherRestartsNow(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanPro)
	f.buyAds(t, plans.AdsStarterPackID)
	first := f.ads(t)
	f.buyAds(t, plans.AdsStarterPackID)
	same := f.ads(t)
	near(t, same.ActiveUntil, time.Now().AddDate(0, 0, 2*plans.AdsAddOnDays))
	if same.Periods != 2 || !same.PeriodStart.Equal(*first.PeriodStart) {
		t.Fatalf("same tier = %+v, want 2 periods from the original start %v", same, first.PeriodStart)
	}
	if _, err := f.pool.Exec(ctx, `UPDATE go_ads_access SET period_start = now() - interval '10 days' WHERE organization_id = $1`, f.org); err != nil {
		t.Fatal(err)
	}
	f.buyAds(t, plans.AdsScalePackID)
	other := f.ads(t)
	near(t, other.ActiveUntil, time.Now().AddDate(0, 0, plans.AdsAddOnDays))
	near(t, other.PeriodStart, time.Now())
	if other.PackID != plans.AdsScalePackID || other.Periods != 1 {
		t.Fatalf("other tier = %+v, want a new 30-day period now at the new tier", other)
	}
}

func TestEndedAdsTierStartsAFreshPeriod(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	f.onPlan(ctx, t, PlanBasic)
	f.buyAds(t, plans.AdsStarterPackID)
	if _, err := f.pool.Exec(ctx, `UPDATE go_ads_access SET active_until = now() - interval '3 days', period_start = now() - interval '33 days', periods = 3 WHERE organization_id = $1`, f.org); err != nil {
		t.Fatal(err)
	}
	if got := f.ads(t); got.Active {
		t.Fatalf("ended add-on = %+v, want inactive", got)
	}
	f.buyAds(t, plans.AdsStarterPackID)
	got := f.ads(t)
	near(t, got.ActiveUntil, time.Now().AddDate(0, 0, plans.AdsAddOnDays))
	near(t, got.PeriodStart, time.Now())
	if got.Periods != 1 {
		t.Fatalf("periods = %d, want 1: an ended period's allowance does not carry over", got.Periods)
	}
}
