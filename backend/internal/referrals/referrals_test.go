package referrals

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

func pool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgdb.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err = database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	return db
}

// workspace makes a workspace with one owner and returns the owner.
func workspace(t *testing.T, db *pgxpool.Pool) auth.User {
	t.Helper()
	id := rand.Text()
	u := auth.User{ID: "ref-user-" + id, OrganizationID: "ref-org-" + id, Email: id + "@example.test", Role: "owner"}
	exec(t, db, `INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Referral test',$1,now())`, u.OrganizationID)
	exec(t, db, `INSERT INTO "user"(id,name,email,email_verified) VALUES($1,'Owner',$2,true)`, u.ID, u.Email)
	exec(t, db, `INSERT INTO member(id,organization_id,user_id,role,created_at) VALUES($1,$2,$3,'owner',now())`, "member-"+id, u.OrganizationID, u.ID)
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = db.Exec(ctx, `DELETE FROM go_referral_commissions WHERE referred_organization_id=$1 OR referrer_organization_id=$1`, u.OrganizationID)
		_, _ = db.Exec(ctx, `DELETE FROM go_referrals WHERE referred_organization_id=$1`, u.OrganizationID)
		_, _ = db.Exec(ctx, `DELETE FROM go_billing_payments WHERE organization_id=$1`, u.OrganizationID)
		_, _ = db.Exec(ctx, `DELETE FROM organization WHERE id=$1`, u.OrganizationID)
		_, _ = db.Exec(ctx, `DELETE FROM "user" WHERE id=$1`, u.ID)
	})
	return u
}

func exec(t *testing.T, db *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// pay stores a captured payment and records its commission, as billing does.
func pay(t *testing.T, db *pgxpool.Pool, orgID, kind, item string, amount int64, currency string, at time.Time) string {
	t.Helper()
	id := "pay_" + rand.Text()
	exec(t, db, `INSERT INTO go_billing_payments(payment_id,organization_id,kind,item,amount,currency,paid_at,source)
		VALUES($1,$2,$3,$4,$5,$6,$7,'webhook')`, id, orgID, kind, item, amount, currency, at)
	if err := RecordCommission(t.Context(), db, id, item, at); err != nil {
		t.Fatal(err)
	}
	return id
}

// referred makes a referrer and a workspace it referred an hour before t0.
func referred(t *testing.T, db *pgxpool.Pool, s *Service, t0 time.Time) (referrer, customer auth.User) {
	t.Helper()
	referrer, customer = workspace(t, db), workspace(t, db)
	code, err := s.Code(t.Context(), referrer.OrganizationID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.Claim(t.Context(), customer.OrganizationID, customer.ID, strings.ToLower(code)); err != nil || got != Claimed {
		t.Fatalf("claim = %q, %v", got, err)
	}
	exec(t, db, `UPDATE go_referrals SET created_at=$2 WHERE referred_organization_id=$1`, customer.OrganizationID, t0.Add(-time.Hour))
	return referrer, customer
}

func TestAddBusinessDays(t *testing.T) {
	for _, tc := range []struct{ from, want string }{
		{"2026-12-21T10:00:00Z", "2026-12-30T10:00:00Z"}, // Monday
		{"2026-12-18T23:30:00Z", "2026-12-29T23:30:00Z"}, // Friday
		{"2026-12-19T08:00:00Z", "2026-12-29T08:00:00Z"}, // Saturday
		{"2026-12-20T08:00:00Z", "2026-12-29T08:00:00Z"}, // Sunday
	} {
		from, _ := time.Parse(time.RFC3339, tc.from)
		if got := AddBusinessDays(from, 7).Format(time.RFC3339); got != tc.want {
			t.Errorf("AddBusinessDays(%s, 7) = %s, want %s", tc.from, got, tc.want)
		}
	}
}

func TestNormalizeCode(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"abcd2345", "ABCD2345", true},
		{"  ABCD2345 ", "ABCD2345", true},
		{"ABCD234", "", false},
		{"ABCD23456", "", false},
		{"ABCD-345", "", false},
		{"ABCDÉ345", "", false},
		{"", "", false},
		{strings.Repeat("A", 4096), "", false},
	} {
		if got, ok := NormalizeCode(tc.in); got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeCode(%q) = %q, %v", tc.in, got, ok)
		}
	}
}

func TestCodeIsOnePerWorkspaceUnderConcurrency(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	u := workspace(t, db)
	codes := make(chan string, 8)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			code, err := s.Code(t.Context(), u.OrganizationID)
			if err != nil {
				t.Error(err)
			}
			codes <- code
		})
	}
	wg.Wait()
	close(codes)
	first := <-codes
	if _, ok := NormalizeCode(first); !ok {
		t.Fatalf("code %q has the wrong shape", first)
	}
	for code := range codes {
		if code != first {
			t.Fatalf("one workspace got two codes: %s and %s", first, code)
		}
	}
}

func TestClaimRefusesEveryWrongLink(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	ctx := t.Context()
	referrer := workspace(t, db)
	code, err := s.Code(ctx, referrer.OrganizationID)
	if err != nil {
		t.Fatal(err)
	}

	// The referrer's own workspace, and a workspace its owner also belongs to.
	if got, _ := s.Claim(ctx, referrer.OrganizationID, referrer.ID, code); got != Ignored {
		t.Fatal("a workspace referred itself")
	}
	second := workspace(t, db)
	exec(t, db, `INSERT INTO member(id,organization_id,user_id,role,created_at) VALUES($1,$2,$3,'member',now())`, "member-x-"+second.ID, referrer.OrganizationID, second.ID)
	if got, _ := s.Claim(ctx, second.OrganizationID, second.ID, code); got != Ignored {
		t.Fatal("a member of the referring workspace referred their own workspace")
	}

	// A workspace that has already paid.
	paid := workspace(t, db)
	pay(t, db, paid.OrganizationID, "subscription", "basic", 99900, "INR", time.Now())
	if got, _ := s.Claim(ctx, paid.OrganizationID, paid.ID, code); got != Ignored {
		t.Fatal("a paying customer was claimed afterwards")
	}

	// Unknown and malformed codes.
	fresh := workspace(t, db)
	for _, bad := range []string{"ZZZZZZZZ", "bad", ""} {
		if got, err := s.Claim(ctx, fresh.OrganizationID, fresh.ID, bad); got != Ignored || err != nil {
			t.Fatalf("claim %q = %q, %v", bad, got, err)
		}
	}

	// The first valid claim wins and never moves to another referrer.
	if got, err := s.Claim(ctx, fresh.OrganizationID, fresh.ID, code); got != Claimed || err != nil {
		t.Fatalf("valid claim = %q, %v", got, err)
	}
	other := workspace(t, db)
	otherCode, _ := s.Code(ctx, other.OrganizationID)
	if got, _ := s.Claim(ctx, fresh.OrganizationID, fresh.ID, otherCode); got != Ignored {
		t.Fatal("a referred workspace moved to a second referrer")
	}
}

func commissions(t *testing.T, db *pgxpool.Pool, referredOrg string) map[string]int64 {
	t.Helper()
	rows, err := db.Query(t.Context(), `SELECT c.payment_id, `+commissionAmountSQL+` FROM go_referral_commissions c
		JOIN go_billing_payments p ON p.payment_id=c.payment_id WHERE c.referred_organization_id=$1`, referredOrg)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int64{}
	for rows.Next() {
		var id string
		var amount int64
		if err := rows.Scan(&id, &amount); err != nil {
			t.Fatal(err)
		}
		got[id] = amount
	}
	return got
}

func TestCommissionRatesWindowAndPlanPaymentCap(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	t0 := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	_, customer := referred(t, db, s, t0)
	org := customer.OrganizationID

	// Basic starts the six months but earns nothing.
	basic := pay(t, db, org, "subscription", "basic", 99900, "INR", t0)
	pro := pay(t, db, org, "subscription", "pro", 249900, "INR", t0.AddDate(0, 0, 3))
	growmy := pay(t, db, org, "topup", "rifza_30", 549900, "INR", t0.AddDate(0, 0, 4))
	credits := pay(t, db, org, "topup", "credits_5000", 149900, "INR", t0.AddDate(0, 0, 4))
	got := commissions(t, db, org)
	if _, ok := got[basic]; ok {
		t.Error("Basic earned a commission")
	}
	if _, ok := got[credits]; ok {
		t.Error("a credit pack earned a commission")
	}
	if got[pro] != 74970 {
		t.Errorf("Pro ₹2,499 earned %d paise, want 74970 (30%%)", got[pro])
	}
	if got[growmy] != 82485 {
		t.Errorf("GrowMy ₹5,499 earned %d paise, want 82485 (15%%)", got[growmy])
	}

	// Five more plan payments inside the window earn; the seventh plan
	// payment, though still inside six months, does not.
	var plan []string
	for i := 1; i <= 6; i++ {
		plan = append(plan, pay(t, db, org, "subscription", "business", 499900, "INR", t0.AddDate(0, 0, 3+i*20)))
	}
	got = commissions(t, db, org)
	for i, id := range plan[:5] {
		if got[id] != 149970 {
			t.Errorf("Business payment %d earned %d, want 149970", i+2, got[id])
		}
	}
	if _, ok := got[plan[5]]; ok {
		t.Error("a seventh plan payment earned a commission")
	}

	// GrowMy after six months from the first payment earns nothing.
	late := pay(t, db, org, "topup", "rifza_30", 549900, "INR", t0.AddDate(0, 6, 0))
	inside := pay(t, db, org, "topup", "rifza_30", 549900, "INR", t0.AddDate(0, 6, 0).Add(-time.Minute))
	got = commissions(t, db, org)
	if _, ok := got[late]; ok {
		t.Error("a payment six months after the first earned a commission")
	}
	if got[inside] != 82485 {
		t.Errorf("GrowMy one minute inside six months earned %d", got[inside])
	}

	// Recording again changes nothing.
	if err := RecordCommission(t.Context(), db, pro, "pro", t0); err != nil {
		t.Fatal(err)
	}
	if n := len(commissions(t, db, org)); n != len(got) {
		t.Errorf("replay changed the commissions: %d, want %d", n, len(got))
	}
}

// A plan payment recorded while another one's commission is not yet
// committed waits for it, so the two cannot both pass the cap.
func TestPlanPaymentCapHoldsUnderConcurrency(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	t0 := time.Date(2026, 1, 5, 10, 0, 0, 0, time.UTC)
	_, customer := referred(t, db, s, t0)
	org := customer.OrganizationID
	for i := range plans.ReferralPlanPayments - 1 {
		pay(t, db, org, "subscription", "pro", 249900, "INR", t0.AddDate(0, 0, i))
	}
	ids := make([]string, 2)
	for i := range ids {
		ids[i] = "pay_" + rand.Text()
		exec(t, db, `INSERT INTO go_billing_payments(payment_id,organization_id,kind,item,amount,currency,paid_at,source)
			VALUES($1,$2,'subscription','pro',249900,'INR',$3,'webhook')`, ids[i], org, t0.AddDate(0, 1, i))
	}
	// The first payment's commission sits in an open transaction.
	first, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(context.Background()) }()
	if err := RecordCommission(t.Context(), first, ids[0], "pro", t0); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- RecordCommission(t.Context(), db, ids[1], "pro", t0) }()
	select {
	case err := <-done:
		t.Fatalf("the second payment did not wait for the first (err %v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := first.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if n := len(commissions(t, db, org)); n != plans.ReferralPlanPayments {
		t.Fatalf("%d commissions, want %d", n, plans.ReferralPlanPayments)
	}
}

func TestPaymentBeforeTheReferralEarnsNothing(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	t0 := time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)
	_, customer := referred(t, db, s, t0)
	// A payment the ledger learnt of late, made before the referral.
	early := pay(t, db, customer.OrganizationID, "subscription", "pro", 249900, "INR", t0.Add(-2*time.Hour))
	if _, ok := commissions(t, db, customer.OrganizationID)[early]; ok {
		t.Fatal("a payment made before the referral earned")
	}
}

func wallet(t *testing.T, s *Service, orgID, currency string) Wallet {
	t.Helper()
	o, err := s.Overview(t.Context(), orgID)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range o.Wallets {
		if w.Currency == currency {
			return w
		}
	}
	t.Fatalf("no %s wallet", currency)
	return Wallet{}
}

func TestWalletHoldRefundAndWithdrawal(t *testing.T) {
	db := pool(t)
	now := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC) // a Monday
	s := &Service{DB: db, Now: func() time.Time { return now }}
	ctx := t.Context()
	t0 := now
	referrer, customer := referred(t, db, s, t0)
	org := customer.OrganizationID

	// Two Business months in dollars: $20.70 each.
	first := pay(t, db, org, "subscription", "business", 6900, "USD", t0)
	pay(t, db, org, "subscription", "business", 6900, "USD", t0.AddDate(0, 1, 0))
	w := wallet(t, s, referrer.OrganizationID, "USD")
	if w.Pending != 4140 || w.Available != 0 || w.CanWithdraw || w.MinWithdrawal != 5000 {
		t.Fatalf("inside the hold: %+v", w)
	}
	if w.NextAvailableAt == nil || !w.NextAvailableAt.Equal(time.Date(2026, 6, 10, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("first release at %v, want 10 Jun (7 business days)", w.NextAvailableAt)
	}
	if inr := wallet(t, s, referrer.OrganizationID, "INR"); inr.MinWithdrawal != 400000 {
		t.Fatalf("INR minimum = %d paise, want ₹4,000", inr.MinWithdrawal)
	}

	// After both holds: $41.40 is below the $50 minimum.
	now = t0.AddDate(0, 2, 0)
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != 4140 || w.CanWithdraw {
		t.Fatalf("after the hold: %+v", w)
	}
	if _, err := s.RequestWithdrawal(ctx, referrer.OrganizationID, referrer.ID, "owner", "USD", "paypal: owner@example.test"); !errors.Is(err, ErrBelowMinimum) {
		t.Fatalf("withdrawal below minimum: %v", err)
	}

	// A third month crosses $50. Members cannot withdraw; owners can, once.
	pay(t, db, org, "subscription", "business", 6900, "USD", t0.AddDate(0, 1, 10))
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != 6210 || !w.CanWithdraw {
		t.Fatalf("three months: %+v", w)
	}
	if _, err := s.RequestWithdrawal(ctx, referrer.OrganizationID, referrer.ID, "member", "USD", "paypal: owner@example.test"); !errors.Is(err, ErrNotOwner) {
		t.Fatalf("member withdrawal: %v", err)
	}
	for _, bad := range []struct{ currency, details string }{{"EUR", "paypal"}, {"USD", "  "}, {"USD", strings.Repeat("é", 501)}} {
		if _, err := s.RequestWithdrawal(ctx, referrer.OrganizationID, referrer.ID, "owner", bad.currency, bad.details); !errors.Is(err, ErrInvalid) {
			t.Fatalf("withdrawal %+v: %v", bad, err)
		}
	}
	var wg sync.WaitGroup
	results := make(chan error, 5)
	for range 5 {
		wg.Go(func() {
			_, err := s.RequestWithdrawal(ctx, referrer.OrganizationID, referrer.ID, "owner", "USD", "paypal: owner@example.test")
			results <- err
		})
	}
	wg.Wait()
	close(results)
	var ok int
	for err := range results {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrOpenRequest):
			t.Fatalf("concurrent withdrawal: %v", err)
		}
	}
	if ok != 1 {
		t.Fatalf("%d withdrawals made from one balance, want 1", ok)
	}
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != 0 || w.Requested != 6210 || w.CanWithdraw {
		t.Fatalf("after the request: %+v", w)
	}

	// Rejected money goes back; paid money leaves for good.
	list, err := s.StaffWithdrawals(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for _, item := range list {
		if item.OrganizationID == referrer.OrganizationID {
			id = item.ID
			if item.OwnerEmail != referrer.Email || item.PayoutDetails != "paypal: owner@example.test" || item.Amount != 6210 {
				t.Fatalf("staff row: %+v", item)
			}
		}
	}
	if err := s.Decide(ctx, referrer.ID, id, "rejected", "wrong PayPal address"); err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(ctx, referrer.ID, id, "paid", ""); !errors.Is(err, ErrAlreadyDecided) {
		t.Fatalf("second decision: %v", err)
	}
	if err := s.Decide(ctx, referrer.ID, "missing", "paid", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown withdrawal: %v", err)
	}
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != 6210 {
		t.Fatalf("after rejection: %+v", w)
	}
	again, err := s.RequestWithdrawal(ctx, referrer.OrganizationID, referrer.ID, "owner", "USD", "paypal: right@example.test")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Decide(ctx, referrer.ID, again.ID, "paid", ""); err != nil {
		t.Fatal(err)
	}
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != 0 || w.Withdrawn != 6210 {
		t.Fatalf("after payout: %+v", w)
	}

	// A refund after the payout takes the commission back from the wallet.
	exec(t, db, `UPDATE go_billing_payments SET amount_refunded=amount WHERE payment_id=$1`, first)
	if w = wallet(t, s, referrer.OrganizationID, "USD"); w.Available != -2070 || w.CanWithdraw {
		t.Fatalf("after a late refund: %+v", w)
	}
	o, err := s.Overview(ctx, referrer.OrganizationID)
	if err != nil {
		t.Fatal(err)
	}
	if o.Referred != 1 || o.Paying != 1 || len(o.Commissions) != 3 || len(o.Withdrawals) != 2 {
		t.Fatalf("overview counts: %d referred, %d paying, %d commissions, %d withdrawals", o.Referred, o.Paying, len(o.Commissions), len(o.Withdrawals))
	}
	var refunded int
	for _, c := range o.Commissions {
		if c.Status == "refunded" {
			refunded++
		}
	}
	if refunded != 1 {
		t.Fatalf("%d refunded commissions shown, want 1", refunded)
	}
}

// A refund after the request leaves less in the wallet than was asked for:
// staff see by how much before they send money.
func TestStaffSeeAWithdrawalARefundLeftShort(t *testing.T) {
	db := pool(t)
	t0 := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	s := &Service{DB: db, Now: func() time.Time { return t0.AddDate(0, 3, 0) }}
	referrer, customer := referred(t, db, s, t0)
	var last string
	for month := range 3 {
		last = pay(t, db, customer.OrganizationID, "subscription", "business", 6900, "USD", t0.AddDate(0, month, 0))
	}
	if _, err := s.RequestWithdrawal(t.Context(), referrer.OrganizationID, referrer.ID, "owner", "USD", "paypal: owner@example.test"); err != nil {
		t.Fatal(err)
	}
	row := func() StaffWithdrawal {
		t.Helper()
		list, err := s.StaffWithdrawals(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range list {
			if w.OrganizationID == referrer.OrganizationID {
				return w
			}
		}
		t.Fatal("no withdrawal listed")
		return StaffWithdrawal{}
	}
	if got := row(); got.ShortBy != 0 {
		t.Fatalf("short by %d before any refund, want 0", got.ShortBy)
	}
	exec(t, db, `UPDATE go_billing_payments SET amount_refunded=amount WHERE payment_id=$1`, last)
	got := row()
	if got.ShortBy != 2070 {
		t.Fatalf("short by %d after a $69 refund, want 2070", got.ShortBy)
	}
	if err := s.Decide(t.Context(), referrer.ID, got.ID, "rejected", "refund"); err != nil {
		t.Fatal(err)
	}
	if got := row(); got.ShortBy != 0 {
		t.Fatalf("a decided withdrawal is short by %d, want 0", got.ShortBy)
	}
}

func TestCaptureRemembersTheCodeAndCleansTheAddress(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) })
	h := Capture(true, next)
	for _, tc := range []struct {
		method, target, cookie, location string
		status                           int
	}{
		{"GET", "/pricing?ref=abcd2345&utm_source=x", "ABCD2345", "/pricing?utm_source=x", http.StatusFound},
		{"GET", "/?ref=bad!", "", "/", http.StatusFound},
		// Never to another site.
		{"GET", "http://uplumo.test//example.com/x?ref=ABCD2345", "ABCD2345", "/example.com/x", http.StatusFound},
		{"GET", "http://uplumo.test///example.com?ref=bad", "", "/example.com", http.StatusFound},
		{"GET", "/blog", "", "", http.StatusTeapot},
		{"POST", "/?ref=ABCD2345", "", "", http.StatusTeapot},
		{"GET", "/api/v1/x?ref=ABCD2345", "", "", http.StatusTeapot},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), tc.method, tc.target, nil))
		if rec.Code != tc.status || rec.Header().Get("Location") != tc.location {
			t.Errorf("%s %s = %d %q", tc.method, tc.target, rec.Code, rec.Header().Get("Location"))
		}
		var got string
		for _, c := range rec.Result().Cookies() {
			if c.Name == CookieName {
				got = c.Value
				if !c.Secure || c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
					t.Errorf("cookie flags: %+v", c)
				}
			}
		}
		if got != tc.cookie {
			t.Errorf("%s %s cookie = %q, want %q", tc.method, tc.target, got, tc.cookie)
		}
	}
}

func TestRoutes(t *testing.T) {
	db := pool(t)
	s := &Service{DB: db}
	referrer, customer := workspace(t, db), workspace(t, db)
	code, err := s.Code(t.Context(), referrer.OrganizationID)
	if err != nil {
		t.Fatal(err)
	}
	staffID := ""
	mux := http.NewServeMux()
	Mount(mux, Deps{
		Service: s,
		IsStaff: func(_ context.Context, u auth.User) (bool, error) { return u.ID == staffID, nil },
		WithSession: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				user := customer
				if r.Header.Get("X-As") == "referrer" {
					user = referrer
				}
				next.ServeHTTP(w, r.WithContext(auth.WithUser(r.Context(), user)))
			})
		},
	})
	do := func(method, path, as, cookie, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		req.Header.Set("X-As", as)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: CookieName, Value: cookie, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	rec := do("POST", "/api/v1/referrals/claim", "customer", code, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"claimed"`) {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge != -1 {
		t.Fatalf("claim did not clear the cookie: %+v", c)
	}
	if rec = do("POST", "/api/v1/referrals/claim", "customer", "", ""); !strings.Contains(rec.Body.String(), `"ignored"`) {
		t.Fatalf("claim without cookie: %s", rec.Body)
	}
	rec = do("GET", "/api/v1/referrals", "referrer", "", "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"code":"`+code+`"`) || !strings.Contains(rec.Body.String(), `"referred":1`) {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body)
	}
	if rec = do("POST", "/api/v1/referrals/withdrawals", "referrer", "", `{"currency":"USD","payoutDetails":"paypal"}`); rec.Code != http.StatusConflict {
		t.Fatalf("empty wallet withdrawal: %d %s", rec.Code, rec.Body)
	}
	if rec = do("POST", "/api/v1/referrals/withdrawals", "referrer", "", `not json`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad body: %d", rec.Code)
	}
	if rec = do("GET", "/api/v1/staff/referrals/withdrawals", "referrer", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("non-staff saw withdrawals: %d", rec.Code)
	}
	staffID = referrer.ID
	if rec = do("GET", "/api/v1/staff/referrals/withdrawals", "referrer", "", ""); rec.Code != 200 {
		t.Fatalf("staff list: %d %s", rec.Code, rec.Body)
	}
	if rec = do("POST", "/api/v1/staff/referrals/withdrawals/missing", "referrer", "", `{"status":"maybe"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad decision: %d", rec.Code)
	}
}
