// Package dataforseo contains the authenticated transport shared by DataForSEO
// feature clients. Endpoint-specific validation and response mapping belong to
// their feature packages.
package dataforseo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

// ErrOutcomeUnknown means a sent request has no trustworthy billing response.
// Keep its hold pending; a missing answer is not evidence of a free task.
var ErrOutcomeUnknown = errors.New("DataForSEO purchase outcome needs reconciliation")

const (
	// APIBaseURL is the production DataForSEO API origin.
	APIBaseURL = "https://api.dataforseo.com"
	// RequestTimeout is the longest one provider call may take. A handler that
	// makes several in a row must be allowed to answer after all of them, so the
	// HTTP server's write timeout is set from it.
	RequestTimeout   = 60 * time.Second
	maxResponseBytes = 64 << 20
)

// ErrInvalidRequest marks a request the client refuses to send.
var ErrInvalidRequest = errors.New("invalid DataForSEO request")

// ErrNothingDelivered is returned by DoBudgeted work that paid the provider
// but produced nothing the customer can use, so the customer is not charged.
var ErrNothingDelivered = errors.New("the paid work produced no usable result")

// Cost is the provider-reported price of one DataForSEO task.
type Cost struct {
	Path []string
	USD  float64
}

// CostRecorder persists the cost of a DataForSEO task against an organization.
type CostRecorder interface {
	RecordDataForSEO(ctx context.Context, organizationID string, cost Cost) error
}

// Options configures a Client. Zero values select safe defaults.
type Options struct {
	BaseURL    string
	APIKey     string
	HTTPClient *http.Client
	Recorder   CostRecorder
	// Guard holds the customer's credits before every billed request.
	Guard        spend.Guard
	Timeout      time.Duration
	MaxRetries   int
	RetryBackoff time.Duration
}

// Client is an authenticated DataForSEO transport that records task costs.
type Client struct {
	baseURL    string
	apiKey     string
	http       *http.Client
	recorder   CostRecorder
	guard      spend.Guard
	timeout    time.Duration
	maxRetries int
	backoff    time.Duration
}

// CostRecordingError reports that a billed task could not be recorded.
type CostRecordingError struct {
	OrganizationID string
	Cost           Cost
	Cause          error
}

func (e *CostRecordingError) Error() string {
	return fmt.Sprintf("record DataForSEO cost for organization %q: %v", e.OrganizationID, e.Cause)
}

func (e *CostRecordingError) Unwrap() error { return e.Cause }

// HTTPError is a non-2xx DataForSEO response.
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("DataForSEO HTTP %d: %s", e.StatusCode, e.Body)
}

// NewClient validates opts and returns a Client.
func NewClient(opts Options) (*Client, error) {
	if opts.APIKey == "" {
		return nil, errors.New("DataForSEO API key is required")
	}
	decoded, err := base64.StdEncoding.DecodeString(opts.APIKey)
	if err != nil || !strings.Contains(string(decoded), ":") {
		return nil, errors.New("DataForSEO API key must be base64-encoded credentials")
	}
	if opts.Recorder == nil {
		return nil, errors.New("DataForSEO cost recorder is required")
	}
	if opts.Guard == nil {
		return nil, errors.New("DataForSEO spend guard is required")
	}
	if opts.BaseURL == "" {
		opts.BaseURL = APIBaseURL
	}
	base, err := url.Parse(opts.BaseURL)
	if err != nil || (base.Scheme != "https" && base.Scheme != "http") || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" {
		return nil, errors.New("DataForSEO base URL must be an absolute HTTP(S) URL without credentials or query")
	}
	if opts.Timeout == 0 {
		opts.Timeout = RequestTimeout
	}
	if opts.Timeout < time.Second || opts.Timeout > 5*time.Minute {
		return nil, errors.New("DataForSEO timeout must be between 1 second and 5 minutes")
	}
	if opts.MaxRetries == 0 {
		opts.MaxRetries = 2
	}
	if opts.MaxRetries < 0 || opts.MaxRetries > 5 {
		return nil, errors.New("DataForSEO max retries must be between 0 and 5")
	}
	if opts.RetryBackoff == 0 {
		opts.RetryBackoff = 250 * time.Millisecond
	}
	if opts.RetryBackoff < 0 || opts.RetryBackoff > 10*time.Second {
		return nil, errors.New("DataForSEO retry backoff must be between 0 and 10 seconds")
	}
	if opts.HTTPClient == nil {
		opts.HTTPClient = &http.Client{}
	}
	clientCopy := *opts.HTTPClient
	clientCopy.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{baseURL: strings.TrimRight(opts.BaseURL, "/"), apiKey: opts.APIKey, http: &clientCopy,
		recorder: opts.Recorder, guard: opts.Guard, timeout: opts.Timeout, maxRetries: opts.MaxRetries, backoff: opts.RetryBackoff}, nil
}

// Do sends one billed request for feature. Set retrySafe only for operations
// that are safe to replay: billed task-post calls must pass false to avoid
// duplicate charges.
//
// Before anything is sent, the guard holds the most the request can cost
// against organizationID's credits; a refusal or a guard failure stops the
// request and wraps spend.ErrNoCredits, spend.ErrPaused or the guard's error
// together with ErrBillingIssue, so callers that stop on a provider billing
// issue stop here too. Afterwards the real provider cost is recorded and
// settled against the hold, including task-level failures carried by HTTP 200.
func (c *Client) Do(ctx context.Context, organizationID string, feature spend.Feature, method, path string, body []byte, retrySafe bool) (json.RawMessage, error) {
	if strings.TrimSpace(organizationID) == "" || len(organizationID) > 128 {
		return nil, fmt.Errorf("%w: organization id is required", ErrInvalidRequest)
	}
	if strings.TrimSpace(string(feature)) == "" {
		return nil, fmt.Errorf("%w: a spend feature is required", ErrInvalidRequest)
	}
	if _, err := c.endpoint(path); err != nil {
		return nil, err
	}
	// Each distinct request is its own purchase under the action's key, so an
	// action that buys several results is not refused as a replay of its first.
	estimate := EstimateUSD(path, body)
	if estimate > 0 && spend.CachedOnly(ctx) {
		return nil, fmt.Errorf("%w: %w", ErrBillingIssue, spend.ErrRefreshRequired)
	}
	key := spend.ScopedKey(ctx, []byte(method), []byte(path), body)
	hold, err := c.guard.Hold(ctx, spend.Request{OrganizationID: organizationID, Feature: feature, Endpoint: path, IdempotencyKey: key, EstimateUSD: estimate})
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBillingIssue, err)
	}
	payload, providerCost, err := c.do(ctx, organizationID, true, method, path, body, retrySafe)
	if errors.Is(err, ErrOutcomeUnknown) {
		return nil, errors.Join(ErrBillingIssue, err)
	}
	customerCost := 0.0
	if err == nil {
		// The customer was shown the estimate, so Uplumo absorbs anything above
		// it; the guard logs the difference.
		customerCost = min(responseSuccessfulCost(payload), estimate)
	}
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if settleErr := spend.SettleProviderCost(settleCtx, hold, providerCost, customerCost, path); settleErr != nil {
		costErr := &CostRecordingError{OrganizationID: organizationID, Cost: Cost{Path: []string{path}, USD: providerCost}, Cause: settleErr}
		return nil, errors.Join(err, costErr)
	}
	return payload, err
}

// DoBudgeted reserves one ceiling for a multi-request provider operation.
// Provider task costs are still recorded individually; customer credits are
// settled once after all requests, including successful partial work, finish.
// Use only for bounded operations whose complete worst-case price is known.
func (c *Client) DoBudgeted(ctx context.Context, organizationID string, feature spend.Feature, ceilingUSD float64, work func(DoBudgetedRequest) error) error {
	if work == nil {
		return fmt.Errorf("%w: invalid budgeted operation", ErrInvalidRequest)
	}
	return c.doBudgeted(ctx, organizationID, feature, ceilingUSD, func(request DoBudgetedRequest) (float64, bool, error) {
		return 0, false, work(request)
	})
}

// DoBudgetedWithDelivery reserves one ceiling for a bounded provider operation
// whose customer-delivered portion can be smaller than the provider's billed
// tasks. The returned customer cost must be calculated from successful usable
// results; provider spend is still recorded from every response task.
func (c *Client) DoBudgetedWithDelivery(ctx context.Context, organizationID string, feature spend.Feature, ceilingUSD float64, work func(DoBudgetedRequest) (float64, error)) error {
	if work == nil {
		return fmt.Errorf("%w: invalid budgeted operation", ErrInvalidRequest)
	}
	return c.doBudgeted(ctx, organizationID, feature, ceilingUSD, func(request DoBudgetedRequest) (float64, bool, error) {
		customerUSD, err := work(request)
		return customerUSD, true, err
	})
}

func (c *Client) doBudgeted(ctx context.Context, organizationID string, feature spend.Feature, ceilingUSD float64, work func(DoBudgetedRequest) (float64, bool, error)) error {
	if strings.TrimSpace(organizationID) == "" || len(organizationID) > 128 || strings.TrimSpace(string(feature)) == "" || math.IsNaN(ceilingUSD) || math.IsInf(ceilingUSD, 0) || ceilingUSD <= 0 || work == nil {
		return fmt.Errorf("%w: invalid budgeted operation", ErrInvalidRequest)
	}
	if spend.CachedOnly(ctx) {
		return fmt.Errorf("%w: %w", ErrBillingIssue, spend.ErrRefreshRequired)
	}
	key := spend.ScopedKey(ctx, []byte("budgeted"), []byte(feature), []byte(strconv.FormatFloat(ceilingUSD, 'g', -1, 64)))
	hold, err := c.guard.Hold(ctx, spend.Request{OrganizationID: organizationID, Feature: feature, Endpoint: "multi", IdempotencyKey: key, EstimateUSD: ceilingUSD})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBillingIssue, err)
	}
	// Without a cap a slow provider could keep the customer waiting for
	// minutes, past what the HTTP server lets a response take. Work not
	// started in time fails and the finished part is still settled below.
	workCtx, cancelWork := context.WithTimeout(ctx, 2*c.timeout)
	defer cancelWork()
	var mu sync.Mutex
	var inflight sync.WaitGroup
	var providerCost, customerCost float64
	var uncertain error
	var endpoints []string
	endpointSet := make(map[string]struct{})
	open := true
	request := func(method, path string, body []byte, retrySafe bool) (json.RawMessage, error) {
		mu.Lock()
		defer mu.Unlock()
		if !open {
			return nil, errors.New("DataForSEO budgeted operation is closed")
		}
		if uncertain != nil {
			return nil, uncertain
		}
		if _, err := c.endpoint(path); err != nil {
			return nil, err
		}
		if _, exists := endpointSet[path]; !exists {
			endpointSet[path] = struct{}{}
			endpoints = append(endpoints, path)
		}
		// The lock is not held across the network call, so work may send
		// requests in parallel; the operation waits for every one of them
		// before it settles.
		inflight.Add(1)
		defer inflight.Done()
		payload, cost, requestErr := func() (json.RawMessage, float64, error) {
			mu.Unlock()
			// Locked again even when the call panics, so the deferred
			// unlock above stays valid and the panic stays recoverable.
			defer mu.Lock()
			return c.do(workCtx, organizationID, true, method, path, body, retrySafe)
		}()
		if errors.Is(requestErr, ErrOutcomeUnknown) {
			uncertain = requestErr
		}
		providerCost += cost
		if requestErr == nil {
			customerCost += responseSuccessfulCost(payload)
		}
		return payload, requestErr
	}
	defer func() {
		if recovered := recover(); recovered != nil {
			inflight.Wait()
			mu.Lock()
			open = false
			providerTotal, customerTotal := providerCost, customerCost
			endpointPaths := append([]string(nil), endpoints...)
			mu.Unlock()
			settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			// Preserve the original panic; an unsettled reservation is
			// reported by the normal billing reconciliation path.
			if uncertain == nil {
				_ = spend.SettleProviderCost(settleCtx, hold, providerTotal, customerTotal, strings.Join(endpointPaths, ","))
			}
			panic(recovered)
		}
	}()
	deliveredUSD, hasDeliveryCost, workErr := work(request)
	inflight.Wait()
	mu.Lock()
	open = false
	providerTotal, customerTotal := providerCost, customerCost
	endpointPaths := append([]string(nil), endpoints...)
	mu.Unlock()
	if uncertain != nil {
		return errors.Join(workErr, ErrBillingIssue, uncertain)
	}
	if errors.Is(workErr, ErrNothingDelivered) {
		// The provider was paid but the customer got nothing they can use;
		// Uplumo absorbs the recorded provider cost.
		customerTotal = 0
	} else if hasDeliveryCost {
		if math.IsNaN(deliveredUSD) || math.IsInf(deliveredUSD, 0) || deliveredUSD < 0 {
			customerTotal = 0
			workErr = errors.Join(workErr, fmt.Errorf("%w: invalid delivered customer cost", ErrInvalidRequest))
		} else {
			customerTotal = deliveredUSD
		}
	}
	if customerTotal > ceilingUSD {
		// The customer was quoted the ceiling and the provider already did the
		// work, so the result is returned and Uplumo absorbs the overage.
		// Failing here would charge for nothing and repeat on every retry.
		customerTotal = ceilingUSD
	}
	settleCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	endpoint := strings.Join(endpointPaths, ",")
	if settleErr := spend.SettleProviderCost(settleCtx, hold, providerTotal, customerTotal, endpoint); settleErr != nil {
		return errors.Join(workErr, &CostRecordingError{OrganizationID: organizationID, Cost: Cost{Path: endpointPaths, USD: providerTotal}, Cause: settleErr})
	}
	return workErr
}

func responseSuccessfulCost(payload []byte) float64 {
	var envelope struct {
		Tasks []struct {
			StatusCode int      `json:"status_code"`
			Cost       *float64 `json:"cost"`
		} `json:"tasks"`
	}
	if json.Unmarshal(payload, &envelope) != nil {
		return 0
	}
	var total float64
	for _, task := range envelope.Tasks {
		if billableTask(task.StatusCode) && task.Cost != nil && *task.Cost > 0 {
			total += *task.Cost
		}
	}
	return total
}

// billableTask reports whether a task's reported cost is charged to the
// customer. Successful tasks, 40106 (partial results, billed only for the
// pages returned) and 40102 ("No Search Results", billed because the search
// was processed) are billable. Other task errors — notably 40501 ("Invalid
// POST field", our own bad request) — refund the customer and are absorbed by
// Uplumo.
// Sources: https://dataforseo.com/help-center/what-does-the-40102-error-mean,
// https://docs.dataforseo.com/v3/appendix/errors/
func billableTask(status int) bool {
	return status == 0 || status >= 20000 && status < 30000 || status == 40102 || status == statusPartial
}

// refundedTask reports whether DataForSEO returns a task's reported cost:
// 40101 (the search engine kept failing after DataForSEO's retries) and 40107
// (an AI model timed out). The response still shows the cost, so it is
// recorded as zero rather than counted against Uplumo's spend.
// Source: https://dataforseo.com/help-center/what-does-the-40101-error-mean
func refundedTask(status int) bool {
	return status == 40101 || status == 40107
}

// DoBudgetedRequest sends one request under its operation's existing hold.
type DoBudgetedRequest func(method, path string, body []byte, retrySafe bool) (json.RawMessage, error)

// DoUnmetered sends one request whose cost is not recorded. Use it only for
// free calls whose response still carries a cost field, such as collecting a
// queued task: that task was charged when it was posted, and recording the
// settled amount again would charge the customer twice.
func (c *Client) DoUnmetered(ctx context.Context, method, path string, body []byte, retrySafe bool) (json.RawMessage, error) {
	payload, _, err := c.do(ctx, "", false, method, path, body, retrySafe)
	return payload, err
}

// do sends the request and returns the payload and the provider cost it
// reported. The cost is returned even with an error once it is known, so the
// caller can charge for work the provider billed.
func (c *Client) do(ctx context.Context, organizationID string, record bool, method, path string, body []byte, retrySafe bool) (json.RawMessage, float64, error) {
	if method != http.MethodGet && method != http.MethodPost {
		return nil, 0, fmt.Errorf("%w: only GET and POST are supported", ErrInvalidRequest)
	}
	endpoint, err := c.endpoint(path)
	if err != nil {
		return nil, 0, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	for attempt := 0; ; attempt++ {
		if err := requestCtx.Err(); err != nil {
			return nil, 0, err
		}
		var requestBody io.Reader
		if body != nil {
			requestBody = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(requestCtx, method, endpoint, requestBody)
		if err != nil {
			return nil, 0, fmt.Errorf("build DataForSEO request: %w", err)
		}
		req.Header.Set("Authorization", "Basic "+c.apiKey)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		var sent atomic.Bool
		req = req.WithContext(httptrace.WithClientTrace(requestCtx, &httptrace.ClientTrace{
			WroteHeaders: func() { sent.Store(true) },
		}))
		response, err := c.http.Do(req)
		if err != nil {
			if sent.Load() {
				err = errors.Join(ErrOutcomeUnknown, err)
			}
			return nil, 0, fmt.Errorf("send DataForSEO request: %w", err)
		}
		payload, readErr := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
		closeErr := response.Body.Close()
		if readErr != nil {
			return nil, 0, fmt.Errorf("read DataForSEO response: %w: %w", ErrOutcomeUnknown, readErr)
		}
		if closeErr != nil {
			return nil, 0, fmt.Errorf("close DataForSEO response: %w: %w", ErrOutcomeUnknown, closeErr)
		}
		if len(payload) > maxResponseBytes {
			return nil, 0, fmt.Errorf("%w: response exceeds %d bytes", ErrOutcomeUnknown, maxResponseBytes)
		}
		if response.StatusCode >= 500 && retrySafe && attempt < c.maxRetries {
			if err := wait(requestCtx, c.backoff*time.Duration(attempt+1)); err != nil {
				return nil, 0, err
			}
			continue
		}
		if response.StatusCode < 200 || response.StatusCode >= 300 {
			err := error(&HTTPError{StatusCode: response.StatusCode, Body: truncate(string(payload), 1600)})
			switch {
			case response.StatusCode >= 500:
				err = errors.Join(ErrOutcomeUnknown, err)
			case slices.Contains(billingStatuses, response.StatusCode):
				err = errors.Join(ErrBillingIssue, err)
			}
			return nil, 0, err
		}
		if len(payload) == 0 {
			return nil, 0, fmt.Errorf("%w: empty response", ErrOutcomeUnknown)
		}
		if !json.Valid(payload) {
			return nil, 0, fmt.Errorf("%w: invalid JSON", ErrOutcomeUnknown)
		}
		if !record {
			return json.RawMessage(payload), 0, nil
		}
		costs, err := responseCosts(payload)
		if err != nil {
			return nil, 0, errors.Join(ErrOutcomeUnknown, err)
		}
		charged := 0.0
		for _, cost := range costs {
			charged += cost.USD
		}
		for _, cost := range costs {
			recordCtx, recordCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			err := c.recorder.RecordDataForSEO(recordCtx, organizationID, cost)
			recordCancel()
			if err != nil {
				return nil, charged, &CostRecordingError{OrganizationID: organizationID, Cost: cost, Cause: err}
			}
		}
		return json.RawMessage(payload), charged, nil
	}
}

func (c *Client) endpoint(path string) (string, error) {
	parsed, err := url.ParseRequestURI(path)
	if err != nil || !strings.HasPrefix(path, "/") || strings.HasPrefix(path, "//") || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" {
		return "", fmt.Errorf("%w: path must be an absolute API path", ErrInvalidRequest)
	}
	return c.baseURL + path, nil
}

func responseCosts(payload []byte) ([]Cost, error) {
	var envelope struct {
		StatusCode int `json:"status_code"`
		Tasks      []struct {
			StatusCode int      `json:"status_code"`
			Path       []string `json:"path"`
			Cost       *float64 `json:"cost"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, fmt.Errorf("decode DataForSEO billing metadata: %w", err)
	}
	if len(envelope.Tasks) == 0 {
		if accountRejected(envelope.StatusCode) {
			return nil, nil
		}
		return nil, errors.New("DataForSEO response has no task billing metadata")
	}
	costs := make([]Cost, 0, len(envelope.Tasks))
	for _, task := range envelope.Tasks {
		if task.Cost == nil {
			if accountRejected(task.StatusCode) {
				continue
			}
			return nil, errors.New("DataForSEO task has no reported cost")
		}
		if len(task.Path) == 0 || math.IsNaN(*task.Cost) || math.IsInf(*task.Cost, 0) || *task.Cost < 0 {
			return nil, errors.New("DataForSEO returned invalid billing metadata")
		}
		usd := *task.Cost
		if refundedTask(task.StatusCode) {
			usd = 0
		}
		costs = append(costs, Cost{Path: task.Path, USD: usd})
	}
	return costs, nil
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func truncate(value string, limit int) string {
	if len(value) > limit {
		return value[:limit] + "... [truncated]"
	}
	return value
}

// These refusals mean the provider did not accept a purchase: an account
// issue, including the owner's daily cost cap, or a rate, concurrency or
// duplicate-task limit. Other failures may still be billed.
func accountRejected(status int) bool {
	return slices.Contains(billingStatuses, status) || slices.Contains(limitStatuses, status)
}
