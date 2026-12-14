package ads

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/plans"
)

type fakeSearch struct {
	rows  []SearchQuery
	err   error
	calls int
}

func (f *fakeSearch) Queries(context.Context, string, string, string, string) ([]SearchQuery, error) {
	f.calls++
	return f.rows, f.err
}

type fakeAudience struct{ rows map[string][]AudienceRow }

func (f fakeAudience) Rows(_ context.Context, _ string, breakdown string) ([]AudienceRow, error) {
	rows, ok := f.rows[breakdown]
	if !ok {
		return nil, errors.New("Google Analytics is not connected")
	}
	return rows, nil
}

func (e *env) track(keyword string, position *int, cpc *float64) {
	e.t.Helper()
	ctx := e.t.Context()
	configID := "cfg-" + e.scope.Project
	if _, err := e.pool.Exec(ctx, `INSERT INTO go_rank_tracking_configs (id,project_id,domain,serp_depth,schedule_interval) VALUES ($1,$2,'example.invalid',30,'manual') ON CONFLICT DO NOTHING`, configID, e.scope.Project); err != nil {
		e.t.Fatal(err)
	}
	keywordID := "kw-" + keyword + e.scope.Project
	if _, err := e.pool.Exec(ctx, `INSERT INTO go_rank_tracking_keywords (id,config_id,keyword,cpc) VALUES ($1,$2,$3,$4)`, keywordID, configID, keyword, cpc); err != nil {
		e.t.Fatal(err)
	}
	runID := "run-" + keywordID
	if _, err := e.pool.Exec(ctx, `INSERT INTO go_rank_check_runs (id,config_id,project_id,status) VALUES ($1,$2,$3,'completed')`, runID, configID, e.scope.Project); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO go_rank_snapshots (run_id,tracking_keyword_id,keyword,device,position) VALUES ($1,$2,$3,'desktop',$4)`, runID, keywordID, keyword, position); err != nil {
		e.t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func (e *env) insights(typed ...string) KeywordInsights {
	e.t.Helper()
	rec := e.post("/keywords/insights", map[string]any{"keywords": typed})
	e.expect(rec, 200)
	var got KeywordInsights
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		e.t.Fatal(err)
	}
	return got
}

func find(list []KeywordInsight, keyword string) *KeywordInsight {
	for i := range list {
		if list[i].Keyword == keyword {
			return &list[i]
		}
	}
	return nil
}

func TestKeywordStepShowsNothingWithoutData(t *testing.T) {
	e := newEnv(t, envOptions{})
	got := e.insights("accounting service")
	if len(got.Suggestions) != 0 || got.SearchConsole {
		t.Fatalf("project without data got %+v", got)
	}
	if c := got.Checked[0]; c.Flag != "" || c.Position != nil || c.EstimatedSavingsUsd != nil {
		t.Fatalf("keyword with no data was flagged: %+v", c)
	}
	if e.googleOps() != 0 {
		t.Fatal("the keyword step asked Google Ads")
	}
}

func TestKeywordFlagsAndSuggestionsComeFromTheProjectsOwnData(t *testing.T) {
	e := newEnv(t, envOptions{})
	search := &fakeSearch{rows: []SearchQuery{
		{Query: "brand name", Clicks: 120, Impressions: 900, CTR: 0.13, Position: 1.4},
		{Query: "tax filing help", Clicks: 3, Impressions: 400, CTR: 0.007, Position: 14.2},
		{Query: "gst return india", Clicks: 40, Impressions: 500, CTR: 0.08, Position: 6},
		{Query: "tiny query", Clicks: 0, Impressions: 5, CTR: 0, Position: 30},
		{Query: "buy <script>", Clicks: 0, Impressions: 300, CTR: 0, Position: 20},
		{Query: strings.Repeat("long ", 30), Clicks: 0, Impressions: 300, CTR: 0, Position: 20},
	}}
	e.svc.Search = search
	e.track("accountant near me", ptr(2), ptr(4.5))
	e.track("audit services", ptr(18), nil)
	e.track("bookkeeping", nil, nil)
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO go_saved_keywords (id,project_id,keyword) VALUES ($1||'-s1',$1,'payroll outsourcing')`, e.scope.Project); err != nil {
		t.Fatal(err)
	}
	got := e.insights("accountant near me", "brand name", "audit services", "bookkeeping", "gst return india")
	if !got.SearchConsole || search.calls != 1 {
		t.Fatalf("search console %v read %d times; want connected and one read", got.SearchConsole, search.calls)
	}
	free := find(got.Checked, "accountant near me")
	if free == nil || free.Flag != flagFree || *free.Position != 2 || free.PositionSource != "tracked" || free.EstimatedSavingsUsd != nil {
		t.Fatalf("top-3 tracked keyword = %+v; want already_free without a savings number (no clicks)", free)
	}
	brand := find(got.Checked, "brand name")
	if brand == nil || brand.Flag != flagFree || brand.PositionSource != "search_console" || brand.EstimatedSavingsUsd != nil {
		t.Fatalf("top-3 Search Console keyword = %+v", brand)
	}
	if audit := find(got.Checked, "audit services"); audit == nil || audit.Flag != flagFill {
		t.Fatalf("rank 18 = %+v; want ads_can_fill", audit)
	}
	if book := find(got.Checked, "bookkeeping"); book == nil || book.Flag != flagFill || book.Position != nil {
		t.Fatalf("tracked but not ranking = %+v; want ads_can_fill with no position", book)
	}
	if mid := find(got.Checked, "gst return india"); mid == nil || mid.Flag != "" {
		t.Fatalf("rank 6 = %+v; want no flag", mid)
	}
	var names []string
	for _, s := range got.Suggestions {
		names = append(names, s.Keyword)
	}
	for _, want := range []string{"tax filing help", "payroll outsourcing"} {
		if !slices.Contains(names, want) {
			t.Errorf("suggestions %v lack %q", names, want)
		}
	}
	for _, unwanted := range []string{"brand name", "accountant near me", "audit services", "tiny query", "buy <script>", "gst return india"} {
		if slices.Contains(names, unwanted) {
			t.Errorf("suggestions %v include %q", names, unwanted)
		}
	}
	for _, s := range got.Suggestions {
		if len(s.Keyword) > 80 {
			t.Errorf("suggested a keyword Google would reject: %q", s.Keyword)
		}
	}
	if names[0] != "tax filing help" {
		t.Errorf("most impressions first, got %v", names)
	}
}

func TestSavingsOnlyWhenClicksAndCpcAreReal(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.svc.Search = &fakeSearch{rows: []SearchQuery{{Query: "accountant near me", Clicks: 20, Impressions: 200, CTR: 0.1, Position: 2.1}}}
	e.track("accountant near me", ptr(2), ptr(4.5))
	got := e.insights("accountant near me")
	if s := got.Checked[0].EstimatedSavingsUsd; s == nil || *s != 90 {
		t.Fatalf("savings = %v, want 20 clicks x $4.50", s)
	}
}

func TestSearchConsoleFailureHidesItsDataButKeepsTheRest(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.svc.Search = &fakeSearch{err: errors.New("Search Console is not connected")}
	e.track("audit services", ptr(18), nil)
	got := e.insights("audit services")
	if got.SearchConsole || got.Checked[0].Flag != flagFill {
		t.Fatalf("got %+v; want stored rank flags without Search Console", got)
	}
}

func TestLandingCheckShowsTheLatestStoredAuditOrNothing(t *testing.T) {
	e := newEnv(t, envOptions{})
	page := "https://example.invalid/contact"
	check := func() LandingCheck {
		rec := e.request("GET", "/landing-check?url="+page, DashboardOrigin, "", nil)
		e.expect(rec, 200)
		var got LandingCheck
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := check(); got.Found || len(got.Issues) != 0 {
		t.Fatalf("no audit but got %+v", got)
	}
	e.expect(e.request("GET", "/landing-check?url=http://insecure", DashboardOrigin, "", nil), 400)
	ctx := t.Context()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	p := e.scope.Project
	exec(`INSERT INTO go_audits (id,project_id,started_by_user_id,start_url,status,completed_at) VALUES ($1||'-aud',$1,$2,'https://example.invalid','completed',now())`, p, e.scope.User)
	exec(`INSERT INTO go_audit_pages (id,audit_id,url,status_code,title,meta_description) VALUES ($1||'-pg1',$1||'-aud',$2,200,'','A description')`, p, page)
	exec(`INSERT INTO go_audit_pages (id,audit_id,url,status_code,title,meta_description) VALUES ($1||'-pg2',$1||'-aud','https://example.invalid/other',200,'T','D')`, p)
	exec(`INSERT INTO go_audit_issues (id,audit_id,page_id,page_url,issue_type,severity) VALUES ($1||'-i1',$1||'-aud',$1||'-pg1',$2,'missing_title','warning'), ($1||'-i2',$1||'-aud',$1||'-pg1',$2,'noindex','info'), ($1||'-i3',$1||'-aud',$1||'-pg2','https://example.invalid/other','broken_link','critical')`, p, page)
	exec(`INSERT INTO go_audit_lighthouse_results (id,audit_id,page_id,url,strategy,performance_score) VALUES ($1||'-l1',$1||'-aud',$1||'-pg1',$2,'mobile',41), ($1||'-l2',$1||'-aud',$1||'-pg1',$2,'desktop',90)`, p, page)
	t.Cleanup(func() { _, _ = e.pool.Exec(context.Background(), `DELETE FROM go_audits WHERE project_id=$1`, p) })
	got := check()
	if !got.Found || got.Broken || !got.MissingTitle || got.MissingDescription || got.MobileScore == nil || *got.MobileScore != 41 {
		t.Fatalf("audit of the exact page = %+v", got)
	}
	if len(got.Issues) != 1 || got.Issues[0].Type != "missing_title" {
		t.Fatalf("issues = %+v; want only this page's warnings and criticals", got.Issues)
	}
	// Another URL, even on the same site, is not covered.
	page = "https://example.invalid/never-audited"
	if got := check(); got.Found {
		t.Fatalf("an unaudited URL showed %+v", got)
	}
	// Another workspace never sees this audit.
	other := newEnv(t, envOptions{})
	page = "https://example.invalid/contact"
	rec := other.request("GET", "/landing-check?url="+page, DashboardOrigin, "", nil)
	other.expect(rec, 200)
	if strings.Contains(rec.Body.String(), `"found":true`) {
		t.Fatal("an audit leaked to another workspace")
	}
}

func TestAudienceSuggestionsNeedRealData(t *testing.T) {
	e := newEnv(t, envOptions{})
	post := func() AudienceSuggestions {
		rec := e.post("/audience/suggestions", struct{}{})
		e.expect(rec, 200)
		var got AudienceSuggestions
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := post(); got.Analytics || len(got.Countries) != 0 || len(got.Ages) != 0 || len(got.Genders) != 0 {
		t.Fatalf("no data but got %+v", got)
	}
	e.svc.Audience = fakeAudience{rows: map[string][]AudienceRow{
		"age": {{Value: "25-34", Users: 80, KeyEvents: 12}, {Value: "35-44", Users: 50, KeyEvents: 8}, {Value: "55-64", Users: 30, KeyEvents: 0}, {Value: "unknown", Users: 99, KeyEvents: 40}},
		// Too few key events to suggest anything.
		"gender": {{Value: "male", Users: 10, KeyEvents: 3}, {Value: "female", Users: 12, KeyEvents: 2}},
	}}
	got := post()
	if !got.Analytics || len(got.Genders) != 0 || len(got.Ages) != 3 {
		t.Fatalf("got %+v; want three ages, no gender (too thin)", got)
	}
	for _, a := range got.Ages {
		want := a.Value == "AGE_RANGE_25_34" || a.Value == "AGE_RANGE_35_44"
		if a.Suggested != want {
			t.Errorf("%s suggested = %v, want %v", a.Value, a.Suggested, want)
		}
	}
	// Countries come from stored visitors, and only with enough of them.
	var siteID int64
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO go_analytics_sites (project_id,site_key) VALUES ($1,$1) RETURNING id`, e.scope.Project).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	for i := range 30 {
		country := "IN"
		if i%3 == 0 {
			country = "US"
		}
		hash := make([]byte, 32)
		hash[0], hash[1] = byte(i), byte(i>>8)
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO go_analytics_events (site_id,occurred_at,path,channel,device,visitor_hash,country_code) VALUES ($1,now(),'/','direct','desktop',$2,$3)`, siteID, hash, country); err != nil {
			t.Fatal(err)
		}
	}
	got = post()
	if len(got.Countries) != 2 || got.Countries[0].Code != "IN" || got.Countries[0].Share < 0.66 || got.Countries[0].Share > 0.67 {
		t.Fatalf("countries = %+v; want IN 2/3 then US", got.Countries)
	}
}

func TestDemographicsBecomeExclusionsInTheMutate(t *testing.T) {
	var d Demographics
	if len(d.exclusions("g")) != 0 {
		t.Fatal("no choice must exclude nobody")
	}
	d = Demographics{AgeRanges: []string{"AGE_RANGE_25_34", "AGE_RANGE_35_44"}, Genders: []string{"FEMALE", "MALE"}, Parental: []string{"PARENT"}}
	ops := d.exclusions("g")
	// 4 other ages + undetermined age, and "not a parent" + undetermined parental status; all genders = no restriction.
	if len(ops) != 7 {
		t.Fatalf("%d exclusions, want 7", len(ops))
	}
	data, _ := json.Marshal(ops)
	for _, want := range []string{`"ageRange":{"type":"AGE_RANGE_18_24"}`, `"ageRange":{"type":"AGE_RANGE_UNDETERMINED"}`, `"parentalStatus":{"type":"NOT_A_PARENT"}`, `"negative":true`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("operations lack %s: %s", want, data)
		}
	}
	for _, unwanted := range []string{`"type":"AGE_RANGE_25_34"`, `"gender"`, `"type":"PARENT"`} {
		if strings.Contains(string(data), unwanted) {
			t.Errorf("operations wrongly contain %s", unwanted)
		}
	}
	for _, bad := range []Demographics{{AgeRanges: []string{"AGE_RANGE_99"}}, {Genders: []string{"MALE", "MALE"}}, {Incomes: []string{"INCOME_RANGE_UNDETERMINED"}}} {
		if bad.validate() == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestSubmitSendsDemographicsAndCountsTheirOperations(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	draft := e.draft
	draft.Demographics = Demographics{AgeRanges: []string{"AGE_RANGE_25_34"}, Incomes: []string{"INCOME_RANGE_90_UP", "INCOME_RANGE_80_90"}}
	created := e.post("/campaigns", draft)
	e.expect(created, 200)
	var campaign Campaign
	if err := json.Unmarshal(created.Body.Bytes(), &campaign); err != nil {
		t.Fatal(err)
	}
	before := e.opsToday()
	e.expect(e.post("/campaigns/"+campaign.ID+"/submit", struct{}{}), 200)
	// One goal check, the 5 campaign setup operations, 1 keyword, the ad, and
	// 6 age exclusions (5 other ages + undetermined) and 5 income ones (4 other + undetermined).
	if got, want := e.opsToday()-before, 1+5+1+1+6+5; got != want {
		t.Fatalf("submit reserved %d operations, want %d", got, want)
	}
	if e.opsToday() != e.googleOps() {
		t.Fatalf("reserved %d, Google counted %d", e.opsToday(), e.googleOps())
	}
	bad := e.draft
	bad.Demographics = Demographics{Genders: []string{"ROBOT"}}
	e.expect(e.post("/campaigns", bad), http.StatusBadRequest)
}

func TestSummaryShowsLeadsOnTheLandingPageHonestly(t *testing.T) {
	e := newEnv(t, envOptions{})
	e.activeTier(plans.AdsStarterPackID)
	e.connect("USD")
	e.storedCampaign("LEADCAMP", "701", "paused", e.draft.BudgetMicros)
	e.google.setLive(e.draft)
	summary := func() Summary {
		rec := e.post("/campaigns/LEADCAMP/sync", nil)
		e.expect(rec, 200)
		var got Summary
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := summary(); got.PageLeads != nil {
		t.Fatalf("no analytics but PageLeads = %+v", got.PageLeads)
	}
	var siteID int64
	if err := e.pool.QueryRow(t.Context(), `INSERT INTO go_analytics_sites (project_id,site_key) VALUES ($1,$1) RETURNING id`, e.scope.Project).Scan(&siteID); err != nil {
		t.Fatal(err)
	}
	if got := summary(); got.PageLeads != nil {
		t.Fatalf("no lead actions chosen but PageLeads = %+v", got.PageLeads)
	}
	if _, err := e.pool.Exec(t.Context(), `INSERT INTO go_analytics_lead_events (site_id,name) VALUES ($1,'form_submit')`, siteID); err != nil {
		t.Fatal(err)
	}
	for i, spec := range []struct{ name, path string }{{"form_submit", "/contact"}, {"form_submit", "/contact"}, {"form_submit", "/pricing"}, {"scroll", "/contact"}} {
		hash := make([]byte, 32)
		hash[0] = byte(i % 2)
		if _, err := e.pool.Exec(t.Context(), `INSERT INTO go_analytics_custom_events (site_id,occurred_at,name,path,visitor_hash) VALUES ($1,now(),$2,$3,$4)`, siteID, spec.name, spec.path, hash); err != nil {
			t.Fatal(err)
		}
	}
	// The report is cached for five minutes; leads are read fresh from the summary route.
	rec := e.request("GET", "/campaigns/LEADCAMP/summary", DashboardOrigin, "", nil)
	e.expect(rec, 200)
	var got Summary
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.PageLeads == nil || got.PageLeads.Path != "/contact" || got.PageLeads.Leads != 2 || got.PageLeads.Visitors != 2 || got.PageLeads.Days != 30 {
		t.Fatalf("PageLeads = %+v; want the 2 lead actions on /contact only", got.PageLeads)
	}
}

func TestDraftWithoutDemographicsKeepsOperationCountUnchanged(t *testing.T) {
	ops := campaignOperations(clientID, "n", Draft{Keywords: []string{"a", "b"}})
	if len(ops) != 5+2+1 {
		t.Fatalf("%d operations, want 8 (5 setup, 2 keywords, 1 ad)", len(ops))
	}
	_ = time.Now
}
