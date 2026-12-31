package billing

import (
	"context"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/razorpay"
)

// referMe makes a referrer workspace that referred the fixture's workspace
// an hour before t1, and returns a count of its commissions and their worth.
func referMe(t *testing.T, f *fixture) func() (int, int64) {
	t.Helper()
	referrer := "ref-org-" + f.org
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := f.pool.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Referrer',$1,now())`, referrer)
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = f.pool.Exec(ctx, `DELETE FROM go_referral_commissions WHERE referrer_organization_id=$1`, referrer)
		_, _ = f.pool.Exec(ctx, `DELETE FROM go_referrals WHERE referrer_organization_id=$1`, referrer)
		_, _ = f.pool.Exec(ctx, `DELETE FROM organization WHERE id=$1`, referrer)
	})
	exec(`INSERT INTO go_referrals(referred_organization_id, referrer_organization_id, created_at) VALUES($1,$2,$3)`, f.org, referrer, t1.Add(-time.Hour))
	return func() (n int, amount int64) {
		t.Helper()
		if err := f.pool.QueryRow(t.Context(), `SELECT count(*), COALESCE(sum((p.amount-p.amount_refunded)*c.rate_bps/10000),0)
			FROM go_referral_commissions c JOIN go_billing_payments p ON p.payment_id=c.payment_id
			WHERE c.referrer_organization_id=$1`, referrer).Scan(&n, &amount); err != nil {
			t.Fatal(err)
		}
		return n, amount
	}
}

// A Pro charge whose webhook never came, copied in by the payment sync,
// earns its referrer 30% once; so does one already in the ledger from
// before commissions existed.
func TestSyncedPaymentEarnsTheReferrerOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.deliver(t.Context(), t, f.event("subscription.activated", "sub_1", "active", t1))
	if _, err := f.pool.Exec(t.Context(), `UPDATE go_billing_subscriptions SET plan='pro' WHERE organization_id=$1`, f.org); err != nil {
		t.Fatal(err)
	}
	share := referMe(t, f)
	old := "pay_old_" + f.org
	if _, err := f.pool.Exec(t.Context(), `INSERT INTO go_billing_payments(payment_id,organization_id,kind,item,amount,currency,paid_at,source)
		VALUES($1,$2,'subscription','pro',249900,'INR',$3,$4)`, old, f.org, t1, sourceWebhook); err != nil {
		t.Fatal(err)
	}
	paid, later := t1.Unix(), t1.AddDate(0, 1, 0).Unix()
	f.invoices = map[string][]razorpay.Invoice{"sub_1": {
		{ID: "inv_old", PaymentID: old, Status: "paid", AmountPaid: 249900, Currency: "INR", PaidAt: &paid},
		{ID: "inv_new", PaymentID: "pay_new_" + f.org, Status: "paid", AmountPaid: 249900, Currency: "INR", PaidAt: &later},
	}}
	for range 2 {
		if _, err := f.svc.SyncSubscriptionPayments(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n, amount := share(); n != 2 || amount != 2*74970 {
		t.Fatalf("commissions = %d worth %d paise, want 2 worth %d (30%% of two ₹2,499 charges)", n, amount, 2*74970)
	}
}

// A Paddle payment of a referred workspace earns its referrer 30% of the
// subtotal (never the tax), once however often Paddle delivers it, and a
// refund takes the share back.
func TestPaddlePlanPaymentEarnsTheReferrerOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	share := referMe(t, f)

	txn := "txn_ref_" + f.org
	body := f.paddleTransaction(txn, "sub_ref", "pri_business", "subscription_recurring", 6900, true, t1)
	f.deliverPaddle(t, body)
	f.deliverPaddle(t, body)
	if n, amount := share(); n != 1 || amount != 2070 {
		t.Fatalf("commissions = %d worth %d cents, want 1 worth 2070 ($20.70 of $69)", n, amount)
	}
	f.deliverPaddle(t, paddleEvent("adjustment.created", t1.Add(time.Hour), map[string]any{"id": "adj_ref_" + f.org, "action": "refund", "status": "approved", "transaction_id": txn,
		"totals": map[string]any{"subtotal": "6900", "total": "7452", "currency_code": "USD"}}))
	if _, amount := share(); amount != 0 {
		t.Fatalf("after a full refund the referrer still has %d cents", amount)
	}
}
