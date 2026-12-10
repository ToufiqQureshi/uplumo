package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// The market check runs before any provider or project access, so a nil
// Domain service shows which inputs got past it.
func TestRankedKeywordsAcceptsAnyCountry(t *testing.T) {
	tests := []struct {
		country string
		code    string
	}{
		{"India", "SERVICE_UNAVAILABLE"},
		{"IN", "SERVICE_UNAVAILABLE"},
		{"United Kingdom", "SERVICE_UNAVAILABLE"},
		{"usa", "SERVICE_UNAVAILABLE"},
		{"Atlantis", "VALIDATION_ERROR"},
		{"Indïa", "VALIDATION_ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.country, func(t *testing.T) {
			raw, _ := json.Marshal(map[string]any{"projectId": "p", "target": "example.com", "market": map[string]string{"country": tt.country}})
			_, err := handleRankedKeywords(context.Background(), raw, &callEnv{})
			appErr := &appError{}
			if !errors.As(err, &appErr) || appErr.code != tt.code {
				t.Fatalf("country %q: error = %#v, want %s", tt.country, err, tt.code)
			}
		})
	}
}
