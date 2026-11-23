package google

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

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
