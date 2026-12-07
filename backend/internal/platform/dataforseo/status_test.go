package dataforseo

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend/spendtest"
)

// Status codes and billing from https://docs.dataforseo.com/v3/appendix/errors/
// (updated 25 Nov 2026) and the 40101 help-center article (9 Nov 2026).

func TestDoChargesPartialResultsForTheDeliveredPages(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"status_code":20000,"tasks":[{"status_code":40106,"status_message":"Task completed with partial results.","path":["v3","serp"],"cost":0.008,"result":[{"items":[]}]}]}`)
	}))
	defer server.Close()
	guard := &costAwareGuard{}
	client := guardedClient(t, server, &testRecorder{}, guard, 0)
	payload, err := client.Do(t.Context(), "org", spend.RankTracking, http.MethodPost, "/v3/serp/google/organic/live/advanced", []byte(`[{"keyword":"a","depth":100}]`), false)
	if err != nil {
		t.Fatal(err)
	}
	results, err := Results(payload)
	if err != nil || len(results) != 1 {
		t.Fatalf("Results() = %v, %v; want the delivered pages", results, err)
	}
	if guard.providerCost != 0.008 || guard.customerCost != 0.008 {
		t.Fatalf("provider/customer = %v/%v, want 0.008/0.008: only delivered pages are billed", guard.providerCost, guard.customerCost)
	}
}

func TestDoRecordsRefundedTasksAsFree(t *testing.T) {
	for _, status := range []string{"40101", "40107"} {
		t.Run(status, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, `{"status_code":20000,"cost":0.002,"tasks":[{"status_code":`+status+`,"path":["v3","serp"],"cost":0.002,"result":null}]}`)
			}))
			defer server.Close()
			guard := &costAwareGuard{}
			recorder := &testRecorder{}
			client := guardedClient(t, server, recorder, guard, 0)
			payload, err := client.Do(t.Context(), "org", spend.RankTracking, http.MethodPost, "/v3/serp/google/organic/live/advanced", []byte(`[{"keyword":"a"}]`), false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Results(payload); !errors.Is(err, ErrUpstreamUnavailable) {
				t.Fatalf("Results() error = %v, want an outage", err)
			}
			costs := recorder.snapshot()
			if guard.providerCost != 0 || guard.customerCost != 0 || len(costs) != 1 || costs[0].cost.USD != 0 {
				t.Fatalf("provider/customer = %v/%v, recorded %v; DataForSEO refunds this task", guard.providerCost, guard.customerCost, costs)
			}
		})
	}
}

func TestProviderLimitRefusalsReleaseTheHold(t *testing.T) {
	for _, body := range []string{
		`{"status_code":40202,"status_message":"The rate-limit per minute has been exceeded.","tasks":null}`,
		`{"status_code":40209,"status_message":"Too many simultaneous queries.","tasks":[]}`,
		`{"status_code":20000,"tasks":[{"status_code":40209,"status_message":"Too many simultaneous queries."}]}`,
		`{"status_code":20000,"tasks":[{"status_code":40205,"status_message":"Duplicate task limit per hour."}]}`,
		`{"status_code":20000,"tasks":[{"status_code":40206,"status_message":"Duplicate task limit per day."}]}`,
		`{"status_code":40201,"status_message":"Access paused.","tasks":null}`,
		`{"status_code":40104,"status_message":"Please verify your account.","tasks":null}`,
		`{"status_code":40207,"status_message":"Your IP is not whitelisted.","tasks":null}`,
		`{"status_code":40100,"status_message":"You are not authorized.","tasks":null}`,
	} {
		t.Run(body, func(t *testing.T) {
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; _, _ = io.WriteString(w, body) }))
			defer server.Close()
			guard := &spendtest.Guard{}
			client := guardedClient(t, server, &testRecorder{}, guard, 0)
			payload, err := client.Do(t.Context(), "org", spend.Backlinks, http.MethodPost, "/v3/backlinks/summary/live", []byte(`[{}]`), false)
			if err != nil {
				t.Fatalf("Do() error = %v; a refused request is a known, free outcome", err)
			}
			if _, err := Results(payload); !errors.Is(err, ErrUpstreamUnavailable) && !errors.Is(err, ErrBillingIssue) {
				t.Fatalf("Results() error = %v, want an outage or account issue", err)
			}
			settled := guard.Settled()
			if len(settled) != 1 || settled[0] != 0 || calls != 1 {
				t.Fatalf("settled=%v calls=%d; want the hold released at zero after one request", settled, calls)
			}
		})
	}
}

func TestHTTPPaymentRequiredIsABillingIssue(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) }))
	defer server.Close()
	guard := &spendtest.Guard{}
	client := guardedClient(t, server, &testRecorder{}, guard, 0)
	_, err := client.Do(t.Context(), "org", spend.Backlinks, http.MethodPost, "/v3/backlinks/summary/live", []byte(`[{}]`), false)
	if !errors.Is(err, ErrBillingIssue) || errors.Is(err, ErrOutcomeUnknown) {
		t.Fatalf("err = %v, want a billing issue", err)
	}
	if settled := guard.Settled(); len(settled) != 1 || settled[0] != 0 {
		t.Fatalf("settled = %v, want the hold released", settled)
	}
}
