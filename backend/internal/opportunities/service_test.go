package opportunities

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/billing"
	"github.com/toufiqqureshi/uplumo/backend/internal/gsc"
)

// expectedCredits is what a full run for n opportunities bills at the fake's
// prices: the overview and queued SERPs, then three page reads per search.
func expectedCredits(n int) (int64, int64) {
	a := 0.012 + 0.00012*float64(n) + float64(n)*0.0006
	b := float64(3*n) * 0.00015
	return billing.CreditsForUSD(a), billing.CreditsForUSD(b)
}

func TestOpeningTheTabNeverBuysAnything(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	ctx := t.Context()
	for range 3 {
		o, err := fx.svc.Overview(ctx, fx.org, fx.project)
		if err != nil {
			t.Fatal(err)
		}
		if !o.Allowed || o.Schedule.Enabled || o.Schedule.NextRun != "" || !o.FreeRunAvailable || len(o.Opportunities) != 0 {
			t.Fatalf("a fresh website: %+v", o)
		}
		if o.Schedule.MaxCredits != int(billing.OpportunityRunMaxCredits(5, true)) || o.Schedule.MaxCredits != 23 {
			t.Fatalf("shown maximum = %d, want the hold sum 23 for 5 opportunities", o.Schedule.MaxCredits)
		}
		if o.Credits == nil || *o.Credits != 5000 {
			t.Fatalf("credits = %v", o.Credits)
		}
	}
	if _, err := fx.svc.Proofs(ctx, fx.org, fx.project); err != nil {
		t.Fatal(err)
	}
	labs, post, get, parse, paid := fx.dfs.counts()
	if labs+post+get+parse+paid != 0 || fx.src.inputsCalls != 0 || fx.usageRows() != 0 || fx.balance() != 5000 {
		t.Fatalf("opening the tab bought something: %d/%d/%d/%d, search reads %d", labs, post, get, parse, fx.src.inputsCalls)
	}
}

func TestAScheduleThatIsOffNeverRunsAnything(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	fx.useFree()
	ticker := &Ticker{Service: fx.svc, Logger: fx.svc.Logger}
	// Never saved, then saved as off.
	for _, save := range []bool{false, true} {
		if save {
			if _, err := fx.svc.SetSchedule(t.Context(), fx.org, fx.project, false, 3); err != nil {
				t.Fatal(err)
			}
		}
		for _, at := range []time.Time{wednesday, wednesday.AddDate(0, 0, 7), wednesday.AddDate(0, 0, 30)} {
			fx.now = at
			sum, err := ticker.Tick(t.Context())
			if err != nil || sum.Started != 0 || sum.Candidates != 0 {
				t.Fatalf("tick = %+v, %v", sum, err)
			}
		}
	}
	fx.svc.Wait()
	if labs, post, _, parse, paid := fx.dfs.counts(); labs+post+parse+paid != 0 || fx.src.inputsCalls != 0 {
		t.Fatal("a schedule that is off made a provider call")
	}
}

func TestOneRunBuysExactlyTheCountedCalls(t *testing.T) {
	for _, n := range []int{2, 5, 10} {
		t.Run(fmt.Sprintf("%d opportunities", n), func(t *testing.T) {
			fx := newFixture(t, fixtureOptions{limit: n, credits: 5000})
			fx.useFree()
			run := fx.runScheduled()

			labs, post, get, parse, paid := fx.dfs.counts()
			if labs != 1 || post != 1 || fx.dfs.postTasks != n || get != n || parse != 3*n {
				t.Fatalf("calls: overview %d, task_post %d (%d tasks), task_get %d, page reads %d; want 1, 1 (%d), %d, %d", labs, post, fx.dfs.postTasks, get, parse, n, n, 3*n)
			}
			if paid != 1+n+3*n || fx.usageRows() != paid {
				t.Fatalf("billed tasks = %d, usage rows = %d, want %d: 1 overview + %d SERPs + %d reads", paid, fx.usageRows(), 1+n+3*n, n, 3*n)
			}
			if fx.dfs.poisonedPages != 0 {
				t.Fatalf("%d SERP tasks left resolve_poisoned_results on, which bills one more page each", fx.dfs.poisonedPages)
			}
			for _, u := range fx.dfs.parsed {
				if strings.Contains(u, "example.com") {
					t.Fatalf("the customer's own site was read as a competitor: %s", u)
				}
			}
			if len(fx.dfs.labsKeywords[0]) != n {
				t.Fatalf("overview carried %d keywords, want all %d in one task", len(fx.dfs.labsKeywords[0]), n)
			}
			a, b := expectedCredits(n)
			if run.Status != RunCompleted || run.Free || int64(run.CreditsCharged) != a+b || run.Opportunities != n {
				t.Fatalf("run = %+v, want completed, paid %d credits, %d cards", run, a+b, n)
			}
			// Never more than the maximum shown before the run.
			if run.MaxCredits != int(billing.OpportunityRunMaxCredits(n, true)) || run.CreditsCharged > run.MaxCredits {
				t.Fatalf("charged %d of a shown maximum %d", run.CreditsCharged, run.MaxCredits)
			}
			if got := 5000 - fx.balance(); got != int64(run.CreditsCharged) {
				t.Fatalf("balance fell by %d, the run says %d", got, run.CreditsCharged)
			}
			cards := fx.opportunities()
			if len(cards) != n {
				t.Fatalf("cards = %d, want exactly the plan's %d", len(cards), n)
			}
			c := cards[0]
			if c.Enrichment == nil || c.Enrichment.SerpStatus != PartOK || c.Enrichment.Volume == nil || c.Enrichment.Intent != "commercial" ||
				len(c.Enrichment.Competitors) != 3 || !c.Enrichment.Features.PeopleAlsoAsk || len(c.Enrichment.TopResults) != 5 {
				t.Fatalf("enrichment = %+v", c.Enrichment)
			}
			if len(c.Steps) == 0 || len(c.Steps) > 3 || c.Action != ActionEditPage {
				t.Fatalf("steps = %v action %s", c.Steps, c.Action)
			}
		})
	}
}

// Business reads 30 pages inside one hold. They go in parallel (at most five at
// once) so a slow provider does not cut the last ones short, and the counted
// calls, usage rows and charge stay exactly those of a serial run.
func TestPageReadsRunInParallelAndStayExact(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 10, credits: 5000})
	fx.useFree()
	fx.dfs.parseDelay = 150 * time.Millisecond
	start := time.Now()
	run := fx.runScheduled()
	elapsed := time.Since(start)

	_, _, _, parse, paid := fx.dfs.counts()
	if parse != 30 || paid != 41 || fx.usageRows() != 41 {
		t.Fatalf("page reads %d, billed tasks %d, usage rows %d; want 30, 41, 41", parse, paid, fx.usageRows())
	}
	if fx.dfs.maxInflight < 2 || fx.dfs.maxInflight > parseConcurrency {
		t.Fatalf("most reads at once = %d, want 2 to %d", fx.dfs.maxInflight, parseConcurrency)
	}
	if elapsed > 30*150*time.Millisecond/2 {
		t.Fatalf("30 reads of 150 ms took %v: they did not run in parallel", elapsed)
	}
	a, b := expectedCredits(10)
	if run.Status != RunCompleted || int64(run.CreditsCharged) != a+b || run.CreditsCharged != 31 {
		t.Fatalf("run = %+v, want 31 credits", run)
	}
	for _, c := range fx.opportunities() {
		if len(c.Enrichment.Competitors) != 3 {
			t.Fatalf("%s has %d competitor pages, want all 3 read", c.Query, len(c.Enrichment.Competitors))
		}
	}
}

func TestTheFirstRunIsFreeOnceEver(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	ctx := t.Context()
	run, err := fx.svc.StartFreeRun(ctx, fx.org, fx.project, "user-1")
	if err != nil {
		t.Fatal(err)
	}
	if !run.Free || run.Trigger != TriggerFreeButton || run.MaxCredits != 23 {
		t.Fatalf("claimed run = %+v", run)
	}
	fx.svc.Wait()
	done, _ := fx.svc.Store.Run(ctx, fx.org, fx.project, run.ID)
	if done.Status != RunCompleted || done.CreditsCharged != 0 || done.Opportunities != 5 {
		t.Fatalf("free run = %+v", done)
	}
	if fx.balance() != 5000 {
		t.Fatalf("a free run charged %d credits", 5000-fx.balance())
	}
	// Our cost is still recorded at the spend guard and at the provider.
	if usd := fx.providerSpendUSD(); math.Abs(usd-(0.012+0.0006+0.003+0.00225)) > 1e-6 {
		t.Fatalf("recorded provider spend = $%v, want the run's real cost $0.01785", usd)
	}
	if fx.usageRows() != 1+5+15 {
		t.Fatalf("usage rows = %d, want 21", fx.usageRows())
	}
	o, _ := fx.svc.Overview(ctx, fx.org, fx.project)
	if o.FreeRunAvailable {
		t.Fatal("the tab still offers the free run")
	}
	// Same week: the week is taken. Next week: the free run is used.
	if _, err := fx.svc.StartFreeRun(ctx, fx.org, fx.project, "user-1"); !errors.Is(err, ErrWeekTaken) {
		t.Fatalf("second click, same week = %v, want ErrWeekTaken", err)
	}
	fx.now = wednesday.AddDate(0, 0, 7)
	if _, err := fx.svc.StartFreeRun(ctx, fx.org, fx.project, "user-1"); !errors.Is(err, ErrFreeRunUsed) {
		t.Fatalf("second free run, later week = %v, want ErrFreeRunUsed", err)
	}
	if _, err := fx.svc.Store.LatestRun(ctx, fx.org, fx.project); err != nil {
		t.Fatal(err)
	}
	// Deleting the website and adding it again with the same domain in the same
	// workspace does not give another free run.
	if _, err := fx.pool.Exec(ctx, `DELETE FROM projects WHERE id = $1`, fx.project); err != nil {
		t.Fatal(err)
	}
	fx.project = "opp-proj-again-" + fx.project[9:]
	fx.insertProject(fx.org, fx.project, "WWW.Example.com", 2840, "en")
	fx.now = wednesday.AddDate(0, 0, 14)
	if _, err := fx.svc.StartFreeRun(ctx, fx.org, fx.project, "user-1"); !errors.Is(err, ErrFreeRunUsed) {
		t.Fatalf("re-created website = %v, want ErrFreeRunUsed", err)
	}
	// A different workspace's site of the same name is its own customer.
	other := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	if _, err := other.svc.StartFreeRun(ctx, other.org, other.project, ""); err != nil {
		t.Fatalf("another workspace: %v", err)
	}
	other.svc.Wait()
}

// A customer on a paid plan with no credits left still gets the free run: it
// reserves nothing and charges nothing, and our cost is still recorded.
func TestTheFreeRunNeedsNoCredits(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 0})
	run, err := fx.svc.StartFreeRun(t.Context(), fx.org, fx.project, "u")
	if err != nil {
		t.Fatal(err)
	}
	fx.svc.Wait()
	done, _ := fx.svc.Store.Run(t.Context(), fx.org, fx.project, run.ID)
	if done.Status != RunCompleted || done.CreditsCharged != 0 || done.Opportunities != 5 || !done.Free {
		t.Fatalf("free run with 0 credits = %+v", done)
	}
	if fx.balance() != 0 || fx.usageRows() != 21 || math.Abs(fx.providerSpendUSD()-0.01785) > 1e-6 {
		t.Fatalf("balance %d, usage rows %d, spend $%v", fx.balance(), fx.usageRows(), fx.providerSpendUSD())
	}
	// The same workspace's next, paid, run is skipped for lack of credits.
	fx.now = wednesday.AddDate(0, 0, 7)
	if _, err := fx.pool.Exec(t.Context(), `DELETE FROM go_opportunity_enrichment_cache WHERE project_id = $1`, fx.project); err != nil {
		t.Fatal(err)
	}
	if next := fx.runScheduled(); next.Status != RunSkipped || next.SkipReason != SkipNotEnoughCredits {
		t.Fatalf("paid run with 0 credits = %+v", next)
	}
}

func TestDoubleClickAndTwoServersMakeOneRun(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	var wins, lost atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := fx.svc.StartFreeRun(t.Context(), fx.org, fx.project, "u"); err == nil {
				wins.Add(1)
			} else if errors.Is(err, ErrWeekTaken) || errors.Is(err, ErrFreeRunUsed) {
				lost.Add(1)
			} else {
				t.Errorf("click: %v", err)
			}
		})
	}
	wg.Wait()
	fx.svc.Wait()
	if wins.Load() != 1 || lost.Load() != 7 {
		t.Fatalf("clicks: %d won, %d refused; want 1 and 7", wins.Load(), lost.Load())
	}
	if labs, post, _, _, _ := fx.dfs.counts(); labs != 1 || post != 1 {
		t.Fatalf("overview %d, task_post %d: a double click bought twice", labs, post)
	}

	// Two server instances ticking at once, the same website, the same week.
	fx2 := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	fx2.useFree()
	if _, err := fx2.svc.SetSchedule(t.Context(), fx2.org, fx2.project, true, 3); err != nil {
		t.Fatal(err)
	}
	fx2.now = wednesday.AddDate(0, 0, 7).Add(-6 * time.Hour) // next Wednesday 06:00
	var started atomic.Int64
	var wg2 sync.WaitGroup
	for range 6 {
		wg2.Go(func() {
			sum, err := (&Ticker{Service: fx2.svc, Logger: fx2.svc.Logger}).Tick(t.Context())
			if err != nil {
				t.Error(err)
			}
			started.Add(int64(sum.Started))
		})
	}
	wg2.Wait()
	fx2.svc.Wait()
	if started.Load() != 1 {
		t.Fatalf("started = %d, want one run per website per week", started.Load())
	}
	if labs, post, _, _, _ := fx2.dfs.counts(); labs != 1 || post != 1 {
		t.Fatalf("overview %d, task_post %d with six schedulers", labs, post)
	}
	var runs int
	if err := fx2.pool.QueryRow(t.Context(), `SELECT count(*) FROM go_opportunity_runs WHERE project_id = $1`, fx2.project).Scan(&runs); err != nil || runs != 1 {
		t.Fatalf("run rows = %d, %v", runs, err)
	}
}

// The Billing forecast counts switched-on schedules: the exact maximum per run
// times the runs in the period, minus the website's free run.
func TestScheduledCreditsForecast(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	ctx := t.Context()
	until := time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC) // runs on Dec 10, 17, 24, 31
	got, err := fx.svc.ScheduledCredits(ctx, fx.org, until)
	if err != nil || got != 0 {
		t.Fatalf("no schedule = %d, %v; want 0", got, err)
	}
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, int(time.Thursday)); err != nil {
		t.Fatal(err)
	}
	if got, _ := fx.svc.ScheduledCredits(ctx, fx.org, until); got != 3*23 {
		t.Fatalf("free run unused: %d credits, want 3 runs x 23 (the first is free)", got)
	}
	fx.useFree()
	if got, _ := fx.svc.ScheduledCredits(ctx, fx.org, until); got != 4*23 {
		t.Fatalf("free run used: %d credits, want 4 runs x 23", got)
	}
	if got, _ := fx.svc.ScheduledCredits(ctx, fx.org, wednesday.Add(time.Hour)); got != 0 {
		t.Fatalf("before the first run: %d credits, want 0", got)
	}
	other := newFixture(t, fixtureOptions{limit: 5})
	if got, _ := other.svc.ScheduledCredits(ctx, other.org, until); got != 0 {
		t.Fatalf("another workspace's forecast = %d, want 0", got)
	}
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, false, int(time.Thursday)); err != nil {
		t.Fatal(err)
	}
	if got, _ := fx.svc.ScheduledCredits(ctx, fx.org, until); got != 0 {
		t.Fatalf("switched off = %d, want 0", got)
	}
}

func TestSchedulerOnlyRunsOnTheChosenDayAfterItIsDue(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	ctx := t.Context()
	// Switched on, on Wednesday, for Wednesday: today is not run, next week is.
	view, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, int(time.Wednesday))
	if err != nil {
		t.Fatal(err)
	}
	if !view.Enabled || view.NextRun != "2026-12-16" || view.MaxCredits != int(billing.OpportunityRunMaxCredits(2, true)) {
		t.Fatalf("view = %+v", view)
	}
	tick := func(at time.Time) TickSummary {
		fx.now = at
		sum, err := (&Ticker{Service: fx.svc, Logger: fx.svc.Logger}).Tick(ctx)
		if err != nil {
			t.Fatal(err)
		}
		fx.svc.Wait()
		return sum
	}
	for _, at := range []time.Time{wednesday, wednesday.AddDate(0, 0, 3), wednesday.AddDate(0, 0, 7).Add(-7 * time.Hour)} { // before Wednesday 06:00
		if s := tick(at); s.Started != 0 {
			t.Fatalf("tick at %v started %d", at, s.Started)
		}
	}
	if s := tick(wednesday.AddDate(0, 0, 7).Add(-6 * time.Hour)); s.Started != 1 {
		t.Fatalf("the chosen day at 06:00 UTC: %+v", s)
	}
	if s := tick(wednesday.AddDate(0, 0, 7)); s.Started != 0 {
		t.Fatalf("the same week again started %d", s.Started)
	}
	// The day before, the tab says what it will cost.
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, int(time.Thursday)); err != nil {
		t.Fatal(err)
	}
	// This week already had its run, so moving the day waits for next week.
	o, _ := fx.svc.Overview(ctx, fx.org, fx.project)
	if o.Schedule.NextRun != "2026-12-24" || o.Schedule.NextRunTomorrow {
		t.Fatalf("schedule = %+v", o.Schedule)
	}
	fx.now = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	o, _ = fx.svc.Overview(ctx, fx.org, fx.project)
	if o.Schedule.NextRun != "2026-12-24" || !o.Schedule.NextRunTomorrow {
		t.Fatalf("the day before the run: %+v", o.Schedule)
	}
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, 7); err == nil {
		t.Fatal("a day 7 was accepted")
	}
}

func TestARunWithoutEnoughCreditsIsSkippedWholeAndFree(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 20}) // the run can charge 23
	fx.useFree()
	run := fx.runScheduled()
	if run.Status != RunSkipped || run.SkipReason != SkipNotEnoughCredits || run.CreditsCharged != 0 || run.Opportunities != 0 {
		t.Fatalf("run = %+v", run)
	}
	if labs, post, get, parse, paid := fx.dfs.counts(); labs+post+get+parse+paid != 0 || fx.usageRows() != 0 {
		t.Fatal("a skipped run still called the provider")
	}
	if fx.balance() != 20 || fx.providerSpendUSD() != 0 {
		t.Fatalf("balance %d, spend $%v: nothing may be held or charged", fx.balance(), fx.providerSpendUSD())
	}
	o, _ := fx.svc.Overview(t.Context(), fx.org, fx.project)
	if o.LatestRun == nil || o.LatestRun.SkipReason != SkipNotEnoughCredits {
		t.Fatalf("the tab must say the run was skipped: %+v", o.LatestRun)
	}
	// The free run is not wasted by a skip (here: nothing to suggest yet).
	fx2 := newFixture(t, fixtureOptions{limit: 5, credits: 3})
	fx2.src.inputs = strikingInputs(0)
	if _, err := fx2.svc.StartFreeRun(t.Context(), fx2.org, fx2.project, ""); err != nil {
		t.Fatal(err)
	}
	fx2.svc.Wait()
	if used, _ := fx2.svc.Store.FreeRunUsed(t.Context(), fx2.org, "example.com"); used {
		t.Fatal("a skipped free run used up the free run")
	}
	if labs, _, _, _, _ := fx2.dfs.counts(); labs != 0 {
		t.Fatal("a skipped free run called the provider")
	}
}

func TestTheSpendGuardIsTheLastWord(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	fx.useFree()
	// The pre-check passes, then the credits are gone before the hold.
	fx.svc.Credits = fixedBalance(5000)
	if _, err := fx.pool.Exec(t.Context(), `UPDATE go_billing_credits SET balance_credits = 3 WHERE organization_id = $1`, fx.org); err != nil {
		t.Fatal(err)
	}
	run := fx.runScheduled()
	if run.Status != RunSkipped || run.SkipReason != SkipNotEnoughCredits || run.CreditsCharged != 0 {
		t.Fatalf("run = %+v", run)
	}
	if labs, post, _, _, _ := fx.dfs.counts(); labs+post != 0 {
		t.Fatal("the provider was called without a hold")
	}
}

type fixedBalance int64

func (f fixedBalance) GetBalance(context.Context, string) (int64, error) {
	return int64(f), nil
}

func TestTheSameSearchIsNotBoughtTwiceInSevenDays(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	first := fx.runScheduled()
	if first.CreditsCharged == 0 {
		t.Fatal("the first run should have been paid")
	}
	spent := fx.balance()
	fx.now = wednesday.AddDate(0, 0, 7)
	second := fx.runScheduled()
	if second.Status != RunCompleted || second.CreditsCharged != 0 || second.Opportunities != 2 {
		t.Fatalf("second run = %+v", second)
	}
	if labs, post, get, parse, _ := fx.dfs.counts(); labs != 1 || post != 1 || get != 2 || parse != 6 {
		t.Fatalf("calls after the cached week: %d/%d/%d/%d, want the first run's 1/1/2/6", labs, post, get, parse)
	}
	if fx.balance() != spent {
		t.Fatal("a cache hit charged credits")
	}
	c := fx.opportunities()[0]
	if c.Enrichment == nil || c.Enrichment.SerpStatus != PartOK || len(c.Enrichment.Competitors) != 3 {
		t.Fatalf("the cached detail was lost: %+v", c.Enrichment)
	}
	// After seven days it is bought again.
	if _, err := fx.pool.Exec(t.Context(), `UPDATE go_opportunity_enrichment_cache SET fetched_at = now() - interval '8 days' WHERE project_id = $1`, fx.project); err != nil {
		t.Fatal(err)
	}
	fx.now = wednesday.AddDate(0, 0, 14)
	fx.runScheduled()
	if labs, _, _, _, _ := fx.dfs.counts(); labs != 2 {
		t.Fatalf("overview calls = %d, want a fresh purchase after the cache expired", labs)
	}
	// Another website with the same search shares nothing.
	other := fx.project + "-b"
	fx.insertProject(fx.org, other, "other.example", 2840, "en")
	got, err := fx.svc.Store.CachedEnrichment(t.Context(), fx.org, other, []string{"kw0"}, 2840, "en", cacheTTL)
	if err != nil || len(got) != 0 {
		t.Fatalf("cache of another website = %v, %v", got, err)
	}
}

func TestUnsupportedMarketsSkipTheirCalls(t *testing.T) {
	t.Run("no SERP market means no paid call at all", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000, location: 999999, language: "en"})
		fx.useFree()
		run := fx.runScheduled()
		if run.Status != RunCompleted || run.CreditsCharged != 0 || run.MaxCredits != 0 || run.Opportunities != 5 {
			t.Fatalf("run = %+v", run)
		}
		if labs, post, get, parse, paid := fx.dfs.counts(); labs+post+get+parse+paid != 0 {
			t.Fatal("DataForSEO was asked about a market it does not serve")
		}
		if c := fx.opportunities()[0]; c.Enrichment != nil || len(c.Steps) != 1 {
			t.Fatalf("the card keeps its Search Console step only: %+v", c)
		}
	})
	t.Run("a market without Labs skips only the overview", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 5, credits: 5000, location: 2044, language: "en"}) // Bahamas: Google Ads data only
		fx.useFree()
		run := fx.runScheduled()
		labs, post, get, parse, paid := fx.dfs.counts()
		if labs != 0 || post != 1 || get != 5 || parse != 15 || paid != 5+15 {
			t.Fatalf("calls = %d/%d/%d/%d billed %d", labs, post, get, parse, paid)
		}
		if run.MaxCredits != int(billing.OpportunityRunMaxCredits(5, false)) || run.CreditsCharged > run.MaxCredits || run.CreditsCharged == 0 {
			t.Fatalf("run = %+v", run)
		}
		if e := fx.opportunities()[0].Enrichment; e.LabsStatus != PartUnsupported || e.Volume != nil || e.SerpStatus != PartOK {
			t.Fatalf("enrichment = %+v", e)
		}
	})
}

func TestOneFailedPurchaseNeverHidesTheOthersOrRetries(t *testing.T) {
	t.Run("one SERP fails", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 3, credits: 5000})
		fx.useFree()
		fx.dfs.failSerpFor["kw1"] = true
		run := fx.runScheduled()
		if run.Status != RunCompleted || run.Opportunities != 3 {
			t.Fatalf("run = %+v", run)
		}
		labs, post, get, parse, _ := fx.dfs.counts()
		if labs != 1 || post != 1 || get != 3 || parse != 6 {
			t.Fatalf("calls %d/%d/%d/%d: the failed SERP must not be read again or replaced (want 1/1/3/6)", labs, post, get, parse)
		}
		states := map[string]string{}
		for _, c := range fx.opportunities() {
			states[c.Query] = c.Enrichment.SerpStatus
		}
		if states["kw1"] != PartUnavailable || states["kw0"] != PartOK || states["kw2"] != PartOK {
			t.Fatalf("states = %v", states)
		}
		// The failed keyword is not cached, so next week may try it again.
		got, _ := fx.svc.Store.CachedEnrichment(t.Context(), fx.org, fx.project, []string{"kw0", "kw1", "kw2"}, 2840, "en", cacheTTL)
		if len(got) != 2 || got["kw1"] != nil {
			t.Fatalf("cached = %v", got)
		}
		if run.CreditsCharged > run.MaxCredits {
			t.Fatalf("charged %d over the maximum %d", run.CreditsCharged, run.MaxCredits)
		}
	})
	t.Run("the overview fails", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		fx.useFree()
		fx.dfs.failLabs = true
		run := fx.runScheduled()
		if labs, post, _, _, _ := fx.dfs.counts(); labs != 1 || post != 1 || run.Status != RunCompleted {
			t.Fatalf("overview calls %d, task_post %d, run %+v", labs, post, run)
		}
		if e := fx.opportunities()[0].Enrichment; e.LabsStatus != PartUnavailable || e.Volume != nil || e.SerpStatus != PartOK {
			t.Fatalf("enrichment = %+v", e)
		}
	})
	t.Run("every page read fails", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		fx.useFree()
		fx.dfs.failParse = true
		run := fx.runScheduled()
		if _, _, _, parse, _ := fx.dfs.counts(); parse != 6 || run.Status != RunCompleted {
			t.Fatalf("page reads %d (each tried once), run %+v", parse, run)
		}
		if e := fx.opportunities()[0].Enrichment; len(e.Competitors) != 0 || e.SerpStatus != PartOK {
			t.Fatalf("enrichment = %+v", e)
		}
	})
	t.Run("Search Console fails", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		fx.src.err = errors.New("google is down")
		run := fx.runScheduled()
		if run.Status != RunFailed || run.CreditsCharged != 0 {
			t.Fatalf("run = %+v", run)
		}
		if labs, _, _, _, _ := fx.dfs.counts(); labs != 0 {
			t.Fatal("bought data with nothing to enrich")
		}
		if used, _ := fx.svc.Store.FreeRunUsed(t.Context(), fx.org, "example.com"); used {
			t.Fatal("a failed read used up the free run")
		}
	})
	t.Run("Search Console not connected", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		fx.src.inputs = func() *gsc.OpportunityInputs { return &gsc.OpportunityInputs{} }
		if run := fx.runScheduled(); run.Status != RunSkipped || run.SkipReason != SkipNotConnected {
			t.Fatalf("run = %+v", run)
		}
	})
	t.Run("not enough data", func(t *testing.T) {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		fx.src.inputs = strikingInputs(0)
		if run := fx.runScheduled(); run.Status != RunSkipped || run.SkipReason != SkipNotEnoughData || fx.balance() != 5000 {
			t.Fatalf("run = %+v", run)
		}
	})
}

func TestDoneAndIgnoredAreNotSuggestedAgainForEightWeeks(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	ctx := t.Context()
	fx.runScheduled()
	cards := fx.opportunities()
	if cards[0].Query != "kw0" || cards[1].Query != "kw1" {
		t.Fatalf("first cards = %s, %s", cards[0].Query, cards[1].Query)
	}
	if _, err := fx.svc.SetStatus(ctx, fx.org, fx.project, cards[0].ID, StatusDone); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.SetStatus(ctx, fx.org, fx.project, cards[1].ID, StatusIgnored); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.SetStatus(ctx, fx.org, fx.project, cards[1].ID, "later"); err == nil {
		t.Fatal("an unknown status was accepted")
	}
	fx.now = wednesday.AddDate(0, 0, 7)
	fx.runScheduled()
	next := fx.opportunities()
	if len(next) != 2 || next[0].Query != "kw2" || next[1].Query != "kw3" {
		t.Fatalf("week two = %+v: done and ignored searches came back", next)
	}
	// After eight weeks the ignored card may come back; a card put back to
	// "new" is a normal card again.
	if _, err := fx.pool.Exec(ctx, `UPDATE go_opportunities SET status_at = $2 WHERE id = $1`, cards[1].ID, fx.now.AddDate(0, 0, -63)); err != nil {
		t.Fatal(err)
	}
	if _, err := fx.svc.SetStatus(ctx, fx.org, fx.project, cards[0].ID, StatusNew); err != nil {
		t.Fatal(err)
	}
	keys, err := fx.svc.Store.SettledKeys(ctx, fx.org, fx.project, fx.now.Add(-settledFor))
	if err != nil || len(keys) != 0 {
		t.Fatalf("settled keys = %v, %v; want none after eight weeks or when put back", keys, err)
	}
}

func TestTheProofComparesDoneCardsWithSearchConsoleAfterFourWeeks(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	fx.useFree()
	ctx := t.Context()
	fx.runScheduled()
	card := fx.opportunities()[0]
	fx.src.metrics = func(q, page string) (gsc.PageMetrics, bool, error) {
		if q != "kw0" || page != "https://example.com/p0" {
			t.Errorf("proof read %q on %q", q, page)
		}
		if fx.src.metricCalls == 1 {
			return gsc.PageMetrics{Clicks: 10, Impressions: 900, Position: 12}, true, nil
		}
		return gsc.PageMetrics{Clicks: 40, Impressions: 1000, Position: 4}, true, nil
	}
	if _, err := fx.svc.SetStatus(ctx, fx.org, fx.project, card.ID, StatusDone); err != nil {
		t.Fatal(err)
	}
	if proofs, _ := fx.svc.Proofs(ctx, fx.org, fx.project); len(proofs) != 0 {
		t.Fatalf("a card done today has no proof yet: %+v", proofs)
	}
	o, _ := fx.svc.Overview(ctx, fx.org, fx.project)
	if o.HasProofs {
		t.Fatal("the proof card must stay hidden until four weeks")
	}
	if _, err := fx.pool.Exec(ctx, `UPDATE go_opportunities SET status_at = now() - interval '5 weeks' WHERE id = $1`, card.ID); err != nil {
		t.Fatal(err)
	}
	fx.now = time.Now().UTC()
	proofs, err := fx.svc.Proofs(ctx, fx.org, fx.project)
	if err != nil || len(proofs) != 1 {
		t.Fatalf("proofs = %+v, %v", proofs, err)
	}
	p := proofs[0]
	if p.Before.Position != 12 || p.Before.Source != "search_console" || p.After == nil || p.After.Position != 4 || p.After.Clicks != 40 || !p.Improved {
		t.Fatalf("proof = %+v", p)
	}
	if labs, _, _, _, _ := fx.dfs.counts(); labs != 1 {
		t.Fatal("a proof must only read Search Console")
	}
}

func TestPlanNumbersDecideWhatARunHolds(t *testing.T) {
	ctx := t.Context()
	fx := newFixture(t, fixtureOptions{limit: 0, credits: 5000})
	o, err := fx.svc.Overview(ctx, fx.org, fx.project)
	if err != nil || o.Allowed || o.FreeRunAvailable || o.Schedule.MaxCredits != 0 {
		t.Fatalf("the Free plan: %+v, %v", o, err)
	}
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, 2); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("schedule on the Free plan = %v", err)
	}
	if _, err := fx.svc.StartFreeRun(ctx, fx.org, fx.project, ""); !errors.Is(err, ErrPlanRequired) {
		t.Fatalf("free run on the Free plan = %v", err)
	}
	// A plan that lapses after the schedule was set: its run is skipped, not billed.
	fx.plan.n = 5
	fx.useFree()
	if _, err := fx.svc.SetSchedule(ctx, fx.org, fx.project, true, 3); err != nil {
		t.Fatal(err)
	}
	fx.plan.n = 0
	if run := fx.runScheduled(); run.Status != RunSkipped || run.SkipReason != SkipPlanRequired {
		t.Fatalf("run = %+v", run)
	}
	if labs, _, _, _, _ := fx.dfs.counts(); labs != 0 || fx.src.inputsCalls != 0 {
		t.Fatal("a lapsed plan bought data")
	}
	for n, want := range map[int]int{2: 20, 5: 23, 10: 31} {
		fx.plan.n = n
		o, _ := fx.svc.Overview(ctx, fx.org, fx.project)
		if o.WeeklyLimit != n || o.Schedule.MaxCredits != want {
			t.Fatalf("plan with %d: limit %d, shown maximum %d, want %d", n, o.WeeklyLimit, o.Schedule.MaxCredits, want)
		}
	}
}

func TestAnotherWorkspaceSeesAndChangesNothing(t *testing.T) {
	a := newFixture(t, fixtureOptions{limit: 5, credits: 5000})
	a.useFree()
	a.runScheduled()
	card := a.opportunities()[0]
	if _, err := a.svc.SetSchedule(t.Context(), a.org, a.project, true, 2); err != nil {
		t.Fatal(err)
	}

	bOrg, bProject := "opp-org-b-"+a.project, "opp-proj-b-"+a.project
	a.insertOrg(bOrg)
	a.insertProject(bOrg, bProject, "other.example", 2840, "en")
	ctx := t.Context()
	svc := a.svc
	for name, call := range map[string]func() error{
		"overview of A's project as B": func() error { _, err := svc.Overview(ctx, bOrg, a.project); return err },
		"schedule of A's project as B": func() error { _, err := svc.SetSchedule(ctx, bOrg, a.project, false, 1); return err },
		"free run of A's project as B": func() error { _, err := svc.StartFreeRun(ctx, bOrg, a.project, ""); return err },
		"A's card through B's project": func() error { _, err := svc.SetStatus(ctx, bOrg, bProject, card.ID, StatusDone); return err },
		"A's card through A's project as B": func() error {
			_, err := svc.SetStatus(ctx, bOrg, a.project, card.ID, StatusIgnored)
			return err
		},
		"proofs of A's project as B": func() error { _, err := svc.Proofs(ctx, bOrg, a.project); return err },
	} {
		if err := call(); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s = %v, want ErrNotFound", name, err)
		}
	}
	if o, err := svc.Overview(ctx, bOrg, bProject); err != nil || len(o.Opportunities) != 0 || o.LatestRun != nil || o.Schedule.Enabled {
		t.Fatalf("B sees A's rows: %+v, %v", o, err)
	}
	if got, _ := svc.Store.Opportunity(ctx, a.org, a.project, card.ID); got.Status != StatusNew {
		t.Fatalf("A's card was changed by B: %+v", got)
	}
	if s, _ := svc.Store.Schedule(ctx, a.org, a.project); !s.Enabled || s.Weekday != 2 {
		t.Fatalf("A's schedule was changed by B: %+v", s)
	}
	if got, _ := svc.Store.CachedEnrichment(ctx, bOrg, a.project, []string{"kw0"}, 2840, "en", cacheTTL); len(got) != 0 {
		t.Fatal("A's bought data was read through B")
	}
	if err := svc.Store.CacheEnrichment(ctx, bOrg, a.project, "kw0", 2840, "en", &Enrichment{}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.Store.CachedEnrichment(ctx, a.org, a.project, []string{"kw0"}, 2840, "en", cacheTTL); got["kw0"] != nil && got["kw0"].SerpStatus == "" {
		t.Fatal("B wrote into A's cache")
	}
}

// A free run a restart cut short before it saved anything cost the customer
// nothing, so the free run comes back; one that saved cards keeps it used.
func TestAnInterruptedFreeRunGivesTheFreeRunBack(t *testing.T) {
	for _, saved := range []bool{false, true} {
		fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
		ctx := t.Context()
		run, err := fx.svc.Store.ClaimRun(ctx, ClaimInput{Org: fx.org, ProjectID: fx.project, Week: Week(fx.now), Trigger: TriggerFreeButton, SiteKey: "example.com"})
		if err != nil || !run.Free {
			t.Fatalf("claim = %+v, %v", run, err)
		}
		if saved {
			if err := fx.svc.Store.SaveOpportunities(ctx, fx.org, fx.project, run.ID, []NewOpportunity{{Candidate: Candidate{Kind: KindStriking, Query: "q", DedupeKey: "q:q", Impact: 1}, Steps: []string{"x"}}}); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := fx.pool.Exec(ctx, `UPDATE go_opportunity_runs SET started_at = $2 WHERE id = $1`, run.ID, fx.now.Add(-3*time.Hour)); err != nil {
			t.Fatal(err)
		}
		sum, err := (&Ticker{Service: fx.svc, Logger: fx.svc.Logger}).Tick(ctx)
		if err != nil || sum.Interrupt != 1 {
			t.Fatalf("tick = %+v, %v", sum, err)
		}
		used, _ := fx.svc.Store.FreeRunUsed(ctx, fx.org, "example.com")
		if used == !saved {
			t.Fatalf("saved cards = %v but free run used = %v", saved, used)
		}
	}
}

func TestInterruptedRunsAreClosedAndNeverRestarted(t *testing.T) {
	fx := newFixture(t, fixtureOptions{limit: 2, credits: 5000})
	ctx := t.Context()
	run, err := fx.svc.Store.ClaimRun(ctx, ClaimInput{Org: fx.org, ProjectID: fx.project, Week: Week(fx.now), Trigger: TriggerSchedule, SiteKey: "example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fx.pool.Exec(ctx, `UPDATE go_opportunity_runs SET started_at = $2 WHERE id = $1`, run.ID, fx.now.Add(-3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := fx.svc.Store.FinishRun(ctx, fx.org, "someone-elses-run", RunCompleted, "", "", 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := (&Ticker{Service: fx.svc, Logger: fx.svc.Logger}).Tick(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := fx.svc.Store.Run(ctx, fx.org, fx.project, run.ID)
	if got.Status != RunFailed || got.Error == "" {
		t.Fatalf("run = %+v", got)
	}
	if _, err := fx.svc.Store.ClaimRun(ctx, ClaimInput{Org: fx.org, ProjectID: fx.project, Week: Week(fx.now), Trigger: TriggerSchedule, SiteKey: "example.com"}); !errors.Is(err, ErrWeekTaken) {
		t.Fatalf("the interrupted week was started again: %v", err)
	}
}
