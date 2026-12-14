package ads

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
	"github.com/toufiqqureshi/uplumo/backend/internal/projects"
)

func TestCampaignApprovalLifecycle(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	draft := e.draft
	now := time.Now().UTC()

	e.expect(e.request("POST", "/campaigns", "https://another.example.invalid", "", draft), 403)
	e.expect(e.request("POST", "/campaigns", DashboardOrigin, "member", draft), 403)
	created := e.post("/campaigns", draft)
	e.expect(created, 200)
	var campaign Campaign
	if err := json.Unmarshal(created.Body.Bytes(), &campaign); err != nil {
		t.Fatal(err)
	}
	if campaign.Provider != ProviderGoogle {
		t.Fatalf("campaign provider = %q, want google", campaign.Provider)
	}
	path := "/campaigns/" + campaign.ID
	codes := make(chan int, 2)
	for range 2 {
		go func() { codes <- e.post(path+"/submit", struct{}{}).Code }()
	}
	first, second := <-codes, <-codes
	if e.google.mutations.Load() != 1 || first+second != 609 {
		t.Fatalf("double submit sent %d mutations, returned %d and %d", e.google.mutations.Load(), first, second)
	}
	e.expect(e.post(path+"/launch", Approval{}), 400)
	approval := Approval{Customer: clientID, Currency: "USD", BudgetMicros: draft.BudgetMicros}
	e.google.doubleBudget.Store(true)
	e.expect(e.post(path+"/launch", approval), 400)
	if e.google.mutations.Load() != 1 {
		t.Fatal("invalid approval or altered budget enabled a campaign")
	}
	e.google.doubleBudget.Store(false)
	e.expect(e.post(path+"/launch", approval), 200)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO projects(id,organization_id,name) VALUES ($1,$2,'Second')`, e.scope.Project+"-second", e.scope.Organization); err != nil {
		t.Fatal(err)
	}
	projectRepo := projects.Repository{DB: e.pool}
	if err := projectRepo.Archive(t.Context(), e.scope.Organization, e.scope.Project, time.Now().UTC().Format(time.RFC3339)); err == nil {
		t.Fatal("archived a project with an enabled ad campaign")
	}
	e.expect(e.post(path+"/pause", struct{}{}), 200)
	e.expect(e.post(path+"/pause", struct{}{}), 200)
	if e.google.mutations.Load() != 3 {
		t.Fatalf("submit, launch and pause sent %d mutations, want 3", e.google.mutations.Load())
	}
	if e.google.noToken.Load() != 0 {
		t.Fatal("a request carried a developer-token header; Google no longer uses one")
	}
	sale := Sale{Stage: "won", Reference: "sale-1", BookedOn: now.Format("2006-01-02"), Revenue: 100_000_000, Refunds: 10_000_000}
	e.expect(e.post(path+"/sales", sale), 200)
	report := e.post(path+"/sync", nil)
	e.expect(report, 200)
	var got Summary
	if err := json.Unmarshal(report.Body.Bytes(), &got); err != nil || got.Profit != nil {
		t.Fatalf("missing costs reported profit: %+v, %v", got, err)
	}
	cost := int64(60_000_000)
	sale.DirectCost = &cost
	e.expect(e.post(path+"/sales", sale), 200)
	report = e.request("GET", path+"/summary", DashboardOrigin, "", nil)
	e.expect(report, 200)
	if err := json.Unmarshal(report.Body.Bytes(), &got); err != nil || got.Profit == nil || *got.Profit != -20_000_000 || got.Sales != 1 {
		t.Fatalf("wrong observed loss: %+v, %v", got, err)
	}
}
