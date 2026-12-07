package dataforseo

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func TestResults(t *testing.T) {
	tests := []struct {
		name        string
		payload     string
		want        []string
		wantErr     error
		wantTaskErr *TaskError
		wantAny     bool
	}{
		{name: "returns the first task's results", payload: `{"status_code":20000,"tasks":[{"status_code":20000,"result":[{"a":1},{"b":2}]},{"status_code":20000,"result":[{"c":3}]}]}`, want: []string{`{"a":1}`, `{"b":2}`}},
		{name: "a task with no results is empty, not an error", payload: `{"status_code":20000,"tasks":[{"status_code":20000,"result":null}]}`},
		{name: "top-level billing failure", payload: `{"status_code":40200,"status_message":"Payment Required.","tasks":[]}`, wantErr: ErrBillingIssue},
		{name: "task billing failure by status", payload: `{"status_code":20000,"tasks":[{"status_code":40210,"status_message":"anything"}]}`, wantErr: ErrBillingIssue},
		{name: "task billing failure by message", payload: `{"status_code":20000,"tasks":[{"status_code":40501,"status_message":"Your account balance is too low."}]}`, wantErr: ErrBillingIssue},
		{name: "provider outage", payload: `{"status_code":20000,"tasks":[{"status_code":40101,"status_message":"Internal SE Server Error."}]}`, wantErr: ErrUpstreamUnavailable},
		{name: "provider timeout", payload: `{"status_code":50401,"status_message":"Internal Error - Timeout."}`, wantErr: ErrUpstreamUnavailable},
		{name: "not implemented is our bug, not an outage", payload: `{"status_code":20000,"tasks":[{"status_code":50100,"status_message":"Not Implemented."}]}`, wantTaskErr: &TaskError{StatusCode: 50100, Message: "Not Implemented."}},
		{name: "invalid field is flagged", payload: `{"status_code":20000,"tasks":[{"status_code":40501,"status_message":"Invalid Field: 'target'."}]}`, wantTaskErr: &TaskError{StatusCode: 40501, Message: "Invalid Field: 'target'.", InvalidField: true}},
		{name: "no search results is a failure like any other", payload: `{"status_code":20000,"tasks":[{"status_code":40102,"status_message":"No Search Results."}]}`, wantTaskErr: &TaskError{StatusCode: 40102, Message: "No Search Results."}},
		{name: "partial results are delivered results", payload: `{"status_code":20000,"tasks":[{"status_code":40106,"status_message":"Task completed with partial results.","result":[{"a":1}]}]}`, want: []string{`{"a":1}`}},
		{name: "AI answer timeout is an outage", payload: `{"status_code":20000,"tasks":[{"status_code":40107,"status_message":"Response timeout."}]}`, wantErr: ErrUpstreamUnavailable},
		{name: "rate limit per minute is an outage", payload: `{"status_code":40202,"status_message":"The rate-limit per minute has been exceeded.","tasks":null}`, wantErr: ErrUpstreamUnavailable},
		{name: "too many simultaneous queries is an outage", payload: `{"status_code":20000,"tasks":[{"status_code":40209,"status_message":"Too many simultaneous queries."}]}`, wantErr: ErrUpstreamUnavailable},
		{name: "duplicate task limit per hour is an outage", payload: `{"status_code":20000,"tasks":[{"status_code":40205,"status_message":"The duplicate task limit per hour has been exceeded."}]}`, wantErr: ErrUpstreamUnavailable},
		{name: "duplicate task limit per day is an outage", payload: `{"status_code":20000,"tasks":[{"status_code":40206,"status_message":"The duplicate task limit per day has been exceeded."}]}`, wantErr: ErrUpstreamUnavailable},
		{name: "balance check failure is the provider's outage, not our balance", payload: `{"status_code":50001,"status_message":"Error while checking the balance."}`, wantErr: ErrUpstreamUnavailable},
		{name: "paused account stops every call", payload: `{"status_code":40201,"status_message":"We noticed some unusual activity."}`, wantErr: ErrBillingIssue},
		{name: "unverified account stops every call", payload: `{"status_code":40104,"status_message":"Please verify your account."}`, wantErr: ErrBillingIssue},
		{name: "IP not whitelisted stops every call", payload: `{"status_code":40207,"status_message":"Access denied."}`, wantErr: ErrBillingIssue},
		{name: "no task", payload: `{"status_code":20000,"tasks":[]}`, wantAny: true},
		{name: "empty body", payload: ``, wantAny: true},
		{name: "not JSON", payload: `<html>`, wantAny: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Results(json.RawMessage(tt.payload))
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Results() error = %v, want %v", err, tt.wantErr)
				}
			case tt.wantTaskErr != nil:
				var taskErr *TaskError
				if !errors.As(err, &taskErr) || *taskErr != *tt.wantTaskErr {
					t.Fatalf("Results() error = %v, want %+v", err, tt.wantTaskErr)
				}
				if errors.Is(err, ErrBillingIssue) || errors.Is(err, ErrUpstreamUnavailable) {
					t.Fatalf("Results() error %v is also classified as billing or outage", err)
				}
			case tt.wantAny:
				if err == nil {
					t.Fatalf("Results() = %v, want an error", got)
				}
			default:
				if err != nil {
					t.Fatalf("Results() error = %v", err)
				}
				var gotStrings []string
				for _, raw := range got {
					gotStrings = append(gotStrings, string(raw))
				}
				if !reflect.DeepEqual(gotStrings, tt.want) {
					t.Fatalf("Results() = %v, want %v", gotStrings, tt.want)
				}
			}
		})
	}
}
