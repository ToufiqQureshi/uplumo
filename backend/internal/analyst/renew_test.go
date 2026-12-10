package analyst

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// member adds a user with role and email to the test workspace.
func (e *env) member(t *testing.T, role, email string) {
	t.Helper()
	id := "rifza-member-" + rand.Text()
	if _, err := e.db.Exec(t.Context(), `INSERT INTO "user"(id,name,email,email_verified) VALUES($1,'M',$2,true)`, id, email); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = e.db.Exec(context.Background(), `DELETE FROM "user" WHERE id=$1`, id) })
	if _, err := e.db.Exec(t.Context(), `INSERT INTO member(id,organization_id,user_id,role,created_at) VALUES($1,$2,$1,$3,now())`, id, e.org, role); err != nil {
		t.Fatal(err)
	}
}

// addOnUntil gives the workspace a GrowMy add-on that ends at until.
func (e *env) addOnUntil(t *testing.T, until time.Time) {
	t.Helper()
	if _, err := e.db.Exec(t.Context(), `INSERT INTO go_rifza_access(organization_id, active_until, credits_left) VALUES($1,$2,100)
		ON CONFLICT (organization_id) DO UPDATE SET active_until = EXCLUDED.active_until`, e.org, until); err != nil {
		t.Fatal(err)
	}
}

func (e *env) reminders(t *testing.T) []string {
	t.Helper()
	var out []string
	e.mail.mu.Lock()
	defer e.mail.mu.Unlock()
	for _, s := range e.mail.sent {
		if s.template == "tpl-renew" {
			out = append(out, s.to+" "+s.vars["timeLeft"])
		}
	}
	slices.Sort(out)
	return out
}

func renewEnv(t *testing.T) *env {
	t.Helper()
	e := testEnv(t)
	e.svc.RenewTemplateID = "tpl-renew"
	e.member(t, "owner", "owner-"+e.org+"@example.test")
	e.member(t, "admin", "admin-"+e.org+"@example.test")
	e.member(t, "member", "member-"+e.org+"@example.test")
	return e
}

func TestRenewalRemindersGoOnceThreeDaysAndOnceOnTheLastDay(t *testing.T) {
	e := renewEnv(t)
	now := *e.clock.Load()
	e.addOnUntil(t, now.Add(10*24*time.Hour))
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 0 {
		t.Fatalf("ten days left: sent %d, %v; want nothing yet", n, err)
	}
	e.addOnUntil(t, now.Add(60*time.Hour))
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 1 {
		t.Fatalf("two and a half days left: emailed %d workspaces, %v", n, err)
	}
	want := []string{"admin-" + e.org + "@example.test 3 days", "owner-" + e.org + "@example.test 3 days"}
	if got := e.reminders(t); !slices.Equal(got, want) {
		t.Fatalf("early reminders = %v, want owner and admin only: %v", got, want)
	}
	if n, _ := e.svc.RemindRenewals(t.Context()); n != 0 {
		t.Fatalf("second pass sent %d more", n)
	}
	e.at(now.Add(50 * time.Hour))
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 1 {
		t.Fatalf("last day: emailed %d, %v", n, err)
	}
	if got := e.reminders(t); len(got) != 4 || !strings.HasSuffix(got[0], "1 day") {
		t.Fatalf("reminders = %v, want a last-day pair", got)
	}
	e.mail.mu.Lock()
	vars := e.mail.sent[len(e.mail.sent)-1].vars
	e.mail.mu.Unlock()
	if vars["renewUrl"] != "https://app.example.test/billing" || vars["workspaceName"] != "Workspace" || vars["analystName"] != Name || vars["endsOn"] == "" {
		t.Fatalf("variables = %v", vars)
	}
	// A renewal moves the end: the next period is reminded again.
	e.addOnUntil(t, now.Add(50*time.Hour+31*24*time.Hour))
	e.at(now.Add(50*time.Hour + 29*24*time.Hour))
	if n, _ := e.svc.RemindRenewals(t.Context()); n != 1 {
		t.Fatalf("renewed period: emailed %d, want its own reminder", n)
	}
}

func TestAnEndedAddOnIsNotReminded(t *testing.T) {
	e := renewEnv(t)
	e.addOnUntil(t, e.clock.Load().Add(-time.Hour))
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 0 || len(e.reminders(t)) != 0 {
		t.Fatalf("ended add-on reminded: %d, %v", n, err)
	}
}

func TestAReminderNobodyGotIsTriedAgain(t *testing.T) {
	e := renewEnv(t)
	e.addOnUntil(t, e.clock.Load().Add(12*time.Hour))
	e.mail.fail = func(string) bool { return true }
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 0 {
		t.Fatalf("all sends failed: %d, %v", n, err)
	}
	e.mail.fail = nil
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 1 || len(e.reminders(t)) != 2 {
		t.Fatalf("retry: %d, %v, %v", n, err, e.reminders(t))
	}
}

func TestReplicasRemindOnce(t *testing.T) {
	e := renewEnv(t)
	e.addOnUntil(t, e.clock.Load().Add(12*time.Hour))
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := e.svc.RemindRenewals(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := e.reminders(t); len(got) != 2 {
		t.Fatalf("four replicas sent %v, want one reminder each to owner and admin", got)
	}
}

func TestOverviewShowsTheAddOn(t *testing.T) {
	e := testEnv(t)
	until := e.clock.Load().Add(5 * 24 * time.Hour)
	e.svc.AddOnStatus = func(_ context.Context, org string) (AddOn, error) {
		if org != e.org {
			t.Errorf("add-on read for %s", org)
		}
		return AddOn{Active: true, ActiveUntil: &until, CreditsLeft: 1200, Pack: AddOnPack{ID: "rifza_30", PriceINR: 5499, Days: 30}}, nil
	}
	o, err := e.svc.Overview(t.Context(), e.org, e.project)
	if err != nil || o.AddOn == nil || !o.AddOn.Active || o.AddOn.CreditsLeft != 1200 || o.AddOn.Pack.PriceINR != 5499 {
		t.Fatalf("overview add-on = %+v, %v", o.AddOn, err)
	}
	e.svc.AddOnStatus = nil
	if o, err := e.svc.Overview(t.Context(), e.org, e.project); err != nil || o.AddOn != nil {
		t.Fatalf("without billing = %+v, %v; want no add-on", o.AddOn, err)
	}
}

func TestNoRemindersWithoutTheTemplate(t *testing.T) {
	e := renewEnv(t)
	e.svc.RenewTemplateID = ""
	e.addOnUntil(t, e.clock.Load().Add(12*time.Hour))
	if n, err := e.svc.RemindRenewals(t.Context()); err != nil || n != 0 || e.mail.count() != 0 {
		t.Fatalf("sent without a template: %d, %v", n, err)
	}
}
