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

func TestTheRoute(t *testing.T) {
	e := newEnv(t)
	text, _ := article()
	mux := http.NewServeMux()
	pass := func(next http.Handler) http.Handler { return next }
	withOrg := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(r.Context(), e.org)))
		})
	}
	Mount(mux, e.svc, slog.New(slog.DiscardHandler), pass, withOrg)
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+e.project+"/content/plagiarism", bytes.NewBufferString(body)))
		return rec
	}
	cases := []struct {
		name, body string
		code       int
		want       string
	}{
		{"no idempotency key", `{"text":"x"}`, http.StatusBadRequest, "Refresh the page"},
		{"not json", `nope`, http.StatusBadRequest, "Refresh the page"},
		{"too short", `{"text":"Too short.","idempotencyKey":"k0"}`, http.StatusBadRequest, "at least 60 words"},
		{"a check", `{"text":` + quote(text) + `,"idempotencyKey":"k1"}`, http.StatusOK, `"checked":6`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(tc.body)
			if rec.Code != tc.code || !strings.Contains(rec.Body.String(), tc.want) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
}

func quote(s string) string { return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"` }
