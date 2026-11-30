package google

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type fakeTokenSource struct{ calls []string }

func (f *fakeTokenSource) AccessToken(_ context.Context, _, _, _, rejected string) (string, error) {
	f.calls = append(f.calls, rejected)
	if rejected != "" {
		return "fresh", nil
	}
	return "stale", nil
}

func TestAPIClientRefreshesOnceAfter401(t *testing.T) {
	tokens := &fakeTokenSource{}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") == "Bearer stale" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"value": "ok"})
	}))
	defer server.Close()
	client := &APIClient{Tokens: tokens, Client: server.Client()}
	var result struct {
		Value string `json:"value"`
	}
	if err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodGet, URL: server.URL, Response: &result, Retryable: true}); err != nil {
		t.Fatal(err)
	}
	if result.Value != "ok" || calls != 2 || len(tokens.calls) != 2 || tokens.calls[1] != "stale" {
		t.Fatalf("result=%+v, calls=%d, tokens=%v", result, calls, tokens.calls)
	}
}

func TestAPIClientStopsAfterSecond401(t *testing.T) {
	tokens := &fakeTokenSource{}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	client := &APIClient{Tokens: tokens, Client: server.Client()}
	var result any
	err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodGet, URL: server.URL, Response: &result, Retryable: true})
	if apiErr, ok := errors.AsType[APIError](err); !ok || apiErr.Status != http.StatusUnauthorized || calls != 2 {
		t.Fatalf("error=%v, calls=%d", err, calls)
	}
}

func TestAPIClientDoesNotRetryNonIdempotentRequest(t *testing.T) {
	serverCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		serverCalls++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()
	client := &APIClient{Tokens: &fakeTokenSource{}, Client: server.Client()}
	var result any
	err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodPost, URL: server.URL, Body: map[string]string{"x": "y"}, Response: &result})
	if _, ok := errors.AsType[APIError](err); !ok || serverCalls != 1 {
		t.Fatalf("error=%v, calls=%d", err, serverCalls)
	}
}

func TestAPIErrorExposesOnlyKnownReasonAndRetryDelay(t *testing.T) {
	for _, test := range []struct {
		name, body, retryAfter string
		status, wantRetry      int
		wantReason             string
	}{
		{name: "disabled service", body: `{"error":{"errors":[{"reason":"SERVICE_DISABLED"}]}}`, status: http.StatusForbidden, wantReason: "SERVICE_DISABLED"},
		{name: "disabled service in details", body: `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"SERVICE_DISABLED"}]}}`, status: http.StatusForbidden, wantReason: "SERVICE_DISABLED"},
		{name: "missing scope", body: `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"ACCESS_TOKEN_SCOPE_INSUFFICIENT"}]}}`, status: http.StatusForbidden, wantReason: "ACCESS_TOKEN_SCOPE_INSUFFICIENT"},
		{name: "rate limit sent as 403", body: `{"error":{"errors":[{"reason":"userRateLimitExceeded"}]}}`, status: http.StatusForbidden, wantReason: ReasonRateLimited},
		{name: "quota sent as 403 in details", body: `{"error":{"details":[{"reason":"RATE_LIMIT_EXCEEDED"}]}}`, status: http.StatusForbidden, wantReason: ReasonRateLimited},
		{name: "other reason stays hidden", body: `{"error":{"details":[{"reason":"SOMETHING_ELSE"}]}}`, status: http.StatusForbidden, wantReason: ""},
		{name: "quota retry", body: `{"error":{"message":"private provider text"}}`, retryAfter: "60", status: http.StatusTooManyRequests, wantRetry: 60},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if test.retryAfter != "" {
					w.Header().Set("Retry-After", test.retryAfter)
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.body))
			}))
			defer server.Close()
			client := &APIClient{Tokens: &fakeTokenSource{}, Client: server.Client()}
			var response any
			err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "ga4", Method: http.MethodGet, URL: server.URL, Response: &response})
			apiErr, ok := errors.AsType[APIError](err)
			if !ok || apiErr.Status != test.status || apiErr.Reason != test.wantReason || apiErr.RetryAfterSeconds != test.wantRetry {
				t.Fatalf("error = %#v, want status=%d reason=%q retry=%d", err, test.status, test.wantReason, test.wantRetry)
			}
		})
	}
}

type mockTokenSource struct {
	token string
	err   error
}

func (m *mockTokenSource) AccessToken(_ context.Context, _, _, _, _ string) (string, error) {
	if m.err != nil {
		return "", m.err
	}
	return m.token, nil
}

func TestCircuitBreakerIsPerUser(t *testing.T) {
	// Create an httptest.Server that:
	// - returns 500 for requests with user A's token
	// - returns 200 with valid response for user B's token
	userAToken := "token-user-a"
	userBToken := "token-user-b"

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		authHeader := r.Header.Get("Authorization")

		if authHeader == "Bearer "+userAToken {
			// User A always gets 500
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"error": map[string]interface{}{
					"message": "Internal Server Error",
				},
			})
			return
		}

		if authHeader == "Bearer "+userBToken {
			// User B always gets 200
			w.WriteHeader(http.StatusOK)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"result": "success",
			})
			return
		}

		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	tokenSource := &mockTokenSource{token: ""}
	client := &APIClient{
		Tokens: tokenSource,
		Client: server.Client(),
	}

	// Trip the breaker for user A with 5 failed calls (Retryable: false means no retries)
	tokenSource.token = userAToken
	for i := 0; i < 5; i++ {
		err := client.DoJSON(context.Background(), APIRequest{
			UserID:    "user-a",
			Provider:  "test",
			AccountID: "acc-a",
			Method:    http.MethodPost,
			URL:       server.URL + "/test",
			Body:      map[string]interface{}{},
			Response:  &map[string]interface{}{},
			Retryable: false, // Don't retry, so each call is exactly one request
		})
		if err == nil {
			t.Errorf("Expected error on call %d for user A, got nil", i+1)
		}
	}

	callsBeforeBlock := requestCount
	if callsBeforeBlock != 5 {
		t.Errorf("Expected 5 calls to server for user A, got %d", callsBeforeBlock)
	}

	// Now user A should be blocked (breaker open)
	err := client.DoJSON(context.Background(), APIRequest{
		UserID:    "user-a",
		Provider:  "test",
		AccountID: "acc-a",
		Method:    http.MethodPost,
		URL:       server.URL + "/test",
		Body:      map[string]interface{}{},
		Response:  &map[string]interface{}{},
		Retryable: false,
	})
	if err == nil || err.Error() != "google api temporarily unavailable" {
		t.Errorf("Expected 'google api temporarily unavailable' error for user A with open breaker, got: %v", err)
	}

	callsAfterBlock := requestCount
	if callsAfterBlock != callsBeforeBlock {
		t.Errorf("Expected no additional server calls after breaker opened for user A, but got %d (before: %d, after: %d)", callsAfterBlock-callsBeforeBlock, callsBeforeBlock, callsAfterBlock)
	}

	// User B should still succeed despite user A's breaker being open
	tokenSource.token = userBToken
	resp := map[string]interface{}{}
	err = client.DoJSON(context.Background(), APIRequest{
		UserID:    "user-b",
		Provider:  "test",
		AccountID: "acc-b",
		Method:    http.MethodPost,
		URL:       server.URL + "/test",
		Body:      map[string]interface{}{},
		Response:  &resp,
		Retryable: false,
	})
	if err != nil {
		t.Errorf("Expected user B to succeed, got error: %v", err)
	}

	if resp["result"] != "success" {
		t.Errorf("Expected user B response to have result=success, got: %v", resp)
	}

	callsForUserB := requestCount - callsAfterBlock
	if callsForUserB != 1 {
		t.Errorf("Expected 1 call for user B, got %d", callsForUserB)
	}

	// User A's breaker should still be open (another immediate rejection)
	err = client.DoJSON(context.Background(), APIRequest{
		UserID:    "user-a",
		Provider:  "test",
		AccountID: "acc-a",
		Method:    http.MethodPost,
		URL:       server.URL + "/test",
		Body:      map[string]interface{}{},
		Response:  &map[string]interface{}{},
		Retryable: false,
	})
	if err == nil || err.Error() != "google api temporarily unavailable" {
		t.Errorf("Expected user A still blocked after user B succeeded, got: %v", err)
	}

	finalRequestCount := requestCount
	if finalRequestCount != callsForUserB+callsAfterBlock {
		t.Errorf("Expected no additional server call for blocked user A, but requestCount changed from %d to %d", callsAfterBlock, finalRequestCount)
	}
}

func TestAPIClientPutHasNoBodyAndNoAnswerAndIsNotRetried(t *testing.T) {
	calls := 0
	status := http.StatusNoContent
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != http.MethodPut || r.ContentLength > 0 {
			t.Errorf("method=%s length=%d", r.Method, r.ContentLength)
		}
		w.WriteHeader(status)
	}))
	defer server.Close()
	client := &APIClient{Tokens: &fakeTokenSource{}, Client: server.Client()}
	if err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodPut, URL: server.URL}); err != nil || calls != 1 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	status, calls = http.StatusServiceUnavailable, 0
	err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodPut, URL: server.URL})
	if _, ok := errors.AsType[APIError](err); !ok || calls != 1 {
		t.Fatalf("err=%v calls=%d, a PUT must not be retried", err, calls)
	}
	// Every other method still has to say where the answer goes.
	if err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodGet, URL: server.URL}); err == nil {
		t.Fatal("GET without a Response was accepted")
	}
	if err := client.DoJSON(t.Context(), APIRequest{UserID: "user", Provider: "gsc", Method: http.MethodDelete, URL: server.URL}); err == nil {
		t.Fatal("DELETE was accepted")
	}
}

// A caller that gives up (the builder moves on to a newer preview) is not a
// Google failure: it must never open the user's breaker for every other read.
func TestCanceledCallsDoNotOpenTheBreaker(t *testing.T) {
	release := make(chan struct{})
	arrived := make(chan struct{}, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "yes"})
	}))
	defer server.Close()
	defer close(release)
	client := &APIClient{Tokens: &fakeTokenSource{}, Client: server.Client()}
	call := func(ctx context.Context) error {
		return client.DoJSON(ctx, APIRequest{UserID: "u", Provider: "test", Method: http.MethodPost, URL: server.URL, Body: map[string]any{}, Response: &map[string]any{}, Retryable: true})
	}
	for i := range 6 {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- call(ctx) }()
		select {
		case <-arrived: // the request is in flight at Google
		case err := <-done:
			cancel()
			t.Fatalf("call %d never reached Google: %v", i+1, err)
		}
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || errors.Is(err, ErrTemporarilyUnavailable) {
			t.Fatalf("canceled call err = %v, want context.Canceled", err)
		}
	}
	if !client.available("u", time.Now()) {
		t.Fatal("six canceled calls opened the breaker")
	}
}
