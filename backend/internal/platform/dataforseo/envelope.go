package dataforseo

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Status codes from https://docs.dataforseo.com/v3/appendix/errors/ (25 Nov 2026).
const (
	statusOK = 20000
	// statusPartial is a finished task that is missing some SERP pages; only
	// the returned pages are billed.
	statusPartial = 40106
)

var (
	// ErrBillingIssue means the provider account has no balance or a payment
	// problem, so every call fails until it is topped up.
	ErrBillingIssue = errors.New("DataForSEO account has a billing or balance issue")
	// ErrUpstreamUnavailable means DataForSEO's own backend failed the task.
	// Retrying in a moment usually works.
	ErrUpstreamUnavailable = errors.New("DataForSEO is temporarily unavailable")
)

// TaskError is a failed task that is neither a billing issue nor an outage.
type TaskError struct {
	StatusCode int
	Message    string
	// InvalidField is true when the provider rejected a field of our request.
	InvalidField bool
}

func (e *TaskError) Error() string {
	return fmt.Sprintf("DataForSEO task failed with status %d: %s", e.StatusCode, e.Message)
}

var (
	// billingStatuses stop every call until the owner fixes the account:
	// balance, the owner's daily cost cap, credentials, verification, a paused
	// account or an IP that is not allowed.
	billingStatuses = []int{401, 402, 40100, 40104, 40200, 40201, 40203, 40207, 40210}
	billingSignals  = []string{"insufficient funds", "balance is too low", "payment required", "billing", "balance", "problem billing", "recharged"}
	// upstreamStatuses are provider-side failures or limits that pass with
	// time. An explicit list, not a range: 50100 "Not Implemented" means we
	// posted a task that does not exist, which is our bug.
	upstreamStatuses = []int{40101, 40103, 40107, 40202, 40205, 40206, 40209, 50000, 50001, 50301, 50303, 50304, 50401, 50402}
	// limitStatuses refuse a request before it is bought: requests per minute,
	// simultaneous requests and duplicate tasks per hour or day.
	limitStatuses     = []int{40202, 40205, 40206, 40209}
	invalidFieldError = regexp.MustCompile(`(?i)Invalid Field:\s*'[^']+'`)
)

// Results returns the result entries of the first task of a live-endpoint
// response, or an error that says why the task failed.
func Results(payload json.RawMessage) ([]json.RawMessage, error) {
	if len(payload) == 0 {
		return nil, errors.New("DataForSEO returned an empty response")
	}
	var envelope struct {
		StatusCode    int    `json:"status_code"`
		StatusMessage string `json:"status_message"`
		Tasks         []struct {
			StatusCode    int               `json:"status_code"`
			StatusMessage string            `json:"status_message"`
			Result        []json.RawMessage `json:"result"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, fmt.Errorf("decode DataForSEO response: %w", err)
	}
	if envelope.StatusCode != statusOK {
		return nil, classify(envelope.StatusCode, envelope.StatusMessage)
	}
	if len(envelope.Tasks) == 0 {
		return nil, errors.New("DataForSEO response has no task")
	}
	task := envelope.Tasks[0]
	if !Delivered(task.StatusCode) {
		return nil, classify(task.StatusCode, task.StatusMessage)
	}
	return task.Result, nil
}

// Delivered reports whether a task status carries results to use: a complete
// task, or one completed with partial results (40106).
func Delivered(status int) bool {
	return status == statusOK || status == statusPartial
}

func classify(status int, message string) error {
	if slices.Contains(billingStatuses, status) {
		return fmt.Errorf("%w: %s", ErrBillingIssue, message)
	}
	// A known status wins over the wording: 50001 "error while checking the
	// balance" is the provider's failure, not our balance.
	if slices.Contains(upstreamStatuses, status) {
		return fmt.Errorf("%w: status %d: %s", ErrUpstreamUnavailable, status, message)
	}
	lower := strings.ToLower(message)
	if slices.ContainsFunc(billingSignals, func(s string) bool { return strings.Contains(lower, s) }) {
		return fmt.Errorf("%w: %s", ErrBillingIssue, message)
	}
	return &TaskError{StatusCode: status, Message: message, InvalidField: invalidFieldError.MatchString(message)}
}

var keywordEscaper = strings.NewReplacer("%", "%25", "+", "%2B")

// EscapeKeyword prepares a search for a SERP or LLM Mentions keyword field.
// DataForSEO decodes %## there and reads "+" as a space, so an unescaped
// "c++" would search for "c".
func EscapeKeyword(keyword string) string { return keywordEscaper.Replace(keyword) }
