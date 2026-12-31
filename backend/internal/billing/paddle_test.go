package billing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/paddle"
	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

const (
	testPaddleSecret = "webhook-secret"
	testClientToken  = "client-token"
)

// paddlePrices maps every plan and pack to its fake Paddle price.
var paddlePrices = map[string]string{
	PlanBasic: "pri_basic", PlanPro: "pri_pro", plans.Business: "pri_business",
	"credits_5000": "pri_c5", "credits_15000": "pri_c15", plans.SiteAddOnPackID: "pri_site",
	plans.RifzaPackID: "pri_rifza",
}

// fakePaddle answers like Paddle's API and records what it was asked.
type fakePaddle struct {
	mu sync.Mutex
	// transactions are the price ids of the transactions created, in order.
	transactions []string
	customData   []map[string]string
	// cancelledTxns, cancels and refunds are the transaction cancels,
	// subscription cancels ("sub_x immediately") and refunds received.
	cancelledTxns, cancels, refunds []string
	// priceOverride changes a price before it is answered.
	priceOverride func(*paddle.Price)
	failWith      atomic.Int32
}

func (p *fakePaddle) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.transactions)
}

func newFakePaddle(t *testing.T) (*fakePaddle, *paddle.Client) {
	t.Helper()
	fake := &fakePaddle{}
	reply := func(w http.ResponseWriter, data any) {
		if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
			t.Errorf("encode Paddle answer: %v", err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer api-key" {
			t.Errorf("%s %s without the API key", r.Method, r.URL.Path)
		}
		if code := fake.failWith.Load(); code != 0 {
			w.WriteHeader(int(code))
			_, _ = io.WriteString(w, `{"error":{"code":"internal_error","detail":"down"}}`)
			return
		}
		fake.mu.Lock()
		defer fake.mu.Unlock()
		switch {
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/prices/"):
			id := strings.TrimPrefix(r.URL.Path, "/prices/")
			item := planFor(paddlePrices, id)
			price := paddle.Price{ID: id, Status: "active", TaxMode: "external", UnitPrice: paddle.Money{CurrencyCode: plans.USD}}
			if definition, ok := plans.Get(item); ok {
				price.UnitPrice.Amount = fmt.Sprint(definition.Price(plans.USD) * 100)
				price.BillingCycle = &paddle.BillingCycle{Interval: "month", Frequency: 1}
			} else if pack, ok := plans.GetPack(item); ok {
				price.UnitPrice.Amount = fmt.Sprint(pack.Price(plans.USD) * 100)
			}
			if fake.priceOverride != nil {
				fake.priceOverride(&price)
			}
			reply(w, price)
		case r.Method == http.MethodPost && r.URL.Path == "/transactions":
			var req struct {
				Items []struct {
					PriceID  string `json:"price_id"`
					Quantity int    `json:"quantity"`
				} `json:"items"`
				CustomData   map[string]string `json:"custom_data"`
				CurrencyCode string            `json:"currency_code"`
			}
			// Without a currency Paddle would charge the buyer's local one.
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Items) != 1 || req.Items[0].Quantity != 1 || req.CurrencyCode != plans.USD {
				t.Errorf("transaction request %+v, %v", req, err)
			}
			fake.transactions = append(fake.transactions, req.Items[0].PriceID)
			fake.customData = append(fake.customData, req.CustomData)
			reply(w, map[string]any{"id": fmt.Sprintf("txn_%d_%s", len(fake.transactions), rand.Text()), "status": "draft", "created_at": t0})
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/transactions/"):
			id := strings.TrimPrefix(r.URL.Path, "/transactions/")
			fake.cancelledTxns = append(fake.cancelledTxns, id)
			reply(w, map[string]any{"id": id, "status": "canceled"})
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cancel"):
			id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/subscriptions/"), "/cancel")
			var req struct {
				EffectiveFrom string `json:"effective_from"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Errorf("decode cancel: %v", err)
			}
			fake.cancels = append(fake.cancels, id+" "+req.EffectiveFrom)
			sub := map[string]any{"id": id, "status": "canceled"}
			if req.EffectiveFrom == "next_billing_period" {
				sub = map[string]any{"id": id, "status": "active", "scheduled_change": map[string]any{"action": "cancel", "effective_at": t2}}
			}
			reply(w, sub)
		case r.Method == http.MethodPost && r.URL.Path == "/adjustments":
			var req map[string]string
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req["action"] != "refund" || req["type"] != "full" {
				t.Errorf("adjustment request %v, %v", req, err)
			}
			fake.refunds = append(fake.refunds, req["transaction_id"])
			reply(w, map[string]any{"id": "adj_" + req["transaction_id"], "action": "refund", "status": "pending_approval"})
		default:
			t.Errorf("unexpected Paddle request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return fake, paddle.NewClient(srv.URL, "api-key")
}

// withPaddle makes the fixture sell all plans in rupees and, through the
// fake Paddle, in dollars.
func (f *fixture) withPaddle(t *testing.T, enable bool) *fakePaddle {
	t.Helper()
	f.sellTiers()
	fake, client := newFakePaddle(t)
	f.svc.SetPaddle(client, testClientToken, testPaddleSecret, paddlePrices)
	if enable {
		if err := f.svc.EnablePaddle(t.Context()); err != nil {
			t.Fatalf("EnablePaddle() = %v", err)
		}
	}
	return fake
}

// paddleEvent is a Paddle webhook body.
func paddleEvent(eventType string, at time.Time, data map[string]any) []byte {
	body, err := json.Marshal(map[string]any{"event_id": "evt_" + rand.Text(), "event_type": eventType, "occurred_at": at, "data": data})
	if err != nil {
		panic(err) // a map of plain values always encodes
	}
	return body
}

// paddleTransaction is a completed transaction of price for subID.
func (f *fixture) paddleTransaction(txnID, subID, price, origin string, subtotal int64, withOrg bool, at time.Time) []byte {
	custom := map[string]any{}
	if withOrg {
		custom[orgNote] = f.org
	}
	return paddleEvent("transaction.completed", at, map[string]any{
		"id": txnID, "status": "completed", "origin": origin, "subscription_id": subID, "currency_code": "USD",
		"custom_data": custom, "items": []any{map[string]any{"price": map[string]any{"id": price}, "quantity": 1}},
		"details":        map[string]any{"totals": map[string]any{"subtotal": fmt.Sprint(subtotal), "total": fmt.Sprint(subtotal * 108 / 100), "currency_code": "USD"}},
		"billing_period": map[string]any{"starts_at": at, "ends_at": at.AddDate(0, 1, 0)},
		"billed_at":      at,
	})
}

// paddleSubscription is a subscription.* event for subID on price.
func (f *fixture) paddleSubscription(eventType, subID, status, price string, cancelScheduled bool, at time.Time) []byte {
	data := map[string]any{
		"id": subID, "status": status, "currency_code": "USD", "custom_data": map[string]any{orgNote: f.org},
		"items":                  []any{map[string]any{"price": map[string]any{"id": price}}},
		"current_billing_period": map[string]any{"starts_at": at, "ends_at": at.AddDate(0, 1, 0)},
	}
	if cancelScheduled {
		data["scheduled_change"] = map[string]any{"action": "cancel", "effective_at": at.AddDate(0, 1, 0)}
	}
	return paddleEvent(eventType, at, data)
}

func (f *fixture) deliverPaddle(t *testing.T, body []byte) WebhookResult {
	t.Helper()
	result, err := f.svc.HandlePaddleWebhook(t.Context(), body, paddle.Sign(body, testPaddleSecret, time.Now()))
	if err != nil {
		t.Fatalf("HandlePaddleWebhook() error = %v", err)
	}
	return result
}

func (f *fixture) balance(t *testing.T) int64 {
	t.Helper()
	got, err := NewCreditLedgerService(f.pool).GetBalance(t.Context(), f.org)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f *fixture) storedProvider(t *testing.T) (provider, currency, status string) {
	t.Helper()
	if err := f.pool.QueryRow(t.Context(), `SELECT provider, currency, status FROM go_billing_subscriptions WHERE organization_id = $1`, f.org).Scan(&provider, &currency, &status); err != nil {
		t.Fatal(err)
	}
	return provider, currency, status
}

func TestPaddleCheckoutSellsEachPlanAtItsDollarPrice(t *testing.T) {
	f := newFixture(t.Context(), t)
	fake := f.withPaddle(t, true)
	if !f.svc.SellsInUSD() || f.svc.CurrencyFor("US") != plans.USD || f.svc.CurrencyFor("IN") != plans.INR || f.svc.CurrencyFor("") != plans.INR {
		t.Fatal("with Paddle verified, the US must pay in dollars and India (or unknown) in rupees")
	}
	if f.svc.PaddleClientToken() != testClientToken {
		t.Fatalf("client token = %q", f.svc.PaddleClientToken())
	}
	for i, plan := range plans.Paid() {
		if _, err := f.pool.Exec(t.Context(), `DELETE FROM go_billing_subscriptions WHERE organization_id = $1`, f.org); err != nil {
			t.Fatal(err)
		}
		checkout, err := f.svc.CheckoutPlan(t.Context(), f.org, plan, plans.USD)
		if err != nil {
			t.Fatalf("CheckoutPlan(%s, USD) = %v", plan, err)
		}
		if checkout.Provider != providerPaddle || checkout.ClientToken != testClientToken || !strings.HasPrefix(checkout.TransactionID, "txn_") || checkout.SubscriptionID != "" {
			t.Fatalf("checkout = %+v, want a Paddle transaction", checkout)
		}
		if got := fake.transactions[i]; got != paddlePrices[plan] {
			t.Fatalf("Paddle price = %s, want %s", got, paddlePrices[plan])
		}
		if got := fake.customData[i][orgNote]; got != f.org {
			t.Fatalf("custom data = %v, want the organization", fake.customData[i])
		}
		if provider, currency, status := f.storedProvider(t); provider != providerPaddle || currency != plans.USD || status != "created" {
			t.Fatalf("stored %s %s %s, want an unpaid Paddle checkout in USD", provider, currency, status)
		}
	}
	if n := f.calls.Load(); n != 0 {
		t.Fatalf("Razorpay got %d subscriptions for dollar checkouts", n)
	}
}

// A dollar price must never show unless checkout can charge exactly it.
// Every failure leaves everyone on rupees and creates nothing payable.
func TestEnablePaddleFailsClosed(t *testing.T) {
	for name, tc := range map[string]struct {
		prices   map[string]string
		override func(*paddle.Price)
		down     bool
	}{
		"a pack has no price":            {prices: map[string]string{PlanBasic: "pri_basic", PlanPro: "pri_pro", plans.Business: "pri_business", "credits_5000": "pri_c5", "credits_15000": "pri_c15"}},
		"a plan has no price":            {prices: map[string]string{PlanBasic: "pri_basic", plans.Business: "pri_business", "credits_5000": "pri_c5", "credits_15000": "pri_c15", plans.SiteAddOnPackID: "pri_site", plans.RifzaPackID: "pri_rifza"}},
		"the GrowMy add-on has no price": {prices: map[string]string{PlanBasic: "pri_basic", PlanPro: "pri_pro", plans.Business: "pri_business", "credits_5000": "pri_c5", "credits_15000": "pri_c15", plans.SiteAddOnPackID: "pri_site"}},
		"a price has the wrong amount": {override: func(p *paddle.Price) {
			if p.ID == "pri_pro" {
				p.UnitPrice.Amount = "3800"
			}
		}},
		"tax is inside the price": {override: func(p *paddle.Price) { p.TaxMode = "internal" }},
		"a plan bills yearly": {override: func(p *paddle.Price) {
			if p.BillingCycle != nil {
				p.BillingCycle.Interval = "year"
			}
		}},
		"a pack bills monthly": {override: func(p *paddle.Price) {
			if p.ID == "pri_c5" {
				p.BillingCycle = &paddle.BillingCycle{Interval: "month", Frequency: 1}
			}
		}},
		"a price is in euros": {override: func(p *paddle.Price) { p.UnitPrice.CurrencyCode = "EUR" }},
		"a price is archived": {override: func(p *paddle.Price) { p.Status = "archived" }},
		"Paddle is down":      {down: true},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t.Context(), t)
			f.sellTiers()
			fake, client := newFakePaddle(t)
			fake.priceOverride = tc.override
			if tc.down {
				fake.failWith.Store(http.StatusInternalServerError)
			}
			f.svc.SetPaddle(client, testClientToken, testPaddleSecret, cmpOr(tc.prices, paddlePrices))
			if err := f.svc.EnablePaddle(t.Context()); err == nil {
				t.Fatal("EnablePaddle() succeeded, want an error")
			}
			fake.failWith.Store(0)
			if f.svc.SellsInUSD() || f.svc.CurrencyFor("US") != plans.INR || f.svc.PaddleClientToken() != "" {
				t.Fatal("dollar billing switched on after a failed check")
			}
			if _, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.USD); !errors.Is(err, ErrPlanUnavailable) {
				t.Fatalf("dollar checkout = %v, want ErrPlanUnavailable", err)
			}
			if _, err := f.svc.CheckoutTopUp(t.Context(), f.org, "credits_5000", plans.USD); !errors.Is(err, errTopUpUnavailable) {
				t.Fatalf("dollar pack = %v, want errTopUpUnavailable", err)
			}
			if n := fake.count(); n != 0 {
				t.Fatalf("Paddle got %d transactions while dollars are off", n)
			}
		})
	}
}

func cmpOr(m, fallback map[string]string) map[string]string {
	if m == nil {
		return fallback
	}
	return m
}

// A price changed in the Paddle dashboard after start is caught at checkout.
func TestPaddleCheckoutRechecksThePrice(t *testing.T) {
	f := newFixture(t.Context(), t)
	fake := f.withPaddle(t, true)
	fake.priceOverride = func(p *paddle.Price) { p.UnitPrice.Amount = "100" }
	if _, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.USD); !errors.Is(err, ErrPlanUnavailable) {
		t.Fatalf("checkout on a changed price = %v, want ErrPlanUnavailable", err)
	}
	if n := fake.count(); n != 0 {
		t.Fatalf("Paddle got %d transactions on a changed price", n)
	}
}

func TestDoubleClickedPaddleCheckoutCreatesOneTransaction(t *testing.T) {
	f := newFixture(t.Context(), t)
	fake := f.withPaddle(t, true)
	var wg sync.WaitGroup
	ids := make([]string, 5)
	for i := range ids {
		wg.Go(func() {
			checkout, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanBasic, plans.USD)
			if err != nil {
				t.Errorf("checkout %d: %v", i, err)
			}
			ids[i] = checkout.TransactionID
		})
	}
	wg.Wait()
	if n := fake.count(); n != 1 {
		t.Fatalf("Paddle created %d transactions for one double click, want 1", n)
	}
	if ids[0] == "" || slices.ContainsFunc(ids, func(id string) bool { return id != ids[0] }) {
		t.Fatalf("checkouts got %v, want one transaction", ids)
	}
}

// A checkout abandoned in one currency or plan, then retried in another (a
// VPN turned on), must not leave two payable checkouts.
func TestSwitchingCheckoutDropsTheUnpaidOne(t *testing.T) {
	f := newFixture(t.Context(), t)
	fake := f.withPaddle(t, true)
	inr, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.INR)
	if err != nil {
		t.Fatal(err)
	}
	usd, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.USD)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.cancels) != 1 || !strings.Contains(f.cancels[0].Path, inr.SubscriptionID) || f.cancels[0].AtCycleEnd {
		t.Fatalf("Razorpay cancels = %+v, want the unpaid rupee subscription cancelled now", f.cancels)
	}
	business, err := f.svc.CheckoutPlan(t.Context(), f.org, plans.Business, plans.USD)
	if err != nil || business.TransactionID == usd.TransactionID {
		t.Fatalf("another plan = %+v, %v; want a new transaction", business, err)
	}
	if _, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.INR); err != nil {
		t.Fatal(err)
	}
	if want := []string{usd.TransactionID, business.TransactionID}; !slices.Equal(fake.cancelledTxns, want) {
		t.Fatalf("Paddle transaction cancels = %v, want %v", fake.cancelledTxns, want)
	}
}

func TestPaddlePaymentGrantsAMonthOfCreditsOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	checkout, err := f.svc.CheckoutPlan(t.Context(), f.org, PlanPro, plans.USD)
	if err != nil {
		t.Fatal(err)
	}
	paid := f.paddleTransaction(checkout.TransactionID, "sub_pro", "pri_pro", "api", 3900, true, t1)
	if got := f.deliverPaddle(t, paid); got != WebhookProcessed {
		t.Fatalf("first payment = %s, want processed", got)
	}
	status, err := f.svc.Status(t.Context(), f.org)
	if err != nil || status.Plan != PlanPro || status.Status != "active" || status.Currency != plans.USD || status.CurrentPeriodEnd == nil {
		t.Fatalf("status = %+v, %v; want Pro active in USD", status, err)
	}
	if got := f.balance(t); got != 10000 {
		t.Fatalf("balance = %d, want Pro's 10,000 monthly credits", got)
	}
	// The same delivery, and the same transaction in another event, grant
	// nothing more.
	if got := f.deliverPaddle(t, paid); got != WebhookDuplicate {
		t.Fatalf("redelivery = %s, want duplicate", got)
	}
	if got := f.deliverPaddle(t, f.paddleTransaction(checkout.TransactionID, "sub_pro", "pri_pro", "api", 3900, true, t2)); got != WebhookDuplicate {
		t.Fatalf("same transaction in another event = %s, want duplicate", got)
	}
	if got := f.balance(t); got != 10000 {
		t.Fatalf("balance after redelivery = %d, want 10,000", got)
	}
	// subscription.created arrives late; the state stays Pro.
	f.deliverPaddle(t, f.paddleSubscription("subscription.created", "sub_pro", "active", "pri_pro", false, t0))
	f.assertStatus(t.Context(), t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: new(t2.AddDate(0, 1, 0))})

	// A renewal carries no custom data; the stored subscription names the
	// workspace. It resets the plan credits to one month.
	renewal := f.paddleTransaction("txn_renewal_"+f.org, "sub_pro", "pri_pro", "subscription_recurring", 3900, false, t0.AddDate(0, 1, 0))
	if got := f.deliverPaddle(t, renewal); got != WebhookProcessed {
		t.Fatalf("renewal = %s", got)
	}
	if got := f.balance(t); got != 10000 {
		t.Fatalf("balance after renewal = %d, want 10,000", got)
	}
	// A proration charge is not a month of the plan.
	if got := f.deliverPaddle(t, f.paddleTransaction("txn_prorate_"+f.org, "sub_pro", "pri_pro", "subscription_update", 1200, true, t2)); got != WebhookIgnored {
		t.Fatalf("proration = %s, want ignored", got)
	}
	ledger := f.ledger(t)
	if len(ledger) != 2 || ledger[checkout.TransactionID] != (ledgerRow{Kind: "subscription", Item: PlanPro, Currency: plans.USD, Source: sourcePaddle, Amount: 3900}) {
		t.Fatalf("ledger = %+v, want both $39.00 charges before tax", ledger)
	}
	// Paddle invoices these itself: no Uplumo receipt, no receipt number used.
	if receipts, err := f.svc.Payments(t.Context(), f.org); err != nil || len(receipts) != 0 {
		t.Fatalf("receipts = %+v, %v; want none for Paddle payments", receipts, err)
	}
	if _, err := f.svc.Receipt(t.Context(), f.org, checkout.TransactionID); !errors.Is(err, errReceiptNotFound) {
		t.Fatalf("Paddle receipt = %v, want not found", err)
	}
	var numbered int
	if err := f.pool.QueryRow(t.Context(), `SELECT count(receipt_no) FROM go_billing_payments WHERE organization_id = $1`, f.org).Scan(&numbered); err != nil || numbered != 0 {
		t.Fatalf("%d Paddle payments took a receipt number, %v", numbered, err)
	}
}

func TestPaddleSubscriptionEventsKeepTheStateCurrent(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	end := t1.AddDate(0, 1, 0)
	f.deliverPaddle(t, f.paddleSubscription("subscription.created", "sub_a", "active", "pri_business", false, t1))
	f.assertStatus(t.Context(), t, Status{Plan: plans.Business, Status: "active", CurrentPeriodEnd: &end})

	end = t2.AddDate(0, 1, 0)
	f.deliverPaddle(t, f.paddleSubscription("subscription.updated", "sub_a", "active", "pri_business", true, t2))
	f.assertStatus(t.Context(), t, Status{Plan: plans.Business, Status: "active", CancelAtPeriodEnd: true, CurrentPeriodEnd: &end})

	// An older event delivered late changes nothing.
	f.deliverPaddle(t, f.paddleSubscription("subscription.past_due", "sub_a", "past_due", "pri_business", false, t0))
	f.assertStatus(t.Context(), t, Status{Plan: plans.Business, Status: "active", CancelAtPeriodEnd: true, CurrentPeriodEnd: &end})

	later := t2.Add(time.Hour)
	laterEnd := later.AddDate(0, 1, 0)
	f.deliverPaddle(t, f.paddleSubscription("subscription.past_due", "sub_a", "past_due", "pri_business", false, later))
	f.assertStatus(t.Context(), t, Status{Plan: plans.Business, Status: "pending", CurrentPeriodEnd: &laterEnd})

	gone := later.Add(time.Hour)
	f.deliverPaddle(t, f.paddleSubscription("subscription.canceled", "sub_a", "canceled", "pri_business", false, gone))
	if status, err := f.svc.Status(t.Context(), f.org); err != nil || status.Plan != PlanFree || status.Status != "cancelled" {
		t.Fatalf("after cancel = %+v, %v; want free", status, err)
	}
	if got := f.balance(t); got != 0 {
		t.Fatalf("subscription events granted %d credits; only payments grant", got)
	}
}

func TestPaddleWebhookRefusesUnknownPricesAndBadSignatures(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	body := f.paddleTransaction("txn_x_"+f.org, "sub_x", "pri_pro", "api", 3900, true, t1)
	for name, header := range map[string]string{
		"wrong secret": paddle.Sign(body, "another-secret", time.Now()),
		"too old":      paddle.Sign(body, testPaddleSecret, time.Now().Add(-time.Hour)),
		"missing":      "",
	} {
		if _, err := f.svc.HandlePaddleWebhook(t.Context(), body, header); !errors.Is(err, ErrInvalidSignature) {
			t.Errorf("%s: err = %v, want ErrInvalidSignature", name, err)
		}
	}
	unknown := f.paddleTransaction("txn_y_"+f.org, "sub_y", "pri_unknown", "api", 3900, true, t1)
	if _, err := f.svc.HandlePaddleWebhook(t.Context(), unknown, paddle.Sign(unknown, testPaddleSecret, time.Now())); !errors.Is(err, ErrUnknownPlan) {
		t.Errorf("unknown price: err = %v, want ErrUnknownPlan", err)
	}
	if got := f.balance(t); got != 0 {
		t.Fatalf("refused webhooks granted %d credits", got)
	}
}

func TestCancelPaddleSubscription(t *testing.T) {
	for _, tc := range []struct {
		name, paddleStatus, want string
		atPeriodEnd              bool
	}{
		{"active runs to the end of the paid month", "active", "sub_c next_billing_period", true},
		{"a failing charge ends now", "past_due", "sub_c immediately", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t.Context(), t)
			fake := f.withPaddle(t, true)
			f.deliverPaddle(t, f.paddleSubscription("subscription.created", "sub_c", tc.paddleStatus, "pri_pro", false, t1))
			status, err := f.svc.Cancel(t.Context(), f.org)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(fake.cancels, []string{tc.want}) {
				t.Fatalf("Paddle cancels = %v, want %s", fake.cancels, tc.want)
			}
			if status.CancelAtPeriodEnd != tc.atPeriodEnd || (status.Plan == PlanPro) != tc.atPeriodEnd {
				t.Fatalf("status after cancel = %+v", status)
			}
			if f.calls.Load() != 0 || len(f.cancels) != 0 {
				t.Fatal("a Paddle subscription was cancelled at Razorpay")
			}
		})
	}
}

// A second subscription paid for the same workspace (an old checkout paid in
// another tab) is cancelled now and refunded, and earns nothing.
func TestSecondPaddleSubscriptionIsCancelledAndRefunded(t *testing.T) {
	f := newFixture(t.Context(), t)
	fake := f.withPaddle(t, true)
	f.deliverPaddle(t, f.paddleTransaction("txn_first_"+f.org, "sub_first", "pri_pro", "api", 3900, true, t1))
	second := f.paddleTransaction("txn_second_"+f.org, "sub_second", "pri_basic", "api", 1500, true, t2)
	if got := f.deliverPaddle(t, second); got != WebhookProcessed {
		t.Fatalf("second subscription = %s", got)
	}
	if !slices.Equal(fake.cancels, []string{"sub_second immediately"}) || !slices.Equal(fake.refunds, []string{"txn_second_" + f.org}) {
		t.Fatalf("cancels %v refunds %v, want the second cancelled and refunded", fake.cancels, fake.refunds)
	}
	if got := f.deliverPaddle(t, second); got != WebhookDuplicate {
		t.Fatalf("redelivery = %s, want duplicate", got)
	}
	f.deliverPaddle(t, f.paddleSubscription("subscription.updated", "sub_second", "active", "pri_basic", false, t2.Add(time.Second)))
	if len(fake.cancels) != 1 || len(fake.refunds) != 1 {
		t.Fatalf("later events cancelled or refunded again: %v %v", fake.cancels, fake.refunds)
	}
	f.assertStatus(t.Context(), t, Status{Plan: PlanPro, Status: "active", CurrentPeriodEnd: new(t1.AddDate(0, 1, 0))})
	if got := f.balance(t); got != 10000 {
		t.Fatalf("balance = %d, want only the first plan's credits", got)
	}
}

func TestPaddlePackIsGrantedOnceAtItsPrice(t *testing.T) {
	ctx := t.Context()
	f := newFixture(ctx, t)
	fake := f.withPaddle(t, true)
	f.deliverPaddle(t, f.paddleSubscription("subscription.created", "sub_p", "active", "pri_pro", false, t1))

	order, err := f.svc.CheckoutTopUp(ctx, f.org, "credits_5000", plans.USD)
	if err != nil || order.Provider != providerPaddle || order.TransactionID == "" || order.ClientToken != testClientToken || order.OrderID != "" || order.Amount != 1900 || order.Credits != 5000 {
		t.Fatalf("pack order = %+v, %v; want a $19.00 Paddle transaction for 5,000 credits", order, err)
	}
	if again, err := f.svc.CheckoutTopUp(ctx, f.org, "credits_5000", plans.USD); err != nil || again.TransactionID != order.TransactionID || fake.count() != 1 {
		t.Fatalf("second click = %+v, %v with %d transactions; want the same one", again, err, fake.count())
	}
	if fake.transactions[0] != "pri_c5" || fake.customData[0][orgNote] != f.org {
		t.Fatalf("transaction %v %v", fake.transactions, fake.customData)
	}
	// A rupee pack after it is another order; the dollar one is released.
	inr, err := f.svc.CheckoutTopUp(ctx, f.org, "credits_5000", plans.INR)
	if err != nil || inr.Provider != providerRazorpay || inr.OrderID == "" || inr.Amount != 149900 {
		t.Fatalf("rupee pack = %+v, %v", inr, err)
	}
	// Less than the price paid is refused; the released order still grants
	// what was paid on it.
	short := f.paddleTransaction(order.TransactionID, "", "pri_c5", "api", 1800, true, t2)
	if _, err := f.svc.HandlePaddleWebhook(ctx, short, paddle.Sign(short, testPaddleSecret, time.Now())); !errors.Is(err, ErrInvalidEvent) {
		t.Fatalf("short payment = %v, want ErrInvalidEvent", err)
	}
	paid := f.paddleTransaction(order.TransactionID, "", "pri_c5", "api", 1900, true, t2)
	if got := f.deliverPaddle(t, paid); got != WebhookProcessed {
		t.Fatalf("pack payment = %s", got)
	}
	if got := f.deliverPaddle(t, f.paddleTransaction(order.TransactionID, "", "pri_c5", "api", 1900, true, t2)); got != WebhookDuplicate {
		t.Fatalf("pack redelivery = %s, want duplicate", got)
	}
	if got := f.balance(t); got != 5000 {
		t.Fatalf("balance = %d, want the pack's 5,000 credits once", got)
	}
	if row := f.ledger(t)[order.TransactionID]; row.Source != sourcePaddle || row.Amount != 1900 || row.Kind != "topup" {
		t.Fatalf("ledger row = %+v", row)
	}
}

func TestPaddleRefundIsRecordedOnce(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	refund := func(id, status string, amount int64) []byte {
		return paddleEvent("adjustment.updated", t2, map[string]any{"id": id, "action": "refund", "status": status, "transaction_id": "txn_r_" + f.org,
			"totals": map[string]any{"subtotal": fmt.Sprint(amount), "total": fmt.Sprint(amount), "currency_code": "USD"}})
	}
	// A refund delivered before its payment is refused so Paddle sends it
	// again, and counts once the payment is in.
	early := refund("adj_0_"+f.org, "approved", 500)
	if _, err := f.svc.HandlePaddleWebhook(t.Context(), early, paddle.Sign(early, testPaddleSecret, time.Now())); !errors.Is(err, errRefundBeforePayment) {
		t.Fatalf("refund before payment = %v, want errRefundBeforePayment", err)
	}
	f.deliverPaddle(t, f.paddleTransaction("txn_r_"+f.org, "sub_r", "pri_pro", "api", 3900, true, t1))
	if got := f.deliverPaddle(t, early); got != WebhookProcessed {
		t.Fatalf("redelivered early refund = %s", got)
	}
	if got := f.deliverPaddle(t, refund("adj_1_"+f.org, "pending_approval", 1000)); got != WebhookIgnored {
		t.Fatalf("pending refund = %s, want ignored", got)
	}
	approved := refund("adj_1_"+f.org, "approved", 1000)
	if got := f.deliverPaddle(t, approved); got != WebhookProcessed {
		t.Fatalf("approved refund = %s", got)
	}
	if got := f.deliverPaddle(t, approved); got != WebhookDuplicate {
		t.Fatalf("redelivered refund = %s, want duplicate", got)
	}
	// A second refund adds up, never beyond the payment.
	f.deliverPaddle(t, refund("adj_2_"+f.org, "approved", 5000))
	if row := f.ledger(t)["txn_r_"+f.org]; row.Refunded != 3900 {
		t.Fatalf("refunded = %d, want the whole $39.00", row.Refunded)
	}
}

// A chargeback takes the payment back like a refund; a dispute Paddle wins
// returns it. Each counts once, and a credit changes nothing.
func TestPaddleChargebackAndItsReversal(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	txn := "txn_cb_" + f.org
	f.deliverPaddle(t, f.paddleTransaction(txn, "sub_cb", "pri_pro", "api", 3900, true, t1))
	for i, step := range []struct {
		id, action, status string
		want               WebhookResult
		refunded           int64
	}{
		{"credit", "credit", "approved", WebhookIgnored, 0},
		{"warn", "chargeback_warning", "approved", WebhookProcessed, 3900},
		{"warnrev", "chargeback_warning_reverse", "approved", WebhookProcessed, 0},
		{"cb", "chargeback", "approved", WebhookProcessed, 3900},
		{"cb", "chargeback", "approved", WebhookDuplicate, 3900},
		{"cb", "chargeback", "reversed", WebhookIgnored, 3900},
		{"cbrev", "chargeback_reverse", "approved", WebhookProcessed, 0},
		{"cbrev", "chargeback_reverse", "approved", WebhookDuplicate, 0},
		// Delivered out of order: the reversal still cancels its chargeback.
		{"rev2", "chargeback_reverse", "approved", WebhookProcessed, 0},
		{"cb2", "chargeback", "approved", WebhookProcessed, 0},
		{"refund", "refund", "approved", WebhookProcessed, 3900},
	} {
		got := f.deliverPaddle(t, paddleEvent("adjustment.updated", t2, map[string]any{"id": "adj_" + step.id + "_" + f.org, "action": step.action, "status": step.status,
			"transaction_id": txn, "totals": map[string]any{"subtotal": "3900", "total": "3900", "currency_code": "USD"}}))
		if row := f.ledger(t)[txn]; got != step.want || row.Refunded != step.refunded {
			t.Fatalf("step %d (%s %s) = %s with %d refunded, want %s with %d", i, step.action, step.status, got, row.Refunded, step.want, step.refunded)
		}
	}
}

// Dollar subscriptions keep renewing and earning credits even when dollar
// sales are off at this start (Paddle was down during the check).
func TestPaddleRenewalAppliesWhileDollarSalesAreOff(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, false)
	if got := f.deliverPaddle(t, f.paddleTransaction("txn_o_"+f.org, "sub_o", "pri_pro", "subscription_recurring", 3900, true, t1)); got != WebhookProcessed {
		t.Fatalf("renewal = %s", got)
	}
	if got := f.balance(t); got != 10000 {
		t.Fatalf("balance = %d, want 10,000", got)
	}
}

// The customer pays the currency they were shown. When the server would
// bill another one, checkout stops before any provider is called.
func TestCheckoutHandlerRefusesACurrencyTheCustomerWasNotShown(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tc := range []struct {
		name, country, body string
		wantCode            int
		wantRazorpay        int32
		wantPaddle          int
	}{
		{"US visitor shown dollars", "US", `{"plan":"pro","currency":"USD"}`, http.StatusOK, 0, 1},
		{"US visitor shown rupees", "US", `{"plan":"pro","currency":"INR"}`, http.StatusConflict, 0, 0},
		{"US visitor on an old app", "US", `{"plan":"pro"}`, http.StatusConflict, 0, 0},
		{"Indian visitor shown rupees", "IN", `{"plan":"pro","currency":"INR"}`, http.StatusOK, 1, 0},
		{"Indian visitor shown dollars", "IN", `{"plan":"pro","currency":"USD"}`, http.StatusConflict, 0, 0},
		{"unknown country shown dollars", "", `{"plan":"pro","currency":"USD"}`, http.StatusConflict, 0, 0},
		{"a currency we do not sell", "US", `{"plan":"pro","currency":"EUR"}`, http.StatusConflict, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t.Context(), t)
			fake := f.withPaddle(t, true)
			ctx := auth.WithUser(context.Background(), auth.User{OrganizationID: f.org, Role: "owner"})
			req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/billing/checkout", strings.NewReader(tc.body))
			rec := httptest.NewRecorder()
			checkoutHandler(logger, f.svc, func(*http.Request) string { return tc.country }).ServeHTTP(rec, req)
			if rec.Code != tc.wantCode {
				t.Fatalf("status %d body %s, want %d", rec.Code, rec.Body.String(), tc.wantCode)
			}
			if tc.wantCode == http.StatusConflict && !strings.Contains(rec.Body.String(), "currency_changed") {
				t.Fatalf("body %s, want currency_changed", rec.Body.String())
			}
			if n := f.calls.Load(); n != tc.wantRazorpay {
				t.Fatalf("Razorpay created %d subscriptions, want %d", n, tc.wantRazorpay)
			}
			if n := fake.count(); n != tc.wantPaddle {
				t.Fatalf("Paddle created %d transactions, want %d", n, tc.wantPaddle)
			}
		})
	}
}

func TestPaddleWebhookRoute(t *testing.T) {
	f := newFixture(t.Context(), t)
	f.withPaddle(t, true)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	post := func(svc *Service, body []byte, signature string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/paddle", strings.NewReader(string(body)))
		req.Header.Set("Paddle-Signature", signature)
		rec := httptest.NewRecorder()
		paddleWebhookHandler(logger, svc).ServeHTTP(rec, req)
		return rec
	}
	body := f.paddleTransaction("txn_route_"+f.org, "sub_route", "pri_pro", "api", 3900, true, t1)
	if rec := post(f.svc, body, paddle.Sign(body, testPaddleSecret, time.Now())); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "processed") {
		t.Fatalf("signed webhook = %d %s", rec.Code, rec.Body.String())
	}
	if rec := post(f.svc, body, paddle.Sign(body, "wrong", time.Now())); rec.Code != http.StatusUnauthorized {
		t.Fatalf("badly signed webhook = %d", rec.Code)
	}
	if rec := post(NewReadOnlyService(f.pool), body, paddle.Sign(body, testPaddleSecret, time.Now())); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("webhook without Paddle = %d", rec.Code)
	}
}
