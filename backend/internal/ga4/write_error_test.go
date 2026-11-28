package ga4

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/google"
)

// Reconnect and no-access answers must not be 502: the edge proxy replaces
// 502 bodies, and the screen needs the code to offer Reconnect.
func TestWriteErrorKeepsReconnectAndAccessCodesReadable(t *testing.T) {
	for code, want := range map[string]int{
		"ga4_reconnect_required":    http.StatusUnauthorized,
		"gsc_reconnect_required":    http.StatusUnauthorized,
		"ga4_property_inaccessible": http.StatusForbidden,
		"gsc_property_access":       http.StatusForbidden,
		"ga4_upstream_unavailable":  http.StatusBadGateway,
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/x", nil)
		writeError(slog.New(slog.DiscardHandler), recorder, request, reportErr(code, "m"))
		if recorder.Code != want || !strings.Contains(recorder.Body.String(), code) {
			t.Errorf("%s: got %d %s, want %d", code, recorder.Code, recorder.Body.String(), want)
		}
	}
}

func TestOpportunitySearchConsoleErrorsSeparateExpiryFromAccess(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{google.APIError{Status: 401}, "gsc_reconnect_required"},
		{google.APIError{Status: 403, Reason: google.ReasonScopeInsufficient}, "gsc_reconnect_required"},
		{google.APIError{Status: 403, Reason: google.ReasonRateLimited}, "gsc_rate_limited"},
		{google.APIError{Status: 403}, "gsc_property_access"},
		{google.APIError{Status: 403, Reason: google.ReasonServiceDisabled}, "gsc_upstream_unavailable"},
	} {
		var got *reportError
		if !errors.As(mapOpportunityGSCErr(test.err), &got) || got.Code != test.want {
			t.Errorf("%#v -> %#v, want %s", test.err, got, test.want)
		}
	}
}
