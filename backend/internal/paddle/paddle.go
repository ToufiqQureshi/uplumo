// Package paddle is the only place that speaks Paddle Billing's REST API and
// webhook format. Paddle sells to customers outside India, in US dollars, as
// the merchant of record.
package paddle

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// BaseURL is Paddle's live API.
const BaseURL = "https://api.paddle.com"

const (
	// requestTimeout bounds every API call, including reading the response.
	requestTimeout = 10 * time.Second
	// maxResponseBody bounds what is read from Paddle; a transaction with
	// one item is a few kilobytes.
	maxResponseBody = 1 << 20
	// signatureTolerance is how old a webhook signature may be. Paddle signs
	// every attempt afresh, and a replay inside the window is caught by the
	// event id.
	signatureTolerance = 5 * time.Minute
)

// Client calls the Paddle API with a server-side API key.
type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewClient returns a Client for the API at baseURL (BaseURL in production).
func NewClient(baseURL, apiKey string) *Client {
	return &Client{baseURL: strings.TrimRight(baseURL, "/"), apiKey: apiKey, http: &http.Client{Timeout: requestTimeout}}
}

// APIError is a non-2xx answer from the API.
type APIError struct {
	StatusCode int
	Code       string
	Detail     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("paddle: HTTP %d %s: %s", e.StatusCode, e.Code, e.Detail)
}

// CustomData is the key-value data stored on a transaction; Paddle copies a
// transaction's custom data to the subscription it creates.
type CustomData map[string]any

// String returns the string value of key, or "".
func (d CustomData) String(key string) string {
	s, _ := d[key].(string)
	return s
}

// Money is an amount in the currency's minor units (cents), as Paddle sends
// it: a decimal string.
type Money struct {
	Amount       string `json:"amount"`
	CurrencyCode string `json:"currency_code"`
}

// BillingCycle is how often a recurring price bills.
type BillingCycle struct {
	Interval  string `json:"interval"`
	Frequency int    `json:"frequency"`
}

// Price is the part of a Paddle price the app checks.
type Price struct {
	ID        string `json:"id"`
	Status    string `json:"status"`
	TaxMode   string `json:"tax_mode"`
	UnitPrice Money  `json:"unit_price"`
	// BillingCycle is nil for a one-time price.
	BillingCycle *BillingCycle `json:"billing_cycle"`
}

// Item is one line of a transaction or subscription.
type Item struct {
	Price    Price `json:"price"`
	Quantity int   `json:"quantity"`
}

// Period is a billing period.
type Period struct {
	StartsAt time.Time `json:"starts_at"`
	EndsAt   time.Time `json:"ends_at"`
}

// Totals are a transaction's or adjustment's amounts in minor units.
// Subtotal is before tax; Total adds the tax.
type Totals struct {
	Subtotal     string `json:"subtotal"`
	Total        string `json:"total"`
	CurrencyCode string `json:"currency_code"`
}

// Transaction is the part of a Paddle transaction the app uses.
type Transaction struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// Origin is "api" for a checkout this server created and
	// "subscription_recurring" for a renewal.
	Origin         string     `json:"origin"`
	SubscriptionID string     `json:"subscription_id"`
	CurrencyCode   string     `json:"currency_code"`
	CustomData     CustomData `json:"custom_data"`
	Items          []Item     `json:"items"`
	Details        struct {
		Totals Totals `json:"totals"`
	} `json:"details"`
	BillingPeriod *Period   `json:"billing_period"`
	BilledAt      time.Time `json:"billed_at"`
	CreatedAt     time.Time `json:"created_at"`
}

// Subscription is the part of a Paddle subscription the app uses.
type Subscription struct {
	ID           string     `json:"id"`
	Status       string     `json:"status"`
	CurrencyCode string     `json:"currency_code"`
	CustomData   CustomData `json:"custom_data"`
	Items        []Item     `json:"items"`
	// CurrentBillingPeriod is nil while the subscription is not billing.
	CurrentBillingPeriod *Period `json:"current_billing_period"`
	// ScheduledChange is set when, for example, a cancellation waits for the
	// end of the billing period.
	ScheduledChange *struct {
		Action      string    `json:"action"`
		EffectiveAt time.Time `json:"effective_at"`
	} `json:"scheduled_change"`
	// TransactionID is the transaction that created the subscription. Only
	// subscription.created events carry it.
	TransactionID string `json:"transaction_id"`
}

// CancelScheduled reports whether the subscription ends at the end of its
// billing period.
func (s Subscription) CancelScheduled() bool {
	return s.ScheduledChange != nil && s.ScheduledChange.Action == "cancel"
}

// Adjustment is the part of a Paddle adjustment (a refund or credit) the app
// records.
type Adjustment struct {
	ID            string `json:"id"`
	Action        string `json:"action"`
	Status        string `json:"status"`
	TransactionID string `json:"transaction_id"`
	Totals        Totals `json:"totals"`
}

// Event is a webhook delivery. Data is the entity named by EventType.
type Event struct {
	EventID    string          `json:"event_id"`
	EventType  string          `json:"event_type"`
	OccurredAt time.Time       `json:"occurred_at"`
	Data       json.RawMessage `json:"data"`
}

// GetPrice reads price id.
func (c *Client) GetPrice(ctx context.Context, id string) (Price, error) {
	var price Price
	if err := c.call(ctx, http.MethodGet, "/prices/"+url.PathEscape(id), nil, &price); err != nil {
		return Price{}, fmt.Errorf("get price %s: %w", id, err)
	}
	if price.ID != id {
		return Price{}, fmt.Errorf("get price %s: response is for %q", id, price.ID)
	}
	return price, nil
}

// CreateTransaction creates a transaction for one unit of priceID, billed in
// currency, for the browser to pay in Paddle Checkout. Without a currency
// Paddle would convert to the buyer's local one. customData comes back in the
// transaction's and its subscription's webhooks.
func (c *Client) CreateTransaction(ctx context.Context, priceID, currency string, customData map[string]string) (Transaction, error) {
	body := map[string]any{
		"items":         []map[string]any{{"price_id": priceID, "quantity": 1}},
		"currency_code": currency,
		"custom_data":   customData,
	}
	var txn Transaction
	if err := c.call(ctx, http.MethodPost, "/transactions", body, &txn); err != nil {
		return Transaction{}, fmt.Errorf("create transaction: %w", err)
	}
	if txn.ID == "" {
		return Transaction{}, errors.New("create transaction: response has no transaction id")
	}
	return txn, nil
}

// CancelTransaction cancels an unpaid transaction so it can no longer be paid.
func (c *Client) CancelTransaction(ctx context.Context, id string) error {
	var txn Transaction
	if err := c.call(ctx, http.MethodPatch, "/transactions/"+url.PathEscape(id), map[string]string{"status": "canceled"}, &txn); err != nil {
		return fmt.Errorf("cancel transaction %s: %w", id, err)
	}
	return nil
}

// CancelSubscription cancels subscription id. With atPeriodEnd the customer
// keeps the plan until the paid period ends and is not charged again;
// without it the subscription ends now.
func (c *Client) CancelSubscription(ctx context.Context, id string, atPeriodEnd bool) (Subscription, error) {
	effective := "immediately"
	if atPeriodEnd {
		effective = "next_billing_period"
	}
	var sub Subscription
	if err := c.call(ctx, http.MethodPost, "/subscriptions/"+url.PathEscape(id)+"/cancel", map[string]string{"effective_from": effective}, &sub); err != nil {
		return Subscription{}, fmt.Errorf("cancel subscription %s: %w", id, err)
	}
	if sub.ID != id {
		return Subscription{}, fmt.Errorf("cancel subscription %s: response is for %q", id, sub.ID)
	}
	return sub, nil
}

// GetSubscription reads subscription id.
func (c *Client) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	var sub Subscription
	if err := c.call(ctx, http.MethodGet, "/subscriptions/"+url.PathEscape(id), nil, &sub); err != nil {
		return Subscription{}, fmt.Errorf("get subscription %s: %w", id, err)
	}
	if sub.ID != id {
		return Subscription{}, fmt.Errorf("get subscription %s: response is for %q", id, sub.ID)
	}
	return sub, nil
}

// RefundTransaction asks Paddle to refund all of a completed transaction.
func (c *Client) RefundTransaction(ctx context.Context, id, reason string) error {
	body := map[string]string{"action": "refund", "type": "full", "transaction_id": id, "reason": reason}
	var adjustment Adjustment
	if err := c.call(ctx, http.MethodPost, "/adjustments", body, &adjustment); err != nil {
		return fmt.Errorf("refund transaction %s: %w", id, err)
	}
	return nil
}

// call sends body (if any) as JSON and decodes the data of a 2xx answer into
// dst, or returns an *APIError for any other status.
func (c *Client) call(ctx context.Context, method, path string, body, dst any) (err error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Paddle-Version", "1")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("send request: %w", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close response: %w", closeErr))
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := &APIError{StatusCode: resp.StatusCode, Detail: http.StatusText(resp.StatusCode)}
		var answer struct {
			Error struct {
				Code   string `json:"code"`
				Detail string `json:"detail"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &answer) == nil && answer.Error.Code != "" {
			apiErr.Code, apiErr.Detail = answer.Error.Code, answer.Error.Detail
		}
		return apiErr
	}
	var answer struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	if err := json.Unmarshal(answer.Data, dst); err != nil {
		return fmt.Errorf("decode response data: %w", err)
	}
	return nil
}

// Amount parses a Paddle amount in minor units, such as "1900".
func Amount(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid amount %q", s)
	}
	return n, nil
}

// ValidSignature reports whether header, the Paddle-Signature header
// ("ts=<unix seconds>;h1=<hex>"), signs body under secret and is at most
// signatureTolerance away from now. The signed payload is "<ts>:<body>",
// HMAC-SHA256. While a secret is being rotated the header may carry several
// h1 values; any match is enough. The comparison is constant-time.
func ValidSignature(body []byte, header, secret string, now time.Time) bool {
	var ts string
	var signatures [][]byte
	for part := range strings.SplitSeq(header, ";") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "ts":
			ts = value
		case "h1":
			if sig, err := hex.DecodeString(value); err == nil {
				signatures = append(signatures, sig)
			}
		}
	}
	seconds, err := strconv.ParseInt(ts, 10, 64)
	if err != nil || len(signatures) == 0 || secret == "" {
		return false
	}
	if age := now.Sub(time.Unix(seconds, 0)); age > signatureTolerance || age < -signatureTolerance {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + ":"))
	mac.Write(body)
	want := mac.Sum(nil)
	for _, sig := range signatures {
		if hmac.Equal(sig, want) {
			return true
		}
	}
	return false
}

// Sign returns a Paddle-Signature header for body at ts under secret, as
// Paddle builds it. Tests use it to deliver signed webhooks.
func Sign(body []byte, secret string, ts time.Time) string {
	seconds := strconv.FormatInt(ts.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(seconds + ":"))
	mac.Write(body)
	return "ts=" + seconds + ";h1=" + hex.EncodeToString(mac.Sum(nil))
}
