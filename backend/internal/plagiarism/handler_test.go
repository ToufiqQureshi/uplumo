package plagiarism

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
)

func TestTheRoutes(t *testing.T) {
	e := newEnv(t)
	text := words(100)
	mux := http.NewServeMux()
	pass := func(next http.Handler) http.Handler { return next }
	withOrg := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(r.Context(), e.org)))
		})
	}
	Mount(mux, e.svc, slog.New(slog.DiscardHandler), pass, withOrg)
	call := func(method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, "/api/v1/projects/"+e.project+"/content/plagiarism"+path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := call(http.MethodGet, "/price", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"credits":[39,52,`) {
		t.Fatalf("price: %d %s", rec.Code, rec.Body)
	}
	cases := []struct {
		name, body string
		code       int
		want       string
	}{
		{"no idempotency key", `{"text":"x"}`, http.StatusBadRequest, "Refresh the page"},
		{"not json", `nope`, http.StatusBadRequest, "Refresh the page"},
		{"too short", `{"text":"Too short.","credits":39,"idempotencyKey":"k0"}`, http.StatusBadRequest, "at least 60 words"},
		{"stale price", `{"text":"` + text + `","credits":1,"idempotencyKey":"k1"}`, http.StatusConflict, "price_changed"},
		{"a check", `{"text":"` + text + `","credits":39,"idempotencyKey":"k2"}`, http.StatusOK, `"largest":100`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := call(http.MethodPost, "", tc.body)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
}
