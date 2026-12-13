package analyst

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

// fakeReader counts reads; every source answers from fixed data.
type fakeReader struct {
	reads  atomic.Int32
	search *SearchData
	audit  *AuditData
	err    error
}

func (f *fakeReader) Search(context.Context, string, string, []string, Window) (*SearchData, error) {
	f.reads.Add(1)
	return f.search, f.err
}
func (f *fakeReader) Site(context.Context, string, Window) (*SiteData, error) { return nil, nil }
func (f *fakeReader) Rankings(context.Context, string) (*RankData, error)     { return nil, nil }
func (f *fakeReader) Opportunities(context.Context, string, string, time.Time) ([]OpportunityItem, bool, error) {
	return nil, false, nil
}
func (f *fakeReader) Audit(context.Context, string) (*AuditData, error) { return f.audit, nil }
func (f *fakeReader) AIVisibility(context.Context, string, string) (*AIData, error) {
	return nil, nil
}

type fakeMailer struct {
	mu   sync.Mutex
	sent []sent
	fail func(to string) bool
}

type sent struct {
	to, template string
	vars         map[string]string
}

func (m *fakeMailer) SendTransactional(_ context.Context, to, template string, vars map[string]string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil && m.fail(to) {
		return errors.New("loops 500")
	}
	m.sent = append(m.sent, sent{to, template, vars})
	return nil
}

func (m *fakeMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sent)
}

type switchPlans struct{ paid atomic.Bool }

func (p *switchPlans) HasPaidPlan(context.Context, string) (bool, error) { return p.paid.Load(), nil }

type env struct {
	db                 *pgxpool.Pool
	svc                *Service
	reader             *fakeReader
	mail               *fakeMailer
	plans              *switchPlans
	org, user, project string
	clock              atomic.Pointer[time.Time]
}

func (e *env) at(t time.Time) { e.clock.Store(&t) }

func testEnv(t *testing.T) *env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL required")
		}
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := pgdb.Open(t.Context(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if err := database.Migrate(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	suffix := rand.Text()
	e := &env{db: db, org: "rifza-org-" + suffix, user: "rifza-user-" + suffix, project: "rifza-proj-" + suffix,
		mail: &fakeMailer{}, plans: &switchPlans{},
		reader: &fakeReader{search: &SearchData{
			Now: Totals{Clicks: 120}, Before: Totals{Clicks: 100},
			Actions: []SearchAction{{Kind: "losing_page", Page: "https://acme.com/pricing", Impact: 20}},
		}}}
	e.plans.paid.Store(true)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Workspace',$1,now())`, []any{e.org}},
		{`INSERT INTO "user"(id,name,email,email_verified) VALUES($1,'Ana',$2,true)`, []any{e.user, "ana-" + suffix + "@example.test"}},
		{`INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Acme','acme.com')`, []any{e.project, e.org}},
	} {
		if _, err := db.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, e.org)
		_, _ = db.Exec(context.Background(), `DELETE FROM "user" WHERE id=$1`, e.user)
	})
	// Sunday 6 Dec 2026, before Monday's send.
	e.at(time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC))
	e.svc = &Service{DB: db, Reader: e.reader, Plans: e.plans, Mailer: e.mail, TemplateID: "tpl-rifza",
		PublicURL: "https://app.example.test/", Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return *e.clock.Load() }}
	return e
}

func (e *env) enable(t *testing.T, weekday int, to ...string) {
	t.Helper()
	if _, err := e.svc.Save(t.Context(), e.org, e.project, e.user, "owner@example.test", ScheduleInput{Enabled: true, Weekday: weekday, Recipients: to}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) briefs(t *testing.T, trigger string) []string {
	t.Helper()
	rows, err := e.db.Query(t.Context(), `SELECT status FROM go_analyst_briefs WHERE project_id=$1 AND trigger=$2 ORDER BY created_at`, e.project, trigger)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func TestWeeklyBriefIsSentOncePerWeek(t *testing.T) {
	e := testEnv(t)
	e.enable(t, 1, "a@example.test", "B@example.test")
	for _, tc := range []struct {
		name  string
		at    time.Time
		sends int
	}{
		{"before monday 08:00 nothing", time.Date(2026, 12, 7, 7, 59, 0, 0, time.UTC), 0},
		{"monday 08:00 both get it", time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC), 2},
		{"a later tick sends nothing", time.Date(2026, 12, 7, 8, 10, 0, 0, time.UTC), 2},
		{"later that week nothing", time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC), 2},
		{"next monday again", time.Date(2026, 12, 14, 8, 0, 0, 0, time.UTC), 4},
	} {
		e.at(tc.at)
		if _, err := e.svc.RunDue(t.Context()); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := e.mail.count(); got != tc.sends {
			t.Fatalf("%s: sends = %d, want %d", tc.name, got, tc.sends)
		}
	}
	if got := e.reader.reads.Load(); got != 2 {
		t.Fatalf("source reads = %d, want one per week", got)
	}
	first := e.mail.sent[0]
	if first.template != "tpl-rifza" || first.to != "a@example.test" || first.vars["briefUrl"] != "https://app.example.test/p/"+e.project+"/growmy" ||
		first.vars["replyTo"] != "owner@example.test" || first.vars["action1Title"] != "Win back clicks on /pricing" || first.vars["action2Title"] != "-" {
		t.Fatalf("first email = %+v", first)
	}
	for k, v := range first.vars {
		if strings.TrimSpace(v) == "" {
			t.Fatalf("variable %s is empty; Loops rejects it", k)
		}
	}
	if got := e.briefs(t, "schedule"); strings.Join(got, ",") != "sent,sent" {
		t.Fatalf("briefs = %v", got)
	}
}

func TestTurningOnAfterTheDueTimeWaitsForNextWeek(t *testing.T) {
	e := testEnv(t)
	e.at(time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC))
	e.enable(t, 1, "a@example.test")
	if _, err := e.svc.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.mail.count() != 0 {
		t.Fatal("a schedule turned on after Monday 08:00 must not send late")
	}
	e.at(time.Date(2026, 12, 14, 8, 5, 0, 0, time.UTC))
	if _, err := e.svc.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if e.mail.count() != 1 {
		t.Fatalf("sends = %d", e.mail.count())
	}
}

func TestReplicasTickingTogetherSendOnce(t *testing.T) {
	e := testEnv(t)
	e.enable(t, 1, "a@example.test", "b@example.test")
	e.at(time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC))
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := e.svc.RunDue(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if e.mail.count() != 2 || e.reader.reads.Load() != 1 {
		t.Fatalf("sends = %d reads = %d, want 2 and 1", e.mail.count(), e.reader.reads.Load())
	}
}

func TestFailedRecipientIsRetriedAloneThenGivesUp(t *testing.T) {
	e := testEnv(t)
	e.mail.fail = func(to string) bool { return to == "bad@example.test" }
	e.enable(t, 1, "good@example.test", "bad@example.test")
	at := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	for range maxAttempts + 2 {
		e.at(at)
		if _, err := e.svc.RunDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		at = at.Add(3 * time.Hour)
	}
	if e.mail.count() != 1 {
		t.Fatalf("good recipient got %d emails, want 1", e.mail.count())
	}
	if e.reader.reads.Load() != 1 {
		t.Fatalf("a retry rebuilt the brief: reads = %d", e.reader.reads.Load())
	}
	if got := e.briefs(t, "schedule"); strings.Join(got, ",") != "failed" {
		t.Fatalf("briefs = %v", got)
	}
}

func TestBriefIsSkippedWhenPlanEndsScheduleOffOrNothingToSay(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before func(e *env)
	}{
		{"plan ended", func(e *env) { e.plans.paid.Store(false) }},
		{"schedule turned off", func(e *env) {
			_, _ = e.db.Exec(context.Background(), `UPDATE go_analyst_schedules SET enabled=false WHERE project_id=$1`, e.project)
			// Queue as if it had been on at the due time.
			_, _ = e.db.Exec(context.Background(), `INSERT INTO go_analyst_briefs (id, organization_id, project_id, week, trigger, status, recipients, next_attempt_at)
				VALUES ('brief-off-'||$1, $2, $1, $3, 'schedule', 'pending', '{a@example.test}', '2026-12-07')`, e.project, e.org, Week(time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)))
		}},
		{"empty brief", func(e *env) { e.reader.search = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := testEnv(t)
			e.enable(t, 1, "a@example.test")
			tc.before(e)
			e.at(time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC))
			if _, err := e.svc.RunDue(t.Context()); err != nil {
				t.Fatal(err)
			}
			if e.mail.count() != 0 {
				t.Fatal("no email may go out")
			}
			if got := e.briefs(t, "schedule"); strings.Join(got, ",") != "skipped" {
				t.Fatalf("briefs = %v", got)
			}
		})
	}
}

func TestNothingRunsWithoutEmailConfigured(t *testing.T) {
	e := testEnv(t)
	e.enable(t, 1, "a@example.test")
	e.svc.TemplateID = ""
	e.at(time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC))
	if n, err := e.svc.RunDue(t.Context()); n != 0 || err != nil || e.reader.reads.Load() != 0 {
		t.Fatalf("ran without email: n=%d err=%v reads=%d", n, err, e.reader.reads.Load())
	}
	if _, err := e.svc.Save(t.Context(), e.org, e.project, e.user, "", ScheduleInput{Enabled: true, Weekday: 1, Recipients: []string{"a@example.test"}}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("save err = %v", err)
	}
}

func TestSaveRules(t *testing.T) {
	e := testEnv(t)
	for _, tc := range []struct {
		name string
		in   ScheduleInput
		want error
	}{
		{"bad weekday", ScheduleInput{Weekday: 7}, ValidationError("")},
		{"on without recipients", ScheduleInput{Enabled: true, Weekday: 1}, ValidationError("")},
		{"bad address", ScheduleInput{Weekday: 1, Recipients: []string{"nope"}}, ValidationError("")},
		{"off with no recipients is fine", ScheduleInput{Weekday: 2}, nil},
	} {
		_, err := e.svc.Save(t.Context(), e.org, e.project, e.user, "", tc.in)
		if _, isInvalid := errors.AsType[ValidationError](err); (tc.want != nil) != isInvalid {
			t.Errorf("%s: err = %v", tc.name, err)
		}
	}
	e.plans.paid.Store(false)
	if _, err := e.svc.Save(t.Context(), e.org, e.project, e.user, "", ScheduleInput{Enabled: true, Weekday: 1, Recipients: []string{"a@example.test"}}); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("free plan save err = %v", err)
	}
	if _, err := e.svc.Save(t.Context(), "other-org", e.project, e.user, "", ScheduleInput{Weekday: 1}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other workspace save err = %v", err)
	}
}

func TestPreviewIsReusedForAnHour(t *testing.T) {
	e := testEnv(t)
	first, err := e.svc.Preview(t.Context(), e.org, e.project)
	if err != nil || first.Brief == nil || first.Status != StatusReady {
		t.Fatalf("preview = %+v, %v", first, err)
	}
	again, err := e.svc.Preview(t.Context(), e.org, e.project)
	if err != nil || again.ID != first.ID || e.reader.reads.Load() != 1 {
		t.Fatalf("second preview id=%s reads=%d err=%v", again.ID, e.reader.reads.Load(), err)
	}
	e.at(e.clock.Load().Add(previewReuse + time.Minute))
	if _, err := e.svc.Preview(t.Context(), e.org, e.project); err != nil || e.reader.reads.Load() != 2 {
		t.Fatalf("after an hour reads=%d err=%v", e.reader.reads.Load(), err)
	}
	if e.mail.count() != 0 {
		t.Fatal("a preview must never email")
	}
	ov, err := e.svc.Overview(t.Context(), e.org, e.project)
	if err != nil || ov.Latest == nil || len(ov.History) != 2 || !ov.Available || !ov.Allowed {
		t.Fatalf("overview = %+v, %v", ov, err)
	}
	e.plans.paid.Store(false)
	if _, err := e.svc.Preview(t.Context(), e.org, e.project); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("free preview err = %v", err)
	}
}

func TestFailingSourceIsLeftOut(t *testing.T) {
	e := testEnv(t)
	e.reader.err = errors.New("google is down")
	b, err := e.svc.Build(t.Context(), e.org, e.project, *e.clock.Load())
	if err != nil || b.Sources.SearchConsole || !b.Empty {
		t.Fatalf("brief = %+v, %v", b, err)
	}
}

func TestHandlerRoutes(t *testing.T) {
	e := testEnv(t)
	mux := http.NewServeMux()
	withOrg := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithProjectOrganization(r.Context(), e.org)
			ctx = auth.WithUser(ctx, auth.User{ID: e.user, Email: "owner@example.test"})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	pass := func(h http.Handler) http.Handler { return h }
	Mount(mux, Deps{Service: e.svc, WithSession: withOrg, WithProjectAccess: pass, Logger: slog.New(slog.DiscardHandler)})
	call := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+e.project+"/analyst/"+path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := call("schedule", `{"enabled":true,"weekday":1,"recipients":["a@example.test"]}`); rec.Code != http.StatusOK {
		t.Fatalf("save = %d %s", rec.Code, rec.Body)
	}
	rec := call("overview", `{}`)
	var ov Overview
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); rec.Code != http.StatusOK || err != nil || !ov.Schedule.Enabled || ov.Schedule.NextSendAt == nil {
		t.Fatalf("overview = %d %s", rec.Code, rec.Body)
	}
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"schedule", `{"weekday":9}`, http.StatusBadRequest},
		{"schedule", `not json`, http.StatusBadRequest},
		{"preview", `{}`, http.StatusOK},
	} {
		if rec := call(tc.path, tc.body); rec.Code != tc.code {
			t.Errorf("%s %s = %d %s", tc.path, tc.body, rec.Code, rec.Body)
		}
	}
	e.plans.paid.Store(false)
	if rec := call("preview", `{}`); rec.Code != http.StatusOK {
		// The preview made above is reused, but the plan check comes first.
		if rec.Code != http.StatusPaymentRequired {
			t.Fatalf("free preview = %d", rec.Code)
		}
	} else {
		t.Fatal("a free plan got a preview")
	}
	nilMux := http.NewServeMux()
	Mount(nilMux, Deps{WithSession: withOrg, WithProjectAccess: pass})
	rec = httptest.NewRecorder()
	nilMux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/x/analyst/overview", bytes.NewBufferString(`{}`)))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil service = %d", rec.Code)
	}
}

// Codex review on #400: with more enabled schedules than one read holds,
// every due schedule is still queued, not only the first page.
func TestEveryDueScheduleIsQueuedPastOnePage(t *testing.T) {
	e := testEnv(t)
	e.enable(t, 1, "a@example.test")
	projects := []string{e.project}
	for i := range 3 {
		id := fmt.Sprintf("%s-extra-%d", e.project, i)
		if _, err := e.db.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Extra','extra.com')`, id, e.org); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.Save(t.Context(), e.org, id, e.user, "owner@example.test", ScheduleInput{Enabled: true, Weekday: 1, Recipients: []string{"a@example.test"}}); err != nil {
			t.Fatal(err)
		}
		projects = append(projects, id)
	}
	// One schedule is not due on Monday: a page that queues nothing must not
	// stop or repeat the scan.
	friday := e.project + "-extra-friday"
	if _, err := e.db.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Friday','friday.com')`, friday, e.org); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Save(t.Context(), e.org, friday, e.user, "owner@example.test", ScheduleInput{Enabled: true, Weekday: 5, Recipients: []string{"a@example.test"}}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	if err := e.svc.queuePages(t.Context(), now, 1); err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_analyst_briefs WHERE project_id = ANY($1) AND week = $2 AND trigger = 'schedule'`,
		projects, Week(now)).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if queued != len(projects) {
		t.Fatalf("queued %d of %d due schedules", queued, len(projects))
	}
}
