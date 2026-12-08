package ranktracking

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/toufiqqureshi/uplumo/backend/internal/platform/dataforseo"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/spend/spendtest"
)

const (
	rankedFixture = `{"total_count":118,"items":[
		{"keyword_data":{"keyword":"hotel shalimar","keyword_info":{"search_volume":40500}},"ranked_serp_element":{"serp_item":{"type":"local_pack","rank_group":3,"url":"http://example.com/"}}},
		{"keyword_data":{"keyword":"hotel shalimar","keyword_info":{"search_volume":40500}},"ranked_serp_element":{"serp_item":{"type":"organic","rank_group":4,"url":"https://example.com/b","etv":10,"rank_changes":{"is_up":true}}}},
		{"keyword_data":{"keyword":"Hotel Shalimar","keyword_info":{"search_volume":40500}},"ranked_serp_element":{"serp_item":{"type":"organic","rank_group":1,"url":"https://example.com/","etv":13826.4,"rank_changes":{"is_down":true}}}},
		{"keyword_data":{"keyword":"café mumbai ünïcode","keyword_info":{"search_volume":null}},"ranked_serp_element":{"serp_item":{"type":"ai_overview_reference","rank_group":1,"url":"https://example.com/c"}}},
		{"keyword_data":{"keyword":"  ","keyword_info":{}},"ranked_serp_element":{"serp_item":{"type":"organic","rank_group":2}}}
	]}`
	historyFixture = `{"items":[
		{"year":2026,"month":11,"metrics":{"organic":{"count":63,"etv":2639.9,"pos_1":2,"pos_2_3":7,"pos_4_10":10,"is_lost":35}}},
		{"year":2026,"month":10,"metrics":{"organic":{"count":87,"etv":14528.2,"pos_1":5,"pos_2_3":7,"pos_4_10":13,"is_lost":42}}},
		{"year":2026,"month":0,"metrics":{}}
	]}`
	competitorsFixture = `{"items":[
		{"domain":"example.com","avg_position":19.1,"intersections":66},
		{"domain":"www.example.com","avg_position":19.1,"intersections":66},
		{"domain":"Justdial.com","avg_position":6.651,"intersections":63,"competitor_metrics":{"organic":{"pos_1":4,"pos_2_3":22,"pos_4_10":24}}}
	]}`
)

func TestParseReportKeywords(t *testing.T) {
	total, got, err := parseReportKeywords([]json.RawMessage{json.RawMessage(rankedFixture)})
	if err != nil || total == nil || *total != 118 {
		t.Fatalf("parse = %v, %v", total, err)
	}
	if len(got) != 2 {
		t.Fatalf("keywords = %+v, want 2 merged rows (case-insensitive, blank dropped)", got)
	}
	hotel := got[0]
	if hotel.Keyword != "hotel shalimar" || pos(hotel.Position) != 1 || hotel.URL != "https://example.com/" ||
		hotel.Change != "down" || hotel.MapPack == nil || *hotel.MapPack != 3 || hotel.SearchVolume == nil || *hotel.SearchVolume != 40500 {
		t.Errorf("merged row = %+v; want the best organic position, its change, and the map pack", hotel)
	}
	if cafe := got[1]; !cafe.AIOverview || cafe.Position != nil || cafe.SearchVolume != nil {
		t.Errorf("AI Overview row = %+v", cafe)
	}
	if _, _, err := parseReportKeywords([]json.RawMessage{json.RawMessage(`{"items":"x"}`)}); err == nil {
		t.Error("an unreadable response must be an error")
	}
	if total, got, err := parseReportKeywords(nil); err != nil || total != nil || got == nil {
		t.Errorf("empty result = %v, %v, %v", total, got, err)
	}
}

func TestParseReportHistoryAndCompetitors(t *testing.T) {
	trend, err := parseReportHistory([]json.RawMessage{json.RawMessage(historyFixture)})
	if err != nil || len(trend) != 2 {
		t.Fatalf("trend = %+v, %v", trend, err)
	}
	if trend[0].Month != "2026-10" || trend[1].Month != "2026-11" || trend[1].Keywords != 63 || trend[1].Top3 != 9 ||
		trend[1].Top10 != 19 || trend[1].Traffic != 2640 || trend[1].Lost != 35 {
		t.Errorf("trend = %+v, want oldest first with bucket sums", trend)
	}
	competitors, err := parseReportCompetitors([]json.RawMessage{json.RawMessage(competitorsFixture)}, "example.com")
	if err != nil || len(competitors) != 1 {
		t.Fatalf("competitors = %+v, %v; want the domain itself left out", competitors, err)
	}
	if c := competitors[0]; c.Domain != "justdial.com" || c.SharedKeywords != 63 || c.AvgPosition != 6.7 || c.Top10 != 50 {
		t.Errorf("competitor = %+v", c)
	}
}

func TestHistoryCeilingIsNotTheDefaultRows(t *testing.T) {
	reqs := reportRequests(Config{Domain: "example.com", LocationCode: 2840, LanguageCode: "en"}, testNow)
	history := dataforseo.EstimateUSD(reqs[1].path, reqs[1].body)
	// One historical task (ten times the Labs rate) and 13 rows, not 1,000.
	if history < 0.13 || history > 0.14 {
		t.Errorf("history ceiling = $%.4f, want ten times one task and 13 rows", history)
	}
	if cost := ReportCost(Config{Domain: "example.com", LocationCode: 2840, LanguageCode: "en"}, testNow); cost < 200 || cost > 240 {
		t.Errorf("ReportCost = %d credits", cost)
	}
}

// reportProvider is a fake DataForSEO that counts the requests per endpoint.
type reportProvider struct {
	mu     sync.Mutex
	calls  map[string]int
	bodies map[string]map[string]any
	fail   string // a path that answers 500
	ranked string // replaces the ranked keywords result
	delay  time.Duration
}

func (p *reportProvider) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, c := range p.calls {
		n += c
	}
	return n
}

func newReportFixture(t *testing.T, provider *reportProvider) checkFixture {
	t.Helper()
	provider.calls, provider.bodies = map[string]int{}, map[string]map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var tasks []map[string]any
		_ = json.Unmarshal(body, &tasks)
		provider.mu.Lock()
		provider.calls[r.URL.Path]++
		if len(tasks) == 1 {
			provider.bodies[r.URL.Path] = tasks[0]
		}
		provider.mu.Unlock()
		time.Sleep(provider.delay)
		if r.URL.Path == provider.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		ranked := rankedFixture
		if provider.ranked != "" {
			ranked = provider.ranked
		}
		result := map[string]string{reportRankedPath: ranked, reportHistoryPath: historyFixture, reportCompetitorsPath: competitorsFixture}[r.URL.Path]
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status_code":20000,"tasks":[{"status_code":20000,"status_message":"Ok.","cost":0.02,"path":["v3"],"result":[` + result + `]}]}`))
	}))
	t.Cleanup(server.Close)
	client, err := dataforseo.NewClient(dataforseo.Options{Guard: &spendtest.Guard{}, BaseURL: server.URL, APIKey: base64.StdEncoding.EncodeToString([]byte("fixture-user:fixture-password")), Recorder: noopRecorder{}})
	if err != nil {
		t.Fatal(err)
	}
	f := newCheckFixture(t)
	f.checks.Labs, f.checks.Reports = client, f.checks.Repo.(Store)
	return f
}

func (f checkFixture) generate(maxCredits int) (ReportState, error) {
	return f.checks.GenerateReport(context.Background(), ReportInput{OrganizationID: "org-test", ProjectID: f.project, ConfigID: f.cfg.ID, MaxCostCredits: maxCredits})
}

func TestGenerateReportBuysOnceAndCaches(t *testing.T) {
	provider := &reportProvider{}
	f := newReportFixture(t, provider)
	ctx := context.Background()

	before, err := f.checks.ReportState(ctx, f.project, f.cfg.ID)
	if err != nil || before.Status != "none" || !before.Available || before.CostCredits == 0 || provider.count() != 0 {
		t.Fatalf("state before = %+v, %v, calls %d; reading must buy nothing", before, err, provider.count())
	}
	got, err := f.generate(before.CostCredits)
	if err != nil {
		t.Fatal(err)
	}
	if provider.count() != 3 || got.Status != "ready" || !got.Fresh || got.Report == nil || len(got.Report.Keywords) != 2 ||
		len(got.Report.Trend) != 2 || len(got.Report.Competitors) != 1 || len(got.Report.Errors) != 0 {
		t.Fatalf("report = %+v (%v), calls %d; want 3 paid calls and every section", got, deref(got.Error), provider.count())
	}
	ranked := provider.bodies[reportRankedPath]
	if ranked["target"] != "example.com" || ranked["location_code"] != float64(2840) || ranked["limit"] != float64(reportKeywordRows) {
		t.Errorf("ranked keywords request = %v", ranked)
	}
	if h := provider.bodies[reportHistoryPath]; h["date_from"] != "2025-10-01" {
		t.Errorf("history request = %v", h)
	}

	again, err := f.generate(before.CostCredits)
	if err != nil || again.Status != "ready" || provider.count() != 3 {
		t.Errorf("second click = %+v, %v, calls %d; a fresh report must be served without buying", again, err, provider.count())
	}

	// A new domain on the same config is a new report.
	if _, err := f.checks.Repo.(Store).DB.Exec(ctx, `UPDATE go_rank_tracking_configs SET domain = 'shop.example.com' WHERE id = $1`, f.cfg.ID); err != nil {
		t.Fatal(err)
	}
	if moved, err := f.generate(before.CostCredits); err != nil || provider.count() != 6 || moved.Report == nil || moved.Report.Domain != "shop.example.com" {
		t.Fatalf("after a domain change: err %v, calls %d; want the new domain bought", err, provider.count())
	}

	// 30 days later the report is stale and may be bought again.
	f.checks.Now = func() time.Time { return testNow.Add(ReportMaxAge + time.Hour) }
	if _, err := f.generate(before.CostCredits); err != nil || provider.count() != 9 {
		t.Errorf("after 30 days: err %v, calls %d; want a new purchase", err, provider.count())
	}
}

func TestGenerateReportConcurrentClicksBuyOnce(t *testing.T) {
	provider := &reportProvider{delay: 100 * time.Millisecond}
	f := newReportFixture(t, provider)
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Go(func() { _, errs[i] = f.generate(1000) })
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, ErrReportRunning):
			t.Errorf("concurrent click error = %v", err)
		}
	}
	if provider.count() != 3 || ok == 0 {
		t.Errorf("calls = %d, successes %d; five clicks must buy the report once", provider.count(), ok)
	}
}

func TestGenerateReportRefusesWithoutBuying(t *testing.T) {
	provider := &reportProvider{}
	f := newReportFixture(t, provider)
	if _, err := f.generate(1); err == nil || !strings.Contains(err.Error(), "above the approved") {
		t.Errorf("below the approved cost: err = %v", err)
	}
	f.checks.Plans = fakePlans{paid: false}
	if _, err := f.generate(1000); !errors.Is(err, ErrPaymentRequired) {
		t.Errorf("free plan: err = %v", err)
	}
	f.checks.Plans = nil
	if _, err := f.checks.Repo.(Store).DB.Exec(context.Background(), `UPDATE go_rank_tracking_configs SET location_code = 2356, language_code = 'xx' WHERE id = $1`, f.cfg.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.generate(1000); !errors.Is(err, ErrReportUnavailable) {
		t.Errorf("unsupported market: err = %v", err)
	}
	if provider.count() != 0 {
		t.Errorf("calls = %d; a refused report must buy nothing", provider.count())
	}
}

func TestGenerateReportKeepsPaidSectionsWhenOneFails(t *testing.T) {
	provider := &reportProvider{fail: reportCompetitorsPath}
	f := newReportFixture(t, provider)
	got, err := f.generate(1000)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "ready" || got.Report == nil || len(got.Report.Keywords) != 2 || got.Report.Competitors != nil ||
		len(got.Report.Errors) != 1 || got.Report.Errors[0] != "competitors did not load" {
		t.Errorf("report = %+v; want keywords and history kept, competitors named as failed", got.Report)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestGenerateReportSkipsHistoryForADomainWithNoRankings(t *testing.T) {
	provider := &reportProvider{ranked: `{"total_count":0,"items":null}`}
	f := newReportFixture(t, provider)
	got, err := f.generate(1000)
	if err != nil {
		t.Fatal(err)
	}
	if provider.count() != 1 || provider.calls[reportRankedPath] != 1 || got.Status != "ready" || got.Report == nil ||
		!got.Report.NoData || got.Report.Trend != nil || got.Report.Competitors != nil {
		t.Errorf("report = %+v, calls %v; want only the keywords bought and the report marked as no data", got.Report, provider.calls)
	}
}

func TestGenerateReportStillBuysHistoryWhenKeywordsFail(t *testing.T) {
	provider := &reportProvider{fail: reportRankedPath}
	f := newReportFixture(t, provider)
	got, err := f.generate(1000)
	if err != nil {
		t.Fatal(err)
	}
	if provider.count() != 3 || got.Report == nil || got.Report.NoData || len(got.Report.Trend) != 2 {
		t.Errorf("report = %+v, calls %d; a failed keywords call is not 'no rankings'", got.Report, provider.count())
	}
}
