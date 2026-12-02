package sitereport

import (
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
	"github.com/toufiqqureshi/uplumo/backend/internal/branding"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/email"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
	"github.com/toufiqqureshi/uplumo/backend/internal/reports"
)

// loopsFake is a Loops server that records every transactional send.
type loopsFake struct {
	mu   sync.Mutex
	sent []loopsSend
	// fail decides whether the send to this address answers 500.
	fail func(address string) bool
}

type loopsSend struct {
	TransactionalID string            `json:"transactionalId"`
	Email           string            `json:"email"`
	DataVariables   map[string]string `json:"dataVariables"`
}

func (l *loopsFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var got loopsSend
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		http.Error(w, "bad body", http.StatusBadRequest)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fail != nil && l.fail(got.Email) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"secret provider detail"}`))
		return
	}
	l.sent = append(l.sent, got)
	_, _ = w.Write([]byte(`{"success":true}`))
}

func (l *loopsFake) sends() []loopsSend {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]loopsSend(nil), l.sent...)
}

// toServer sends every request the Loops client makes to the fake.
type toServer struct{ host string }

func (t toServer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = "http", t.host
	return http.DefaultTransport.RoundTrip(r)
}

type switchPlans struct{ paid atomic.Bool }

func (p *switchPlans) HasPaidPlan(context.Context, string) (bool, error) { return p.paid.Load(), nil }

type scheduleEnv struct {
	db                         *pgxpool.Pool
	sch                        *Scheduler
	svc                        *Service
	loops                      *loopsFake
	plans                      *switchPlans
	org, user, project, userEm string
	clock                      atomic.Pointer[time.Time]
}

func (e *scheduleEnv) at(t time.Time) { e.clock.Store(&t) }

func scheduleTestEnv(t *testing.T) *scheduleEnv {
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
	e := &scheduleEnv{db: db, org: "sched-org-" + suffix, user: "sched-user-" + suffix, project: "sched-proj-" + suffix, userEm: "ana-" + suffix + "@example.test", loops: &loopsFake{}, plans: &switchPlans{}}
	e.plans.paid.Store(true)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO organization(id,name,slug,created_at) VALUES($1,'Workspace name',$1,now())`, []any{e.org}},
		{`INSERT INTO "user"(id,name,email,email_verified) VALUES($1,'Ana Agent',$2,true)`, []any{e.user, e.userEm}},
		{`INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Acme site','acme.com')`, []any{e.project, e.org}},
	} {
		if _, err := db.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(context.Background(), `DELETE FROM organization WHERE id=$1`, e.org)
		_, _ = db.Exec(context.Background(), `DELETE FROM "user" WHERE id=$1`, e.user)
	})
	e.at(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	now := func() time.Time { return *e.clock.Load() }
	e.svc = &Service{
		Store: Repository{DB: db}, Search: &fakeSearch{data: fullSearch()}, Site: &fakeSite{err: ErrNotConnected},
		Rankings: fakeRanks{data: fullSnapshot().Rankings}, Reports: &reports.Service{Store: reports.Repository{DB: db}}, Now: now,
		Branding: func(context.Context, string) (branding.Branding, bool, error) {
			return branding.Branding{BrandName: "Agency Co", AccentColor: "#7c3aed"}, true, nil
		},
	}
	srv := httptest.NewServer(e.loops)
	t.Cleanup(srv.Close)
	e.sch = &Scheduler{
		DB: db, Reports: e.svc, Plans: e.plans, PublicURL: "https://app.example.test/", TemplateID: "tpl-monthly", Now: now,
		Mailer: email.LoopsClient{APIKey: "test-key", HTTP: &http.Client{Transport: toServer{host: strings.TrimPrefix(srv.URL, "http://")}}},
	}
	return e
}

func (e *scheduleEnv) save(t *testing.T, recipients ...string) {
	t.Helper()
	if _, err := e.sch.Save(t.Context(), e.org, e.project, e.user, e.userEm, ScheduleInput{Layout: searchLayout(), Recipients: recipients, Enabled: true}); err != nil {
		t.Fatal(err)
	}
}

func (e *scheduleEnv) reportCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM reports WHERE project_id=$1`, e.project).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(discard{}, nil)) }

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

func TestMonthlyReportIsDueFromTheFourthAndBuiltOnce(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "Client@Example.test", "second@example.test")
	for _, tc := range []struct {
		name    string
		at      time.Time
		reports int
		sends   int
	}{
		{"before the 4th nothing runs", time.Date(2026, 12, 3, 23, 59, 0, 0, time.UTC), 0, 0},
		{"on the 4th last month is built and emailed", time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), 1, 2},
		{"a later tick does not build or send again", time.Date(2026, 12, 4, 0, 10, 0, 0, time.UTC), 1, 2},
		{"the rest of the month does nothing", time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC), 1, 2},
	} {
		e.at(tc.at)
		if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := e.reportCount(t); got != tc.reports || len(e.loops.sends()) != tc.sends {
			t.Fatalf("%s: reports=%d sends=%d, want %d and %d", tc.name, got, len(e.loops.sends()), tc.reports, tc.sends)
		}
	}
	state, err := e.sch.Get(t.Context(), e.org, e.project)
	if err != nil || state.Schedule == nil || len(state.Schedule.Runs) != 1 || state.Schedule.Runs[0].Status != "sent" || state.Schedule.Runs[0].Month != "2026-11" || state.Schedule.Runs[0].SentAt == nil || state.Schedule.Runs[0].ReportID == nil {
		t.Fatalf("state = %+v, %v", state.Schedule, err)
	}
	if next := *state.Schedule.NextSendAt; next != "2027-01-04" {
		t.Fatalf("next send = %s", next)
	}
}

func TestTwoServersTickingTogetherBuildAndSendOnce(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "a@example.test", "b@example.test")
	e.at(time.Date(2026, 12, 4, 6, 0, 0, 0, time.UTC))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := e.reportCount(t); got != 1 {
		t.Fatalf("reports built = %d, want 1", got)
	}
	seen := map[string]int{}
	for _, s := range e.loops.sends() {
		seen[s.Email]++
	}
	if len(seen) != 2 || seen["a@example.test"] != 1 || seen["b@example.test"] != 1 {
		t.Fatalf("sends = %v", seen)
	}
}

func TestMonthlyEmailCarriesEveryVariable(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "client@example.test")
	e.at(time.Date(2026, 12, 4, 1, 0, 0, 0, time.UTC))
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}
	sends := e.loops.sends()
	if len(sends) != 1 || sends[0].TransactionalID != "tpl-monthly" {
		t.Fatalf("sends = %+v", sends)
	}
	vars := sends[0].DataVariables
	for _, key := range []string{"agencyName", "projectName", "monthLabel", "compareLabel", "line1", "line2", "line3", "reportUrl", "replyTo"} {
		if strings.TrimSpace(vars[key]) == "" {
			t.Fatalf("variable %s is empty: %v", key, vars)
		}
	}
	var token string
	if err := e.db.QueryRow(t.Context(), `SELECT share_token FROM go_report_schedule_runs`+
		` WHERE schedule_id=(SELECT id FROM go_report_schedules WHERE project_id=$1)`, e.project).Scan(&token); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"agencyName": "Agency Co", "projectName": "acme.com", "monthLabel": "November 2026", "compareLabel": "October 2026",
		"reportUrl": "https://app.example.test/s/" + token, "replyTo": e.userEm,
	}
	for key, value := range want {
		if vars[key] != value {
			t.Errorf("%s = %q, want %q", key, vars[key], value)
		}
	}
	if !strings.HasPrefix(vars["line1"], "Clicks from Google: 1,840, up ") || !strings.HasPrefix(vars["line2"], "Keywords in the top 10: ") || vars["line3"] != fillerLine {
		t.Fatalf("lines = %q / %q / %q", vars["line1"], vars["line2"], vars["line3"])
	}
	var title string
	if err := e.db.QueryRow(t.Context(), `SELECT title FROM reports WHERE project_id=$1`, e.project).Scan(&title); err != nil || title != "SEO report · November 2026" {
		t.Fatalf("title = %q, %v", title, err)
	}
}

func TestFailedSendRetriesWithBackoffWithoutRebuildingOrResending(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "ok@example.test", "flaky@example.test")
	var flakyDown atomic.Bool
	flakyDown.Store(true)
	e.loops.fail = func(address string) bool { return address == "flaky@example.test" && flakyDown.Load() }
	start := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	e.at(start)
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}
	var status, lastError string
	var attempts int
	var next time.Time
	read := func() {
		t.Helper()
		if err := e.db.QueryRow(t.Context(), `SELECT status, attempts, last_error, next_attempt_at FROM go_report_schedule_runs
			WHERE schedule_id=(SELECT id FROM go_report_schedules WHERE project_id=$1)`, e.project).Scan(&status, &attempts, &lastError, &next); err != nil {
			t.Fatal(err)
		}
	}
	read()
	if status != "pending" || attempts != 1 || !next.Equal(start.Add(time.Minute)) || e.reportCount(t) != 1 {
		t.Fatalf("after first failure: %s attempts=%d next=%s reports=%d", status, attempts, next, e.reportCount(t))
	}
	if strings.Contains(lastError, "secret") || lastError == "" {
		t.Fatalf("last error must be short and free of provider text: %q", lastError)
	}
	// Too early: nothing is tried.
	e.at(start.Add(30 * time.Second))
	_, _ = e.sch.RunDue(t.Context(), quiet())
	if read(); attempts != 1 {
		t.Fatalf("retried before the backoff: attempts=%d", attempts)
	}
	// Second failure doubles the wait.
	e.at(start.Add(time.Minute))
	_, _ = e.sch.RunDue(t.Context(), quiet())
	if read(); attempts != 2 || !next.Equal(start.Add(3*time.Minute)) {
		t.Fatalf("second failure: attempts=%d next=%s", attempts, next)
	}
	flakyDown.Store(false)
	e.at(start.Add(3 * time.Minute))
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}
	read()
	counts := map[string]int{}
	for _, s := range e.loops.sends() {
		counts[s.Email]++
	}
	if status != "sent" || counts["ok@example.test"] != 1 || counts["flaky@example.test"] != 1 || e.reportCount(t) != 1 {
		t.Fatalf("status=%s sends=%v reports=%d", status, counts, e.reportCount(t))
	}
}

func TestFailedRunStopsAfterTenAttempts(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "down@example.test")
	e.loops.fail = func(string) bool { return true }
	at := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	for range 12 {
		e.at(at)
		_, _ = e.sch.RunDue(t.Context(), quiet())
		at = at.Add(2 * time.Hour)
	}
	var status string
	var attempts int
	if err := e.db.QueryRow(t.Context(), `SELECT status, attempts FROM go_report_schedule_runs`+
		` WHERE schedule_id=(SELECT id FROM go_report_schedules WHERE project_id=$1)`, e.project).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "failed" || attempts != maxRunAttempts || e.reportCount(t) != 1 {
		t.Fatalf("status=%s attempts=%d reports=%d", status, attempts, e.reportCount(t))
	}
}

func TestMonthlyReportsStayOffWithoutATemplate(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "client@example.test")
	e.sch.TemplateID = ""
	e.at(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	if n, err := e.sch.RunDue(t.Context(), quiet()); err != nil || n != 0 {
		t.Fatalf("run = %d, %v", n, err)
	}
	var runs int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_report_schedule_runs`+
		` WHERE schedule_id=(SELECT id FROM go_report_schedules WHERE project_id=$1)`, e.project).Scan(&runs); err != nil {
		t.Fatal(err)
	}
	if runs != 0 || e.reportCount(t) != 0 || len(e.loops.sends()) != 0 {
		t.Fatalf("runs=%d reports=%d sends=%d", runs, e.reportCount(t), len(e.loops.sends()))
	}
	if _, err := e.sch.Save(t.Context(), e.org, e.project, e.user, e.userEm, ScheduleInput{Layout: searchLayout(), Recipients: []string{"a@example.test"}, Enabled: true}); err == nil {
		t.Fatal("saving must say monthly emails are not set up")
	}
}

func TestScheduleNeverSendsAMonthItWasNotActiveFor(t *testing.T) {
	e := scheduleTestEnv(t)
	e.at(time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))
	e.save(t, "late@example.test")
	if n, err := e.sch.RunDue(t.Context(), quiet()); err != nil || n != 0 || len(e.loops.sends()) != 0 {
		t.Fatalf("a schedule saved after the 4th sent last month: n=%d sends=%d err=%v", n, len(e.loops.sends()), err)
	}
	state, err := e.sch.Get(t.Context(), e.org, e.project)
	if err != nil || *state.Schedule.NextSendAt != "2027-01-04" {
		t.Fatalf("next send = %v, %v", state.Schedule, err)
	}
	// Switched off for the 4th, nothing is sent either.
	e.at(time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC))
	if _, err := e.sch.Save(t.Context(), e.org, e.project, e.user, e.userEm, ScheduleInput{Layout: searchLayout(), Recipients: []string{"late@example.test"}, Enabled: false}); err != nil {
		t.Fatal(err)
	}
	e.at(time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC))
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil || len(e.loops.sends()) != 0 {
		t.Fatalf("disabled schedule sent: %v", err)
	}
}

func TestExistingReportTitleGetsANumber(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "client@example.test")
	if _, err := e.svc.Reports.Save(t.Context(), reports.SaveInput{ProjectID: e.project, OrganizationID: e.org, Title: "SEO report · November 2026", Summary: "mine", HTML: "<!doctype html><html><body><p>mine</p></body></html>", CreatedBy: "Ana", CreatedByUserID: e.user}); err != nil {
		t.Fatal(err)
	}
	e.at(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM reports WHERE project_id=$1 AND title='SEO report · November 2026 (2)'`, e.project).Scan(&n); err != nil || n != 1 || len(e.loops.sends()) != 1 {
		t.Fatalf("numbered reports = %d, sends = %d, %v", n, len(e.loops.sends()), err)
	}
}

func TestFreePlanCannotTurnOnAndOtherWorkspacesCannotTouchASchedule(t *testing.T) {
	e := scheduleTestEnv(t)
	e.plans.paid.Store(false)
	in := ScheduleInput{Layout: searchLayout(), Recipients: []string{"client@example.test"}, Enabled: true}
	_, err := e.sch.Save(t.Context(), e.org, e.project, e.user, e.userEm, in)
	if typed, ok := errors.AsType[*Error](err); !ok || typed.Code != "plan_required" || !strings.Contains(typed.Message, "paid plan") {
		t.Fatalf("free plan save = %v", err)
	}
	if state, err := e.sch.Get(t.Context(), e.org, e.project); err != nil || state.Paid || state.Schedule != nil || !state.Available {
		t.Fatalf("free state = %+v, %v", state, err)
	}
	rec := httptest.NewRecorder()
	Deps{}.writeError(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil), err)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d", rec.Code)
	}

	e.plans.paid.Store(true)
	e.save(t, "client@example.test")
	const other = "another-workspace"
	if state, err := e.sch.Get(t.Context(), other, e.project); err != nil || state.Schedule != nil {
		t.Fatalf("other workspace read %+v, %v", state.Schedule, err)
	}
	if _, err := e.sch.Save(t.Context(), other, e.project, e.user, e.userEm, in); !errors.Is(err, ErrProjectNotFound) {
		t.Fatalf("other workspace save = %v", err)
	}
	if err := e.sch.Delete(t.Context(), other, e.project); err != nil {
		t.Fatal(err)
	}
	state, err := e.sch.Get(t.Context(), e.org, e.project)
	if err != nil || state.Schedule == nil || state.Schedule.Recipients[0] != "client@example.test" {
		t.Fatalf("schedule was changed by another workspace: %+v, %v", state.Schedule, err)
	}
	// Saving again replaces the one schedule; deleting removes it.
	e.save(t, "new@example.test")
	var count int
	if err := e.db.QueryRow(t.Context(), `SELECT count(*) FROM go_report_schedules WHERE project_id=$1`, e.project).Scan(&count); err != nil || count != 1 {
		t.Fatalf("schedules = %d, %v", count, err)
	}
	if err := e.sch.Delete(t.Context(), e.org, e.project); err != nil {
		t.Fatal(err)
	}
	if state, _ := e.sch.Get(t.Context(), e.org, e.project); state.Schedule != nil {
		t.Fatal("delete kept the schedule")
	}
}

func TestPlanLostBeforeTheSendDateStopsTheEmail(t *testing.T) {
	e := scheduleTestEnv(t)
	e.save(t, "client@example.test")
	e.plans.paid.Store(false)
	e.at(time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	if _, err := e.sch.RunDue(t.Context(), quiet()); err != nil {
		t.Fatal(err)
	}
	if e.reportCount(t) != 0 || len(e.loops.sends()) != 0 {
		t.Fatalf("a free workspace was emailed: reports=%d sends=%d", e.reportCount(t), len(e.loops.sends()))
	}
}

func TestScheduleRecipientsAreValidated(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   []string
		want []string
		bad  bool
	}{
		{"none", nil, nil, true},
		{"blank", []string{"  "}, nil, true},
		{"no at sign", []string{"client"}, nil, true},
		{"display name", []string{"Bob <bob@example.test>"}, nil, true},
		{"six", []string{"a@x.test", "b@x.test", "c@x.test", "d@x.test", "e@x.test", "f@x.test"}, nil, true},
		{"no dot in the domain", []string{"a@localhost"}, nil, true},
		{"upper case is lowered", []string{" Client@Example.TEST "}, []string{"client@example.test"}, false},
		{"duplicates collapse", []string{"a@x.test", "A@X.test", "b@x.test"}, []string{"a@x.test", "b@x.test"}, false},
		{"six with a duplicate is five", []string{"a@x.test", "b@x.test", "c@x.test", "d@x.test", "e@x.test", "E@x.test"}, []string{"a@x.test", "b@x.test", "c@x.test", "d@x.test", "e@x.test"}, false},
		{"unicode", []string{"Jürgen@Müller.example"}, []string{"jürgen@müller.example"}, false},
		{"too long", []string{strings.Repeat("a", 250) + "@x.test"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeRecipients(tc.in)
			if tc.bad {
				if _, ok := errors.AsType[*Error](err); !ok {
					t.Fatalf("accepted %v: %v", tc.in, got)
				}
				return
			}
			if err != nil || fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Fatalf("got %v, %v want %v", got, err, tc.want)
			}
		})
	}
	if _, err := normalizePrefix(strings.Repeat("é", maxPrefixChars+1)); err == nil {
		t.Fatal("a long title prefix was accepted")
	}
	if p, err := normalizePrefix("  "); err != nil || p != defaultTitlePrefix {
		t.Fatalf("default prefix = %q, %v", p, err)
	}
}

func TestHeadlinesUseTheCoverNumbersAndSkipSmallPercents(t *testing.T) {
	s := fullSnapshot()
	got := headlines(s)
	if len(got) == 0 || !strings.HasPrefix(got[0], "Clicks from Google: 1,840, up 23% from 1,502") {
		t.Fatalf("headlines = %q", got)
	}
	for _, tc := range []struct {
		t    tile
		want string
	}{
		{tile{"Website visitors", 372, 43, true, ""}, "Website visitors: 372, up 765% from 43"},
		{tile{"Clicks from Google", 8, 7, true, ""}, "Clicks from Google: 8, up from 7"},
		{tile{"Clicks from Google", 5, 9, true, ""}, "Clicks from Google: 5, down from 9"},
		{tile{"Clicks from Google", 50, 100, true, ""}, "Clicks from Google: 50, down 50% from 100"},
		{tile{"Clicks from Google", 50, 50, true, ""}, "Clicks from Google: 50, the same as before"},
		{tile{"Clicks from Google", 50, 0, false, ""}, "Clicks from Google: 50"},
	} {
		if got := tc.t.sentence(); got != tc.want {
			t.Errorf("sentence = %q, want %q", got, tc.want)
		}
	}
}
