package analytics

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/toufiqqureshi/uplumo/backend/internal/analytics/geo"
	"github.com/toufiqqureshi/uplumo/backend/internal/database"
	"github.com/toufiqqureshi/uplumo/backend/internal/platform/pgdb"
)

const desktopUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0 Safari/537.36"

var day = time.Date(2026, 3, 10, 12, 0, 0, 0, time.UTC)

func TestEnsureSiteIsIdempotentUnderConcurrency(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	project := f.addProject(ctx, t, "")

	keys := make([]string, 8)
	var wg sync.WaitGroup
	for i := range keys {
		wg.Go(func() {
			key, err := f.svc.EnsureSite(ctx, project)
			if err != nil {
				t.Errorf("EnsureSite() error = %v", err)
			}
			keys[i] = key
		})
	}
	wg.Wait()
	if keys[0] == "" || slices.ContainsFunc(keys, func(k string) bool { return k != keys[0] }) {
		t.Fatalf("EnsureSite() keys = %q, want one key for every caller", keys)
	}
}

func TestCollect(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	withDomain := f.addSite(ctx, t, "acme.com")
	anyHost := f.addSite(ctx, t, "")
	archived := f.addSite(ctx, t, "")
	f.exec(ctx, t, `UPDATE projects SET archived_at = '2026-01-01T00:00:00.000Z' WHERE id = $1`, archived.project)

	tests := []struct {
		name      string
		site      testSite
		page      string
		ua        string
		wantErr   error
		wantSaved bool
	}{
		{name: "page on the project domain", site: withDomain, page: "https://acme.com/a", ua: desktopUA, wantSaved: true},
		{name: "www and subdomain of the project domain", site: withDomain, page: "https://WWW.Blog.Acme.com:8443/a", ua: desktopUA, wantSaved: true},
		{name: "page on another host", site: withDomain, page: "https://evil.com/a", ua: desktopUA, wantErr: ErrForeignHost},
		{name: "lookalike host", site: withDomain, page: "https://notacme.com/a", ua: desktopUA, wantErr: ErrForeignHost},
		{name: "project without a domain accepts any host", site: anyHost, page: "http://localhost:3000/", ua: desktopUA, wantSaved: true},
		{name: "unknown site key", site: testSite{key: "missing-" + rand.Text()}, page: "https://acme.com/", ua: desktopUA, wantErr: ErrUnknownSite},
		{name: "archived project", site: archived, page: "https://acme.com/", ua: desktopUA, wantErr: ErrUnknownSite},
		{name: "crawler is dropped silently", site: anyHost, page: "https://acme.com/", ua: "Googlebot/2.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := f.countEvents(ctx, t, tt.site.project)
			err := f.svc.Collect(ctx, hit(t, tt.site.key, tt.page, "", "198.51.100.7", tt.ua))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Collect() error = %v, want %v", err, tt.wantErr)
			}
			if saved := f.countEvents(ctx, t, tt.site.project) > before; saved != tt.wantSaved {
				t.Fatalf("event saved = %v, want %v", saved, tt.wantSaved)
			}
		})
	}
}

// The stored row carries the classified source, the path without its query
// string, and a hash, never the IP or the user agent.
func TestCollectStoresAPrivateEvent(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	const ip = "203.0.113.42"

	h := hit(t, s.key, "https://acme.com/pricing/caf%C3%A9?email=a@b.c&utm_source=chatgpt.com#plans", "", ip, desktopUA)
	if err := f.svc.Collect(ctx, h); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	var path, channel, aiSource, device string
	var refHost *string
	var visitor []byte
	f.queryRow(ctx, t, `SELECT path, referrer_host, channel, ai_source, device, visitor_hash FROM go_analytics_events e
		JOIN go_analytics_sites s ON s.id = e.site_id WHERE s.project_id = $1`, []any{s.project},
		&path, &refHost, &channel, &aiSource, &device, &visitor)
	if path != "/pricing/caf%C3%A9" || refHost != nil || channel != channelAI || aiSource != aiChatGPT || device != deviceDesktop {
		t.Errorf("event = %q %v %q %q %q", path, refHost, channel, aiSource, device)
	}
	if len(visitor) != 32 || bytes.Contains(visitor, []byte(ip)) {
		t.Errorf("visitor hash = %x, want 32 opaque bytes", visitor)
	}
}

func TestCollectStoresCountryWithoutIP(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	site := f.addSite(ctx, t, "example.com")
	if err := f.svc.Collect(ctx, hit(t, site.key, "https://example.com/", "", "8.8.8.8", desktopUA)); err != nil {
		t.Fatal(err)
	}
	var country string
	f.queryRow(ctx, t, `SELECT country_code FROM go_analytics_events e JOIN go_analytics_sites s ON s.id = e.site_id WHERE s.project_id = $1`, []any{site.project}, &country)
	if country != "US" {
		t.Fatalf("stored country = %q, want US", country)
	}
}

// One visitor is one hash within a UTC day, even when concurrent first
// events race to create the day's salt, and a different hash the next day.
func TestCollectVisitorHashRotatesDaily(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "")
	// A day no other test uses, with its salt removed so the concurrent
	// first events below race to create it.
	first := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := f.rdb.Del(ctx, "analytics:salt:"+first.Format(time.DateOnly)).Err(); err != nil {
		t.Fatalf("delete salt: %v", err)
	}
	f.svc.now = func() time.Time { return first }

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.1", desktopUA)); err != nil {
				t.Errorf("Collect() error = %v", err)
			}
		})
	}
	wg.Wait()
	f.svc.now = func() time.Time { return first.Add(24 * time.Hour) }
	if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.1", desktopUA)); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.2", desktopUA)); err != nil {
		t.Fatalf("Collect() error = %v", err)
	}

	var hashes int
	f.queryRow(ctx, t, `SELECT count(DISTINCT visitor_hash) FROM go_analytics_events e
		JOIN go_analytics_sites s ON s.id = e.site_id WHERE s.project_id = $1`, []any{s.project}, &hashes)
	if hashes != 3 {
		t.Fatalf("distinct visitor hashes = %d, want 3 (day one, day two, other IP)", hashes)
	}
	ttl := f.rdb.TTL(ctx, "analytics:salt:"+first.Format(time.DateOnly)).Val()
	if ttl <= 0 || ttl > saltTTL {
		t.Fatalf("salt TTL = %v, want an expiry within %v", ttl, saltTTL)
	}
}

func TestCollectRateLimitsPerIPAndSite(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "")
	other := f.addSite(ctx, t, "")
	minute := time.Now().UTC().Truncate(time.Minute)
	f.svc.now = func() time.Time { return minute }

	for i := range rateLimit {
		if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.9", desktopUA)); err != nil {
			t.Fatalf("event %d: Collect() error = %v", i+1, err)
		}
	}
	if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.9", desktopUA)); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("event over the limit: error = %v, want ErrRateLimited", err)
	}
	if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.10", desktopUA)); err != nil {
		t.Fatalf("another IP: error = %v", err)
	}
	if err := f.svc.Collect(ctx, hit(t, other.key, "https://acme.com/", "", "198.51.100.9", desktopUA)); err != nil {
		t.Fatalf("another site: error = %v", err)
	}
	f.svc.now = func() time.Time { return minute.Add(rateWindow) }
	if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.9", desktopUA)); err != nil {
		t.Fatalf("next window: error = %v", err)
	}
}

func TestCollectReportsRedisErrors(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "")
	broken := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1", MaxRetries: -1})
	t.Cleanup(func() { closeRedis(t, broken) })
	svc := NewService(f.pool, broken, f.svc.geo)

	err := svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", "198.51.100.1", desktopUA))
	if err == nil || errors.Is(err, ErrRateLimited) || errors.Is(err, ErrUnknownSite) {
		t.Fatalf("Collect() error = %v, want a Redis error", err)
	}
}

func TestSummarize(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	noise := f.addSite(ctx, t, "")
	const iPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 17_5 like Mac OS X) Mobile/15E148"

	at := func(ts time.Time, site testSite, page, ref, ip, ua string) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		if err := f.svc.Collect(ctx, hit(t, site.key, page, ref, ip, ua)); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
	}
	d1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC) // first day of the range
	d3 := d1.AddDate(0, 0, 2)                         // last day of the range
	// Visitor A arrives from ChatGPT and clicks through, twice on day 1.
	at(d1, s, "https://acme.com/?utm_source=chatgpt.com", "", "10.0.0.1", desktopUA)
	at(d1.Add(time.Minute), s, "https://acme.com/pricing", "https://acme.com/", "10.0.0.1", desktopUA)
	// Visitor B on a phone from Google, day 1 and again day 3 (a new daily id).
	at(d1.Add(23*time.Hour+59*time.Minute+59*time.Second), s, "https://acme.com/pricing", "https://www.google.co.in/", "10.0.0.2", iPhone)
	at(d3.Add(10*time.Hour), s, "https://acme.com/", "https://www.perplexity.ai/", "10.0.0.2", iPhone)
	// Visitor C from a blog on day 3.
	at(d3.Add(23*time.Hour), s, "https://acme.com/blog", "https://blog.example.org/x", "10.0.0.3", desktopUA)
	// Outside the range, on either side, and another project's traffic.
	at(d1.Add(-time.Second), s, "https://acme.com/", "", "10.0.0.4", desktopUA)
	at(d3.AddDate(0, 0, 1), s, "https://acme.com/", "", "10.0.0.5", desktopUA)
	at(d1.Add(time.Hour), noise, "https://other.com/", "https://chatgpt.com/", "10.0.0.6", desktopUA)

	got, err := f.svc.Summarize(ctx, s.project, d1.Add(15*time.Hour), d3)
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	want := Summary{
		Visitors:  4, // A, B on day 1, B on day 3, C
		Pageviews: 5,
		Series: []DayCount{
			{Date: "2026-03-01", Visitors: 2, Pageviews: 3},
			{Date: "2026-03-02", Visitors: 0, Pageviews: 0},
			{Date: "2026-03-03", Visitors: 2, Pageviews: 2},
		},
		TopPages:  []PageCount{{"/", 2, 0}, {"/pricing", 2, 0}, {"/blog", 1, 0}},
		Channels:  []ChannelCount{{channelAI, 2}, {channelReferral, 1}, {channelSearch, 1}},
		AISources: []AISourceCount{{aiChatGPT, 1}, {aiPerplexity, 1}},
		Referrers: []ReferrerCount{{"blog.example.org", 1}, {"google.co.in", 1}, {"perplexity.ai", 1}},
		Devices:   []DeviceCount{{deviceDesktop, 2}, {deviceMobile, 2}},
		Events:    []EventCount{},
	}
	assertSummary(t, got, want)
}

func TestSummarizeWithoutTraffic(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	project := f.addProject(ctx, t, "") // no site yet

	got, err := f.svc.Summarize(ctx, project, day, day)
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	assertSummary(t, got, Summary{
		Series:    []DayCount{{Date: "2026-03-10"}},
		TopPages:  []PageCount{},
		Channels:  []ChannelCount{},
		AISources: []AISourceCount{},
		Referrers: []ReferrerCount{},
		Devices:   []DeviceCount{},
		Events:    []EventCount{},
	})
}

// Custom events, such as button clicks, are counted on their own and never
// inflate pageviews; another site's events and events outside the range
// are left out.
func TestCustomEventsAreCountedApartFromPageviews(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	other := f.addSite(ctx, t, "")
	send := func(ts time.Time, site testSite, name, ip string) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		h := hit(t, site.key, "https://acme.com/pricing", "", ip, desktopUA)
		h.EventName = name
		if err := f.svc.Collect(ctx, h); err != nil {
			t.Fatalf("Collect(%q) error = %v", name, err)
		}
	}
	send(day, s, "", "10.0.0.1") // a pageview
	send(day, s, "Signup", "10.0.0.1")
	send(day.Add(time.Minute), s, "Signup", "10.0.0.1")
	send(day.Add(2*time.Minute), s, "Signup", "10.0.0.2")
	send(day.Add(3*time.Minute), s, "Book a demo", "10.0.0.2")
	send(day.AddDate(0, 0, -1), s, "Signup", "10.0.0.3") // before the range
	send(day, other, "Signup", "10.0.0.4")               // another site

	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if got.Pageviews != 1 || got.Visitors != 1 {
		t.Errorf("pageviews = %d, visitors = %d; want 1 and 1: events must not count as pageviews", got.Pageviews, got.Visitors)
	}
	want := []EventCount{{Name: "Signup", Count: 3, Visitors: 2}, {Name: "Book a demo", Count: 1, Visitors: 1}}
	if !slices.Equal(got.Events, want) {
		t.Errorf("events = %+v, want %+v", got.Events, want)
	}
}

func TestCustomEventsFromBotsOrForeignHostsAreDropped(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	f.svc.now = func() time.Time { return day }

	bot := hit(t, s.key, "https://acme.com/", "", "10.0.0.1", "Googlebot/2.1 (+http://www.google.com/bot.html)")
	bot.EventName = "Signup"
	if err := f.svc.Collect(ctx, bot); err != nil {
		t.Fatal(err)
	}
	foreign := hit(t, s.key, "https://evil.example/", "", "10.0.0.2", desktopUA)
	foreign.EventName = "Signup"
	if err := f.svc.Collect(ctx, foreign); !errors.Is(err, ErrForeignHost) {
		t.Fatalf("foreign event error = %v, want ErrForeignHost", err)
	}
	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil || len(got.Events) != 0 {
		t.Fatalf("events = %+v, %v; want none", got.Events, err)
	}
}

func TestSummarizeValidatesTheRange(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	project := f.addProject(ctx, t, "")
	leapYear := time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name     string
		from, to time.Time
		wantErr  error
	}{
		{name: "one day", from: day, to: day},
		{name: "a whole leap year", from: leapYear, to: leapYear.AddDate(0, 0, 365)},
		{name: "one day too many", from: leapYear, to: leapYear.AddDate(0, 0, 366), wantErr: ErrInvalidRange},
		{name: "reversed", from: day, to: day.AddDate(0, 0, -1), wantErr: ErrInvalidRange},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.svc.Summarize(ctx, project, tt.from, tt.to)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Summarize() error = %v, want %v", err, tt.wantErr)
			}
			if err == nil && len(got.Series) != int(tt.to.Sub(tt.from).Hours()/24)+1 {
				t.Fatalf("series has %d days", len(got.Series))
			}
		})
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := f.svc.Summarize(canceled, project, day, day); err == nil {
		t.Fatal("Summarize() succeeded on a canceled context")
	}
}

func TestCountriesAreScopedAndPaginated(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	own := f.addSite(ctx, t, "")
	userID := "user-" + rand.Text()
	f.exec(ctx, t, `INSERT INTO "user" (id, name, email) VALUES ($1, 'Owner', $1 || '@example.com')`, userID)
	f.exec(ctx, t, `INSERT INTO member (id, organization_id, user_id, created_at) VALUES ($1, $2, $3, now())`, "member-"+rand.Text(), f.org, userID)
	t.Cleanup(func() { f.exec(context.WithoutCancel(ctx), t, `DELETE FROM "user" WHERE id = $1`, userID) })

	var siteID int64
	f.queryRow(ctx, t, `SELECT id FROM go_analytics_sites WHERE project_id = $1`, []any{own.project}, &siteID)
	for _, row := range []struct{ country, visitor string }{
		{"US", "a"}, {"US", "a"}, {"IN", "b"}, {"", "c"},
	} {
		f.exec(ctx, t, `INSERT INTO go_analytics_events
			(site_id, occurred_at, path, channel, device, visitor_hash, country_code)
			VALUES ($1, $2, '/', 'direct', 'desktop', $3, nullif($4, ''))`,
			siteID, day, hash(row.visitor), row.country)
	}
	rows, err := f.svc.Countries(ctx, siteID, userID, day, day, 1, 0)
	if err != nil || len(rows) != 1 || rows[0].Code != "IN" || rows[0].Visitors != 1 || rows[0].Pct < 33 || rows[0].Pct > 34 {
		t.Fatalf("first country page = %+v, %v", rows, err)
	}
	rows, err = f.svc.Countries(ctx, siteID, userID, day, day, 1, 1)
	if err != nil || len(rows) != 1 || rows[0].Code != "US" || rows[0].Name == "" {
		t.Fatalf("second country page = %+v, %v", rows, err)
	}
	otherOrg, otherProject := "org-"+rand.Text(), "project-"+rand.Text()
	f.exec(ctx, t, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, 'Other', $1, now())`, otherOrg)
	t.Cleanup(func() { f.exec(context.WithoutCancel(ctx), t, `DELETE FROM organization WHERE id = $1`, otherOrg) })
	f.exec(ctx, t, `INSERT INTO projects (id, organization_id, name) VALUES ($1, $2, 'Other')`, otherProject, otherOrg)
	if _, err := f.svc.EnsureSite(ctx, otherProject); err != nil {
		t.Fatal(err)
	}
	foreignID, err := f.svc.SiteID(ctx, otherProject)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Countries(ctx, foreignID, userID, day, day, 10, 0); !errors.Is(err, ErrUnknownSite) {
		t.Fatalf("foreign read error = %v, want ErrUnknownSite", err)
	}
	if _, err := f.svc.Countries(ctx, siteID, userID, day, day.AddDate(0, 0, -1), 10, 0); !errors.Is(err, ErrInvalidRange) {
		t.Fatalf("invalid range error = %v", err)
	}
}

func assertSummary(t *testing.T, got, want Summary) {
	t.Helper()
	if got.Visitors != want.Visitors || got.Pageviews != want.Pageviews {
		t.Errorf("totals = %d visitors, %d pageviews; want %d, %d", got.Visitors, got.Pageviews, want.Visitors, want.Pageviews)
	}
	check := func(name string, equal bool, got, want any) {
		if !equal {
			t.Errorf("%s = %+v\nwant %+v", name, got, want)
		}
	}
	// slices.Equal treats nil and empty alike; the JSON contract needs [], so
	// nil is checked separately.
	check("series", slices.Equal(got.Series, want.Series), got.Series, want.Series)
	check("topPages", slices.Equal(got.TopPages, want.TopPages) && got.TopPages != nil, got.TopPages, want.TopPages)
	check("channels", slices.Equal(got.Channels, want.Channels) && got.Channels != nil, got.Channels, want.Channels)
	check("aiSources", slices.Equal(got.AISources, want.AISources) && got.AISources != nil, got.AISources, want.AISources)
	check("referrers", slices.Equal(got.Referrers, want.Referrers) && got.Referrers != nil, got.Referrers, want.Referrers)
	check("devices", slices.Equal(got.Devices, want.Devices) && got.Devices != nil, got.Devices, want.Devices)
	check("events", slices.Equal(got.Events, want.Events) && got.Events != nil, got.Events, want.Events)
}

func hit(t *testing.T, siteKey, page, referrer, ip, ua string) Hit {
	t.Helper()
	u, err := url.Parse(page)
	if err != nil {
		t.Fatalf("parse %q: %v", page, err)
	}
	return Hit{SiteKey: siteKey, Page: u, Referrer: referrer, IP: ip, UserAgent: ua}
}

type fixture struct {
	svc  *Service
	pool *pgxpool.Pool
	rdb  *redis.Client
	org  string
}

type testSite struct {
	project, key string
}

// newFixture migrates the test database and creates an organization that
// the test's projects belong to; deleting it cascades to everything else.
func newFixture(ctx context.Context, t *testing.T) *fixture {
	t.Helper()
	pool, err := pgdb.Open(ctx, testEnv(t, "TEST_DATABASE_URL"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	schema, err := os.ReadFile("../database/testdata/legacy_schema.sql")
	if err != nil {
		t.Fatalf("read legacy schema: %v", err)
	}
	if _, err := pool.Exec(ctx, string(schema)); err != nil {
		t.Fatalf("create legacy schema: %v", err)
	}
	opts, err := redis.ParseURL(testEnv(t, "TEST_REDIS_URL"))
	if err != nil {
		t.Fatalf("parse redis url: %v", err)
	}
	rdb := redis.NewClient(opts)
	t.Cleanup(func() { closeRedis(t, rdb) })

	lookup, err := geo.New()
	if err != nil {
		t.Fatalf("load country database: %v", err)
	}
	f := &fixture{svc: NewService(pool, rdb, lookup), pool: pool, rdb: rdb, org: "org-" + rand.Text()}
	f.exec(ctx, t, `INSERT INTO organization (id, name, slug, created_at) VALUES ($1, 'Acme', $1, now())`, f.org)
	t.Cleanup(func() {
		f.exec(context.WithoutCancel(ctx), t, `DELETE FROM organization WHERE id = $1`, f.org)
	})
	return f
}

func (f *fixture) addProject(ctx context.Context, t *testing.T, domain string) string {
	t.Helper()
	id := "project-" + rand.Text()
	f.exec(ctx, t, `INSERT INTO projects (id, organization_id, name, domain) VALUES ($1, $2, 'Acme', nullif($3, ''))`, id, f.org, domain)
	return id
}

func (f *fixture) addSite(ctx context.Context, t *testing.T, domain string) testSite {
	t.Helper()
	project := f.addProject(ctx, t, domain)
	key, err := f.svc.EnsureSite(ctx, project)
	if err != nil {
		t.Fatalf("EnsureSite() error = %v", err)
	}
	return testSite{project: project, key: key}
}

func (f *fixture) countEvents(ctx context.Context, t *testing.T, project string) int {
	t.Helper()
	var n int
	f.queryRow(ctx, t, `SELECT count(*) FROM go_analytics_events e
		JOIN go_analytics_sites s ON s.id = e.site_id WHERE s.project_id = $1`, []any{project}, &n)
	return n
}

func (f *fixture) exec(ctx context.Context, t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(ctx, sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func (f *fixture) queryRow(ctx context.Context, t *testing.T, sql string, args []any, dest ...any) {
	t.Helper()
	if err := f.pool.QueryRow(ctx, sql, args...).Scan(dest...); err != nil {
		t.Fatalf("query %q: %v", sql, err)
	}
}

func closeRedis(t *testing.T, c *redis.Client) {
	t.Helper()
	if err := c.Close(); err != nil {
		t.Errorf("close redis: %v", err)
	}
}

// testEnv returns a test service URL. CI always sets them, so a missing
// value there fails instead of silently skipping.
func testEnv(t *testing.T, name string) string {
	t.Helper()
	if v := os.Getenv(name); v != "" {
		return v
	}
	if os.Getenv("CI") != "" {
		t.Fatalf("%s must be set in CI", name)
	}
	t.Skipf("%s not set; skipping integration test", name)
	return ""
}

func TestSummarizeSessionsCampaignsAndLandingPages(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	d1 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

	send := func(ts time.Time, h Hit) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		if err := f.svc.Collect(ctx, h); err != nil {
			t.Fatalf("Collect(%+v) error = %v", h, err)
		}
	}
	view := func(page, ip, session, pageview string, engagedMS int64) Hit {
		h := hit(t, s.key, page, "", ip, desktopUA)
		h.SessionID, h.PageviewID, h.EngagementMS = session, pageview, engagedMS
		return h
	}
	// S1: tagged email visit, two pages, then the goal: engaged and converted.
	send(d1.Add(10*time.Hour), view("https://acme.com/?utm_source=news&utm_medium=email&utm_campaign=oct", "10.0.0.1", "s1", "p1", 3000))
	send(d1.Add(10*time.Hour+time.Minute), view("https://acme.com/pricing", "10.0.0.1", "s1", "p2", 4000))
	// A later engagement report for p1 raises its time instead of adding a pageview.
	send(d1.Add(10*time.Hour+2*time.Minute), view("https://acme.com/?utm_source=news&utm_medium=email&utm_campaign=oct", "10.0.0.1", "s1", "p1", 5000))
	goal := hit(t, s.key, "https://acme.com/pricing", "", "10.0.0.1", desktopUA)
	goal.EventName, goal.SessionID, goal.EventID = "lead", "s1", "e1"
	send(d1.Add(10*time.Hour+3*time.Minute), goal)
	// S2: one short page: a bounce.
	send(d1.Add(11*time.Hour), view("https://acme.com/blog", "10.0.0.2", "s2", "p3", 2000))
	// S4: two quick pages, no goal: engaged by its pageviews alone.
	send(d1.Add(12*time.Hour), view("https://acme.com/a", "10.0.0.4", "s4", "p6", 500))
	send(d1.Add(12*time.Hour+time.Minute), view("https://acme.com/b", "10.0.0.4", "s4", "p7", 500))
	// S3 starts a minute before the range on a tagged page and continues
	// inside it: its landing page is the real first page, outside the range.
	send(d1.Add(-time.Minute), view("https://acme.com/start?utm_source=ads&utm_campaign=early", "10.0.0.3", "s3", "p4", 0))
	send(d1.Add(time.Minute), view("https://acme.com/inside", "10.0.0.3", "s3", "p5", 12000))

	got, err := f.svc.Summarize(ctx, s.project, d1, d1)
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	if got.Pageviews != 6 || got.Sessions != 4 || got.EngagedSessions != 3 {
		t.Errorf("sessions = %d pageviews, %d sessions, %d engaged; want 6, 4, 3",
			got.Pageviews, got.Sessions, got.EngagedSessions)
	}
	if got.BounceRate != 0.25 {
		t.Errorf("bounce rate = %v, want 1/4", got.BounceRate)
	}
	wantEntries := []EntryExitCount{{"/", 1, 5000}, {"/a", 1, 500}, {"/blog", 1, 2000}, {"/start", 1, 0}}
	if !slices.Equal(got.Entries, wantEntries) {
		t.Errorf("entries = %+v\nwant %+v", got.Entries, wantEntries)
	}
	wantExits := []EntryExitCount{{"/b", 1, 500}, {"/blog", 1, 2000}, {"/inside", 1, 12000}, {"/pricing", 1, 4000}}
	if !slices.Equal(got.Exits, wantExits) {
		t.Errorf("exits = %+v\nwant %+v", got.Exits, wantExits)
	}
	wantCampaigns := []CampaignCount{
		{Source: "ads", Campaign: "early", Visitors: 1, Sessions: 1},
		{Source: "news", Medium: "email", Campaign: "oct", Visitors: 1, Sessions: 1},
	}
	if !slices.Equal(got.Campaigns, wantCampaigns) {
		t.Errorf("campaigns = %+v\nwant %+v", got.Campaigns, wantCampaigns)
	}
	var sessions int64
	for _, row := range got.AcquisitionChannels {
		sessions += row.Sessions
	}
	if sessions != 4 {
		t.Errorf("acquisition = %+v, want 4 sessions in all", got.AcquisitionChannels)
	}
}

func TestSummarizeCountsOnlyChosenLeads(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	send := func(ts time.Time, path, name, ip string) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		h := hit(t, s.key, "https://acme.com"+path, "", ip, desktopUA)
		h.EventName = name
		if err := f.svc.Collect(ctx, h); err != nil {
			t.Fatalf("Collect(%q) error = %v", name, err)
		}
	}
	send(day, "/", "", "10.0.0.1")
	send(day, "/pricing", "", "10.0.0.2")
	send(day, "/pricing", "", "10.0.0.3")
	// One visitor signs up twice and books a demo: three lead actions, one
	// lead visitor-day.
	send(day, "/pricing", "signup_click", "10.0.0.2")
	send(day.Add(time.Minute), "/pricing", "signup_click", "10.0.0.2")
	send(day.Add(2*time.Minute), "/pricing", "book_demo", "10.0.0.2")
	// Not chosen as leads: a WhatsApp tap and a form, which the old name
	// guessing counted.
	send(day.Add(3*time.Minute), "/", "whatsapp_click", "10.0.0.1")
	send(day.Add(4*time.Minute), "/", "form_submit", "10.0.0.1")
	// Outside the range.
	send(day.AddDate(0, 0, -1), "/pricing", "signup_click", "10.0.0.5")

	before, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	if before.Leads.Configured || before.Leads.Count != 0 || before.Leads.Actions == nil || before.Leads.Pages == nil {
		t.Fatalf("leads before choosing = %+v; want unconfigured, zero, empty (not nil) lists", before.Leads)
	}

	if _, err := f.svc.SaveLeadEvents(ctx, s.project, []string{" signup_click ", "book_demo", "signup_click"}); err != nil {
		t.Fatalf("SaveLeadEvents() error = %v", err)
	}
	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatalf("Summarize() error = %v", err)
	}
	if !got.Leads.Configured || got.Leads.Count != 3 || got.Leads.Visitors != 1 {
		t.Errorf("leads = %+v; want configured, 3 actions by 1 visitor", got.Leads)
	}
	wantActions := []EventCount{{"signup_click", 2, 1}, {"book_demo", 1, 1}}
	if !slices.Equal(got.Leads.Actions, wantActions) {
		t.Errorf("lead actions = %+v\nwant %+v", got.Leads.Actions, wantActions)
	}
	wantPages := []LeadPage{{"/pricing", 2, 1}, {"/", 1, 0}}
	if !slices.Equal(got.Leads.Pages, wantPages) {
		t.Errorf("lead pages = %+v\nwant %+v", got.Leads.Pages, wantPages)
	}
	if len(got.Events) != 4 {
		t.Errorf("events = %+v; every custom event must stay listed", got.Events)
	}
}

func TestSummarizeTiesLeadsToSourcesAndAILandings(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	send := func(ts time.Time, h Hit) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		if err := f.svc.Collect(ctx, h); err != nil {
			t.Fatalf("Collect(%+v) error = %v", h, err)
		}
	}
	view := func(page, referrer, ip, session string) Hit {
		h := hit(t, s.key, "https://acme.com"+page, referrer, ip, desktopUA)
		h.SessionID, h.PageviewID = session, session+"-p"
		return h
	}
	lead := func(page, ip, session, id string) Hit {
		h := hit(t, s.key, "https://acme.com"+page, "", ip, desktopUA)
		h.EventName, h.SessionID, h.EventID = "Sign up", session, id
		return h
	}
	send(day, view("/", "https://www.google.com/", "10.0.0.1", "s1"))
	send(day.Add(time.Minute), lead("/", "10.0.0.1", "s1", "e1"))
	send(day, view("/guide", "https://chatgpt.com/", "10.0.0.2", "s2"))
	send(day.Add(time.Minute), lead("/guide", "10.0.0.2", "s2", "e2"))
	send(day, view("/guide", "https://www.perplexity.ai/", "10.0.0.3", "s3"))
	send(day, view("/", "", "10.0.0.4", "s4"))
	// An old snippet sends no session: the lead counts, but no visit owns it.
	old := hit(t, s.key, "https://acme.com/", "", "10.0.0.5", desktopUA)
	old.EventName = "Sign up"
	send(day, old)
	// The day before: one lead, for the previous-period comparison.
	send(day.AddDate(0, 0, -1), view("/", "", "10.0.0.6", "s6"))
	send(day.AddDate(0, 0, -1).Add(time.Minute), lead("/", "10.0.0.6", "s6", "e6"))

	before, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	wantBefore := []SourceLeads{{"ai", 2, 0}, {"direct", 1, 0}, {"search", 1, 0}}
	if !slices.Equal(before.SourceLeads, wantBefore) {
		t.Errorf("source leads before choosing = %+v\nwant %+v (no lead guessed)", before.SourceLeads, wantBefore)
	}

	if _, err := f.svc.SaveLeadEvents(ctx, s.project, []string{"Sign up"}); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	wantSources := []SourceLeads{{"ai", 2, 1}, {"direct", 1, 0}, {"search", 1, 1}}
	if !slices.Equal(got.SourceLeads, wantSources) {
		t.Errorf("source leads = %+v\nwant %+v", got.SourceLeads, wantSources)
	}
	wantAI := []AILanding{{"chatgpt", "/guide", 1, 1}, {"perplexity", "/guide", 1, 0}}
	if !slices.Equal(got.AILandings, wantAI) {
		t.Errorf("AI landings = %+v\nwant %+v", got.AILandings, wantAI)
	}
	if got.Leads.UntiedVisitors != 1 {
		t.Errorf("untied lead visitors = %d, want 1 (the old snippet's lead)", got.Leads.UntiedVisitors)
	}
	if got.Leads.Visitors != 3 || got.Leads.PreviousVisitors != 1 {
		t.Errorf("lead visitors = %d, previous = %d; want 3 (old snippet included) and 1",
			got.Leads.Visitors, got.Leads.PreviousVisitors)
	}
}

func TestSummarizeEmptyListsAreNotNull(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceLeads == nil || got.AILandings == nil {
		t.Errorf("source leads = %v, AI landings = %v; want empty lists so the JSON is [] not null", got.SourceLeads, got.AILandings)
	}
}

func TestSummarizeComparesWithPreviousPeriod(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	for i, ts := range []time.Time{day, day.AddDate(0, 0, -1), day.AddDate(0, 0, -1), day.AddDate(0, 0, -2)} {
		f.svc.now = func() time.Time { return ts }
		if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", fmt.Sprintf("10.0.0.%d", i+1), desktopUA)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	if got.Visitors != 1 || got.PreviousVisitors != 2 {
		t.Errorf("visitors = %d, previous = %d; want 1 and 2 (the day before only)", got.Visitors, got.PreviousVisitors)
	}
}

func TestSaveLeadEvents(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	tooMany := make([]string, maxLeadEvents+1)
	for i := range tooMany {
		tooMany[i] = fmt.Sprintf("e%d", i)
	}
	invalid := map[string][]string{
		"empty name": {"signup", "  "},
		"too long":   {strings.Repeat("a", maxEventName+1)},
		"control":    {"sign\nup"},
		"too many":   tooMany,
	}
	for name, names := range invalid {
		if _, err := f.svc.SaveLeadEvents(ctx, s.project, names); !errors.Is(err, ErrInvalidLeads) {
			t.Errorf("%s: SaveLeadEvents() error = %v, want ErrInvalidLeads", name, err)
		}
	}
	got, err := f.svc.SaveLeadEvents(ctx, s.project, []string{"book_call", "बुकिंग", "book_call"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"book_call", "बुकिंग"}; !slices.Equal(got, want) {
		t.Errorf("saved = %v, want %v (trimmed, unicode kept, de-duplicated)", got, want)
	}
	stored, err := f.svc.LeadEvents(ctx, s.project)
	if err != nil || !slices.Equal(stored, got) {
		t.Errorf("LeadEvents() = %v, %v; want %v in saved order", stored, err, got)
	}
	// Saving again replaces the set; an empty list clears it.
	if _, err := f.svc.SaveLeadEvents(ctx, s.project, []string{}); err != nil {
		t.Fatal(err)
	}
	if stored, _ := f.svc.LeadEvents(ctx, s.project); len(stored) != 0 {
		t.Errorf("after clearing, LeadEvents() = %v; want none", stored)
	}
	// A project without a site cannot save leads.
	if _, err := f.svc.SaveLeadEvents(ctx, "no-such-project", []string{"x"}); !errors.Is(err, ErrNoSite) {
		t.Errorf("no site: error = %v, want ErrNoSite", err)
	}
}

func TestSaveLeadEventsConcurrentSavesKeepOneSet(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	sets := [][]string{{"a", "b"}, {"c"}, {"d", "e", "f"}}
	var wg sync.WaitGroup
	for _, set := range sets {
		wg.Go(func() {
			if _, err := f.svc.SaveLeadEvents(ctx, s.project, set); err != nil {
				t.Errorf("SaveLeadEvents(%v) error = %v", set, err)
			}
		})
	}
	wg.Wait()
	stored, err := f.svc.LeadEvents(ctx, s.project)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(sets, func(set []string) bool { return slices.Equal(set, stored) }) {
		t.Errorf("stored = %v; want exactly one of the saved sets, never a mix", stored)
	}
}

func TestAcquisitionCountsEverySession(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	send := func(ts time.Time, page, referrer, session, pageview string) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		h := hit(t, s.key, page, referrer, "10.0.0.1", desktopUA)
		h.SessionID, h.PageviewID = session, pageview
		if err := f.svc.Collect(ctx, h); err != nil {
			t.Fatal(err)
		}
	}
	// A Google search visit that signs in with Google and comes back: still
	// one search session, not a second "search" visit.
	send(day, "https://acme.com/", "https://www.google.com/", "s1", "p1")
	send(day.Add(time.Minute), "https://acme.com/app", "https://accounts.google.com/", "s1", "p2")
	// A tab opened from the site without a copied session starts on an
	// internal referrer: that session is direct, not missing.
	send(day.Add(2*time.Minute), "https://acme.com/pricing", "https://acme.com/", "s2", "p3")

	got, err := f.svc.Summarize(ctx, s.project, day, day)
	if err != nil {
		t.Fatal(err)
	}
	want := []AcquisitionCount{{channelDirect, 1}, {channelSearch, 1}}
	if !slices.Equal(got.AcquisitionChannels, want) {
		t.Errorf("acquisition = %+v, want %+v", got.AcquisitionChannels, want)
	}
	var total int64
	for _, row := range got.AcquisitionChannels {
		total += row.Sessions
	}
	if total != got.Sessions {
		t.Errorf("acquisition sessions = %d, sessions = %d; every session needs one source", total, got.Sessions)
	}
}

// A report compares October with the whole of September: the earlier
// window is the one the caller names, not the same number of days.
func TestSummarizeAgainstUsesTheCallersWindow(t *testing.T) {
	ctx := context.Background()
	f := newFixture(ctx, t)
	s := f.addSite(ctx, t, "acme.com")
	at := func(ts time.Time, ip string) {
		t.Helper()
		f.svc.now = func() time.Time { return ts }
		if err := f.svc.Collect(ctx, hit(t, s.key, "https://acme.com/", "", ip, desktopUA)); err != nil {
			t.Fatalf("Collect() error = %v", err)
		}
	}
	oct := time.Date(2026, 10, 15, 10, 0, 0, 0, time.UTC)
	at(oct, "10.0.0.1")
	at(time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC), "10.0.0.2")  // first day of September
	at(time.Date(2026, 9, 30, 23, 0, 0, 0, time.UTC), "10.0.0.3") // last day of September
	at(time.Date(2026, 8, 31, 10, 0, 0, 0, time.UTC), "10.0.0.4") // inside the equal-length window only

	first, last := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	got, err := f.svc.SummarizeAgainst(ctx, s.project, first, last, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.Visitors != 1 || got.PreviousVisitors != 2 || got.PreviousPageviews != 2 {
		t.Fatalf("visitors %d, September visitors %d, September pageviews %d", got.Visitors, got.PreviousVisitors, got.PreviousPageviews)
	}
	if got.PreviousFirstEvent == nil || !got.PreviousFirstEvent.Equal(time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("first September event = %v, want 1 Sep 10:00", got.PreviousFirstEvent)
	}
	empty, err := f.svc.SummarizeAgainst(ctx, s.project, first, last, time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 7, 31, 0, 0, 0, 0, time.UTC))
	if err != nil || empty.PreviousFirstEvent != nil {
		t.Fatalf("a window with no events has no first event: %v, %v", empty.PreviousFirstEvent, err)
	}
	// Summarize keeps its own rule: the same number of days just before.
	equal, err := f.svc.Summarize(ctx, s.project, first, last)
	if err != nil || equal.PreviousVisitors != 3 {
		t.Fatalf("equal-length previous visitors = %d, %v", equal.PreviousVisitors, err)
	}
	if _, err := f.svc.SummarizeAgainst(ctx, s.project, first, last, last, first); !errors.Is(err, ErrInvalidRange) {
		t.Fatalf("reversed base err = %v", err)
	}
}
