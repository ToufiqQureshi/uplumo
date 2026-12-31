package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStrictTransportOnlyOnAnHTTPSAddress(t *testing.T) {
	for https, want := range map[bool]string{true: "max-age=31536000", false: ""} {
		w := httptest.NewRecorder()
		strictTransport(https, http.NotFoundHandler()).ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil))
		if got := w.Header().Get("Strict-Transport-Security"); got != want {
			t.Errorf("https=%v: Strict-Transport-Security = %q, want %q", https, got, want)
		}
	}
}
