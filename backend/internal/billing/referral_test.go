package billing

import (
	"context"
	"testing"
	"time"
)

// A Paddle payment of a referred workspace earns its referrer 30% of the
// subtotal (never the tax), once however often Paddle delivers it, and a
// refund takes the share back.
func TestPaddlePlanPaymentEarnsTheReferrerOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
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

	txn := "txn_ref_" + f.org
	body := f.paddleTransaction(txn, "sub_ref", "pri_business", "subscription_recurring", 6900, true, t1)
	f.deliverPaddle(t, body)
	f.deliverPaddle(t, body)
	share := func() (n int, amount int64) {
		t.Helper()
		if err := f.pool.QueryRow(t.Context(), `SELECT count(*), COALESCE(sum((p.amount-p.amount_refunded)*c.rate_bps/10000),0)
			FROM go_referral_commissions c JOIN go_billing_payments p ON p.payment_id=c.payment_id
			WHERE c.referrer_organization_id=$1`, referrer).Scan(&n, &amount); err != nil {
			t.Fatal(err)
		}
		return n, amount
	}
	if n, amount := share(); n != 1 || amount != 2070 {
		t.Fatalf("commissions = %d worth %d cents, want 1 worth 2070 ($20.70 of $69)", n, amount)
	}
	f.deliverPaddle(t, paddleEvent("adjustment.created", t1.Add(time.Hour), map[string]any{"id": "adj_ref_" + f.org, "action": "refund", "status": "approved", "transaction_id": txn,
		"totals": map[string]any{"subtotal": "6900", "total": "7452", "currency_code": "USD"}}))
	if _, amount := share(); amount != 0 {
		t.Fatalf("after a full refund the referrer still has %d cents", amount)
	}
}
