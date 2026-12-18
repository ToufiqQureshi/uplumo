package ads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

func TestGoogleRequestsSendNoDeveloperToken(t *testing.T) {
	e := newEnv(t, envOptions{})
	reserve := func(context.Context, int) error { return nil }
	c := Client{BaseURL: e.google.srv.URL, HTTP: e.google.srv.Client()}.Bind("", reserve)
	ids, err := c.Accounts(t.Context(), "fake-provider-token")
	if err != nil || len(ids) != 2 || ids[0] != "1234567890" {
		t.Fatalf("accounts = %v, %v; want the documented list", ids, err)
	}
	if _, err := c.Account(t.Context(), "fake-provider-token", clientID); err != nil {
		t.Fatal(err)
	}
	if e.google.lists.Load() != 1 || e.google.searches.Load() != 1 {
		t.Fatalf("Google saw %d lists and %d searches, want 1 and 1", e.google.lists.Load(), e.google.searches.Load())
	}
	if e.google.noToken.Load() != 0 {
		t.Fatal("a request carried a developer-token header; Google no longer uses one")
	}
}

func TestProjectNotApprovedForLiveAccountsIsExplainedAndNotRetried(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.google.failStatus.Store(http.StatusForbidden)
	e.google.failBody = `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"errors":[{"errorCode":{"authorizationError":"CLOUD_PROJECT_NOT_APPROVED_FOR_PRODUCTION"}}]}]}}`
	rec := e.post("/accounts", map[string]string{"grant": "google-user"})
	e.expect(rec, http.StatusForbidden)
	if !strings.Contains(rec.Body.String(), "ads_pending_access") || !strings.Contains(rec.Body.String(), "pending for live accounts") {
		t.Fatalf("body = %s; want the pending-access message", rec.Body.String())
	}
	if e.google.lists.Load() != 0 || e.opsToday() != 1 {
		t.Fatalf("a refused call was retried: %d ops reserved", e.opsToday())
	}
}

func TestClientWithoutQuotaRefusesToSend(t *testing.T) {
	e := newEnv(t, envOptions{})
	c := Client{BaseURL: e.google.srv.URL, HTTP: e.google.srv.Client()}
	if _, err := c.Accounts(t.Context(), "fake-provider-token"); err == nil || e.google.lists.Load() != 0 {
		t.Fatalf("unmetered client sent a request: %v", err)
	}
}

func TestOperationsPerClick(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	step := func(name string, want int, run func()) {
		t.Helper()
		before := e.opsToday()
		run()
		if got := e.opsToday() - before; got != want {
			t.Fatalf("%s reserved %d operations, want %d", name, got, want)
		}
		if reserved, sent := e.opsToday(), e.googleOps(); reserved != sent {
			t.Fatalf("%s: %d operations reserved but Google counted %d", name, reserved, sent)
		}
	}
	step("list accounts (1 + each of 2 accounts)", 3, func() { e.expect(e.post("/accounts", map[string]string{"grant": "google-user"}), 200) })
	step("connect", 1, func() {
		e.expect(e.post("/connect", map[string]string{"grant": "google-user", "customer": clientID}), 200)
	})
	step("goals", 1, func() { e.expect(e.post("/goals", struct{}{}), 200) })
	step("targeting", 2, func() { e.expect(e.post("/targeting", map[string]string{"location": "Berlin"}), 200) })
	step("save draft", 0, func() { e.expect(e.post("/campaigns", e.draft), 200) })
	var campaign Campaign
	rows, _, err := e.svc.Repo.Campaigns(t.Context(), e.scope, "")
	if err != nil {
		t.Fatal(err)
	}
	campaign = rows[0]
	path := "/campaigns/" + campaign.ID
	// One goal check, then one mutate operation for the budget, campaign,
	// location, language, ad group, each keyword and the ad.
	step("submit", 1+5+len(e.draft.Keywords)+1, func() { e.expect(e.post(path+"/submit", struct{}{}), 200) })
	approval := Approval{Customer: clientID, Currency: "USD", BudgetMicros: e.draft.BudgetMicros}
	step("launch", 3, func() { e.expect(e.post(path+"/launch", approval), 200) })
	step("pause", 1, func() { e.expect(e.post(path+"/pause", struct{}{}), 200) })
	step("performance sync", 2, func() { e.expect(e.post(path+"/sync", nil), 200) })
	step("sync again within five minutes", 0, func() { e.expect(e.post(path+"/sync", nil), 200) })
	step("dashboard load", 0, func() { e.expect(e.request("GET", "", DashboardOrigin, "", nil), 200) })
}

func TestQuotaDefaultsComeFromTheCatalog(t *testing.T) {
	perWorkspace, total := (Quota{}).limits()
	if perWorkspace != plans.AdsGoogleDailyOpsPerWorkspace || total != plans.AdsGoogleDailyOpsTotal {
		t.Fatalf("limits %d and %d, want the catalog's %d and %d", perWorkspace, total, plans.AdsGoogleDailyOpsPerWorkspace, plans.AdsGoogleDailyOpsTotal)
	}
}

func TestQuotaHoldsUnderConcurrency(t *testing.T) {
	pool := adsDB(t)
	day := freshDay(t, pool)
	q := Quota{DB: pool, PerWorkspace: 10, Total: 15, Now: func() time.Time { return day }}
	stamp := day.Format("060102") + time.Now().Format("150405.000000")
	reserveMany := func(org string, n int) (ok, workspace, global int) {
		var wg sync.WaitGroup
		var okN, wsN, glN atomic.Int64
		for range n {
			wg.Go(func() {
				var quota QuotaError
				switch err := q.Reserve(t.Context(), org, ProviderGoogle, 1); {
				case err == nil:
					okN.Add(1)
				case errors.As(err, &quota) && quota.Global:
					glN.Add(1)
				case errors.As(err, &quota):
					wsN.Add(1)
				default:
					t.Error(err)
				}
			})
		}
		wg.Wait()
		return int(okN.Load()), int(wsN.Load()), int(glN.Load())
	}
	if ok, ws, gl := reserveMany("quota-a-"+stamp, 20); ok != 10 || ws != 10 || gl != 0 {
		t.Fatalf("workspace A: %d reserved, %d over its limit, %d over the total; want 10, 10, 0", ok, ws, gl)
	}
	// B has room for 10 of its own, but only 5 are left of the day's 15.
	if ok, ws, gl := reserveMany("quota-b-"+stamp, 20); ok != 5 || ws+gl != 15 || gl == 0 {
		t.Fatalf("workspace B: %d reserved, %d over its limit, %d over the total; want 5 reserved and the rest refused", ok, ws, gl)
	}
	left, _, err := q.Left(t.Context(), "quota-b-"+stamp, ProviderGoogle)
	if err != nil || left != 0 {
		t.Fatalf("left after the total is used = %d, %v; want 0", left, err)
	}
	if err := q.Reserve(t.Context(), "quota-c-"+stamp, ProviderGoogle, 0); err == nil {
		t.Fatal("reserved zero operations")
	}
	var quota QuotaError
	if err := q.Reserve(t.Context(), "quota-d-"+stamp, ProviderGoogle, 20); !errors.As(err, &quota) {
		t.Fatalf("a request bigger than the day = %v, want a quota error", err)
	}
}

func TestOverTheDailyLimitAnswers429AndPauseSurvives(t *testing.T) {
	e := newEnv(t, envOptions{quota: Quota{PerWorkspace: 3}})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	for range 3 {
		e.expect(e.post("/goals", struct{}{}), 200)
	}
	rec := e.post("/goals", struct{}{})
	e.expect(rec, http.StatusTooManyRequests)
	if !strings.Contains(rec.Body.String(), "Daily Google Ads limit reached for this workspace; resets at 00:00 UTC.") {
		t.Fatalf("429 body = %s", rec.Body.String())
	}
	if e.google.searches.Load() != 3 {
		t.Fatalf("Google saw %d searches, want 3: the refused call must not be sent", e.google.searches.Load())
	}
	// Pausing is refused by the quota too, but nothing was sent, so the
	// campaign is still enabled and can be paused tomorrow, not "uncertain".
	e.storedCampaign("QUOTAPAUSE", "777", "enabled", e.draft.BudgetMicros)
	e.expect(e.post("/campaigns/QUOTAPAUSE/pause", struct{}{}), http.StatusTooManyRequests)
	c, err := e.svc.Repo.campaign(t.Context(), e.scope, "QUOTAPAUSE")
	if err != nil || c.State != "enabled" {
		t.Fatalf("campaign after a quota refusal = %+v, %v; want enabled", c, err)
	}
}

func TestReservedOperationsAreNotGivenBackWhenGoogleFails(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	created := e.post("/campaigns", e.draft)
	e.expect(created, 200)
	var campaign Campaign
	if err := json.Unmarshal(created.Body.Bytes(), &campaign); err != nil {
		t.Fatal(err)
	}
	e.google.mutateStatus.Store(http.StatusInternalServerError)
	e.expect(e.post("/campaigns/"+campaign.ID+"/submit", struct{}{}), http.StatusBadGateway)
	// The goal check (1) and the failed mutate (7 operations) both count.
	if got, want := e.opsToday(), 1+5+1+1; got != want {
		t.Fatalf("reserved %d operations after Google failed, want %d kept", got, want)
	}
	if e.opsToday() != e.googleOps() {
		t.Fatalf("reserved %d, Google counted %d", e.opsToday(), e.googleOps())
	}
}

func launchCodes(e *env, ids ...string) []int {
	approval := Approval{Customer: clientID, Currency: e.currencyOf(), BudgetMicros: 0}
	codes := make([]int, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Go(func() {
			c, err := e.svc.Repo.campaign(e.t.Context(), e.scope, id)
			if err != nil {
				e.t.Error(err)
				return
			}
			a := approval
			a.BudgetMicros = c.Draft.BudgetMicros
			codes[i] = e.post("/campaigns/"+id+"/launch", a).Code
		})
	}
	wg.Wait()
	return codes
}

func (e *env) currencyOf() string {
	c, err := e.svc.Repo.Connection(e.t.Context(), e.scope, ProviderGoogle)
	if err != nil {
		e.t.Fatal(err)
	}
	return c.Currency
}

func (e *env) launchedAt(id string) *time.Time {
	var at *time.Time
	if err := e.pool.QueryRow(e.t.Context(), `SELECT launched_at FROM go_ads_campaigns WHERE id=$1`, id).Scan(&at); err != nil {
		e.t.Fatal(err)
	}
	return at
}

func TestTwoLaunchesAtOnceCannotBothPassTheSpendLimit(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID) // $500 per 30 days
	e.connect("USD")
	e.draft.BudgetMicros = 300_000_000
	e.google.setLive(e.draft)
	e.storedCampaign("SPENDONE", "101", "paused", 300_000_000)
	e.storedCampaign("SPENDTWO", "102", "paused", 300_000_000)

	// A launch that fails its checks must not use up the limit.
	e.google.doubleBudget.Store(true)
	e.expect(e.post("/campaigns/SPENDONE/launch", Approval{Customer: clientID, Currency: "USD", BudgetMicros: 300_000_000}), 400)
	e.google.doubleBudget.Store(false)
	if e.launchedAt("SPENDONE") != nil {
		t.Fatal("a launch that failed before Google still counted against the limit")
	}

	codes := launchCodes(e, "SPENDONE", "SPENDTWO")
	passed, refused := 0, 0
	for _, code := range codes {
		switch code {
		case 200:
			passed++
		case 409:
			refused++
		}
	}
	if passed != 1 || refused != 1 || e.google.mutations.Load() != 1 {
		t.Fatalf("launch codes %v, %d mutations; want one launch and one refusal over the $500 limit", codes, e.google.mutations.Load())
	}
	// The same campaign paused and launched again in the period is not counted twice.
	winner, loser := "SPENDONE", "SPENDTWO"
	if codes[0] != 200 {
		winner, loser = loser, winner
	}
	e.expect(e.post("/campaigns/"+winner+"/pause", struct{}{}), 200)
	e.expect(e.post("/campaigns/"+winner+"/launch", Approval{Customer: clientID, Currency: "USD", BudgetMicros: 300_000_000}), 200)
	rec := e.post("/campaigns/"+loser+"/launch", Approval{Customer: clientID, Currency: "USD", BudgetMicros: 300_000_000})
	e.expect(rec, 409)
	if !strings.Contains(rec.Body.String(), "over your Uplumo Ads Starter (30 days) limit") {
		t.Fatalf("refusal says %s", rec.Body.String())
	}
	if e.launchedAt(loser) != nil {
		t.Fatal("a refused launch was counted")
	}
	// A second 30-day purchase of the tier doubles the allowance.
	e.grantAds(plans.AdsStarterPackID, time.Now().Add(-time.Hour), time.Now().Add(59*24*time.Hour), 2)
	e.expect(e.post("/campaigns/"+loser+"/launch", Approval{Customer: clientID, Currency: "USD", BudgetMicros: 300_000_000}), 200)
}

func TestSpendLimitInOtherCurrenciesUsesEcbRatesAndFailsClosed(t *testing.T) {
	var down atomic.Bool
	var hits atomic.Int64
	ecb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		if down.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(fixture(t, "ecb_daily.xml")))
	}))
	defer ecb.Close()
	clearRates := func(e *env) {
		if err := e.svc.FX.Redis.Del(t.Context(), ratesKey).Err(); err != nil {
			t.Fatal(err)
		}
	}
	approve := func(budget int64, currency string) Approval {
		return Approval{Customer: clientID, Currency: currency, BudgetMicros: budget}
	}

	t.Run("GBP uses the converted USD limit", func(t *testing.T) {
		e := newEnv(t, envOptions{fxURL: ecb.URL, redis: true})
		clearRates(e)
		down.Store(false)
		e.activeTier(plans.AdsStarterPackID) // $500 = 1.1 USD per EUR, 0.88 GBP per EUR -> 400 GBP
		e.connect("GBP")
		e.draft.BudgetMicros = 300_000_000
		e.google.setLive(e.draft)
		e.storedCampaign("GBPONE", "201", "paused", 300_000_000)
		e.storedCampaign("GBPTWO", "202", "paused", 150_000_000)
		e.expect(e.post("/campaigns/GBPONE/launch", approve(300_000_000, "GBP")), 200)
		rec := e.post("/campaigns/GBPTWO/launch", approve(150_000_000, "GBP"))
		e.expect(rec, 409)
		if !strings.Contains(rec.Body.String(), "GBP 400.00") || !strings.Contains(rec.Body.String(), "GBP 100.00") {
			t.Fatalf("refusal = %s; want the converted 400.00 limit and 100.00 left", rec.Body.String())
		}
		// The dashboard meter shows the same numbers.
		var view struct {
			Addon struct {
				Spend SpendUse `json:"spend"`
			} `json:"addon"`
		}
		got := e.request("GET", "", DashboardOrigin, "", nil)
		e.expect(got, 200)
		if err := json.Unmarshal(got.Body.Bytes(), &view); err != nil || view.Addon.Spend.LimitMicros != 400_000_000 || view.Addon.Spend.UsedMicros != 300_000_000 {
			t.Fatalf("meter = %+v, %v; want 300 of 400", view.Addon.Spend, err)
		}
	})
	t.Run("a rate that cannot be fetched refuses the launch", func(t *testing.T) {
		e := newEnv(t, envOptions{fxURL: ecb.URL, redis: true})
		clearRates(e)
		down.Store(true)
		defer down.Store(false)
		e.activeTier(plans.AdsStarterPackID)
		e.connect("GBP")
		e.storedCampaign("GBPDOWN", "301", "paused", e.draft.BudgetMicros)
		e.google.setLive(e.draft)
		rec := e.post("/campaigns/GBPDOWN/launch", approve(e.draft.BudgetMicros, "GBP"))
		e.expect(rec, 409)
		if !strings.Contains(rec.Body.String(), "cannot check the spend limit") || e.google.mutations.Load() != 0 {
			t.Fatalf("body %s, %d mutations; want a refusal before any Google change", rec.Body.String(), e.google.mutations.Load())
		}
		c, _ := e.svc.Repo.campaign(t.Context(), e.scope, "GBPDOWN")
		if c.State != "paused" || e.launchedAt("GBPDOWN") != nil {
			t.Fatalf("campaign after the refusal = %+v", c)
		}
	})
	t.Run("INR and USD never ask for a rate", func(t *testing.T) {
		before := hits.Load()
		e := newEnv(t, envOptions{fxURL: ecb.URL, redis: true})
		clearRates(e)
		down.Store(true)
		defer down.Store(false)
		e.activeTier(plans.AdsStarterPackID) // ₹25,000
		e.connect("INR")
		e.draft.BudgetMicros = 20_000_000_000
		e.google.setLive(e.draft)
		e.storedCampaign("INRONE", "401", "paused", 20_000_000_000)
		e.storedCampaign("INRTWO", "402", "paused", 6_000_000_000)
		e.expect(e.post("/campaigns/INRONE/launch", approve(20_000_000_000, "INR")), 200)
		e.expect(e.post("/campaigns/INRTWO/launch", approve(6_000_000_000, "INR")), 409)
		if hits.Load() != before {
			t.Fatal("an INR account fetched exchange rates")
		}
	})
}

func TestRatesAreCachedFor24Hours(t *testing.T) {
	var hits atomic.Int64
	ecb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		_, _ = w.Write([]byte(fixture(t, "ecb_daily.xml")))
	}))
	defer ecb.Close()
	redis := adsRedis(t)
	if err := redis.Del(t.Context(), ratesKey).Err(); err != nil {
		t.Fatal(err)
	}
	fx := FX{Redis: redis, URL: ecb.URL}
	for range 3 {
		rate, err := fx.perUSD(t.Context(), "GBP")
		if err != nil || rate < 0.7999 || rate > 0.8001 {
			t.Fatalf("GBP per USD = %v, %v; want 0.88/1.10", rate, err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("ECB fetched %d times, want 1 then the cache", hits.Load())
	}
	if ttl := redis.TTL(t.Context(), ratesKey).Val(); ttl < 23*time.Hour || ttl > 24*time.Hour {
		t.Fatalf("cache lives %v, want 24 hours", ttl)
	}
	if _, err := fx.perUSD(t.Context(), "ZZZ"); !errors.Is(err, ErrRatesUnavailable) {
		t.Fatalf("unknown currency = %v, want unavailable", err)
	}
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>")) }))
	defer broken.Close()
	if err := redis.Del(t.Context(), ratesKey).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := (FX{Redis: redis, URL: broken.URL}).perUSD(t.Context(), "GBP"); !errors.Is(err, ErrRatesUnavailable) {
		t.Fatalf("garbled ECB answer = %v, want unavailable", err)
	}
}

func TestAdAccountsLimitIsEnforcedAtConnect(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID) // 1 ad account
	second := e.scope.Project + "-two"
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO projects (id,organization_id,name,domain) VALUES ($1,$2,'Two','example.invalid')`, second, e.scope.Organization); err != nil {
		t.Fatal(err)
	}
	other := Scope{e.scope.Organization, second, e.scope.User}
	if _, err := e.svc.Connect(t.Context(), e.scope, ProviderGoogle, "google-user", clientID, ""); err != nil {
		t.Fatal(err)
	}
	var limit LimitError
	if _, err := e.svc.Connect(t.Context(), other, ProviderGoogle, "google-user", "9876543210", ""); !errors.As(err, &limit) {
		t.Fatalf("second ad account on Starter = %v, want the tier limit", err)
	}
	// The same account on another project is still one account.
	if _, err := e.svc.Connect(t.Context(), other, ProviderGoogle, "google-user", clientID, ""); err != nil {
		t.Fatalf("same ad account on a second project: %v", err)
	}
	e.activeTier(plans.AdsGrowthPackID) // 3 ad accounts
	third := e.scope.Project + "-three"
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO projects (id,organization_id,name,domain) VALUES ($1,$2,'Three','example.invalid')`, third, e.scope.Organization); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Connect(t.Context(), Scope{e.scope.Organization, third, e.scope.User}, ProviderGoogle, "google-user", "9876543210", ""); err != nil {
		t.Fatalf("second ad account on Growth: %v", err)
	}
	view := e.request("GET", "", DashboardOrigin, "", nil)
	e.expect(view, 200)
	var got struct {
		Addon addonView `json:"addon"`
	}
	if err := json.Unmarshal(view.Body.Bytes(), &got); err != nil || got.Addon.AccountsUsed != 2 || got.Addon.AccountsLimit != 3 {
		t.Fatalf("meter = %+v, %v; want 2 of 3 ad accounts", got.Addon, err)
	}
}

func TestWithoutTheAddOnOnlyReadingAndPausingWork(t *testing.T) {
	for name, setup := range map[string]func(*env){
		"never bought": func(*env) {},
		"ended": func(e *env) {
			e.grantAds(plans.AdsGrowthPackID, time.Now().Add(-40*24*time.Hour), time.Now().Add(-10*24*time.Hour), 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t, envOptions{})
			setup(e)
			e.connect("USD")
			e.storedCampaign("LIVECAMP", "501", "enabled", e.draft.BudgetMicros)
			e.storedCampaign("IDLECAMP", "502", "paused", e.draft.BudgetMicros)
			for path, body := range map[string]any{
				"/accounts":                  map[string]string{"grant": "google-user"},
				"/connect":                   map[string]string{"grant": "google-user", "customer": clientID},
				"/goals":                     struct{}{},
				"/targeting":                 map[string]string{"location": "Berlin"},
				"/oauth":                     struct{}{},
				"/campaigns/IDLECAMP/launch": Approval{Customer: clientID, Currency: "USD", BudgetMicros: e.draft.BudgetMicros},
			} {
				rec := e.post(path, body)
				if rec.Code != http.StatusPaymentRequired || !strings.Contains(rec.Body.String(), "ads_addon_required") {
					t.Fatalf("POST %s without the add-on = %d %s, want 402", path, rec.Code, rec.Body.String())
				}
			}
			e.expect(e.post("/campaigns/IDLECAMP/submit", struct{}{}), http.StatusPaymentRequired)
			if e.google.mutations.Load() != 0 || e.googleOps() != 0 {
				t.Fatalf("a refused request reached Google: %d operations", e.googleOps())
			}
			e.expect(e.post("/campaigns/LIVECAMP/pause", struct{}{}), 200)
			e.expect(e.post("/campaigns/LIVECAMP/sync", nil), 200)
			dash := e.request("GET", "", DashboardOrigin, "", nil)
			e.expect(dash, 200)
			var got struct {
				Addon addonView `json:"addon"`
			}
			if err := json.Unmarshal(dash.Body.Bytes(), &got); err != nil || got.Addon.Active || len(got.Addon.Tiers) != 3 {
				t.Fatalf("dashboard add-on = %+v, %v; want inactive with the three tiers", got.Addon, err)
			}
			c, _ := e.svc.Repo.campaign(t.Context(), e.scope, "LIVECAMP")
			if c.State != "paused" {
				t.Fatalf("paused campaign is %s", c.State)
			}
		})
	}
}

func TestStaffWorkspaceNeedsNoAddOn(t *testing.T) {
	e := newEnv(t, envOptions{unlimited: true})
	e.connect("USD")
	e.storedCampaign("STAFFCAMP", "601", "paused", 9_000_000_000_000)
	d := e.draft
	d.BudgetMicros = 9_000_000_000_000
	e.google.setLive(d)
	e.expect(e.post("/campaigns/STAFFCAMP/launch", Approval{Customer: clientID, Currency: "USD", BudgetMicros: 9_000_000_000_000}), 200)
}

func TestLocaleComesFromTheRequest(t *testing.T) {
	for header, want := range map[string]string{
		"":                        "en",
		"fr-CA,fr;q=0.9,en;q=0.8": "fr",
		"de":                      "de",
		"PT-br":                   "pt",
		"zzz":                     "en",
		"x1":                      "en",
		"*":                       "en",
		"en_US":                   "en",
		"\"><script>":             "en",
	} {
		if got := localeFrom(header); got != want {
			t.Errorf("localeFrom(%q) = %q, want %q", header, got, want)
		}
	}
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	e.expect(e.post("/targeting", map[string]string{"location": "Berlin"}, "Accept-Language", "fr-CA,fr;q=0.9"), 200)
	if e.google.lastLocale() != "fr" {
		t.Fatalf("Google was asked for locale %q, want fr", e.google.lastLocale())
	}
	e.expect(e.post("/targeting", map[string]string{"location": "Berlin"}), 200)
	if e.google.lastLocale() != "en" {
		t.Fatalf("default locale %q, want en", e.google.lastLocale())
	}
}

func TestEveryProviderResponseFieldIsParsedFromTheDocumentedShape(t *testing.T) {
	e := newEnv(t, envOptions{})
	reserve := func(context.Context, int) error { return nil }
	c := Client{BaseURL: e.google.srv.URL, HTTP: e.google.srv.Client()}.Bind("", reserve)
	places, err := c.Locations(t.Context(), "fake-provider-token", "Berlin", "en")
	if err != nil || len(places) != 1 || places[0].ID != "1003854" || places[0].Name != "Berlin,Berlin,Germany" {
		t.Fatalf("locations = %+v, %v", places, err)
	}
	id, err := c.CreatePaused(t.Context(), "fake-provider-token", clientID, "Uplumo-X | Test", e.draft)
	if err != nil || id != "123" {
		t.Fatalf("created campaign = %q, %v", id, err)
	}
}

func TestSpendCheckWaitsForTheWorkspacesAddOnRow(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	campaign := e.storedCampaign("LOCKCAMP", "801", "paused", 100_000_000)
	connection, err := e.svc.Repo.Connection(t.Context(), e.scope, ProviderGoogle)
	if err != nil {
		t.Fatal(err)
	}
	access, err := e.svc.Access(t.Context(), e.scope.Organization)
	if err != nil {
		t.Fatal(err)
	}
	holder, err := e.pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.Background()) }()
	if _, err := readAccess(t.Context(), holder, e.scope.Organization, true); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.reserveSpend(t.Context(), e.scope, campaign, connection, access)
		done <- err
	}()
	select {
	case err := <-done:
		t.Fatalf("the spend check ran while another launch held the workspace row: %v", err)
	case <-time.After(400 * time.Millisecond):
	}
	if err := holder.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the spend check after the other launch finished: %v", err)
	}
}
