package opportunities

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

func testMux(fx *fixture, org string) *http.ServeMux {
	mux := http.NewServeMux()
	Mount(mux, Deps{
		Logger:      fx.svc.Logger,
		Service:     fx.svc,
		WithSession: func(next http.Handler) http.Handler { return next },
		WithProjectAccess: func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				next.ServeHTTP(w, r.WithContext(auth.WithProjectOrganization(r.Context(), org)))
			})
		},
	})
	return mux
}

func call(t *testing.T, mux *http.ServeMux, project, route, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+project+"/opportunities/"+route, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestHandlerAnswersByPlanAndConnection(t *testing.T) {
	free := newFixture(t, fixtureOptions{limit: 0, credits: 5000})
	mux := testMux(free, free.org)
	if code, body := call(t, mux, free.project, "overview", "{}"); code != http.StatusOK || body["allowed"] != false {
		t.Fatalf("overview on the Free plan = %d %v", code, body)
	}
	if code, body := call(t, mux, free.project, "schedule", `{"enabled":true,"weekday":2}`); code != http.StatusPaymentRequired || errorCode(body) != "plan_required" {
		t.Fatalf("schedule on the Free plan = %d %v", code, body)
	}
	if code, _ := call(t, mux, free.project, "run-free", "{}"); code != http.StatusPaymentRequired {
		t.Fatalf("run-free on the Free plan = %d", code)
	}
	if code, _ := call(t, mux, free.project, "schedule", `{"enabled":false,"weekday":9}`); code != http.StatusBadRequest {
		t.Fatalf("a bad weekday = %d", code)
	}
	if code, _ := call(t, mux, free.project, "status", `{"id":"","status":"done"}`); code != http.StatusBadRequest {
		t.Fatalf("an empty id = %d", code)
	}
	if code, _ := call(t, mux, free.project, "status", `not json`); code != http.StatusBadRequest {
		t.Fatalf("bad json = %d", code)
	}
	// Another workspace's project is not found, never an empty success.
	other := testMux(free, "someone-else")
	if code, _ := call(t, other, free.project, "overview", "{}"); code != http.StatusNotFound {
		t.Fatalf("another workspace's overview = %d", code)
	}

	paid := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	paidMux := testMux(paid, paid.org)
	paid.svc.Connections = connected{err: gsc.ErrConnectionNotFound}
	if code, body := call(t, paidMux, paid.project, "run-free", "{}"); code != http.StatusConflict || errorCode(body) != "gsc_not_connected" {
		t.Fatalf("run-free without Search Console = %d %v", code, body)
	}
	if labs, _, _, _, _ := paid.dfs.counts(); labs != 0 {
		t.Fatal("a refused click bought something")
	}
	paid.svc.Connections = connected{}
	if code, body := call(t, paidMux, paid.project, "run-free", "{}"); code != http.StatusOK || body["free"] != true || body["status"] != RunRunning {
		t.Fatalf("run-free = %d %v", code, body)
	}
	paid.svc.Wait()
	if code, body := call(t, paidMux, paid.project, "run-free", "{}"); code != http.StatusConflict || errorCode(body) != "already_ran_this_week" {
		t.Fatalf("second click = %d %v", code, body)
	}
	code, body := call(t, paidMux, paid.project, "overview", "{}")
	cards, _ := body["opportunities"].([]any)
	if code != http.StatusOK || len(cards) != 5 {
		t.Fatalf("overview after the run = %d, %d cards", code, len(cards))
	}
	first := cards[0].(map[string]any)
	if code, body := call(t, paidMux, paid.project, "status", `{"id":"`+first["id"].(string)+`","status":"done"}`); code != http.StatusOK || body["status"] != "done" {
		t.Fatalf("status = %d %v", code, body)
	}
	if code, body := call(t, paidMux, paid.project, "proof", "{}"); code != http.StatusOK || len(body["proofs"].([]any)) != 0 {
		t.Fatalf("proof = %d %v", code, body)
	}
}

func TestHandlerWithoutAServiceAnswers503(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5})
	mux := http.NewServeMux()
	Mount(mux, Deps{Logger: fx.svc.Logger, WithSession: func(h http.Handler) http.Handler { return h },
		WithProjectAccess: func(h http.Handler) http.Handler { return h }})
	if code, _ := call(t, mux, "p", "overview", "{}"); code != http.StatusServiceUnavailable {
		t.Fatalf("code = %d", code)
	}
}

func TestPreviewReturnsPageEvidenceWithoutBuyingOrSavingARun(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 50})
	if code, _ := call(t, testMux(fx, "another-workspace"), fx.project, "preview", `{}`); code != http.StatusNotFound {
		t.Fatalf("another workspace can read the preview: %d", code)
	}
	code, body := call(t, testMux(fx, fx.org), fx.project, "preview", `{"includePages":"example"}`)
	items, _ := body["items"].([]any)
	if code != http.StatusOK || len(items) != 2 {
		t.Fatalf("preview = %d, %v", code, body)
	}
	first := items[0].(map[string]any)
	evidence := first["evidence"].([]any)[0].(map[string]any)
	if first["page"] != "https://example.com/p0" || evidence["query"] != "kw0" || evidence["clicks"] != float64(10) || first["nextStep"] == "" {
		t.Fatalf("first item = %v", first)
	}
	if labs, post, get, parse, paid := fx.dfs.counts(); labs+post+get+parse+paid != 0 || fx.usageRows() != 0 || fx.balance() != 50 || fx.src.inputsCalls != 1 {
		t.Fatal("preview made more than one free analysis or used paid work")
	}
	if run, err := fx.svc.Store.LatestRun(t.Context(), fx.org, fx.project); err != nil || run != nil {
		t.Fatalf("preview saved a weekly run: %v, %v", run, err)
	}
}

func errorCode(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	code, _ := e["code"].(string)
	return code
}
