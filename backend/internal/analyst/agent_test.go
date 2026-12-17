package analyst

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/auth"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/openrouter"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend"
)

const explained = `{"summary":"Clicks rose; fix the pricing page first.","findings":[{"ref":"f1","why":"Pricing is where buyers decide.","next":"Rewrite its title in Fix it."},{"ref":"f99","why":"made up","next":"made up"},{"ref":"f01","why":"padded ref","next":"padded ref"}]}`

func reportReply(text string) openrouter.Result {
	return openrouter.Result{Text: text, Usage: openrouter.Usage{CostUSD: 0.004}}
}

// fakeAudits records the audits GrowMy starts and answers their status.
type fakeAudits struct {
	mu      sync.Mutex
	started []string
	status  string
	fail    error
}

func (f *fakeAudits) Start(_ context.Context, _, _, _, startURL string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return "", f.fail
	}
	f.started = append(f.started, startURL)
	return fmt.Sprintf("aud_%d", len(f.started)), nil
}

func (f *fakeAudits) Status(context.Context, string, string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status, nil
}

func (f *fakeAudits) starts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started)
}

func newAgentEnv(t *testing.T, steps ...openrouter.Result) (*chatEnv, *fakeAudits) {
	t.Helper()
	c := newChatEnv(t, steps...)
	audits := &fakeAudits{status: "running"}
	c.svc.Audits = audits
	c.reader.search.Trend = []DayPoint{{Date: "2026-11-09", Clicks: 4, Impressions: 90}, {Date: "2026-11-10", Clicks: 6, Impressions: 120}}
	return c, audits
}

func TestOwnerWritesThisWeeksReportOnce(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	state, err := c.svc.Reports(t.Context(), c.org, c.project)
	if err != nil || state.Latest != nil || !state.CanWrite {
		t.Fatalf("before = %+v, %v", state, err)
	}
	state, err = c.svc.WriteReport(t.Context(), c.org, c.project)
	if err != nil || state.Latest == nil || state.CanWrite {
		t.Fatalf("after = %+v, %v", state, err)
	}
	r := state.Latest.Report
	if r.Summary != "Clicks rose; fix the pricing page first." || len(r.Findings) == 0 || r.Findings[0].Why != "Pricing is where buyers decide." || r.Findings[0].Next == "" {
		t.Fatalf("report = %+v", r)
	}
	if len(r.Trend) != 2 || r.Trend[1].Clicks != 6 || state.Latest.Credits <= 0 || state.Latest.Trigger != ReportByOwner {
		t.Fatalf("trend %+v, credits %d", r.Trend, state.Latest.Credits)
	}
	if req := c.llm.reqs[0]; !req.JSONObject || req.Provider == nil || !req.Provider.RequireParameters {
		t.Fatalf("the report must ask for JSON from providers that honour it: %+v", req)
	}
	if len(c.meter.holds) != 1 || !c.meter.holds[0].rifza || len(c.llm.reqs[0].Tools) != 0 {
		t.Fatalf("holds = %+v; want one model call on GrowMy credits, without tools", c.meter.holds)
	}
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil || c.llm.calls() != 1 {
		t.Fatalf("a second write paid again: calls %d, %v", c.llm.calls(), err)
	}
}

func TestConcurrentReportWritesPayOnce(t *testing.T) {
	c, _ := newAgentEnv(t)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 8 {
		wg.Go(func() {
			<-start
			_, _ = c.svc.WriteReport(t.Context(), c.org, c.project)
		})
	}
	close(start)
	wg.Wait()
	if c.llm.calls() != 1 {
		t.Fatalf("model calls = %d, want 1", c.llm.calls())
	}
}

func TestAReportKeepsOnlyWhatTheDataSays(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply("Sure! Here is your report: clicks are great."))
	state, err := c.svc.WriteReport(t.Context(), c.org, c.project)
	if err != nil || state.Latest == nil {
		t.Fatal(err)
	}
	r := state.Latest.Report
	if r.Summary != r.Headline || r.Findings[0].Why != "" {
		t.Fatalf("text that is not the JSON asked for was kept: %+v", r)
	}
}

func TestAWeekWithNothingToSayCostsNothing(t *testing.T) {
	c, _ := newAgentEnv(t)
	c.reader.search = nil
	state, err := c.svc.WriteReport(t.Context(), c.org, c.project)
	if err != nil || state.Latest == nil || state.Latest.Credits != 0 || c.llm.calls() != 0 {
		t.Fatalf("empty week = %+v, calls %d, %v", state.Latest, c.llm.calls(), err)
	}
}

func TestOutOfCreditsTheReportFailsAndCanBeRetried(t *testing.T) {
	c, _ := newAgentEnv(t)
	c.meter.refuse = spend.ErrNoRifzaCredits
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); !errors.Is(err, spend.ErrNoRifzaCredits) {
		t.Fatalf("err = %v", err)
	}
	state, _ := c.svc.Reports(t.Context(), c.org, c.project)
	if state.Current == nil || state.Current.Status != StatusFailed || !strings.Contains(state.Current.Error, "GrowMy credits") || !state.CanWrite {
		t.Fatalf("state = %+v", state.Current)
	}
	c.meter.refuse = nil
	state, err := c.svc.WriteReport(t.Context(), c.org, c.project)
	if err != nil || state.Latest == nil || state.Current != nil {
		t.Fatalf("retry = %+v, %v", state, err)
	}
}

func TestStaffReportsAreSponsored(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	c.svc.AddOnStatus = func(context.Context, string) (AddOn, error) { return AddOn{Active: true, Unlimited: true}, nil }
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil {
		t.Fatal(err)
	}
	if !c.meter.holds[0].sponsored || c.meter.holds[0].rifza {
		t.Fatalf("hold = %+v", c.meter.holds[0])
	}
}

func TestTheJobWritesOneReportPerWeekAndNeverRetriesAPaidFailure(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	if n, err := c.svc.RunReports(t.Context()); err != nil || n != 0 {
		t.Fatalf("without the add-on: %d, %v", n, err)
	}
	for _, access := range []struct {
		name    string
		until   time.Time
		credits int
	}{
		{"ended", c.svc.now().Add(-time.Hour), 1000},
		{"no credits left", c.svc.now().Add(24 * time.Hour), 0},
	} {
		if _, err := c.db.Exec(t.Context(), `INSERT INTO go_rifza_access (organization_id, active_until, credits_left) VALUES ($1, $2, $3)
			ON CONFLICT (organization_id) DO UPDATE SET active_until = EXCLUDED.active_until, credits_left = EXCLUDED.credits_left`, c.org, access.until, access.credits); err != nil {
			t.Fatal(err)
		}
		if n, _ := c.svc.RunReports(t.Context()); n != 0 {
			t.Fatalf("%s: the job wrote %d reports", access.name, n)
		}
	}
	if _, err := c.db.Exec(t.Context(), `UPDATE go_rifza_access SET active_until = $2, credits_left = 1000 WHERE organization_id = $1`, c.org, c.svc.now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n, err := c.svc.RunReports(t.Context()); err != nil || n != 1 {
		t.Fatalf("first run: %d, %v", n, err)
	}
	if n, _ := c.svc.RunReports(t.Context()); n != 0 || c.llm.calls() != 1 {
		t.Fatalf("second run wrote %d, calls %d", n, c.llm.calls())
	}
	state, _ := c.svc.Reports(t.Context(), c.org, c.project)
	if state.Latest == nil || state.Latest.Trigger != ReportByJob {
		t.Fatalf("state = %+v", state.Latest)
	}
	// Next week, out of credits: it fails once and is not tried again.
	c.at(c.svc.now().Add(7 * 24 * time.Hour))
	c.meter.refuse = spend.ErrNoRifzaCredits
	if _, err := c.db.Exec(t.Context(), `UPDATE go_rifza_access SET active_until = $2 WHERE organization_id = $1`, c.org, c.svc.now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, _ = c.svc.RunReports(t.Context())
	_, _ = c.svc.RunReports(t.Context())
	var tries int
	if err := c.db.QueryRow(t.Context(), `SELECT count(*) FROM go_growmy_reports WHERE project_id = $1 AND week = $2`, c.project, Week(c.svc.now())).Scan(&tries); err != nil || tries != 1 {
		t.Fatalf("rows for the week = %d, %v", tries, err)
	}
	if c.llm.calls() != 1 {
		t.Fatalf("model calls = %d", c.llm.calls())
	}
}

func TestAStoppedReportCanBeWrittenAgain(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	if _, err := c.db.Exec(t.Context(), `INSERT INTO go_growmy_reports (id, organization_id, project_id, week, trigger, status, created_at) VALUES ('rpt_old', $1, $2, $3, 'job', 'running', $4)`,
		c.org, c.project, Week(c.svc.now()), c.svc.now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	state, _ := c.svc.Reports(t.Context(), c.org, c.project)
	if state.Current == nil || state.Current.Status != StatusFailed || !state.CanWrite {
		t.Fatalf("stale = %+v", state)
	}
	state, err := c.svc.WriteReport(t.Context(), c.org, c.project)
	if err != nil || state.Latest == nil {
		t.Fatalf("rewrite = %+v, %v", state, err)
	}
}

func TestGrowMyProposesAnAuditAndRunsItOnlyAfterApproval(t *testing.T) {
	c, audits := newAgentEnv(t, reportReply(explained))
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil {
		t.Fatal(err)
	}
	tasks, err := c.svc.Tasks(t.Context(), c.org, c.project)
	if err != nil || len(tasks) != 1 || tasks[0].Kind != TaskSiteAudit || tasks[0].Status != TaskProposed || !strings.Contains(tasks[0].Reason, "no site audit") {
		t.Fatalf("tasks = %+v, %v", tasks, err)
	}
	if audits.starts() != 0 {
		t.Fatal("an audit started before the owner approved it")
	}
	// Another website of the workspace cannot approve it.
	other := c.project + "-b"
	if _, err := c.db.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name,domain) VALUES($1,$2,'Other','other.com')`, other, c.org); err != nil {
		t.Fatal(err)
	}
	if _, err := c.svc.ApproveTask(t.Context(), c.org, other, c.user, tasks[0].ID); !errors.Is(err, ErrTaskNotOpen) {
		t.Fatalf("other website = %v", err)
	}
	// Another workspace cannot approve it.
	if _, err := c.svc.ApproveTask(t.Context(), "another-org", c.project, c.user, tasks[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other workspace = %v", err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _ = c.svc.ApproveTask(t.Context(), c.org, c.project, c.user, tasks[0].ID) })
	}
	wg.Wait()
	if audits.starts() != 1 || audits.started[0] != "https://acme.com" {
		t.Fatalf("started = %v, want one audit of https://acme.com", audits.started)
	}
	tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project)
	if tasks[0].Status != TaskRunning || tasks[0].RefID != "aud_1" {
		t.Fatalf("running = %+v", tasks[0])
	}
	audits.status = "completed"
	tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project)
	if tasks[0].Status != TaskDone {
		t.Fatalf("done = %+v", tasks[0])
	}
}

func TestARecentAuditIsNotProposedAgain(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	c.reader.audit = &AuditData{CompletedAt: c.svc.now().Add(-48 * time.Hour), Pages: 20}
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil {
		t.Fatal(err)
	}
	if tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project); len(tasks) != 0 {
		t.Fatalf("tasks = %+v", tasks)
	}
	c.reader.audit.CompletedAt = c.svc.now().Add(-40 * 24 * time.Hour)
	if _, err := c.db.Exec(t.Context(), `DELETE FROM go_growmy_reports WHERE project_id = $1`, c.project); err != nil {
		t.Fatal(err)
	}
	c.llm.steps = []openrouter.Result{reportReply(explained)}
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil {
		t.Fatal(err)
	}
	if tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project); len(tasks) != 1 || !strings.Contains(tasks[0].Reason, "last site audit") {
		t.Fatalf("an old audit was not proposed again: %+v", tasks)
	}
}

// A website with no address cannot be audited, so GrowMy proposes no audit
// for it: neither from the report nor from the chat.
func TestNoAuditIsProposedForAWebsiteWithoutAnAddress(t *testing.T) {
	c, audits := newAgentEnv(t,
		reportReply(explained),
		askTools(toolCall("propose_site_audit", `{"reason":"Find broken pages"}`)),
		openrouter.Result{Text: "Add your website's address first.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	if _, err := c.db.Exec(t.Context(), `UPDATE projects SET domain = '' WHERE id = $1`, c.project); err != nil {
		t.Fatal(err)
	}
	if _, err := c.svc.WriteReport(t.Context(), c.org, c.project); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ask(t, "k1", "Are my pages broken?", false); err != nil {
		t.Fatal(err)
	}
	if tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project); len(tasks) != 0 || audits.starts() != 0 {
		t.Fatalf("tasks = %+v, starts %d", tasks, audits.starts())
	}
	last := c.llm.reqs[len(c.llm.reqs)-1].Messages
	if got := last[len(last)-1].Content; !strings.Contains(got, "no address yet") {
		t.Fatalf("tool result = %q", got)
	}
}

func TestDismissedAndFailedTasks(t *testing.T) {
	c, audits := newAgentEnv(t)
	if _, err := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "why"); err != nil {
		t.Fatal(err)
	}
	if added, _ := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "again"); added {
		t.Fatal("a second open audit proposal was added")
	}
	tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project)
	tasks, err := c.svc.DismissTask(t.Context(), c.org, c.project, tasks[0].ID)
	if err != nil || tasks[0].Status != TaskDismissed {
		t.Fatalf("dismissed = %+v, %v", tasks, err)
	}
	if _, err := c.svc.ApproveTask(t.Context(), c.org, c.project, c.user, tasks[0].ID); !errors.Is(err, ErrTaskNotOpen) {
		t.Fatalf("approve a dismissed task = %v", err)
	}
	audits.fail = ValidationError("Another site audit is running. Try again when it finishes.")
	if _, err := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "why"); err != nil {
		t.Fatal(err)
	}
	tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project)
	tasks, err = c.svc.ApproveTask(t.Context(), c.org, c.project, c.user, tasks[0].ID)
	if err != nil || tasks[0].Status != TaskFailed || !strings.Contains(tasks[0].Error, "Another site audit") {
		t.Fatalf("failed start = %+v, %v", tasks[0], err)
	}
	// The owner clears a failed task once read; a running one cannot be.
	if tasks, err = c.svc.DismissTask(t.Context(), c.org, c.project, tasks[0].ID); err != nil || tasks[0].Status != TaskDismissed {
		t.Fatalf("dismiss failed = %+v, %v", tasks, err)
	}
	audits.fail = nil
	if _, err := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "why"); err != nil {
		t.Fatal(err)
	}
	tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project)
	if tasks, err = c.svc.ApproveTask(t.Context(), c.org, c.project, c.user, tasks[0].ID); err != nil || tasks[0].Status != TaskRunning {
		t.Fatalf("running = %+v, %v", tasks, err)
	}
	if _, err := c.svc.DismissTask(t.Context(), c.org, c.project, tasks[0].ID); !errors.Is(err, ErrTaskNotOpen) {
		t.Fatalf("dismiss running = %v", err)
	}
}

func TestChatCanProposeAnAuditAndLinksScreens(t *testing.T) {
	c, audits := newAgentEnv(t,
		askTools(toolCall("propose_site_audit", `{"reason":"Find broken pages"}`)),
		openrouter.Result{Text: "I proposed an audit.", Usage: openrouter.Usage{CostUSD: 0.001}},
	)
	if _, err := c.ask(t, "k1", "Are my pages broken?", false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(c.llm.reqs[0].Messages[0].Content, "(/p/"+c.project+"/fix-it)") {
		t.Fatal("the screen links do not carry this website's id")
	}
	tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project)
	if len(tasks) != 1 || tasks[0].Reason != "Find broken pages" || audits.starts() != 0 {
		t.Fatalf("tasks = %+v, starts %d", tasks, audits.starts())
	}
}

func TestAgentRoutes(t *testing.T) {
	c, _ := newAgentEnv(t, reportReply(explained))
	mux := http.NewServeMux()
	withUser := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := auth.WithUser(auth.WithProjectOrganization(r.Context(), c.org), auth.User{ID: c.user})
			h.ServeHTTP(w, r.WithContext(ctx))
		})
	}
	Mount(mux, Deps{Service: c.svc, WithSession: withUser, WithProjectAccess: func(h http.Handler) http.Handler { return h }, Logger: slog.New(slog.DiscardHandler)})
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/projects/"+c.project+"/analyst/"+path, bytes.NewBufferString(body)))
		return rec
	}
	if rec := post("report", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canWrite":true`) {
		t.Fatalf("report = %d %s", rec.Code, rec.Body)
	}
	if rec := post("report/write", `{}`); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Pricing is where buyers decide") {
		t.Fatalf("write = %d %s", rec.Code, rec.Body)
	}
	rec := post("tasks", `{}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"proposed"`) {
		t.Fatalf("tasks = %d %s", rec.Code, rec.Body)
	}
	tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project)
	if rec := post("tasks/approve", fmt.Sprintf(`{"id":%q}`, tasks[0].ID)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status":"running"`) {
		t.Fatalf("approve = %d %s", rec.Code, rec.Body)
	}
	if rec := post("tasks/dismiss", fmt.Sprintf(`{"id":%q}`, tasks[0].ID)); rec.Code != http.StatusBadRequest {
		t.Fatalf("dismiss running = %d %s", rec.Code, rec.Body)
	}
	c.plans.paid.Store(false)
	if rec := post("report", `{}`); rec.Code != http.StatusPaymentRequired {
		t.Fatalf("without the add-on = %d %s", rec.Code, rec.Body)
	}
}

// An audit the owner ran from Site Audit after GrowMy asked for one settles
// the proposal (or a failed start), so GrowMy never asks for done work.
func TestALaterAuditSettlesTheAuditProposal(t *testing.T) {
	cases := []struct {
		name     string
		failed   bool
		auditAge time.Duration // audit completed this long after the task
		want     string
	}{
		{"proposed, audit after", false, time.Hour, TaskDone},
		{"failed, audit after", true, time.Hour, TaskDone},
		{"proposed, audit before", false, -time.Hour, TaskProposed},
		{"failed, audit before", true, -time.Hour, TaskFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, audits := newAgentEnv(t)
			if _, err := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "why"); err != nil {
				t.Fatal(err)
			}
			tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project)
			if tc.failed {
				audits.fail = ValidationError("Add the website's address in the project settings first.")
				if tasks, _ = c.svc.ApproveTask(t.Context(), c.org, c.project, c.user, tasks[0].ID); tasks[0].Status != TaskFailed {
					t.Fatalf("setup = %+v", tasks[0])
				}
			}
			at := tasks[0].CreatedAt.Add(tc.auditAge)
			if _, err := c.db.Exec(t.Context(), `INSERT INTO go_audits (id, project_id, started_by_user_id, start_url, status, completed_at)
				VALUES ($1 || '-aud', $1, $2, 'https://example.invalid', 'completed', $3)`, c.project, c.user, at); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			errs := make([]error, 4)
			for i := range errs {
				wg.Go(func() { _, errs[i] = c.svc.Tasks(t.Context(), c.org, c.project) })
			}
			wg.Wait()
			if err := errors.Join(errs...); err != nil {
				t.Fatal(err)
			}
			tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project)
			got := tasks[0]
			if got.Status != tc.want {
				t.Fatalf("status = %q, want %q", got.Status, tc.want)
			}
			if tc.want == TaskDone && (got.RefID != c.project+"-aud" || got.Error != "" || !got.UpdatedAt.Equal(at)) {
				t.Fatalf("done = %+v", got)
			}
			state, err := c.svc.Reports(t.Context(), c.org, c.project)
			if err != nil || state.LatestAuditAt == nil || !state.LatestAuditAt.Equal(at) {
				t.Fatalf("latestAuditAt = %v, %v", state.LatestAuditAt, err)
			}
		})
	}
}

func TestADismissedProposalStaysDismissedAfterAnAudit(t *testing.T) {
	c, _ := newAgentEnv(t)
	if _, err := c.svc.proposeTask(t.Context(), c.org, c.project, TaskSiteAudit, "why"); err != nil {
		t.Fatal(err)
	}
	tasks, _ := c.svc.Tasks(t.Context(), c.org, c.project)
	if _, err := c.svc.DismissTask(t.Context(), c.org, c.project, tasks[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.db.Exec(t.Context(), `INSERT INTO go_audits (id, project_id, started_by_user_id, start_url, status, completed_at)
		VALUES ($1 || '-aud', $1, $2, 'https://example.invalid', 'completed', $3)`, c.project, c.user, tasks[0].CreatedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if tasks, _ = c.svc.Tasks(t.Context(), c.org, c.project); tasks[0].Status != TaskDismissed {
		t.Fatalf("status = %q", tasks[0].Status)
	}
	if state, err := c.svc.Reports(t.Context(), c.org, c.project); err != nil || state.LatestAuditAt == nil {
		t.Fatalf("state = %+v, %v", state, err)
	}
}

// Seen live 17 Dec 2026: a paid explanation was dropped and the report
// showed the headline twice. Fences or a sentence around the JSON must not
// lose it; text without JSON keeps the rule-written report.
func TestAReportKeepsGrowMysWordsAroundTheJSON(t *testing.T) {
	body := `{"summary":"Clicks doubled.","findings":[{"ref":"f1","why":"W","next":"N"}]}`
	cases := []struct {
		name, text string
		ok         bool
	}{
		{"plain", body, true},
		{"fenced", "```json\n" + body + "\n```", true},
		{"sentence before", "Here is the report:\n" + body, true},
		{"sentence after", body + "\nHope this helps.", true},
		{"no json", "Clicks doubled this week.", false},
		{"empty", "", false},
		{"broken", `{"summary": "Clicks`, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Report{Summary: "headline", Findings: []Finding{{Title: "t"}}}
			if got := applyExplanation(&r, tc.text); got != tc.ok {
				t.Fatalf("ok = %v, want %v", got, tc.ok)
			}
			if tc.ok && (r.Summary != "Clicks doubled." || r.Findings[0].Why != "W" || r.Findings[0].Next != "N") {
				t.Fatalf("report = %+v", r)
			}
			if !tc.ok && (r.Summary != "headline" || r.Findings[0].Why != "") {
				t.Fatalf("an unreadable answer changed the report: %+v", r)
			}
		})
	}
}
