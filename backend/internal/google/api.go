package google

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	googleAPITimeout = 8 * time.Second
	maxAPIAttempts   = 3
)

// ErrInvalidAPIResponse indicates a successful Google response was not valid
// JSON for the requested response type.
var ErrInvalidAPIResponse = errors.New("invalid google api response")

// APIError carries an HTTP status without exposing Google's response body.
type APIError struct {
	Status            int
	Reason            string
	RetryAfterSeconds int
}

// Error implements error without including provider data or credentials.
func (e APIError) Error() string { return "google api request failed" }

// ErrTemporarilyUnavailable means the user's Google circuit breaker is open
// after repeated Google failures, or Google could not be reached.
var ErrTemporarilyUnavailable = errors.New("google api temporarily unavailable")

// breakerState tracks circuit breaker state for a single user.
type breakerState struct {
	failures  int
	openUntil time.Time
}

// APIClient sends authorized, bounded Google API requests.
type APIClient struct {
	Tokens   TokenSource
	Client   *http.Client
	mu       sync.Mutex
	breakers map[string]breakerState // keyed by user ID
}

// TokenSource supplies a fresh token and refreshes a token rejected with 401.
type TokenSource interface {
	AccessToken(context.Context, string, string, string, string) (string, error)
}

// APIRequest describes one Google API call. Retryable must only be true for
// read-only or otherwise idempotent operations, including read-only POST APIs.
type APIRequest struct {
	UserID           string
	Provider         string
	AccountID        string
	Method           string
	URL              string
	Body             any
	Response         any
	Retryable        bool
	MaxResponseBytes int64
}

func (c *APIClient) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{Timeout: googleAPITimeout}
}

func (c *APIClient) available(userID string, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	state, ok := c.breakers[userID]
	if !ok {
		return true
	}
	return !now.Before(state.openUntil)
}

func (c *APIClient) recordFailure(userID string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.breakers == nil {
		c.breakers = make(map[string]breakerState)
	}

	state := c.breakers[userID]
	state.failures++
	if state.failures >= 5 {
		state.openUntil = now.Add(30 * time.Second)
		state.failures = 0
	}
	c.breakers[userID] = state

	// Bound the map: clean up expired entries when map gets large
	if len(c.breakers) > 10000 {
		expired := []string{}
		for id, s := range c.breakers {
			if now.After(s.openUntil) {
				expired = append(expired, id)
			}
		}
		for _, id := range expired {
			delete(c.breakers, id)
		}
	}
}

func (c *APIClient) recordSuccess(userID string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.breakers == nil {
		return
	}

	state, ok := c.breakers[userID]
	if !ok {
		return
	}
	state.failures = 0
	c.breakers[userID] = state
}

// DoJSON performs a bounded API call, refreshes once after 401, and retries
// idempotent calls after quota or transient failures with capped jitter.
func (c *APIClient) DoJSON(ctx context.Context, input APIRequest) error {
	// PUT is for calls with an empty answer (Search Console sitemap submit), so
	// it takes no Response; every other method must say where the answer goes.
	if c == nil || c.Tokens == nil || input.UserID == "" || input.URL == "" ||
		(input.Method != http.MethodGet && input.Method != http.MethodPost && input.Method != http.MethodPut) ||
		(input.Method != http.MethodPut && input.Response == nil) ||
		(input.Method == http.MethodPost && input.Body == nil) {
		return errors.New("invalid google api request")
	}
	if !c.available(input.UserID, time.Now()) {
		return ErrTemporarilyUnavailable
	}
	token, err := c.Tokens.AccessToken(ctx, input.UserID, input.Provider, input.AccountID, "")
	if err != nil {
		return err
	}
	var body []byte
	if input.Body != nil {
		body, err = json.Marshal(input.Body)
		if err != nil {
			return errors.New("invalid google api request body")
		}
		if len(body) > 64<<10 {
			return errors.New("google api request body too large")
		}
	}
	maxBytes := input.MaxResponseBytes
	if maxBytes <= 0 || maxBytes > 8<<20 {
		maxBytes = 2 << 20
	}
	refreshed := false
	for attempt := 0; attempt < maxAPIAttempts; {
		if err := ctx.Err(); err != nil {
			return err
		}
		requestCtx, cancel := context.WithTimeout(ctx, googleAPITimeout)
		req, err := http.NewRequestWithContext(requestCtx, input.Method, input.URL, bytes.NewReader(body))
		if err != nil {
			cancel()
			return errors.New("invalid google api url")
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := c.client().Do(req)
		if err != nil {
			cancel()
			// The caller gave up (a newer request replaced it, or the user
			// left): Google did nothing wrong, so the user's breaker stays
			// closed for their other reads.
			if ctxErr := ctx.Err(); ctxErr != nil {
				return ctxErr
			}
			c.recordFailure(input.UserID, time.Now())
			if !input.Retryable || attempt == maxAPIAttempts-1 {
				return fmt.Errorf("%w: %w", ErrTemporarilyUnavailable, err)
			}
			if err := apiBackoff(ctx, attempt, 0); err != nil {
				return err
			}
			attempt++
			continue
		}
		if resp.StatusCode == http.StatusUnauthorized && !refreshed {
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			_ = resp.Body.Close()
			cancel()
			refreshed = true
			token, err = c.Tokens.AccessToken(ctx, input.UserID, input.Provider, input.AccountID, token)
			if err != nil {
				return err
			}
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			retryAfter := resp.Header.Get("Retry-After")
			providerError := readAPIError(resp)
			_ = resp.Body.Close()
			cancel()
			if resp.StatusCode >= 500 {
				c.recordFailure(input.UserID, time.Now())
			}
			if input.Retryable && attempt < maxAPIAttempts-1 {
				if err := apiBackoff(ctx, attempt, parseRetryAfter(retryAfter)); err != nil {
					return err
				}
				attempt++
				continue
			}
			providerError.Status = resp.StatusCode
			providerError.RetryAfterSeconds = parseRetryAfterSeconds(retryAfter)
			return providerError
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			providerError := readAPIError(resp)
			_ = resp.Body.Close()
			cancel()
			providerError.Status = resp.StatusCode
			return providerError
		}
		limited := io.LimitReader(resp.Body, maxBytes+1)
		data, readErr := io.ReadAll(limited)
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || int64(len(data)) > maxBytes {
			return errors.New("google api response unavailable")
		}
		if input.Response != nil {
			if err := json.Unmarshal(data, input.Response); err != nil {
				return fmt.Errorf("%w: %w", ErrInvalidAPIResponse, err)
			}
		}
		c.recordSuccess(input.UserID)
		return nil
	}
	return errors.New("google api retry limit reached")
}

func readAPIError(resp *http.Response) APIError {
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return APIError{}
	}
	// Older APIs list reasons in error.errors; newer ones (Analytics Admin,
	// Analytics Data) in error.details as google.rpc.ErrorInfo.
	var body struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &body); err != nil {
		return APIError{}
	}
	result := APIError{}
	reasons := make([]string, 0, len(body.Error.Errors)+len(body.Error.Details))
	for _, item := range body.Error.Errors {
		reasons = append(reasons, item.Reason)
	}
	for _, item := range body.Error.Details {
		reasons = append(reasons, item.Reason)
	}
	for _, reason := range reasons {
		if reason == ReasonServiceDisabled || reason == ReasonScopeInsufficient {
			result.Reason = reason
			break
		}
		// Some Google APIs answer a rate or quota limit with 403, not 429.
		switch reason {
		case "rateLimitExceeded", "userRateLimitExceeded", "quotaExceeded", "dailyLimitExceeded", "RATE_LIMIT_EXCEEDED":
			result.Reason = ReasonRateLimited
		}
	}
	return result
}

// Google error reasons APIError exposes; any other reason stays empty so no
// provider text leaks.
const (
	// ReasonServiceDisabled: the API is turned off in the Google Cloud project.
	ReasonServiceDisabled = "SERVICE_DISABLED"
	// ReasonRateLimited: Google refused the call for a rate or quota limit,
	// whatever reason name that API uses.
	ReasonRateLimited = "RATE_LIMITED"
	// ReasonScopeInsufficient: the user did not grant the scope the call needs
	// (for example they unticked Analytics on Google's consent screen).
	ReasonScopeInsufficient = "ACCESS_TOKEN_SCOPE_INSUFFICIENT"
)

func parseRetryAfterSeconds(raw string) int {
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 0
	}
	return seconds
}

func parseRetryAfter(raw string) time.Duration {
	seconds, err := strconv.Atoi(raw)
	if err != nil || seconds < 0 {
		return 0
	}
	if seconds > 2 {
		seconds = 2
	}
	return time.Duration(seconds) * time.Second
}

func apiBackoff(ctx context.Context, attempt int, retryAfter time.Duration) error {
	jitter, err := rand.Int(rand.Reader, big.NewInt(100))
	if err != nil {
		return fmt.Errorf("generate google API retry jitter: %w", err)
	}
	delay := time.Duration(200<<attempt)*time.Millisecond + time.Duration(jitter.Int64())*time.Millisecond
	if retryAfter > delay {
		delay = retryAfter
	}
	if delay > 2*time.Second {
		delay = 2 * time.Second
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
