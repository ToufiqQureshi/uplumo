package aisearch

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestTrackingFailureNeverShowsStorageWrappers(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("run postgres transaction: %w", errTrackingBusy), 409, "check_running"},
		{fmt.Errorf("run postgres transaction: %w", errTrackingPlan), 402, "payment_required"},
		{fmt.Errorf("load: %w", errTrackingMissing), 404, "not_found"},
		{fmt.Errorf("wrap: %w", badRequest("Choose a country.")), 400, "invalid_request"},
		{errors.New("dial tcp 10.0.0.1: connection refused"), 500, "internal"},
	} {
		status, code, message := trackingFailure(tc.err)
		if status != tc.status || code != tc.code {
			t.Errorf("trackingFailure(%v) = %d %s, want %d %s", tc.err, status, code, tc.status, tc.code)
		}
		for _, leak := range []string{"postgres", "transaction", "dial tcp", "wrap:", "load:"} {
			if strings.Contains(message, leak) {
				t.Errorf("message %q leaks %q", message, leak)
			}
		}
	}
}
