package paddle

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestValidSignature(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	body := []byte(`{"event_id":"evt_1","event_type":"transaction.completed"}`)
	good := Sign(body, "secret", now)
	other := Sign(body, "old-secret", now)
	for _, tc := range []struct {
		name, header string
		body         []byte
		at           time.Time
		want         bool
	}{
		{"signed now", good, body, now, true},
		{"four minutes late", good, body, now.Add(4 * time.Minute), true},
		{"six minutes late", good, body, now.Add(6 * time.Minute), false},
		{"from the future", Sign(body, "secret", now.Add(10*time.Minute)), body, now, false},
		{"body changed", good, []byte(strings.Replace(string(body), "evt_1", "evt_2", 1)), now, false},
		{"wrong secret", other, body, now, false},
		{"one of two signatures matches (rotation)", other + ";" + strings.Split(good, ";")[1], body, now, true},
		{"no signature", "ts=" + strings.TrimPrefix(strings.Split(good, ";")[0], "ts="), body, now, false},
		{"no timestamp", strings.Split(good, ";")[1], body, now, false},
		{"garbage", "ts=abc;h1=zz", body, now, false},
		{"empty", "", body, now, false},
		{"unicode body", Sign([]byte(`{"name":"Śrī ✓"}`), "secret", now), []byte(`{"name":"Śrī ✓"}`), now, true},
	} {
		if got := ValidSignature(tc.body, tc.header, "secret", tc.at); got != tc.want {
			t.Errorf("%s: ValidSignature() = %v, want %v", tc.name, got, tc.want)
		}
	}
	if ValidSignature(body, good, "", now) {
		t.Error("an empty secret accepted a signature")
	}
}

func TestAmount(t *testing.T) {
	for in, want := range map[string]int64{"0": 0, "1900": 1900, "9223372036854775807": 1<<63 - 1} {
		if got, err := Amount(in); err != nil || got != want {
			t.Errorf("Amount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "19.00", "-1", "1e3", "9223372036854775808"} {
		if _, err := Amount(in); err == nil {
			t.Errorf("Amount(%q) succeeded, want an error", in)
		}
	}
}

func TestClientSendsTheKeyAndReadsData(t *testing.T) {
	var got *http.Request
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		if r.Body != nil {
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &body)
		}
		_, _ = io.WriteString(w, `{"data":{"id":"txn_1","status":"draft","custom_data":{"organization_id":"org_1"}},"meta":{}}`)
	}))
	defer srv.Close()
	txn, err := NewClient(srv.URL+"/", "pdl_key").CreateTransaction(t.Context(), "pri_1", "USD", map[string]string{"organization_id": "org_1"})
	if err != nil || txn.ID != "txn_1" || txn.CustomData.String("organization_id") != "org_1" {
		t.Fatalf("CreateTransaction() = %+v, %v", txn, err)
	}
	if got.Method != http.MethodPost || got.URL.Path != "/transactions" || got.Header.Get("Authorization") != "Bearer pdl_key" || got.Header.Get("Paddle-Version") != "1" {
		t.Fatalf("request %s %s headers %v", got.Method, got.URL.Path, got.Header)
	}
	items, _ := body["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["price_id"] != "pri_1" || body["currency_code"] != "USD" {
		t.Fatalf("request body %v", body)
	}
}

func TestClientErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/prices/pri_missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":{"type":"request_error","code":"not_found","detail":"Entity not found"}}`)
		case "/prices/pri_other":
			_, _ = io.WriteString(w, `{"data":{"id":"pri_somebody_else"}}`)
		case "/prices/pri_slow":
			time.Sleep(200 * time.Millisecond)
		default:
			w.WriteHeader(http.StatusBadGateway)
			_, _ = io.WriteString(w, `<html>bad gateway</html>`)
		}
	}))
	defer srv.Close()
	client := NewClient(srv.URL, "pdl_key")

	_, err := client.GetPrice(t.Context(), "pri_missing")
	if apiErr, ok := errors.AsType[*APIError](err); !ok || apiErr.StatusCode != http.StatusNotFound || apiErr.Code != "not_found" {
		t.Errorf("missing price error = %v", err)
	}
	if _, err := client.GetPrice(t.Context(), "pri_other"); err == nil {
		t.Error("a price answer for another id was accepted")
	}
	if _, err := client.CancelSubscription(t.Context(), "sub_1", true); err == nil {
		t.Error("a non-JSON 502 was accepted")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := client.GetPrice(ctx, "pri_slow"); err == nil {
		t.Error("a request past its deadline succeeded")
	}
}
